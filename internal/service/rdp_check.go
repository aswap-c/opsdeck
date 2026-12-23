package service

import (
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/bouncyball-git/gopher-rdp/protocol/nla"
)

// ErrRDPAuthFailed 表示 RDP 服务器明确拒绝了账号或密码。
var ErrRDPAuthFailed = errors.New("RDP 认证失败")

// ErrRDPNoNLA 表示 RDP 服务器未启用 NLA（CredSSP），当前测试无法验证账号密码。
var ErrRDPNoNLA = errors.New("RDP 服务器未启用 NLA")

// RDP 协议协商常量（MS-RDPBCGR 2.2.1.1.1）。
const (
	rdpProtoRDP      uint32 = 0x00000000
	rdpProtoSSL      uint32 = 0x00000001
	rdpProtoHybrid   uint32 = 0x00000002
	rdpNegTypeRsp    byte   = 0x02
	rdpNegTypeFail   byte   = 0x03
	rdpNegTypeReq    byte   = 0x01
	rdpNegReqLen     int    = 8
	rdpX224CCConfLen int    = 7
)

// rdpNegotiationFailureText 返回 RDP 协商失败码对应的说明（MS-RDPBCGR 2.2.1.2.2）。
func rdpNegotiationFailureText(code uint32) string {
	switch code {
	case 0x01:
		return "服务器要求使用 SSL/TLS"
	case 0x02:
		return "服务器不允许使用 SSL/TLS"
	case 0x03:
		return "服务器证书不可用"
	case 0x04:
		return "协商标志不一致"
	case 0x05:
		return "服务器要求使用 NLA（CredSSP）"
	case 0x06:
		return "服务器要求使用带用户认证的 SSL"
	default:
		return "未知协商错误"
	}
}

// rdpBuildConnectionRequest 构造带 RDP 协商请求的 X.224 Connection Request。
func rdpBuildConnectionRequest(protocols uint32) []byte {
	// TPKT header (4) + X.224 CR (7) + RDP_NEG_REQ (8) = 19 字节。
	pkt := make([]byte, 19)
	pkt[0] = 3 // TPKT version
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	pkt[4] = 0x0e // X.224 length indicator (7)
	pkt[5] = 0xe0 // X.224 CR TPDU
	pkt[11] = rdpNegTypeReq
	pkt[12] = 0x00
	binary.LittleEndian.PutUint16(pkt[13:15], uint16(rdpNegReqLen))
	binary.LittleEndian.PutUint32(pkt[15:19], protocols)
	return pkt
}

// rdpReadTPKT 读取一个完整的 TPKT 报文（包含 4 字节头部）。
func rdpReadTPKT(r io.Reader) ([]byte, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}
	if header[0] != 3 {
		return nil, errors.New("无效的 TPKT 响应")
	}
	length := int(binary.BigEndian.Uint16(header[2:4]))
	if length < 4 || length > 1<<16 {
		return nil, errors.New("无效的 TPKT 响应长度")
	}
	data := make([]byte, length)
	copy(data[:4], header)
	if length > 4 {
		if _, err := io.ReadFull(r, data[4:]); err != nil {
			return nil, err
		}
	}
	return data, nil
}

// rdpParseNegotiationResponse 解析 X.224 Connection Confirm 中服务器选择的协议。
// 返回 selectedProtocol（无协商数据时视为传统 RDP 安全，返回 rdpProtoRDP）。
func rdpParseNegotiationResponse(resp []byte) (uint32, error) {
	// TPKT(4) + X.224 CC(7) = 11 字节；没有协商数据表示服务器选择传统 RDP 安全。
	if len(resp) < 11+4 {
		return rdpProtoRDP, nil
	}
	neg := resp[11:]
	switch neg[0] {
	case rdpNegTypeRsp:
		if len(neg) < 8 {
			return 0, errors.New("RDP 协商响应长度无效")
		}
		return binary.LittleEndian.Uint32(neg[4:8]), nil
	case rdpNegTypeFail:
		if len(neg) < 8 {
			return 0, errors.New("RDP 协商失败响应长度无效")
		}
		code := binary.LittleEndian.Uint32(neg[4:8])
		return 0, fmt.Errorf("RDP 协议协商失败（错误码 %d：%s）", code, rdpNegotiationFailureText(code))
	default:
		return 0, errors.New("未知的 RDP 协商响应类型")
	}
}

// splitRDPUsername 拆分 Windows 登录用户中的域信息：支持 DOMAIN\user，UPN（user@domain）按原样作为用户名。
func splitRDPUsername(raw string) (domain, username string) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "\\"); i >= 0 {
		return raw[:i], raw[i+1:]
	}
	return "", raw
}

// friendlyRDPAuthError 把服务器返回的 NTSTATUS 转成更易懂的提示。
func friendlyRDPAuthError(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "STATUS_LOGON_FAILURE"):
		return "用户名或密码错误"
	case strings.Contains(msg, "STATUS_WRONG_PASSWORD"):
		return "密码错误"
	case strings.Contains(msg, "STATUS_NO_SUCH_USER"):
		return "用户名不存在"
	case strings.Contains(msg, "STATUS_ACCOUNT_LOCKED_OUT"):
		return "账号已被锁定"
	case strings.Contains(msg, "STATUS_ACCOUNT_DISABLED"):
		return "账号已被禁用"
	case strings.Contains(msg, "STATUS_ACCOUNT_EXPIRED"), strings.Contains(msg, "STATUS_PASSWORD_EXPIRED"), strings.Contains(msg, "STATUS_PASSWORD_MUST_CHANGE"):
		return "账号或密码已过期，需要修改密码"
	case strings.Contains(msg, "STATUS_ACCOUNT_RESTRICTION"):
		return "账号受限（可能为登录时段、工作站或登录类型限制）"
	case strings.Contains(msg, "STATUS_INVALID_LOGON_HOURS"):
		return "当前时间不允许该账号登录"
	case strings.Contains(msg, "STATUS_INVALID_WORKSTATION"):
		return "该账号不允许在此工作站登录"
	case strings.Contains(msg, "STATUS_LOGON_TYPE_NOT_GRANTED"):
		return "该账号不允许远程桌面登录"
	case strings.Contains(msg, "SEC_E_NO_AUTHENTICATING_AUTHORITY"):
		return "无法联系域控制器完成认证"
	case strings.Contains(msg, "SEC_E_INVALID_TOKEN"):
		return "服务器返回了无效的认证令牌"
	default:
		return msg
	}
}

