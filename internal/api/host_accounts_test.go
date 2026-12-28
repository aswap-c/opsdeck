package api

import (
	"net/http"
	"strconv"
	"testing"

	"opsplatform/internal/auth"
	"opsplatform/internal/model"
)

func TestMultiAccountBindingAndConnectionChoice(t *testing.T) {
	env := newRDPTestEnv(t)
	createAccount := func(name, username string) uint {
		status, out := env.do(t, http.MethodPost, "/api/accounts", env.token, map[string]any{
			"name": name, "username": username, "auth_type": "password", "password": "secret",
		})
		if status != http.StatusOK {
			t.Fatalf("create account %s: status=%d out=%v", name, status, out)
		}
		return uint(out["id"].(float64))
	}
	adminAccount := createAccount("linux-root", "root")
	readAccount := createAccount("linux-readuser", "readuser")
	status, out := env.do(t, http.MethodPost, "/api/hosts", env.token, map[string]any{
		"name": "multi-ssh", "ip": "10.0.0.21", "protocol": "rdp", "group_name": "默认分组",
		"account_ids": []uint{adminAccount, readAccount}, "account_id": readAccount,
	})
	if status != http.StatusOK {
		t.Fatalf("create multi-account host: status=%d out=%v", status, out)
	}
	hostID := uint(out["id"].(float64))
	accounts, ok := out["accounts"].([]any)
	if !ok || len(accounts) != 2 {
		t.Fatalf("host response should contain two bound accounts: %v", out["accounts"])
	}
	seenDefault := uint(0)
	for _, raw := range accounts {
		item := raw.(map[string]any)
		if item["is_default"] == true {
			seenDefault = uint(item["account_id"].(float64))
		}
	}
	if seenDefault != readAccount {
		t.Fatalf("default account should be readAccount %d, got %d", readAccount, seenDefault)
	}

	opToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 2, Username: "op", Role: model.RoleOperator})
	credentialPath := "/api/hosts/" + strconv.FormatUint(uint64(hostID), 10) + "/rdp-credentials?account_id="
	status, out = env.do(t, http.MethodGet, credentialPath+strconv.FormatUint(uint64(adminAccount), 10), env.token, nil)
	if status != http.StatusOK || out["username"] != "root" {
		t.Fatalf("admin should connect with any bound account: status=%d out=%v", status, out)
	}
	status, _ = env.do(t, http.MethodGet, credentialPath+strconv.FormatUint(uint64(adminAccount), 10), opToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("operator should not be able to select non-default account: status=%d", status)
	}
	status, out = env.do(t, http.MethodGet, credentialPath+strconv.FormatUint(uint64(readAccount), 10), opToken, nil)
	if status != http.StatusOK || out["username"] != "readuser" {
		t.Fatalf("operator should use default account: status=%d out=%v", status, out)
	}
	status, _ = env.do(t, http.MethodGet, "/api/hosts/"+strconv.FormatUint(uint64(hostID), 10)+"/rdp-credentials?account_id=99999", env.token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("unbound account must be rejected: status=%d", status)
	}
}
