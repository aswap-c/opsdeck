package service

import (
	"strings"
	"testing"
	"time"

	"opsplatform/internal/model"
)

func TestParseDetectedOS(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want string
	}{
		{
			name: "ubuntu os-release",
			out:  "PRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\nNAME=\"Ubuntu\"\nVERSION_ID=\"24.04\"\n",
			want: "Ubuntu 24.04.1 LTS",
		},
		{
			name: "centos stream os-release",
			out:  "NAME=\"CentOS Stream\"\nVERSION_ID=\"9\"\nPRETTY_NAME=\"CentOS Stream 9\"\n",
			want: "CentOS Stream 9",
		},
		{
			name: "name and version fallback",
			out:  "NAME=\"Debian GNU/Linux\"\nVERSION_ID=\"12\"\n",
			want: "Debian GNU/Linux 12",
		},
		{
			name: "legacy redhat-release",
			out:  "CentOS Linux release 7.9.2009 (Core)\n",
			want: "CentOS Linux release 7.9.2009 (Core)",
		},
		{
			name: "uname fallback",
			out:  "Linux 6.8.0-45-generic #45~22.04.1-Ubuntu SMP x86_64 GNU/Linux\n",
			want: "Linux",
		},
		{
			name: "windows output",
			out:  "Microsoft Windows [Version 10.0.20348.2402]\n",
			want: "Microsoft Windows [Version 10.0.20348.2402]",
		},
		{
			name: "unrelated command output",
			out:  "server=target cmd=sh -c 'if [ -r /etc/os-release ]; then cat /etc/os-release; fi'\n",
			want: "",
		},
		{
			name: "empty",
			out:  "  \n",
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseDetectedOS(tc.out); got != tc.want {
				t.Fatalf("parseDetectedOS() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseDetectedOSLength(t *testing.T) {
	got := parseDetectedOS("PRETTY_NAME=\"" + strings.Repeat("A", 80) + "\"\n")
	if len([]rune(got)) != 64 {
		t.Fatalf("detected OS should be capped at 64 chars, got %d", len([]rune(got)))
	}
}

func TestParseSSHServerVersionOS(t *testing.T) {
	cases := map[string]string{
		"SSH-2.0-OpenSSH_for_Windows_8.1":          "Windows",
		"SSH-2.0-OpenSSH_8.9p1 Ubuntu-3ubuntu0.10": "Ubuntu",
		"SSH-2.0-OpenSSH_8.4p1 Debian-5+deb11u1":   "Debian",
		"SSH-2.0-Go":                               "",
	}
	for version, want := range cases {
		if got := parseSSHServerVersionOS(version); got != want {
			t.Fatalf("parseSSHServerVersionOS(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestHostDialerDetectsSSHOS(t *testing.T) {
	osRelease := "PRETTY_NAME=\"Ubuntu 22.04.4 LTS\"\nNAME=\"Ubuntu\"\nVERSION_ID=\"22.04\"\n"
	srv := startTestSSHWithOS(t, "ubuntu", "root", "secret", osRelease)
	db, key := jumpTestDB(t)
	host := mustCreateJumpHost(t, db, key, "ubuntu", srv.port)

	client, err := NewHostDialer(db, key).Dial(&host, 5*time.Second)
	if err != nil {
		t.Fatalf("Dial() error: %v", err)
	}
	_ = client.Close()

	if host.OS != "Ubuntu 22.04.4 LTS" {
		t.Fatalf("host.OS = %q, want detected ubuntu name", host.OS)
	}
	var stored model.Host
	if err := db.First(&stored, host.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.OS != "Ubuntu 22.04.4 LTS" {
		t.Fatalf("stored OS = %q, want detected ubuntu name", stored.OS)
	}
}

func TestHostDialerKeepsManualOS(t *testing.T) {
	osRelease := "PRETTY_NAME=\"Ubuntu 22.04.4 LTS\"\n"
	srv := startTestSSHWithOS(t, "ubuntu", "root", "secret", osRelease)
	db, key := jumpTestDB(t)
	host := mustCreateJumpHost(t, db, key, "ubuntu", srv.port)
	if err := db.Model(&model.Host{}).Where("id = ?", host.ID).Update("os", "Custom Linux").Error; err != nil {
		t.Fatal(err)
	}

	// Caller may carry an empty in-memory OS (e.g. checkHost builds a fresh struct).
	fresh := model.Host{
		ID: host.ID, IP: host.IP, Port: host.Port, Username: host.Username,
		AuthType: host.AuthType, Password: host.Password,
	}
	client, err := NewHostDialer(db, key).Dial(&fresh, 5*time.Second)
	if err != nil {
		t.Fatalf("Dial() error: %v", err)
	}
	_ = client.Close()

	if fresh.OS != "Custom Linux" {
		t.Fatalf("in-memory OS = %q, want preserved custom OS", fresh.OS)
	}
	var stored model.Host
	if err := db.First(&stored, host.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.OS != "Custom Linux" {
		t.Fatalf("stored OS = %q, want preserved custom OS", stored.OS)
	}
}

func TestApplyRDPOSOnlyFillsEmpty(t *testing.T) {
	db, _ := jumpTestDB(t)
	host := model.Host{
		Name: "win", IP: "127.0.0.1", Port: 3389, Username: "Administrator",
		Protocol: model.ProtocolRDP, AuthType: model.AuthPassword, GroupName: "默认分组",
	}
	if err := db.Create(&host).Error; err != nil {
		t.Fatal(err)
	}
	if got := ApplyRDPOS(db, &host); got != "Windows" || host.OS != "Windows" {
		t.Fatalf("ApplyRDPOS() = %q / host.OS = %q, want Windows", got, host.OS)
	}
	var stored model.Host
	if err := db.First(&stored, host.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.OS != "Windows" {
		t.Fatalf("stored RDP OS = %q, want Windows", stored.OS)
	}

	if err := db.Model(&model.Host{}).Where("id = ?", host.ID).Update("os", "Windows Server 2022").Error; err != nil {
		t.Fatal(err)
	}
	manual := model.Host{ID: host.ID}
	if got := ApplyRDPOS(db, &manual); got != "Windows Server 2022" {
		t.Fatalf("ApplyRDPOS() = %q, want manual OS preserved", got)
	}
	if err := db.First(&stored, host.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.OS != "Windows Server 2022" {
		t.Fatalf("stored RDP OS = %q, manual OS should not be overwritten", stored.OS)
	}
}
