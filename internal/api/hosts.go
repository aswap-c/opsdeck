package api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/security"
)

type hostReq struct {
	Name       string `json:"name"`
	IP         string `json:"ip"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Protocol   string `json:"protocol"`
	AuthType   string `json:"auth_type"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"`
	GroupName  string `json:"group_name"`
	Tags       string `json:"tags"`
	OS         string `json:"os"`
	Remark     string `json:"remark"`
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

	if req.Name == "" || req.IP == "" || req.Username == "" {
		return errors.New("名称、IP、登录用户为必填项")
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
	for i := range hosts {
		hosts[i].HasSecret = hosts[i].Password != "" || hosts[i].PrivateKey != ""
	}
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
	host.HasSecret = host.Password != "" || host.PrivateKey != ""
	one := []model.Host{host}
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

	if err := h.db.Create(&host).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建主机失败")
		return
	}
	ensureGroup(h.db, host.GroupName)
	host.HasSecret = true
	one := []model.Host{host}
	h.fillJumpInfo(one)
	host = one[0]
	writeAudit(c, h.db, "创建主机", host.Name+" ("+host.IP+")", "分组："+host.GroupName+"，认证方式："+host.AuthType)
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

	if err := h.db.Model(&host).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "更新主机失败")
		return
	}
	ensureGroup(h.db, req.GroupName)
	if err := h.db.First(&host, id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取主机失败")
		return
	}
	host.HasSecret = host.Password != "" || host.PrivateKey != ""
	one := []model.Host{host}
	h.fillJumpInfo(one)
	host = one[0]
	writeAudit(c, h.db, "编辑主机", host.Name+" ("+host.IP+")", "分组："+host.GroupName)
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
		start := time.Now()
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host.IP, strconv.Itoa(port)), 8*time.Second)
		latency := time.Since(start).Milliseconds()
		if err != nil {
			h.db.Model(&model.Host{}).Where("id = ?", host.ID).Update("status", model.HostOffline)
			writeAudit(c, h.db, "测试主机", host.Name+" ("+host.IP+")", "RDP 端口连接失败："+err.Error())
			c.JSON(http.StatusOK, gin.H{"ok": false, "message": "RDP 端口连接失败: " + err.Error(), "latency_ms": latency})
			return
		}
		_ = conn.Close()
		now := time.Now()
		h.db.Model(&model.Host{}).Where("id = ?", host.ID).Updates(map[string]any{
			"status":       model.HostOnline,
			"last_seen_at": now,
		})
		writeAudit(c, h.db, "测试主机", host.Name+" ("+host.IP+")", "RDP 端口连接成功")
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": "RDP 端口连接成功", "latency_ms": latency})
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
	now := time.Now()
	h.db.Model(&model.Host{}).Where("id = ?", host.ID).Updates(map[string]any{
		"status":       model.HostOnline,
		"last_seen_at": now,
	})
	writeAudit(c, h.db, "测试主机", host.Name+" ("+host.IP+")", "连接成功")
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "连接成功", "latency_ms": latency})
}

type hostCheckReq struct {
	IP         string `json:"ip"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Protocol   string `json:"protocol"`
	AuthType   string `json:"auth_type"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"`
	HostID     uint   `json:"host_id"`
	GroupName  string `json:"group_name"`
}

// checkHost 使用表单里尚未保存的连接信息测试 SSH 连通性，不写数据库。
// 编辑已有主机时若凭据留空且 HostID 对应主机存在，则复用已保存的加密凭据。
func (h *handler) checkHost(c *gin.Context) {
	var req hostCheckReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	ip := strings.TrimSpace(req.IP)
	username := strings.TrimSpace(req.Username)
	if ip == "" || username == "" {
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
		start := time.Now()
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(port)), 6*time.Second)
		latency := time.Since(start).Milliseconds()
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"ok": false, "message": "RDP 端口连接失败: " + err.Error(), "latency_ms": latency})
			return
		}
		_ = conn.Close()
		c.JSON(http.StatusOK, gin.H{"ok": true, "message": "RDP 端口连接成功", "latency_ms": latency})
		return
	}
	authType := strings.ToLower(strings.TrimSpace(req.AuthType))
	if authType == "" {
		authType = model.AuthPassword
	}
	if authType != model.AuthPassword && authType != model.AuthKey {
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
			host.Password = existing.Password
			host.PrivateKey = existing.PrivateKey
		}
	}
	if authType == model.AuthKey && host.PrivateKey == "" {
		fail(c, http.StatusBadRequest, "请填写 SSH 私钥")
		return
	}
	if authType == model.AuthPassword && host.Password == "" {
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
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "连接成功", "latency_ms": latency})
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
	if host.Protocol != model.ProtocolRDP {
		fail(c, http.StatusBadRequest, "该主机未配置为 RDP 远程桌面协议")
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
