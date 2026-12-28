package api

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

const (
	maxDeployFileBytes         = 10 << 20
	maxDeployTemplateFileBytes = 20 << 20
	maxDeployTemplateFiles     = 20
)

// normalizeDeployFilePath 校验模板内文件/挂载源文件的相对路径，禁止绝对路径和 .. 越界。
func normalizeDeployFilePath(raw string) (string, error) {
	p := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	if p == "" {
		return "", errors.New("文件路径不能为空")
	}
	if strings.ContainsAny(p, "\x00\r\n") {
		return "", errors.New("文件路径不能包含换行或控制字符")
	}
	clean := path.Clean(p)
	if clean == "." || clean == "/" || strings.HasPrefix(clean, "/") {
		return "", errors.New("文件路径必须是模板内的相对路径（不能以 / 开头）")
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("文件路径不能包含上级目录（..）")
	}
	if len([]rune(clean)) > 255 {
		return "", errors.New("文件路径过长（最多 255 个字符）")
	}
	return clean, nil
}

// normalizeDeployWorkDir 校验模板的远程部署目录：留空表示默认 ~/opsdeck-deploy/<模板ID>。
func normalizeDeployWorkDir(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "\r\n\x00\\") {
		return "", errors.New("部署目录不能包含换行、NUL 或反斜杠")
	}
	if len([]rune(p)) > 255 {
		return "", errors.New("部署目录过长（最多 255 个字符）")
	}
	if p == "~" {
		return "~", nil
	}
	if strings.HasPrefix(p, "~/") {
		rest := strings.TrimPrefix(p, "~/")
		clean := path.Clean(rest)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			return "", errors.New("~/ 后的部署目录必须位于用户主目录内")
		}
		return "~/" + clean, nil
	}
	if strings.HasPrefix(p, "/") {
		clean := path.Clean(p)
		if clean == "/" {
			return "", errors.New("部署目录不能为根目录 /")
		}
		return clean, nil
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("相对部署目录必须位于用户主目录内，不能包含 ..")
	}
	return clean, nil
}

type deployStepReq struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}

type deployTemplateReq struct {
	Name             string               `json:"name"`
	Description      string               `json:"description"`
	Type             string               `json:"type"`
	WorkDir          string               `json:"work_dir"`
	Steps            []deployStepReq      `json:"steps"`
	ComposeAction    string               `json:"compose_action"`
	ComposeProject   string               `json:"compose_project"`
	ComposeFile      string               `json:"compose_file"`
	ComposeExtraArgs string               `json:"compose_extra_args"`
	ComposeMounts    []model.ComposeMount `json:"compose_mounts"`
}

var composeProjectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
var composeServicePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

const maxComposeMounts = 20

func normalizeMountHostPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", errors.New("宿主机路径不能为空")
	}
	if strings.ContainsAny(p, ":\r\n\x00") {
		return "", errors.New("宿主机路径不能包含冒号或换行")
	}
	if strings.HasPrefix(p, "/") {
		clean := path.Clean(p)
		if clean == "/" {
			return "", errors.New("宿主机路径不能为根目录")
		}
		return clean, nil
	}
	rel := strings.TrimPrefix(p, "./")
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("相对路径必须位于远程工作目录内（如 ./conf 或 conf/app.conf）")
	}
	return "./" + clean, nil
}

func normalizeMountContainerPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", errors.New("容器路径不能为空")
	}
	if strings.ContainsAny(p, ":\r\n\x00") {
		return "", errors.New("容器路径不能包含冒号或换行")
	}
	if !strings.HasPrefix(p, "/") {
		return "", errors.New("容器路径必须是绝对路径（以 / 开头）")
	}
	clean := path.Clean(p)
	if clean == "/" {
		return "", errors.New("容器路径不能为根目录")
	}
	return clean, nil
}

