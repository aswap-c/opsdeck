package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
)

var hostActionDefs = []struct {
	key   string
	label string
	bit   int
}{
	{"view", "查看", model.HostActionView},
	{"list", "列表", model.HostActionList},
	{"create", "创建", model.HostActionCreate},
	{"update", "修改", model.HostActionUpdate},
	{"delete", "删除", model.HostActionDelete},
	{"connect", "连接", model.HostActionConnect},
	{"execute", "执行", model.HostActionExecute},
}

func hostActionNames(bits int) []string {
	out := make([]string, 0, len(hostActionDefs))
	for _, action := range hostActionDefs {
		if bits&action.bit != 0 {
			out = append(out, action.key)
		}
	}
	return out
}

func parseHostActions(names []string) (int, error) {
	bits := 0
	for _, raw := range names {
		found := false
		for _, action := range hostActionDefs {
			if action.key == strings.ToLower(strings.TrimSpace(raw)) {
				bits |= action.bit
				found = true
				break
			}
		}
		if !found {
			return 0, fmt.Errorf("未知主机权限：%s", raw)
		}
	}
	if bits == 0 {
		return 0, errors.New("至少选择一项主机权限")
	}
	return bits, nil
}

func hostActionText(bits int) string {
	labels := map[string]string{}
	for _, action := range hostActionDefs {
		labels[action.key] = action.label
	}
	names := hostActionNames(bits)
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, labels[name])
	}
	return strings.Join(out, "、")
}

func (h *handler) userGroupIDs(userID uint) []uint {
	var ids []uint
	h.db.Model(&model.UserGroupMember{}).Where("user_id = ?", userID).Pluck("group_id", &ids)
	return ids
}

// hostGrantScope 计算当前用户对某个主机操作位有效的范围。
// 返回 hostIDs、hostGroupIDs 与管理员 bypass 标记。
func (h *handler) hostGrantScope(c *gin.Context, action int) (map[uint]bool, map[uint]bool, bool, error) {
	if ctxRole(c) == model.RoleAdmin {
		return nil, nil, true, nil
	}
	groupIDs := h.userGroupIDs(ctxUserID(c))
	hostSet := map[uint]bool{}
	groupSet := map[uint]bool{}
	var grants []model.HostGrant
	now := time.Now()
	query := h.db.Where("enabled = ? AND (expires_at IS NULL OR expires_at > ?)", true, now)
	if len(groupIDs) > 0 {
		query = query.Where("(user_id = ? OR user_group_id IN ?)", ctxUserID(c), groupIDs)
	} else {
		query = query.Where("user_id = ?", ctxUserID(c))
	}
	if err := query.Find(&grants).Error; err != nil {
		return nil, nil, false, err
	}
	rootGroups := map[uint]bool{}
	for _, grant := range grants {
		if grant.Actions&action == 0 {
			continue
		}
		switch grant.TargetType {
		case "host":
			hostSet[grant.TargetID] = true
		case "group":
			rootGroups[grant.TargetID] = true
		}
	}
	if len(rootGroups) == 0 {
		return hostSet, groupSet, false, nil
	}
	var groups []model.HostGroup
	if err := h.db.Select("id", "name", "parent_id").Find(&groups).Error; err != nil {
		return nil, nil, false, err
	}
	byID := map[uint]model.HostGroup{}
	children := map[uint][]uint{}
	byName := map[string]uint{}
	for _, group := range groups {
		byID[group.ID] = group
		byName[strings.TrimSpace(group.Name)] = group.ID
		if group.ParentID != nil {
			children[*group.ParentID] = append(children[*group.ParentID], group.ID)
		}
	}
	queue := make([]uint, 0, len(rootGroups))
	for id := range rootGroups {
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if groupSet[id] {
			continue
		}
		groupSet[id] = true
		queue = append(queue, children[id]...)
	}
	var hosts []model.Host
	if err := h.db.Select("id", "group_name").Find(&hosts).Error; err != nil {
		return nil, nil, false, err
	}
	for _, host := range hosts {
		if groupSet[byName[strings.TrimSpace(host.GroupName)]] {
			hostSet[host.ID] = true
		}
	}
	return hostSet, groupSet, false, nil
}

func (h *handler) hasHostAction(c *gin.Context, host *model.Host, action int) (bool, error) {
	hosts, _, full, err := h.hostGrantScope(c, action)
	if err != nil {
		return false, err
	}
	if full {
		return true, nil
	}
	return hosts[host.ID], nil
}

