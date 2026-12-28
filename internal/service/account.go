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
	hostIDs := make([]uint, 0, len(hosts))
	for i := range hosts {
		hostIDs = append(hostIDs, hosts[i].ID)
	}
	var links []model.HostAccount
	if err := db.Where("host_id IN ?", hostIDs).Order("id ASC").Find(&links).Error; err != nil {
		links = nil
	}
	linksByHost := map[uint][]model.HostAccount{}
	ids := make([]uint, 0)
	seen := map[uint]bool{}
	for _, link := range links {
		linksByHost[link.HostID] = append(linksByHost[link.HostID], link)
		if !seen[link.AccountID] {
			seen[link.AccountID] = true
			ids = append(ids, link.AccountID)
		}
	}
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
		h.Accounts = make([]model.HostAccountView, 0)
		seenAccount := map[uint]bool{}
		for _, link := range linksByHost[h.ID] {
			if seenAccount[link.AccountID] {
				continue
			}
			seenAccount[link.AccountID] = true
			if acc, ok := accounts[link.AccountID]; ok {
				h.Accounts = append(h.Accounts, model.HostAccountView{
					AccountID: acc.ID,
					Name:      acc.Name,
					Username:  acc.Username,
					AuthType:  acc.AuthType,
					IsDefault: h.AccountID != nil && *h.AccountID == acc.ID,
				})
			}
		}
		// 兼容尚未写入 host_accounts 的旧测试/旧数据：仍返回默认绑定账号。
		if len(h.Accounts) == 0 && h.AccountID != nil && *h.AccountID > 0 {
			if acc, ok := accounts[*h.AccountID]; ok {
				h.Accounts = append(h.Accounts, model.HostAccountView{
					AccountID: acc.ID,
					Name:      acc.Name,
					Username:  acc.Username,
					AuthType:  acc.AuthType,
					IsDefault: true,
				})
			}
		}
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

// AccountHostUsage 返回各资产账号当前引用的主机数（包含旧版 hosts.account_id 和新的多账号绑定）。
func AccountHostUsage(db *gorm.DB) map[uint]int64 {
	counts := map[uint]int64{}
	var rows []struct {
		AccountID uint
		Total     int64
	}
	if err := db.Raw(`SELECT account_id, COUNT(DISTINCT host_id) AS total FROM (
		SELECT host_id, account_id FROM host_accounts
		UNION
		SELECT id AS host_id, account_id FROM hosts WHERE account_id IS NOT NULL
	) x GROUP BY account_id`).Scan(&rows).Error; err != nil {
		return counts
	}
	for _, row := range rows {
		counts[row.AccountID] = row.Total
	}
	return counts
}

func AccountHostCount(db *gorm.DB, accountID uint) (int64, error) {
	return AccountHostUsage(db)[accountID], nil
}

// AccountUsedByRDP 检查账号是否被 RDP 主机引用。
func AccountUsedByRDP(db *gorm.DB, accountID uint) (int64, error) {
	var count int64
	err := db.Model(&model.Host{}).
		Where("protocol = ?", model.ProtocolRDP).
		Where("account_id = ? OR id IN (?)", accountID,
			db.Model(&model.HostAccount{}).Select("host_id").Where("account_id = ?", accountID)).
		Count(&count).Error
	return count, err
}
