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
)

const allHostAccess = model.AccessView | model.AccessConnect | model.AccessExecute

func accessPermissionNames(bits int) []string {
	names := make([]string, 0, 3)
	if bits&model.AccessView != 0 {
		names = append(names, "view")
	}
	if bits&model.AccessConnect != 0 {
		names = append(names, "connect")
	}
	if bits&model.AccessExecute != 0 {
		names = append(names, "execute")
	}
	return names
}

func parseAccessPermissions(names []string) (int, error) {
	bits := 0
	for _, raw := range names {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "view":
			bits |= model.AccessView
		case "connect":
			bits |= model.AccessConnect
		case "execute":
			bits |= model.AccessExecute
		default:
			return 0, fmt.Errorf("未知权限：%s", raw)
		}
	}
	if bits == 0 {
		return 0, errors.New("至少选择一项权限")
	}
	// 连接和执行都意味着用户至少能看到主机入口。
	if bits&(model.AccessConnect|model.AccessExecute) != 0 {
		bits |= model.AccessView
	}
	return bits, nil
}

func accessPermissionText(bits int) string {
	labels := map[string]string{"view": "查看", "connect": "连接", "execute": "执行"}
	raw := accessPermissionNames(bits)
	out := make([]string, 0, len(raw))
	for _, name := range raw {
		out = append(out, labels[name])
	}
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, "、")
}

type accessGrantReq struct {
	Name        string   `json:"name"`
	UserID      uint     `json:"user_id"`
	TargetType  string   `json:"target_type"`
	TargetID    uint     `json:"target_id"`
	Permissions []string `json:"permissions"`
	Enabled     *bool    `json:"enabled"`
	ExpiresAt   string   `json:"expires_at"`
	Remark      string   `json:"remark"`
}

func (h *handler) activeAccessGrants(userID uint) ([]model.AccessGrant, error) {
	var grants []model.AccessGrant
	now := time.Now()
	err := h.db.Where(
		"user_id = ? AND enabled = ? AND (expires_at IS NULL OR expires_at > ?)",
		userID, true, now,
	).Find(&grants).Error
	return grants, err
}

// allowedGroupNames returns the names of granted groups and all descendant
// groups. Hosts reference their group by name (host.group_name).
func allowedGroupNames(db *gorm.DB, grants []model.AccessGrant) (map[string]bool, error) {
	roots := map[uint]bool{}
	for _, grant := range grants {
		if grant.TargetType == "group" {
			roots[grant.TargetID] = true
		}
	}
	allowed := map[string]bool{}
	if len(roots) == 0 {
		return allowed, nil
	}
	var groups []model.HostGroup
	if err := db.Select("id", "name", "parent_id").Find(&groups).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]model.HostGroup, len(groups))
	children := make(map[uint][]uint, len(groups))
	for _, group := range groups {
		byID[group.ID] = group
		if group.ParentID != nil {
			children[*group.ParentID] = append(children[*group.ParentID], group.ID)
		}
	}
	queue := make([]uint, 0, len(roots))
	for id := range roots {
		queue = append(queue, id)
	}
	seen := map[uint]bool{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		group, ok := byID[id]
		if !ok {
			continue
		}
		allowed[strings.TrimSpace(group.Name)] = true
		queue = append(queue, children[id]...)
	}
	return allowed, nil
}

func hostAccessBits(host model.Host, grants []model.AccessGrant, allowedGroups map[string]bool) int {
	bits := 0
	for _, grant := range grants {
		switch grant.TargetType {
		case "host":
			if grant.TargetID == host.ID {
				bits |= grant.Permissions
			}
		case "group":
			if allowedGroups[strings.TrimSpace(host.GroupName)] {
				bits |= grant.Permissions
			}
		}
	}
	if bits&(model.AccessConnect|model.AccessExecute) != 0 {
		bits |= model.AccessView
	}
	return bits & allHostAccess
}

// allowedHostScope returns the host IDs the current user may access with perm.
// full=true 表示管理员不受主机授权限制。
func (h *handler) allowedHostScope(c *gin.Context, perm int) (allowed map[uint]bool, full bool, err error) {
	if ctxRole(c) == model.RoleAdmin {
		return nil, true, nil
	}
	grants, err := h.activeAccessGrants(ctxUserID(c))
	if err != nil {
		return nil, false, err
	}
	allowed = map[uint]bool{}
	if len(grants) == 0 {
		return allowed, false, nil
	}
	groupNames, err := allowedGroupNames(h.db, grants)
	if err != nil {
		return nil, false, err
	}
	var hosts []model.Host
	if err := h.db.Select("id", "group_name").Find(&hosts).Error; err != nil {
		return nil, false, err
	}
	for _, host := range hosts {
		if hostAccessBits(host, grants, groupNames)&perm != 0 {
			allowed[host.ID] = true
		}
	}
	return allowed, false, nil
}

func (h *handler) hasHostAccess(c *gin.Context, host *model.Host, perm int) (bool, error) {
	if ctxRole(c) == model.RoleAdmin {
		return true, nil
	}
	allowed, _, err := h.allowedHostScope(c, perm)
	return allowed[host.ID], err
}

