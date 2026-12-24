package service

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"opsplatform/internal/model"
	"opsplatform/internal/security"
)

func pluginTestEnv(t *testing.T) (*PluginService, *gorm.DB, []byte) {
	t.Helper()
	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "_plugin?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Host{}, &model.HostGroup{}, &model.JumpRoute{}, &model.Plugin{}, &model.PluginRun{}); err != nil {
		t.Fatal(err)
	}
	key := sha256.Sum256([]byte("plugin-test-key"))
	svc := NewPluginService(db, NewHostDialer(db, key[:]), t.TempDir())
	return svc, db, key[:]
}

func makeTestPluginZip(t *testing.T, manifest any, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mBytes, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	w, err := zw.Create("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(mBytes); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPluginManifestValidation(t *testing.T) {
	m, err := ParsePluginManifest(`{"id":"demo-plugin","name":"演示","version":"1.0.0","type":"remote","actions":[{"id":"df","name":"查看磁盘","command":"df -h {{path}}","fields":[{"key":"path","default":"/","required":true}]}]}`)
	if err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	if m.Type != model.PluginTypeRemote || m.Icon != "puzzle" || m.Actions[0].TimeoutSeconds != 60 || m.Actions[0].Fields[0].Label != "path" {
		t.Fatalf("manifest defaults not normalized: %+v", m)
	}

	bad := []string{
		`{"id":"Bad_ID","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo hi"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"wasm","actions":[{"id":"a","name":"a","command":"echo"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo {{missing}}"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","fields":[{"key":"n","type":"select"}]}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","fields":[{"key":"n","type":"select","options":["a"],"default":"b"}]}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"local","actions":[{"id":"a","name":"a","entry":"../evil.sh"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","timeout_seconds":999}]}`,
		// 插件标准 v1：版本、类型、命名、字段集合与参数配置约束
		`{"id":"ok-id","name":"x","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","actions":[{"id":"a","name":"a","command":"echo"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","extra":true,"actions":[{"id":"a","name":"a","command":"echo"}]}`,
		`{"ID":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","unknown":1}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"ID":"a","name":"a","command":"echo"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo {{Path}}","fields":[{"key":"path","default":"/"}]}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","fields":[{"key":"Path"}]}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","fields":[{"key":"path","unknown":1}]}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","fields":[{"Key":"path"}]}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","fields":[{"key":"path","options":["/"]}]}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo","entry":"bin/a.sh"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"local","actions":[{"id":"a","name":"a","entry":"bin/a.sh","command":"echo"}]}`,
		`{"id":"ok-id","name":"x","version":"1.0.0","type":"local","actions":[{"id":"a","name":"a","entry":"plugin.json"}]}`,
	}
	for i, raw := range bad {
		if _, err := ParsePluginManifest(raw); err == nil {
			t.Errorf("bad manifest #%d should be rejected", i)
		}
	}
}

func TestPluginExamplesConformStandard(t *testing.T) {
	files := []string{
		"../../examples/plugins/disk-check.json",
		"../../examples/plugins/local-demo/plugin.json",
		"../../examples/plugins/esxi-manager/plugin.json",
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read example %s: %v", file, err)
		}
		m, err := ParsePluginManifest(string(raw))
		if err != nil {
			t.Fatalf("example %s does not conform to plugin standard: %v", file, err)
		}
		if m.Version == "" || m.Type == "" {
			t.Fatalf("example %s missing standard fields: %+v", file, m)
		}
	}
	// SemVer 预发布版本与常规小写参数键应被接受
	m, err := ParsePluginManifest(`{"id":"semver-demo","name":"SemVer 演示","version":"1.2.0-beta.1+build.7","type":"remote","actions":[{"id":"echo","name":"输出","command":"echo {{a_b}}","fields":[{"key":"a_b","type":"text","default":"x"}]}]}`)
	if err != nil || m.Version != "1.2.0-beta.1+build.7" {
		t.Fatalf("valid semver/field manifest rejected: %v", err)
	}
}

