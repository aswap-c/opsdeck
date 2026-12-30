package service

import (
	"strings"
	"testing"

	"opsplatform/internal/model"
)

func TestNormalizeScriptInterpreter(t *testing.T) {
	good := map[string]string{
		"":         model.ScriptInterpreterAuto,
		"auto":     model.ScriptInterpreterAuto,
		"BASH":     model.ScriptInterpreterBash,
		" sh ":     model.ScriptInterpreterSh,
		"python3":  model.ScriptInterpreterPython,
		"python":   model.ScriptInterpreterPython,
		" Python3": model.ScriptInterpreterPython,
	}
	for in, want := range good {
		got, err := NormalizeScriptInterpreter(in)
		if err != nil || got != want {
			t.Errorf("NormalizeScriptInterpreter(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"ruby", "node", "/bin/bash"} {
		if _, err := NormalizeScriptInterpreter(in); err == nil {
			t.Errorf("NormalizeScriptInterpreter(%q) should fail", in)
		}
	}
}

func TestFillScript(t *testing.T) {
	steps, err := EncodeScriptSteps([]model.ScriptStep{{Name: "步骤 1", Content: "echo hi"}})
	if err != nil {
		t.Fatalf("EncodeScriptSteps: %v", err)
	}
	s := &model.Script{Name: "hello", StepsJSON: steps}
	FillScript(s)
	if s.Interpreter != model.ScriptInterpreterAuto {
		t.Errorf("default interpreter = %q", s.Interpreter)
	}
	if s.StepCount != 1 || len(s.Steps) != 1 || s.Steps[0].Content != "echo hi" {
		t.Errorf("filled steps = %+v", s.Steps)
	}
	bad := &model.Script{StepsJSON: "not-json"}
	FillScript(bad)
	if len(bad.Steps) != 0 || bad.StepCount != 0 {
		t.Errorf("invalid steps should parse to empty: %+v", bad.Steps)
	}
}

func TestScriptHasShebang(t *testing.T) {
	if !scriptHasShebang("#!/bin/bash\necho hi") {
		t.Error("expected bash shebang to be detected")
	}
	if !scriptHasShebang("#!/usr/bin/env python3") {
		t.Error("expected env shebang to be detected")
	}
	if scriptHasShebang("echo shell #! not a shebang") {
		t.Error("shebang only counts on the first line")
	}
	if scriptHasShebang(" #!/bin/bash\n") {
		t.Error("leading space means it is not a valid shebang")
	}
}

func TestScriptStepFileName(t *testing.T) {
	if got := scriptStepFileName(5, 0, model.ScriptInterpreterBash); got != "opsdeck-run-5-step-1.sh" {
		t.Errorf("bash filename = %q", got)
	}
	if got := scriptStepFileName(5, 2, model.ScriptInterpreterPython); got != "opsdeck-run-5-step-3.py" {
		t.Errorf("python filename = %q", got)
	}
	if got := scriptStepFileName(7, 1, model.ScriptInterpreterAuto); got != "opsdeck-run-7-step-2.sh" {
		t.Errorf("auto filename = %q", got)
	}
}

func TestBuildScriptStepCommand(t *testing.T) {
	workdir := "/home/u/opsdeck-scripts/3"
	file := workdir + "/opsdeck-run-5-step-1.sh"
	wdQ := shellQuote(workdir)
	fileQ := shellQuote(file)

	bash := buildScriptStepCommand(model.ScriptInterpreterBash, file, workdir, "echo hi")
	if bash != "cd "+wdQ+" && bash "+fileQ {
		t.Errorf("bash command = %q", bash)
	}
	sh := buildScriptStepCommand(model.ScriptInterpreterSh, file, workdir, "echo hi")
	if sh != "cd "+wdQ+" && sh "+fileQ {
		t.Errorf("sh command = %q", sh)
	}
	py := buildScriptStepCommand(model.ScriptInterpreterPython, file, workdir, "print('hi')")
	if py != "cd "+wdQ+" && python3 "+fileQ {
		t.Errorf("python command = %q", py)
	}
	autoNoShebang := buildScriptStepCommand(model.ScriptInterpreterAuto, file, workdir, "echo hi")
	if autoNoShebang != "cd "+wdQ+" && bash "+fileQ {
		t.Errorf("auto without shebang = %q", autoNoShebang)
	}
	autoShebang := buildScriptStepCommand(model.ScriptInterpreterAuto, file, workdir, "#!/usr/bin/env python3\nprint('hi')\n")
	if autoShebang != "chmod 700 "+fileQ+" && cd "+wdQ+" && "+fileQ {
		t.Errorf("auto with shebang = %q", autoShebang)
	}
	if !strings.Contains(autoShebang, "chmod 700") {
		t.Errorf("auto with shebang must be executable")
	}
}

func TestResolveScriptWorkDir(t *testing.T) {
	home := "/home/deploy"
	if got := resolveScriptWorkDir(home, 6, ""); got != "/home/deploy/opsdeck-scripts/6" {
		t.Errorf("default = %q", got)
	}
	if got := resolveScriptWorkDir(home, 6, "/opt/app"); got != "/opt/app" {
		t.Errorf("absolute = %q", got)
	}
	if got := resolveScriptWorkDir(home, 6, "~/apps/app"); got != "/home/deploy/apps/app" {
		t.Errorf("home = %q", got)
	}
	if got := resolveScriptWorkDir(home, 6, "apps/app"); got != "/home/deploy/apps/app" {
		t.Errorf("relative = %q", got)
	}
	if got := resolveScriptWorkDir(home, 6, "~"); got != home {
		t.Errorf("tilde = %q", got)
	}
}

func TestTruncateScriptOutput(t *testing.T) {
	short := strings.Repeat("a", 10)
	if got := truncateScriptOutput(short, 20); got != short {
		t.Errorf("short output should be unchanged")
	}
	long := strings.Repeat("字", 30)
	got := truncateScriptOutput(long, 20)
	if !strings.HasPrefix(got, strings.Repeat("字", 20)) || !strings.Contains(got, "输出已截断") {
		t.Errorf("truncated output = %q", got)
	}
}
