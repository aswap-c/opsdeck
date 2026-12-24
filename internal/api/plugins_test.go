package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"opsplatform/internal/auth"
	"opsplatform/internal/model"
)

func (e *rdpTestEnv) uploadPlugin(t *testing.T, token, filename string, data []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()
	req, err := http.NewRequest(http.MethodPost, e.server.URL+"/api/plugins", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func makeAPIPluginZip(t *testing.T, manifest any, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mb, _ := json.Marshal(manifest)
	w, _ := zw.Create("plugin.json")
	_, _ = w.Write(mb)
	for name, content := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPluginsAPI(t *testing.T) {
	env := newRDPTestEnv(t)
	opToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 2, Username: "op", Role: model.RoleOperator})
	viewerToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 3, Username: "viewer", Role: model.RoleViewer})

	// 远程插件 JSON 上传
	remoteManifest := []byte(`{"id":"remote-api","name":"远程 API 插件","version":"1.0.0","description":"demo","type":"remote","actions":[{"id":"df","name":"查看磁盘","command":"df -h"}]}`)
	status, out := env.uploadPlugin(t, opToken, "plugin.json", remoteManifest)
	if status != http.StatusForbidden {
		t.Fatalf("operator upload should be 403, got %d %v", status, out)
	}
	status, out = env.uploadPlugin(t, env.token, "plugin.json", remoteManifest)
	if status != http.StatusOK || out["key"] != "remote-api" || out["type"] != "remote" || out["enabled"] != true {
		t.Fatalf("admin upload remote plugin failed: status=%d out=%v", status, out)
	}
	remoteID := uint(out["id"].(float64))
	actions, _ := out["actions"].([]any)
	if len(actions) != 1 {
		t.Fatalf("uploaded plugin should return actions, got %v", out["actions"])
	}
	status, _ = env.uploadPlugin(t, env.token, "plugin.json", []byte(`{"id":"BAD","name":"x","actions":[]}`))
	if status != http.StatusBadRequest {
		t.Fatalf("invalid manifest upload should be 400, got %d", status)
	}

	// 本地插件 zip 上传与运行
	localManifest := map[string]any{
		"id": "local-api", "name": "本地 API 插件", "version": "1.0.0", "type": "local",
		"actions": []map[string]any{{
			"id": "hello", "name": "问候", "entry": "bin/hello.sh", "args": []string{"{{who}}"},
			"fields": []map[string]any{{"key": "who", "label": "对象", "required": true}},
		}},
	}
	zipData := makeAPIPluginZip(t, localManifest, map[string]string{"bin/hello.sh": "#!/bin/sh\necho \"hello $1\"\n"})
	status, out = env.uploadPlugin(t, env.token, "local-api.zip", zipData)
	if status != http.StatusOK || out["key"] != "local-api" || out["type"] != "local" {
		t.Fatalf("upload local plugin failed: status=%d out=%v", status, out)
	}
	localID := uint(out["id"].(float64))

	status, out = env.do(t, http.MethodPost, "/api/plugins/"+strconvUint(localID)+"/run", env.token, map[string]any{
		"action_id": "hello", "params": map[string]string{"who": "OpsDeck"},
	})
	if status != http.StatusOK || out["status"] != model.ExecSuccess {
		t.Fatalf("admin run local plugin failed: status=%d out=%v", status, out)
	}
	results, _ := out["results"].([]any)
	if len(results) != 1 || results[0].(map[string]any)["output"] != "hello OpsDeck\n" && results[0].(map[string]any)["output"] != "hello OpsDeck" {
		t.Fatalf("unexpected local run results: %v", out["results"])
	}
	// 操作员不能运行本地插件
	status, _ = env.do(t, http.MethodPost, "/api/plugins/"+strconvUint(localID)+"/run", opToken, map[string]any{
		"action_id": "hello", "params": map[string]string{"who": "x"},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("operator running local plugin should be 400, got %d", status)
	}
	// 只读角色不能运行
	status, _ = env.do(t, http.MethodPost, "/api/plugins/"+strconvUint(localID)+"/run", viewerToken, map[string]any{
		"action_id": "hello", "params": map[string]string{"who": "x"},
	})
	if status != http.StatusForbidden {
		t.Fatalf("viewer running plugin should be 403, got %d", status)
	}

	// 远程动作缺少主机、必填参数校验
	status, _ = env.do(t, http.MethodPost, "/api/plugins/"+strconvUint(remoteID)+"/run", env.token, map[string]any{"action_id": "df"})
	if status != http.StatusBadRequest {
		t.Fatalf("remote run without hosts should be 400, got %d", status)
	}

	// 运行记录列表与详情
	status, out = env.do(t, http.MethodGet, "/api/plugins/runs?plugin_id="+strconvUint(localID), env.token, nil)
	if status != http.StatusOK || int(out["total"].(float64)) != 1 {
		t.Fatalf("plugin runs list unexpected: status=%d out=%v", status, out)
	}
	items := out["items"].([]any)
	runID := uint(items[0].(map[string]any)["id"].(float64))
	status, out = env.do(t, http.MethodGet, "/api/plugins/runs/"+strconvUint(runID), env.token, nil)
	if status != http.StatusOK || out["action_id"] != "hello" {
		t.Fatalf("plugin run detail unexpected: status=%d out=%v", status, out)
	}
	if rs, _ := out["results"].([]any); len(rs) != 1 {
		t.Fatalf("plugin run detail results missing: %v", out)
	}

	// 停用后普通用户列表不可见、不可运行；管理员仍可见并返回已停用
	status, out = env.do(t, http.MethodPut, "/api/plugins/"+strconvUint(remoteID), env.token, map[string]any{"enabled": false})
	if status != http.StatusOK || out["enabled"] != false {
		t.Fatalf("disable plugin failed: status=%d out=%v", status, out)
	}
	status, out = env.do(t, http.MethodGet, "/api/plugins", opToken, nil)
	if status != http.StatusOK {
		t.Fatalf("operator list plugins failed: %d", status)
	}
	for _, it := range out["items"].([]any) {
		if it.(map[string]any)["key"] == "remote-api" {
			t.Fatalf("disabled plugin should be hidden from operator list: %v", out)
		}
	}
	status, out = env.do(t, http.MethodGet, "/api/plugins", env.token, nil)
	if status != http.StatusOK || int(out["total"].(float64)) != 2 {
		t.Fatalf("admin list should see all plugins: %v", out)
	}
	status, _ = env.do(t, http.MethodPost, "/api/plugins/"+strconvUint(remoteID)+"/run", env.token, map[string]any{"action_id": "df", "host_ids": []uint{1}})
	if status != http.StatusBadRequest {
		t.Fatalf("run disabled plugin should be 400, got %d", status)
	}
	status, out = env.do(t, http.MethodPut, "/api/plugins/"+strconvUint(remoteID), opToken, map[string]any{"enabled": true})
	if status != http.StatusForbidden {
		t.Fatalf("operator update plugin should be 403, got %d %v", status, out)
	}

	// 卸载本地插件，运行记录一并删除
	status, out = env.do(t, http.MethodDelete, "/api/plugins/"+strconvUint(localID), env.token, nil)
	if status != http.StatusOK {
		t.Fatalf("delete plugin failed: status=%d out=%v", status, out)
	}
	var runCount int64
	env.db.Model(&model.PluginRun{}).Where("plugin_id = ?", localID).Count(&runCount)
	if runCount != 0 {
		t.Fatalf("plugin runs should be deleted with plugin, got %d", runCount)
	}
	// 审计记录
	var audits int64
	env.db.Model(&model.AuditLog{}).Where("action IN ?", []string{"安装插件", "更新插件", "运行插件", "停用插件", "卸载插件"}).Count(&audits)
	if audits < 5 {
		t.Fatalf("expected plugin audit logs, got %d", audits)
	}
}

