package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"opsplatform/internal/model"
	"opsplatform/internal/security"
	"opsplatform/internal/service"
)

type hostReq struct {
	Name       string  `json:"name"`
	IP         string  `json:"ip"`
	Port       int     `json:"port"`
	Username   string  `json:"username"`
	Protocol   string  `json:"protocol"`
	AuthType   string  `json:"auth_type"`
	Password   string  `json:"password"`
	PrivateKey string  `json:"private_key"`
	AccountID  uint    `json:"account_id"`
	AccountIDs *[]uint `json:"account_ids"`
	GroupName  string  `json:"group_name"`
	Tags       string  `json:"tags"`
	OS         string  `json:"os"`
	Remark     string  `json:"remark"`
}

func normalizeHostReq(req *hostReq) error {
	req.Name = strings.TrimSpace(req.Name)
	req.IP = strings.TrimSpace(req.IP)
	req.Username = strings.TrimSpace(req.Username)
	req.GroupName = strings.TrimSpace(req.GroupName)
	req.Tags = strings.TrimSpace(req.Tags)
	req.OS = strings.TrimSpace(req.OS)
	req.Remark = strings.TrimSpace(req.Remark)
	req.AuthType = strings.ToLower(strings.TrimSpace(req.AuthType))
	req.Protocol = strings.ToLower(strings.TrimSpace(req.Protocol))

	if req.Name == "" || req.IP == "" {
		return errors.New("名称、IP 为必填项")
	}
	if req.Protocol == "" {
		req.Protocol = model.ProtocolSSH
	}
	if req.Protocol != model.ProtocolSSH && req.Protocol != model.ProtocolRDP {
		return errors.New("连接协议仅支持 ssh 或 rdp")
	}
	if req.Protocol == model.ProtocolRDP {
		req.AuthType = model.AuthPassword
	}
	if req.Port == 0 {
		if req.Protocol == model.ProtocolRDP {
			req.Port = 3389
		} else {
			req.Port = 22
		}
	}
	if req.Port < 1 || req.Port > 65535 {
		return errors.New("端口必须在 1-65535 之间")
	}
	if req.AuthType == "" {
		req.AuthType = model.AuthPassword
	}
	if req.AuthType != model.AuthPassword && req.AuthType != model.AuthKey {
		return errors.New("认证方式仅支持 password 或 key")
	}
	if req.GroupName == "" {
		req.GroupName = "默认分组"
	}
	return nil
}

// resolveHostAccount 校验并应用主机绑定的资产账号：登录用户与认证方式以账号为准。
// 未绑定账号时要求填写登录用户。
func (h *handler) resolveHostAccount(req *hostReq) (*model.AssetAccount, error) {
	if req.AccountID == 0 {
		if req.Username == "" {
			return nil, errors.New("请填写登录用户")
		}
		return nil, nil
	}
	var acc model.AssetAccount
	if err := h.db.First(&acc, req.AccountID).Error; err != nil {
		return nil, errors.New("资产账号不存在")
	}
	if req.Protocol == model.ProtocolRDP && acc.AuthType == model.AuthKey {
		return nil, errors.New("RDP 主机仅支持密码认证的资产账号")
	}
	req.Username = acc.Username
	req.AuthType = acc.AuthType
	return &acc, nil
}

// selectConnectionAccount 校验连接时请求的资产账号。
// 默认（不传 account_id）使用 Host.AccountID；管理员可以选任意已绑定账号，
// 操作员只能使用默认账号。
func (h *handler) selectConnectionAccount(c *gin.Context, host *model.Host, rawAccountID string) (uint, bool) {
	if strings.TrimSpace(rawAccountID) == "" || strings.TrimSpace(rawAccountID) == "0" {
		if host.AccountID != nil && *host.AccountID > 0 {
			return *host.AccountID, true
		}
		return 0, true
	}
	accountID, err := strconv.ParseUint(strings.TrimSpace(rawAccountID), 10, 64)
	if err != nil || accountID == 0 {
		fail(c, http.StatusBadRequest, "资产账号参数无效")
		return 0, false
	}
	if host.AccountID == nil || *host.AccountID == 0 {
		fail(c, http.StatusBadRequest, "该主机未绑定资产账号")
		return 0, false
	}
	var link model.HostAccount
	if err := h.db.Where("host_id = ? AND account_id = ?", host.ID, accountID).First(&link).Error; err != nil {
		fail(c, http.StatusBadRequest, "该资产账号未绑定到当前主机")
		return 0, false
	}
	if ctxRole(c) != model.RoleAdmin && uint(accountID) != *host.AccountID {
		fail(c, http.StatusForbidden, "当前角色只能使用主机默认账号")
		return 0, false
	}
	return uint(accountID), true
}

