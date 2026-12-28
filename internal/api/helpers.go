package api

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"opsplatform/internal/config"
	"opsplatform/internal/middleware"
	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

type handler struct {
	cfg    *config.Config
	db     *gorm.DB
	dialer *service.HostDialer
	exec   *service.ExecService
	deploy *service.DeployService
	sched  *service.Scheduler
	plugin *service.PluginService
}

func fail(c *gin.Context, code int, msg string) {
	c.JSON(code, gin.H{"error": msg})
}

func ctxUserID(c *gin.Context) uint {
	v, _ := c.Get(middleware.CtxUserID)
	if id, ok := v.(uint); ok {
		return id
	}
	return 0
}

func ctxUsername(c *gin.Context) string {
	v, _ := c.Get(middleware.CtxUsername)
	s, _ := v.(string)
	return s
}

func ctxRole(c *gin.Context) string {
	v, _ := c.Get(middleware.CtxRole)
	s, _ := v.(string)
	return s
}

func writeAudit(c *gin.Context, db *gorm.DB, action, target, detail string) {
	writeAuditAs(db, ctxUsername(c), action, target, detail, c.ClientIP())
}

func writeAuditAs(db *gorm.DB, username, action, target, detail, ip string) {
	_ = db.Create(&model.AuditLog{
		Username: username,
		Action:   action,
		Target:   target,
		Detail:   detail,
		IP:       ip,
	}).Error
}

func parsePage(c *gin.Context) (page, pageSize int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	pageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func parseUintParam(c *gin.Context, name string) (uint, error) {
	raw := c.Param(name)
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || v == 0 {
		return 0, errors.New("无效的 ID")
	}
	return uint(v), nil
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

type groupStat struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	ParentID *uint  `json:"parent_id"`
	Total    int64  `json:"total"`
	Online   int64  `json:"online"`
}

const maxGroupDepth = 5

// groupDepth 返回分组所处层级（顶级分组为 1）。
func groupDepth(db *gorm.DB, id uint) int {
	depth := 1
	cur := id
	seen := map[uint]bool{}
	for depth < 32 {
		if seen[cur] {
			break
		}
		seen[cur] = true
		var g model.HostGroup
		if err := db.Select("id", "parent_id").First(&g, cur).Error; err != nil {
			break
		}
		if g.ParentID == nil || *g.ParentID == 0 {
			break
		}
		depth++
		cur = *g.ParentID
	}
	return depth
}

// ensureGroup 确保分组记录存在（主机使用新分组名时自动创建）。
func ensureGroup(db *gorm.DB, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	var count int64
	if err := db.Model(&model.HostGroup{}).Where("name = ?", name).Count(&count).Error; err != nil {
		return
	}
	if count == 0 {
		_ = db.Create(&model.HostGroup{Name: name}).Error
	}
}

// listGroups 返回全部分组（包括还没有主机的空分组），按创建顺序排列，并附带主机数与在线数。
func listGroups(db *gorm.DB) []groupStat {
	return listGroupsScoped(db, nil)
}

// listGroupsScoped 在 allowed 非 nil 时只统计这些主机，并隐藏只包含未授权主机的分组。
func listGroupsScoped(db *gorm.DB, allowed map[uint]bool) []groupStat {
	var groups []model.HostGroup
	db.Order("id ASC").Find(&groups)

	var rows []struct {
		GroupName string
		Total     int64
		Online    int64
	}
	hostQuery := db.Model(&model.Host{})
	if allowed != nil {
		if len(allowed) == 0 {
			return []groupStat{}
		}
		ids := make([]uint, 0, len(allowed))
		for id := range allowed {
			ids = append(ids, id)
		}
		hostQuery = hostQuery.Where("id IN ?", ids)
	}
	hostQuery.
		Select("group_name, count(*) AS total, sum(CASE WHEN status = ? THEN 1 ELSE 0 END) AS online", model.HostOnline).
		Group("group_name").
		Scan(&rows)

	stats := make(map[string]groupStat, len(groups)+len(rows))
	order := make([]string, 0, len(groups)+len(rows))
	for _, g := range groups {
		name := strings.TrimSpace(g.Name)
		if name == "" {
			continue
		}
		if _, ok := stats[name]; ok {
			continue
		}
		stats[name] = groupStat{ID: g.ID, Name: name, ParentID: g.ParentID}
		order = append(order, name)
	}
	for _, row := range rows {
		name := strings.TrimSpace(row.GroupName)
		if name == "" {
			name = "默认分组"
		}
		st, ok := stats[name]
		if !ok {
			st = groupStat{Name: name}
			order = append(order, name)
		}
		st.Total = row.Total
		st.Online = row.Online
		stats[name] = st
	}

	childParents := make(map[uint]bool, len(groups))
	visible := make(map[string]bool, len(rows))
	if allowed != nil {
		for _, row := range rows {
			name := strings.TrimSpace(row.GroupName)
			if name == "" {
				name = "默认分组"
			}
			visible[name] = true
		}
	}
	for _, g := range groups {
		if g.ParentID != nil && *g.ParentID > 0 {
			childParents[*g.ParentID] = true
		}
	}
	if allowed != nil {
		byID := make(map[uint]model.HostGroup, len(groups))
		for _, g := range groups {
			byID[g.ID] = g
		}
		changed := true
		for changed {
			changed = false
			for _, g := range groups {
				name := strings.TrimSpace(g.Name)
				if !visible[name] || g.ParentID == nil {
					continue
				}
				if parent, ok := byID[*g.ParentID]; ok {
					parentName := strings.TrimSpace(parent.Name)
					if parentName != "" && !visible[parentName] {
						visible[parentName] = true
						changed = true
					}
				}
			}
		}
	}

	out := make([]groupStat, 0, len(order))
	for _, name := range order {
		st := stats[name]
		if allowed != nil && !visible[name] {
			continue
		}
		// 默认分组为空（无主机且无子分组）时自动隐藏，避免界面出现空的默认分组。
		if st.Name == "默认分组" && st.Total == 0 && !childParents[st.ID] {
			continue
		}
		out = append(out, st)
	}
	return out
}

func parseHostIDs(csv string) []uint {
	seen := map[uint]struct{}{}
	out := make([]uint, 0)
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		v, err := strconv.ParseUint(part, 10, 64)
		if err != nil || v == 0 {
			continue
		}
		id := uint(v)
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func joinIDs(ids []uint) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatUint(uint64(id), 10))
	}
	return strings.Join(parts, ",")
}

