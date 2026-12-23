package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"gorm.io/gorm"

	"opsplatform/internal/model"
)

const (
	deployStepTimeout    = 10 * time.Minute
	maxDeployOutputRunes = 50000
	deployWorkDirBase    = "opsdeck-deploy"
)

var deployFileRefRe = regexp.MustCompile(`\{\{file:([^}]+)\}\}`)

// DeployService 负责一键部署：按模板步骤逐台主机顺序执行，主机之间并发。
type DeployService struct {
	db      *gorm.DB
	key     []byte
	dialer  *HostDialer
	timeout time.Duration
}

func NewDeployService(db *gorm.DB, key []byte) *DeployService {
	return &DeployService{db: db, key: key, dialer: NewHostDialer(db, key), timeout: deployStepTimeout}
}

// DeployTemplateType 返回模板类型，历史数据缺省按 shell 处理。
func DeployTemplateType(tpl *model.DeployTemplate) string {
	if tpl != nil {
		if t := strings.TrimSpace(tpl.Type); t != "" {
			return t
		}
	}
	return model.DeployTypeShell
}

// ParseDeploySteps 解析模板中的步骤 JSON。
func ParseDeploySteps(tpl *model.DeployTemplate) []model.DeployStep {
	steps := make([]model.DeployStep, 0)
	if tpl == nil || strings.TrimSpace(tpl.StepsJSON) == "" {
		return steps
	}
	if err := json.Unmarshal([]byte(tpl.StepsJSON), &steps); err != nil {
		return []model.DeployStep{}
	}
	return steps
}