// normalizeComposeMounts 校验并规整 Docker Compose 模板的挂载配置；shell 类型返回空列表。
func normalizeComposeMounts(tplType string, items []model.ComposeMount) ([]model.ComposeMount, error) {
	if tplType != model.DeployTypeCompose {
		return make([]model.ComposeMount, 0), nil
	}
	if len(items) > maxComposeMounts {
		return nil, fmt.Errorf("挂载配置不能超过 %d 项", maxComposeMounts)
	}
	out := make([]model.ComposeMount, 0, len(items))
	seen := make(map[string]bool)
	for i, raw := range items {
		prefix := fmt.Sprintf("第 %d 项挂载：", i+1)
		kind := strings.ToLower(strings.TrimSpace(raw.Kind))
		if kind == "" {
			kind = model.ComposeMountDir
		}
		if kind != model.ComposeMountDir && kind != model.ComposeMountFile {
			return nil, errors.New(prefix + "挂载类型仅支持目录（dir）或文件（file）")
		}
		svc := strings.TrimSpace(raw.Service)
		if svc == "" {
			return nil, errors.New(prefix + "请填写服务名（Compose 文件中的服务名，如 web）")
		}
		if !composeServicePattern.MatchString(svc) {
			return nil, errors.New(prefix + "服务名只能包含字母、数字、. _ -，且以字母或数字开头（最多 64 个字符）")
		}
		hostPath, err := normalizeMountHostPath(raw.HostPath)
		if err != nil {
			return nil, errors.New(prefix + err.Error())
		}
		containerPath, err := normalizeMountContainerPath(raw.ContainerPath)
		if err != nil {
			return nil, errors.New(prefix + err.Error())
		}
		key := svc + ":" + containerPath
		if seen[key] {
			return nil, errors.New(prefix + "同一服务的容器路径重复：" + containerPath)
		}
		seen[key] = true
		sourceFile := ""
		if kind == model.ComposeMountFile {
			sourceFile = strings.TrimSpace(raw.SourceFile)
			if sourceFile != "" {
				normalized, err := normalizeDeployFilePath(sourceFile)
				if err != nil {
					return nil, errors.New(prefix + "源模板文件路径无效：" + err.Error())
				}
				sourceFile = normalized
			}
		}
		out = append(out, model.ComposeMount{
			Kind:          kind,
			Service:       svc,
			HostPath:      hostPath,
			ContainerPath: containerPath,
			ReadOnly:      raw.ReadOnly,
			SourceFile:    sourceFile,
		})
	}
	return out, nil
}

// normalizeComposeSettings 校验并规整 docker-compose 类型模板的扩展配置；shell 类型返回空值。
func normalizeComposeSettings(req *deployTemplateReq, tplType string) (action, project, file, extra string, err error) {
	if tplType != model.DeployTypeCompose {
		return "", "", "", "", nil
	}
	action = strings.TrimSpace(req.ComposeAction)
	if action == "" {
		action = model.ComposeActionUp
	}
	switch action {
	case model.ComposeActionUp, model.ComposeActionUpBuild, model.ComposeActionPullUp, model.ComposeActionUpForce, model.ComposeActionRestart, model.ComposeActionDown:
	default:
		return "", "", "", "", errors.New("不支持的 Docker Compose 操作")
	}

	project = strings.TrimSpace(req.ComposeProject)
	if project != "" && !composeProjectPattern.MatchString(project) {
		return "", "", "", "", errors.New("Compose 项目名只能包含小写字母、数字、- 和 _，以字母或数字开头，最多 63 个字符")
	}

	file = strings.TrimSpace(req.ComposeFile)
	if file != "" {
		normalized, err := normalizeDeployFilePath(file)
		if err != nil {
			return "", "", "", "", errors.New("Compose 文件路径无效：" + err.Error())
		}
		if normalized == service.ComposeOverrideFileName {
			return "", "", "", "", errors.New("Compose 文件名不能使用系统保留名 " + service.ComposeOverrideFileName)
		}
		file = normalized
	}

	if strings.ContainsAny(req.ComposeExtraArgs, "\r\n") {
		return "", "", "", "", errors.New("Compose 额外参数不能包含换行")
	}
	extra = strings.Join(strings.Fields(req.ComposeExtraArgs), " ")
	if len([]rune(extra)) > 255 {
		return "", "", "", "", errors.New("Compose 额外参数过长（最多 255 个字符）")
	}
	return action, project, file, extra, nil
}

