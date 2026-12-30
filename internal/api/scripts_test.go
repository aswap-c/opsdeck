package api

import (
	"strings"
	"testing"

	"opsplatform/internal/model"
)

func TestNormalizeScriptWorkDir(t *testing.T) {
	good := map[string]string{
		"":                 "",
		"/opt/app/":        "/opt/app",
		"~/apps/app":       "~/apps/app",
		"~/apps//app/../x": "~/apps/x",
		"apps/app":         "apps/app",
		"~":                "~",
	}
	for in, want := range good {
		got, err := normalizeScriptWorkDir(in)
		if err != nil || got != want {
			t.Errorf("normalizeScriptWorkDir(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"/", "..", "a/../../b", "~/../x", "a\\b", "a\nb"}
	for _, in := range bad {
		if got, err := normalizeScriptWorkDir(in); err == nil {
			t.Errorf("normalizeScriptWorkDir(%q) = %q, want error", in, got)
		}
	}
}

func TestNormalizeScriptSteps(t *testing.T) {
	steps, err := normalizeScriptSteps([]scriptStepReq{{Content: "echo hi"}})
	if err != nil {
		t.Fatalf("normalizeScriptSteps: %v", err)
	}
	if len(steps) != 1 || steps[0].Name != "步骤 1" || steps[0].Content != "echo hi" {
		t.Errorf("single step = %+v", steps)
	}

	steps, err = normalizeScriptSteps([]scriptStepReq{
		{Name: "准备", Content: "mkdir -p /tmp/x"},
		{Content: "\nset -e\npwd\n"},
	})
	if err != nil {
		t.Fatalf("normalizeScriptSteps: %v", err)
	}
	if len(steps) != 2 || steps[0].Name != "准备" || steps[1].Name != "步骤 2" {
		t.Errorf("multi steps = %+v", steps)
	}
	if steps[1].Content != "\nset -e\npwd\n" {
		t.Errorf("content should be preserved as-is, got %q", steps[1].Content)
	}

	if _, err := normalizeScriptSteps(nil); err == nil {
		t.Error("empty steps should fail")
	}
	if _, err := normalizeScriptSteps([]scriptStepReq{{Content: "   "}}); err == nil {
		t.Error("blank content should fail")
	}
	many := make([]scriptStepReq, 51)
	for i := range many {
		many[i] = scriptStepReq{Content: "true"}
	}
	if _, err := normalizeScriptSteps(many); err == nil || !strings.Contains(err.Error(), "50") {
		t.Errorf("too many steps error = %v", err)
	}
}

func TestValidateScriptReq(t *testing.T) {
	ok := []struct {
		in   string
		want string
	}{
		{"", model.ScriptInterpreterAuto},
		{"auto", model.ScriptInterpreterAuto},
		{"bash", model.ScriptInterpreterBash},
		{"sh", model.ScriptInterpreterSh},
		{"python3", model.ScriptInterpreterPython},
		{"python", model.ScriptInterpreterPython},
		{" Python3 ", model.ScriptInterpreterPython},
	}
	for _, tc := range ok {
		script, _, err := validateScriptReq(&scriptReq{
			Name:        "test",
			Interpreter: tc.in,
			Steps:       []scriptStepReq{{Content: "echo hi"}},
		})
		if err != nil {
			t.Errorf("interpreter %q: %v", tc.in, err)
			continue
		}
		if script.Interpreter != tc.want {
			t.Errorf("interpreter %q normalized to %q, want %q", tc.in, script.Interpreter, tc.want)
		}
		if script.StepsJSON == "" {
			t.Errorf("interpreter %q: StepsJSON should be populated", tc.in)
		}
	}

	base := scriptReq{Name: "x", Steps: []scriptStepReq{{Content: "echo hi"}}}
	cases := []struct {
		name string
		mod  func(*scriptReq)
		want string
	}{
		{"empty name", func(r *scriptReq) { r.Name = "  " }, "脚本名称不能为空"},
		{"bad interpreter", func(r *scriptReq) { r.Interpreter = "ruby" }, "解释器仅支持"},
		{"bad workdir", func(r *scriptReq) { r.WorkDir = "../etc" }, "相对执行目录"},
		{"empty step", func(r *scriptReq) { r.Steps = nil }, "至少填写"},
		{"description too long", func(r *scriptReq) { r.Description = strings.Repeat("x", 256) }, "脚本说明过长"},
	}
	for _, tc := range cases {
		req := base
		tc.mod(&req)
		if _, _, err := validateScriptReq(&req); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want contains %q", tc.name, err, tc.want)
		}
	}
}
