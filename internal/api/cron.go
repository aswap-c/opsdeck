package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

type cronReq struct {
	Name        *string `json:"name"`
	CronExpr    *string `json:"cron_expr"`
	Command     *string `json:"command"`
	TargetType  *string `json:"target_type"`
	TargetValue *string `json:"target_value"`
	Enabled     *bool   `json:"enabled"`
}

func (h *handler) normalizeCronTarget(targetType, targetValue string) (string, string, error) {
	targetType = strings.ToLower(strings.TrimSpace(targetType))
	targetValue = strings.TrimSpace(targetValue)
	if targetType == "" {
		targetType = "group"
	}
	switch targetType {
	case "group":
		if targetValue == "" {
			return "", "", errors.New("请选择目标分组")
		}
		var count int64
		h.db.Model(&model.Host{}).Where("group_name = ? AND COALESCE(protocol, '') <> ?", targetValue, model.ProtocolRDP).Count(&count)
		if count == 0 {
			return "", "", errors.New("目标分组下没有主机")
		}
		return targetType, targetValue, nil
	case "hosts":
		ids := parseHostIDs(targetValue)
		if len(ids) == 0 {
			return "", "", errors.New("请选择目标主机")
		}
		var count int64
		h.db.Model(&model.Host{}).Where("id IN ? AND COALESCE(protocol, '') <> ?", ids, model.ProtocolRDP).Count(&count)
		if count == 0 {
			return "", "", errors.New("目标主机不存在")
		}
		return targetType, joinIDs(ids), nil
	default:
		return "", "", errors.New("目标类型仅支持 group 或 hosts")
	}
}

func (h *handler) cronHostIDs(targetType, targetValue string) ([]uint, error) {
	var ids []uint
	if targetType == "hosts" {
		raw := parseHostIDs(targetValue)
		if len(raw) == 0 {
			return ids, nil
		}
		err := h.db.Model(&model.Host{}).
			Where("id IN ? AND COALESCE(protocol, '') <> ?", raw, model.ProtocolRDP).
			Pluck("id", &ids).Error
		return ids, err
	}
	err := h.db.Model(&model.Host{}).
		Where("group_name = ? AND COALESCE(protocol, '') <> ?", strings.TrimSpace(targetValue), model.ProtocolRDP).
		Pluck("id", &ids).Error
	return ids, err
}

func (h *handler) requireCronTargetAccess(c *gin.Context, targetType, targetValue string) bool {
	ids, err := h.cronHostIDs(targetType, targetValue)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询定时任务目标失败")
		return false
	}
	return h.requireHostIDsAccess(c, ids, model.AccessExecute)
}

func (h *handler) listCron(c *gin.Context) {
	items := make([]model.CronTask, 0)
	if err := h.db.Order("id DESC").Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询定时任务失败")
		return
	}
	allowed, full, err := h.allowedHostScope(c, model.AccessExecute)
	if err != nil {
		fail(c, http.StatusInternalServerError, "校验主机权限失败")
		return
	}
	if !full {
		filtered := make([]model.CronTask, 0, len(items))
		for _, task := range items {
			ids, err := h.cronHostIDs(task.TargetType, task.TargetValue)
			if err != nil {
				continue
			}
			ok := len(ids) > 0
			for _, id := range ids {
				if !allowed[id] {
					ok = false
					break
				}
			}
			if ok {
				filtered = append(filtered, task)
			}
		}
		items = filtered
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *handler) createCron(c *gin.Context) {
	var req cronReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}

	name := ""
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	if name == "" {
		fail(c, http.StatusBadRequest, "任务名称不能为空")
		return
	}
	cronExpr := ""
	if req.CronExpr != nil {
		cronExpr = strings.TrimSpace(*req.CronExpr)
	}
	if err := service.ValidateCron(cronExpr); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	command := ""
	if req.Command != nil {
		command = strings.TrimSpace(*req.Command)
	}
	if command == "" {
		fail(c, http.StatusBadRequest, "执行命令不能为空")
		return
	}
	targetType, targetValue := "group", ""
	if req.TargetType != nil {
		targetType = *req.TargetType
	}
	if req.TargetValue != nil {
		targetValue = *req.TargetValue
	}
	nt, nv, err := h.normalizeCronTarget(targetType, targetValue)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if !h.requireCronTargetAccess(c, nt, nv) {
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	task := &model.CronTask{
		Name:        name,
		CronExpr:    cronExpr,
		Command:     command,
		TargetType:  nt,
		TargetValue: nv,
		Enabled:     enabled,
		Operator:    ctxUsername(c),
	}
	if err := h.db.Create(task).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建定时任务失败")
		return
	}
	if err := h.sched.Sync(task); err != nil {
		_ = h.db.Delete(task).Error
		fail(c, http.StatusInternalServerError, "注册定时调度失败: "+err.Error())
		return
	}
	writeAudit(c, h.db, "创建定时任务", task.Name, "表达式："+task.CronExpr+"，命令："+truncate(task.Command, 200))
	c.JSON(http.StatusOK, task)
}

