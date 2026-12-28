package database

import (
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"opsplatform/internal/config"
	"opsplatform/internal/model"
)

func Init(cfg *config.Config) (*gorm.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", cfg.DBPath)
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, err
	}
	// SQLite 单连接可彻底避免并发写时的 database is locked。
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	if err := db.AutoMigrate(&model.User{}, &model.AssetAccount{}, &model.Host{}, &model.HostAccount{}, &model.HostGroup{}, &model.JumpRoute{}, &model.Execution{}, &model.CronTask{}, &model.DeployTemplate{}, &model.DeployTemplateFile{}, &model.DeployRun{}, &model.TerminalSession{}, &model.RdpVideoChunk{}, &model.SystemSetting{}, &model.Plugin{}, &model.PluginRun{}, &model.AuditLog{}); err != nil {
		return nil, err
	}
	if err := syncHostAccountBindings(db); err != nil {
		return nil, err
	}
	if err := normalizeHostProtocols(db); err != nil {
		return nil, err
	}
	if err := normalizeSessionProtocols(db); err != nil {
		return nil, err
	}
	if err := syncHostGroups(db); err != nil {
		return nil, err
	}
	if err := migrateLegacyJumpHosts(db); err != nil {
		return nil, err
	}

	if err := seedAdmin(cfg, db); err != nil {
		return nil, err
	}
	return db, nil
}

// syncHostAccountBindings 将旧版 hosts.account_id 自动迁移为一对多的主机账号绑定。
func syncHostAccountBindings(db *gorm.DB) error {
	var hosts []model.Host
	if err := db.Where("account_id IS NOT NULL AND account_id > 0").Find(&hosts).Error; err != nil {
		return err
	}
	for _, host := range hosts {
		var count int64
		if err := db.Model(&model.HostAccount{}).Where("host_id = ? AND account_id = ?", host.ID, *host.AccountID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := db.Create(&model.HostAccount{HostID: host.ID, AccountID: *host.AccountID}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// normalizeHostProtocols 为旧数据补齐连接协议（默认 ssh）。
func normalizeHostProtocols(db *gorm.DB) error {
	return db.Model(&model.Host{}).Where("protocol IS NULL OR protocol = ''").UpdateColumn("protocol", model.ProtocolSSH).Error
}

// normalizeSessionProtocols 为旧操作记录补齐协议（默认 ssh）。
func normalizeSessionProtocols(db *gorm.DB) error {
	return db.Model(&model.TerminalSession{}).Where("protocol IS NULL OR protocol = ''").UpdateColumn("protocol", model.ProtocolSSH).Error
}

// syncHostGroups 将已有主机上使用的分组名同步进 host_groups 表，兼容旧数据。
func syncHostGroups(db *gorm.DB) error {
	var names []string
	if err := db.Model(&model.Host{}).Distinct("group_name").Pluck("group_name", &names).Error; err != nil {
		return err
	}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		var count int64
		if err := db.Model(&model.HostGroup{}).Where("name = ?", name).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := db.Create(&model.HostGroup{Name: name}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func seedAdmin(cfg *config.Config, db *gorm.DB) error {
	var count int64
	if err := db.Model(&model.User{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	admin := &model.User{
		Username:    "admin",
		Password:    string(hash),
		DisplayName: "管理员",
		Role:        model.RoleAdmin,
	}
	if err := db.Create(admin).Error; err != nil {
		return err
	}
	log.Printf("已初始化默认管理员账号 admin（密码来自 OPS_ADMIN_PASSWORD，默认为 admin123，请登录后尽快修改）")
	return nil
}

// migrateLegacyJumpHosts 将旧版主机上的 jump_host_id 字段迁移为独立的主机跳板路由，并清空旧字段。
func migrateLegacyJumpHosts(db *gorm.DB) error {
	var hosts []model.Host
	if err := db.Where("jump_host_id IS NOT NULL").Find(&hosts).Error; err != nil {
		return err
	}
	for _, h := range hosts {
		if h.JumpHostID == nil || *h.JumpHostID == 0 {
			continue
		}
		hostKey := strconv.FormatUint(uint64(h.ID), 10)
		var count int64
		if err := db.Model(&model.JumpRoute{}).Where("target_type = ? AND target_value = ?", model.JumpTargetHost, hostKey).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			route := &model.JumpRoute{
				Name:        "主机 " + h.Name + " 跳板",
				TargetType:  model.JumpTargetHost,
				TargetValue: hostKey,
				JumpHostID:  *h.JumpHostID,
				Enabled:     true,
				Remark:      "由旧版主机跳板机配置自动迁移",
			}
			if err := db.Create(route).Error; err != nil {
				return err
			}
		}
		if err := db.Model(&model.Host{}).Where("id = ?", h.ID).Update("jump_host_id", nil).Error; err != nil {
			return err
		}
	}
	return nil
}
