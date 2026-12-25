package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"opsplatform/internal/model"
)

const (
	MaxPluginUploadBytes           = 20 << 20
	maxPluginUnpackedBytes         = 50 << 20
	maxPluginFileCount             = 200
	maxPluginManifestBytes         = 512 << 10
	defaultPluginActionTimeoutSecs = 60
	maxPluginActionTimeoutSecs     = 300
	maxPluginOutputBytes           = 100 << 10
	maxPluginUIHTMLBytes           = 2 << 20
	pluginRunConcurrency           = 16
	maxPluginRunHosts              = 100
)

// PluginField 描述插件动作的一个输入参数。
type PluginField struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type,omitempty"`
	Default     string   `json:"default,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Options     []string `json:"options,omitempty"`
}

// PluginAction 描述插件提供的一个可执行动作。
type PluginAction struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Description    string        `json:"description,omitempty"`
	Command        string        `json:"command,omitempty"`
	Entry          string        `json:"entry,omitempty"`
	Args           []string      `json:"args,omitempty"`
	TimeoutSeconds int           `json:"timeout_seconds,omitempty"`
	Fields         []PluginField `json:"fields,omitempty"`
}

// PluginUI 描述插件自带的管理页面。入口为插件包内的单文件 HTML，
// 页面中通过 window.parent.OpsDeckPlugins.runAction(pluginKey, actionId, params) 调用插件动作。
type PluginUI struct {
	Entry string `json:"entry"`
	Title string `json:"title,omitempty"`
	Icon  string `json:"icon,omitempty"`
}

// PluginManifest 是 plugin.json 的结构。
type PluginManifest struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     string         `json:"version,omitempty"`
	Description string         `json:"description,omitempty"`
	Author      string         `json:"author,omitempty"`
	Icon        string         `json:"icon,omitempty"`
	Type        string         `json:"type,omitempty"`
	Actions     []PluginAction `json:"actions"`
	UI          *PluginUI      `json:"ui,omitempty"`
}

// PluginRunResult 是单个目标（主机或本机）的执行结果。
type PluginRunResult struct {
	HostID     uint   `json:"host_id,omitempty"`
	HostName   string `json:"host_name"`
	IP         string `json:"ip,omitempty"`
	Status     string `json:"status"`
	ExitCode   int    `json:"exit_code"`
	Output     string `json:"output"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms"`
}

var (
	pluginKeyRe         = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,48}$`)
	pluginActionIDRe    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,48}$`)
	pluginFieldKeyRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	pluginPlaceholderRe = regexp.MustCompile(`\{\{([a-zA-Z0-9_]+)\}\}`)
	pluginSemverRe      = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`)
)

type pluginFile struct {
	rel  string
	data []byte
	mode os.FileMode
}

// PluginService 负责插件的安装、卸载与执行。
type PluginService struct {
	db     *gorm.DB
	dialer *HostDialer
	dir    string
}

func NewPluginService(db *gorm.DB, dialer *HostDialer, dir string) *PluginService {
	if strings.TrimSpace(dir) == "" {
		dir = filepath.Join(os.TempDir(), "opsdeck-plugins")
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return &PluginService{db: db, dialer: dialer, dir: dir}
}

func (s *PluginService) Dir() string { return s.dir }

// ReadUIHTML 读取插件包内声明的单文件管理页面（ui.entry）。
func (s *PluginService) ReadUIHTML(p *model.Plugin) (string, error) {
	if p == nil {
		return "", errors.New("插件不存在")
	}
	if !pluginKeyRe.MatchString(p.Key) {
		return "", errors.New("插件标识无效")
	}
	manifest, err := ParsePluginManifest(p.ManifestJSON)
	if err != nil {
		return "", errors.New("插件清单损坏，请重新安装插件")
	}
	if manifest.UI == nil || strings.TrimSpace(manifest.UI.Entry) == "" {
		return "", errors.New("该插件未提供管理页面")
	}
	rel, err := normalizePluginRelPath(manifest.UI.Entry)
	if err != nil || rel == "" {
		return "", errors.New("插件界面入口路径无效")
	}
	pluginDir, err := filepath.Abs(filepath.Join(s.dir, p.Key))
	if err != nil {
		return "", errors.New("插件目录无效")
	}
	entryPath, err := filepath.Abs(filepath.Join(pluginDir, filepath.FromSlash(rel)))
	if err != nil {
		return "", errors.New("插件界面入口无效")
	}
	check, err := filepath.Rel(pluginDir, entryPath)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(os.PathSeparator)) || filepath.IsAbs(check) {
		return "", errors.New("插件界面入口不能超出插件目录")
	}
	st, err := os.Lstat(entryPath)
	if err != nil {
		return "", errors.New("插件界面文件不存在：" + manifest.UI.Entry)
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return "", errors.New("插件界面入口必须是插件目录内的普通文件")
	}
	if st.Size() > maxPluginUIHTMLBytes {
		return "", fmt.Errorf("插件界面文件不能超过 %d MiB", maxPluginUIHTMLBytes>>20)
	}
	data, err := os.ReadFile(entryPath)
	if err != nil {
		return "", errors.New("读取插件界面文件失败")
	}
	if len(data) > maxPluginUIHTMLBytes {
		return "", fmt.Errorf("插件界面文件不能超过 %d MiB", maxPluginUIHTMLBytes>>20)
	}
	return string(data), nil
}

func unknownPluginJSONField(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	const prefix = `json: unknown field "`
	msg := err.Error()
	i := strings.Index(msg, prefix)
	if i < 0 {
		return "", false
	}
	rest := msg[i+len(prefix):]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return "", false
	}
	return rest[:j], true
}

