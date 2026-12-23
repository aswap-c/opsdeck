package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

func (h *handler) settingsSnapshot(days int) gin.H {
	var total int64
	h.db.Model(&model.TerminalSession{}).Count(&total)
	return gin.H{
		"operation_record_retention_days": days,
		"operation_record_total":          total,
		"session_idle_timeout_minutes":    service.SessionIdleTimeoutMinutes(h.db),
	}
}

func (h *handler) getSettings(c *gin.Context) {
	c.JSON(http.StatusOK, h.settingsSnapshot(service.OperationRecordRetentionDays(h.db)))
}

type updateSettingsReq struct {
	OperationRecordRetentionDays *int `json:"operation_record_retention_days"`
	SessionIdleTimeoutMinutes    *int `json:"session_idle_timeout_minutes"`
}

func (h *handler) updateSettings(c *gin.Context) {
	var req updateSettingsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if req.OperationRecordRetentionDays == nil && req.SessionIdleTimeoutMinutes == nil {
		fail(c, http.StatusBadRequest, "缺少设置参数")
		return
	}
	days := service.OperationRecordRetentionDays(h.db)
	if req.OperationRecordRetentionDays != nil {
		days = *req.OperationRecordRetentionDays
		if days < 0 || days > service.MaxOperationRecordRetentionDays {
			fail(c, http.StatusBadRequest, fmt.Sprintf("保存时间必须在 0-%d 天之间（0 表示永久保留）", service.MaxOperationRecordRetentionDays))
			return
		}
	}
	idleMinutes := service.SessionIdleTimeoutMinutes(h.db)
	if req.SessionIdleTimeoutMinutes != nil {
		idleMinutes = *req.SessionIdleTimeoutMinutes
		if idleMinutes < 0 || idleMinutes > service.MaxSessionIdleTimeoutMinutes {
			fail(c, http.StatusBadRequest, fmt.Sprintf("会话无操作超时时间必须在 0-%d 分钟之间（0 表示不限制）", service.MaxSessionIdleTimeoutMinutes))
			return
		}
	}

	details := make([]string, 0, 2)
	var cleaned int64
	if req.OperationRecordRetentionDays != nil {
		if err := service.SetSetting(h.db, service.SettingOperationRecordRetentionDays, strconv.Itoa(days)); err != nil {
			fail(c, http.StatusInternalServerError, "保存设置失败")
			return
		}
		var err error
		cleaned, err = service.CleanupOperationRecords(h.db, days)
		if err != nil {
			cleaned = 0
		}
		detail := fmt.Sprintf("操作记录保存时间：%d 天", days)
		if days == 0 {
			detail = "操作记录保存时间：永久保留"
		} else if cleaned > 0 {
			detail += fmt.Sprintf("，已清理 %d 条过期记录", cleaned)
		}
		details = append(details, detail)
	}
	if req.SessionIdleTimeoutMinutes != nil {
		if err := service.SetSetting(h.db, service.SettingSessionIdleTimeoutMinutes, strconv.Itoa(idleMinutes)); err != nil {
			fail(c, http.StatusInternalServerError, "保存设置失败")
			return
		}
		if idleMinutes == 0 {
			details = append(details, "会话无操作超时：不限制")
		} else {
			details = append(details, fmt.Sprintf("会话无操作超时：%d 分钟", idleMinutes))
		}
	}
	writeAudit(c, h.db, "修改系统设置", "系统设置", strings.Join(details, "；"))
	out := h.settingsSnapshot(days)
	out["cleaned"] = cleaned
	c.JSON(http.StatusOK, out)
}

func (h *handler) cleanupOperationRecords(c *gin.Context) {
	days := service.OperationRecordRetentionDays(h.db)
	cleaned, err := service.CleanupOperationRecords(h.db, days)
	if err != nil {
		fail(c, http.StatusInternalServerError, "清理操作记录失败")
		return
	}
	policy := "永久保留"
	if days > 0 {
		policy = fmt.Sprintf("保留 %d 天", days)
	}
	writeAudit(c, h.db, "清理操作记录", "操作记录", fmt.Sprintf("清理 %d 条过期记录（%s）", cleaned, policy))
	out := h.settingsSnapshot(days)
	out["cleaned"] = cleaned
	out["retention_days"] = days
	c.JSON(http.StatusOK, out)
}
