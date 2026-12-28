package api

import (
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

// RDCleanPath（IronRDP WebSocket 代理协议）版本号，3389 + 1。
const rdcpVersion = 3390

// 最小化的 ASN.1 DER 编解码辅助函数，用于 RDCleanPath PDU。
func derWrap(tag byte, content []byte) []byte {
	out := make([]byte, 0, 1+5+len(content))
	out = append(out, tag)
	out = append(out, derLength(len(content))...)
	out = append(out, content...)
	return out
}

func derLength(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	var buf [4]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte(n & 0xff)
		n >>= 8
	}
	out := make([]byte, 0, 1+len(buf)-i)
	out = append(out, 0x80|byte(len(buf)-i))
	return append(out, buf[i:]...)
}

func derInt(v int) []byte {
	if v == 0 {
		return derWrap(0x02, []byte{0})
	}
	var buf [8]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte(v & 0xff)
		v >>= 8
	}
	if buf[i]&0x80 != 0 {
		i--
		buf[i] = 0
	}
	return derWrap(0x02, buf[i:])
}

func derContext(n byte, content []byte) []byte { return derWrap(0xa0+n, content) }
func derUTF8(s string) []byte                  { return derWrap(0x0c, []byte(s)) }
func derOctet(b []byte) []byte                 { return derWrap(0x04, b) }

