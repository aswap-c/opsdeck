package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/security"
	"opsplatform/internal/service"
)

type accountReq struct {
	Name       string `json:"name"`
	Username   string `json:"username"`
	AuthType   string `json:"auth_type"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"`
	Remark     string `json:"remark"`
}

func normalizeAccountReq(req *accountReq) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Username = strings.TrimSpace(req.Username)
	req.Remark = strings.TrimSpace(req.Remark)
	req.AuthType = strings.ToLower(strings.TrimSpace(req.AuthType))
	if req.Name == "" || req.Username == "" {
		return errAccountField("账号名称和登录用户为必填项")
	}
	if req.AuthType == "" {
		req.AuthType = model.AuthPassword
	}
	if req.AuthType != model.AuthPassword && req.AuthType != model.AuthKey {
		return errAccountField("认证方式仅支持 password 或 key")
	}
	return nil
}

type errAccountField string

func (e errAccountField) Error() string { return string(e) }

func accountNameExists(h *handler, name string, excludeID uint) bool {
	var count int64
	q := h.db.Model(&model.AssetAccount{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	q.Count(&count)
	return count > 0
}

func (h *handler) fillAccountStats(accounts []model.AssetAccount) {
	if len(accounts) == 0 {
		return
	}
	rows := []struct {
		AccountID uint
		Total     int64
	}{}
	h.db.Raw(`SELECT account_id, COUNT(DISTINCT host_id) AS total FROM (
		SELECT host_id, account_id FROM host_accounts
		UNION
		SELECT id AS host_id, account_id FROM hosts WHERE account_id IS NOT NULL
	) x GROUP BY account_id`).
		Scan(&rows)
	counts := make(map[uint]int64, len(rows))
	for _, r := range rows {
		counts[r.AccountID] = r.Total
	}
	for i := range accounts {
		accounts[i].HostCount = counts[accounts[i].ID]
		accounts[i].HasSecret = accounts[i].Password != "" || accounts[i].PrivateKey != ""
	}
}

func (h *handler) listAccounts(c *gin.Context) {
	q := h.db.Model(&model.AssetAccount{})
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		like := "%" + s + "%"
		q = q.Where("name LIKE ? OR username LIKE ? OR remark LIKE ?", like, like, like)
	}
	var accounts []model.AssetAccount
	if err := q.Order("id DESC").Find(&accounts).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询资产账号失败")
		return
	}
	h.fillAccountStats(accounts)
	c.JSON(http.StatusOK, gin.H{"items": accounts, "total": len(accounts)})
}

func (h *handler) createAccount(c *gin.Context) {
	var req accountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if err := normalizeAccountReq(&req); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if accountNameExists(h, req.Name, 0) {
		fail(c, http.StatusBadRequest, "账号名称已存在")
		return
	}
	acc := model.AssetAccount{
		Name:     req.Name,
		Username: req.Username,
		AuthType: req.AuthType,
		Remark:   req.Remark,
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
		acc.Password = enc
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
		acc.PrivateKey = enc
	}
	if err := h.db.Create(&acc).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建资产账号失败")
		return
	}
	acc.HasSecret = true
	writeAudit(c, h.db, "创建资产账号", acc.Name, "登录用户："+acc.Username+"，认证方式："+acc.AuthType)
	c.JSON(http.StatusOK, acc)
}

func (h *handler) updateAccount(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var acc model.AssetAccount
	if err := h.db.First(&acc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "资产账号不存在")
		return
	}
	var req accountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if err := normalizeAccountReq(&req); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if accountNameExists(h, req.Name, acc.ID) {
		fail(c, http.StatusBadRequest, "账号名称已存在")
		return
	}
	if req.AuthType == model.AuthKey {
		if count, err := service.AccountUsedByRDP(h.db, acc.ID); err == nil && count > 0 {
			fail(c, http.StatusBadRequest, "该账号正被 RDP 主机引用，RDP 仅支持密码认证")
			return
		}
	}

	updates := map[string]any{
		"name":      req.Name,
		"username":  req.Username,
		"auth_type": req.AuthType,
		"remark":    req.Remark,
	}
	authChanged := req.AuthType != acc.AuthType
	switch req.AuthType {
	case model.AuthPassword:
		updates["private_key"] = ""
		if req.Password != "" {
			enc, err := security.Encrypt(h.cfg.SecretKey, req.Password)
			if err != nil {
				fail(c, http.StatusInternalServerError, "凭据加密失败")
				return
			}
			updates["password"] = enc
		} else if authChanged || acc.Password == "" {
			fail(c, http.StatusBadRequest, "请填写登录密码")
			return
		}
	case model.AuthKey:
		updates["password"] = ""
		if strings.TrimSpace(req.PrivateKey) != "" {
			enc, err := security.Encrypt(h.cfg.SecretKey, req.PrivateKey)
			if err != nil {
				fail(c, http.StatusInternalServerError, "凭据加密失败")
				return
			}
			updates["private_key"] = enc
		} else if authChanged || acc.PrivateKey == "" {
			fail(c, http.StatusBadRequest, "请填写登录私钥")
			return
		}
	}
	if err := h.db.Model(&acc).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "更新资产账号失败")
		return
	}
	if err := h.db.First(&acc, id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取资产账号失败")
		return
	}
	var hostCount int64
	hostCount, _ = service.AccountHostCount(h.db, acc.ID)
	acc.HostCount = hostCount
	acc.HasSecret = acc.Password != "" || acc.PrivateKey != ""
	writeAudit(c, h.db, "编辑资产账号", acc.Name, "登录用户："+acc.Username+"，认证方式："+acc.AuthType)
	c.JSON(http.StatusOK, acc)
}

func (h *handler) deleteAccount(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var acc model.AssetAccount
	if err := h.db.First(&acc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "资产账号不存在")
		return
	}
	refs, _ := service.AccountHostCount(h.db, acc.ID)
	if refs > 0 {
		fail(c, http.StatusBadRequest, "该账号正被 "+strconv.FormatInt(refs, 10)+" 台主机引用，请先解除主机绑定后再删除")
		return
	}
	if err := h.db.Delete(&acc).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除资产账号失败")
		return
	}
	writeAudit(c, h.db, "删除资产账号", acc.Name, "登录用户："+acc.Username)
	c.JSON(http.StatusOK, gin.H{"message": "资产账号已删除"})
}
