package service

import (
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"

	"opsplatform/internal/model"
)

// sshOSDetectCommand 优先读取标准发行版信息，旧发行版回退到 redhat-release，最后使用 uname。
const sshOSDetectCommand = `sh -c 'if [ -r /etc/os-release ]; then cat /etc/os-release; elif [ -r /etc/redhat-release ]; then cat /etc/redhat-release; else uname -sr; fi'`

const sshOSDetectTimeout = 1500 * time.Millisecond

// DetectSSHOS 通过已登录的 SSH 连接识别远程操作系统。
// 识别失败时返回空字符串；SSH 服务端 Banner 中的系统信息作为兜底。
func DetectSSHOS(client *ssh.Client, timeout time.Duration) string {
	if client == nil {
		return ""
	}
	if timeout <= 0 {
		timeout = sshOSDetectTimeout
	}
	outcome := RunCommandWithClient(client, sshOSDetectCommand, timeout)
	if name := parseDetectedOS(outcome.Output); name != "" {
		return name
	}
	return parseSSHServerVersionOS(string(client.ServerVersion()))
}

// parseDetectedOS 解析 os-release、redhat-release 或 uname 的输出。
// 只接受可识别的系统名称，避免把普通命令输出误写入主机 OS 字段。
func parseDetectedOS(output string) string {
	output = strings.TrimSpace(output)
	if output == "" {
		return ""
	}

	fields := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(line[:eq]))
		val := unquoteOSReleaseValue(strings.TrimSpace(line[eq+1:]))
		if key != "" && val != "" {
			fields[key] = val
		}
	}

	if pretty := strings.TrimSpace(fields["PRETTY_NAME"]); pretty != "" {
		return sanitizeOSName(pretty)
	}
	if name := strings.TrimSpace(fields["NAME"]); name != "" {
		version := strings.TrimSpace(fields["VERSION_ID"])
		if version == "" {
			version = strings.TrimSpace(fields["VERSION"])
		}
		if version != "" {
			return sanitizeOSName(name + " " + version)
		}
		return sanitizeOSName(name)
	}

	firstLine := ""
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			firstLine = line
			break
		}
	}
	lower := strings.ToLower(firstLine)
	switch {
	case strings.HasPrefix(lower, "linux "):
		return "Linux"
	case strings.HasPrefix(lower, "freebsd "):
		return "FreeBSD"
	case strings.HasPrefix(lower, "openbsd "):
		return "OpenBSD"
	case strings.HasPrefix(lower, "netbsd "):
		return "NetBSD"
	case strings.HasPrefix(lower, "darwin "):
		return "macOS"
	}

	knownNames := []string{
		"centos", "ubuntu", "debian", "rocky", "almalinux", "red hat", "fedora",
		"opensuse", "suse", "kali", "oracle linux", "windows",
	}
	for _, name := range knownNames {
		if strings.Contains(lower, name) {
			return sanitizeOSName(firstLine)
		}
	}
	return ""
}

func parseSSHServerVersionOS(version string) string {
	lower := strings.ToLower(version)
	switch {
	case strings.Contains(lower, "windows"):
		return "Windows"
	case strings.Contains(lower, "ubuntu"):
		return "Ubuntu"
	case strings.Contains(lower, "debian"):
		return "Debian"
	case strings.Contains(lower, "centos"):
		return "CentOS"
	case strings.Contains(lower, "freebsd"):
		return "FreeBSD"
	case strings.Contains(lower, "linux"):
		return "Linux"
	}
	return ""
}

func unquoteOSReleaseValue(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
		return v[1 : len(v)-1]
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return strings.ReplaceAll(v[1:len(v)-1], `\'`, `'`)
	}
	return v
}

func sanitizeOSName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) > 64 {
		s = strings.TrimSpace(string(r[:64]))
	}
	return s
}

func storedHostOS(db *gorm.DB, hostID uint) string {
	if db == nil || hostID == 0 {
		return ""
	}
	var stored model.Host
	if err := db.Select("os").First(&stored, hostID).Error; err != nil {
		return ""
	}
	return strings.TrimSpace(stored.OS)
}

// saveHostOSIfEmpty 只在主机 OS 为空时写入识别结果，不覆盖用户手动填写的系统类型。
func saveHostOSIfEmpty(db *gorm.DB, host *model.Host, detected string) string {
	if host == nil {
		return ""
	}
	if existing := strings.TrimSpace(host.OS); existing != "" {
		return existing
	}
	if existing := storedHostOS(db, host.ID); existing != "" {
		host.OS = existing
		return existing
	}
	detected = sanitizeOSName(detected)
	if detected == "" {
		return ""
	}
	host.OS = detected
	if db != nil && host.ID > 0 {
		_ = db.Model(&model.Host{}).
			Where("id = ? AND (os IS NULL OR TRIM(os) = '')", host.ID).
			Update("os", detected).Error
	}
	return detected
}

// ApplyRDPOS 在 RDP 握手成功后，为主机补充 Windows 系统类型（仅当 OS 为空时）。
func ApplyRDPOS(db *gorm.DB, host *model.Host) string {
	if host == nil {
		return ""
	}
	return saveHostOSIfEmpty(db, host, "Windows")
}

// detectAndSaveHostOS 在 SSH 连接成功后自动识别系统并回填主机资产。
func (d *HostDialer) detectAndSaveHostOS(host *model.Host, client *ssh.Client) {
	if host == nil || client == nil || strings.TrimSpace(host.OS) != "" {
		return
	}
	if existing := storedHostOS(d.db, host.ID); existing != "" {
		host.OS = existing
		return
	}
	saveHostOSIfEmpty(d.db, host, DetectSSHOS(client, sshOSDetectTimeout))
}
