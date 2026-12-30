package database

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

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

	if err := db.AutoMigrate(&model.User{}, &model.UserGroup{}, &model.UserGroupMember{}, &model.AssetAccount{}, &model.Host{}, &model.HostGroup{}, &model.JumpRoute{}, &model.Execution{}, &model.CronTask{}, &model.Script{}, &model.ScriptRun{}, &model.TerminalSession{}, &model.RdpVideoChunk{}, &model.SystemSetting{}, &model.Plugin{}, &model.PluginRun{}, &model.AuditLog{}); err != nil {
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
	if err := migrateLegacyDeployTemplates(db); err != nil {
		return nil, err
	}

	if err := seedAdmin(cfg, db); err != nil {
		return nil, err
	}
	return db, nil
}

// migrateLegacyDeployTemplates 把旧版「一键部署」的 Shell 模板迁移为脚本执行。
// 旧 Shell 模板的多步骤原样保留；旧 Docker Compose 模板、带模板文件的模板以及
// 引用了 {{dir}} / {{file:...}} 占位符的模板无法等价转换，保留在旧表不再使用。
// 迁移只在旧表存在时执行，成功后旧表保持原样，避免反复迁移。
func migrateLegacyDeployTemplates(db *gorm.DB) error {
	if !db.Migrator().HasTable("deploy_templates") {
		return nil
	}
	type legacyStep struct {
		Name    string `json:"name"`
		Command string `json:"command"`
	}
	type legacyRow struct {
		ID          uint
		Name        string
		Description string
		Type        string
		WorkDir     string
		Steps       string
		Operator    string
		CreatedAt   time.Time
		UpdatedAt   time.Time
	}
	var rows []legacyRow
	if err := db.Raw("SELECT id, name, description, type, work_dir, steps, operator, created_at, updated_at FROM deploy_templates ORDER BY id").Scan(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		tplType := strings.TrimSpace(row.Type)
		if tplType != "" && tplType != "shell" {
			log.Printf("旧版一键部署模板「%s」类型为 %s，无法等价转为脚本，已保留在旧表", row.Name, tplType)
			continue
		}
		if db.Migrator().HasTable("deploy_template_files") {
			var fileCount int64
			if err := db.Table("deploy_template_files").Where("template_id = ?", row.ID).Count(&fileCount).Error; err != nil {
				return err
			}
			if fileCount > 0 {
				log.Printf("旧版一键部署模板「%s」附带 %d 个模板文件，无法等价转为脚本，已保留在旧表", row.Name, fileCount)
				continue
			}
		}
		var legacy []legacyStep
		if err := json.Unmarshal([]byte(row.Steps), &legacy); err != nil || len(legacy) == 0 {
			continue
		}
		hasPlaceholder := false
		for _, st := range legacy {
			if strings.Contains(st.Command, "{{dir}}") || strings.Contains(st.Command, "{{file:") {
				hasPlaceholder = true
				break
			}
		}
		if hasPlaceholder {
			log.Printf("旧版一键部署模板「%s」的步骤使用了 {{dir}} / {{file:...}} 占位符，无法等价转为脚本，已保留在旧表", row.Name)
			continue
		}
		steps := make([]model.ScriptStep, 0, len(legacy))
		for i, st := range legacy {
			name := strings.TrimSpace(st.Name)
			if name == "" {
				name = fmt.Sprintf("步骤 %d", i+1)
			}
			steps = append(steps, model.ScriptStep{Name: name, Content: st.Command})
		}
		raw, err := json.Marshal(steps)
		if err != nil {
			return err
		}
		var exists int64
		if err := db.Model(&model.Script{}).Where("name = ?", row.Name).Count(&exists).Error; err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		script := model.Script{
			Name:        row.Name,
			Description: row.Description,
			Interpreter: model.ScriptInterpreterAuto,
			WorkDir:     row.WorkDir,
			StepsJSON:   string(raw),
			Operator:    row.Operator,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		}
		if err := db.Create(&script).Error; err != nil {
			return err
		}
		log.Printf("已将旧版一键部署模板「%s」迁移为脚本执行", row.Name)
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
