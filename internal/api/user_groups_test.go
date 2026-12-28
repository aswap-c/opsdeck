package api

import (
	"net/http"
	"strconv"
	"testing"

	"opsplatform/internal/auth"
	"opsplatform/internal/model"
)

func TestUserGroupsAPI(t *testing.T) {
	env := newRDPTestEnv(t)
	alice := model.User{Username: "alice", Password: "x", DisplayName: "Alice", Role: model.RoleOperator}
	bob := model.User{Username: "bob", Password: "x", DisplayName: "Bob", Role: model.RoleViewer}
	if err := env.db.Create(&alice).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&bob).Error; err != nil {
		t.Fatal(err)
	}

	status, out := env.do(t, http.MethodPost, "/api/user-groups", env.token, map[string]any{
		"name": "运维组", "description": "平台运维人员", "user_ids": []uint{alice.ID, bob.ID},
	})
	if status != http.StatusOK {
		t.Fatalf("create user group: status=%d out=%v", status, out)
	}
	group := out["item"].(map[string]any)
	groupID := uint(group["id"].(float64))
	if int(group["member_count"].(float64)) != 2 || len(group["member_ids"].([]any)) != 2 {
		t.Fatalf("unexpected member info: %v", group)
	}

	status, _ = env.do(t, http.MethodPost, "/api/user-groups", env.token, map[string]any{"name": "运维组"})
	if status != http.StatusBadRequest {
		t.Fatalf("duplicate group name should be 400, got %d", status)
	}
	status, _ = env.do(t, http.MethodPost, "/api/user-groups", env.token, map[string]any{
		"name": "坏用户组", "user_ids": []uint{999999},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("unknown member should be 400, got %d", status)
	}

	status, out = env.do(t, http.MethodPut, "/api/user-groups/"+strconv.Itoa(int(groupID)), env.token, map[string]any{
		"name": "运维组", "description": "只保留 Bob", "user_ids": []uint{bob.ID},
	})
	if status != http.StatusOK {
		t.Fatalf("update user group: status=%d out=%v", status, out)
	}
	group = out["item"].(map[string]any)
	if int(group["member_count"].(float64)) != 1 || len(group["member_ids"].([]any)) != 1 {
		t.Fatalf("member update failed: %v", group)
	}

	status, out = env.do(t, http.MethodGet, "/api/user-groups", env.token, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 1 {
		t.Fatalf("list user groups: status=%d out=%v", status, out)
	}
	opToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 99, Username: "op", Role: model.RoleOperator})
	status, _ = env.do(t, http.MethodGet, "/api/user-groups", opToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("non-admin should not access user groups: %d", status)
	}
	status, _ = env.do(t, http.MethodDelete, "/api/user-groups/"+strconv.Itoa(int(groupID)), env.token, nil)
	if status != http.StatusOK {
		t.Fatalf("delete user group: %d", status)
	}
	var members int64
	env.db.Model(&model.UserGroupMember{}).Count(&members)
	if members != 0 {
		t.Fatalf("group members should be removed: %d", members)
	}
}