func pluginObjectKeys(raw []byte, allowed map[string]bool) (map[string]json.RawMessage, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		// 非对象 / null 由后续强类型解码统一报字段类型错误。
		return nil, nil
	}
	for key := range obj {
		if !allowed[key] {
			return nil, fmt.Errorf("插件清单包含未知字段：%s", key)
		}
	}
	return obj, nil
}

// validatePluginManifestKeys 按标准字段名逐层精确校验（区分大小写），
// 因为 encoding/json 默认会把大小写不同的键当作已知字段的别名。
func validatePluginManifestKeys(raw []byte) error {
	top, err := pluginObjectKeys(raw, map[string]bool{
		"id": true, "name": true, "version": true, "description": true,
		"author": true, "icon": true, "type": true, "actions": true, "ui": true,
	})
	if err != nil || top == nil {
		return err
	}
	if uiRaw, ok := top["ui"]; ok {
		if _, err := pluginObjectKeys(uiRaw, map[string]bool{
			"entry": true, "title": true, "icon": true,
		}); err != nil {
			return err
		}
	}
	actionsRaw, ok := top["actions"]
	if !ok {
		return nil
	}
	var actions []json.RawMessage
	if err := json.Unmarshal(actionsRaw, &actions); err != nil {
		return nil
	}
	actionKeys := map[string]bool{
		"id": true, "name": true, "description": true, "timeout_seconds": true,
		"fields": true, "command": true, "entry": true, "args": true,
	}
	fieldKeys := map[string]bool{
		"key": true, "label": true, "type": true, "default": true,
		"placeholder": true, "required": true, "options": true,
	}
	for _, actionRaw := range actions {
		action, err := pluginObjectKeys(actionRaw, actionKeys)
		if err != nil {
			return err
		}
		if action == nil {
			continue
		}
		fieldsRaw, ok := action["fields"]
		if !ok {
			continue
		}
		var fields []json.RawMessage
		if err := json.Unmarshal(fieldsRaw, &fields); err != nil {
			continue
		}
		for _, fieldRaw := range fields {
			if _, err := pluginObjectKeys(fieldRaw, fieldKeys); err != nil {
				return err
			}
		}
	}
	return nil
}