func derConcat(parts ...[]byte) []byte {
	total := 0
	for _, p := range parts {
		total += len(p)
	}
	out := make([]byte, 0, total)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func derReadLength(buf []byte, off int) (int, int, error) {
	if off >= len(buf) {
		return 0, 0, errors.New("der: truncated length")
	}
	first := buf[off]
	if first < 0x80 {
		return int(first), 1, nil
	}
	n := int(first & 0x7f)
	if n == 0 || n > 4 || off+1+n > len(buf) {
		return 0, 0, errors.New("der: invalid length")
	}
	length := 0
	for i := 0; i < n; i++ {
		length = (length << 8) | int(buf[off+1+i])
	}
	return length, 1 + n, nil
}

func derReadTLV(buf []byte, off int) (tag byte, value []byte, total int, err error) {
	if off >= len(buf) {
		return 0, nil, 0, errors.New("der: truncated tag")
	}
	tag = buf[off]
	length, n, err := derReadLength(buf, off+1)
	if err != nil {
		return 0, nil, 0, err
	}
	start := off + 1 + n
	end := start + length
	if end > len(buf) {
		return 0, nil, 0, errors.New("der: truncated value")
	}
	return tag, buf[start:end], end - off, nil
}

type derChild struct {
	tag   byte
	value []byte
}

func derDecodeChildren(buf []byte) ([]derChild, error) {
	out := make([]derChild, 0)
	for off := 0; off < len(buf); {
		tag, val, total, err := derReadTLV(buf, off)
		if err != nil {
			return nil, err
		}
		out = append(out, derChild{tag: tag, value: val})
		off += total
	}
	return out, nil
}

func derDecodeInt(b []byte) int {
	v := 0
	for _, x := range b {
		v = (v << 8) | int(x)
	}
	return v
}

type rdcpRequest struct {
	destination string
	x224Request []byte
}

func parseRDCleanPathRequest(data []byte) (*rdcpRequest, error) {
	tag, outer, _, err := derReadTLV(data, 0)
	if err != nil {
		return nil, err
	}
	if tag != 0x30 {
		return nil, fmt.Errorf("非法的 RDCleanPath 请求（tag 0x%02x）", tag)
	}
	children, err := derDecodeChildren(outer)
	if err != nil {
		return nil, err
	}
	version := -1
	dest := ""
	var x224 []byte
	for _, child := range children {
		switch child.tag & 0x1f {
		case 0:
			if _, val, _, err := derReadTLV(child.value, 0); err == nil {
				version = derDecodeInt(val)
			}
		case 2:
			if _, val, _, err := derReadTLV(child.value, 0); err == nil {
				dest = string(val)
			}
		case 6:
			if _, val, _, err := derReadTLV(child.value, 0); err == nil {
				x224 = append([]byte(nil), val...)
			}
		}
	}
	if version != rdcpVersion {
		return nil, fmt.Errorf("不支持的 RDCleanPath 版本：%d", version)
	}
	if dest == "" {
		return nil, errors.New("RDCleanPath 请求缺少目标地址")
	}
	if len(x224) == 0 {
		return nil, errors.New("RDCleanPath 请求缺少 X.224 协商数据")
	}
	return &rdcpRequest{destination: dest, x224Request: x224}, nil
}

func buildRDCleanPathResponse(serverAddr string, x224Response []byte, certChain [][]byte) []byte {
	certParts := make([][]byte, 0, len(certChain))
	for _, cert := range certChain {
		certParts = append(certParts, derOctet(cert))
	}
	parts := [][]byte{
		derContext(0, derInt(rdcpVersion)),
		derContext(6, derOctet(x224Response)),
		derContext(7, derWrap(0x30, derConcat(certParts...))),
		derContext(9, derUTF8(serverAddr)),
	}
	return derWrap(0x30, derConcat(parts...))
}

func buildRDCleanPathError(errorCode, httpStatus int) []byte {
	inner := [][]byte{derContext(0, derInt(errorCode))}
	if httpStatus > 0 {
		inner = append(inner, derContext(1, derInt(httpStatus)))
	}
	parts := [][]byte{
		derContext(0, derInt(rdcpVersion)),
		derContext(1, derWrap(0x30, derConcat(inner...))),
	}
	return derWrap(0x30, derConcat(parts...))
}

// rdpHandshake 连接 RDP 服务器：发送 X.224 协商、读取确认，完成 TLS 握手并返回证书链。
func rdpHandshake(serverAddr string, x224Request []byte) (*tls.Conn, []byte, [][]byte, error) {
	conn, err := net.DialTimeout("tcp", serverAddr, 15*time.Second)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("TCP 连接 RDP 服务器失败：%v", err)
	}
	fail := func(err error) (*tls.Conn, []byte, [][]byte, error) {
		_ = conn.Close()
		return nil, nil, nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := conn.Write(x224Request); err != nil {
		return fail(fmt.Errorf("发送 X.224 协商请求失败：%v", err))
	}
	header := make([]byte, 4)
	if _, err := io.ReadFull(conn, header); err != nil {
		return fail(fmt.Errorf("读取 X.224 响应失败：%v", err))
	}
	if header[0] != 3 {
		return fail(errors.New("无效的 X.224 响应"))
	}
	length := int(binary.BigEndian.Uint16(header[2:4]))
	if length < 4 {
		return fail(errors.New("无效的 X.224 响应长度"))
	}
	x224Response := make([]byte, length)
	copy(x224Response[:4], header)
	if _, err := io.ReadFull(conn, x224Response[4:]); err != nil {
		return fail(fmt.Errorf("读取 X.224 响应失败：%v", err))
	}

	serverHost, _, _ := net.SplitHostPort(serverAddr)
	tlsConn := tls.Client(conn, &tls.Config{
		InsecureSkipVerify: true, // RDP 服务器通常使用自签名证书，证书由浏览器端校验/展示
		ServerName:         serverHost,
	})
	if err := tlsConn.Handshake(); err != nil {
		return fail(fmt.Errorf("与 RDP 服务器建立 TLS 失败：%v", err))
	}
	_ = conn.SetDeadline(time.Time{})

	state := tlsConn.ConnectionState()
	chain := make([][]byte, 0, len(state.PeerCertificates))
	for _, cert := range state.PeerCertificates {
		chain = append(chain, cert.Raw)
	}
	return tlsConn, x224Response, chain, nil
}

// rdpProxy 将浏览器的 IronRDP WebSocket 连接代理到数据库登记的主机（RDCleanPath 协议）。
// 目标地址只取自主机记录，忽略客户端上报的 destination，避免被当作任意 TCP 代理使用。
func (h *handler) rdpProxy(c *gin.Context) {
	hostID, err := strconv.ParseUint(c.Query("host_id"), 10, 64)
	if err != nil || hostID == 0 {
		fail(c, http.StatusBadRequest, "缺少主机参数")
		return
	}
	var host model.Host
	if err := h.db.First(&host, hostID).Error; err != nil {
		fail(c, http.StatusNotFound, "主机不存在")
		return
	}
	accountID, ok := h.selectConnectionAccount(c, &host, c.Query("account_id"))
	if !ok {
		return
	}
	if accountID > 0 {
		host.AccountID = &accountID
	}
	if host.Protocol != model.ProtocolRDP {
		fail(c, http.StatusBadRequest, "该主机未配置为 RDP 远程桌面协议")
		return
	}
	if err := service.ResolveHostCredentials(h.db, &host); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	port := host.Port
	if port <= 0 {
		port = 3389
	}
	serverAddr := net.JoinHostPort(host.IP, strconv.Itoa(port))
	sessionRef := sanitizeSessionRef(c.Query("session_ref"))

	ws, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	if sessionRef != "" {
		// WebSocket 连接结束时兜底结束对应操作记录（浏览器崩溃、网络中断等未主动结束时）。
		defer finalizeRdpSessionByRef(h.db, sessionRef)
	}

	var writeMu sync.Mutex
	closed := false
	sendBinary := func(data []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if closed {
			return errors.New("websocket closed")
		}
		_ = ws.SetWriteDeadline(time.Now().Add(15 * time.Second))
		return ws.WriteMessage(websocket.BinaryMessage, data)
	}
	closeWS := func() {
		writeMu.Lock()
		closed = true
		writeMu.Unlock()
		_ = ws.Close()
	}
	closeWSWithReason := func(reason string) {
		writeMu.Lock()
		if !closed {
			closed = true
			_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, reason), time.Now().Add(2*time.Second))
			_ = ws.Close()
		}
		writeMu.Unlock()
	}

	// 第一条消息应为 RDCleanPath Request PDU。
	_ = ws.SetReadDeadline(time.Now().Add(15 * time.Second))
	msgType, reqData, err := ws.ReadMessage()
	if err != nil {
		closeWS()
		return
	}
	_ = ws.SetReadDeadline(time.Time{})
	if msgType != websocket.BinaryMessage {
		_ = sendBinary(buildRDCleanPathError(1, http.StatusBadRequest))
		closeWS()
		return
	}
	req, err := parseRDCleanPathRequest(reqData)
	if err != nil {
		writeAudit(c, h.db, "RDP 连接失败", host.Name+" ("+host.IP+")", err.Error())
		_ = sendBinary(buildRDCleanPathError(1, http.StatusBadRequest))
		closeWS()
		return
	}
	_ = req.destination

	tlsConn, x224Response, certChain, err := rdpHandshake(serverAddr, req.x224Request)
	if err != nil {
		writeAudit(c, h.db, "RDP 连接失败", host.Name+" ("+host.IP+")", err.Error())
		_ = sendBinary(buildRDCleanPathError(1, http.StatusBadGateway))
		closeWS()
		return
	}
	service.ApplyRDPOS(h.db, &host)

	respPDU := buildRDCleanPathResponse(serverAddr, x224Response, certChain)
	if err := sendBinary(respPDU); err != nil {
		_ = tlsConn.Close()
		closeWS()
		return
	}
	writeAudit(c, h.db, "RDP 连接", host.Name+" ("+host.IP+")", fmt.Sprintf("远程桌面端口 %d，用户 %s", port, host.Username))

	// 会话无操作超时：只统计客户端发来的输入消息（键鼠等），远程画面刷新不计为操作。
	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())
	idleStop := make(chan struct{})
	defer close(idleStop)
	auditUser := ctxUsername(c)
	auditIP := c.ClientIP()
	go func() {
		ticker := time.NewTicker(sessionIdleCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-idleStop:
				return
			case <-ticker.C:
				timeout := sessionIdleTimeout(h.db)
				if timeout <= 0 {
					continue
				}
				last := time.Unix(0, lastActivity.Load())
				if !sessionIdleExpired(last, time.Now(), timeout) {
					continue
				}
				writeAuditAs(h.db, auditUser, "RDP 会话超时", host.Name+" ("+host.IP+")", "长时间无操作，自动断开远程桌面会话", auditIP)
				closeWSWithReason("长时间无操作，会话超时已自动断开")
				return
			}
		}
	}()

	done := make(chan struct{}, 2)
	// WebSocket -> TLS
	go func() {
		defer func() { done <- struct{}{} }()
		for {
			mt, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			if mt != websocket.BinaryMessage && mt != websocket.TextMessage {
				continue
			}
			lastActivity.Store(time.Now().UnixNano())
			if _, err := tlsConn.Write(data); err != nil {
				return
			}
		}
	}()
	// TLS -> WebSocket
	go func() {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 32*1024)
		for {
			n, err := tlsConn.Read(buf)
			if n > 0 {
				if werr := sendBinary(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	<-done
	_ = tlsConn.Close()
	closeWS()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}
