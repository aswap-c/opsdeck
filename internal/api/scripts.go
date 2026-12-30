package api

import (
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

// normalizeScriptWorkDir 校验脚本的远程执行目录：留空表示默认 ~/opsdeck-scripts/<脚本ID>。
func normalizeScriptWorkDir(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "\r\n\x00\\") {
		return "", errors.New("执行目录不能包含换行、NUL 或反斜杠")
	}
	if len([]rune(p)) > 255 {
		return "", errors.New("执行目录过长（最多 255 个字符）")
	}
	if p == "~" {
		return "~", nil
	}
	if strings.HasPrefix(p, "~/") {
		rest := strings.TrimPrefix(p, "~/")
		clean := path.Clean(rest)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			return "", errors.New("~/ 后的执行目录必须位于用户主目录内")
		}
		return "~/" + clean, nil
	}
	if strings.HasPrefix(p, "/") {
		clean := path.Clean(p)
		if clean == "/" {
			return "", errors.New("执行目录不能为根目录 /")
		}
		return clean, nil
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("相对执行目录必须位于用户主目录内，不能包含 ..")
	}
	return clean, nil
}

type scriptStepReq struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type scriptReq struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Interpreter string          `json:"interpreter"`
	WorkDir     string          `json:"work_dir"`
	Steps       []scriptStepReq `json:"steps"`
}

func scriptAuditDetail(script *model.Script) string {
	dirPart := ""
	if strings.TrimSpace(script.WorkDir) != "" {
		dirPart = "，执行目录：" + script.WorkDir
	}
	return fmt.Sprintf("解释器：%s，%d 个步骤%s",
		service.ScriptInterpreterLabel(script.Interpreter), len(script.Steps), dirPart)
}

func normalizeScriptSteps(items []scriptStepReq) ([]model.ScriptStep, error) {
	if len(items) == 0 {
		return nil, errors.New("请至少填写一段脚本内容")
	}
	if len(items) > 50 {
		return nil, errors.New("脚本步骤不能超过 50 个")
	}
	steps := make([]model.ScriptStep, 0, len(items))
	for i, item := range items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = fmt.Sprintf("步骤 %d", i+1)
		}
		if len([]rune(name)) > 100 {
			return nil, fmt.Errorf("第 %d 步名称过长（最多 100 个字符）", i+1)
		}
		content := item.Content
		if strings.TrimSpace(content) == "" {
			return nil, fmt.Errorf("第 %d 步脚本内容不能为空", i+1)
		}
		if len([]rune(content)) > 50000 {
			return nil, fmt.Errorf("第 %d 步脚本内容过长（最多 50000 个字符）", i+1)
		}
		steps = append(steps, model.ScriptStep{Name: name, Content: content})
	}
	return steps, nil
}

// validateScriptReq 校验并规整脚本请求，返回可直接落库的字段。
func validateScriptReq(req *scriptReq) (*model.Script, string, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, "", errors.New("脚本名称不能为空")
	}
	if len([]rune(name)) > 128 {
		return nil, "", errors.New("脚本名称过长（最多 128 个字符）")
	}
	description := strings.TrimSpace(req.Description)
	if len([]rune(description)) > 255 {
		return nil, "", errors.New("脚本说明过长（最多 255 个字符）")
	}
	workDir, err := normalizeScriptWorkDir(req.WorkDir)
	if err != nil {
		return nil, "", err
	}
	interpreter, err := service.NormalizeScriptInterpreter(req.Interpreter)
	if err != nil {
		return nil, "", err
	}
	steps, err := normalizeScriptSteps(req.Steps)
	if err != nil {
		return nil, "", err
	}
	raw, err := service.EncodeScriptSteps(steps)
	if err != nil {
		return nil, "", errors.New("保存脚本内容失败")
	}
	script := &model.Script{
		Name:        name,
		Description: description,
		Interpreter: interpreter,
		WorkDir:     workDir,
		StepsJSON:   raw,
		Steps:       steps,
	}
	return script, name, nil
}

