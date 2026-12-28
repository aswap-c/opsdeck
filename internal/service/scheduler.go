package service

import (
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	"opsplatform/internal/model"
)

// Scheduler 管理定时任务：数据库为唯一事实来源，cron 实例内保存启用的任务。
type Scheduler struct {
	db      *gorm.DB
	runner  *ExecService
	cron    *cron.Cron
	mu      sync.Mutex
	entries map[uint]cron.EntryID
}

func NewScheduler(db *gorm.DB, runner *ExecService) *Scheduler {
	c := cron.New(cron.WithChain(
		cron.Recover(cron.DefaultLogger),
		cron.SkipIfStillRunning(cron.DefaultLogger),
	))
	return &Scheduler{
		db:      db,
		runner:  runner,
		cron:    c,
		entries: make(map[uint]cron.EntryID),
	}
}

// ValidateCron 校验 5 段标准 cron 表达式（分 时 日 月 周）。
func ValidateCron(expr string) error {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return errors.New("cron 表达式不能为空")
	}
	if _, err := cron.ParseStandard(expr); err != nil {
		return fmt.Errorf("cron 表达式无效: %v", err)
	}
	return nil
}

// Start 加载所有启用任务并启动调度器。
func (s *Scheduler) Start() error {
	var tasks []model.CronTask
	if err := s.db.Where("enabled = ?", true).Find(&tasks).Error; err != nil {
		return err
	}
	for i := range tasks {
		t := tasks[i]
		if err := s.add(&t); err != nil {
			log.Printf("加载定时任务 #%d（%s）失败: %v", t.ID, t.Name, err)
		}
	}
	s.cron.Start()
	return nil
}

func (s *Scheduler) Stop() {
	ctx := s.cron.Stop()
	<-ctx.Done()
}

func (s *Scheduler) add(task *model.CronTask) error {
	if err := ValidateCron(task.CronExpr); err != nil {
		return err
	}
	id := task.ID
	entryID, err := s.cron.AddFunc(task.CronExpr, func() {
		if _, err := s.RunTask(id, "scheduler", "schedule"); err != nil {
			log.Printf("定时任务 #%d 执行失败: %v", id, err)
		}
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.entries[id] = entryID
	s.mu.Unlock()
	return nil
}

// Remove 从调度器中移除任务（不影响数据库记录）。
func (s *Scheduler) Remove(id uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entryID, ok := s.entries[id]; ok {
		s.cron.Remove(entryID)
		delete(s.entries, id)
	}
}

// Sync 根据任务当前状态刷新调度器中的注册情况。
func (s *Scheduler) Sync(task *model.CronTask) error {
	s.Remove(task.ID)
	if !task.Enabled {
		return nil
	}
	return s.add(task)
}

func (s *Scheduler) resolveHosts(task *model.CronTask) ([]model.Host, error) {
	var hosts []model.Host
	switch task.TargetType {
	case "hosts":
		ids := make([]uint, 0)
		for _, part := range strings.Split(task.TargetValue, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := strconv.ParseUint(part, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("目标主机 ID 无效: %s", part)
			}
			ids = append(ids, uint(id))
		}
		if len(ids) == 0 {
			return nil, nil
		}
		if err := s.db.Where("id IN ? AND COALESCE(protocol, '') <> ?", ids, model.ProtocolRDP).Find(&hosts).Error; err != nil {
			return nil, err
		}
	default:
		group := strings.TrimSpace(task.TargetValue)
		if group == "" {
			return nil, nil
		}
		if err := s.db.Where("group_name = ? AND COALESCE(protocol, '') <> ?", group, model.ProtocolRDP).Find(&hosts).Error; err != nil {
			return nil, err
		}
	}
	return hosts, nil
}

func (s *Scheduler) setStatus(taskID uint, status string) {
	s.db.Model(&model.CronTask{}).Where("id = ?", taskID).Update("last_status", status)
}

// RunTask 立即执行一次定时任务，返回对应的执行记录。
func (s *Scheduler) RunTask(taskID uint, operator, source string) (*model.Execution, error) {
	var task model.CronTask
	if err := s.db.First(&task, taskID).Error; err != nil {
		return nil, errors.New("定时任务不存在")
	}
	hosts, err := s.resolveHosts(&task)
	if err != nil {
		return nil, err
	}
	if len(hosts) == 0 {
		s.setStatus(task.ID, model.ExecFailed)
		return nil, errors.New("没有匹配到目标主机")
	}
	ids := make([]uint, 0, len(hosts))
	for _, h := range hosts {
		ids = append(ids, h.ID)
	}
	actor := operator
	if source == "schedule" {
		actor = task.Operator
	}
	allowed, err := UserCanAccessHosts(s.db, actor, ids, model.AccessExecute)
	if err != nil {
		s.setStatus(task.ID, model.ExecFailed)
		return nil, fmt.Errorf("校验定时任务执行权限失败: %v", err)
	}
	if !allowed {
		s.setStatus(task.ID, model.ExecFailed)
		return nil, errors.New("任务创建人已无目标主机的执行权限")
	}
	now := time.Now()
	s.db.Model(&model.CronTask{}).Where("id = ?", task.ID).Updates(map[string]any{
		"last_run_at": now,
		"last_status": model.ExecRunning,
	})
	ex, err := s.runner.Start(ids, task.Command, operator, source, func(status string) {
		s.setStatus(task.ID, status)
	})
	if err != nil {
		s.setStatus(task.ID, model.ExecFailed)
		return nil, err
	}
	return ex, nil
}