// decodePluginManifestJSON 按插件标准严格解码清单：拒绝未知字段、末尾多余内容和类型不匹配。
func decodePluginManifestJSON(raw []byte) (*PluginManifest, error) {
	if err := validatePluginManifestKeys(raw); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var m PluginManifest
	if err := dec.Decode(&m); err != nil {
		if field, ok := unknownPluginJSONField(err); ok {
			return nil, fmt.Errorf("插件清单包含未知字段：%s", field)
		}
		return nil, errors.New("插件清单不是有效的 JSON，或字段类型不符合插件标准")
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("插件清单只能包含一个 JSON 对象")
	}
	if err := NormalizeAndValidateManifest(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

// ParsePluginManifest 解析并规范化清单 JSON。
func ParsePluginManifest(raw string) (*PluginManifest, error) {
	return decodePluginManifestJSON([]byte(raw))
}

// NormalizeAndValidateManifest 规范化并校验插件清单。
func NormalizeAndValidateManifest(m *PluginManifest) error {
	if m == nil {
		return errors.New("缺少插件清单")
	}
	m.ID = strings.TrimSpace(m.ID)
	m.Name = strings.TrimSpace(m.Name)
	m.Version = strings.TrimSpace(m.Version)
	m.Description = strings.TrimSpace(m.Description)
	m.Author = strings.TrimSpace(m.Author)
	m.Icon = strings.TrimSpace(m.Icon)
	m.Type = strings.ToLower(strings.TrimSpace(m.Type))
	if m.ID == "" || !pluginKeyRe.MatchString(m.ID) {
		return errors.New("插件 id 必须以小写字母开头，由小写字母、数字、-、_ 组成，长度 2-49")
	}
	if m.Name == "" {
		return errors.New("插件名称不能为空")
	}
	if len([]rune(m.Name)) > 64 {
		return errors.New("插件名称不能超过 64 个字符")
	}
	if m.Version == "" {
		return errors.New("缺少插件版本 version（必须为 SemVer 格式，例如 1.0.0）")
	}
	if len([]rune(m.Version)) > 32 || !pluginSemverRe.MatchString(m.Version) {
		return errors.New("插件版本 version 必须符合 SemVer 2.0.0 且不超过 32 个字符（例如 1.0.0、1.2.0-beta.1）")
	}
	if len([]rune(m.Description)) > 500 {
		return errors.New("插件描述不能超过 500 个字符")
	}
	if len([]rune(m.Author)) > 64 {
		return errors.New("作者不能超过 64 个字符")
	}
	if m.Icon == "" {
		m.Icon = "puzzle"
	}
	if len(m.Icon) > 32 {
		return errors.New("图标标识过长")
	}
	if m.Type != model.PluginTypeRemote && m.Type != model.PluginTypeLocal {
		return errors.New("缺少插件类型 type，或类型不受支持：仅支持 remote（远程主机脚本）或 local（平台本地脚本）")
	}
	if m.UI != nil {
		entry, err := normalizePluginRelPath(m.UI.Entry)
		if err != nil || entry == "" {
			return errors.New("插件界面 ui.entry 必须是有效的插件包内相对路径")
		}
		if !strings.HasSuffix(strings.ToLower(entry), ".html") {
			return errors.New("插件界面 ui.entry 必须指向单文件 .html 页面")
		}
		m.UI.Entry = entry
		m.UI.Title = strings.TrimSpace(m.UI.Title)
		m.UI.Icon = strings.TrimSpace(m.UI.Icon)
		if m.UI.Title == "" {
			m.UI.Title = m.Name
		}
		if m.UI.Icon == "" {
			m.UI.Icon = m.Icon
		}
		if len([]rune(m.UI.Title)) > 64 {
			return errors.New("插件界面标题不能超过 64 个字符")
		}
		if len(m.UI.Icon) > 32 {
			return errors.New("插件界面图标标识过长")
		}
	}
	if len(m.Actions) == 0 {
		return errors.New("插件至少需要定义一个动作（actions）")
	}
	if len(m.Actions) > 20 {
		return errors.New("单个插件最多支持 20 个动作")
	}
	actionIDs := map[string]bool{}
	for i := range m.Actions {
		a := &m.Actions[i]
		a.ID = strings.TrimSpace(a.ID)
		a.Name = strings.TrimSpace(a.Name)
		a.Description = strings.TrimSpace(a.Description)
		a.Command = strings.TrimSpace(a.Command)
		a.Entry = strings.TrimSpace(a.Entry)
		if a.ID == "" || !pluginActionIDRe.MatchString(a.ID) {
			return fmt.Errorf("第 %d 个动作的 id 无效（仅支持字母、数字、-、_，以字母或数字开头）", i+1)
		}
		if actionIDs[a.ID] {
			return fmt.Errorf("动作 id 重复：%s", a.ID)
		}
		actionIDs[a.ID] = true
		if a.Name == "" {
			return fmt.Errorf("动作 %s 缺少名称", a.ID)
		}
		if len([]rune(a.Name)) > 64 {
			return fmt.Errorf("动作 %s 名称过长", a.ID)
		}
		if len([]rune(a.Description)) > 300 {
			return fmt.Errorf("动作 %s 描述过长", a.ID)
		}
		if a.TimeoutSeconds == 0 {
			a.TimeoutSeconds = defaultPluginActionTimeoutSecs
		}
		if a.TimeoutSeconds < 1 || a.TimeoutSeconds > maxPluginActionTimeoutSecs {
			return fmt.Errorf("动作 %s 超时时间必须在 1-%d 秒之间", a.ID, maxPluginActionTimeoutSecs)
		}
		if len(a.Fields) > 20 {
			return fmt.Errorf("动作 %s 最多支持 20 个输入参数", a.ID)
		}
		allowed := map[string]bool{}
		for j := range a.Fields {
			f := &a.Fields[j]
			f.Key = strings.TrimSpace(f.Key)
			f.Label = strings.TrimSpace(f.Label)
			f.Type = strings.ToLower(strings.TrimSpace(f.Type))
			f.Default = strings.TrimSpace(f.Default)
			f.Placeholder = strings.TrimSpace(f.Placeholder)
			if f.Key == "" || !pluginFieldKeyRe.MatchString(f.Key) {
				return fmt.Errorf("动作 %s 的参数 key 无效：%s（必须以小写字母开头，仅含小写字母、数字、下划线，长度 1-32）", a.ID, f.Key)
			}
			if allowed[f.Key] {
				return fmt.Errorf("动作 %s 的参数 key 重复：%s", a.ID, f.Key)
			}
			allowed[f.Key] = true
			if f.Label == "" {
				f.Label = f.Key
			}
			if len([]rune(f.Label)) > 64 {
				return fmt.Errorf("动作 %s 的参数名称过长", a.ID)
			}
			if f.Type == "" {
				f.Type = "text"
			}
			if f.Type != "text" && f.Type != "select" {
				return fmt.Errorf("动作 %s 的参数 %s 类型仅支持 text 或 select", a.ID, f.Key)
			}
			if len([]rune(f.Default)) > 1000 || len([]rune(f.Placeholder)) > 200 {
				return fmt.Errorf("动作 %s 的参数 %s 默认值或占位提示过长", a.ID, f.Key)
			}
			if f.Type == "select" {
				if len(f.Options) == 0 {
					return fmt.Errorf("动作 %s 的参数 %s 为下拉选择，必须提供 options", a.ID, f.Key)
				}
				if len(f.Options) > 100 {
					return fmt.Errorf("动作 %s 的参数 %s 选项过多", a.ID, f.Key)
				}
				seen := map[string]bool{}
				opts := make([]string, 0, len(f.Options))
				for _, opt := range f.Options {
					opt = strings.TrimSpace(opt)
					if opt == "" || seen[opt] {
						continue
					}
					if len([]rune(opt)) > 200 {
						return fmt.Errorf("动作 %s 的参数 %s 选项过长", a.ID, f.Key)
					}
					seen[opt] = true
					opts = append(opts, opt)
				}
				if len(opts) == 0 {
					return fmt.Errorf("动作 %s 的参数 %s 缺少有效选项", a.ID, f.Key)
				}
				f.Options = opts
				if f.Default != "" && !seen[f.Default] {
					return fmt.Errorf("动作 %s 的参数 %s 默认值不在选项中", a.ID, f.Key)
				}
			} else {
				if len(f.Options) > 0 {
					return fmt.Errorf("动作 %s 的参数 %s 类型为 text，不能定义 options", a.ID, f.Key)
				}
				f.Options = nil
			}
		}
		switch m.Type {
		case model.PluginTypeRemote:
			if a.Entry != "" || len(a.Args) > 0 {
				return fmt.Errorf("远程插件动作 %s 不能定义 entry 或 args", a.ID)
			}
			if a.Command == "" {
				return fmt.Errorf("远程插件动作 %s 缺少 command", a.ID)
			}
			if len(a.Command) > 8000 {
				return fmt.Errorf("动作 %s 的命令过长（最多 8000 字符）", a.ID)
			}
			if err := validatePluginPlaceholders(a.Command, allowed); err != nil {
				return fmt.Errorf("动作 %s：%v", a.ID, err)
			}
			a.Entry = ""
			a.Args = nil
		case model.PluginTypeLocal:
			if a.Command != "" {
				return fmt.Errorf("本地插件动作 %s 不能定义 command", a.ID)
			}
			rel, err := normalizePluginRelPath(a.Entry)
			if err != nil || rel == "" {
				return fmt.Errorf("本地插件动作 %s 缺少有效的入口文件 entry（插件包内相对路径）", a.ID)
			}
			if rel == "plugin.json" || rel == "manifest.json" {
				return fmt.Errorf("本地插件动作 %s 的入口文件不能是插件清单", a.ID)
			}
			a.Entry = rel
			if len(a.Args) > 20 {
				return fmt.Errorf("动作 %s 最多支持 20 个启动参数", a.ID)
			}
			for _, arg := range a.Args {
				if len([]rune(arg)) > 1000 {
					return fmt.Errorf("动作 %s 的启动参数过长", a.ID)
				}
				if err := validatePluginPlaceholders(arg, allowed); err != nil {
					return fmt.Errorf("动作 %s：%v", a.ID, err)
				}
			}
			a.Command = ""
		}
	}
	return nil
}

func validatePluginPlaceholders(tpl string, allowed map[string]bool) error {
	for _, m := range pluginPlaceholderRe.FindAllStringSubmatch(tpl, -1) {
		if !allowed[m[1]] {
			return fmt.Errorf("命令中引用了未定义的参数 {{%s}}", m[1])
		}
	}
	return nil
}

func normalizePluginRelPath(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" {
		return "", errors.New("路径不能为空")
	}
	if strings.ContainsRune(p, '\x00') || strings.HasPrefix(p, "/") {
		return "", errors.New("路径必须是插件包内的相对路径")
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("路径不能超出插件目录")
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errors.New("路径包含非法片段")
		}
	}
	return clean, nil
}

