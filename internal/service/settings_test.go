package service

import (
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"opsplatform/internal/model"
)

func newSettingsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "_settings?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemSetting{}, &model.TerminalSession{}, &model.RdpVideoChunk{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func timePtr(t time.Time) *time.Time { return &t }

func TestOperationRecordRetentionSettingsAndCleanup(t *testing.T) {
	db := newSettingsTestDB(t)

	if got := OperationRecordRetentionDays(db); got != 0 {
		t.Fatalf("default retention = %d, want 0 (permanent)", got)
	}
	if err := SetSetting(db, SettingOperationRecordRetentionDays, "30"); err != nil {
		t.Fatal(err)
	}
	if got := OperationRecordRetentionDays(db); got != 30 {
		t.Fatalf("retention = %d, want 30", got)
	}

	now := timeNow()
	oldClosed := model.TerminalSession{HostName: "old", Status: "closed", StartedAt: now.AddDate(0, 0, -40), EndedAt: timePtr(now.AddDate(0, 0, -40))}
	edgeClosed := model.TerminalSession{HostName: "edge", Status: "closed", StartedAt: now.AddDate(0, 0, -31), EndedAt: timePtr(now.AddDate(0, 0, -31))}
	recentClosed := model.TerminalSession{HostName: "recent", Status: "closed", StartedAt: now.AddDate(0, 0, -5), EndedAt: timePtr(now.AddDate(0, 0, -5))}
	oldRunning := model.TerminalSession{HostName: "oldrun", Status: "running", StartedAt: now.AddDate(0, 0, -60)}
	for _, s := range []*model.TerminalSession{&oldClosed, &edgeClosed, &recentClosed, &oldRunning} {
		if err := db.Create(s).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.RdpVideoChunk{SessionID: oldClosed.ID, Seq: 0, Size: 4, Data: []byte("data")}).Error; err != nil {
		t.Fatal(err)
	}

	cleaned, err := CleanupOperationRecords(db, 30)
	if err != nil {
		t.Fatal(err)
	}
	if cleaned != 2 {
		t.Fatalf("cleaned = %d, want 2", cleaned)
	}
	var left []model.TerminalSession
	if err := db.Order("id ASC").Find(&left).Error; err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, s := range left {
		names[s.HostName] = true
	}
	if names["old"] || names["edge"] || !names["recent"] || !names["oldrun"] {
		t.Fatalf("unexpected remaining sessions: %v", names)
	}
	var chunkCount int64
	if err := db.Model(&model.RdpVideoChunk{}).Count(&chunkCount).Error; err != nil {
		t.Fatal(err)
	}
	if chunkCount != 0 {
		t.Fatalf("expired session video chunks should be removed, got %d", chunkCount)
	}

	// 0 表示永久保留，不清理
	if err := SetSetting(db, SettingOperationRecordRetentionDays, "0"); err != nil {
		t.Fatal(err)
	}
	if n, err := CleanupOperationRecords(db, OperationRecordRetentionDays(db)); err != nil || n != 0 {
		t.Fatalf("retention 0 cleanup = %d, err=%v", n, err)
	}

	// 非法值回退为 0；超过上限截断
	_ = SetSetting(db, SettingOperationRecordRetentionDays, "not-a-number")
	if got := OperationRecordRetentionDays(db); got != 0 {
		t.Fatalf("invalid retention = %d, want 0", got)
	}
	_ = SetSetting(db, SettingOperationRecordRetentionDays, "99999")
	if got := OperationRecordRetentionDays(db); got != MaxOperationRecordRetentionDays {
		t.Fatalf("clamped retention = %d, want %d", got, MaxOperationRecordRetentionDays)
	}
}

func TestRecordCleanerRunOnce(t *testing.T) {
	db := newSettingsTestDB(t)
	now := timeNow()
	old := model.TerminalSession{HostName: "old", Status: "closed", StartedAt: now.AddDate(0, 0, -10), EndedAt: timePtr(now.AddDate(0, 0, -10))}
	keep := model.TerminalSession{HostName: "keep", Status: "closed", StartedAt: now.AddDate(0, 0, -2), EndedAt: timePtr(now.AddDate(0, 0, -2))}
	if err := db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&keep).Error; err != nil {
		t.Fatal(err)
	}
	if err := SetSetting(db, SettingOperationRecordRetentionDays, "5"); err != nil {
		t.Fatal(err)
	}
	NewRecordCleaner(db).runOnce()
	var left []model.TerminalSession
	db.Find(&left)
	if len(left) != 1 || left[0].HostName != "keep" {
		t.Fatalf("cleaner should remove only expired record, left=%+v", left)
	}
}

func TestSessionIdleTimeoutSetting(t *testing.T) {
	db := newSettingsTestDB(t)
	if got := SessionIdleTimeoutMinutes(db); got != 0 {
		t.Fatalf("default idle timeout = %d, want 0", got)
	}
	if err := SetSetting(db, SettingSessionIdleTimeoutMinutes, "30"); err != nil {
		t.Fatal(err)
	}
	if got := SessionIdleTimeoutMinutes(db); got != 30 {
		t.Fatalf("idle timeout = %d, want 30", got)
	}
	if got := SessionIdleTimeout(db); got != 30*time.Minute {
		t.Fatalf("idle timeout duration = %v", got)
	}
	_ = SetSetting(db, SettingSessionIdleTimeoutMinutes, "bad")
	if got := SessionIdleTimeoutMinutes(db); got != 0 {
		t.Fatalf("invalid idle timeout = %d, want 0", got)
	}
	_ = SetSetting(db, SettingSessionIdleTimeoutMinutes, "99999")
	if got := SessionIdleTimeoutMinutes(db); got != MaxSessionIdleTimeoutMinutes {
		t.Fatalf("clamped idle timeout = %d, want %d", got, MaxSessionIdleTimeoutMinutes)
	}
	_ = SetSetting(db, SettingSessionIdleTimeoutMinutes, "0")
	if got := SessionIdleTimeout(db); got != 0 {
		t.Fatalf("disabled idle timeout = %v, want 0", got)
	}
}
