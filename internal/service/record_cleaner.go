package service

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"
)

// timeNow 便于测试替换当前时间。
var timeNow = time.Now

// RecordCleaner 定时清理超过保存期限的操作记录；启动时立即执行一次，之后每小时执行一次。
type RecordCleaner struct {
	db       *gorm.DB
	interval time.Duration
}

func NewRecordCleaner(db *gorm.DB) *RecordCleaner {
	return &RecordCleaner{db: db, interval: time.Hour}
}

func (c *RecordCleaner) Run(ctx context.Context) {
	c.runOnce()
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.runOnce()
		}
	}
}

func (c *RecordCleaner) runOnce() {
	days := OperationRecordRetentionDays(c.db)
	if days <= 0 {
		return
	}
	cleaned, err := CleanupOperationRecords(c.db, days)
	if err != nil {
		log.Printf("自动清理过期操作记录失败: %v", err)
		return
	}
	if cleaned > 0 {
		log.Printf("已自动清理 %d 条过期操作记录（保留 %d 天）", cleaned, days)
	}
}
