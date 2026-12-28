package api

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"opsplatform/internal/model"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

type createUserReq struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

type updateUserReq struct {
	DisplayName *string `json:"display_name"`
	Role        *string `json:"role"`
	Password    *string `json:"password"`
}

func (h *handler) listUsers(c *gin.Context) {
	items := make([]model.User, 0)
	if err := h.db.Order("id ASC").Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询用户失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *handler) createUser(c *gin.Context) {
	var req createUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	username := strings.TrimSpace(req.Username)
	if !usernamePattern.MatchString(username) {
		fail(c, http.StatusBadRequest, "用户名为 3-32 位字母、数字或 _ . -")
		return
	}
	if len(req.Password) < 6 {
		fail(c, http.StatusBadRequest, "密码长度至少为 6 位")
		return
	}
	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = model.RoleOperator
	}
	if !validRole(role) {
		fail(c, http.StatusBadRequest, "角色仅支持 admin、operator、viewer")
		return
	}

	var count int64
	h.db.Model(&model.User{}).Where("username = ?", username).Count(&count)
	if count > 0 {
		fail(c, http.StatusBadRequest, "用户名已存在")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "密码加密失败")
		return
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = username
	}
	user := &model.User{
		Username:    username,
		Password:    string(hash),
		DisplayName: displayName,
		Role:        role,
	}
	if err := h.db.Create(user).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建用户失败")
		return
	}
	writeAudit(c, h.db, "创建用户", username, "角色："+role)
	c.JSON(http.StatusOK, user)
}

func (h *handler) updateUser(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var user model.User
	if err := h.db.First(&user, id).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	var req updateUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}

	updates := map[string]any{}
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if name == "" {
			fail(c, http.StatusBadRequest, "显示名称不能为空")
			return
		}
		updates["display_name"] = name
	}
	if req.Role != nil {
		role := strings.TrimSpace(*req.Role)
		if !validRole(role) {
			fail(c, http.StatusBadRequest, "角色仅支持 admin、operator、viewer")
			return
		}
		if role != user.Role {
			if user.ID == ctxUserID(c) {
				fail(c, http.StatusBadRequest, "不能修改自己的角色")
				return
			}
			if user.Role == model.RoleAdmin {
				var admins int64
				h.db.Model(&model.User{}).Where("role = ?", model.RoleAdmin).Count(&admins)
				if admins <= 1 {
					fail(c, http.StatusBadRequest, "系统至少保留一个管理员")
					return
				}
			}
			updates["role"] = role
		}
	}
	if req.Password != nil && *req.Password != "" {
		pw := *req.Password
		if len(pw) < 6 {
			fail(c, http.StatusBadRequest, "密码长度至少为 6 位")
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		if err != nil {
			fail(c, http.StatusInternalServerError, "密码加密失败")
			return
		}
		updates["password"] = string(hash)
	}
	if len(updates) == 0 {
		c.JSON(http.StatusOK, user)
		return
	}
	if err := h.db.Model(&user).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "更新用户失败")
		return
	}
	if newRole, ok := updates["role"].(string); ok {
		switch newRole {
		case model.RoleAdmin:
			// 管理员自动拥有全部主机权限，保留旧规则反而会在将来降级时意外恢复。
			_ = h.db.Where("user_id = ?", user.ID).Delete(&model.AccessGrant{}).Error
		case model.RoleViewer:
			// 降为只读后只保留查看权限，不能留下 connect / execute。
			_ = h.db.Model(&model.AccessGrant{}).Where("user_id = ?", user.ID).Update("permissions", model.AccessView).Error
		}
	}
	if err := h.db.First(&user, id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取用户失败")
		return
	}
	writeAudit(c, h.db, "编辑用户", user.Username, "角色："+user.Role)
	c.JSON(http.StatusOK, user)
}

func (h *handler) deleteUser(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var user model.User
	if err := h.db.First(&user, id).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	if user.ID == ctxUserID(c) {
		fail(c, http.StatusBadRequest, "不能删除当前登录用户")
		return
	}
	if user.Role == model.RoleAdmin {
		var admins int64
		h.db.Model(&model.User{}).Where("role = ?", model.RoleAdmin).Count(&admins)
		if admins <= 1 {
			fail(c, http.StatusBadRequest, "系统至少保留一个管理员")
			return
		}
	}
	if err := h.db.Delete(&user).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除用户失败")
		return
	}
	_ = h.db.Where("user_id = ?", user.ID).Delete(&model.AccessGrant{}).Error
	writeAudit(c, h.db, "删除用户", user.Username, "角色："+user.Role)
	c.JSON(http.StatusOK, gin.H{"message": "用户已删除"})
}