func (h *handler) requireHostAccess(c *gin.Context, host *model.Host, perm int) bool {
	ok, err := h.hasHostAccess(c, host, perm)
	if err != nil {
		fail(c, http.StatusInternalServerError, "校验主机权限失败")
		return false
	}
	if !ok {
		writeAudit(c, h.db, "拒绝访问主机", host.Name, "缺少主机授权："+accessPermissionText(perm))
		fail(c, http.StatusForbidden, "无权访问该主机")
		return false
	}
	return true
}

func (h *handler) allowedHostIDsFromScope(c *gin.Context, perm int) ([]uint, bool, error) {
	allowed, full, err := h.allowedHostScope(c, perm)
	if err != nil || full {
		return nil, full, err
	}
	ids := make([]uint, 0, len(allowed))
	for id := range allowed {
		ids = append(ids, id)
	}
	return ids, false, nil
}

func (h *handler) requireHostIDsAccess(c *gin.Context, ids []uint, perm int) bool {
	allowed, full, err := h.allowedHostScope(c, perm)
	if err != nil {
		fail(c, http.StatusInternalServerError, "校验主机权限失败")
		return false
	}
	if full {
		return true
	}
	for _, id := range ids {
		if !allowed[id] {
			fail(c, http.StatusForbidden, "没有目标主机的 "+accessPermissionText(perm)+"权限")
			return false
		}
	}
	return true
}

func (h *handler) fillAccessGrantView(grant *model.AccessGrant) {
	var user model.User
	if err := h.db.Select("id", "username").First(&user, grant.UserID).Error; err == nil {
		grant.Username = user.Username
	}
	switch grant.TargetType {
	case "host":
		var host model.Host
		if err := h.db.Select("id", "name").First(&host, grant.TargetID).Error; err == nil {
			grant.TargetName = host.Name
		}
	case "group":
		var group model.HostGroup
		if err := h.db.Select("id", "name").First(&group, grant.TargetID).Error; err == nil {
			grant.TargetName = group.Name
		}
	}
	if grant.TargetName == "" {
		grant.TargetName = "已删除的资源"
	}
}

func (h *handler) accessGrantView(grant model.AccessGrant) gin.H {
	h.fillAccessGrantView(&grant)
	expired := grant.ExpiresAt != nil && !grant.ExpiresAt.After(time.Now())
	return gin.H{
		"id":              grant.ID,
		"name":            grant.Name,
		"user_id":         grant.UserID,
		"username":        grant.Username,
		"target_type":     grant.TargetType,
		"target_id":       grant.TargetID,
		"target_name":     grant.TargetName,
		"permissions":     accessPermissionNames(grant.Permissions),
		"permission_bits": grant.Permissions,
		"enabled":         grant.Enabled,
		"expired":         expired,
		"expires_at":      grant.ExpiresAt,
		"remark":          grant.Remark,
		"created_by":      grant.CreatedBy,
		"created_at":      grant.CreatedAt,
		"updated_at":      grant.UpdatedAt,
	}
}

func (h *handler) parseAccessGrant(c *gin.Context) (req accessGrantReq, bits int, user model.User, expires *time.Time, targetName string, ok bool) {
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return req, 0, user, nil, "", false
	}
	if req.UserID == 0 {
		fail(c, http.StatusBadRequest, "请选择用户")
		return req, 0, user, nil, "", false
	}
	if err := h.db.First(&user, req.UserID).Error; err != nil {
		fail(c, http.StatusBadRequest, "用户不存在")
		return req, 0, user, nil, "", false
	}
	if user.Role == model.RoleAdmin {
		fail(c, http.StatusBadRequest, "管理员自动拥有全部主机权限，无需单独授权")
		return req, 0, user, nil, "", false
	}
	req.TargetType = strings.ToLower(strings.TrimSpace(req.TargetType))
	if req.TargetType != "host" && req.TargetType != "group" {
		fail(c, http.StatusBadRequest, "授权资源类型仅支持 host 或 group")
		return req, 0, user, nil, "", false
	}
	if req.TargetType == "host" {
		var host model.Host
		if err := h.db.First(&host, req.TargetID).Error; err != nil {
			fail(c, http.StatusBadRequest, "授权主机不存在")
			return req, 0, user, nil, "", false
		}
		targetName = host.Name
	} else {
		var group model.HostGroup
		if err := h.db.First(&group, req.TargetID).Error; err != nil {
			fail(c, http.StatusBadRequest, "授权分组不存在")
			return req, 0, user, nil, "", false
		}
		targetName = group.Name
	}
	var err error
	bits, err = parseAccessPermissions(req.Permissions)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return req, 0, user, nil, "", false
	}
	if user.Role == model.RoleViewer && bits&(model.AccessConnect|model.AccessExecute) != 0 {
		fail(c, http.StatusBadRequest, "只读成员只能授予查看权限")
		return req, 0, user, nil, "", false
	}
	if raw := strings.TrimSpace(req.ExpiresAt); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			fail(c, http.StatusBadRequest, "到期时间格式无效")
			return req, 0, user, nil, "", false
		}
		if !parsed.After(time.Now()) {
			fail(c, http.StatusBadRequest, "到期时间必须晚于当前时间")
			return req, 0, user, nil, "", false
		}
		expires = &parsed
	}
	return req, bits, user, expires, targetName, true
}

