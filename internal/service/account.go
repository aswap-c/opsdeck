package service

import (
	"fmt"

	"gorm.io/gorm"

	"opsplatform/internal/model"
)

// ResolveHostCredentials 如果主机绑定了资产账号，则用账号中的登录用户、认证方式与加密凭据
// 覆盖主机内存字段（不修改数据库），使 SSH 连接统一使用账号凭据。
func ResolveHostCredentials(db *gorm.DB, host *model.Host) error {
	if db == nil || host == nil || host.AccountID == nil || *host.AccountID == 0 {
		return nil
	}
	var acc model.AssetAccount
	if err := db.First(&acc, *host.AccountID).Error; err != nil {
		return fmt.Errorf("绑定的资产账号不存在（ID %d）", *host.AccountID)
	}
	host.AccountName = acc.Name
	host.Username = acc.Username
	host.AuthType = acc.AuthType
	host.Password = acc.Password
	host.PrivateKey = acc.PrivateKey
	return nil
}

// ResolveCredentials 使用 Dialer 关联的数据库解析主机绑定的资产账号凭据。
func (d *HostDialer) ResolveCredentials(host *model.Host) error {
	return ResolveHostCredentials(d.db, host)
}

// FillHostAccounts 为一批主机补充绑定的资产账号信息（账号名称、登录用户、认证方式等），
// 用于列表与详情展示；不修改数据库。
func FillHostAccounts(db *gorm.DB, hosts []model.Host) {
	if db == nil || len(hosts) == 0 {
		return
	}
	ids := make([]uint, 0)
	seen := map[uint]bool{}
	for i := range hosts {
		if hosts[i].AccountID != nil && *hosts[i].AccountID > 0 && !seen[*hosts[i].AccountID] {
			seen[*hosts[i].AccountID] = true
			ids = append(ids, *hosts[i].AccountID)
		}
	}
	accounts := map[uint]model.AssetAccount{}
	if len(ids) > 0 {
		var list []model.AssetAccount
		db.Where("id IN ?", ids).Find(&list)
		for _, a := range list {
			accounts[a.ID] = a
		}
	}
	for i := range hosts {
		h := &hosts[i]
		if h.AccountID != nil && *h.AccountID > 0 {
			if acc, ok := accounts[*h.AccountID]; ok {
				h.AccountName = acc.Name
				h.Username = acc.Username
				h.AuthType = acc.AuthType
				h.HasSecret = acc.Password != "" || acc.PrivateKey != ""
				continue
			}
		}
		h.HasSecret = h.Password != "" || h.PrivateKey != ""
	}
}

// AccountUsedByRDP 检查账号是否被 RDP 主机引用。
func AccountUsedByRDP(db *gorm.DB, accountID uint) (int64, error) {
	var count int64
	err := db.Model(&model.Host{}).Where("account_id = ? AND protocol = ?", accountID, model.ProtocolRDP).Count(&count).Error
	return count, err
}
