package api

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"opsplatform/internal/auth"
	"opsplatform/internal/model"
)

func TestAccessGrantsAPIAndHostScope(t *testing.T) {
	env := newRDPTestEnv(t)
	parent := model.HostGroup{Name: "生产组"}
	if err := env.db.Create(&parent).Error; err != nil {
		t.Fatal(err)
	}
	child := model.HostGroup{Name: "数据库子组", ParentID: &parent.ID}
	if err := env.db.Create(&child).Error; err != nil {
		t.Fatal(err)
	}
	op := model.User{Username: "scope-op", Password: "x", DisplayName: "范围操作员", Role: model.RoleOperator}
	if err := env.db.Create(&op).Error; err != nil {
		t.Fatal(err)
	}
	viewer := model.User{Username: "scope-viewer", Password: "x", DisplayName: "范围只读", Role: model.RoleViewer}
	if err := env.db.Create(&viewer).Error; err != nil {
		t.Fatal(err)
	}
	hosts := []model.Host{
		{Name: "生产主机", IP: "10.0.0.1", Username: "root", GroupName: parent.Name},
		{Name: "子组主机", IP: "10.0.0.2", Username: "root", GroupName: child.Name},
		{Name: "未授权主机", IP: "10.0.0.3", Username: "root", GroupName: "未授权组"},
	}
	for i := range hosts {
		if err := env.db.Create(&hosts[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	opToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &op)

	hostIDs := func(out map[string]any) map[uint]bool {
		result := map[uint]bool{}
		for _, raw := range out["items"].([]any) {
			result[uint(raw.(map[string]any)["id"].(float64))] = true
		}
		return result
	}

	// 没有授权规则时，非管理员看不到任何主机。
	status, out := env.do(t, http.MethodGet, "/api/hosts", opToken, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 0 {
		t.Fatalf("operator without grants should see no hosts: status=%d out=%v", status, out)
	}
	status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconv.FormatUint(uint64(hosts[0].ID), 10), opToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("operator without grant host detail: want 403, got %d", status)
	}

	// 授权通过分组继承到子分组；execute 自动补上 view，但不自动授予 connect。
	status, out = env.do(t, http.MethodPost, "/api/access-grants", env.token, map[string]any{
		"user_id": op.ID, "target_type": "group", "target_id": parent.ID,
		"permissions": []string{"execute"}, "remark": "生产组值班",
	})
	if status != http.StatusOK {
		t.Fatalf("create group grant: status=%d out=%v", status, out)
	}
	grantItem := out["item"].(map[string]any)
	grantID := uint(grantItem["id"].(float64))
	perms := grantItem["permissions"].([]any)
	if len(perms) != 2 || perms[0] != "view" || perms[1] != "execute" {
		t.Fatalf("execute grant should imply view only: %v", perms)
	}
	status, out = env.do(t, http.MethodGet, "/api/hosts", opToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list hosts: %d", status)
	}
	visible := hostIDs(out)
	if !visible[hosts[0].ID] || !visible[hosts[1].ID] || visible[hosts[2].ID] || len(visible) != 2 {
		t.Fatalf("group grant did not include descendants/exclude others: %v", visible)
	}
	status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconv.FormatUint(uint64(hosts[2].ID), 10), opToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("unauthorized host detail: want 403, got %d", status)
	}
	status, _ = env.do(t, http.MethodPost, "/api/exec", opToken, map[string]any{
		"command": "id", "host_ids": []uint{hosts[2].ID},
	})
	if status != http.StatusForbidden {
		t.Fatalf("exec on unauthorized host: want 403, got %d", status)
	}
	status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconv.FormatUint(uint64(hosts[0].ID), 10)+"/rdp-credentials", opToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("execute grant without connect should not open terminal/credentials: got %d", status)
	}
	status, _ = env.do(t, http.MethodPut, "/api/access-grants/"+strconv.FormatUint(uint64(grantID), 10), env.token, map[string]any{
		"user_id": op.ID, "target_type": "group", "target_id": parent.ID,
		"permissions": []string{"view", "connect", "execute"}, "enabled": true, "remark": "生产组值班",
	})
	if status != http.StatusOK {
		t.Fatalf("update grant to add connect: %d", status)
	}
	status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconv.FormatUint(uint64(hosts[0].ID), 10)+"/rdp-credentials", opToken, nil)
	// 现在 connect 已授权，该主机是 SSH，因此通过授权校验后返回 400。
	if status != http.StatusBadRequest {
		t.Fatalf("operator connect check should reach SSH protocol validation: got %d", status)
	}
	status, out = env.do(t, http.MethodGet, "/api/access-grants/effective?user_id="+strconv.FormatUint(uint64(op.ID), 10), env.token, nil)
	if status != http.StatusOK || int(out["total"].(float64)) != 2 {
		t.Fatalf("effective access query: status=%d out=%v", status, out)
	}
	status, out = env.do(t, http.MethodGet, "/api/groups", opToken, nil)
	if status != http.StatusOK {
		t.Fatalf("scoped groups: %d", status)
	}
	groupItems := out["items"].([]any)
	if len(groupItems) != 2 {
		t.Fatalf("scoped groups should include parent and child only: %v", groupItems)
	}

	// 只读角色只能授予查看；查看规则不能直接连接/获取 RDP 凭据。
	status, _ = env.do(t, http.MethodPost, "/api/access-grants", env.token, map[string]any{
		"user_id": viewer.ID, "target_type": "host", "target_id": hosts[0].ID, "permissions": []string{"connect"},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("viewer connect grant should be rejected: %d", status)
	}
	status, out = env.do(t, http.MethodPost, "/api/access-grants", env.token, map[string]any{
		"user_id": viewer.ID, "target_type": "host", "target_id": hosts[0].ID, "permissions": []string{"view"},
	})
	if status != http.StatusOK {
		t.Fatalf("viewer view grant: status=%d out=%v", status, out)
	}
	viewerGrantID := uint(out["item"].(map[string]any)["id"].(float64))
	viewerToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &viewer)
	status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconv.FormatUint(uint64(hosts[0].ID), 10)+"/rdp-credentials", viewerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("viewer credential endpoint should be forbidden by role gate: %d", status)
	}

	// 过期规则立即失效。
	if err := env.db.Model(&model.AccessGrant{}).Where("id = ?", grantID).Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	status, out = env.do(t, http.MethodGet, "/api/hosts", opToken, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 0 {
		t.Fatalf("expired grant should deny host access: status=%d out=%v", status, out)
	}

	// 删除授权与管理员不受限。
	status, _ = env.do(t, http.MethodDelete, "/api/access-grants/"+strconv.FormatUint(uint64(grantID), 10), env.token, nil)
	if status != http.StatusOK {
		t.Fatalf("delete grant: %d", status)
	}
	status, _ = env.do(t, http.MethodDelete, "/api/access-grants/"+strconv.FormatUint(uint64(viewerGrantID), 10), env.token, nil)
	if status != http.StatusOK {
		t.Fatalf("delete viewer grant: %d", status)
	}
	status, out = env.do(t, http.MethodGet, "/api/hosts", env.token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 3 {
		t.Fatalf("admin should still see all 3 hosts: status=%d out=%v", status, out)
	}
}
