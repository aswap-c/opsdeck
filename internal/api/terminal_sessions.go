package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"opsplatform/internal/model"
)

type terminalSessionDetail struct {
	model.TerminalSession
	Commands []model.TerminalCommand `json:"commands"`
	Output   string                  `json:"output"`
}

func (h *handler) listTerminalSessions(c *gin.Context) {
	page, pageSize := parsePage(c)
	q := h.db.Model(&model.TerminalSession{})
	if kw := strings.TrimSpace(c.Query("search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("host_name LIKE ? OR ip LIKE ? OR operator LIKE ? OR host_user LIKE ?", like, like, like, like)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if protocol := strings.TrimSpace(c.Query("protocol")); protocol != "" {
		q = q.Where("protocol = ?", protocol)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询操作记录失败")
		return
	}
	items := make([]model.TerminalSession, 0)
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询操作记录失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *handler) getTerminalSession(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var sess model.TerminalSession
	if err := h.db.First(&sess, id).Error; err != nil {
		fail(c, http.StatusNotFound, "操作记录不存在")
		return
	}
	commands := make([]model.TerminalCommand, 0)
	if strings.TrimSpace(sess.CommandsJSON) != "" {
		if err := json.Unmarshal([]byte(sess.CommandsJSON), &commands); err != nil {
			commands = make([]model.TerminalCommand, 0)
		}
	}
	c.JSON(http.StatusOK, terminalSessionDetail{
		TerminalSession: sess,
		Commands:        commands,
		Output:          sess.OutputData,
	})
}

func (h *handler) deleteTerminalSession(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var sess model.TerminalSession
	if err := h.db.First(&sess, id).Error; err != nil {
		fail(c, http.StatusNotFound, "操作记录不存在")
		return
	}
	if sess.Status == "running" {
		fail(c, http.StatusBadRequest, "会话仍在进行中，结束后才能删除记录")
		return
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if tx.Migrator().HasTable(&model.RdpVideoChunk{}) {
			if err := tx.Where("session_id = ?", sess.ID).Delete(&model.RdpVideoChunk{}).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&sess).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除操作记录失败")
		return
	}
	if sess.Protocol == model.ProtocolRDP {
		writeAudit(c, h.db, "删除操作记录", fmt.Sprintf("RDP 会话 #%d", sess.ID), fmt.Sprintf("主机：%s，操作人：%s，录像 %d 字节", sess.HostName, sess.Operator, sess.VideoSize))
	} else {
		writeAudit(c, h.db, "删除操作记录", fmt.Sprintf("会话 #%d", sess.ID), fmt.Sprintf("主机：%s，操作人：%s，命令 %d 条", sess.HostName, sess.Operator, sess.CommandCount))
	}
	c.JSON(http.StatusOK, gin.H{"message": "操作记录已删除"})
}
