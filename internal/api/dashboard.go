package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"opsplatform/internal/model"
)

type dashboardSummary struct {
	HostTotal        int64             `json:"host_total"`
	HostOnline       int64             `json:"host_online"`
	HostOffline      int64             `json:"host_offline"`
	HostUnknown      int64             `json:"host_unknown"`
	ExecTotal        int64             `json:"exec_total"`
	ExecToday        int64             `json:"exec_today"`
	ExecRunning      int64             `json:"exec_running"`
	CronTotal        int64             `json:"cron_total"`
	CronEnabled      int64             `json:"cron_enabled"`
	Groups           []groupStat       `json:"groups"`
	RecentExecutions []model.Execution `json:"recent_executions"`
	RecentAudits     []model.AuditLog  `json:"recent_audits"`
}

func (h *handler) dashboard(c *gin.Context) {
	var s dashboardSummary

	allowed, full, err := h.allowedHostScope(c, model.AccessView)
	if err != nil {
		fail(c, http.StatusInternalServerError, "校验主机权限失败")
		return
	}
	hostScope := func(q *gorm.DB) *gorm.DB {
		if full {
			return q
		}
		ids := make([]uint, 0, len(allowed))
		for id := range allowed {
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			return q.Where("1 = 0")
		}
		return q.Where("id IN ?", ids)
	}
	hostScope(h.db.Model(&model.Host{})).Count(&s.HostTotal)
	hostScope(h.db.Model(&model.Host{})).Where("status = ?", model.HostOnline).Count(&s.HostOnline)
	hostScope(h.db.Model(&model.Host{})).Where("status = ?", model.HostOffline).Count(&s.HostOffline)
	if s.HostUnknown = s.HostTotal - s.HostOnline - s.HostOffline; s.HostUnknown < 0 {
		s.HostUnknown = 0
	}

	h.db.Model(&model.Execution{}).Count(&s.ExecTotal)
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	h.db.Model(&model.Execution{}).Where("created_at >= ?", dayStart).Count(&s.ExecToday)
	h.db.Model(&model.Execution{}).Where("status = ?", model.ExecRunning).Count(&s.ExecRunning)

	h.db.Model(&model.CronTask{}).Count(&s.CronTotal)
	h.db.Model(&model.CronTask{}).Where("enabled = ?", true).Count(&s.CronEnabled)

	s.Groups = listGroupsScoped(h.db, allowed)
	s.RecentExecutions = make([]model.Execution, 0, 8)
	h.db.Order("id DESC").Limit(8).Find(&s.RecentExecutions)
	s.RecentAudits = make([]model.AuditLog, 0, 8)
	h.db.Order("id DESC").Limit(8).Find(&s.RecentAudits)

	c.JSON(http.StatusOK, s)
}
