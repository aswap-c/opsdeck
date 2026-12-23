package api

import (
	"time"

	"gorm.io/gorm"

	"opsplatform/internal/service"
)

// sessionIdleTimeoutFn 与 sessionIdleCheckInterval 便于测试替换。
var (
	sessionIdleTimeoutFn     = service.SessionIdleTimeout
	sessionIdleCheckInterval = 2 * time.Second
)

func sessionIdleTimeout(db *gorm.DB) time.Duration {
	return sessionIdleTimeoutFn(db)
}

func sessionIdleExpired(lastActivity, now time.Time, timeout time.Duration) bool {
	return timeout > 0 && now.Sub(lastActivity) >= timeout
}