func hostAccountIDs(req *hostReq) []uint {
	if req.AccountIDs != nil {
		seen := map[uint]bool{}
		ids := make([]uint, 0, len(*req.AccountIDs))
		for _, id := range *req.AccountIDs {
			if id == 0 || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
		return ids
	}
	if req.AccountID > 0 {
		return []uint{req.AccountID}
	}
	return nil
}

// prepareHostAccounts 校验多账号绑定，并确保请求中的 account_id 是绑定账号中的默认账号。
func (h *handler) prepareHostAccounts(req *hostReq, protocol string) ([]uint, error) {
	ids := hostAccountIDs(req)
	if len(ids) == 0 {
		req.AccountID = 0
		return ids, nil
	}
	if req.AccountID > 0 && !containsUint(ids, req.AccountID) {
		return nil, errors.New("默认账号必须是已绑定账号之一")
	}
	if req.AccountID == 0 {
		req.AccountID = ids[0]
	}
	var accounts []model.AssetAccount
	if err := h.db.Where("id IN ?", ids).Find(&accounts).Error; err != nil {
		return nil, errors.New("查询资产账号失败")
	}
	if len(accounts) != len(ids) {
		return nil, errors.New("选择的资产账号不存在")
	}
	if protocol == model.ProtocolRDP {
		for _, acc := range accounts {
			if acc.AuthType == model.AuthKey {
				return nil, errors.New("RDP 主机仅支持密码认证的资产账号")
			}
		}
	}
	return ids, nil
}

func containsUint(values []uint, target uint) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func (h *handler) replaceHostAccounts(hostID uint, accountIDs []uint) error {
	return h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("host_id = ?", hostID).Delete(&model.HostAccount{}).Error; err != nil {
			return err
		}
		for _, accountID := range accountIDs {
			if err := tx.Create(&model.HostAccount{HostID: hostID, AccountID: accountID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (h *handler) listHosts(c *gin.Context) {
	q := h.db.Model(&model.Host{})
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		like := "%" + s + "%"
		q = q.Where("name LIKE ? OR ip LIKE ? OR group_name LIKE ? OR tags LIKE ? OR os LIKE ?", like, like, like, like, like)
	}
	if g := strings.TrimSpace(c.Query("group")); g != "" {
		q = q.Where("group_name = ?", g)
	}

	var hosts []model.Host
	if err := q.Order("id DESC").Find(&hosts).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询主机失败")
		return
	}
	service.FillHostAccounts(h.db, hosts)
	h.fillJumpInfo(hosts)
	c.JSON(http.StatusOK, gin.H{"items": hosts, "total": len(hosts)})
}

func (h *handler) getGroups(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": listGroups(h.db)})
}

func (h *handler) getHost(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var host model.Host
	if err := h.db.First(&host, id).Error; err != nil {
		fail(c, http.StatusNotFound, "主机不存在")
		return
	}
	one := []model.Host{host}
	service.FillHostAccounts(h.db, one)
	h.fillJumpInfo(one)
	host = one[0]
	c.JSON(http.StatusOK, host)
}

func (h *handler) createHost(c *gin.Context) {
	var req hostReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if err := normalizeHostReq(&req); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	accountIDs, err := h.prepareHostAccounts(&req, req.Protocol)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	account, err := h.resolveHostAccount(&req)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	host := model.Host{
		Name:      req.Name,
		IP:        req.IP,
		Port:      req.Port,
		Username:  req.Username,
		Protocol:  req.Protocol,
		AuthType:  req.AuthType,
		GroupName: req.GroupName,
		Tags:      req.Tags,
		OS:        req.OS,
		Remark:    req.Remark,
		Status:    model.HostUnknown,
	}

	if account != nil {
		host.AccountID = &account.ID
	} else {
		switch req.AuthType {
		case model.AuthPassword:
			if req.Password == "" {
				fail(c, http.StatusBadRequest, "请填写登录密码")
				return
			}
			enc, err := security.Encrypt(h.cfg.SecretKey, req.Password)
			if err != nil {
				fail(c, http.StatusInternalServerError, "凭据加密失败")
				return
			}
			host.Password = enc
		case model.AuthKey:
			if strings.TrimSpace(req.PrivateKey) == "" {
				fail(c, http.StatusBadRequest, "请填写登录私钥")
				return
			}
			enc, err := security.Encrypt(h.cfg.SecretKey, req.PrivateKey)
			if err != nil {
				fail(c, http.StatusInternalServerError, "凭据加密失败")
				return
			}
			host.PrivateKey = enc
		}
	}

	if err := h.db.Create(&host).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建主机失败")
		return
	}
	if err := h.replaceHostAccounts(host.ID, accountIDs); err != nil {
		fail(c, http.StatusInternalServerError, "保存主机资产账号失败")
		return
	}
	ensureGroup(h.db, host.GroupName)
	one := []model.Host{host}
	service.FillHostAccounts(h.db, one)
	h.fillJumpInfo(one)
	host = one[0]
	detail := "分组：" + host.GroupName + "，认证方式：" + host.AuthType
	if host.AccountName != "" {
		detail += "，资产账号：" + host.AccountName
	}
	writeAudit(c, h.db, "创建主机", host.Name+" ("+host.IP+")", detail)
	c.JSON(http.StatusOK, host)
}

func (h *handler) updateHost(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var host model.Host
	if err := h.db.First(&host, id).Error; err != nil {
		fail(c, http.StatusNotFound, "主机不存在")
		return
	}
	var req hostReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if err := normalizeHostReq(&req); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	accountIDs, err := h.prepareHostAccounts(&req, req.Protocol)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	account, err := h.resolveHostAccount(&req)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	updates := map[string]any{
		"name":       req.Name,
		"ip":         req.IP,
		"port":       req.Port,
		"username":   req.Username,
		"protocol":   req.Protocol,
		"auth_type":  req.AuthType,
		"group_name": req.GroupName,
		"tags":       req.Tags,
		"os":         req.OS,
		"remark":     req.Remark,
	}

	if account != nil {
		updates["account_id"] = account.ID
		updates["password"] = ""
		updates["private_key"] = ""
	} else {
		updates["account_id"] = nil
		switch req.AuthType {
		case model.AuthPassword:
			if req.Password != "" {
				enc, err := security.Encrypt(h.cfg.SecretKey, req.Password)
				if err != nil {
					fail(c, http.StatusInternalServerError, "凭据加密失败")
					return
				}
				updates["password"] = enc
			} else if host.Password == "" {
				fail(c, http.StatusBadRequest, "请填写登录密码")
				return
			}
		case model.AuthKey:
			if strings.TrimSpace(req.PrivateKey) != "" {
				enc, err := security.Encrypt(h.cfg.SecretKey, req.PrivateKey)
				if err != nil {
					fail(c, http.StatusInternalServerError, "凭据加密失败")
					return
				}
				updates["private_key"] = enc
			} else if host.PrivateKey == "" {
				fail(c, http.StatusBadRequest, "请填写登录私钥")
				return
			}
		}
	}

	if err := h.db.Model(&host).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "更新主机失败")
		return
	}
	ensureGroup(h.db, req.GroupName)
	if err := h.db.First(&host, id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取主机失败")
		return
	}
	if err := h.replaceHostAccounts(host.ID, accountIDs); err != nil {
		fail(c, http.StatusInternalServerError, "保存主机资产账号失败")
		return
	}
	one := []model.Host{host}
	service.FillHostAccounts(h.db, one)
	h.fillJumpInfo(one)
	host = one[0]
	detail := "分组：" + host.GroupName
	if host.AccountName != "" {
		detail += "，资产账号：" + host.AccountName
	}
	writeAudit(c, h.db, "编辑主机", host.Name+" ("+host.IP+")", detail)
	c.JSON(http.StatusOK, host)
}