func validRole(role string) bool {
	switch role {
	case model.RoleAdmin, model.RoleOperator, model.RoleViewer:
		return true
	}
	return false
}

var errNotFound = errors.New("记录不存在")

func fmtExecTarget(exID uint) string {
	return fmt.Sprintf("执行 #%d", exID)
}

// fillJumpInfo 根据跳板路由为列表中的主机补充生效的跳板机与路由名称（兼容旧版 host.JumpHostID 字段）。
func (h *handler) fillJumpInfo(hosts []model.Host) {
	ctx, err := service.LoadJumpRouteContext(h.db)
	if err != nil {
		return
	}
	ids := make(map[uint]bool)
	for i := range hosts {
		if route := ctx.Match(&hosts[i]); route != nil {
			hosts[i].JumpRouteName = route.Name
			ids[route.JumpHostID] = true
		} else if hosts[i].JumpHostID != nil && *hosts[i].JumpHostID > 0 {
			ids[*hosts[i].JumpHostID] = true
		}
	}
	names := make(map[uint]string)
	if len(ids) > 0 {
		idList := make([]uint, 0, len(ids))
		for id := range ids {
			idList = append(idList, id)
		}
		var jumpHosts []model.Host
		h.db.Select("id", "name").Where("id IN ?", idList).Find(&jumpHosts)
		for _, jh := range jumpHosts {
			names[jh.ID] = jh.Name
		}
	}
	for i := range hosts {
		if route := ctx.Match(&hosts[i]); route != nil {
			hosts[i].JumpHostName = names[route.JumpHostID]
		} else if hosts[i].JumpHostID != nil && *hosts[i].JumpHostID > 0 {
			hosts[i].JumpHostName = names[*hosts[i].JumpHostID]
		}
	}
}
