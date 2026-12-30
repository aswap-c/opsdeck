package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"gorm.io/gorm"

	"opsplatform/internal/model"
)

const (
	scriptStepTimeout    = 10 * time.Minute
	maxScriptOutputRunes = 50000
	scriptWorkDirBase    = "opsdeck-scripts"
)

// ScriptService 负责脚本执行：按步骤逐台主机顺序执行，主机之间并发。
type ScriptService struct {
	db      *gorm.DB
	key     []byte
	dialer  *HostDialer
	timeout time.Duration
}

func NewScriptService(db *gorm.DB, key []byte) *ScriptService {
	return &ScriptService{db: db, key: key, dialer: NewHostDialer(db, key), timeout: scriptStepTimeout}
}

// NormalizeScriptInterpreter 规整解释器取值：留空视为 auto。
func NormalizeScriptInterpreter(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return model.ScriptInterpreterAuto, nil
	case "bash":
		return model.ScriptInterpreterBash, nil
	case "sh":
		return model.ScriptInterpreterSh, nil
	case "python3", "python":
		return model.ScriptInterpreterPython, nil
	default:
		return "", errors.New("解释器仅支持自动识别（shebang）、bash、sh 或 python3")
	}
}

// ScriptInterpreterLabel 返回解释器的展示名称。
func ScriptInterpreterLabel(interpreter string) string {
	switch strings.ToLower(strings.TrimSpace(interpreter)) {
	case model.ScriptInterpreterBash:
		return "Bash"
	case model.ScriptInterpreterSh:
		return "sh"
	case model.ScriptInterpreterPython:
		return "Python 3"
	default:
		return "自动识别"
	}
}

// ParseScriptSteps 解析脚本中的步骤 JSON。
func ParseScriptSteps(script *model.Script) []model.ScriptStep {
	steps := make([]model.ScriptStep, 0)
	if script == nil || strings.TrimSpace(script.StepsJSON) == "" {
		return steps
	}
	if err := json.Unmarshal([]byte(script.StepsJSON), &steps); err != nil {
		return []model.ScriptStep{}
	}
	return steps
}

