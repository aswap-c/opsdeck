package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

type execReq struct {
	Command string `json:"command"`
	HostIDs []uint `json:"host_ids"`
}

type executionDetail struct {
	model.Execution
	Results []model.ExecResult `json:"results"`
}

func (h *handler) runExec(c *gin.Context) {
	var req execReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	allowed, full, err := h.allowedHostScope(c, model.AccessExecute)
	if err != nil {
		fail(c, http.StatusInternalServerError, "校验主机权限失败")
		return
	}
	if !full {
		for _, hostID := range req.HostIDs {
			if !allowed[hostID] {
				fail(c, http.StatusForbidden, "没有所选主机的执行权限")
				return
			}
		}
	}
	ex, err := h.exec.Start(req.HostIDs, req.Command, ctxUsername(c), "manual", nil)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	writeAudit(c, h.db, "批量执行", fmtExecTarget(ex.ID), fmt.Sprintf("主机数 %d，命令：%s", ex.Total, truncate(strings.TrimSpace(req.Command), 300)))
	c.JSON(http.StatusOK, ex)
}

func (h *handler) listExecutions(c *gin.Context) {
	page, pageSize := parsePage(c)
	q := h.db.Model(&model.Execution{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := strings.TrimSpace(c.Query("search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("command LIKE ? OR operator LIKE ?", like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询执行记录失败")
		return
	}
	var items []model.Execution
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询执行记录失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *handler) getExecution(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var ex model.Execution
	if err := h.db.First(&ex, id).Error; err != nil {
		fail(c, http.StatusNotFound, "执行记录不存在")
		return
	}
	c.JSON(http.StatusOK, executionDetail{Execution: ex, Results: service.ParseResults(&ex)})
}

func (h *handler) deleteExecution(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var ex model.Execution
	if err := h.db.First(&ex, id).Error; err != nil {
		fail(c, http.StatusNotFound, "执行记录不存在")
		return
	}
	if ex.Status == model.ExecRunning {
		fail(c, http.StatusBadRequest, "执行中的记录不能删除")
		return
	}
	if err := h.db.Delete(&ex).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除执行记录失败")
		return
	}
	writeAudit(c, h.db, "删除执行记录", fmtExecTarget(ex.ID), "命令："+truncate(ex.Command, 200))
	c.JSON(http.StatusOK, gin.H{"message": "执行记录已删除"})
}