func deployTemplateAuditDetail(tpl *model.DeployTemplate) string {
	dirPart := ""
	if strings.TrimSpace(tpl.WorkDir) != "" {
		dirPart = "，部署目录：" + tpl.WorkDir
	}
	if tpl.Type == model.DeployTypeCompose {
		detail := fmt.Sprintf("类型：%s，操作：%s%s", tpl.Type, service.ComposeActionLabel(tpl.ComposeAction), dirPart)
		if tpl.ComposeProject != "" {
			detail += "，项目名：" + tpl.ComposeProject
		}
		if len(tpl.ComposeMounts) > 0 {
			detail += fmt.Sprintf("，挂载 %d 项", len(tpl.ComposeMounts))
		}
		return detail
	}
	return fmt.Sprintf("类型：%s，%d 个步骤%s", tpl.Type, len(tpl.Steps), dirPart)
}

func normalizeDeployType(raw string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		t = model.DeployTypeShell
	}
	switch t {
	case model.DeployTypeShell, model.DeployTypeCompose:
		return t, nil
	default:
		return "", errors.New("部署模板类型仅支持 shell 或 docker-compose")
	}
}

func normalizeDeploySteps(items []deployStepReq) ([]model.DeployStep, error) {
	if len(items) == 0 {
		return nil, errors.New("请至少添加一个部署步骤")
	}
	if len(items) > 50 {
		return nil, errors.New("部署步骤不能超过 50 个")
	}
	steps := make([]model.DeployStep, 0, len(items))
	for i, item := range items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = fmt.Sprintf("步骤 %d", i+1)
		}
		if len([]rune(name)) > 100 {
			return nil, fmt.Errorf("第 %d 步名称过长（最多 100 个字符）", i+1)
		}
		command := strings.TrimSpace(item.Command)
		if command == "" {
			return nil, fmt.Errorf("第 %d 步命令不能为空", i+1)
		}
		if len([]rune(command)) > 50000 {
			return nil, fmt.Errorf("第 %d 步命令过长（最多 50000 个字符）", i+1)
		}
		steps = append(steps, model.DeployStep{Name: name, Command: command})
	}
	return steps, nil
}

