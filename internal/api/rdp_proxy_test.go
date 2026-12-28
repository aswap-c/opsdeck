package api

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"opsplatform/internal/auth"
	"opsplatform/internal/config"
	"opsplatform/internal/model"
	"opsplatform/internal/security"
)

type rdpTestEnv struct {
	db     *gorm.DB
	cfg    *config.Config
	router *gin.Engine
	server *httptest.Server
	token  string
}

func newRDPTestEnv(t *testing.T) *rdpTestEnv {
	t.Helper()
	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "_rdp?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.UserGroup{}, &model.UserGroupMember{}, &model.HostGrant{}, &model.AssetAccount{}, &model.Host{}, &model.HostGroup{}, &model.JumpRoute{}, &model.Execution{}, &model.CronTask{}, &model.DeployTemplate{}, &model.DeployTemplateFile{}, &model.DeployRun{}, &model.AuditLog{}, &model.SystemSetting{}, &model.TerminalSession{}, &model.RdpVideoChunk{}, &model.Plugin{}, &model.PluginRun{}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("rdp-test-secret"))
	cfg := &config.Config{JWTSecret: "rdp-test-jwt", SecretKey: sum[:], PluginDir: t.TempDir()}
	router := NewRouter(cfg, db, nil, nil, nil)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	token, _, err := auth.GenerateToken(cfg.JWTSecret, &model.User{ID: 1, Username: "admin", Role: model.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	return &rdpTestEnv{db: db, cfg: cfg, router: router, server: srv, token: token}
}

func (e *rdpTestEnv) do(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(res.Body)
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func testRDPCert(t *testing.T) (tls.Certificate, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "fake-rdp"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, der
}

// startFakeRDPServer 模拟 RDP 服务器：TCP 收 X.224 请求并回 X.224 Confirm，随后 TLS 握手并回显数据。
func startFakeRDPServer(t *testing.T) (addr string, certDER []byte, gotX224 chan []byte) {
	t.Helper()
	cert, certDER := testRDPCert(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	gotX224 = make(chan []byte, 4)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(10 * time.Second))
				header := make([]byte, 4)
				if _, err := io.ReadFull(c, header); err != nil {
					return
				}
				if header[0] != 3 {
					return
				}
				n := int(binary.BigEndian.Uint16(header[2:4]))
				if n < 4 {
					return
				}
				req := make([]byte, n)
				copy(req[:4], header)
				if _, err := io.ReadFull(c, req[4:]); err != nil {
					return
				}
				select {
				case gotX224 <- req:
				default:
				}
				x224Resp := []byte{0x03, 0x00, 0x00, 0x0b, 0x02, 0xf0, 0x80, 0x00, 0x00, 0x00, 0x00}
				if _, err := c.Write(x224Resp); err != nil {
					return
				}
				_ = c.SetDeadline(time.Time{})
				tlsConn := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				defer tlsConn.Close()
				buf := make([]byte, 4096)
				for {
					n, err := tlsConn.Read(buf)
					if n > 0 {
						if _, werr := tlsConn.Write(append([]byte("echo:"), buf[:n]...)); werr != nil {
							return
						}
					}
					if err != nil {
						return
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), certDER, gotX224
}

func buildTestRDCleanPathRequest(version int, dest string, x224 []byte) []byte {
	parts := [][]byte{
		derContext(0, derInt(version)),
		derContext(2, derUTF8(dest)),
		derContext(6, derOctet(x224)),
	}
	return derWrap(0x30, derConcat(parts...))
}

func parseTestRDCleanPathResponse(t *testing.T, data []byte) (version int, x224 []byte, certs [][]byte, addr string) {
	t.Helper()
	tag, outer, _, err := derReadTLV(data, 0)
	if err != nil || tag != 0x30 {
		t.Fatalf("invalid response outer TLV: tag=%x err=%v", tag, err)
	}
	children, err := derDecodeChildren(outer)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range children {
		switch ch.tag & 0x1f {
		case 0:
			_, val, _, err := derReadTLV(ch.value, 0)
			if err != nil {
				t.Fatal(err)
			}
			version = derDecodeInt(val)
		case 6:
			_, val, _, err := derReadTLV(ch.value, 0)
			if err != nil {
				t.Fatal(err)
			}
			x224 = append([]byte(nil), val...)
		case 7:
			_, seq, _, err := derReadTLV(ch.value, 0)
			if err != nil {
				t.Fatal(err)
			}
			items, err := derDecodeChildren(seq)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range items {
				if item.tag != 0x04 {
					t.Fatalf("cert chain item tag = 0x%02x, want OCTET STRING", item.tag)
				}
				certs = append(certs, append([]byte(nil), item.value...))
			}
		case 9:
			_, val, _, err := derReadTLV(ch.value, 0)
			if err != nil {
				t.Fatal(err)
			}
			addr = string(val)
		}
	}
	return
}

func parseTestRDCleanPathError(t *testing.T, data []byte) (version, errorCode, httpStatus int) {
	t.Helper()
	tag, outer, _, err := derReadTLV(data, 0)
	if err != nil || tag != 0x30 {
		t.Fatalf("invalid error PDU outer: tag=%x err=%v", tag, err)
	}
	children, err := derDecodeChildren(outer)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range children {
		switch ch.tag & 0x1f {
		case 0:
			_, val, _, _ := derReadTLV(ch.value, 0)
			version = derDecodeInt(val)
		case 1:
			_, seq, _, _ := derReadTLV(ch.value, 0)
			inner, _ := derDecodeChildren(seq)
			for _, it := range inner {
				_, val, _, _ := derReadTLV(it.value, 0)
				switch it.tag & 0x1f {
				case 0:
					errorCode = derDecodeInt(val)
				case 1:
					httpStatus = derDecodeInt(val)
				}
			}
		}
	}
	return
}

func TestRDCleanPathDERCodec(t *testing.T) {
	x224 := []byte{0x03, 0x00, 0x00, 0x08, 0x0e, 0xe0, 0x00, 0x00}
	pdu := buildTestRDCleanPathRequest(rdcpVersion, "10.0.0.8:3389", x224)
	req, err := parseRDCleanPathRequest(pdu)
	if err != nil {
		t.Fatalf("parse request: %v", err)
	}
	if req.destination != "10.0.0.8:3389" || !bytes.Equal(req.x224Request, x224) {
		t.Fatalf("unexpected parsed request: %+v", req)
	}

	if _, err := parseRDCleanPathRequest(buildTestRDCleanPathRequest(1, "10.0.0.8:3389", x224)); err == nil {
		t.Error("wrong version should fail")
	}
	if _, err := parseRDCleanPathRequest([]byte{0x02, 0x01, 0x00}); err == nil {
		t.Error("non-sequence should fail")
	}

	resp := buildRDCleanPathResponse("10.0.0.8:3389", []byte{1, 2, 3}, [][]byte{{4, 5}, {6}})
	version, x224Resp, certs, addr := parseTestRDCleanPathResponse(t, resp)
	if version != rdcpVersion || !bytes.Equal(x224Resp, []byte{1, 2, 3}) || len(certs) != 2 || !bytes.Equal(certs[0], []byte{4, 5}) || addr != "10.0.0.8:3389" {
		t.Fatalf("unexpected response decode: version=%d x224=%v certs=%v addr=%q", version, x224Resp, certs, addr)
	}

	errPDU := buildRDCleanPathError(1, http.StatusBadGateway)
	ev, code, status := parseTestRDCleanPathError(t, errPDU)
	if ev != rdcpVersion || code != 1 || status != http.StatusBadGateway {
		t.Fatalf("unexpected error decode: version=%d code=%d status=%d", ev, code, status)
	}
}

func TestHostProtocolAndRDPCredentialsAPI(t *testing.T) {
	env := newRDPTestEnv(t)

	// RDP 主机默认端口 3389、强制密码认证，密钥方式会被拒绝（缺少密码）。
	status, out := env.do(t, http.MethodPost, "/api/hosts", env.token, map[string]any{
		"name": "win-01", "ip": "10.1.1.5", "username": "Administrator",
		"protocol": "rdp", "auth_type": "key", "password": "",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("RDP key auth without password: status=%d out=%v", status, out)
	}

	status, out = env.do(t, http.MethodPost, "/api/hosts", env.token, map[string]any{
		"name": "win-01", "ip": "10.1.1.5", "username": "Administrator",
		"protocol": "rdp", "auth_type": "key", "password": "WinPass!23", "group_name": "windows",
	})
	if status != http.StatusOK {
		t.Fatalf("create RDP host: status=%d out=%v", status, out)
	}
	if out["protocol"] != "rdp" || out["auth_type"] != model.AuthPassword || int(out["port"].(float64)) != 3389 {
		t.Fatalf("unexpected RDP host response: %v", out)
	}
	hostID := uint(out["id"].(float64))

	var stored model.Host
	if err := env.db.First(&stored, hostID).Error; err != nil {
		t.Fatal(err)
	}
	plain, err := security.Decrypt(env.cfg.SecretKey, stored.Password)
	if err != nil || plain != "WinPass!23" {
		t.Fatalf("stored password not encrypted/decrypted correctly: plain=%q err=%v", plain, err)
	}
	if stored.Protocol != model.ProtocolRDP {
		t.Fatalf("stored protocol = %q", stored.Protocol)
	}

	// 非法协议
	status, _ = env.do(t, http.MethodPost, "/api/hosts", env.token, map[string]any{
		"name": "bad", "ip": "10.1.1.6", "username": "root", "protocol": "vnc", "password": "x",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("invalid protocol should be 400, got %d", status)
	}

	// SSH 主机默认协议为 ssh
	status, out = env.do(t, http.MethodPost, "/api/hosts", env.token, map[string]any{
		"name": "linux-01", "ip": "10.1.1.7", "username": "root", "password": "secret",
	})
	if status != http.StatusOK || out["protocol"] != "ssh" || int(out["port"].(float64)) != 22 {
		t.Fatalf("default SSH host unexpected: status=%d out=%v", status, out)
	}
	sshHostID := uint(out["id"].(float64))

	// RDP 凭据接口
	status, out = env.do(t, http.MethodGet, "/api/hosts/"+strconvUint(hostID)+"/rdp-credentials", env.token, nil)
	if status != http.StatusOK {
		t.Fatalf("rdp-credentials: status=%d out=%v", status, out)
	}
	if out["username"] != "Administrator" || out["password"] != "WinPass!23" || int(out["port"].(float64)) != 3389 || out["ip"] != "10.1.1.5" {
		t.Fatalf("rdp-credentials body unexpected: %v", out)
	}
	var audits int64
	env.db.Model(&model.AuditLog{}).Where("action = ?", "打开远程桌面").Count(&audits)
	if audits != 1 {
		t.Fatalf("expected 1 audit for opening desktop, got %d", audits)
	}

	status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconvUint(sshHostID)+"/rdp-credentials", env.token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("rdp-credentials on SSH host should be 400, got %d", status)
	}

	// 只读角色无权获取凭据，匿名用户 401
	viewerToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 2, Username: "viewer", Role: model.RoleViewer})
	if status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconvUint(hostID)+"/rdp-credentials", viewerToken, nil); status != http.StatusForbidden {
		t.Fatalf("viewer rdp-credentials should be 403, got %d", status)
	}
	if status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconvUint(hostID)+"/rdp-credentials", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("anonymous rdp-credentials should be 401, got %d", status)
	}

	// host-check / test 对 RDP 主机验证账号密码：缺少密码直接报错，开放端口也不再直接算成功
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	openPort := ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	defer ln.Close()
	closedLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := closedLn.Addr().(*net.TCPAddr).Port
	_ = closedLn.Close()

	status, out = env.do(t, http.MethodPost, "/api/host-check", env.token, map[string]any{
		"ip": "127.0.0.1", "port": openPort, "username": "Administrator", "protocol": "rdp",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("RDP host-check without password should be 400, got status=%d out=%v", status, out)
	}
	status, out = env.do(t, http.MethodPost, "/api/host-check", env.token, map[string]any{
		"ip": "127.0.0.1", "port": openPort, "username": "Administrator", "protocol": "rdp", "password": "wrong-pass",
	})
	if status != http.StatusOK || out["ok"] != false {
		t.Fatalf("RDP host-check on non-RDP open port should fail, got status=%d out=%v", status, out)
	}
	status, out = env.do(t, http.MethodPost, "/api/host-check", env.token, map[string]any{
		"ip": "127.0.0.1", "port": closedPort, "username": "Administrator", "protocol": "rdp", "password": "wrong-pass",
	})
	if status != http.StatusOK || out["ok"] != false {
		t.Fatalf("RDP host-check closed port unexpected: status=%d out=%v", status, out)
	}

	// 编辑已有主机且密码留空时复用已保存凭据（这里指向关闭端口，验证会发起 RDP 测试并失败）
	status, out = env.do(t, http.MethodPost, "/api/host-check", env.token, map[string]any{
		"ip": "127.0.0.1", "port": closedPort, "username": "Administrator", "protocol": "rdp", "host_id": hostID,
	})
	if status != http.StatusOK || out["ok"] != false {
		t.Fatalf("RDP host-check existing host closed port unexpected: status=%d out=%v", status, out)
	}
	if msg, _ := out["message"].(string); !strings.Contains(msg, "端口") && !strings.Contains(msg, "证书") && !strings.Contains(msg, "协商") {
		t.Fatalf("RDP host-check should attempt real connection, got message=%q", msg)
	}

	// 已保存主机测试：连接失败时置为离线
	env.db.Model(&model.Host{}).Where("id = ?", hostID).Updates(map[string]any{"ip": "127.0.0.1", "port": closedPort})
	status, out = env.do(t, http.MethodPost, "/api/hosts/"+strconvUint(hostID)+"/test", env.token, nil)
	if status != http.StatusOK || out["ok"] != false {
		t.Fatalf("RDP testHost closed port unexpected: status=%d out=%v", status, out)
	}
	env.db.First(&stored, hostID)
	if stored.Status != model.HostOffline {
		t.Fatalf("host status after failed RDP test = %q, want offline", stored.Status)
	}
}

func strconvUint(v uint) string {
	return new(big.Int).SetUint64(uint64(v)).String()
}

func TestRDPProxyEndToEnd(t *testing.T) {
	env := newRDPTestEnv(t)
	addr, certDER, gotX224 := startFakeRDPServer(t)
	host, portStr, _ := net.SplitHostPort(addr)
	port := 0
	for _, ch := range portStr {
		port = port*10 + int(ch-'0')
	}
	enc, err := security.Encrypt(env.cfg.SecretKey, "WinPass!23")
	if err != nil {
		t.Fatal(err)
	}
	h := model.Host{Name: "win-rdp", IP: host, Port: port, Username: "Administrator", Protocol: model.ProtocolRDP, AuthType: model.AuthPassword, Password: enc, GroupName: "默认分组"}
	if err := env.db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}

	wsURL := "ws" + strings.TrimPrefix(env.server.URL, "http") + "/api/rdp/proxy?host_id=" + strconvUint(h.ID) + "&token=" + env.token
	ws, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		if resp != nil {
			t.Fatalf("dial ws: %v (http %d)", err, resp.StatusCode)
		}
		t.Fatalf("dial ws: %v", err)
	}
	defer ws.Close()

	x224Req := []byte{0x03, 0x00, 0x00, 0x08, 0x0e, 0xe0, 0x00, 0x00}
	// 故意填错误 destination，代理必须忽略并使用数据库登记的主机地址。
	if err := ws.WriteMessage(websocket.BinaryMessage, buildTestRDCleanPathRequest(rdcpVersion, "203.0.113.9:3389", x224Req)); err != nil {
		t.Fatal(err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	msgType, respData, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("read RDCleanPath response: %v", err)
	}
	if msgType != websocket.BinaryMessage {
		t.Fatalf("response message type = %d, want binary", msgType)
	}
	version, x224Resp, certs, serverAddr := parseTestRDCleanPathResponse(t, respData)
	if version != rdcpVersion {
		t.Fatalf("response version = %d", version)
	}
	if len(x224Resp) == 0 || x224Resp[0] != 3 || x224Resp[4] != 0x02 {
		t.Fatalf("unexpected X.224 response relaying: %v", x224Resp)
	}
	if len(certs) == 0 || !bytes.Equal(certs[0], certDER) {
		t.Fatalf("certificate chain mismatch: got %d certs, leaf equal=%v", len(certs), len(certs) > 0 && bytes.Equal(certs[0], certDER))
	}
	if serverAddr != addr {
		t.Fatalf("server_addr = %q, want %q", serverAddr, addr)
	}
	select {
	case got := <-gotX224:
		if !bytes.Equal(got, x224Req) {
			t.Fatalf("proxy forwarded x224 %v, want %v", got, x224Req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("fake RDP server did not receive x224 request")
	}

	// TLS 通道已建立，验证 WebSocket 二进制帧在 TLS 内双向转发。
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	var echoed []byte
	for !bytes.Contains(echoed, []byte("echo:ping")) {
		_, data, err := ws.ReadMessage()
		if err != nil {
			t.Fatalf("read echo: %v", err)
		}
		echoed = append(echoed, data...)
	}

	var connCount int64
	env.db.Model(&model.AuditLog{}).Where("action = ?", "RDP 连接").Count(&connCount)
	if connCount != 1 {
		t.Fatalf("expected 1 RDP 连接 audit, got %d", connCount)
	}
}

func TestRDPProxyErrorAndAccessControl(t *testing.T) {
	env := newRDPTestEnv(t)
	enc, _ := security.Encrypt(env.cfg.SecretKey, "pass")
	closedLn, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := closedLn.Addr().(*net.TCPAddr).Port
	_ = closedLn.Close()
	h := model.Host{Name: "win-down", IP: "127.0.0.1", Port: closedPort, Username: "Administrator", Protocol: model.ProtocolRDP, AuthType: model.AuthPassword, Password: enc, GroupName: "默认分组"}
	if err := env.db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	sshHost := model.Host{Name: "linux", IP: "127.0.0.1", Port: 22, Username: "root", Protocol: model.ProtocolSSH, AuthType: model.AuthPassword, Password: enc, GroupName: "默认分组"}
	if err := env.db.Create(&sshHost).Error; err != nil {
		t.Fatal(err)
	}

	wsBase := "ws" + strings.TrimPrefix(env.server.URL, "http") + "/api/rdp/proxy"
	// 未授权
	_, resp, err := websocket.DefaultDialer.Dial(wsBase+"?host_id="+strconvUint(h.ID), nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous proxy should be 401, err=%v resp=%v", err, resp)
	}
	// 非 RDP 主机
	_, resp, err = websocket.DefaultDialer.Dial(wsBase+"?host_id="+strconvUint(sshHost.ID)+"&token="+env.token, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("SSH host proxy should be 400, err=%v resp=%v", err, resp)
	}
	// 只读角色
	viewerToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 3, Username: "viewer", Role: model.RoleViewer})
	_, resp, err = websocket.DefaultDialer.Dial(wsBase+"?host_id="+strconvUint(h.ID)+"&token="+viewerToken, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer proxy should be 403, err=%v resp=%v", err, resp)
	}

	// 目标端口不可达：返回 RDCleanPath Error PDU
	ws, _, err := websocket.DefaultDialer.Dial(wsBase+"?host_id="+strconvUint(h.ID)+"&token="+env.token, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	x224Req := []byte{0x03, 0x00, 0x00, 0x08, 0x0e, 0xe0, 0x00, 0x00}
	if err := ws.WriteMessage(websocket.BinaryMessage, buildTestRDCleanPathRequest(rdcpVersion, "127.0.0.1:3389", x224Req)); err != nil {
		t.Fatal(err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("read error pdu: %v", err)
	}
	version, code, status := parseTestRDCleanPathError(t, data)
	if version != rdcpVersion || code != 1 || status != http.StatusBadGateway {
		t.Fatalf("unexpected error pdu: version=%d code=%d status=%d", version, code, status)
	}

	// 非法版本请求
	ws2, _, err := websocket.DefaultDialer.Dial(wsBase+"?host_id="+strconvUint(h.ID)+"&token="+env.token, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws2.Close()
	if err := ws2.WriteMessage(websocket.BinaryMessage, buildTestRDCleanPathRequest(1, "x:3389", x224Req)); err != nil {
		t.Fatal(err)
	}
	_ = ws2.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err = ws2.ReadMessage()
	if err != nil {
		t.Fatalf("read invalid-version error pdu: %v", err)
	}
	_, code, status = parseTestRDCleanPathError(t, data)
	if code != 1 || status != http.StatusBadRequest {
		t.Fatalf("invalid version error pdu: code=%d status=%d", code, status)
	}

}

func TestRDPProxyIdleTimeout(t *testing.T) {
	env := newRDPTestEnv(t)
	addr, _, _ := startFakeRDPServer(t)
	host, portStr, _ := net.SplitHostPort(addr)
	port := 0
	for _, ch := range portStr {
		port = port*10 + int(ch-'0')
	}
	enc, _ := security.Encrypt(env.cfg.SecretKey, "WinPass!23")
	h := model.Host{Name: "win-idle", IP: host, Port: port, Username: "Administrator", Protocol: model.ProtocolRDP, AuthType: model.AuthPassword, Password: enc, GroupName: "默认分组"}
	if err := env.db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}

	oldTimeout := sessionIdleTimeoutFn
	oldInterval := sessionIdleCheckInterval
	sessionIdleTimeoutFn = func(*gorm.DB) time.Duration { return 180 * time.Millisecond }
	sessionIdleCheckInterval = 30 * time.Millisecond
	defer func() {
		sessionIdleTimeoutFn = oldTimeout
		sessionIdleCheckInterval = oldInterval
	}()

	wsURL := "ws" + strings.TrimPrefix(env.server.URL, "http") + "/api/rdp/proxy?host_id=" + strconvUint(h.ID) + "&token=" + env.token
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	x224Req := []byte{0x03, 0x00, 0x00, 0x08, 0x0e, 0xe0, 0x00, 0x00}
	if err := ws.WriteMessage(websocket.BinaryMessage, buildTestRDCleanPathRequest(rdcpVersion, addr, x224Req)); err != nil {
		t.Fatal(err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, err := ws.ReadMessage(); err != nil {
		t.Fatalf("read handshake response: %v", err)
	}

	// 持续输入（每 60ms 一次，超过单次 180ms 超时窗口）应保持会话不断开。
	for i := 0; i < 7; i++ {
		if err := ws.WriteMessage(websocket.BinaryMessage, []byte("ping")); err != nil {
			t.Fatalf("write ping %d failed, session should stay alive with activity: %v", i, err)
		}
		time.Sleep(60 * time.Millisecond)
	}
	var timeoutAudits int64
	env.db.Model(&model.AuditLog{}).Where("action = ?", "RDP 会话超时").Count(&timeoutAudits)
	if timeoutAudits != 0 {
		t.Fatalf("session should not time out while active, got %d timeout audits", timeoutAudits)
	}

	// 停止操作后应在超时时间内被服务端断开。
	deadline := time.Now().Add(3 * time.Second)
	for {
		_ = ws.SetReadDeadline(deadline)
		_, _, err := ws.ReadMessage()
		if err != nil {
			var ce *websocket.CloseError
			if !errors.As(err, &ce) {
				t.Fatalf("expected websocket close due to idle timeout, got: %v", err)
			}
			if !strings.Contains(ce.Text, "无操作") {
				t.Fatalf("close reason = %q, want idle timeout reason", ce.Text)
			}
			break
		}
	}
	env.db.Model(&model.AuditLog{}).Where("action = ?", "RDP 会话超时").Count(&timeoutAudits)
	if timeoutAudits != 1 {
		t.Fatalf("expected 1 RDP 会话超时 audit, got %d", timeoutAudits)
	}
}
