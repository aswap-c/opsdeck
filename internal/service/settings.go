package service

import (
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"opsplatform/internal/model"
)

// SettingOperationRecordRetentionDays 是操作记录保存天数的设置键（0 表示永久保留）。
const SettingOperationRecordRetentionDays = "operation_record_retention_days"

// MaxOperationRecordRetentionDays 是允许配置的最大保存天数。
const MaxOperationRecordRetentionDays = 3650

// SettingSessionIdleTimeoutMinutes 是会话无操作超时时间设置键（单位分钟，0 表示不限制）。
const SettingSessionIdleTimeoutMinutes = "session_idle_timeout_minutes"

// MaxSessionIdleTimeoutMinutes 是允许配置的最大会话无操作超时时间（分钟）。
const MaxSessionIdleTimeoutMinutes = 1440

// GetSetting 读取系统设置项；不存在时返回空字符串。
func GetSetting(db *gorm.DB, key string) (string, error) {
	if db == nil {
		return "", nil
	}
	var setting model.SystemSetting
	err := db.Where("key = ?", key).First(&setting).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", nil
		}
		return "", err
	}
	return setting.Value, nil
}

// SetSetting 写入系统设置项（不存在则创建，存在则更新）。
func SetSetting(db *gorm.DB, key, value string) error {
	setting := model.SystemSetting{Key: key, Value: value}
	return db.Save(&setting).Error
}

// OperationRecordRetentionDays 返回当前操作记录保存天数；未配置或值无效时返回 0（永久保留）。
func OperationRecordRetentionDays(db *gorm.DB) int {
	raw, err := GetSetting(db, SettingOperationRecordRetentionDays)
	if err != nil {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < 0 {
		return 0
	}
	if v > MaxOperationRecordRetentionDays {
		return MaxOperationRecordRetentionDays
	}
	return v
}

// SessionIdleTimeoutMinutes 返回当前会话无操作超时时间（分钟）；未配置或值无效时返回 0（不限制）。
func SessionIdleTimeoutMinutes(db *gorm.DB) int {
	raw, err := GetSetting(db, SettingSessionIdleTimeoutMinutes)
	if err != nil {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < 0 {
		return 0
	}
	if v > MaxSessionIdleTimeoutMinutes {
		return MaxSessionIdleTimeoutMinutes
	}
	return v
}

// SessionIdleTimeout 返回当前会话无操作超时时间；0 表示不限制。
func SessionIdleTimeout(db *gorm.DB) time.Duration {
	return time.Duration(SessionIdleTimeoutMinutes(db)) * time.Minute
}

// CleanupOperationRecords 删除超过保留天数的已结束操作记录，返回删除条数；retentionDays <= 0 时不做清理。
func CleanupOperationRecords(db *gorm.DB, retentionDays int) (int64, error) {
	if db == nil || retentionDays <= 0 {
		return 0, nil
	}
	cutoff := timeNow().AddDate(0, 0, -retentionDays)
	var ids []uint
	if err := db.Model(&model.TerminalSession{}).
		Where("status <> ? AND COALESCE(ended_at, started_at) < ?", "running", cutoff).
		Pluck("id", &ids).Error; err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	var removed int64
	err := db.Transaction(func(tx *gorm.DB) error {
		if tx.Migrator().HasTable(&model.RdpVideoChunk{}) {
			if err := tx.Where("session_id IN ?", ids).Delete(&model.RdpVideoChunk{}).Error; err != nil {
				return err
			}
		}
		res := tx.Where("id IN ?", ids).Delete(&model.TerminalSession{})
		if res.Error != nil {
			return res.Error
		}
		removed = res.RowsAffected
		return nil
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}