func TestPluginUIPageAPI(t *testing.T) {
	env := newRDPTestEnv(t)
	manifest := map[string]any{
		"id": "ui-api", "name": "界面 API 插件", "version": "1.0.0", "type": "local",
		"ui": map[string]any{"entry": "ui/index.html", "title": "界面 API 插件", "icon": "terminal"},
		"actions": []map[string]any{{
			"id": "hello", "name": "问候", "entry": "bin/hello.sh",
		}},
	}
	zipData := makeAPIPluginZip(t, manifest, map[string]string{
		"bin/hello.sh":  "#!/bin/sh\necho hi\n",
		"ui/index.html": "<!doctype html><html><body>my plugin page</body></html>",
	})
	status, out := env.uploadPlugin(t, env.token, "ui-api.zip", zipData)
	if status != http.StatusOK {
		t.Fatalf("upload plugin with ui failed: status=%d out=%v", status, out)
	}
	ui, _ := out["ui"].(map[string]any)
	if ui == nil || ui["entry"] != "ui/index.html" || ui["title"] != "界面 API 插件" {
		t.Fatalf("plugin view should expose ui metadata: %v", out["ui"])
	}
	id := uint(out["id"].(float64))
	status, out = env.do(t, http.MethodGet, "/api/plugins/"+strconvUint(id)+"/ui", env.token, nil)
	if status != http.StatusOK || !strings.Contains(out["html"].(string), "my plugin page") {
		t.Fatalf("get plugin ui failed: status=%d out=%v", status, out)
	}
	// 纯 JSON 清单不能声明 ui 页面
	raw := []byte(`{"id":"ui-json-api","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}],"ui":{"entry":"ui/index.html"}}`)
	status, _ = env.uploadPlugin(t, env.token, "plugin.json", raw)
	if status != http.StatusBadRequest {
		t.Fatalf("json plugin with ui should be rejected, got %d", status)
	}
	// ZIP 缺少 ui 入口文件应拒绝安装
	missing := makeAPIPluginZip(t, manifest, map[string]string{"bin/hello.sh": "#!/bin/sh\necho hi\n"})
	status, _ = env.uploadPlugin(t, env.token, "ui-api.zip", missing)
	if status != http.StatusBadRequest {
		t.Fatalf("zip plugin missing ui entry should be rejected, got %d", status)
	}
}