// EncodeDeploySteps 将步骤序列化为 JSON 字符串。
func EncodeDeploySteps(steps []model.DeployStep) (string, error) {
	raw, err := json.Marshal(steps)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// FillDeployTemplate 解析模板步骤供接口返回。
func FillDeployTemplate(tpl *model.DeployTemplate) {
	if tpl == nil {
		return
	}
	if strings.TrimSpace(tpl.Type) == "" {
		tpl.Type = model.DeployTypeShell
	}
	if tpl.Type == model.DeployTypeCompose && strings.TrimSpace(tpl.ComposeAction) == "" {
		tpl.ComposeAction = model.ComposeActionUp
	}
	tpl.Steps = ParseDeploySteps(tpl)
	tpl.StepCount = len(tpl.Steps)
	tpl.ComposeMounts = ParseComposeMounts(tpl)
	if tpl.Files == nil {
		tpl.Files = make([]model.DeployFileMeta, 0)
	}
}

// ComposeOverrideFileName 是由挂载配置生成的 override 文件名（模板文件的系统保留名）。
const ComposeOverrideFileName = "docker-compose.opsdeck.yml"

// ParseComposeMounts 解析模板中的挂载配置 JSON。
func ParseComposeMounts(tpl *model.DeployTemplate) []model.ComposeMount {
	mounts := make([]model.ComposeMount, 0)
	if tpl == nil || strings.TrimSpace(tpl.ComposeMountsJSON) == "" {
		return mounts
	}
	if err := json.Unmarshal([]byte(tpl.ComposeMountsJSON), &mounts); err != nil {
		return []model.ComposeMount{}
	}
	return mounts
}

// EncodeComposeMounts 将挂载配置序列化为 JSON 字符串。
func EncodeComposeMounts(mounts []model.ComposeMount) (string, error) {
	if mounts == nil {
		mounts = make([]model.ComposeMount, 0)
	}
	raw, err := json.Marshal(mounts)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ComposeActionLabel 返回 Compose 操作的展示名称。
func ComposeActionLabel(action string) string {
	switch action {
	case model.ComposeActionUpBuild:
		return "构建镜像并启动"
	case model.ComposeActionPullUp:
		return "拉取镜像并启动"
	case model.ComposeActionUpForce:
		return "强制重建并启动"
	case model.ComposeActionRestart:
		return "重启服务"
	case model.ComposeActionDown:
		return "停止并移除"
	default:
		return "启动 / 更新"
	}
}

// ComposeProjectName 返回实际的 Compose 项目名；未配置时按模板 ID 生成稳定默认值。
func ComposeProjectName(tpl *model.DeployTemplate) string {
	if tpl != nil {
		if p := strings.TrimSpace(tpl.ComposeProject); p != "" {
			return p
		}
	}
	if tpl == nil {
		return "opsdeck"
	}
	return "opsdeck-" + strconv.FormatUint(uint64(tpl.ID), 10)
}

// ParseDeployResults 解析部署记录中的主机结果 JSON。
func ParseDeployResults(run *model.DeployRun) []model.DeployHostResult {
	results := make([]model.DeployHostResult, 0)
	if run == nil || strings.TrimSpace(run.ResultsJSON) == "" {
		return results
	}
	if err := json.Unmarshal([]byte(run.ResultsJSON), &results); err != nil {
		return []model.DeployHostResult{}
	}
	return results
}

// FillDeployRun 解析部署结果供接口返回。
func FillDeployRun(run *model.DeployRun) {
	if run == nil {
		return
	}
	run.Results = ParseDeployResults(run)
}

func truncateDeployOutput(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "\n…（输出已截断）"
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// detectComposeFile 确定主 Compose 文件：
// 优先使用模板指定的文件名；未指定时优先标准文件名，否则要求仅有一个 YAML 文件。
func detectComposeFile(files []model.DeployTemplateFile, specified string) (string, error) {
	if specified = strings.TrimSpace(specified); specified != "" {
		for _, f := range files {
			if f.Name == specified {
				return f.Name, nil
			}
		}
		return "", fmt.Errorf("模板指定的 Compose 文件「%s」不存在，请重新上传或修改模板配置", specified)
	}
	preferred := []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"}
	for _, want := range preferred {
		for _, f := range files {
			if strings.EqualFold(f.Name, want) {
				return f.Name, nil
			}
		}
	}
	var candidates []string
	for _, f := range files {
		ext := strings.ToLower(path.Ext(f.Name))
		if ext == ".yml" || ext == ".yaml" {
			candidates = append(candidates, f.Name)
		}
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	if len(candidates) > 1 {
		return "", errors.New("检测到多个 YAML 文件，请在模板中指定 Compose 文件名")
	}
	return "", errors.New("Docker Compose 模板需要上传 docker-compose.yml（或 compose.yml 等），请在模板中指定 Compose 文件路径或上传标准命名的文件")
}

func normalizeComposeAction(action string) string {
	switch strings.TrimSpace(action) {
	case model.ComposeActionUp, model.ComposeActionUpBuild, model.ComposeActionPullUp, model.ComposeActionUpForce, model.ComposeActionRestart, model.ComposeActionDown:
		return strings.TrimSpace(action)
	default:
		return model.ComposeActionUp
	}
}

// buildComposeCommand 生成 compose 执行命令：先自动探测 docker compose / docker-compose，
// 再在远程工作目录（由调用方 cd 进入）执行指定操作。
func buildComposeCommand(tpl *model.DeployTemplate, composeFile, projectName, overrideFile string) (string, error) {
	action := normalizeComposeAction(tpl.ComposeAction)
	extra := strings.Join(strings.Fields(tpl.ComposeExtraArgs), " ")
	fileArg := "-f " + shellQuote(composeFile)
	if strings.TrimSpace(overrideFile) != "" {
		fileArg += " -f " + shellQuote(overrideFile)
	}
	projArg := "-p " + shellQuote(projectName)
	// 固定相对路径基准为远程工作目录，保证模板文件、挂载路径与 Compose 相对路径一致。
	call := "compose --project-directory . " + fileArg + " " + projArg

	var runPart string
	switch action {
	case model.ComposeActionUpBuild:
		runPart = "up -d --build"
	case model.ComposeActionUpForce:
		runPart = "up -d --force-recreate"
	case model.ComposeActionRestart:
		runPart = "restart"
	case model.ComposeActionDown:
		runPart = "down"
	default:
		runPart = "up -d"
	}
	if extra != "" {
		runPart += " " + extra
	}

	main := call + " " + runPart
	if action == model.ComposeActionPullUp {
		main = call + " pull && " + call + " " + runPart
	}

	prefix := "if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then " +
		"compose() { docker compose \"$@\"; }; " +
		"elif command -v docker-compose >/dev/null 2>&1; then " +
		"compose() { docker-compose \"$@\"; }; " +
		"else echo '未检测到 Docker Compose（需要 docker compose 或 docker-compose），请先在目标主机安装 Docker' >&2; exit 1; fi"
	return prefix + "\n" + main, nil
}

func validateDeployFileRefs(steps []model.DeployStep, files []model.DeployTemplateFile) error {
	names := make(map[string]bool, len(files))
	for _, f := range files {
		names[f.Name] = true
	}
	for i, st := range steps {
		for _, m := range deployFileRefRe.FindAllStringSubmatch(st.Command, -1) {
			if !names[m[1]] {
				return fmt.Errorf("第 %d 步（%s）引用了不存在的文件：%s", i+1, st.Name, m[1])
			}
		}
	}
	return nil
}

func resolveDeployCommand(command, workdir string, files []model.DeployTemplateFile) string {
	cmd := strings.ReplaceAll(command, "{{dir}}", workdir)
	names := make(map[string]bool, len(files))
	for _, f := range files {
		names[f.Name] = true
	}
	return deployFileRefRe.ReplaceAllStringFunc(cmd, func(token string) string {
		m := deployFileRefRe.FindStringSubmatch(token)
		if len(m) < 2 || !names[m[1]] {
			return token
		}
		return path.Join(workdir, m[1])
	})
}

// composeMountPrep 描述部署前需要在目标主机上准备的挂载目录或文件。
type composeMountPrep struct {
	Kind       string
	HostPath   string
	SourceFile string
}

// resolveComposeMountTarget 将挂载宿主机路径解析为远程绝对路径：绝对路径保持不变，相对路径基于远程工作目录。
func resolveComposeMountTarget(workdir, hostPath string) string {
	if strings.HasPrefix(hostPath, "/") {
		return path.Clean(hostPath)
	}
	return path.Join(workdir, strings.TrimPrefix(hostPath, "./"))
}

// buildComposeOverrideYAML 根据挂载配置生成 Compose override 文件，按服务分组注入 volumes。
func buildComposeOverrideYAML(mounts []model.ComposeMount) []byte {
	var order []string
	groups := make(map[string][]model.ComposeMount)
	for _, m := range mounts {
		if _, ok := groups[m.Service]; !ok {
			order = append(order, m.Service)
		}
		groups[m.Service] = append(groups[m.Service], m)
	}
	var b strings.Builder
	b.WriteString("# Generated by OpsDeck from Docker Compose template mount settings\n")
	b.WriteString("services:\n")
	for _, svc := range order {
		b.WriteString("  " + svc + ":\n")
		b.WriteString("    volumes:\n")
		for _, m := range groups[svc] {
			spec := m.HostPath + ":" + m.ContainerPath
			if m.ReadOnly {
				spec += ":ro"
			}
			b.WriteString("      - " + strconv.Quote(spec) + "\n")
		}
	}
	return []byte(b.String())
}

type deployRuntime struct {
	Steps      []model.DeployStep
	ExtraFiles []model.DeployTemplateFile
	PrepMounts []composeMountPrep
}

func buildDeployRuntime(tpl *model.DeployTemplate, files []model.DeployTemplateFile) (*deployRuntime, error) {
	rt := &deployRuntime{Steps: make([]model.DeployStep, 0)}
	switch DeployTemplateType(tpl) {
	case model.DeployTypeCompose:
		compose, err := detectComposeFile(files, tpl.ComposeFile)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if f.Name == ComposeOverrideFileName {
				return nil, fmt.Errorf("模板文件不能命名为 %s（系统保留名），请重命名后再部署", ComposeOverrideFileName)
			}
		}
		mounts := ParseComposeMounts(tpl)
		if len(mounts) == 0 && len(tpl.ComposeMounts) > 0 {
			mounts = tpl.ComposeMounts
		}
		overrideName := ""
		if len(mounts) > 0 {
			fileNames := make(map[string]bool, len(files))
			for _, f := range files {
				fileNames[f.Name] = true
			}
			preps := make([]composeMountPrep, 0, len(mounts))
			for _, m := range mounts {
				if m.Kind == model.ComposeMountFile && strings.TrimSpace(m.SourceFile) != "" && !fileNames[m.SourceFile] {
					return nil, fmt.Errorf("挂载配置引用的模板文件「%s」不存在，请重新上传或修改模板", m.SourceFile)
				}
				preps = append(preps, composeMountPrep{Kind: m.Kind, HostPath: m.HostPath, SourceFile: m.SourceFile})
			}
			rt.PrepMounts = preps
			rt.ExtraFiles = append(rt.ExtraFiles, model.DeployTemplateFile{
				Name:    ComposeOverrideFileName,
				Content: buildComposeOverrideYAML(mounts),
			})
			overrideName = ComposeOverrideFileName
		}
		action := normalizeComposeAction(tpl.ComposeAction)
		cmd, err := buildComposeCommand(tpl, compose, ComposeProjectName(tpl), overrideName)
		if err != nil {
			return nil, err
		}
		rt.Steps = append(rt.Steps, model.DeployStep{Name: "Docker Compose · " + ComposeActionLabel(action), Command: cmd})
		return rt, nil
	case model.DeployTypeShell:
		steps := ParseDeploySteps(tpl)
		if len(steps) == 0 {
			return nil, errors.New("部署模板没有可执行的步骤")
		}
		if err := validateDeployFileRefs(steps, files); err != nil {
			return nil, err
		}
		rt.Steps = steps
		return rt, nil
	default:
		return nil, errors.New("不支持的部署模板类型")
	}
}

// Start 创建部署记录并异步执行模板步骤。主机会先按 ID 去重并校验存在。
func (s *DeployService) Start(tpl *model.DeployTemplate, hostIDs []uint, operator string) (*model.DeployRun, error) {
	files := make([]model.DeployTemplateFile, 0)
	if err := s.db.Where("template_id = ?", tpl.ID).Order("name ASC").Find(&files).Error; err != nil {
		return nil, err
	}
	rt, err := buildDeployRuntime(tpl, files)
	if err != nil {
		return nil, err
	}
	steps := rt.Steps
	files = append(files, rt.ExtraFiles...)
	ids := uniqueIDs(hostIDs)
	if len(ids) == 0 {
		return nil, errors.New("请至少选择一台目标主机")
	}

	var hosts []model.Host
	if err := s.db.Where("id IN ? AND COALESCE(protocol, '') <> ?", ids, model.ProtocolRDP).Find(&hosts).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]model.Host, len(hosts))
	for _, h := range hosts {
		byID[h.ID] = h
	}
	ordered := make([]model.Host, 0, len(ids))
	for _, id := range ids {
		if h, ok := byID[id]; ok {
			ordered = append(ordered, h)
		}
	}
	if len(ordered) == 0 {
		return nil, errors.New("所选主机不存在或不支持 SSH 部署（RDP 主机请使用远程桌面）")
	}

	results := make([]model.DeployHostResult, len(ordered))
	hostIDStrs := make([]string, 0, len(ordered))
	for i, h := range ordered {
		hostIDStrs = append(hostIDStrs, strconv.FormatUint(uint64(h.ID), 10))
		stepResults := make([]model.DeployStepResult, len(steps))
		for j, st := range steps {
			stepResults[j] = model.DeployStepResult{
				Name:    st.Name,
				Command: st.Command,
				Status:  model.DeployPending,
			}
		}
		results[i] = model.DeployHostResult{
			HostID:   h.ID,
			HostName: h.Name,
			IP:       h.IP,
			Status:   model.DeployPending,
			Steps:    stepResults,
		}
	}
	raw, err := json.Marshal(results)
	if err != nil {
		return nil, err
	}
	run := &model.DeployRun{
		TemplateID:   tpl.ID,
		TemplateName: tpl.Name,
		HostIDs:      strings.Join(hostIDStrs, ","),
		Total:        len(ordered),
		Status:       model.DeployRunning,
		Operator:     operator,
		ResultsJSON:  string(raw),
		StartedAt:    time.Now(),
	}
	if err := s.db.Create(run).Error; err != nil {
		return nil, err
	}
	go s.run(run.ID, tpl.ID, tpl.WorkDir, ordered, steps, files, rt.PrepMounts, results)
	return run, nil
}

// resolveDeployWorkDir 计算模板在目标主机上的实际部署目录。
func resolveDeployWorkDir(home string, templateID uint, configured string) string {
	raw := strings.TrimSpace(configured)
	defaultDir := path.Join(home, deployWorkDirBase, strconv.FormatUint(uint64(templateID), 10))
	if raw == "" {
		return defaultDir
	}
	if raw == "~" {
		return home
	}
	if strings.HasPrefix(raw, "~/") {
		return path.Join(home, strings.TrimPrefix(raw, "~/"))
	}
	if strings.HasPrefix(raw, "/") {
		return path.Clean(raw)
	}
	return path.Join(home, raw)
}

func (s *DeployService) run(runID, templateID uint, configuredWorkDir string, hosts []model.Host, steps []model.DeployStep, files []model.DeployTemplateFile, preps []composeMountPrep, results []model.DeployHostResult) {
	var mu sync.Mutex
	persist := func() {
		mu.Lock()
		defer mu.Unlock()
		raw, err := json.Marshal(results)
		if err != nil {
			return
		}
		_ = s.db.Model(&model.DeployRun{}).Where("id = ?", runID).Update("results", string(raw)).Error
	}

	sem := make(chan struct{}, execConcurrency)
	var wg sync.WaitGroup

	for i := range hosts {
		wg.Add(1)
		go func(idx int, h model.Host) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			hostStart := time.Now()
			failHost := func(msg string) {
				mu.Lock()
				results[idx].Status = model.DeployFailed
				results[idx].Error = msg
				results[idx].DurationMs = time.Since(hostStart).Milliseconds()
				for si := range results[idx].Steps {
					if results[idx].Steps[si].Status == model.DeployPending || results[idx].Steps[si].Status == model.DeployRunning {
						results[idx].Steps[si].Status = model.DeploySkipped
					}
				}
				mu.Unlock()
				persist()
			}

			mu.Lock()
			results[idx].Status = model.DeployRunning
			mu.Unlock()
			persist()

			client, err := s.dialer.Dial(&h, 10*time.Second)
			if err != nil {
				failHost(err.Error())
				return
			}
			defer client.Close()

			sftpClient, err := sftp.NewClient(client)
			if err != nil {
				failHost("创建 SFTP 会话失败: " + err.Error())
				return
			}
			home, err := sftpClient.RealPath(".")
			if err != nil || strings.TrimSpace(home) == "" {
				_ = sftpClient.Close()
				if err == nil {
					err = errors.New("无法获取登录用户主目录")
				}
				failHost("解析远程主目录失败: " + err.Error())
				return
			}
			workdir := resolveDeployWorkDir(home, templateID, configuredWorkDir)
			if err := sftpClient.MkdirAll(workdir); err != nil {
				_ = sftpClient.Close()
				failHost("创建远程工作目录失败: " + err.Error())
				return
			}
			mu.Lock()
			results[idx].WorkDir = workdir
			mu.Unlock()

			uploadErr := ""
			for _, f := range files {
				fp := path.Join(workdir, f.Name)
				if parent := path.Dir(fp); parent != workdir {
					if err := sftpClient.MkdirAll(parent); err != nil {
						uploadErr = fmt.Sprintf("创建文件目录「%s」失败: %v", parent, err)
						break
					}
				}
				w, err := sftpClient.Create(fp)
				if err != nil {
					uploadErr = fmt.Sprintf("上传文件「%s」失败: %v", f.Name, err)
					break
				}
				_, writeErr := w.Write(f.Content)
				closeErr := w.Close()
				if writeErr != nil {
					uploadErr = fmt.Sprintf("上传文件「%s」失败: %v", f.Name, writeErr)
					break
				}
				if closeErr != nil {
					uploadErr = fmt.Sprintf("上传文件「%s」失败: %v", f.Name, closeErr)
					break
				}
			}
			if uploadErr == "" && len(preps) > 0 {
				contentByName := make(map[string][]byte, len(files))
				for _, f := range files {
					contentByName[f.Name] = f.Content
				}
				for _, mp := range preps {
					target := resolveComposeMountTarget(workdir, mp.HostPath)
					if mp.Kind == model.ComposeMountDir {
						if info, err := sftpClient.Stat(target); err == nil && !info.IsDir() {
							uploadErr = fmt.Sprintf("挂载路径「%s」已存在但不是目录", target)
							break
						}
						if err := sftpClient.MkdirAll(target); err != nil {
							uploadErr = fmt.Sprintf("创建挂载目录「%s」失败: %v", target, err)
							break
						}
						continue
					}
					parent := path.Dir(target)
					if err := sftpClient.MkdirAll(parent); err != nil {
						uploadErr = fmt.Sprintf("创建挂载目录「%s」失败: %v", parent, err)
						break
					}
					if strings.TrimSpace(mp.SourceFile) == "" {
						info, err := sftpClient.Stat(target)
						if err != nil {
							uploadErr = fmt.Sprintf("挂载文件「%s」不存在或无法访问: %v", target, err)
							break
						}
						if info.IsDir() {
							uploadErr = fmt.Sprintf("挂载路径「%s」是目录，不能作为文件挂载", target)
							break
						}
						continue
					}
					content, ok := contentByName[mp.SourceFile]
					if !ok {
						uploadErr = fmt.Sprintf("挂载配置引用的模板文件「%s」不存在", mp.SourceFile)
						break
					}
					w, err := sftpClient.Create(target)
					if err != nil {
						uploadErr = fmt.Sprintf("写入挂载文件「%s」失败: %v", target, err)
						break
					}
					_, writeErr := w.Write(content)
					closeErr := w.Close()
					if writeErr != nil {
						uploadErr = fmt.Sprintf("写入挂载文件「%s」失败: %v", target, writeErr)
						break
					}
					if closeErr != nil {
						uploadErr = fmt.Sprintf("写入挂载文件「%s」失败: %v", target, closeErr)
						break
					}
				}
			}
			_ = sftpClient.Close()
			if uploadErr != "" {
				failHost(uploadErr)
				return
			}
			persist()

			allOK := true
			for si := range steps {
				cmd := resolveDeployCommand(steps[si].Command, workdir, files)
				mu.Lock()
				results[idx].Steps[si].Status = model.DeployRunning
				results[idx].Steps[si].Command = cmd
				mu.Unlock()
				persist()

				stepStart := time.Now()
				oc := RunCommandWithClient(client, "cd "+shellQuote(workdir)+" && "+cmd, s.timeout)
				stepDone := time.Since(stepStart).Milliseconds()

				mu.Lock()
				sr := &results[idx].Steps[si]
				sr.Output = truncateDeployOutput(oc.Output, maxDeployOutputRunes)
				sr.ExitCode = oc.ExitCode
				sr.Error = oc.Err
				sr.DurationMs = stepDone
				sr.Success = oc.Success
				if oc.Success {
					sr.Status = model.DeploySuccess
				} else {
					sr.Status = model.DeployFailed
					allOK = false
					for k := si + 1; k < len(results[idx].Steps); k++ {
						results[idx].Steps[k].Status = model.DeploySkipped
					}
					results[idx].Status = model.DeployFailed
					if sr.Error != "" {
						results[idx].Error = fmt.Sprintf("步骤「%s」%s", sr.Name, sr.Error)
					} else {
						results[idx].Error = fmt.Sprintf("步骤「%s」执行失败（退出码 %d）", sr.Name, sr.ExitCode)
					}
				}
				mu.Unlock()
				persist()
				if !allOK {
					break
				}
			}

			mu.Lock()
			results[idx].DurationMs = time.Since(hostStart).Milliseconds()
			if allOK {
				results[idx].Status = model.DeploySuccess
				results[idx].Success = true
			}
			mu.Unlock()
			persist()
		}(i, hosts[i])
	}

	wg.Wait()

	success, failed := 0, 0
	for i := range results {
		if results[i].Success {
			success++
		} else {
			failed++
		}
	}
	status := model.DeployFailed
	switch {
	case failed == 0 && success > 0:
		status = model.DeploySuccess
	case success > 0:
		status = model.DeployPartial
	}

	mu.Lock()
	raw, _ := json.Marshal(results)
	mu.Unlock()
	finished := time.Now()
	_ = s.db.Model(&model.DeployRun{}).Where("id = ?", runID).Updates(map[string]any{
		"results":       string(raw),
		"success_count": success,
		"fail_count":    failed,
		"status":        status,
		"finished_at":   finished,
	}).Error
}