func (h *handler) deployTemplateNameExists(name string, excludeID uint) bool {
	q := h.db.Model(&model.DeployTemplate{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func (h *handler) loadDeployFilesMeta(templateID uint) []model.DeployFileMeta {
	files := make([]model.DeployTemplateFile, 0)
	_ = h.db.Select("id", "template_id", "name", "size", "sha256", "created_at").
		Where("template_id = ?", templateID).
		Order("name ASC").
		Find(&files).Error
	out := make([]model.DeployFileMeta, 0, len(files))
	for _, f := range files {
		out = append(out, model.DeployFileMeta{
			ID:        f.ID,
			Name:      f.Name,
			Size:      f.Size,
			SHA256:    f.SHA256,
			CreatedAt: f.CreatedAt,
		})
	}
	return out
}

func (h *handler) fillDeployTemplateOut(tpl *model.DeployTemplate) {
	service.FillDeployTemplate(tpl)
	tpl.Files = h.loadDeployFilesMeta(tpl.ID)
}

func (h *handler) listDeployTemplates(c *gin.Context) {
	items := make([]model.DeployTemplate, 0)
	if err := h.db.Order("id DESC").Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询部署模板失败")
		return
	}
	for i := range items {
		h.fillDeployTemplateOut(&items[i])
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *handler) createDeployTemplate(c *gin.Context) {
	var req deployTemplateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		fail(c, http.StatusBadRequest, "模板名称不能为空")
		return
	}
	if len([]rune(name)) > 128 {
		fail(c, http.StatusBadRequest, "模板名称过长（最多 128 个字符）")
		return
	}
	description := strings.TrimSpace(req.Description)
	if len([]rune(description)) > 255 {
		fail(c, http.StatusBadRequest, "模板说明过长（最多 255 个字符）")
		return
	}
	workDir, err := normalizeDeployWorkDir(req.WorkDir)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	tplType, err := normalizeDeployType(req.Type)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	steps := make([]model.DeployStep, 0)
	if tplType == model.DeployTypeShell {
		steps, err = normalizeDeploySteps(req.Steps)
		if err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
	}
	composeAction, composeProject, composeFile, composeExtra, err := normalizeComposeSettings(&req, tplType)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	mounts, err := normalizeComposeMounts(tplType, req.ComposeMounts)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	mountsRaw, err := service.EncodeComposeMounts(mounts)
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存挂载配置失败")
		return
	}
	raw, err := service.EncodeDeploySteps(steps)
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存部署步骤失败")
		return
	}
	if h.deployTemplateNameExists(name, 0) {
		fail(c, http.StatusConflict, "模板名称已存在")
		return
	}
	tpl := &model.DeployTemplate{
		Name:              name,
		Description:       description,
		Type:              tplType,
		WorkDir:           workDir,
		ComposeAction:     composeAction,
		ComposeProject:    composeProject,
		ComposeFile:       composeFile,
		ComposeExtraArgs:  composeExtra,
		ComposeMountsJSON: mountsRaw,
		StepsJSON:         raw,
		Operator:          ctxUsername(c),
	}
	if err := h.db.Create(tpl).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建部署模板失败")
		return
	}
	h.fillDeployTemplateOut(tpl)
	writeAudit(c, h.db, "创建部署模板", tpl.Name, deployTemplateAuditDetail(tpl))
	c.JSON(http.StatusOK, tpl)
}

func (h *handler) updateDeployTemplate(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var tpl model.DeployTemplate
	if err := h.db.First(&tpl, id).Error; err != nil {
		fail(c, http.StatusNotFound, "部署模板不存在")
		return
	}
	var req deployTemplateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		fail(c, http.StatusBadRequest, "模板名称不能为空")
		return
	}
	if len([]rune(name)) > 128 {
		fail(c, http.StatusBadRequest, "模板名称过长（最多 128 个字符）")
		return
	}
	description := strings.TrimSpace(req.Description)
	if len([]rune(description)) > 255 {
		fail(c, http.StatusBadRequest, "模板说明过长（最多 255 个字符）")
		return
	}
	workDir, err := normalizeDeployWorkDir(req.WorkDir)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	tplType, err := normalizeDeployType(req.Type)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	steps := make([]model.DeployStep, 0)
	if tplType == model.DeployTypeShell {
		steps, err = normalizeDeploySteps(req.Steps)
		if err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
	}
	composeAction, composeProject, composeFile, composeExtra, err := normalizeComposeSettings(&req, tplType)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	mounts, err := normalizeComposeMounts(tplType, req.ComposeMounts)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	mountsRaw, err := service.EncodeComposeMounts(mounts)
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存挂载配置失败")
		return
	}
	raw, err := service.EncodeDeploySteps(steps)
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存部署步骤失败")
		return
	}
	if h.deployTemplateNameExists(name, tpl.ID) {
		fail(c, http.StatusConflict, "模板名称已存在")
		return
	}
	tpl.Name = name
	tpl.Description = description
	tpl.Type = tplType
	tpl.WorkDir = workDir
	tpl.ComposeAction = composeAction
	tpl.ComposeProject = composeProject
	tpl.ComposeFile = composeFile
	tpl.ComposeExtraArgs = composeExtra
	tpl.ComposeMountsJSON = mountsRaw
	tpl.StepsJSON = raw
	if err := h.db.Save(&tpl).Error; err != nil {
		fail(c, http.StatusInternalServerError, "更新部署模板失败")
		return
	}
	h.fillDeployTemplateOut(&tpl)
	writeAudit(c, h.db, "编辑部署模板", tpl.Name, deployTemplateAuditDetail(&tpl))
	c.JSON(http.StatusOK, tpl)
}