func (h *handler) updateCron(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var task model.CronTask
	if err := h.db.First(&task, id).Error; err != nil {
		fail(c, http.StatusNotFound, "定时任务不存在")
		return
	}
	var req cronReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			fail(c, http.StatusBadRequest, "任务名称不能为空")
			return
		}
		task.Name = name
	}
	if req.CronExpr != nil {
		expr := strings.TrimSpace(*req.CronExpr)
		if err := service.ValidateCron(expr); err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
		task.CronExpr = expr
	}
	if req.Command != nil {
		command := strings.TrimSpace(*req.Command)
		if command == "" {
			fail(c, http.StatusBadRequest, "执行命令不能为空")
			return
		}
		task.Command = command
	}
	if req.TargetType != nil || req.TargetValue != nil {
		tt, tv := task.TargetType, task.TargetValue
		if req.TargetType != nil {
			tt = *req.TargetType
		}
		if req.TargetValue != nil {
			tv = *req.TargetValue
		}
		nt, nv, err := h.normalizeCronTarget(tt, tv)
		if err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
		task.TargetType = nt
		task.TargetValue = nv
	}
	if req.Enabled != nil {
		task.Enabled = *req.Enabled
	}

	if !h.requireCronTargetAccess(c, task.TargetType, task.TargetValue) {
		return
	}
	if err := h.db.Save(&task).Error; err != nil {
		fail(c, http.StatusInternalServerError, "更新定时任务失败")
		return
	}
	if err := h.sched.Sync(&task); err != nil {
		fail(c, http.StatusInternalServerError, "刷新定时调度失败: "+err.Error())
		return
	}
	writeAudit(c, h.db, "编辑定时任务", task.Name, "表达式："+task.CronExpr+"，启用："+boolLabel(task.Enabled))
	c.JSON(http.StatusOK, task)
}

func (h *handler) deleteCron(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var task model.CronTask
	if err := h.db.First(&task, id).Error; err != nil {
		fail(c, http.StatusNotFound, "定时任务不存在")
		return
	}
	if !h.requireCronTargetAccess(c, task.TargetType, task.TargetValue) {
		return
	}
	h.sched.Remove(task.ID)
	if err := h.db.Delete(&task).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除定时任务失败")
		return
	}
	writeAudit(c, h.db, "删除定时任务", task.Name, "表达式："+task.CronExpr)
	c.JSON(http.StatusOK, gin.H{"message": "定时任务已删除"})
}

func (h *handler) runCronNow(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var task model.CronTask
	if err := h.db.First(&task, id).Error; err != nil {
		fail(c, http.StatusNotFound, "定时任务不存在")
		return
	}
	if !h.requireCronTargetAccess(c, task.TargetType, task.TargetValue) {
		return
	}
	ex, err := h.sched.RunTask(task.ID, ctxUsername(c), "manual")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	writeAudit(c, h.db, "立即执行任务", task.Name, "执行 #"+strconv.FormatUint(uint64(ex.ID), 10))
	c.JSON(http.StatusOK, ex)
}

func boolLabel(b bool) string {
	if b {
		return "是"
	}
	return "否"
}