func (h *handler) deleteHost(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var host model.Host
	if err := h.db.First(&host, id).Error; err != nil {
		fail(c, http.StatusNotFound, "主机不存在")
		return
	}
	var routeRefs int64
	h.db.Model(&model.JumpRoute{}).Where("jump_host_id = ?", host.ID).Count(&routeRefs)
	if routeRefs > 0 {
		fail(c, http.StatusBadRequest, fmt.Sprintf("该主机正被 %d 条跳板路由用作跳板机，请先修改或删除这些路由", routeRefs))
		return
	}
	_ = h.db.Where("target_type = ? AND target_value = ?", model.JumpTargetHost, strconv.FormatUint(uint64(host.ID), 10)).Delete(&model.JumpRoute{}).Error
	if err := h.db.Delete(&host).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除主机失败")
		return
	}
	_ = h.db.Where("host_id = ?", host.ID).Delete(&model.HostAccount{}).Error
	writeAudit(c, h.db, "删除主机", host.Name+" ("+host.IP+")", "分组："+host.GroupName)
	c.JSON(http.StatusOK, gin.H{"message": "主机已删除"})
}

func (h *handler) testHost(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var host model.Host
	if err := h.db.First(&host, id).Error; err != nil {
		fail(c, http.StatusNotFound, "主机不存在")
		return
	}

	if host.Protocol == model.ProtocolRDP {
		port := host.Port
		if port <= 0 {
			port = 3389
		}
		// 绑定资产账号的主机使用账号中的登录用户与密码。
		if err := service.ResolveHostCredentials(h.db, &host); err != nil {
			c.JSON(http.StatusOK, gin.H{"ok": false, "message": err.Error(), "latency_ms": 0})
			return
		}
		plain, err := security.Decrypt(h.cfg.SecretKey, host.Password)
		if err != nil || plain == "" {
			c.JSON(http.StatusOK, gin.H{"ok": false, "message": "主机未配置 RDP 登录密码", "latency_ms": 0})
			return
		}
		dur, err := service.CheckRDPAuth(host.IP, port, host.Username, plain, 8*time.Second)
		plain = ""
		latency := dur.Milliseconds()
		if err != nil {
			// 账号密码被拒绝或服务器未启用 NLA 时端口可达，仅标记为不可离线。
			if errors.Is(err, service.ErrRDPAuthFailed) || errors.Is(err, service.ErrRDPNoNLA) {
				now := time.Now()
				h.db.Model(&model.Host{}).Where("id = ?", host.ID).Updates(map[string]any{
					"status":       model.HostOnline,
					"last_seen_at": now,
				})
			} else {
				h.db.Model(&model.Host{}).Where("id = ?", host.ID).Update("status", model.HostOffline)
			}
			writeAudit(c, h.db, "测试主机", host.Name+" ("+host.IP+")", "RDP 测试失败："+err.Error())
			c.JSON(http.StatusOK, gin.H{"ok": false, "message": err.Error(), "latency_ms": latency})
			return
		}
		now := time.Now()
		h.db.Model(&model.Host{}).Where("id = ?", host.ID).Updates(map[string]any{
			"status":       model.HostOnline,
			"last_seen_at": now,
		})
		osName := service.ApplyRDPOS(h.db, &host)
		writeAudit(c, h.db, "测试主机", host.Name+" ("+host.IP+")", "RDP 认证成功（用户："+host.Username+"）")
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": "RDP 连接成功（账号密码验证通过）", "latency_ms": latency, "os": osName})
		return
	}

	start := time.Now()
	client, err := h.dialer.Dial(&host, 8*time.Second)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		h.db.Model(&model.Host{}).Where("id = ?", host.ID).Update("status", model.HostOffline)
		writeAudit(c, h.db, "测试主机", host.Name+" ("+host.IP+")", "连接失败："+err.Error())
		c.JSON(http.StatusOK, gin.H{"ok": false, "message": err.Error(), "latency_ms": latency})
		return
	}
	_ = client.Close()
	osName := host.OS
	now := time.Now()
	h.db.Model(&model.Host{}).Where("id = ?", host.ID).Updates(map[string]any{
		"status":       model.HostOnline,
		"last_seen_at": now,
	})
	writeAudit(c, h.db, "测试主机", host.Name+" ("+host.IP+")", "连接成功")
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "连接成功", "latency_ms": latency, "os": osName})
}