func (h *handler) deleteDeployTemplate(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var tpl model.DeployTemplate
	if err := h.db.First(&tpl, id).Error; err != nil {
		fail(c, http.StatusNotFound, "部署模板不存在")
		return
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("template_id = ?", tpl.ID).Delete(&model.DeployTemplateFile{}).Error; err != nil {
			return err
		}
		return tx.Delete(&tpl).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除部署模板失败")
		return
	}
	writeAudit(c, h.db, "删除部署模板", tpl.Name, "删除部署模板及其附带文件")
	c.JSON(http.StatusOK, gin.H{"message": "部署模板已删除"})
}

func (h *handler) uploadDeployTemplateFile(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var tpl model.DeployTemplate
	if err := h.db.First(&tpl, id).Error; err != nil {
		fail(c, http.StatusNotFound, "部署模板不存在")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDeployFileBytes+(1<<20))
	fileHeader, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "请选择要上传的文件（单个文件不超过 10 MiB）")
		return
	}
	rawPath := strings.TrimSpace(c.PostForm("path"))
	if rawPath == "" {
		rawPath = path.Base(strings.ReplaceAll(fileHeader.Filename, "\\", "/"))
	}
	name, err := normalizeDeployFilePath(rawPath)
	if err != nil {
		fail(c, http.StatusBadRequest, "文件路径无效："+err.Error())
		return
	}
	if name == service.ComposeOverrideFileName {
		fail(c, http.StatusBadRequest, "「"+name+"」为系统保留文件名（挂载配置自动生成的 override 文件），请重命名后再上传")
		return
	}
	if fileHeader.Size > maxDeployFileBytes {
		fail(c, http.StatusBadRequest, "单个文件不能超过 10 MiB")
		return
	}
	existing := make([]model.DeployTemplateFile, 0)
	if err := h.db.Select("id", "name", "size").Where("template_id = ?", tpl.ID).Find(&existing).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询模板文件失败")
		return
	}
	if len(existing) >= maxDeployTemplateFiles {
		fail(c, http.StatusBadRequest, fmt.Sprintf("每个模板最多上传 %d 个文件", maxDeployTemplateFiles))
		return
	}
	var totalSize int64
	for _, f := range existing {
		if f.Name == name {
			fail(c, http.StatusConflict, "同名文件已存在，请先删除后再上传")
			return
		}
		totalSize += f.Size
	}

	src, err := fileHeader.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	defer src.Close()
	content, err := io.ReadAll(io.LimitReader(src, maxDeployFileBytes+1))
	if err != nil {
		fail(c, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	if len(content) > maxDeployFileBytes {
		fail(c, http.StatusBadRequest, "单个文件不能超过 10 MiB")
		return
	}
	if totalSize+int64(len(content)) > maxDeployTemplateFileBytes {
		fail(c, http.StatusBadRequest, "单个模板的文件总大小不能超过 20 MiB")
		return
	}
	sum := sha256.Sum256(content)
	rec := &model.DeployTemplateFile{
		TemplateID: tpl.ID,
		Name:       name,
		Size:       int64(len(content)),
		SHA256:     fmt.Sprintf("%x", sum),
		Content:    content,
	}
	if err := h.db.Create(rec).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存文件失败")
		return
	}
	writeAudit(c, h.db, "上传部署文件", tpl.Name, fmt.Sprintf("%s（%d 字节）", rec.Name, rec.Size))
	c.JSON(http.StatusOK, model.DeployFileMeta{
		ID:        rec.ID,
		Name:      rec.Name,
		Size:      rec.Size,
		SHA256:    rec.SHA256,
		CreatedAt: rec.CreatedAt,
	})
}

