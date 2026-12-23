package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"

	"opsplatform/internal/model"
	"opsplatform/internal/security"
)

func startFakeTerminalSSH(t *testing.T) (string, int) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if c.User() == "root" && string(p) == "secret" {
				return nil, nil
			}
			return nil, fmt.Errorf("auth denied")
		},
	}
	cfg.AddHostKey(signer)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleFakeTermConn(conn, cfg)
		}
	}()
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return host, port
}

func handleFakeTermConn(nc net.Conn, cfg *ssh.ServerConfig) {
	sconn, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		_ = nc.Close()
		return
	}
	defer sconn.Close()
	go ssh.DiscardRequests(reqs)
	for newCh := range chans {
		if newCh.ChannelType() != "session" {
			_ = newCh.Reject(ssh.UnknownChannelType, "unsupported")
			continue
		}
		go func(chNew ssh.NewChannel) {
			ch, chReqs, err := chNew.Accept()
			if err != nil {
				return
			}
			defer ch.Close()
			for req := range chReqs {
				switch req.Type {
				case "pty-req", "window-change":
					_ = req.Reply(true, nil)
				case "shell":
					_ = req.Reply(true, nil)
					go func() {
						buf := make([]byte, 1024)
						for {
							n, err := ch.Read(buf)
							if n > 0 {
								_, _ = ch.Write(buf[:n])
							}
							if err != nil {
								return
							}
						}
					}()
				default:
					if req.WantReply {
						_ = req.Reply(true, nil)
					}
				}
			}
		}(newCh)
	}
}

func TestTerminalIdleTimeout(t *testing.T) {
	env := newRDPTestEnv(t)
	hostIP, hostPort := startFakeTerminalSSH(t)
	enc, err := security.Encrypt(env.cfg.SecretKey, "secret")
	if err != nil {
		t.Fatal(err)
	}
	h := model.Host{Name: "ssh-idle", IP: hostIP, Port: hostPort, Username: "root", Protocol: model.ProtocolSSH, AuthType: model.AuthPassword, Password: enc, GroupName: "默认分组"}
	if err := env.db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}

	oldTimeout := sessionIdleTimeoutFn
	oldInterval := sessionIdleCheckInterval
	sessionIdleTimeoutFn = func(*gorm.DB) time.Duration { return 200 * time.Millisecond }
	sessionIdleCheckInterval = 30 * time.Millisecond
	defer func() {
		sessionIdleTimeoutFn = oldTimeout
		sessionIdleCheckInterval = oldInterval
	}()

	wsURL := "ws" + strings.TrimPrefix(env.server.URL, "http") + "/api/terminal?host_id=" + strconvUint(h.ID) + "&token=" + env.token + "&cols=80&rows=24"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	ready := false
	for !ready {
		_, data, err := ws.ReadMessage()
		if err != nil {
			t.Fatalf("waiting for ready: %v", err)
		}
		var m wsMsg
		_ = json.Unmarshal(data, &m)
		if m.Type == "ready" {
			ready = true
		} else if m.Type == "error" {
			t.Fatalf("terminal error: %s", m.Msg)
		}
	}

	// 持续输入超过一个超时周期，应保持会话进行中。
	for i := 0; i < 7; i++ {
		if err := ws.WriteJSON(wsMsg{Type: "input", Data: "echo hi\r"}); err != nil {
			t.Fatalf("write input %d failed, session should stay alive with activity: %v", i, err)
		}
		time.Sleep(60 * time.Millisecond)
	}
	var sess model.TerminalSession
	if err := env.db.Order("id DESC").First(&sess).Error; err != nil {
		t.Fatal(err)
	}
	if sess.Status != "running" {
		t.Fatalf("session should stay running while user is active, status=%q", sess.Status)
	}

	// 停止操作后应收到超时退出消息并关闭记录。
	var gotTimeoutExit bool
	deadline := time.Now().Add(3 * time.Second)
	for {
		_ = ws.SetReadDeadline(deadline)
		_, data, err := ws.ReadMessage()
		if err != nil {
			break
		}
		var m wsMsg
		_ = json.Unmarshal(data, &m)
		if m.Type == "exit" && strings.Contains(m.Msg, "超时") {
			gotTimeoutExit = true
		}
	}
	if !gotTimeoutExit {
		t.Fatal("expected terminal timeout exit message")
	}
	closedDeadline := time.Now().Add(time.Second)
	for {
		if err := env.db.First(&sess, sess.ID).Error; err != nil {
			t.Fatal(err)
		}
		if sess.Status == "closed" && sess.EndedAt != nil {
			break
		}
		if time.Now().After(closedDeadline) {
			t.Fatalf("terminal session record not closed: %+v", sess)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSettingsAPISessionIdleTimeout(t *testing.T) {
	env := newRDPTestEnv(t)
	status, out := env.do(t, http.MethodGet, "/api/settings", env.token, nil)
	if status != http.StatusOK || out["session_idle_timeout_minutes"] != float64(0) || out["operation_record_retention_days"] != float64(0) {
		t.Fatalf("default settings unexpected: status=%d out=%v", status, out)
	}

	// 仅更新会话超时，不影响操作记录保存时间
	status, out = env.do(t, http.MethodPut, "/api/settings", env.token, map[string]any{"session_idle_timeout_minutes": 30})
	if status != http.StatusOK || out["session_idle_timeout_minutes"] != float64(30) || out["operation_record_retention_days"] != float64(0) {
		t.Fatalf("update idle timeout failed: status=%d out=%v", status, out)
	}
	status, out = env.do(t, http.MethodGet, "/api/settings", env.token, nil)
	if out["session_idle_timeout_minutes"] != float64(30) {
		t.Fatalf("idle timeout not persisted: %v", out)
	}

	// 仅更新保存时间，不清掉会话超时
	status, out = env.do(t, http.MethodPut, "/api/settings", env.token, map[string]any{"operation_record_retention_days": 7})
	if status != http.StatusOK || out["operation_record_retention_days"] != float64(7) || out["session_idle_timeout_minutes"] != float64(30) {
		t.Fatalf("partial retention update should keep idle setting: status=%d out=%v", status, out)
	}
	// 同时更新两项
	status, out = env.do(t, http.MethodPut, "/api/settings", env.token, map[string]any{"operation_record_retention_days": 0, "session_idle_timeout_minutes": 60})
	if status != http.StatusOK || out["operation_record_retention_days"] != float64(0) || out["session_idle_timeout_minutes"] != float64(60) {
		t.Fatalf("update both settings failed: status=%d out=%v", status, out)
	}

	for _, bad := range []map[string]any{
		{}, {"session_idle_timeout_minutes": -1}, {"session_idle_timeout_minutes": 1441},
		{"session_idle_timeout_minutes": "abc"}, {"operation_record_retention_days": 3651},
	} {
		status, _ = env.do(t, http.MethodPut, "/api/settings", env.token, bad)
		if status != http.StatusBadRequest {
			t.Fatalf("invalid settings %v should be 400, got %d", bad, status)
		}
	}

	var audits int64
	env.db.Model(&model.AuditLog{}).Where("action = ? AND detail LIKE ?", "修改系统设置", "%会话无操作超时：30 分钟%").Count(&audits)
	if audits != 1 {
		t.Fatalf("expected audit for idle timeout update, got %d", audits)
	}
}