// EncodeScriptSteps 将步骤序列化为 JSON 字符串。
func EncodeScriptSteps(steps []model.ScriptStep) (string, error) {
	if steps == nil {
		steps = make([]model.ScriptStep, 0)
	}
	raw, err := json.Marshal(steps)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// FillScript 解析脚本步骤供接口返回。
func FillScript(script *model.Script) {
	if script == nil {
		return
	}
	if strings.TrimSpace(script.Interpreter) == "" {
		script.Interpreter = model.ScriptInterpreterAuto
	}
	script.Steps = ParseScriptSteps(script)
	script.StepCount = len(script.Steps)
}

// ParseScriptResults 解析执行记录中的主机结果 JSON。
func ParseScriptResults(run *model.ScriptRun) []model.ScriptHostResult {
	results := make([]model.ScriptHostResult, 0)
	if run == nil || strings.TrimSpace(run.ResultsJSON) == "" {
		return results
	}
	if err := json.Unmarshal([]byte(run.ResultsJSON), &results); err != nil {
		return []model.ScriptHostResult{}
	}
	return results
}

// FillScriptRun 解析执行结果供接口返回。
func FillScriptRun(run *model.ScriptRun) {
	if run == nil {
		return
	}
	run.Results = ParseScriptResults(run)
}

func truncateScriptOutput(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "\n…（输出已截断）"
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// scriptHasShebang 判断脚本首行是否为 shebang。
func scriptHasShebang(content string) bool {
	first := content
	if i := strings.IndexByte(content, '\n'); i >= 0 {
		first = content[:i]
	}
	first = strings.TrimSuffix(first, "\r")
	return strings.HasPrefix(first, "#!")
}

// scriptStepFileName 返回本次执行第 i 个步骤在远程的唯一脚本文件名。
func scriptStepFileName(runID uint, index int, interpreter string) string {
	ext := ".sh"
	if interpreter == model.ScriptInterpreterPython {
		ext = ".py"
	}
	return "opsdeck-run-" + strconv.FormatUint(uint64(runID), 10) + "-step-" +
		strconv.Itoa(index+1) + ext
}

// buildScriptStepCommand 生成在远程主机上执行某个步骤脚本的命令。
// auto 模式下：首行有 shebang 时给脚本加执行权限后直接执行（由内核按 shebang 选择解释器），
// 否则退回 bash。
func buildScriptStepCommand(interpreter, filePath, workDir, content string) string {
	fileQ := shellQuote(filePath)
	wdQ := shellQuote(workDir)
	switch interpreter {
	case model.ScriptInterpreterBash:
		return "cd " + wdQ + " && bash " + fileQ
	case model.ScriptInterpreterSh:
		return "cd " + wdQ + " && sh " + fileQ
	case model.ScriptInterpreterPython:
		return "cd " + wdQ + " && python3 " + fileQ
	}
	if scriptHasShebang(content) {
		return "chmod 700 " + fileQ + " && cd " + wdQ + " && " + fileQ
	}
	return "cd " + wdQ + " && bash " + fileQ
}

// Start 创建脚本执行记录并异步执行步骤。主机会先按 ID 去重并校验存在。
func (s *ScriptService) Start(script *model.Script, hostIDs []uint, operator string) (*model.ScriptRun, error) {
	steps := ParseScriptSteps(script)
	if len(steps) == 0 {
		return nil, errors.New("脚本没有可执行的内容")
	}
	interpreter, err := NormalizeScriptInterpreter(script.Interpreter)
	if err != nil {
		return nil, err
	}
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
		return nil, errors.New("所选主机不存在或不支持 SSH 执行（RDP 主机请使用远程桌面）")
	}

	results := make([]model.ScriptHostResult, len(ordered))
	hostIDStrs := make([]string, 0, len(ordered))
	for i, h := range ordered {
		hostIDStrs = append(hostIDStrs, strconv.FormatUint(uint64(h.ID), 10))
		stepResults := make([]model.ScriptStepResult, len(steps))
		for j, st := range steps {
			stepResults[j] = model.ScriptStepResult{
				Name:    st.Name,
				Content: st.Content,
				Status:  model.ScriptStatusPending,
			}
		}
		results[i] = model.ScriptHostResult{
			HostID:   h.ID,
			HostName: h.Name,
			IP:       h.IP,
			Status:   model.ScriptStatusPending,
			Steps:    stepResults,
		}
	}
	raw, err := json.Marshal(results)
	if err != nil {
		return nil, err
	}
	run := &model.ScriptRun{
		ScriptID:    script.ID,
		ScriptName:  script.Name,
		HostIDs:     strings.Join(hostIDStrs, ","),
		Total:       len(ordered),
		Status:      model.ScriptStatusRunning,
		Operator:    operator,
		ResultsJSON: string(raw),
		StartedAt:   time.Now(),
	}
	if err := s.db.Create(run).Error; err != nil {
		return nil, err
	}
	go s.run(run.ID, script.ID, script.WorkDir, interpreter, ordered, steps, results)
	return run, nil
}

// resolveScriptWorkDir 计算脚本在目标主机上的实际执行目录。
func resolveScriptWorkDir(home string, scriptID uint, configured string) string {
	raw := strings.TrimSpace(configured)
	defaultDir := path.Join(home, scriptWorkDirBase, strconv.FormatUint(uint64(scriptID), 10))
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

func (s *ScriptService) run(runID, scriptID uint, configuredWorkDir, interpreter string, hosts []model.Host, steps []model.ScriptStep, results []model.ScriptHostResult) {
	var mu sync.Mutex
	persist := func() {
		mu.Lock()
		defer mu.Unlock()
		raw, err := json.Marshal(results)
		if err != nil {
			return
		}
		_ = s.db.Model(&model.ScriptRun{}).Where("id = ?", runID).Update("results", string(raw)).Error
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
				results[idx].Status = model.ScriptStatusFailed
				results[idx].Error = msg
				results[idx].DurationMs = time.Since(hostStart).Milliseconds()
				for si := range results[idx].Steps {
					if results[idx].Steps[si].Status == model.ScriptStatusPending || results[idx].Steps[si].Status == model.ScriptStatusRunning {
						results[idx].Steps[si].Status = model.ScriptStatusSkipped
					}
				}
				mu.Unlock()
				persist()
			}

			mu.Lock()
			results[idx].Status = model.ScriptStatusRunning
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
			workdir := resolveScriptWorkDir(home, scriptID, configuredWorkDir)
			if err := sftpClient.MkdirAll(workdir); err != nil {
				_ = sftpClient.Close()
				failHost("创建远程执行目录失败: " + err.Error())
				return
			}
			mu.Lock()
			results[idx].WorkDir = workdir
			mu.Unlock()

			// 先把所有步骤写成远程脚本文件，再关闭 SFTP 依次执行。
			uploadErr := ""
			fileNames := make([]string, len(steps))
			for si, st := range steps {
				fileNames[si] = scriptStepFileName(runID, si, interpreter)
				content := st.Content
				if !strings.HasSuffix(content, "\n") {
					content += "\n"
				}
				fp := path.Join(workdir, fileNames[si])
				w, err := sftpClient.Create(fp)
				if err != nil {
					uploadErr = fmt.Sprintf("写入脚本「%s」失败: %v", st.Name, err)
					break
				}
				_, writeErr := w.Write([]byte(content))
				closeErr := w.Close()
				if writeErr != nil {
					uploadErr = fmt.Sprintf("写入脚本「%s」失败: %v", st.Name, writeErr)
					break
				}
				if closeErr != nil {
					uploadErr = fmt.Sprintf("写入脚本「%s」失败: %v", st.Name, closeErr)
					break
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
				cmd := buildScriptStepCommand(interpreter, path.Join(workdir, fileNames[si]), workdir, steps[si].Content)
				mu.Lock()
				results[idx].Steps[si].Status = model.ScriptStatusRunning
				mu.Unlock()
				persist()

				stepStart := time.Now()
				oc := RunCommandWithClient(client, cmd, s.timeout)
				stepDone := time.Since(stepStart).Milliseconds()

				mu.Lock()
				sr := &results[idx].Steps[si]
				sr.Output = truncateScriptOutput(oc.Output, maxScriptOutputRunes)
				sr.ExitCode = oc.ExitCode
				sr.Error = oc.Err
				sr.DurationMs = stepDone
				sr.Success = oc.Success
				if oc.Success {
					sr.Status = model.ScriptStatusSuccess
				} else {
					sr.Status = model.ScriptStatusFailed
					allOK = false
					for k := si + 1; k < len(results[idx].Steps); k++ {
						results[idx].Steps[k].Status = model.ScriptStatusSkipped
					}
					results[idx].Status = model.ScriptStatusFailed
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
				results[idx].Status = model.ScriptStatusSuccess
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
	status := model.ScriptStatusFailed
	switch {
	case failed == 0 && success > 0:
		status = model.ScriptStatusSuccess
	case success > 0:
		status = model.ScriptStatusPartial
	}

	mu.Lock()
	raw, _ := json.Marshal(results)
	mu.Unlock()
	finished := time.Now()
	_ = s.db.Model(&model.ScriptRun{}).Where("id = ?", runID).Updates(map[string]any{
		"results":       string(raw),
		"success_count": success,
		"fail_count":    failed,
		"status":        status,
		"finished_at":   finished,
	}).Error
}