func isZipBytes(data []byte) bool {
	return len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && (data[2] == 3 || data[2] == 5 || data[2] == 7) && (data[3] == 4 || data[3] == 6 || data[3] == 8)
}

// ParsePluginPackage 解析上传的插件包：支持 .zip（含 plugin.json 与可选脚本文件）或纯 .json 清单。
func ParsePluginPackage(filename string, data []byte) (*PluginManifest, []pluginFile, error) {
	if len(data) == 0 {
		return nil, nil, errors.New("插件包内容为空")
	}
	if len(data) > MaxPluginUploadBytes {
		return nil, nil, fmt.Errorf("插件包不能超过 %d MiB", MaxPluginUploadBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if isZipBytes(data) || ext == ".zip" {
		if !isZipBytes(data) {
			return nil, nil, errors.New("文件不是有效的 ZIP 压缩包")
		}
		return parsePluginZip(data)
	}
	if ext == ".json" || bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		m, err := decodePluginManifestJSON(data)
		if err != nil {
			return nil, nil, err
		}
		if m.UI != nil {
			return nil, nil, errors.New("插件界面 ui 需要随 ZIP 插件包一起提供，纯 .json 清单不能包含 ui")
		}
		return m, nil, nil
	}
	return nil, nil, errors.New("仅支持上传 .zip 插件包或 .json 清单文件")
}

func parsePluginZip(data []byte) (*PluginManifest, []pluginFile, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, errors.New("无法解析 ZIP 压缩包")
	}
	var manifestFile *zip.File
	manifestPath := ""
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, nil, errors.New("插件包不允许包含符号链接")
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasPrefix(name, "__MACOSX/") || strings.HasSuffix(name, ".DS_Store") {
			continue
		}
		base := path.Base(name)
		if base != "plugin.json" && base != "manifest.json" {
			continue
		}
		if manifestFile == nil || strings.Count(name, "/") < strings.Count(manifestPath, "/") {
			manifestFile = f
			manifestPath = name
		}
	}
	if manifestFile == nil {
		return nil, nil, errors.New("插件包中缺少 plugin.json")
	}
	rc, err := manifestFile.Open()
	if err != nil {
		return nil, nil, errors.New("无法读取插件清单")
	}
	mBytes, err := io.ReadAll(io.LimitReader(rc, maxPluginManifestBytes+1))
	_ = rc.Close()
	if err != nil {
		return nil, nil, errors.New("读取插件清单失败")
	}
	if len(mBytes) > maxPluginManifestBytes {
		return nil, nil, errors.New("插件清单文件过大")
	}
	m, err := decodePluginManifestJSON(mBytes)
	if err != nil {
		return nil, nil, err
	}
	prefix := ""
	if i := strings.LastIndex(manifestPath, "/"); i >= 0 {
		prefix = manifestPath[:i+1]
	}
	files := make([]pluginFile, 0)
	seen := map[string]bool{}
	total := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, nil, errors.New("插件包不允许包含符号链接")
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasPrefix(name, "__MACOSX/") || strings.HasSuffix(name, ".DS_Store") {
			continue
		}
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		relRaw := strings.TrimPrefix(name, prefix)
		if relRaw == "" {
			continue
		}
		rel, err := normalizePluginRelPath(relRaw)
		if err != nil {
			return nil, nil, fmt.Errorf("插件包内文件路径非法：%s", f.Name)
		}
		if seen[rel] {
			return nil, nil, fmt.Errorf("插件包内存在重复文件：%s", rel)
		}
		if len(files) >= maxPluginFileCount {
			return nil, nil, fmt.Errorf("插件包文件数量不能超过 %d 个", maxPluginFileCount)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, nil, fmt.Errorf("无法读取插件文件 %s", rel)
		}
		remaining := maxPluginUnpackedBytes - total
		content, err := io.ReadAll(io.LimitReader(rc, int64(remaining)+1))
		_ = rc.Close()
		if err != nil {
			return nil, nil, fmt.Errorf("读取插件文件 %s 失败", rel)
		}
		if len(content) > remaining {
			return nil, nil, fmt.Errorf("插件包解压后不能超过 %d MiB", maxPluginUnpackedBytes>>20)
		}
		total += len(content)
		seen[rel] = true
		files = append(files, pluginFile{rel: rel, data: content, mode: f.Mode()})
	}
	if m.UI != nil && !seen[m.UI.Entry] {
		return nil, nil, fmt.Errorf("插件界面入口文件不存在：%s", m.UI.Entry)
	}
	if m.Type == model.PluginTypeLocal {
		for _, a := range m.Actions {
			if !seen[a.Entry] {
				return nil, nil, fmt.Errorf("本地插件动作 %s 的入口文件不存在：%s", a.ID, a.Entry)
			}
		}
	}
	return m, files, nil
}

