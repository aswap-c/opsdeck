package service

import (
	"strings"
	"testing"

	"opsplatform/internal/model"
)

func composeFiles(names ...string) []model.DeployTemplateFile {
	out := make([]model.DeployTemplateFile, 0, len(names))
	for _, n := range names {
		out = append(out, model.DeployTemplateFile{Name: n, Content: []byte("content-of-" + n)})
	}
	return out
}

func composeSteps(t *testing.T, tpl *model.DeployTemplate, files []model.DeployTemplateFile) *deployRuntime {
	t.Helper()
	rt, err := buildDeployRuntime(tpl, files)
	if err != nil {
		t.Fatalf("buildDeployRuntime: %v", err)
	}
	return rt
}

func TestComposeDefaultUp(t *testing.T) {
	tpl := &model.DeployTemplate{ID: 7, Type: model.DeployTypeCompose}
	rt := composeSteps(t, tpl, composeFiles("docker-compose.yml", ".env"))
	if len(rt.Steps) != 1 {
		t.Fatalf("want 1 step, got %d", len(rt.Steps))
	}
	cmd := rt.Steps[0].Command
	for _, want := range []string{"docker compose version", "docker-compose", "-f 'docker-compose.yml'", "-p 'opsdeck-7'", "up -d"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("command missing %q:\n%s", want, cmd)
		}
	}
	if strings.Contains(cmd, "then docker compose -f") {
		t.Errorf("unexpected bare compose call: %s", cmd)
	}
	if len(rt.ExtraFiles) != 0 || len(rt.PrepMounts) != 0 {
		t.Errorf("no mounts should produce no extra files/preps")
	}
}

func TestComposePullUpWithProjectAndExtra(t *testing.T) {
	tpl := &model.DeployTemplate{
		ID:               3,
		Type:             model.DeployTypeCompose,
		ComposeAction:    model.ComposeActionPullUp,
		ComposeProject:   "my-app_1",
		ComposeFile:      "stack.yaml",
		ComposeExtraArgs: "  --remove-orphans   --wait  ",
	}
	rt := composeSteps(t, tpl, composeFiles("stack.yaml", "override.yml"))
	cmd := rt.Steps[0].Command
	want := "compose --project-directory . -f 'stack.yaml' -p 'my-app_1' pull && compose --project-directory . -f 'stack.yaml' -p 'my-app_1' up -d --remove-orphans --wait"
	if !strings.Contains(cmd, want) {
		t.Errorf("missing %q in:\n%s", want, cmd)
	}
	if !strings.Contains(rt.Steps[0].Name, "拉取镜像并启动") {
		t.Errorf("step name = %q", rt.Steps[0].Name)
	}
}

func TestComposeActions(t *testing.T) {
	cases := []struct{ action, want string }{
		{model.ComposeActionUpBuild, "up -d --build"},
		{model.ComposeActionUpForce, "up -d --force-recreate"},
		{model.ComposeActionRestart, "restart"},
		{model.ComposeActionDown, "down"},
		{"unknown-action", "up -d"},
	}
	for _, c := range cases {
		tpl := &model.DeployTemplate{ID: 1, Type: model.DeployTypeCompose, ComposeAction: c.action}
		rt := composeSteps(t, tpl, composeFiles("compose.yml"))
		want := "compose --project-directory . -f 'compose.yml' -p 'opsdeck-1' " + c.want
		if !strings.Contains(rt.Steps[0].Command, want) {
			t.Errorf("%s: missing %q in:\n%s", c.action, want, rt.Steps[0].Command)
		}
	}
}

func TestComposeFileDetection(t *testing.T) {
	tpl := &model.DeployTemplate{ID: 1, Type: model.DeployTypeCompose}
	if _, err := buildDeployRuntime(tpl, composeFiles("a.yml", "b.yaml")); err == nil || !strings.Contains(err.Error(), "多个 YAML") {
		t.Errorf("expected multiple yaml error, got %v", err)
	}

	tpl.ComposeFile = "b.yaml"
	rt := composeSteps(t, tpl, composeFiles("a.yml", "b.yaml"))
	if !strings.Contains(rt.Steps[0].Command, "-f 'b.yaml'") {
		t.Errorf("specified file not used: %s", rt.Steps[0].Command)
	}

	tpl.ComposeFile = "missing.yml"
	if _, err := buildDeployRuntime(tpl, composeFiles("a.yml")); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Errorf("expected missing file error, got %v", err)
	}

	rt = composeSteps(t, &model.DeployTemplate{ID: 1, Type: model.DeployTypeCompose}, composeFiles("notes.yml", "docker-compose.yml"))
	if !strings.Contains(rt.Steps[0].Command, "-f 'docker-compose.yml'") {
		t.Errorf("preferred file not used: %s", rt.Steps[0].Command)
	}

	if _, err := buildDeployRuntime(&model.DeployTemplate{ID: 1, Type: model.DeployTypeCompose}, composeFiles(".env")); err == nil {
		t.Error("expected error for no yaml")
	}
}

