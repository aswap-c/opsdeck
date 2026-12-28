package api

import (
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
)

type createGroupReq struct {
	Name     string `json:"name"`
	ParentID *uint  `json:"parent_id"`
}

// createGroup 创建分组（可通过 parent_id 指定上级分组以创建子分组），供主机列表层级展示与主机弹窗选择使用。
func (h *handler) createGroup(c *gin.Context) {
	var req createGroupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		fail(c, http.StatusBadRequest, "分组名称不能为空")
		return
	}
	if utf8.RuneCountInString(name) > 64 {
		fail(c, http.StatusBadRequest, "分组名称不能超过 64 个字符")
		return
	}

	var parentID *uint
	parentName := ""
	if req.ParentID != nil && *req.ParentID > 0 {
		var parent model.HostGroup
		if err := h.db.First(&parent, *req.ParentID).Error; err != nil {
			fail(c, http.StatusBadRequest, "上级分组不存在")
			return
		}
		if groupDepth(h.db, parent.ID) >= maxGroupDepth {
			fail(c, http.StatusBadRequest, fmt.Sprintf("分组层级最多支持 %d 级", maxGroupDepth))
			return
		}
		pid := parent.ID
		parentID = &pid
		parentName = parent.Name
	}

	var count int64
	h.db.Model(&model.HostGroup{}).Where("name = ?", name).Count(&count)
	if count > 0 {
		fail(c, http.StatusBadRequest, "分组已存在")
		return
	}
	group := &model.HostGroup{Name: name, ParentID: parentID}
	if err := h.db.Create(group).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建分组失败")
		return
	}
	detail := "创建主机分组"
	if parentName != "" {
		detail += "，上级分组：" + parentName
	}
	writeAudit(c, h.db, "创建分组", name, detail)
	c.JSON(http.StatusOK, group)
}

// deleteGroup 删除分组：存在子分组时禁止删除；存在主机时必须通过 move_to 指定这些主机要移动到的分组。
func (h *handler) deleteGroup(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var group model.HostGroup
	if err := h.db.First(&group, id).Error; err != nil {
		fail(c, http.StatusNotFound, "分组不存在")
		return
	}

	var children int64
	h.db.Model(&model.HostGroup{}).Where("parent_id = ?", group.ID).Count(&children)
	if children > 0 {
		fail(c, http.StatusBadRequest, "该分组下还有子分组，请先删除子分组")
		return
	}

	var hostCount int64
	h.db.Model(&model.Host{}).Where("group_name = ?", group.Name).Count(&hostCount)
	detail := "删除主机分组"
	if hostCount > 0 {
		moveTo := strings.TrimSpace(c.Query("move_to"))
		if moveTo == "" {
			fail(c, http.StatusBadRequest, fmt.Sprintf("该分组下还有 %d 台主机，请先选择这些主机的目标分组", hostCount))
			return
		}
		if moveTo == group.Name {
			fail(c, http.StatusBadRequest, "目标分组不能是当前分组")
			return
		}
		if moveTo != "默认分组" {
			var destCount int64
			h.db.Model(&model.HostGroup{}).Where("name = ?", moveTo).Count(&destCount)
			if destCount == 0 {
				fail(c, http.StatusBadRequest, "目标分组不存在")
				return
			}
		}
		ensureGroup(h.db, moveTo)
		if err := h.db.Model(&model.Host{}).Where("group_name = ?", group.Name).Update("group_name", moveTo).Error; err != nil {
			fail(c, http.StatusInternalServerError, "移动主机失败")
			return
		}
		detail = fmt.Sprintf("删除主机分组，%d 台主机移动到「%s」", hostCount, moveTo)
	}

	if err := h.db.Delete(&group).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除分组失败")
		return
	}
	_ = h.db.Where("target_type = ? AND target_id = ?", "group", group.ID).Delete(&model.AccessGrant{}).Error
	writeAudit(c, h.db, "删除分组", group.Name, detail)
	c.JSON(http.StatusOK, gin.H{"message": "分组已删除"})
}