func TestPluginUISpec(t *testing.T) {
	raw := `{"id":"ui-demo","name":"界面演示","version":"1.0.0","type":"remote","actions":[{"id":"run","name":"运行","command":"echo hi"}],"ui":{"entry":"./ui/index.html"}}`
	m, err := ParsePluginManifest(raw)
	if err != nil {
		t.Fatalf("valid ui manifest rejected: %v", err)
	}
	if m.UI == nil || m.UI.Entry != "ui/index.html" || m.UI.Title != "界面演示" || m.UI.Icon != "puzzle" {
		t.Fatalf("ui defaults not normalized: %+v", m.UI)
	}
	bad := []string{
		`{"id":"ui-bad","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}],"ui":{"entry":"ui/index.html","unknown":1}}`,
		`{"id":"ui-bad","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}],"ui":{"entry":"../x.html"}}`,
		`{"id":"ui-bad","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}],"ui":{"entry":"ui/index.js"}}`,
		`{"id":"ui-bad","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}],"ui":{}}`,
	}
	for _, item := range bad {
		if _, err := ParsePluginManifest(item); err == nil {
			t.Errorf("invalid ui manifest should be rejected: %s", item)
		}
	}
	jsonManifest := `{"id":"ui-json","name":"x","version":"1.0.0","type":"remote","actions":[{"id":"a","name":"a","command":"echo"}],"ui":{"entry":"ui/index.html"}}`
	if _, _, err := ParsePluginPackage("plugin.json", []byte(jsonManifest)); err == nil {
		t.Fatal("json-only plugin with ui entry should be rejected")
	}

	svc, _, _ := pluginTestEnv(t)
	manifest := map[string]any{
		"id": "ui-local", "name": "界面本地插件", "version": "1.0.0", "type": "local",
		"ui": map[string]any{"entry": "ui/index.html", "title": "界面本地插件", "icon": "terminal"},
		"actions": []map[string]any{{
			"id": "hello", "name": "问候", "entry": "bin/hello.sh",
		}},
	}
	zipData := makeTestPluginZip(t, manifest, map[string]string{
		"bin/hello.sh":  "#!/bin/sh\necho hi\n",
		"ui/index.html": "<!doctype html><html><body>plugin ui</body></html>",
	})
	p, _, err := svc.InstallFromData("ui-local.zip", zipData)
	if err != nil {
		t.Fatalf("install plugin with ui: %v", err)
	}
	html, err := svc.ReadUIHTML(p)
	if err != nil || !strings.Contains(html, "plugin ui") {
		t.Fatalf("ReadUIHTML failed: %v html=%q", err, html)
	}
	missing := makeTestPluginZip(t, manifest, map[string]string{"bin/hello.sh": "#!/bin/sh\necho hi\n"})
	if _, _, err := svc.InstallFromData("ui-local.zip", missing); err == nil {
		t.Fatal("zip with missing ui entry should be rejected")
	}
	if _, err := svc.ReadUIHTML(&model.Plugin{Key: "ui-local", ManifestJSON: `{"id":"ui-local","name":"x","version":"1.0.0","type":"local","actions":[{"id":"a","name":"a","entry":"bin/a.sh"}]}`}); err == nil {
		t.Fatal("plugin without ui should fail ReadUIHTML")
	}
}