type hostCheckReq struct {
	IP         string `json:"ip"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Protocol   string `json:"protocol"`
	AuthType   string `json:"auth_type"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"`
	AccountID  uint   `json:"account_id"`
	HostID     uint   `json:"host_id"`
	GroupName  string `json:"group_name"`
}

// checkHost 使用表单里尚未保存的连接信息测试 SSH 连通性，不写数据库。
// 选择资产账号时使用账号中的登录用户与凭据；编辑已有主机时若凭据留空且 HostID 对应主机存在，
// 则复用已保存的加密凭据（或主机绑定的资产账号）。
func (h *handler) checkHost(c *gin.Context) {
	var req hostCheckReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	ip := strings.TrimSpace(req.IP)
	username := strings.TrimSpace(req.Username)
	if ip == "" {
		fail(c, http.StatusBadRequest, "请填写 IP 地址和登录用户")
		return
	}
	var account *model.AssetAccount
	if req.AccountID > 0 {
		var acc model.AssetAccount
		if err := h.db.First(&acc, req.AccountID).Error; err != nil {
			fail(c, http.StatusBadRequest, "资产账号不存在")
			return
		}
		account = &acc
		username = acc.Username
	}
	if username == "" {
		fail(c, http.StatusBadRequest, "请填写 IP 地址和登录用户")
		return
	}
	proto := strings.ToLower(strings.TrimSpace(req.Protocol))
	port := req.Port
	if port == 0 {
		port = 22
		if proto == model.ProtocolRDP {
			port = 3389
		}
	}
	if port < 1 || port > 65535 {
		fail(c, http.StatusBadRequest, "端口必须在 1-65535 之间")
		return
	}
	if proto == model.ProtocolRDP {
		// 验证 RDP 账号密码：优先使用表单中的密码；留空时编辑已有主机复用已保存凭据
		// （或主机绑定的资产账号）；选择资产账号时使用账号中的登录用户与密码。
		var plain string
		if account != nil {
			dec, err := security.Decrypt(h.cfg.SecretKey, account.Password)
			if err != nil || dec == "" {
				fail(c, http.StatusBadRequest, "所选资产账号未配置登录密码")
				return
			}
			plain = dec
		} else if strings.TrimSpace(req.Password) != "" {
			plain = req.Password
		} else if req.HostID > 0 {
			var existing model.Host
			if err := h.db.First(&existing, req.HostID).Error; err == nil {
				if existing.AccountID != nil && *existing.AccountID > 0 {
					account = &model.AssetAccount{ID: *existing.AccountID}
					var acc model.AssetAccount
					if err := h.db.First(&acc, *existing.AccountID).Error; err == nil {
						account = &acc
						username = acc.Username
						dec, derr := security.Decrypt(h.cfg.SecretKey, acc.Password)
						if derr != nil {
							dec = ""
						}
						plain = dec
					}
				} else if dec, derr := security.Decrypt(h.cfg.SecretKey, existing.Password); derr == nil {
					plain = dec
				}
			}
		}
		if strings.TrimSpace(plain) == "" {
			fail(c, http.StatusBadRequest, "请填写 Windows 登录密码")
			return
		}
		dur, err := service.CheckRDPAuth(ip, port, username, plain, 8*time.Second)
		plain = ""
		latency := dur.Milliseconds()
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"ok": false, "message": err.Error(), "latency_ms": latency})
			return
		}
		osName := service.ApplyRDPOS(h.db, &model.Host{ID: req.HostID})
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": "RDP 连接成功（账号密码验证通过）", "latency_ms": latency, "os": osName})
		return
	}
	authType := strings.ToLower(strings.TrimSpace(req.AuthType))
	if authType == "" {
		authType = model.AuthPassword
	}
	if account == nil && authType != model.AuthPassword && authType != model.AuthKey {
		fail(c, http.StatusBadRequest, "认证方式仅支持 password 或 key")
		return
	}

	host := model.Host{
		ID:        req.HostID,
		IP:        ip,
		Port:      port,
		Username:  username,
		AuthType:  authType,
		GroupName: strings.TrimSpace(req.GroupName),
	}
	if account != nil {
		host.AccountID = &account.ID
		if err := service.ResolveHostCredentials(h.db, &host); err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
	} else {
		newSecret := req.Password
		if authType == model.AuthKey {
			newSecret = req.PrivateKey
		}
		if strings.TrimSpace(newSecret) != "" {
			enc, err := security.Encrypt(h.cfg.SecretKey, newSecret)
			if err != nil {
				fail(c, http.StatusInternalServerError, "凭据加密失败")
				return
			}
			if authType == model.AuthKey {
				host.PrivateKey = enc
			} else {
				host.Password = enc
			}
		} else if req.HostID > 0 {
			var existing model.Host
			if err := h.db.First(&existing, req.HostID).Error; err == nil {
				if existing.AccountID != nil && *existing.AccountID > 0 {
					host.AccountID = existing.AccountID
					if err := service.ResolveHostCredentials(h.db, &host); err != nil {
						fail(c, http.StatusBadRequest, err.Error())
						return
					}
				} else {
					host.Password = existing.Password
					host.PrivateKey = existing.PrivateKey
				}
			}
		}
	}
	if host.AuthType == model.AuthKey && host.PrivateKey == "" {
		fail(c, http.StatusBadRequest, "请填写 SSH 私钥")
		return
	}
	if host.AuthType == model.AuthPassword && host.Password == "" {
		fail(c, http.StatusBadRequest, "请填写登录密码")
		return
	}

	start := time.Now()
	client, err := h.dialer.Dial(&host, 8*time.Second)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "message": err.Error(), "latency_ms": latency})
		return
	}
	_ = client.Close()
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "连接成功", "latency_ms": latency, "os": host.OS})
}

