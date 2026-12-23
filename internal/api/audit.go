package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
)

func (h *handler) listAudits(c *gin.Context) {
	page, pageSize := parsePage(c)
	q := h.db.Model(&model.AuditLog{})
	if action := strings.TrimSpace(c.Query("action")); action != "" {
		q = q.Where("action LIKE ?", "%"+action+"%")
	}
	if username := strings.TrimSpace(c.Query("username")); username != "" {
		q = q.Where("username LIKE ?", "%"+username+"%")
	}
	if kw := strings.TrimSpace(c.Query("search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("target LIKE ? OR detail LIKE ?", like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询审计日志失败")
		return
	}
	items := make([]model.AuditLog, 0)
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询审计日志失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}
