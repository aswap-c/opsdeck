package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"opsplatform/internal/model"
)

type userGroupReq struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	UserIDs     *[]uint `json:"user_ids"`
}

type userGroupMemberView struct {
	ID          uint   `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

type userGroupView struct {
	ID          uint                  `json:"id"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	MemberIDs   []uint                `json:"member_ids"`
	MemberCount int                   `json:"member_count"`
	Members     []userGroupMemberView `json:"members"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
}

func uniqueUintIDs(values []uint) []uint {
	seen := map[uint]bool{}
	out := make([]uint, 0, len(values))
	for _, id := range values {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func (h *handler) userGroupViews(groups []model.UserGroup) ([]userGroupView, error) {
	userIDs := map[uint]bool{}
	var members []model.UserGroupMember
	if len(groups) > 0 && h.db != nil {
		if err := h.db.Order("id ASC").Find(&members).Error; err != nil {
			return nil, err
		}
	}
	membersByGroup := map[uint][]uint{}
	for _, member := range members {
		membersByGroup[member.GroupID] = append(membersByGroup[member.GroupID], member.UserID)
		userIDs[member.UserID] = true
	}
	users := map[uint]model.User{}
	if len(userIDs) > 0 {
		var list []model.User
		ids := make([]uint, 0, len(userIDs))
		for id := range userIDs {
			ids = append(ids, id)
		}
		if err := h.db.Select("id", "username", "display_name", "role").Where("id IN ?", ids).Find(&list).Error; err != nil {
			return nil, err
		}
		for _, user := range list {
			users[user.ID] = user
		}
	}
	out := make([]userGroupView, 0, len(groups))
	for _, group := range groups {
		ids := membersByGroup[group.ID]
		if ids == nil {
			ids = []uint{}
		}
		view := userGroupView{
			ID: group.ID, Name: group.Name, Description: group.Description,
			MemberIDs: ids, MemberCount: len(ids), Members: make([]userGroupMemberView, 0, len(ids)),
			CreatedAt: group.CreatedAt, UpdatedAt: group.UpdatedAt,
		}
		for _, id := range ids {
			if user, ok := users[id]; ok {
				view.Members = append(view.Members, userGroupMemberView{ID: user.ID, Username: user.Username, DisplayName: user.DisplayName, Role: user.Role})
			}
		}
		out = append(out, view)
	}
	return out, nil
}

func (h *handler) validateUserGroupRequest(req *userGroupReq, excludeID uint) (string, string, []uint, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if req.Name == "" {
		return "", "", nil, &userGroupErr{"用户组名称不能为空"}
	}
	if utf8.RuneCountInString(req.Name) > 64 {
		return "", "", nil, &userGroupErr{"用户组名称不能超过 64 个字符"}
	}
	if utf8.RuneCountInString(req.Description) > 255 {
		return "", "", nil, &userGroupErr{"描述不能超过 255 个字符"}
	}
	var count int64
	q := h.db.Model(&model.UserGroup{}).Where("name = ?", req.Name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	q.Count(&count)
	if count > 0 {
		return "", "", nil, &userGroupErr{"用户组名称已存在"}
	}
	ids := []uint{}
	if req.UserIDs != nil {
		ids = uniqueUintIDs(*req.UserIDs)
		if len(ids) > 0 {
			var n int64
			h.db.Model(&model.User{}).Where("id IN ?", ids).Count(&n)
			if int(n) != len(ids) {
				return "", "", nil, &userGroupErr{"选择的用户不存在"}
			}
		}
	}
	return req.Name, req.Description, ids, nil
}

type userGroupErr struct{ message string }

func (e *userGroupErr) Error() string { return e.message }

func (h *handler) listUserGroups(c *gin.Context) {
	var groups []model.UserGroup
	if err := h.db.Order("id ASC").Find(&groups).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询用户组失败")
		return
	}
	items, err := h.userGroupViews(groups)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询用户组成员失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *handler) createUserGroup(c *gin.Context) {
	var req userGroupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	name, description, ids, err := h.validateUserGroupRequest(&req, 0)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if req.UserIDs == nil {
		ids = []uint{}
	}
	group := model.UserGroup{Name: name, Description: description}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&group).Error; err != nil {
			return err
		}
		for _, id := range ids {
			if err := tx.Create(&model.UserGroupMember{GroupID: group.ID, UserID: id}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "创建用户组失败")
		return
	}
	views, _ := h.userGroupViews([]model.UserGroup{group})
	writeAudit(c, h.db, "创建用户组", group.Name, fmt.Sprintf("成员数：%d", len(ids)))
	c.JSON(http.StatusOK, gin.H{"item": views[0]})
}

func (h *handler) updateUserGroup(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var group model.UserGroup
	if err := h.db.First(&group, id).Error; err != nil {
		fail(c, http.StatusNotFound, "用户组不存在")
		return
	}
	var req userGroupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	name, description, ids, err := h.validateUserGroupRequest(&req, id)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&group).Updates(map[string]any{"name": name, "description": description}).Error; err != nil {
			return err
		}
		if req.UserIDs == nil {
			return nil
		}
		if err := tx.Where("group_id = ?", id).Delete(&model.UserGroupMember{}).Error; err != nil {
			return err
		}
		for _, uid := range ids {
			if err := tx.Create(&model.UserGroupMember{GroupID: id, UserID: uid}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "更新用户组失败")
		return
	}
	if err := h.db.First(&group, id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取用户组失败")
		return
	}
	views, _ := h.userGroupViews([]model.UserGroup{group})
	writeAudit(c, h.db, "编辑用户组", group.Name, "描述："+group.Description)
	c.JSON(http.StatusOK, gin.H{"item": views[0]})
}

func (h *handler) deleteUserGroup(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var group model.UserGroup
	if err := h.db.First(&group, id).Error; err != nil {
		fail(c, http.StatusNotFound, "用户组不存在")
		return
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("group_id = ?", id).Delete(&model.UserGroupMember{}).Error; err != nil {
			return err
		}
		return tx.Delete(&group).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除用户组失败")
		return
	}
	_ = h.db.Where("user_group_id = ?", id).Delete(&model.HostGrant{}).Error
	writeAudit(c, h.db, "删除用户组", group.Name, "描述："+group.Description)
	c.JSON(http.StatusOK, gin.H{"message": "用户组已删除"})
}