// rdpCredentials 返回 RDP 主机的连接凭据（仅 admin/operator，用于浏览器端 RDP 客户端建立桌面会话）。
func (h *handler) rdpCredentials(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var host model.Host
	if err := h.db.First(&host, id).Error; err != nil {
		fail(c, http.StatusNotFound, "主机不存在")
		return
	}
	accountID, ok := h.selectConnectionAccount(c, &host, c.Query("account_id"))
	if !ok {
		return
	}
	if accountID > 0 {
		host.AccountID = &accountID
	}
	if host.Protocol != model.ProtocolRDP {
		fail(c, http.StatusBadRequest, "该主机未配置为 RDP 远程桌面协议")
		return
	}
	if err := service.ResolveHostCredentials(h.db, &host); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	plain, err := security.Decrypt(h.cfg.SecretKey, host.Password)
	if err != nil || plain == "" {
		fail(c, http.StatusBadRequest, "主机未配置 RDP 登录密码")
		return
	}
	port := host.Port
	if port <= 0 {
		port = 3389
	}
	writeAudit(c, h.db, "打开远程桌面", host.Name+" ("+host.IP+")", "RDP 端口："+strconv.Itoa(port)+"，用户："+host.Username)
	c.JSON(http.StatusOK, gin.H{
		"host_id":  host.ID,
		"name":     host.Name,
		"ip":       host.IP,
		"port":     port,
		"username": host.Username,
		"password": plain,
	})
}