// CheckRDPAuth 验证 RDP 主机的账号密码：完成 X.224 协议协商、TLS 握手与 NLA（CredSSP/NTLMv2）认证。
// 返回本次测试耗时；无法验证（服务器未启用 NLA）时返回 ErrRDPNoNLA，账号密码被拒绝时返回 ErrRDPAuthFailed。
func CheckRDPAuth(ip string, port int, username, password string, timeout time.Duration) (time.Duration, error) {
	start := time.Now()
	if strings.TrimSpace(ip) == "" {
		return 0, errors.New("主机 IP 为空")
	}
	if port <= 0 || port > 65535 {
		return 0, errors.New("端口必须在 1-65535 之间")
	}
	if strings.TrimSpace(password) == "" {
		return 0, errors.New("未配置 RDP 登录密码")
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	deadline := start.Add(timeout)
	domain, user := splitRDPUsername(username)
	if user == "" {
		return 0, errors.New("未配置 RDP 登录用户")
	}
	addr := net.JoinHostPort(ip, strconv.Itoa(port))

	// CredSSP 版本与 TLS 版本的回退组合：优先使用默认 TLS 与最高 CredSSP 版本，
	// 仅在非致命失败（老版本服务器或算法不兼容）时逐级回退。
	attempts := []struct {
		minTLS, maxTLS uint16
		credSSP        int
	}{
		{0, 0, nla.MaxCredSSPVersion},
		{tls.VersionTLS12, tls.VersionTLS12, 3},
		{tls.VersionTLS12, tls.VersionTLS12, 2},
		{tls.VersionTLS10, tls.VersionTLS10, 2},
	}

	var lastErr error
	for i, attempt := range attempts {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			if lastErr != nil {
				return time.Since(start), lastErr
			}
			return time.Since(start), errors.New("RDP 连接测试超时")
		}
		err := rdpAuthAttempt(addr, ip, domain, user, password, remaining, deadline, attempt.minTLS, attempt.maxTLS, attempt.credSSP)
		if err == nil {
			return time.Since(start), nil
		}
		lastErr = err
		// 明确结论（账号密码被拒绝、服务器未启用 NLA、端口不可达）无需重试。
		if errors.Is(err, ErrRDPAuthFailed) || errors.Is(err, ErrRDPNoNLA) || errors.Is(err, errRDPPort) {
			return time.Since(start), err
		}
		if i == len(attempts)-1 {
			break
		}
	}
	return time.Since(start), lastErr
}

// errRDPPort 表示 TCP 连接阶段失败（无需重试）。
var errRDPPort = errors.New("RDP 端口不可达")

// rdpAuthAttempt 执行一次完整的 X.224 → TLS → NLA 认证尝试。
func rdpAuthAttempt(addr, host, domain, username, password string, dialTimeout time.Duration, deadline time.Time, minTLS, maxTLS uint16, credSSPVersion int) error {
	conn, err := net.DialTimeout("tcp", addr, dialTimeout)
	if err != nil {
		return fmt.Errorf("%w: %v", errRDPPort, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadline)

	if _, err := conn.Write(rdpBuildConnectionRequest(rdpProtoSSL | rdpProtoHybrid)); err != nil {
		return fmt.Errorf("发送 RDP 协议协商请求失败: %v", err)
	}
	resp, err := rdpReadTPKT(conn)
	if err != nil {
		return fmt.Errorf("读取 RDP 协议协商响应失败: %v", err)
	}
	selected, err := rdpParseNegotiationResponse(resp)
	if err != nil {
		return err
	}
	if selected&rdpProtoHybrid == 0 {
		return fmt.Errorf("%w：服务器选择的协议为 %d（未启用 NLA/CredSSP），无法验证账号密码", ErrRDPNoNLA, selected)
	}

	tlsCfg := &tls.Config{
		InsecureSkipVerify: true, // RDP 服务器通常使用自签名证书；测试连接只验证账号密码
		ServerName:         host,
		MinVersion:         minTLS,
		MaxVersion:         maxTLS,
	}
	tlsConn := tls.Client(conn, tlsCfg)
	if err := tlsConn.Handshake(); err != nil {
		return fmt.Errorf("与 RDP 服务器建立 TLS 失败: %v", err)
	}
	logger := slog.New(slog.DiscardHandler)
	if err := nla.Authenticate(tlsConn, logger, host, domain, username, password, credSSPVersion); err != nil {
		if errors.Is(err, nla.ErrCredentialsFatal) {
			return fmt.Errorf("%w：%s", ErrRDPAuthFailed, friendlyRDPAuthError(err))
		}
		return fmt.Errorf("RDP 认证失败: %s", friendlyRDPAuthError(err))
	}
	return nil
}
