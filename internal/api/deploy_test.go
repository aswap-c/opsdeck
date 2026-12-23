package api

import (
	"testing"

	"opsplatform/internal/model"
)

func TestNormalizeDeployFilePath(t *testing.T) {
	good := map[string]string{
		"nginx.conf":              "nginx.conf",
		"./conf/nginx.conf":       "conf/nginx.conf",
		"conf//sub/../nginx.conf": "conf/nginx.conf",
		`dir\file.conf`:           "dir/file.conf",
	}
	for in, want := range good {
		got, err := normalizeDeployFilePath(in)
		if err != nil || got != want {
			t.Errorf("normalizeDeployFilePath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"", "/etc/passwd", "../x", "a/../../b", "a\r\nb"}
	for _, in := range bad {
		if got, err := normalizeDeployFilePath(in); err == nil {
			t.Errorf("normalizeDeployFilePath(%q) = %q, want error", in, got)
		}
	}
}

func TestNormalizeDeployWorkDir(t *testing.T) {
	good := map[string]string{
		"":                 "",
		"/opt/app/":        "/opt/app",
		"~/apps/app":       "~/apps/app",
		"~/apps//app/../x": "~/apps/x",
		"apps/app":         "apps/app",
		"~":                "~",
	}
	for in, want := range good {
		got, err := normalizeDeployWorkDir(in)
		if err != nil || got != want {
			t.Errorf("normalizeDeployWorkDir(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"/", "..", "a/../../b", "~/../x", "a\\b", "a\nb"}
	for _, in := range bad {
		if got, err := normalizeDeployWorkDir(in); err == nil {
			t.Errorf("normalizeDeployWorkDir(%q) = %q, want error", in, got)
		}
	}
}

func TestNormalizeComposeMountsFileSourceOptional(t *testing.T) {
	mounts, err := normalizeComposeMounts(model.DeployTypeCompose, []model.ComposeMount{
		{Kind: model.ComposeMountFile, Service: "web", HostPath: "/etc/nginx/nginx.conf", ContainerPath: "/etc/nginx/nginx.conf", ReadOnly: true},
		{Kind: model.ComposeMountFile, Service: "web", HostPath: "./conf/app.conf", ContainerPath: "/app/app.conf", SourceFile: "./conf/app.conf"},
		{Kind: model.ComposeMountDir, Service: "api", HostPath: "./data", ContainerPath: "/app/data"},
	})
	if err != nil {
		t.Fatalf("normalizeComposeMounts: %v", err)
	}
	if len(mounts) != 3 {
		t.Fatalf("want 3 mounts, got %d", len(mounts))
	}
	if mounts[0].SourceFile != "" {
		t.Errorf("file mount without source should have empty source, got %q", mounts[0].SourceFile)
	}
	if mounts[1].SourceFile != "conf/app.conf" {
		t.Errorf("nested source file = %q, want conf/app.conf", mounts[1].SourceFile)
	}
	if mounts[2].HostPath != "./data" {
		t.Errorf("dir host path = %q", mounts[2].HostPath)
	}

	_, err = normalizeComposeMounts(model.DeployTypeCompose, []model.ComposeMount{
		{Kind: model.ComposeMountFile, Service: "web", HostPath: "./x", ContainerPath: "/x", SourceFile: "../escape.conf"},
	})
	if err == nil {
		t.Error("expected error for escaping source file path")
	}
}
