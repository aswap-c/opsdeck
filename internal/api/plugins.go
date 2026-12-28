package api

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

type pluginView struct {
	model.Plugin
	TypeLabel string                 `json:"type_label"`
	Actions   []service.PluginAction `json:"actions"`
	UI        *service.PluginUI      `json:"ui,omitempty"`
}

func makePluginView(p *model.Plugin) pluginView {
	v := pluginView{Plugin: *p, TypeLabel: "远程主机脚本", Actions: []service.PluginAction{}}
	if p.Type == model.PluginTypeLocal {
		v.TypeLabel = "平台本地脚本"
	}
	if m, err := service.ParsePluginManifest(p.ManifestJSON); err == nil {
		v.Actions = m.Actions
		v.UI = m.UI
	}
	return v
}

// getPluginUI 返回插件自带管理页面的单文件 HTML，由前端沙箱 iframe/srcdoc 托管。
func (h *handler) getPluginUI(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var p model.Plugin
	if err := h.db.First(&p, id).Error; err != nil {
		fail(c, http.StatusNotFound, "插件不存在")
		return
	}
	if ctxRole(c) != model.RoleAdmin && !p.Enabled {
		fail(c, http.StatusNotFound, "插件不存在或已停用")
		return
	}
	html, err := h.plugin.ReadUIHTML(&p)
	if err != nil {
		fail(c, http.StatusNotFound, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"html": html})
}

type pluginRunDetail struct {
	model.PluginRun
	Params  map[string]string         `json:"params"`
	Results []service.PluginRunResult `json:"results"`
}

func makePluginRunDetail(run *model.PluginRun, results []service.PluginRunResult) pluginRunDetail {
	if results == nil {
		results = service.ParsePluginRunResults(run)
	}
	return pluginRunDetail{
		PluginRun: *run,
		Params:    service.ParsePluginRunParams(run),
		Results:   results,
	}
}

func (h *handler) listPlugins(c *gin.Context) {
	q := h.db.Model(&model.Plugin{}).Order("id DESC")
	if ctxRole(c) != model.RoleAdmin {
		q = q.Where("enabled = ?", true)
	}
	var list []model.Plugin
	if err := q.Find(&list).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询插件列表失败")
		return
	}
	items := make([]pluginView, 0, len(list))
	for i := range list {
		items = append(items, makePluginView(&list[i]))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *handler) uploadPlugin(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxPluginUploadBytes+2<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "请选择插件包文件（.zip 或 .json）")
		return
	}
	if fh.Size > service.MaxPluginUploadBytes {
		fail(c, http.StatusBadRequest, fmt.Sprintf("插件包不能超过 %d MiB", service.MaxPluginUploadBytes>>20))
		return
	}
	f, err := fh.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, service.MaxPluginUploadBytes+1))
	_ = f.Close()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	if len(data) > service.MaxPluginUploadBytes {
		fail(c, http.StatusBadRequest, fmt.Sprintf("插件包不能超过 %d MiB", service.MaxPluginUploadBytes>>20))
		return
	}
	plugin, created, err := h.plugin.InstallFromData(fh.Filename, data)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	action := "更新插件"
	if created {
		action = "安装插件"
	}
	writeAudit(c, h.db, action, plugin.Name, fmt.Sprintf("插件标识：%s，版本：%s，类型：%s", plugin.Key, plugin.Version, plugin.Type))
	c.JSON(http.StatusOK, makePluginView(plugin))
}

type updatePluginReq struct {
	Enabled *bool `json:"enabled"`
}

func (h *handler) updatePlugin(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var p model.Plugin
	if err := h.db.First(&p, id).Error; err != nil {
		fail(c, http.StatusNotFound, "插件不存在")
		return
	}
	var req updatePluginReq
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		fail(c, http.StatusBadRequest, "缺少 enabled 参数")
		return
	}
	if p.Enabled != *req.Enabled {
		if err := h.db.Model(&p).Update("enabled", *req.Enabled).Error; err != nil {
			fail(c, http.StatusInternalServerError, "更新插件状态失败")
			return
		}
		action := "停用插件"
		if *req.Enabled {
			action = "启用插件"
		}
		writeAudit(c, h.db, action, p.Name, "插件标识："+p.Key)
		if err := h.db.First(&p, id).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取插件失败")
			return
		}
	}
	c.JSON(http.StatusOK, makePluginView(&p))
}

func (h *handler) deletePlugin(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var p model.Plugin
	if err := h.db.First(&p, id).Error; err != nil {
		fail(c, http.StatusNotFound, "插件不存在")
		return
	}
	if err := h.plugin.Uninstall(&p); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	writeAudit(c, h.db, "卸载插件", p.Name, fmt.Sprintf("插件标识：%s，版本：%s", p.Key, p.Version))
	c.JSON(http.StatusOK, gin.H{"message": "插件已卸载"})
}

type runPluginReq struct {
	ActionID string            `json:"action_id"`
	Params   map[string]string `json:"params"`
	HostIDs  []uint            `json:"host_ids"`
}

func (h *handler) runPlugin(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var p model.Plugin
	if err := h.db.First(&p, id).Error; err != nil {
		fail(c, http.StatusNotFound, "插件不存在")
		return
	}
	var req runPluginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	req.ActionID = strings.TrimSpace(req.ActionID)
	if req.ActionID == "" {
		fail(c, http.StatusBadRequest, "缺少 action_id")
		return
	}
	if p.Type == model.PluginTypeRemote && !h.requireHostIDsAction(c, req.HostIDs, model.HostActionExecute) {
		return
	}
	run, results, err := h.plugin.Run(&p, req.ActionID, req.Params, req.HostIDs, ctxUsername(c), ctxRole(c))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	writeAudit(c, h.db, "运行插件", p.Name+" / "+run.ActionName, fmt.Sprintf("目标数 %d，成功 %d，状态：%s", run.HostCount, run.SuccessCount, run.Status))
	c.JSON(http.StatusOK, makePluginRunDetail(run, results))
}

func (h *handler) listPluginRuns(c *gin.Context) {
	page, pageSize := parsePage(c)
	q := h.db.Model(&model.PluginRun{})
	if pidStr := strings.TrimSpace(c.Query("plugin_id")); pidStr != "" {
		if pid, err := strconv.ParseUint(pidStr, 10, 64); err == nil && pid > 0 {
			q = q.Where("plugin_id = ?", uint(pid))
		}
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询插件运行记录失败")
		return
	}
	items := make([]model.PluginRun, 0)
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询插件运行记录失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *handler) getPluginRun(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var run model.PluginRun
	if err := h.db.First(&run, id).Error; err != nil {
		fail(c, http.StatusNotFound, "插件运行记录不存在")
		return
	}
	c.JSON(http.StatusOK, makePluginRunDetail(&run, nil))
}