func TestFillDeployTemplateComposeDefaults(t *testing.T) {
	tpl := &model.DeployTemplate{ID: 5, Type: model.DeployTypeCompose}
	FillDeployTemplate(tpl)
	if tpl.ComposeAction != model.ComposeActionUp {
		t.Errorf("action = %q", tpl.ComposeAction)
	}
	if got := ComposeProjectName(tpl); got != "opsdeck-5" {
		t.Errorf("project = %q", got)
	}
	if got := ComposeProjectName(&model.DeployTemplate{ID: 5, ComposeProject: "custom"}); got != "custom" {
		t.Errorf("custom project = %q", got)
	}
	if len(tpl.ComposeMounts) != 0 {
		t.Errorf("mounts should default to empty, got %v", tpl.ComposeMounts)
	}
}

func TestComposeMountsRuntime(t *testing.T) {
	mounts := []model.ComposeMount{
		{Kind: model.ComposeMountDir, Service: "web", HostPath: "/data/nginx/html", ContainerPath: "/usr/share/nginx/html", ReadOnly: false},
		{Kind: model.ComposeMountFile, Service: "web", HostPath: "./conf/nginx.conf", ContainerPath: "/etc/nginx/nginx.conf", ReadOnly: true, SourceFile: "nginx.conf"},
		{Kind: model.ComposeMountDir, Service: "api", HostPath: "./data", ContainerPath: "/app/data", ReadOnly: true},
	}
	tpl := &model.DeployTemplate{ID: 9, Type: model.DeployTypeCompose, ComposeMounts: mounts}
	rt := composeSteps(t, tpl, composeFiles("docker-compose.yml", "nginx.conf", ".env"))

	if len(rt.ExtraFiles) != 1 || rt.ExtraFiles[0].Name != ComposeOverrideFileName {
		t.Fatalf("expected generated override file, got %+v", rt.ExtraFiles)
	}
	override := string(rt.ExtraFiles[0].Content)
	for _, want := range []string{
		"services:",
		"  web:",
		"  api:",
		`- "/data/nginx/html:/usr/share/nginx/html"`,
		`- "./conf/nginx.conf:/etc/nginx/nginx.conf:ro"`,
		`- "./data:/app/data:ro"`,
	} {
		if !strings.Contains(override, want) {
			t.Errorf("override missing %q:\n%s", want, override)
		}
	}
	if len(rt.PrepMounts) != 3 {
		t.Fatalf("want 3 prep mounts, got %d", len(rt.PrepMounts))
	}
	cmd := rt.Steps[0].Command
	wantCmd := "compose --project-directory . -f 'docker-compose.yml' -f '" + ComposeOverrideFileName + "' -p 'opsdeck-9' up -d"
	if !strings.Contains(cmd, wantCmd) {
		t.Errorf("command missing %q:\n%s", wantCmd, cmd)
	}
}

func TestComposeMountsPullUpUsesOverrideOnBothCalls(t *testing.T) {
	tpl := &model.DeployTemplate{
		ID: 2, Type: model.DeployTypeCompose, ComposeAction: model.ComposeActionPullUp,
		ComposeMounts: []model.ComposeMount{{Kind: model.ComposeMountDir, Service: "web", HostPath: "/data", ContainerPath: "/data"}},
	}
	rt := composeSteps(t, tpl, composeFiles("docker-compose.yml"))
	want := "compose --project-directory . -f 'docker-compose.yml' -f '" + ComposeOverrideFileName + "' -p 'opsdeck-2' pull && " +
		"compose --project-directory . -f 'docker-compose.yml' -f '" + ComposeOverrideFileName + "' -p 'opsdeck-2' up -d"
	if !strings.Contains(rt.Steps[0].Command, want) {
		t.Errorf("command missing %q:\n%s", want, rt.Steps[0].Command)
	}
}