func (h *handler) listAccessGrants(c *gin.Context) {
	q := h.db.Model(&model.AccessGrant{})
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		if id, err := strconv.ParseUint(raw, 10, 64); err == nil && id > 0 {
			q = q.Where("user_id = ?", id)
		}
	}
	var grants []model.AccessGrant
	if err := q.Order("id DESC").Find(&grants).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询权限规则失败")
		return
	}
	items := make([]gin.H, 0, len(grants))
	for _, grant := range grants {
		items = append(items, h.accessGrantView(grant))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *handler) createAccessGrant(c *gin.Context) {
	req, bits, user, expires, targetName, ok := h.parseAccessGrant(c)
	if !ok {
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = user.Username + " → " + targetName
	}
	grant := model.AccessGrant{
		Name:        name,
		UserID:      req.UserID,
		TargetType:  req.TargetType,
		TargetID:    req.TargetID,
		Permissions: bits,
		Enabled:     enabled,
		ExpiresAt:   expires,
		Remark:      strings.TrimSpace(req.Remark),
		CreatedBy:   ctxUsername(c),
	}
	if err := h.db.Create(&grant).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存授予规则失败")
		return
	}
	writeAudit(c, h.db, "新增主机授权", grant.Name, fmt.Sprintf("用户：%s；资源：%s；权限：%s", user.Username, targetName, accessPermissionText(bits)))
	c.JSON(http.StatusOK, gin.H{"item": h.accessGrantView(grant)})
}

func (h *handler) updateAccessGrant(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var grant model.AccessGrant
	if err := h.db.First(&grant, id).Error; err != nil {
		fail(c, http.StatusNotFound, "授权规则不存在")
		return
	}
	before := accessPermissionText(grant.Permissions)
	req, bits, user, expires, targetName, ok := h.parseAccessGrant(c)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Name) != "" {
		grant.Name = strings.TrimSpace(req.Name)
	}
	grant.UserID = req.UserID
	grant.TargetType = req.TargetType
	grant.TargetID = req.TargetID
	grant.Permissions = bits
	grant.ExpiresAt = expires
	grant.Remark = strings.TrimSpace(req.Remark)
	if req.Enabled != nil {
		grant.Enabled = *req.Enabled
	}
	if err := h.db.Save(&grant).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存授权规则失败")
		return
	}
	writeAudit(c, h.db, "修改主机授权", grant.Name, fmt.Sprintf("用户：%s；资源：%s；权限：%s → %s", user.Username, targetName, before, accessPermissionText(bits)))
	c.JSON(http.StatusOK, gin.H{"item": h.accessGrantView(grant)})
}

func (h *handler) deleteAccessGrant(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var grant model.AccessGrant
	if err := h.db.First(&grant, id).Error; err != nil {
		fail(c, http.StatusNotFound, "授权规则不存在")
		return
	}
	h.fillAccessGrantView(&grant)
	if err := h.db.Delete(&grant).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除授权规则失败")
		return
	}
	writeAudit(c, h.db, "删除主机授权", grant.Name, fmt.Sprintf("用户：%s；资源：%s；权限：%s", grant.Username, grant.TargetName, accessPermissionText(grant.Permissions)))
	c.JSON(http.StatusOK, gin.H{"message": "授权规则已删除"})
}

func (h *handler) effectiveAccess(c *gin.Context) {
	rawID := strings.TrimSpace(c.Query("user_id"))
	userID, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil || userID == 0 {
		fail(c, http.StatusBadRequest, "缺少 user_id")
		return
	}
	var user model.User
	if err := h.db.First(&user, uint(userID)).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	var hosts []model.Host
	if err := h.db.Select("id", "name", "ip", "group_name").Order("id ASC").Find(&hosts).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询主机失败")
		return
	}
	items := make([]gin.H, 0)
	if user.Role == model.RoleAdmin {
		for _, host := range hosts {
			items = append(items, gin.H{"host_id": host.ID, "host_name": host.Name, "group_name": host.GroupName, "permissions": accessPermissionNames(allHostAccess)})
		}
		c.JSON(http.StatusOK, gin.H{"user_id": user.ID, "username": user.Username, "role": user.Role, "unrestricted": true, "hosts": items})
		return
	}
	grants, err := h.activeAccessGrants(user.ID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询授权规则失败")
		return
	}
	groupNames, err := allowedGroupNames(h.db, grants)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询授权分组失败")
		return
	}
	for _, host := range hosts {
		bits := hostAccessBits(host, grants, groupNames)
		if bits == 0 {
			continue
		}
		items = append(items, gin.H{"host_id": host.ID, "host_name": host.Name, "group_name": host.GroupName, "permissions": accessPermissionNames(bits)})
	}
	c.JSON(http.StatusOK, gin.H{
		"user_id":      user.ID,
		"username":     user.Username,
		"role":         user.Role,
		"unrestricted": false,
		"hosts":        items,
		"total":        len(items),
	})
}
