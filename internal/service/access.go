package service

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"opsplatform/internal/model"
)

// UserCanAccessHosts 在定时任务触发时按任务创建人的当前权限重新校验目标主机。
// 管理员不受主机授权限制；普通用户无规则或不匹配时默认拒绝。
func UserCanAccessHosts(db *gorm.DB, username string, hostIDs []uint, permission int) (bool, error) {
	if len(hostIDs) == 0 {
		return true, nil
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return false, nil
	}
	var user model.User
	if err := db.Where("username = ?", username).First(&user).Error; err != nil {
		return false, nil
	}
	if user.Role == model.RoleAdmin {
		return true, nil
	}
	var grants []model.AccessGrant
	now := time.Now()
	if err := db.Where(
		"user_id = ? AND enabled = ? AND (expires_at IS NULL OR expires_at > ?)",
		user.ID, true, now,
	).Find(&grants).Error; err != nil {
		return false, err
	}
	if len(grants) == 0 {
		return false, nil
	}
	allowedGroups := map[string]bool{}
	groupRoots := map[uint]bool{}
	for _, grant := range grants {
		if grant.TargetType == "group" {
			groupRoots[grant.TargetID] = true
		}
	}
	if len(groupRoots) > 0 {
		var groups []model.HostGroup
		if err := db.Select("id", "name", "parent_id").Find(&groups).Error; err != nil {
			return false, err
		}
		children := map[uint][]uint{}
		names := map[uint]string{}
		for _, group := range groups {
			names[group.ID] = strings.TrimSpace(group.Name)
			if group.ParentID != nil {
				children[*group.ParentID] = append(children[*group.ParentID], group.ID)
			}
		}
		queue := make([]uint, 0, len(groupRoots))
		for id := range groupRoots {
			queue = append(queue, id)
		}
		visited := map[uint]bool{}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if visited[id] {
				continue
			}
			visited[id] = true
			if name := names[id]; name != "" {
				allowedGroups[name] = true
			}
			queue = append(queue, children[id]...)
		}
	}
	var hosts []model.Host
	if err := db.Select("id", "group_name").Where("id IN ?", hostIDs).Find(&hosts).Error; err != nil {
		return false, err
	}
	if len(hosts) != len(hostIDs) {
		return false, nil
	}
	for _, host := range hosts {
		bits := 0
		for _, grant := range grants {
			if grant.TargetType == "host" && grant.TargetID == host.ID {
				bits |= grant.Permissions
			}
			if grant.TargetType == "group" && allowedGroups[strings.TrimSpace(host.GroupName)] {
				bits |= grant.Permissions
			}
		}
		if bits&permission == 0 {
			return false, nil
		}
	}
	return true, nil
}
