package api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

type jumpRouteReq struct {
	Name        *string `json:"name"`
	TargetType  *string `json:"target_type"`
	TargetValue *string `json:"target_value"`
	JumpHostID  *uint   `json:"jump_host_id"`
	Enabled     *bool   `json:"enabled"`
	Remark      *string `json:"remark"`
}

func (h *handler) fillJumpRouteNames(routes []model.JumpRoute) {
	ids := make(map[uint]bool)
	for i := range routes {
		if routes[i].JumpHostID > 0 {
			ids[routes[i].JumpHostID] = true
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
	for i := range routes {
		routes[i].JumpHostName = names[routes[i].JumpHostID]
	}
}

func (h *handler) normalizeJumpRouteTarget(targetType, targetValue string) (string, string, error) {
	tt := strings.ToLower(strings.TrimSpace(targetType))
	tv := strings.TrimSpace(targetValue)
	switch tt {
	case model.JumpTargetHost:
		id, err := strconv.ParseUint(tv, 10, 64)
		if err != nil || id == 0 {
			return "", "", errors.New("请选择目标主机")
		}
		var host model.Host
		if err := h.db.First(&host, uint(id)).Error; err != nil {
			return "", "", errors.New("目标主机不存在")
		}
		return tt, strconv.FormatUint(id, 10), nil
	case model.JumpTargetGroup:
		if tv == "" {
			return "", "", errors.New("请选择目标分组")
		}
		var count int64
		h.db.Model(&model.HostGroup{}).Where("name = ?", tv).Count(&count)
		if count == 0 {
			return "", "", errors.New("目标分组不存在")
		}
		return tt, tv, nil
	case model.JumpTargetCIDR:
		if tv == "" {
			return "", "", errors.New("请填写目标网段，如 10.0.0.0/24 或单个 IP")
		}
		if !strings.Contains(tv, "/") {
			ip := net.ParseIP(tv)
			if ip == nil {
				return "", "", errors.New("目标网段格式无效，请输入如 10.0.0.0/24 或单个 IP")
			}
			if ip.To4() != nil {
				tv += "/32"
			} else {
				tv += "/128"
			}
		}
		_, network, err := net.ParseCIDR(tv)
		if err != nil {
			return "", "", errors.New("目标网段格式无效，请输入如 10.0.0.0/24 或单个 IP")
		}
		return tt, network.String(), nil
	default:
		return "", "", errors.New("目标类型仅支持主机（host）、分组（group）或网段（cidr）")
	}
}

// validateJumpRoute 校验路由配置：跳板机存在、避免直接自环、同一目标唯一，并模拟解析链防止循环引用与层级过深。
func (h *handler) validateJumpRoute(route *model.JumpRoute, excludeID uint) error {
	if strings.TrimSpace(route.Name) == "" {
		return errors.New("路由名称不能为空")
	}
	if len([]rune(route.Name)) > 128 {
		return errors.New("路由名称过长（最多 128 个字符）")
	}
	if len([]rune(route.Remark)) > 255 {
		return errors.New("备注过长（最多 255 个字符）")
	}
	if route.JumpHostID == 0 {
		return errors.New("请选择跳板机")
	}
	var jump model.Host
	if err := h.db.First(&jump, route.JumpHostID).Error; err != nil {
		return errors.New("所选跳板机不存在")
	}
	if route.TargetType == model.JumpTargetHost {
		var target model.Host
		if err := h.db.First(&target, route.TargetValue).Error; err != nil {
			return errors.New("目标主机不存在")
		}
		if target.ID == jump.ID {
			return errors.New("跳板机不能是目标主机自身")
		}
	}
	ctx, err := service.LoadJumpRouteContext(h.db)
	if err != nil {
		return errors.New("校验跳板路由失败")
	}
	if route.TargetType == model.JumpTargetGroup {
		for _, name := range ctx.GroupChain(jump.GroupName) {
			if name == route.TargetValue {
				return errors.New("跳板机不能位于目标分组（或其子分组）内，否则会形成循环路由")
			}
		}
	}
	if route.TargetType == model.JumpTargetCIDR {
		if ip := net.ParseIP(strings.TrimSpace(jump.IP)); ip != nil {
			if _, network, err := net.ParseCIDR(route.TargetValue); err == nil && network.Contains(ip) {
				return errors.New("跳板机 IP 不能位于目标网段内，否则会形成循环路由")
			}
		}
	}

	q := h.db.Model(&model.JumpRoute{}).Where("target_type = ? AND target_value = ?", route.TargetType, route.TargetValue)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var dup int64
	q.Count(&dup)
	if dup > 0 {
		return errors.New("该目标已存在跳板路由，请直接编辑已有路由")
	}

	// 模拟解析链：从跳板机开始沿已启用路由向上走，拦截循环引用与超过最大层级
	routes := make([]model.JumpRoute, 0, len(ctx.Routes)+1)
	for _, r := range ctx.Routes {
		if excludeID > 0 && r.ID == excludeID {
			continue
		}
		routes = append(routes, r)
	}
	if route.Enabled {
		candidate := *route
		if excludeID > 0 {
			candidate.ID = excludeID
		}
		routes = append(routes, candidate)
	}
	ctx.Routes = routes

	visited := map[uint]bool{}
	if route.TargetType == model.JumpTargetHost {
		if id, err := strconv.ParseUint(route.TargetValue, 10, 64); err == nil {
			visited[uint(id)] = true
		}
	}
	cur := jump
	hops := 0
	for {
		if cur.ID > 0 && visited[cur.ID] {
			return errors.New("跳板路由存在循环引用")
		}
		visited[cur.ID] = true
		hops++
		if hops > service.MaxJumpDepth {
			return fmt.Errorf("跳板层级过深（最多 %d 级）", service.MaxJumpDepth)
		}
		nextRoute := ctx.Match(&cur)
		if nextRoute == nil {
			break
		}
		var next model.Host
		if err := h.db.First(&next, nextRoute.JumpHostID).Error; err != nil {
			return fmt.Errorf("跳板机「%s」命中的路由「%s」指向的跳板机不存在", cur.Name, nextRoute.Name)
		}
		cur = next
	}
	return nil
}

func jumpRouteTargetText(r *model.JumpRoute) string {
	switch r.TargetType {
	case model.JumpTargetHost:
		return "主机 #" + r.TargetValue
	case model.JumpTargetGroup:
		return "分组：" + r.TargetValue
	case model.JumpTargetCIDR:
		return "网段：" + r.TargetValue
	default:
		return r.TargetValue
	}
}

func (h *handler) listJumpRoutes(c *gin.Context) {
	items := make([]model.JumpRoute, 0)
	if err := h.db.Order("id ASC").Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询跳板路由失败")
		return
	}
	h.fillJumpRouteNames(items)
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *handler) createJumpRoute(c *gin.Context) {
	var req jumpRouteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	name := ""
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	if name == "" {
		fail(c, http.StatusBadRequest, "请填写路由名称")
		return
	}
	tt, tv := "", ""
	if req.TargetType != nil {
		tt = *req.TargetType
	}
	if req.TargetValue != nil {
		tv = *req.TargetValue
	}
	nt, nv, err := h.normalizeJumpRouteTarget(tt, tv)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var jumpID uint
	if req.JumpHostID != nil {
		jumpID = *req.JumpHostID
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	remark := ""
	if req.Remark != nil {
		remark = strings.TrimSpace(*req.Remark)
	}
	route := &model.JumpRoute{
		Name:        name,
		TargetType:  nt,
		TargetValue: nv,
		JumpHostID:  jumpID,
		Enabled:     enabled,
		Remark:      remark,
		Operator:    ctxUsername(c),
	}
	if err := h.validateJumpRoute(route, 0); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.db.Create(route).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建跳板路由失败")
		return
	}
	one := []model.JumpRoute{*route}
	h.fillJumpRouteNames(one)
	route = &one[0]
	writeAudit(c, h.db, "创建跳板路由", route.Name, fmt.Sprintf("目标：%s，跳板机：%s", jumpRouteTargetText(route), route.JumpHostName))
	c.JSON(http.StatusOK, route)
}

func (h *handler) updateJumpRoute(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var route model.JumpRoute
	if err := h.db.First(&route, id).Error; err != nil {
		fail(c, http.StatusNotFound, "跳板路由不存在")
		return
	}
	var req jumpRouteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	if req.Name != nil {
		route.Name = strings.TrimSpace(*req.Name)
	}
	if req.Remark != nil {
		route.Remark = strings.TrimSpace(*req.Remark)
	}
	if req.Enabled != nil {
		route.Enabled = *req.Enabled
	}
	if req.JumpHostID != nil {
		route.JumpHostID = *req.JumpHostID
	}
	tt, tv := route.TargetType, route.TargetValue
	if req.TargetType != nil {
		tt = *req.TargetType
	}
	if req.TargetValue != nil {
		tv = *req.TargetValue
	}
	nt, nv, err := h.normalizeJumpRouteTarget(tt, tv)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	route.TargetType = nt
	route.TargetValue = nv
	if err := h.validateJumpRoute(&route, route.ID); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.db.Save(&route).Error; err != nil {
		fail(c, http.StatusInternalServerError, "更新跳板路由失败")
		return
	}
	one := []model.JumpRoute{route}
	h.fillJumpRouteNames(one)
	route = one[0]
	writeAudit(c, h.db, "编辑跳板路由", route.Name, fmt.Sprintf("目标：%s，跳板机：%s，启用：%s", jumpRouteTargetText(&route), route.JumpHostName, boolLabel(route.Enabled)))
	c.JSON(http.StatusOK, route)
}

func (h *handler) deleteJumpRoute(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var route model.JumpRoute
	if err := h.db.First(&route, id).Error; err != nil {
		fail(c, http.StatusNotFound, "跳板路由不存在")
		return
	}
	if err := h.db.Delete(&route).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除跳板路由失败")
		return
	}
	writeAudit(c, h.db, "删除跳板路由", route.Name, "目标："+jumpRouteTargetText(&route))
	c.JSON(http.StatusOK, gin.H{"message": "跳板路由已删除"})
}
