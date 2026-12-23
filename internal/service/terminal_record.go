package service

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"opsplatform/internal/model"
)

const (
	// maxTerminalOutputBytes 是单个终端会话最多保留的原始输出字节数（1 MiB）。
	maxTerminalOutputBytes = 1 << 20
	// maxTerminalCommandRunes 是单条记录命令的最大字符数。
	maxTerminalCommandRunes = 4000
	terminalFlushInterval   = 800 * time.Millisecond
)

// TerminalRecorder 记录一次 Web 终端会话的输入命令与原始输出，并周期性落库。
type TerminalRecorder struct {
	db *gorm.DB
	id uint

	mu             sync.Mutex
	pendingOut     strings.Builder
	commands       []model.TerminalCommand
	commandsDirty  bool
	outBytes       int
	truncated      bool
	truncatedDirty bool
	line           []rune
	escState       int // 0 普通；1 ESC 后；2 CSI 中；3 SS3 后一位

	stopCh    chan struct{}
	doneCh    chan struct{}
	closeOnce sync.Once
}

// StartTerminalRecorder 创建终端会话记录并启动后台落库协程。
func StartTerminalRecorder(db *gorm.DB, host *model.Host, operator string) (*TerminalRecorder, error) {
	if db == nil || host == nil {
		return nil, gorm.ErrInvalidDB
	}
	sess := &model.TerminalSession{
		HostID:    host.ID,
		HostName:  host.Name,
		IP:        host.IP,
		HostUser:  host.Username,
		Operator:  operator,
		Status:    "running",
		StartedAt: time.Now(),
	}
	if err := db.Create(sess).Error; err != nil {
		return nil, err
	}
	r := &TerminalRecorder{
		db:     db,
		id:     sess.ID,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	go r.loop()
	return r, nil
}

func (r *TerminalRecorder) loop() {
	ticker := time.NewTicker(terminalFlushInterval)
	defer ticker.Stop()
	defer close(r.doneCh)
	for {
		select {
		case <-ticker.C:
			r.Flush()
		case <-r.stopCh:
			r.Flush()
			return
		}
	}
}

// WriteOutput 记录服务端返回的终端输出（原始流，包含 ANSI 转义序列）。
func (r *TerminalRecorder) WriteOutput(p []byte) {
	if len(p) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.truncated {
		return
	}
	remaining := maxTerminalOutputBytes - r.outBytes
	if remaining <= 0 {
		r.truncated = true
		r.truncatedDirty = true
		r.pendingOut.WriteString("\r\n[输出内容超过 1 MiB，后续内容已截断]\r\n")
		return
	}
	if len(p) > remaining {
		r.pendingOut.Write(p[:remaining])
		r.outBytes += remaining
		r.truncated = true
		r.truncatedDirty = true
		r.pendingOut.WriteString("\r\n[输出内容超过 1 MiB，后续内容已截断]\r\n")
		return
	}
	r.pendingOut.Write(p)
	r.outBytes += len(p)
}

func (r *TerminalRecorder) appendCommandLocked(cmd string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	runes := []rune(cmd)
	if len(runes) > maxTerminalCommandRunes {
		cmd = string(runes[:maxTerminalCommandRunes]) + "…"
	}
	r.commands = append(r.commands, model.TerminalCommand{At: time.Now(), Command: cmd})
	r.commandsDirty = true
}

// WriteInput 记录用户键入的内容，并按行提取命令（处理退格、Ctrl+C、Ctrl+U、ANSI 转义序列等）。
func (r *TerminalRecorder) WriteInput(data string) {
	if data == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ch := range data {
		switch r.escState {
		case 1:
			switch ch {
			case '[':
				r.escState = 2
			case 'O':
				r.escState = 3
			default:
				r.escState = 0
			}
			continue
		case 2:
			if ch >= 0x40 && ch <= 0x7e {
				r.escState = 0
			}
			continue
		case 3:
			r.escState = 0
			continue
		}

		switch {
		case ch == 0x1b:
			r.escState = 1
		case ch == '\r' || ch == '\n':
			if len(r.line) > 0 {
				r.appendCommandLocked(string(r.line))
				r.line = r.line[:0]
			}
		case ch == 0x7f || ch == 0x08:
			if len(r.line) > 0 {
				r.line = r.line[:len(r.line)-1]
			}
		case ch == 0x03: // Ctrl+C
			if len(r.line) > 0 {
				r.appendCommandLocked(string(r.line) + "^C")
				r.line = r.line[:0]
			}
		case ch == 0x15: // Ctrl+U
			r.line = r.line[:0]
		case ch == '\t':
			// 忽略 Tab 补全键
		case ch < 0x20 || ch == 0x7f:
			// 忽略其他控制字符
		default:
			if len(r.line) < maxTerminalCommandRunes {
				r.line = append(r.line, ch)
			}
		}
	}
}

// Flush 将暂存的输出与命令写入数据库。
func (r *TerminalRecorder) Flush() {
	r.mu.Lock()
	out := r.pendingOut.String()
	r.pendingOut.Reset()
	var cmdJSON string
	cmdsDirty := r.commandsDirty
	cmdCount := len(r.commands)
	if cmdsDirty {
		raw, _ := json.Marshal(r.commands)
		cmdJSON = string(raw)
		r.commandsDirty = false
	}
	truncDirty := r.truncatedDirty
	r.truncatedDirty = false
	r.mu.Unlock()

	updates := map[string]any{}
	if out != "" {
		updates["output_data"] = gorm.Expr("output_data || ?", out)
	}
	if cmdsDirty {
		updates["commands_json"] = cmdJSON
		updates["command_count"] = cmdCount
	}
	if truncDirty {
		updates["truncated"] = true
	}
	if len(updates) == 0 {
		return
	}
	_ = r.db.Model(&model.TerminalSession{}).Where("id = ?", r.id).Updates(updates).Error
}

// Stop 结束记录：刷出剩余数据并更新会话状态与结束时间。可安全重复调用。
func (r *TerminalRecorder) Stop(status string) {
	if r == nil {
		return
	}
	r.closeOnce.Do(func() {
		close(r.stopCh)
		<-r.doneCh
		if status == "" {
			status = "closed"
		}
		now := time.Now()
		_ = r.db.Model(&model.TerminalSession{}).Where("id = ?", r.id).Updates(map[string]any{
			"status":   status,
			"ended_at": now,
		}).Error
	})
}

// CloseStaleTerminalSessions 将数据库中残留为 running 的终端会话标记为已结束。
// 服务重启或异常退出后旧进程的终端会话已不存在；结束时间取最后一条已记录命令的时间
// （不早于开始时间，不晚于当前时间），避免记录永远停留在「进行中」。
func CloseStaleTerminalSessions(db *gorm.DB) (int64, error) {
	if db == nil {
		return 0, nil
	}
	var sessions []model.TerminalSession
	if err := db.Where("status = ?", "running").Find(&sessions).Error; err != nil {
		return 0, err
	}
	now := time.Now()
	var closed int64
	for i := range sessions {
		s := &sessions[i]
		endedAt := s.StartedAt
		if strings.TrimSpace(s.CommandsJSON) != "" {
			var cmds []model.TerminalCommand
			if err := json.Unmarshal([]byte(s.CommandsJSON), &cmds); err == nil {
				for _, c := range cmds {
					if c.At.After(endedAt) {
						endedAt = c.At
					}
				}
			}
		}
		if s.Protocol == model.ProtocolRDP && db.Migrator().HasTable(&model.RdpVideoChunk{}) {
			var last model.RdpVideoChunk
			if err := db.Select("created_at").Where("session_id = ?", s.ID).Order("created_at desc").First(&last).Error; err == nil && last.CreatedAt.After(endedAt) {
				endedAt = last.CreatedAt
			}
		}
		if endedAt.After(now) {
			endedAt = now
		}
		res := db.Model(&model.TerminalSession{}).Where("id = ? AND status = ?", s.ID, "running").Updates(map[string]any{
			"status":   "closed",
			"ended_at": endedAt,
		})
		if res.Error != nil {
			return closed, res.Error
		}
		closed += res.RowsAffected
	}
	return closed, nil
}

// SessionID 返回本次记录的会话 ID。
func (r *TerminalRecorder) SessionID() uint {
	if r == nil {
		return 0
	}
	return r.id
}