func TestPluginLocalInstallRunUninstall(t *testing.T) {
	svc, db, _ := pluginTestEnv(t)
	manifest := map[string]any{
		"id":          "local-demo",
		"name":        "本地演示插件",
		"version":     "1.0.0",
		"description": "测试本地脚本",
		"type":        "local",
		"actions": []map[string]any{{
			"id":              "hello",
			"name":            "打招呼",
			"entry":           "bin/hello.sh",
			"args":            []string{"{{name}}"},
			"timeout_seconds": 10,
			"fields":          []map[string]any{{"key": "name", "label": "名称", "default": "world"}},
		}},
	}
	script := "#!/bin/sh\necho \"hello $1\"\necho \"stdin=$(cat)\"\necho \"env=$PLUGIN_ID/$PLUGIN_PARAM_NAME\"\n"
	zipData := makeTestPluginZip(t, manifest, map[string]string{"bin/hello.sh": script})
	p, created, err := svc.InstallFromData("local-demo.zip", zipData)
	if err != nil {
		t.Fatalf("install local plugin: %v", err)
	}
	if !created || p.Key != "local-demo" || p.Type != model.PluginTypeLocal || !p.Enabled {
		t.Fatalf("unexpected plugin: created=%v p=%+v", created, p)
	}
	st, err := os.Stat(filepath.Join(svc.Dir(), "local-demo", "bin", "hello.sh"))
	if err != nil || st.Mode()&0o111 == 0 {
		t.Fatalf("entry script not executable: err=%v mode=%v", err, st)
	}

	// 非管理员不可运行本地插件
	if _, _, err := svc.Run(p, "hello", map[string]string{"name": "ops"}, nil, "op", model.RoleOperator); err == nil {
		t.Fatal("operator should not run local plugin")
	}
	run, results, err := svc.Run(p, "hello", map[string]string{"name": "OpsDeck"}, nil, "admin", model.RoleAdmin)
	if err != nil {
		t.Fatalf("run local plugin: %v", err)
	}
	if run.Status != model.ExecSuccess || run.HostCount != 1 || run.SuccessCount != 1 || len(results) != 1 {
		t.Fatalf("unexpected local run: run=%+v results=%+v", run, results)
	}
	out := results[0].Output
	if !strings.Contains(out, "hello OpsDeck") || !strings.Contains(out, `"name":"OpsDeck"`) || !strings.Contains(out, "env=local-demo/OpsDeck") {
		t.Fatalf("unexpected local output: %q", out)
	}
	var stored model.PluginRun
	if err := db.First(&stored, run.ID).Error; err != nil || stored.PluginKey != "local-demo" {
		t.Fatalf("plugin run not saved: %v %+v", err, stored)
	}

	// 未知参数被拒绝
	if _, _, err := svc.Run(p, "hello", map[string]string{"name": "x", "extra": "1"}, nil, "admin", model.RoleAdmin); err == nil {
		t.Fatal("unknown param should be rejected")
	}

	// 同 id 重新上传视为升级，保留停用状态
	if err := db.Model(&model.Plugin{}).Where("id = ?", p.ID).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(p, p.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Run(p, "hello", nil, nil, "admin", model.RoleAdmin); err == nil {
		t.Fatal("disabled plugin should not run")
	}
	manifest["version"] = "1.0.1"
	zipData2 := makeTestPluginZip(t, manifest, map[string]string{"bin/hello.sh": script})
	p2, created2, err := svc.InstallFromData("local-demo.zip", zipData2)
	if err != nil {
		t.Fatalf("upgrade plugin: %v", err)
	}
	if created2 || p2.ID != p.ID || p2.Version != "1.0.1" || p2.Enabled {
		t.Fatalf("upgrade should keep id and disabled state: created=%v p=%+v", created2, p2)
	}

	// 卸载会删除目录、记录与运行历史
	if err := svc.Uninstall(p2); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := os.Stat(filepath.Join(svc.Dir(), "local-demo")); !os.IsNotExist(err) {
		t.Fatalf("plugin dir should be removed, err=%v", err)
	}
	var plugins, runs int64
	db.Model(&model.Plugin{}).Count(&plugins)
	db.Model(&model.PluginRun{}).Count(&runs)
	if plugins != 0 || runs != 0 {
		t.Fatalf("uninstall should remove plugin and runs, plugins=%d runs=%d", plugins, runs)
	}
}

func TestPluginPackageRejectsZipSlipAndMissingEntry(t *testing.T) {
	svc, _, _ := pluginTestEnv(t)
	// 包含 ../ 路径的 zip
	slip := makeTestPluginZip(t, map[string]any{
		"id": "slip-test", "name": "x", "version": "1.0.0", "type": "remote", "actions": []map[string]any{{"id": "a", "name": "a", "command": "echo hi"}},
	}, map[string]string{"../evil.txt": "bad"})
	if _, _, err := svc.InstallFromData("slip.zip", slip); err == nil {
		t.Fatal("zip slip path should be rejected")
	}
	// 本地插件缺少入口
	missing := makeTestPluginZip(t, map[string]any{
		"id": "missing-entry", "name": "x", "version": "1.0.0", "type": "local",
		"actions": []map[string]any{{"id": "a", "name": "a", "entry": "bin/nope.sh"}},
	}, map[string]string{"other.txt": "x"})
	if _, _, err := svc.InstallFromData("missing.zip", missing); err == nil {
		t.Fatal("local plugin missing entry should be rejected")
	}
	// 纯 JSON 不支持本地类型
	raw, _ := json.Marshal(map[string]any{
		"id": "json-local", "name": "x", "version": "1.0.0", "type": "local",
		"actions": []map[string]any{{"id": "a", "name": "a", "entry": "bin/x.sh"}},
	})
	if _, _, err := svc.InstallFromData("plugin.json", raw); err == nil {
		t.Fatal("json-only local plugin should be rejected")
	}
}

func TestPluginRemoteRunAndQuoting(t *testing.T) {
	svc, db, key := pluginTestEnv(t)
	srv := startTestSSH(t, "target", "root", "secret")
	enc, err := security.Encrypt(key, "secret")
	if err != nil {
		t.Fatal(err)
	}
	h := model.Host{Name: "host-1", IP: "127.0.0.1", Port: srv.port, Username: "root", AuthType: model.AuthPassword, Password: enc}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	rdpHost := model.Host{Name: "win-rdp", IP: "127.0.0.1", Port: 3389, Username: "Administrator", Protocol: model.ProtocolRDP, AuthType: model.AuthPassword, Password: enc}
	if err := db.Create(&rdpHost).Error; err != nil {
		t.Fatal(err)
	}
	rawManifest := `{
	  "id": "remote-demo",
	  "name": "远程演示插件",
	  "version": "1.0.0",
	  "type": "remote",
	  "icon": "activity",
	  "actions": [
	    {"id": "echo", "name": "回显参数", "command": "echo {{msg}} {{mode}}",
	     "fields": [
	       {"key": "msg", "label": "消息", "required": true},
	       {"key": "mode", "label": "模式", "type": "select", "options": ["fast", "slow"], "default": "fast"}
	     ]}
	  ]
	}`
	p, created, err := svc.InstallFromData("plugin.json", []byte(rawManifest))
	if err != nil || !created {
		t.Fatalf("install remote plugin: created=%v err=%v", created, err)
	}

	// 必填缺失
	if _, _, err := svc.Run(p, "echo", map[string]string{}, []uint{h.ID}, "admin", model.RoleAdmin); err == nil {
		t.Fatal("missing required field should be rejected")
	}
	// 下拉值非法
	if _, _, err := svc.Run(p, "echo", map[string]string{"msg": "hi", "mode": "bad"}, []uint{h.ID}, "admin", model.RoleAdmin); err == nil {
		t.Fatal("invalid select value should be rejected")
	}
	// RDP 主机不可作为远程插件目标
	if _, _, err := svc.Run(p, "echo", map[string]string{"msg": "hi"}, []uint{rdpHost.ID}, "admin", model.RoleAdmin); err == nil {
		t.Fatal("RDP host should be rejected for remote plugin")
	}

	msg := "hello world'; rm -rf /"
	run, results, err := svc.Run(p, "echo", map[string]string{"msg": msg}, []uint{h.ID}, "op", model.RoleOperator)
	if err != nil {
		t.Fatalf("run remote plugin: %v", err)
	}
	if run.Status != model.ExecSuccess || len(results) != 1 || results[0].HostID != h.ID || results[0].Status != model.ExecSuccess {
		t.Fatalf("unexpected remote run: run=%+v results=%+v", run, results)
	}
	if !strings.Contains(results[0].Output, `cmd=echo 'hello world'\''; rm -rf /' 'fast'`) {
		t.Fatalf("command parameters not shell-quoted properly: %q", results[0].Output)
	}
	if got := ParsePluginRunParams(run); got["msg"] != msg || got["mode"] != "fast" {
		t.Fatalf("parsed run params wrong: %+v", got)
	}
	if parsed := ParsePluginRunResults(run); len(parsed) != 1 || parsed[0].HostID != h.ID {
		t.Fatalf("parsed run results wrong: %+v", parsed)
	}
}
