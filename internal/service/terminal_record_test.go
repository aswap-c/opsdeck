package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"opsplatform/internal/model"
)

func newRecorderTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "_rec?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.TerminalSession{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestTerminalRecorderCommandsAndOutput(t *testing.T) {
	db := newRecorderTestDB(t)
	host := &model.Host{ID: 3, Name: "web-01", IP: "10.0.0.5", Username: "root"}
	rec, err := StartTerminalRecorder(db, host, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if rec.SessionID() == 0 {
		t.Fatal("session id should not be zero")
	}

	// 退格修正
	rec.WriteInput("lss\x7f -l\r")
	// 方向键（ANSI 转义序列）应被忽略
	rec.WriteInput("\x1b[Aecho hi\r")
	// 中文命令
	rec.WriteInput("echo 你好\r")
	// Ctrl+C 记录当前行为命令
	rec.WriteInput("sleep 100\x03")
	// Ctrl+U 清空当前行
	rec.WriteInput("garbage\x15exit\n")
	rec.WriteInput("   \r")

	rec.WriteOutput([]byte("hello\r\n"))
	rec.WriteOutput([]byte("world"))
	rec.Stop("closed")
	rec.Stop("closed") // 重复调用安全

	var sess model.TerminalSession
	if err := db.First(&sess, rec.SessionID()).Error; err != nil {
		t.Fatal(err)
	}
	if sess.Status != "closed" || sess.EndedAt == nil {
		t.Fatalf("session not closed properly: %+v", sess)
	}
	if sess.HostName != "web-01" || sess.HostUser != "root" || sess.Operator != "admin" || sess.HostID != 3 {
		t.Errorf("unexpected session meta: %+v", sess)
	}
	if sess.OutputData != "hello\r\nworld" {
		t.Errorf("output = %q", sess.OutputData)
	}
	if sess.CommandCount != 5 {
		t.Errorf("command_count = %d, want 5", sess.CommandCount)
	}
	var cmds []model.TerminalCommand
	if err := json.Unmarshal([]byte(sess.CommandsJSON), &cmds); err != nil {
		t.Fatalf("unmarshal commands: %v", err)
	}
	want := []string{"ls -l", "echo hi", "echo 你好", "sleep 100^C", "exit"}
	if len(cmds) != len(want) {
		t.Fatalf("commands = %+v, want %v", cmds, want)
	}
	for i := range want {
		if cmds[i].Command != want[i] {
			t.Errorf("command[%d] = %q, want %q", i, cmds[i].Command, want[i])
		}
		if cmds[i].At.IsZero() || time.Since(cmds[i].At) > time.Minute {
			t.Errorf("command[%d] timestamp invalid: %v", i, cmds[i].At)
		}
	}
	if sess.Truncated {
		t.Error("session should not be truncated")
	}
}

func TestTerminalRecorderOutputTruncation(t *testing.T) {
	db := newRecorderTestDB(t)
	rec, err := StartTerminalRecorder(db, &model.Host{ID: 1, Name: "h", IP: "1.1.1.1", Username: "root"}, "op")
	if err != nil {
		t.Fatal(err)
	}
	chunk := []byte(strings.Repeat("a", 64*1024))
	for i := 0; i < 20; i++ { // 1.25 MiB
		rec.WriteOutput(chunk)
	}
	rec.Stop("closed")

	var sess model.TerminalSession
	if err := db.First(&sess, rec.SessionID()).Error; err != nil {
		t.Fatal(err)
	}
	if !sess.Truncated {
		t.Error("session should be marked truncated")
	}
	if !strings.Contains(sess.OutputData, "已截断") {
		t.Error("truncated output should contain marker")
	}
	if len(sess.OutputData) > maxTerminalOutputBytes+256 {
		t.Errorf("output length = %d, want <= %d", len(sess.OutputData), maxTerminalOutputBytes+256)
	}
	if !strings.HasPrefix(sess.OutputData, "aaaa") {
		t.Error("output should keep beginning of stream")
	}
}

func TestCloseStaleTerminalSessions(t *testing.T) {
	db := newSettingsTestDB(t)
	base := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	// 残留进行中记录：带命令（结束时间应取最后一条命令时间）
	cmds, _ := json.Marshal([]model.TerminalCommand{
		{At: base.Add(5 * time.Minute), Command: "ls"},
		{At: base.Add(12 * time.Minute), Command: "uptime"},
	})
	withCmds := model.TerminalSession{HostName: "stale-cmd", Status: "running", StartedAt: base, CommandsJSON: string(cmds), CommandCount: 2}
	// 残留进行中记录：没有任何命令（结束时间取开始时间）
	noCmds := model.TerminalSession{HostName: "stale-empty", Status: "running", StartedAt: base}
	// 正常已结束记录不应被修改
	closedAt := base.Add(30 * time.Minute)
	closed := model.TerminalSession{HostName: "done", Status: "closed", StartedAt: base, EndedAt: &closedAt}
	for _, s := range []*model.TerminalSession{&withCmds, &noCmds, &closed} {
		if err := db.Create(s).Error; err != nil {
			t.Fatal(err)
		}
	}

	n, err := CloseStaleTerminalSessions(db)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("closed stale sessions = %d, want 2", n)
	}
	var got []model.TerminalSession
	if err := db.Order("id ASC").Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got[0].Status != "closed" || got[0].EndedAt == nil || !got[0].EndedAt.Equal(base.Add(12*time.Minute)) {
		t.Fatalf("stale with commands not closed correctly: %+v ended=%v", got[0], got[0].EndedAt)
	}
	if got[1].Status != "closed" || got[1].EndedAt == nil || !got[1].EndedAt.Equal(base) {
		t.Fatalf("stale without commands not closed correctly: %+v ended=%v", got[1], got[1].EndedAt)
	}
	if got[2].Status != "closed" || got[2].EndedAt == nil || !got[2].EndedAt.Equal(closedAt) {
		t.Fatalf("already closed session should remain untouched: %+v", got[2])
	}

	// 没有进行中的记录时返回 0
	if n, err := CloseStaleTerminalSessions(db); err != nil || n != 0 {
		t.Fatalf("second cleanup = %d, err=%v", n, err)
	}
}