func TestComposeMountFileMissing(t *testing.T) {
	tpl := &model.DeployTemplate{
		ID: 1, Type: model.DeployTypeCompose,
		ComposeMounts: []model.ComposeMount{{Kind: model.ComposeMountFile, Service: "web", HostPath: "/etc/app.conf", ContainerPath: "/app/app.conf", SourceFile: "app.conf"}},
	}
	_, err := buildDeployRuntime(tpl, composeFiles("docker-compose.yml"))
	if err == nil || !strings.Contains(err.Error(), "挂载配置引用的模板文件") {
		t.Fatalf("expected missing mount source error, got %v", err)
	}
}

func TestComposeOverrideReservedName(t *testing.T) {
	tpl := &model.DeployTemplate{ID: 1, Type: model.DeployTypeCompose}
	_, err := buildDeployRuntime(tpl, composeFiles("docker-compose.yml", ComposeOverrideFileName))
	if err == nil || !strings.Contains(err.Error(), "系统保留名") {
		t.Fatalf("expected reserved-name error, got %v", err)
	}
}

func TestResolveComposeMountTarget(t *testing.T) {
	workdir := "/home/deploy/opsdeck-deploy/3"
	if got := resolveComposeMountTarget(workdir, "/etc/nginx/conf.d/app.conf"); got != "/etc/nginx/conf.d/app.conf" {
		t.Errorf("absolute target = %q", got)
	}
	if got := resolveComposeMountTarget(workdir, "./conf/nginx.conf"); got != workdir+"/conf/nginx.conf" {
		t.Errorf("relative target = %q", got)
	}
	if got := resolveComposeMountTarget(workdir, "./data"); got != workdir+"/data" {
		t.Errorf("relative dir target = %q", got)
	}
}

func TestComposeMountFileWithoutSource(t *testing.T) {
	mounts := []model.ComposeMount{
		{Kind: model.ComposeMountFile, Service: "web", HostPath: "./conf/nginx.conf", ContainerPath: "/etc/nginx/nginx.conf", ReadOnly: true},
	}
	tpl := &model.DeployTemplate{ID: 3, Type: model.DeployTypeCompose, ComposeMounts: mounts}
	rt := composeSteps(t, tpl, composeFiles("docker-compose.yml"))
	if len(rt.PrepMounts) != 1 {
		t.Fatalf("want 1 prep mount, got %d", len(rt.PrepMounts))
	}
	if rt.PrepMounts[0].SourceFile != "" {
		t.Errorf("source file = %q, want empty", rt.PrepMounts[0].SourceFile)
	}
	if len(rt.ExtraFiles) != 1 || rt.ExtraFiles[0].Name != ComposeOverrideFileName {
		t.Fatalf("expected generated override file, got %+v", rt.ExtraFiles)
	}
	if !strings.Contains(string(rt.ExtraFiles[0].Content), `- "./conf/nginx.conf:/etc/nginx/nginx.conf:ro"`) {
		t.Errorf("override missing external file mount:\n%s", rt.ExtraFiles[0].Content)
	}
}

func TestComposeFileDetectionNested(t *testing.T) {
	tpl := &model.DeployTemplate{ID: 1, Type: model.DeployTypeCompose, ComposeFile: "app/stack.yml"}
	rt := composeSteps(t, tpl, composeFiles("app/stack.yml", "app/other.yml"))
	if !strings.Contains(rt.Steps[0].Command, "-f 'app/stack.yml'") {
		t.Errorf("nested specified file not used: %s", rt.Steps[0].Command)
	}

	rt = composeSteps(t, &model.DeployTemplate{ID: 1, Type: model.DeployTypeCompose}, composeFiles("app/only.yml", ".env"))
	if !strings.Contains(rt.Steps[0].Command, "-f 'app/only.yml'") {
		t.Errorf("nested single yaml not used: %s", rt.Steps[0].Command)
	}
}

func TestResolveDeployWorkDir(t *testing.T) {
	home := "/home/deploy"
	if got := resolveDeployWorkDir(home, 6, ""); got != "/home/deploy/opsdeck-deploy/6" {
		t.Errorf("default = %q", got)
	}
	if got := resolveDeployWorkDir(home, 6, "/opt/app"); got != "/opt/app" {
		t.Errorf("absolute = %q", got)
	}
	if got := resolveDeployWorkDir(home, 6, "~/apps/app"); got != "/home/deploy/apps/app" {
		t.Errorf("home = %q", got)
	}
	if got := resolveDeployWorkDir(home, 6, "apps/app"); got != "/home/deploy/apps/app" {
		t.Errorf("relative = %q", got)
	}
	if got := resolveDeployWorkDir(home, 6, "~"); got != home {
		t.Errorf("tilde = %q", got)
	}
}