func (h *handler) requireHostAction(c *gin.Context, host *model.Host, action int) bool {
	ok, err := h.hasHostAction(c, host, action)
	if err != nil {
		fail(c, http.StatusInternalServerError, "校验主机权限失败")
		return false
	}
	if !ok {
		writeAudit(c, h.db, "拒绝访问主机", host.Name, "缺少主机授权："+hostActionText(action))
		fail(c, http.StatusForbidden, "无权访问该主机")
		return false
	}
	return true
}

func (h *handler) requireGroupAction(c *gin.Context, groupName string, action int) bool {
	_, groupSet, full, err := h.hostGrantScope(c, action)
	if err != nil {
		fail(c, http.StatusInternalServerError, "校验主机权限失败")
		return false
	}
	if full {
		return true
	}
	var group model.HostGroup
	if err := h.db.Where("name = ?", strings.TrimSpace(groupName)).First(&group).Error; err == nil && groupSet[group.ID] {
		return true
	}
	fail(c, http.StatusForbidden, "没有该主机分组的"+hostActionText(action)+"权限")
	return false
}

func (h *handler) requireHostIDsAction(c *gin.Context, ids []uint, action int) bool {
	allowed, _, full, err := h.hostGrantScope(c, action)
	if err != nil {
		fail(c, http.StatusInternalServerError, "校验主机权限失败")
		return false
	}
	if full {
		return true
	}
	for _, id := range ids {
		if !allowed[id] {
			fail(c, http.StatusForbidden, "没有目标主机的"+hostActionText(action)+"权限")
			return false
		}
	}
	return true
}

type hostGrantReq struct {
	UserGroupID uint     `json:"user_group_id"`
	UserID      uint     `json:"user_id"`
	TargetType  string   `json:"target_type"`
	TargetID    uint     `json:"target_id"`
	Actions     []string `json:"actions"`
	Enabled     *bool    `json:"enabled"`
	ExpiresAt   string   `json:"expires_at"`
	Remark      string   `json:"remark"`
}

func (h *handler) fillHostGrant(grant *model.HostGrant) {
	if grant.UserID > 0 {
		var user model.User
		if err := h.db.Select("id", "username").First(&user, grant.UserID).Error; err == nil {
			grant.Username = user.Username
		}
	} else {
		var group model.UserGroup
		if err := h.db.Select("id", "name").First(&group, grant.UserGroupID).Error; err == nil {
			grant.GroupName = group.Name
		}
	}
	switch grant.TargetType {
	case "host":
		var host model.Host
		if err := h.db.Select("id", "name").First(&host, grant.TargetID).Error; err == nil {
			grant.TargetName = host.Name
		}
	case "group":
		var hostGroup model.HostGroup
		if err := h.db.Select("id", "name").First(&hostGroup, grant.TargetID).Error; err == nil {
			grant.TargetName = hostGroup.Name
		}
	}
	if grant.TargetName == "" {
		grant.TargetName = "已删除的资源"
	}
	grant.ActionNames = hostActionNames(grant.Actions)
}

func grantSubjectName(grant model.HostGrant) string {
	if grant.UserID > 0 || grant.Username != "" {
		if grant.Username != "" {
			return "用户：" + grant.Username
		}
		return "用户 #" + fmt.Sprintf("%d", grant.UserID)
	}
	if grant.GroupName != "" {
		return "用户组：" + grant.GroupName
	}
	return "用户组 #" + fmt.Sprintf("%d", grant.UserGroupID)
}

func (h *handler) listHostGrants(c *gin.Context) {
	var grants []model.HostGrant
	if err := h.db.Order("id DESC").Find(&grants).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询主机授权失败")
		return
	}
	for i := range grants {
		h.fillHostGrant(&grants[i])
	}
	c.JSON(http.StatusOK, gin.H{"items": grants, "total": len(grants)})
}

