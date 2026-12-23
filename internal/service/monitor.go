package service

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"

	"gorm.io/gorm"

	"opsplatform/internal/model"
)

// Monitor 周期性探测主机连通性，维护主机在线状态。配置了跳板机的主机通过跳板隧道探测。
type Monitor struct {
	db       *gorm.DB
	dialer   *HostDialer
	interval time.Duration
}

func NewMonitor(db *gorm.DB, key []byte) *Monitor {
	return &Monitor{db: db, dialer: NewHostDialer(db, key), interval: 30 * time.Second}
}

func (m *Monitor) Run(ctx context.Context) {
	m.checkAll()
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.checkAll()
		}
	}
}

func (m *Monitor) checkAll() {
	var hosts []model.Host
	if err := m.db.Find(&hosts).Error; err != nil {
		return
	}
	routeCtx, _ := LoadJumpRouteContext(m.db)
	sem := make(chan struct{}, 32)
	var wg sync.WaitGroup
	for i := range hosts {
		h := hosts[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			updates := map[string]any{"status": model.HostOffline}
			var err error
			useTunnel := h.Protocol != model.ProtocolRDP && routeCtx != nil && routeCtx.Match(&h) != nil
			if !useTunnel && h.Protocol != model.ProtocolRDP && h.JumpHostID != nil && *h.JumpHostID > 0 {
				useTunnel = true
			}
			if useTunnel {
				var client interface{ Close() error }
				client, err = m.dialer.Dial(&h, 3*time.Second)
				if err == nil {
					_ = client.Close()
				}
			} else {
				port := h.Port
				if port <= 0 {
					port = 22
					if h.Protocol == model.ProtocolRDP {
						port = 3389
					}
				}
				var conn net.Conn
				conn, err = net.DialTimeout("tcp", net.JoinHostPort(h.IP, strconv.Itoa(port)), 2*time.Second)
				if err == nil {
					_ = conn.Close()
				}
			}
			if err == nil {
				updates["status"] = model.HostOnline
				updates["last_seen_at"] = time.Now()
			}
			m.db.Model(&model.Host{}).Where("id = ?", h.ID).Updates(updates)
		}()
	}
	wg.Wait()
}
