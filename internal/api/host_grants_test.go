package api

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"opsplatform/internal/auth"
	"opsplatform/internal/model"
)

const testAllHostActions = model.HostActionView | model.HostActionList | model.HostActionCreate |
	model.HostActionUpdate | model.HostActionDelete | model.HostActionConnect | model.HostActionExecute

func grantTestHostViewConnect(t *testing.T, env *rdpTestEnv, userID, hostID uint) {
	t.Helper()
	userGroup := model.UserGroup{Name: fmt.Sprintf("test-host-grant-%d-%d", userID, hostID)}
	if err := env.db.Create(&userGroup).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&model.UserGroupMember{GroupID: userGroup.ID, UserID: userID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&model.HostGrant{
		UserGroupID: userGroup.ID, TargetType: "host", TargetID: hostID,
		Actions: model.HostActionView | model.HostActionList | model.HostActionConnect,
		Enabled: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

func grantTestGroupAll(t *testing.T, env *rdpTestEnv, userID uint, groupName string) {
	t.Helper()
	var hostGroup model.HostGroup
	if err := env.db.Where("name = ?", groupName).First(&hostGroup).Error; err != nil {
		hostGroup = model.HostGroup{Name: groupName}
		if err := env.db.Create(&hostGroup).Error; err != nil {
			t.Fatal(err)
		}
	}
	userGroup := model.UserGroup{Name: fmt.Sprintf("test-host-group-grant-%d-%s", userID, groupName)}
	if err := env.db.Create(&userGroup).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&model.UserGroupMember{GroupID: userGroup.ID, UserID: userID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&model.HostGrant{
		UserGroupID: userGroup.ID, TargetType: "group", TargetID: hostGroup.ID,
		Actions: testAllHostActions, Enabled: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestHostGrantScopeAndEnforcement(t *testing.T) {
	env := newRDPTestEnv(t)
	parent := model.HostGroup{Name: "生产组"}
	if err := env.db.Create(&parent).Error; err != nil {
		t.Fatal(err)
	}
	child := model.HostGroup{Name: "子组", ParentID: &parent.ID}
	if err := env.db.Create(&child).Error; err != nil {
		t.Fatal(err)
	}
	hosts := []model.Host{
		{Name: "h-parent", IP: "10.0.0.1", Username: "root", GroupName: parent.Name},
		{Name: "h-child", IP: "10.0.0.2", Username: "root", GroupName: child.Name},
		{Name: "h-other", IP: "10.0.0.3", Username: "root", GroupName: "未授权组"},
	}
	for i := range hosts {
		if err := env.db.Create(&hosts[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	op := model.User{Username: "grant-op", Password: "x", Role: model.RoleOperator}
	if err := env.db.Create(&op).Error; err != nil {
		t.Fatal(err)
	}
	token, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &op)

	status, out := env.do(t, http.MethodGet, "/api/hosts", token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 0 {
		t.Fatalf("no grants should see no hosts: status=%d out=%v", status, out)
	}
	status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconv.Itoa(int(hosts[0].ID)), token, nil)
	if status != http.StatusForbidden {
		t.Fatalf("no-grant host detail should be 403, got %d", status)
	}

	// 通过用户组获得生产组（含子组）的全部操作。
	userGroup := model.UserGroup{Name: "主机运维组"}
	if err := env.db.Create(&userGroup).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&model.UserGroupMember{GroupID: userGroup.ID, UserID: op.ID}).Error; err != nil {
		t.Fatal(err)
	}
	status, out = env.do(t, http.MethodPost, "/api/host-grants", env.token, map[string]any{
		"user_group_id": userGroup.ID, "target_type": "group", "target_id": parent.ID,
		"actions": []string{"view", "list", "connect", "execute"},
	})
	if status != http.StatusOK {
		t.Fatalf("create host grant: status=%d out=%v", status, out)
	}
	grantID := uint(out["item"].(map[string]any)["id"].(float64))
	status, out = env.do(t, http.MethodGet, "/api/hosts", token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 2 {
		t.Fatalf("grant should expose group and child hosts: status=%d out=%v", status, out)
	}
	status, _ = env.do(t, http.MethodPost, "/api/exec", token, map[string]any{"host_ids": []uint{hosts[2].ID}, "command": "id"})
	if status != http.StatusForbidden {
		t.Fatalf("exec outside grant should be 403, got %d", status)
	}
	status, out = env.do(t, http.MethodGet, "/api/host-grants", env.token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 1 {
		t.Fatalf("list host grants: status=%d out=%v", status, out)
	}
	// 过期规则失效。
	if err := env.db.Model(&model.HostGrant{}).Where("id = ?", grantID).Update("expires_at", "2000-01-01T00:00:00Z").Error; err != nil {
		t.Fatal(err)
	}
	status, out = env.do(t, http.MethodGet, "/api/hosts", token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 0 {
		t.Fatalf("expired grant should deny: status=%d out=%v", status, out)
	}
}

func TestHostGrantDirectUser(t *testing.T) {
	env := newRDPTestEnv(t)
	host := model.Host{Name: "direct-host", IP: "10.0.9.1", Username: "root", GroupName: "默认分组"}
	if err := env.db.Create(&host).Error; err != nil {
		t.Fatal(err)
	}
	op := model.User{Username: "direct-op", Password: "x", DisplayName: "直接授权用户", Role: model.RoleOperator}
	if err := env.db.Create(&op).Error; err != nil {
		t.Fatal(err)
	}
	token, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &op)

	// 没有用户组、没有授权时默认不可见。
	status, out := env.do(t, http.MethodGet, "/api/hosts", token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 0 {
		t.Fatalf("ungranted user should see no hosts: status=%d out=%v", status, out)
	}
	status, out = env.do(t, http.MethodPost, "/api/host-grants", env.token, map[string]any{
		"user_id": op.ID, "target_type": "host", "target_id": host.ID,
		"actions": []string{"view", "list", "connect"},
	})
	if status != http.StatusOK {
		t.Fatalf("create direct-user grant: status=%d out=%v", status, out)
	}
	item := out["item"].(map[string]any)
	if uint(item["user_id"].(float64)) != op.ID || item["username"] != op.Username {
		t.Fatalf("direct grant should return subject user info: %v", item)
	}
	status, out = env.do(t, http.MethodGet, "/api/hosts", token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 1 {
		t.Fatalf("direct user grant should expose host: status=%d out=%v", status, out)
	}
	status, out = env.do(t, http.MethodGet, "/api/host-grants", env.token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 1 {
		t.Fatalf("list direct grant: status=%d out=%v", status, out)
	}
	status, _ = env.do(t, http.MethodPost, "/api/host-grants", env.token, map[string]any{
		"user_id": op.ID, "user_group_id": 123, "target_type": "host", "target_id": host.ID,
		"actions": []string{"view"},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("both user and user group must be rejected: %d", status)
	}
	admin := model.User{Username: "direct-admin", Password: "x", Role: model.RoleAdmin}
	if err := env.db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	status, _ = env.do(t, http.MethodPost, "/api/host-grants", env.token, map[string]any{
		"user_id": admin.ID, "target_type": "host", "target_id": host.ID,
		"actions": []string{"view"},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("direct grant to admin should be rejected: %d", status)
	}
}