func (h *handler) scriptNameExists(name string, excludeID uint) bool {
	q := h.db.Model(&model.Script{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func (h *handler) listScripts(c *gin.Context) {
	items := make([]model.Script, 0)
	if err := h.db.Order("id DESC").Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询脚本失败")
		return
	}
	for i := range items {
		service.FillScript(&items[i])
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *handler) createScript(c *gin.Context) {
	var req scriptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	script, name, err := validateScriptReq(&req)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if h.scriptNameExists(name, 0) {
		fail(c, http.StatusConflict, "脚本名称已存在")
		return
	}
	script.Operator = ctxUsername(c)
	if err := h.db.Create(script).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建脚本失败")
		return
	}
	service.FillScript(script)
	writeAudit(c, h.db, "创建脚本", script.Name, scriptAuditDetail(script))
	c.JSON(http.StatusOK, script)
}

func (h *handler) updateScript(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var script model.Script
	if err := h.db.First(&script, id).Error; err != nil {
		fail(c, http.StatusNotFound, "脚本不存在")
		return
	}
	var req scriptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	updated, name, err := validateScriptReq(&req)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if h.scriptNameExists(name, script.ID) {
		fail(c, http.StatusConflict, "脚本名称已存在")
		return
	}
	script.Name = updated.Name
	script.Description = updated.Description
	script.Interpreter = updated.Interpreter
	script.WorkDir = updated.WorkDir
	script.StepsJSON = updated.StepsJSON
	if err := h.db.Save(&script).Error; err != nil {
		fail(c, http.StatusInternalServerError, "更新脚本失败")
		return
	}
	service.FillScript(&script)
	writeAudit(c, h.db, "编辑脚本", script.Name, scriptAuditDetail(&script))
	c.JSON(http.StatusOK, script)
}

func (h *handler) deleteScript(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var script model.Script
	if err := h.db.First(&script, id).Error; err != nil {
		fail(c, http.StatusNotFound, "脚本不存在")
		return
	}
	if err := h.db.Delete(&script).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除脚本失败")
		return
	}
	writeAudit(c, h.db, "删除脚本", script.Name, "删除脚本；历史执行记录保留")
	c.JSON(http.StatusOK, gin.H{"message": "脚本已删除"})
}

// scriptGroupHostIDs 返回分组（含全部子分组）下的 SSH 主机 ID。
func (h *handler) scriptGroupHostIDs(groupID uint) ([]uint, error) {
	var group model.HostGroup
	if err := h.db.First(&group, groupID).Error; err != nil {
		return nil, errors.New("目标分组不存在")
	}
	names := []string{group.Name}
	seen := map[uint]bool{group.ID: true}
	frontier := []uint{group.ID}
	for len(frontier) > 0 {
		var children []model.HostGroup
		if err := h.db.Where("parent_id IN ?", frontier).Find(&children).Error; err != nil {
			return nil, err
		}
		frontier = nil
		for _, ch := range children {
			if seen[ch.ID] {
				continue
			}
			seen[ch.ID] = true
			names = append(names, ch.Name)
			frontier = append(frontier, ch.ID)
		}
	}
	var ids []uint
	if err := h.db.Model(&model.Host{}).Where("group_name IN ? AND COALESCE(protocol, '') <> ?", names, model.ProtocolRDP).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, errors.New("目标分组下没有可执行的 SSH 主机")
	}
	return ids, nil
}

type scriptRunReq struct {
	ScriptID uint   `json:"script_id"`
	HostIDs  []uint `json:"host_ids"`
	GroupID  uint   `json:"group_id"`
}

func (h *handler) startScriptRun(c *gin.Context) {
	var req scriptRunReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if req.ScriptID == 0 {
		fail(c, http.StatusBadRequest, "请选择脚本")
		return
	}
	var script model.Script
	if err := h.db.First(&script, req.ScriptID).Error; err != nil {
		fail(c, http.StatusNotFound, "脚本不存在")
		return
	}
	ids := append([]uint{}, req.HostIDs...)
	if req.GroupID > 0 {
		groupIDs, err := h.scriptGroupHostIDs(req.GroupID)
		if err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
		ids = append(ids, groupIDs...)
	}
	if len(ids) == 0 {
		fail(c, http.StatusBadRequest, "请选择目标主机或分组")
		return
	}
	service.FillScript(&script)
	run, err := h.script.Start(&script, ids, ctxUsername(c))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	service.FillScriptRun(run)
	stepCount := 0
	if len(run.Results) > 0 {
		stepCount = len(run.Results[0].Steps)
	}
	writeAudit(c, h.db, "执行脚本", script.Name, fmt.Sprintf("执行 #%d，主机 %d 台，步骤 %d 个", run.ID, run.Total, stepCount))
	c.JSON(http.StatusOK, run)
}

func (h *handler) listScriptRuns(c *gin.Context) {
	page, pageSize := parsePage(c)
	q := h.db.Model(&model.ScriptRun{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := strings.TrimSpace(c.Query("search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("script_name LIKE ? OR operator LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询执行记录失败")
		return
	}
	items := make([]model.ScriptRun, 0)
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

func (h *handler) getScriptRun(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var run model.ScriptRun
	if err := h.db.First(&run, id).Error; err != nil {
		fail(c, http.StatusNotFound, "执行记录不存在")
		return
	}
	service.FillScriptRun(&run)
	c.JSON(http.StatusOK, run)
}

func (h *handler) deleteScriptRun(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var run model.ScriptRun
	if err := h.db.First(&run, id).Error; err != nil {
		fail(c, http.StatusNotFound, "执行记录不存在")
		return
	}
	if run.Status == model.ScriptStatusRunning {
		fail(c, http.StatusBadRequest, "执行中的执行记录不能删除")
		return
	}
	if err := h.db.Delete(&run).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除执行记录失败")
		return
	}
	writeAudit(c, h.db, "删除执行记录", fmt.Sprintf("执行 #%d", id), "脚本："+truncate(run.ScriptName, 100))
	c.JSON(http.StatusOK, gin.H{"message": "执行记录已删除"})
}