func (h *handler) deleteDeployTemplateFile(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	fileID, err := parseUintParam(c, "fileId")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var tpl model.DeployTemplate
	if err := h.db.First(&tpl, id).Error; err != nil {
		fail(c, http.StatusNotFound, "部署模板不存在")
		return
	}
	var rec model.DeployTemplateFile
	if err := h.db.Select("id", "template_id", "name", "size").
		Where("id = ? AND template_id = ?", fileID, tpl.ID).
		First(&rec).Error; err != nil {
		fail(c, http.StatusNotFound, "模板文件不存在")
		return
	}
	if err := h.db.Delete(&rec).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除模板文件失败")
		return
	}
	writeAudit(c, h.db, "删除部署文件", tpl.Name, rec.Name)
	c.JSON(http.StatusOK, gin.H{"message": "文件已删除"})
}

func (h *handler) deployGroupHostIDs(groupID uint) ([]uint, error) {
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
		return nil, errors.New("目标分组下没有主机")
	}
	return ids, nil
}

type deployRunReq struct {
	TemplateID uint   `json:"template_id"`
	HostIDs    []uint `json:"host_ids"`
	GroupID    uint   `json:"group_id"`
}

func (h *handler) startDeployRun(c *gin.Context) {
	var req deployRunReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if req.TemplateID == 0 {
		fail(c, http.StatusBadRequest, "请选择部署模板")
		return
	}
	var tpl model.DeployTemplate
	if err := h.db.First(&tpl, req.TemplateID).Error; err != nil {
		fail(c, http.StatusNotFound, "部署模板不存在")
		return
	}
	ids := append([]uint{}, req.HostIDs...)
	if req.GroupID > 0 {
		groupIDs, err := h.deployGroupHostIDs(req.GroupID)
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
	if !h.requireHostIDsAction(c, ids, model.HostActionExecute) {
		return
	}
	run, err := h.deploy.Start(&tpl, ids, ctxUsername(c))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	service.FillDeployRun(run)
	stepCount := 0
	if len(run.Results) > 0 {
		stepCount = len(run.Results[0].Steps)
	}
	writeAudit(c, h.db, "一键部署", tpl.Name, fmt.Sprintf("类型：%s，执行 #%d，主机 %d 台，步骤 %d 个", service.DeployTemplateType(&tpl), run.ID, run.Total, stepCount))
	c.JSON(http.StatusOK, run)
}

func (h *handler) listDeployRuns(c *gin.Context) {
	page, pageSize := parsePage(c)
	q := h.db.Model(&model.DeployRun{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := strings.TrimSpace(c.Query("search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("template_name LIKE ? OR operator LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询部署记录失败")
		return
	}
	items := make([]model.DeployRun, 0)
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询部署记录失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *handler) getDeployRun(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var run model.DeployRun
	if err := h.db.First(&run, id).Error; err != nil {
		fail(c, http.StatusNotFound, "部署记录不存在")
		return
	}
	service.FillDeployRun(&run)
	c.JSON(http.StatusOK, run)
}

func (h *handler) deleteDeployRun(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var run model.DeployRun
	if err := h.db.First(&run, id).Error; err != nil {
		fail(c, http.StatusNotFound, "部署记录不存在")
		return
	}
	if run.Status == model.DeployRunning {
		fail(c, http.StatusBadRequest, "执行中的部署记录不能删除")
		return
	}
	if err := h.db.Delete(&run).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除部署记录失败")
		return
	}
	writeAudit(c, h.db, "删除部署记录", fmt.Sprintf("部署 #%d", id), "模板："+truncate(run.TemplateName, 100))
	c.JSON(http.StatusOK, gin.H{"message": "部署记录已删除"})
}