// InstallFromData 安装或升级插件包。返回插件记录与是否为新安装。
func (s *PluginService) InstallFromData(filename string, data []byte) (*model.Plugin, bool, error) {
	manifest, files, err := ParsePluginPackage(filename, data)
	if err != nil {
		return nil, false, err
	}
	if manifest.Type == model.PluginTypeLocal && len(files) == 0 {
		return nil, false, errors.New("本地插件必须使用包含入口脚本的 .zip 包上传")
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, false, errors.New("创建插件目录失败")
	}
	tempDir, err := os.MkdirTemp(s.dir, ".install-")
	if err != nil {
		return nil, false, errors.New("创建插件临时目录失败")
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(tempDir)
		}
	}()

	localEntries := map[string]bool{}
	if manifest.Type == model.PluginTypeLocal {
		for _, a := range manifest.Actions {
			localEntries[a.Entry] = true
		}
	}
	for _, f := range files {
		dest := filepath.Join(tempDir, filepath.FromSlash(f.rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return nil, false, errors.New("写入插件文件失败")
		}
		mode := os.FileMode(0o644)
		if f.mode&0o111 != 0 || localEntries[f.rel] {
			mode = 0o755
		}
		if err := os.WriteFile(dest, f.data, mode); err != nil {
			return nil, false, errors.New("写入插件文件失败")
		}
	}
	finalDir := filepath.Join(s.dir, manifest.ID)
	if err := os.RemoveAll(finalDir); err != nil {
		return nil, false, errors.New("清理旧版插件目录失败")
	}
	if err := os.Rename(tempDir, finalDir); err != nil {
		return nil, false, errors.New("安装插件文件失败")
	}
	cleanup = false

	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		return nil, false, errors.New("序列化插件清单失败")
	}
	var existing model.Plugin
	err = s.db.Where("key = ?", manifest.ID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		p := model.Plugin{
			Key:          manifest.ID,
			Name:         manifest.Name,
			Version:      manifest.Version,
			Description:  manifest.Description,
			Author:       manifest.Author,
			Icon:         manifest.Icon,
			Type:         manifest.Type,
			ManifestJSON: string(manifestBytes),
			Enabled:      true,
		}
		if err := s.db.Create(&p).Error; err != nil {
			return nil, false, errors.New("保存插件记录失败")
		}
		return &p, true, nil
	}
	if err != nil {
		return nil, false, errors.New("查询插件记录失败")
	}
	updates := map[string]any{
		"name":          manifest.Name,
		"version":       manifest.Version,
		"description":   manifest.Description,
		"author":        manifest.Author,
		"icon":          manifest.Icon,
		"type":          manifest.Type,
		"manifest_json": string(manifestBytes),
	}
	if err := s.db.Model(&existing).Updates(updates).Error; err != nil {
		return nil, false, errors.New("更新插件记录失败")
	}
	if err := s.db.First(&existing, existing.ID).Error; err != nil {
		return nil, false, errors.New("读取插件记录失败")
	}
	return &existing, false, nil
}

