package service

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"opsplatform/internal/model"
)

const execConcurrency = 16

// ExecService 负责批量 SSH 执行：创建执行记录后在后台并发跑完并回写结果。
type ExecService struct {
	db      *gorm.DB
	key     []byte
	dialer  *HostDialer
	timeout time.Duration
}

func NewExecService(db *gorm.DB, key []byte) *ExecService {
	return &ExecService{db: db, key: key, dialer: NewHostDialer(db, key), timeout: 60 * time.Second}
}

func uniqueIDs(ids []uint) []uint {
	seen := make(map[uint]struct{}, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// Start 校验参数、创建执行记录并异步执行。onDone 在执行完成后回调最终状态（可为 nil）。
func (s *ExecService) Start(hostIDs []uint, command, operator, source string, onDone func(status string)) (*model.Execution, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil, errors.New("命令不能为空")
	}
	ids := uniqueIDs(hostIDs)
	if len(ids) == 0 {
		return nil, errors.New("请至少选择一台主机")
	}

	var hosts []model.Host
	if err := s.db.Where("id IN ? AND COALESCE(protocol, '') <> ?", ids, model.ProtocolRDP).Find(&hosts).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]model.Host, len(hosts))
	for _, h := range hosts {
		byID[h.ID] = h
	}
	ordered := make([]model.Host, 0, len(ids))
	for _, id := range ids {
		if h, ok := byID[id]; ok {
			ordered = append(ordered, h)
		}
	}
	if len(ordered) == 0 {
		return nil, errors.New("所选主机不存在或不支持 SSH 命令执行（RDP 主机请使用远程桌面）")
	}

	idStrs := make([]string, 0, len(ordered))
	for _, h := range ordered {
		idStrs = append(idStrs, strconv.FormatUint(uint64(h.ID), 10))
	}
	if source == "" {
		source = "manual"
	}
	now := time.Now()
	ex := &model.Execution{
		Command:   command,
		HostIDs:   strings.Join(idStrs, ","),
		Total:     len(ordered),
		Status:    model.ExecRunning,
		Operator:  operator,
		Source:    source,
		StartedAt: now,
	}
	if err := s.db.Create(ex).Error; err != nil {
		return nil, err
	}

	go s.run(ex.ID, ordered, command, onDone)
	return ex, nil
}

func (s *ExecService) run(execID uint, hosts []model.Host, command string, onDone func(string)) {
	results := make([]model.ExecResult, len(hosts))
	sem := make(chan struct{}, execConcurrency)
	var wg sync.WaitGroup

	for i := range hosts {
		host := hosts[i]
		wg.Add(1)
		go func(idx int, h model.Host) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			start := time.Now()
			oc := s.dialer.RunCommand(&h, command, s.timeout)
			results[idx] = model.ExecResult{
				HostID:     h.ID,
				HostName:   h.Name,
				IP:         h.IP,
				Output:     oc.Output,
				ExitCode:   oc.ExitCode,
				Error:      oc.Err,
				DurationMs: time.Since(start).Milliseconds(),
				Success:    oc.Success,
			}
		}(i, host)
	}
	wg.Wait()

	success, failed := 0, 0
	for _, r := range results {
		if r.Success {
			success++
		} else {
			failed++
		}
	}
	status := model.ExecFailed
	switch {
	case failed == 0 && success > 0:
		status = model.ExecSuccess
	case success > 0:
		status = model.ExecPartial
	}

	raw, err := json.Marshal(results)
	if err != nil {
		raw = []byte("[]")
	}
	finished := time.Now()
	s.db.Model(&model.Execution{}).Where("id = ?", execID).Updates(map[string]any{
		"results":       string(raw),
		"success_count": success,
		"fail_count":    failed,
		"status":        status,
		"finished_at":   finished,
	})
	if onDone != nil {
		onDone(status)
	}
}

// ParseResults 解析执行记录中保存的 JSON 结果。
func ParseResults(ex *model.Execution) []model.ExecResult {
	results := make([]model.ExecResult, 0)
	if ex.Results == "" {
		return results
	}
	if err := json.Unmarshal([]byte(ex.Results), &results); err != nil {
		return []model.ExecResult{}
	}
	return results
}
