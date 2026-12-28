package api

import (
	"errors"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type wsMsg struct {
	Type string `json:"type"`
	Data string `json:"data,omitempty"`
	Cols int    `json:"cols,omitempty"`
	Rows int    `json:"rows,omitempty"`
	Code int    `json:"code,omitempty"`
	Msg  string `json:"msg,omitempty"`
}

type wsWriter struct {
	send func(wsMsg) error
	rec  *service.TerminalRecorder
}

func (w *wsWriter) Write(p []byte) (int, error) {
	if w.rec != nil {
		w.rec.WriteOutput(p)
	}
	if err := w.send(wsMsg{Type: "output", Data: string(p)}); err != nil {
		return 0, err
	}
	return len(p), nil
}

// terminal 将浏览器 WebSocket 桥接到目标主机的 SSH PTY 会话。
func (h *handler) terminal(c *gin.Context) {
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
	if err := h.dialer.ResolveCredentials(&host); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	ws, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	var writeMu sync.Mutex
	closed := false
	send := func(m wsMsg) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if closed {
			return errors.New("websocket closed")
		}
		_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return ws.WriteJSON(m)
	}
	closeWS := func() {
		writeMu.Lock()
		defer writeMu.Unlock()
		if !closed {
			closed = true
			_ = ws.Close()
		}
	}
	defer closeWS()

	client, err := h.dialer.Dial(&host, 10*time.Second)
	if err != nil {
		_ = send(wsMsg{Type: "error", Msg: err.Error()})
		return
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		_ = send(wsMsg{Type: "error", Msg: "创建 SSH 会话失败: " + err.Error()})
		return
	}
	defer session.Close()

	cols, rows := 120, 30
	if v, _ := strconv.Atoi(c.Query("cols")); v > 0 {
		cols = v
	}
	if v, _ := strconv.Atoi(c.Query("rows")); v > 0 {
		rows = v
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		_ = send(wsMsg{Type: "error", Msg: "申请终端 PTY 失败: " + err.Error()})
		return
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		_ = send(wsMsg{Type: "error", Msg: "创建标准输入失败: " + err.Error()})
		return
	}
	rec, recErr := service.StartTerminalRecorder(h.db, &host, ctxUsername(c))
	if recErr != nil || rec == nil {
		rec = nil
	} else {
		defer rec.Stop("closed")
	}
	out := &wsWriter{send: send, rec: rec}
	session.Stdout = out
	session.Stderr = out

	if err := session.Shell(); err != nil {
		_ = send(wsMsg{Type: "error", Msg: "启动 shell 失败: " + err.Error()})
		return
	}
	_ = send(wsMsg{Type: "ready"})

	// 会话无操作超时：仅统计客户端输入/窗口调整等消息，服务端持续输出不计为操作。
	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())
	idleStop := make(chan struct{})
	defer close(idleStop)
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
				_ = send(wsMsg{Type: "exit", Code: 0, Msg: "长时间无操作，会话超时已自动断开"})
				closeWS()
				return
			}
		}
	}()

	go func() {
		waitErr := session.Wait()
		code := 0
		msg := ""
		if waitErr != nil {
			var exitErr *ssh.ExitError
			if errors.As(waitErr, &exitErr) {
				code = exitErr.ExitStatus()
			} else {
				code = -1
				msg = waitErr.Error()
			}
		}
		_ = send(wsMsg{Type: "exit", Code: code, Msg: msg})
		closeWS()
	}()

	for {
		var m wsMsg
		if err := ws.ReadJSON(&m); err != nil {
			return
		}
		lastActivity.Store(time.Now().UnixNano())
		switch m.Type {
		case "input":
			if rec != nil {
				rec.WriteInput(m.Data)
			}
			if _, err := stdin.Write([]byte(m.Data)); err != nil {
				return
			}
		case "resize":
			if m.Cols > 0 && m.Rows > 0 {
				_ = session.WindowChange(m.Rows, m.Cols)
			}
		}
	}
}