// Uninstall 删除插件记录、运行记录以及插件目录。
func (s *PluginService) Uninstall(p *model.Plugin) error {
	if p == nil {
		return errors.New("插件不存在")
	}
	if pluginKeyRe.MatchString(p.Key) {
		_ = os.RemoveAll(filepath.Join(s.dir, p.Key))
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("plugin_id = ?", p.ID).Delete(&model.PluginRun{}).Error; err != nil {
			return err
		}
		return tx.Delete(p).Error
	})
	if err != nil {
		return errors.New("卸载插件失败")
	}
	return nil
}

func pluginFieldLabel(f PluginField) string {
	if f.Label != "" {
		return f.Label
	}
	return f.Key
}

func resolvePluginParams(fields []PluginField, raw map[string]string) (map[string]string, error) {
	allowed := make(map[string]bool, len(fields))
	out := make(map[string]string, len(fields))
	for _, f := range fields {
		allowed[f.Key] = true
		v := raw[f.Key]
		if v == "" && f.Default != "" {
			v = f.Default
		}
		if f.Required && v == "" {
			return nil, fmt.Errorf("参数「%s」不能为空", pluginFieldLabel(f))
		}
		if len([]rune(v)) > 4000 {
			return nil, fmt.Errorf("参数「%s」过长（最多 4000 字符）", pluginFieldLabel(f))
		}
		if strings.ContainsRune(v, '\x00') {
			return nil, fmt.Errorf("参数「%s」包含非法字符", pluginFieldLabel(f))
		}
		if f.Type == "select" && len(f.Options) > 0 {
			ok := false
			for _, opt := range f.Options {
				if opt == v {
					ok = true
					break
				}
			}
			if !ok {
				return nil, fmt.Errorf("参数「%s」的值不在可选范围内", pluginFieldLabel(f))
			}
		}
		out[f.Key] = v
	}
	for k := range raw {
		if !allowed[k] {
			return nil, fmt.Errorf("未知参数：%s", k)
		}
	}
	return out, nil
}

