package api

import (
	"net/http"
	"strconv"
	"testing"

	"opsplatform/internal/auth"
	"opsplatform/internal/model"
	"opsplatform/internal/security"
	"opsplatform/internal/service"
)

func TestAssetAccountsAPI(t *testing.T) {
	env := newRDPTestEnv(t)
	opToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 2, Username: "op", Role: model.RoleOperator})
	viewerToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 3, Username: "viewer", Role: model.RoleViewer})
	grantTestGroupAll(t, env, 2, "默认分组")

	// 只读角色可查看，不能创建
	status, _ := env.do(t, http.MethodGet, "/api/accounts", viewerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("viewer list accounts should be 200, got %d", status)
	}
	status, _ = env.do(t, http.MethodPost, "/api/accounts", viewerToken, map[string]any{
		"name": "viewer-acc", "username": "root", "auth_type": "password", "password": "x",
	})
	if status != http.StatusForbidden {
		t.Fatalf("viewer create account should be 403, got %d", status)
	}

	// 操作员创建密码账号，响应不返回明文/密文
	status, out := env.do(t, http.MethodPost, "/api/accounts", opToken, map[string]any{
		"name": "生产 root", "username": "root", "auth_type": "password", "password": "secret-1", "remark": "生产环境",
	})
	if status != http.StatusOK {
		t.Fatalf("create account failed: status=%d out=%v", status, out)
	}
	accountID := uint(out["id"].(float64))
	if _, ok := out["password"]; ok {
		t.Fatalf("account response should not include password: %v", out)
	}
	if out["has_secret"] != true || out["host_count"].(float64) != 0 {
		t.Fatalf("unexpected created account: %v", out)
	}

	// 重名拒绝
	status, _ = env.do(t, http.MethodPost, "/api/accounts", opToken, map[string]any{
		"name": "生产 root", "username": "other", "auth_type": "password", "password": "x",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("duplicate account name should be 400, got %d", status)
	}

	// SSH 主机绑定账号：无需在主机上填写密码
	status, hostOut := env.do(t, http.MethodPost, "/api/hosts", opToken, map[string]any{
		"name": "web-01", "ip": "10.0.0.10", "port": 22, "protocol": "ssh",
		"account_id": accountID, "group_name": "默认分组",
	})
	if status != http.StatusOK {
		t.Fatalf("create host with account failed: status=%d out=%v", status, hostOut)
	}
	hostID := uint(hostOut["id"].(float64))
	if hostOut["username"] != "root" || hostOut["auth_type"] != "password" || hostOut["account_name"] != "生产 root" || hostOut["has_secret"] != true {
		t.Fatalf("host should inherit account info: %v", hostOut)
	}
	if hostOut["account_id"] == nil || uint(hostOut["account_id"].(float64)) != accountID {
		t.Fatalf("host should store account_id: %v", hostOut)
	}

	// 账号引用计数
	status, out = env.do(t, http.MethodGet, "/api/accounts", opToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list accounts failed: %d", status)
	}
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["host_count"].(float64) != 1 {
		t.Fatalf("account host_count should be 1: %v", items)
	}

	// 连接解析使用账号凭据（修改账号后自动生效）
	status, out = env.do(t, http.MethodPut, "/api/accounts/"+strconvUint(accountID), opToken, map[string]any{
		"name": "生产 root", "username": "deploy", "auth_type": "password", "remark": "更新后",
	})
	if status != http.StatusOK || out["username"] != "deploy" {
		t.Fatalf("update account keeping password failed: status=%d out=%v", status, out)
	}
	var host model.Host
	if err := env.db.First(&host, hostID).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveHostCredentials(env.db, &host); err != nil {
		t.Fatal(err)
	}
	if host.Username != "deploy" || host.AuthType != model.AuthPassword {
		t.Fatalf("resolved host should use updated account user/auth: %+v", host)
	}
	plain, err := security.Decrypt(env.cfg.SecretKey, host.Password)
	if err != nil || plain != "secret-1" {
		t.Fatalf("blank password update should keep old secret, got %q err=%v", plain, err)
	}
	status, _ = env.do(t, http.MethodPut, "/api/accounts/"+strconvUint(accountID), opToken, map[string]any{
		"name": "生产 root", "username": "deploy", "auth_type": "password", "password": "secret-2",
	})
	if status != http.StatusOK {
		t.Fatalf("update account password failed: %d", status)
	}
	host = model.Host{}
	if err := env.db.First(&host, hostID).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.ResolveHostCredentials(env.db, &host); err != nil {
		t.Fatal(err)
	}
	plain, err = security.Decrypt(env.cfg.SecretKey, host.Password)
	if err != nil || plain != "secret-2" {
		t.Fatalf("host should resolve updated password, got %q err=%v", plain, err)
	}

	// 切换为私钥认证需提供私钥
	status, _ = env.do(t, http.MethodPut, "/api/accounts/"+strconvUint(accountID), opToken, map[string]any{
		"name": "生产 root", "username": "deploy", "auth_type": "key",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("switch to key without private key should be 400, got %d", status)
	}
	status, _ = env.do(t, http.MethodPut, "/api/accounts/"+strconvUint(accountID), opToken, map[string]any{
		"name": "生产 root", "username": "deploy", "auth_type": "key", "private_key": "dummy-key",
	})
	if status != http.StatusOK {
		t.Fatalf("switch to key with private key failed: %d", status)
	}

	// 私钥账号不能绑定到 RDP 主机
	status, _ = env.do(t, http.MethodPost, "/api/hosts", opToken, map[string]any{
		"name": "win-01", "ip": "10.0.0.20", "port": 3389, "protocol": "rdp", "account_id": accountID,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("rdp host with key account should be 400, got %d", status)
	}

	// 被主机引用的账号不能删除
	status, _ = env.do(t, http.MethodDelete, "/api/accounts/"+strconvUint(accountID), opToken, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("delete referenced account should be 400, got %d", status)
	}

	// 解除引用后可删除
	status, _ = env.do(t, http.MethodDelete, "/api/hosts/"+strconvUint(hostID), opToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delete host failed: %d", status)
	}
	status, _ = env.do(t, http.MethodDelete, "/api/accounts/"+strconvUint(accountID), opToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delete unreferenced account failed: %d", status)
	}

	// 切换账号接口对不存在的账号给出明确错误
	status, out = env.do(t, http.MethodPost, "/api/host-check", opToken, map[string]any{
		"ip": "10.0.0.10", "username": "root", "protocol": "ssh", "account_id": 99999,
	})
	if status != http.StatusBadRequest || out["error"] != "资产账号不存在" {
		t.Fatalf("host-check with missing account should be 400, got status=%d out=%v", status, out)
	}

	// 账号被 RDP 主机引用时不能切换为私钥认证
	status, rdpAccOut := env.do(t, http.MethodPost, "/api/accounts", opToken, map[string]any{
		"name": "Windows 管理员", "username": "Administrator", "auth_type": "password", "password": "win-secret",
	})
	if status != http.StatusOK {
		t.Fatalf("create rdp account failed: %v", rdpAccOut)
	}
	rdpAccID := uint(rdpAccOut["id"].(float64))
	status, rdpHostOut := env.do(t, http.MethodPost, "/api/hosts", opToken, map[string]any{
		"name": "win-02", "ip": "10.0.0.21", "port": 3389, "protocol": "rdp", "account_id": rdpAccID,
	})
	if status != http.StatusOK {
		t.Fatalf("create rdp host with password account failed: status=%d out=%v", status, rdpHostOut)
	}
	if rdpHostOut["username"] != "Administrator" || rdpHostOut["protocol"] != "rdp" {
		t.Fatalf("rdp host should inherit account username: %v", rdpHostOut)
	}
	status, _ = env.do(t, http.MethodPut, "/api/accounts/"+strconvUint(rdpAccID), opToken, map[string]any{
		"name": "Windows 管理员", "username": "Administrator", "auth_type": "key", "private_key": "dummy-key",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("switch rdp-referenced account to key should be 400, got %d", status)
	}

	// RDP 凭据接口返回账号密码
	rdpHostID := uint(rdpHostOut["id"].(float64))
	status, credOut := env.do(t, http.MethodGet, "/api/hosts/"+strconv.Itoa(int(rdpHostID))+"/rdp-credentials", opToken, nil)
	if status != http.StatusOK || credOut["username"] != "Administrator" || credOut["password"] != "win-secret" {
		t.Fatalf("rdp credentials should come from account: status=%d out=%v", status, credOut)
	}
}