func (h *handler) validateHostGrant(c *gin.Context) (hostGrantReq, int, *time.Time, bool) {
	var req hostGrantReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return req, 0, nil, false
	}
	req.TargetType = strings.ToLower(strings.TrimSpace(req.TargetType))
	if req.UserGroupID == 0 && req.UserID == 0 {
		fail(c, http.StatusBadRequest, "请选择用户组或用户")
		return req, 0, nil, false
	}
	if req.UserGroupID > 0 && req.UserID > 0 {
		fail(c, http.StatusBadRequest, "用户组和用户只能选择一个授权对象")
		return req, 0, nil, false
	}
	if req.UserGroupID > 0 {
		var group model.UserGroup
		if err := h.db.First(&group, req.UserGroupID).Error; err != nil {
			fail(c, http.StatusBadRequest, "用户组不存在")
			return req, 0, nil, false
		}
	} else {
		var user model.User
		if err := h.db.First(&user, req.UserID).Error; err != nil {
			fail(c, http.StatusBadRequest, "用户不存在")
			return req, 0, nil, false
		}
		if user.Role == model.RoleAdmin {
			fail(c, http.StatusBadRequest, "管理员不受主机授权限制，无需单独授权")
			return req, 0, nil, false
		}
	}
	if req.TargetType != "host" && req.TargetType != "group" {
		fail(c, http.StatusBadRequest, "主机范围仅支持 host 或 group")
		return req, 0, nil, false
	}
	if req.TargetType == "host" {
		var host model.Host
		if err := h.db.First(&host, req.TargetID).Error; err != nil {
			fail(c, http.StatusBadRequest, "授权主机不存在")
			return req, 0, nil, false
		}
	} else {
		var hostGroup model.HostGroup
		if err := h.db.First(&hostGroup, req.TargetID).Error; err != nil {
			fail(c, http.StatusBadRequest, "授权主机分组不存在")
			return req, 0, nil, false
		}
	}
	bits, err := parseHostActions(req.Actions)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return req, 0, nil, false
	}
	var expires *time.Time
	if raw := strings.TrimSpace(req.ExpiresAt); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			fail(c, http.StatusBadRequest, "到期时间格式无效")
			return req, 0, nil, false
		}
		if !t.After(time.Now()) {
			fail(c, http.StatusBadRequest, "到期时间必须晚于当前时间")
			return req, 0, nil, false
		}
		expires = &t
	}
	req.Remark = strings.TrimSpace(req.Remark)
	return req, bits, expires, true
}

func (h *handler) createHostGrant(c *gin.Context) {
	req, bits, expires, ok := h.validateHostGrant(c)
	if !ok {
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	grant := model.HostGrant{
		UserGroupID: req.UserGroupID, UserID: req.UserID, TargetType: req.TargetType, TargetID: req.TargetID,
		Actions: bits, Enabled: enabled, ExpiresAt: expires, Remark: req.Remark, CreatedBy: ctxUsername(c),
	}
	if err := h.db.Create(&grant).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存主机授权失败")
		return
	}
	h.fillHostGrant(&grant)
	writeAudit(c, h.db, "新增主机授权", grantSubjectName(grant), "资源："+grant.TargetName+"；操作："+hostActionText(bits))
	c.JSON(http.StatusOK, gin.H{"item": grant})
}

func (h *handler) updateHostGrant(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var grant model.HostGrant
	if err := h.db.First(&grant, id).Error; err != nil {
		fail(c, http.StatusNotFound, "主机授权规则不存在")
		return
	}
	req, bits, expires, ok := h.validateHostGrant(c)
	if !ok {
		return
	}
	grant.UserGroupID = req.UserGroupID
	grant.UserID = req.UserID
	grant.TargetType = req.TargetType
	grant.TargetID = req.TargetID
	grant.Actions = bits
	grant.ExpiresAt = expires
	grant.Remark = req.Remark
	if req.Enabled != nil {
		grant.Enabled = *req.Enabled
	}
	if err := h.db.Save(&grant).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存主机授权失败")
		return
	}
	h.fillHostGrant(&grant)
	writeAudit(c, h.db, "修改主机授权", grantSubjectName(grant), "资源："+grant.TargetName+"；操作："+hostActionText(bits))
	c.JSON(http.StatusOK, gin.H{"item": grant})
}

func (h *handler) deleteHostGrant(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var grant model.HostGrant
	if err := h.db.First(&grant, id).Error; err != nil {
		fail(c, http.StatusNotFound, "主机授权规则不存在")
		return
	}
	h.fillHostGrant(&grant)
	if err := h.db.Delete(&grant).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除主机授权失败")
		return
	}
	writeAudit(c, h.db, "删除主机授权", grantSubjectName(grant), "资源："+grant.TargetName+"；操作："+hostActionText(grant.Actions))
	c.JSON(http.StatusOK, gin.H{"message": "主机授权已删除"})
}