func expandPluginTemplate(tpl string, params map[string]string, quote bool) string {
	return pluginPlaceholderRe.ReplaceAllStringFunc(tpl, func(m string) string {
		key := m[2 : len(m)-2]
		val, ok := params[key]
		if !ok {
			return m
		}
		if quote {
			return shellQuote(val)
		}
		return val
	})
}

type limitedBuffer struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len() < b.max {
		remain := b.max - b.buf.Len()
		if len(p) > remain {
			_, _ = b.buf.Write(p[:remain])
			b.truncated = true
		} else {
			_, _ = b.buf.Write(p)
		}
	} else {
		b.truncated = true
	}
	return len(p), nil
}

func truncatePluginOutput(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return strings.ToValidUTF8(s[:max], "") + "\n...[输出内容过长，已截断]"
}

func pluginRunStatus(results []PluginRunResult) (string, int) {
	success := 0
	for _, r := range results {
		if r.Status == model.ExecSuccess {
			success++
		}
	}
	if len(results) == 0 || success == 0 {
		return model.ExecFailed, success
	}
	if success == len(results) {
		return model.ExecSuccess, success
	}
	return model.ExecPartial, success
}

func uniquePluginHostIDs(ids []uint) []uint {
	seen := map[uint]bool{}
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// RunLocalEphemeral runs a local plugin action without persisting its result.
// It is reserved for short-lived connection credentials such as console tickets,
// which must not be copied into the plugin run history.
func (s *PluginService) RunLocalEphemeral(p *model.Plugin, actionID string, rawParams map[string]string) (PluginRunResult, error) {
	if p == nil {
		return PluginRunResult{}, errors.New("插件不存在")
	}
	if !p.Enabled {
		return PluginRunResult{}, errors.New("插件已停用")
	}
	manifest, err := ParsePluginManifest(p.ManifestJSON)
	if err != nil {
		return PluginRunResult{}, errors.New("插件清单损坏，请重新安装插件")
	}
	if manifest.Type != model.PluginTypeLocal {
		return PluginRunResult{}, errors.New("仅本地插件支持控制台连接")
	}
	var action *PluginAction
	for i := range manifest.Actions {
		if manifest.Actions[i].ID == actionID {
			action = &manifest.Actions[i]
			break
		}
	}
	if action == nil {
		return PluginRunResult{}, errors.New("插件动作不存在")
	}
	params, err := resolvePluginParams(action.Fields, rawParams)
	if err != nil {
		return PluginRunResult{}, err
	}
	timeout := time.Duration(action.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = defaultPluginActionTimeoutSecs * time.Second
	}
	return s.runLocal(p, *action, params, timeout), nil
}

// Run 执行插件的指定动作并保存运行记录。
func (s *PluginService) Run(p *model.Plugin, actionID string, rawParams map[string]string, hostIDs []uint, operator, role string) (*model.PluginRun, []PluginRunResult, error) {
	if p == nil {
		return nil, nil, errors.New("插件不存在")
	}
	if !p.Enabled {
		return nil, nil, errors.New("插件已停用")
	}
	manifest, err := ParsePluginManifest(p.ManifestJSON)
	if err != nil {
		return nil, nil, errors.New("插件清单损坏，请重新安装插件")
	}
	var action *PluginAction
	for i := range manifest.Actions {
		if manifest.Actions[i].ID == actionID {
			action = &manifest.Actions[i]
			break
		}
	}
	if action == nil {
		return nil, nil, errors.New("插件动作不存在")
	}
	params, err := resolvePluginParams(action.Fields, rawParams)
	if err != nil {
		return nil, nil, err
	}
	timeout := time.Duration(action.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = defaultPluginActionTimeoutSecs * time.Second
	}
	started := time.Now()
	var results []PluginRunResult
	switch manifest.Type {
	case model.PluginTypeRemote:
		ids := uniquePluginHostIDs(hostIDs)
		if len(ids) == 0 {
			return nil, nil, errors.New("请至少选择一台目标主机")
		}
		if len(ids) > maxPluginRunHosts {
			return nil, nil, fmt.Errorf("单次最多选择 %d 台主机", maxPluginRunHosts)
		}
		var hosts []model.Host
		if err := s.db.Where("id IN ? AND COALESCE(protocol, '') <> ?", ids, model.ProtocolRDP).Find(&hosts).Error; err != nil {
			return nil, nil, errors.New("查询目标主机失败")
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
			return nil, nil, errors.New("所选主机不存在或不支持 SSH 操作（RDP 主机无法运行远程插件）")
		}
		command := expandPluginTemplate(action.Command, params, true)
		results = make([]PluginRunResult, len(ordered))
		sem := make(chan struct{}, pluginRunConcurrency)
		var wg sync.WaitGroup
		for i := range ordered {
			host := ordered[i]
			wg.Add(1)
			go func(idx int, h model.Host) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				start := time.Now()
				oc := s.dialer.RunCommand(&h, command, timeout)
				status := model.ExecFailed
				if oc.Success {
					status = model.ExecSuccess
				}
				results[idx] = PluginRunResult{
					HostID:     h.ID,
					HostName:   h.Name,
					IP:         h.IP,
					Status:     status,
					ExitCode:   oc.ExitCode,
					Output:     truncatePluginOutput(oc.Output, maxPluginOutputBytes),
					Error:      truncatePluginOutput(oc.Err, 1000),
					DurationMs: time.Since(start).Milliseconds(),
				}
			}(i, host)
		}
		wg.Wait()
	case model.PluginTypeLocal:
		if role != model.RoleAdmin {
			return nil, nil, errors.New("仅管理员可运行本地插件")
		}
		results = []PluginRunResult{s.runLocal(p, *action, params, timeout)}
	default:
		return nil, nil, errors.New("不支持的插件类型")
	}

	status, success := pluginRunStatus(results)
	paramsJSON, _ := json.Marshal(params)
	resultsJSON, _ := json.Marshal(results)
	ended := time.Now()
	run := &model.PluginRun{
		PluginID:     p.ID,
		PluginKey:    p.Key,
		PluginName:   p.Name,
		ActionID:     action.ID,
		ActionName:   action.Name,
		Operator:     operator,
		ParamsJSON:   string(paramsJSON),
		Status:       status,
		HostCount:    len(results),
		SuccessCount: success,
		ResultsJSON:  string(resultsJSON),
		StartedAt:    started,
		EndedAt:      &ended,
	}
	if err := s.db.Create(run).Error; err != nil {
		return nil, nil, errors.New("保存插件运行记录失败")
	}
	return run, results, nil
}

func (s *PluginService) runLocal(p *model.Plugin, action PluginAction, params map[string]string, timeout time.Duration) PluginRunResult {
	start := time.Now()
	result := PluginRunResult{HostName: "OpsDeck 平台服务器", IP: "本机", Status: model.ExecFailed, ExitCode: -1}
	fail := func(msg string) PluginRunResult {
		result.Error = msg
		result.Output = ""
		result.DurationMs = time.Since(start).Milliseconds()
		return result
	}
	pluginDir := filepath.Join(s.dir, p.Key)
	absDir, err := filepath.Abs(pluginDir)
	if err != nil {
		return fail("插件目录无效")
	}
	entryPath := filepath.Join(absDir, filepath.FromSlash(action.Entry))
	absEntry, err := filepath.Abs(entryPath)
	if err != nil {
		return fail("入口文件路径无效")
	}
	rel, err := filepath.Rel(absDir, absEntry)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return fail("入口文件路径非法")
	}
	st, err := os.Lstat(absEntry)
	if err != nil {
		return fail("入口文件不存在：" + action.Entry)
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return fail("入口文件必须是插件目录内的普通文件")
	}
	args := make([]string, len(action.Args))
	for i, arg := range action.Args {
		args[i] = expandPluginTemplate(arg, params, false)
	}
	paramJSON, _ := json.Marshal(params)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, absEntry, args...)
	cmd.Dir = absDir
	cmd.Stdin = bytes.NewReader(append(paramJSON, '\n'))
	env := append(os.Environ(),
		"PLUGIN_ID="+p.Key,
		"PLUGIN_ACTION="+action.ID,
		"PLUGIN_DIR="+absDir,
		"PLUGIN_PARAMS="+string(paramJSON),
	)
	for k, v := range params {
		env = append(env, "PLUGIN_PARAM_"+strings.ToUpper(strings.ReplaceAll(k, "-", "_"))+"="+v)
	}
	cmd.Env = env
	out := &limitedBuffer{max: 256 << 10}
	cmd.Stdout = out
	cmd.Stderr = out
	err = cmd.Run()
	output := strings.TrimRight(out.buf.String(), "\n")
	if out.truncated {
		output += "\n...[输出内容过长，已截断]"
	}
	result.Output = output
	result.DurationMs = time.Since(start).Milliseconds()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.ExitCode = -1
			result.Error = fmt.Sprintf("执行超时（%s）", timeout)
			return result
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = -1
		}
		result.Error = err.Error()
		return result
	}
	result.Status = model.ExecSuccess
	result.ExitCode = 0
	return result
}

// ParsePluginRunParams 解析插件运行记录参数。
func ParsePluginRunParams(run *model.PluginRun) map[string]string {
	out := map[string]string{}
	if run == nil || strings.TrimSpace(run.ParamsJSON) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(run.ParamsJSON), &out)
	return out
}

// ParsePluginRunResults 解析插件运行记录结果。
func ParsePluginRunResults(run *model.PluginRun) []PluginRunResult {
	out := make([]PluginRunResult, 0)
	if run == nil || strings.TrimSpace(run.ResultsJSON) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(run.ResultsJSON), &out)
	return out
}
