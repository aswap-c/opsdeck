package service

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"opsplatform/internal/model"
	"opsplatform/internal/security"
)

type testSSH struct {
	name      string
	addr      string
	port      int
	forwards  int64
	osRelease string
}

func startTestSSH(t *testing.T, name, user, pass string) *testSSH {
	return startTestSSHWithOS(t, name, user, pass, "")
}

func startTestSSHWithOS(t *testing.T, name, user, pass, osRelease string) *testSSH {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	ts := &testSSH{name: name, addr: ln.Addr().String(), osRelease: osRelease}
	_, portStr, _ := net.SplitHostPort(ts.addr)
	ts.port, _ = strconv.Atoi(portStr)

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if c.User() == user && string(p) == pass {
				return nil, nil
			}
			return nil, fmt.Errorf("auth denied")
		},
	}
	cfg.AddHostKey(signer)

	go func() {
		for {
			nConn, err := ln.Accept()
			if err != nil {
				return
			}
			go ts.handleConn(nConn, cfg)
		}
	}()
	return ts
}

func (ts *testSSH) handleConn(nConn net.Conn, cfg *ssh.ServerConfig) {
	sConn, chans, reqs, err := ssh.NewServerConn(nConn, cfg)
	if err != nil {
		_ = nConn.Close()
		return
	}
	defer sConn.Close()
	go ssh.DiscardRequests(reqs)
	for newCh := range chans {
		switch newCh.ChannelType() {
		case "session":
			go ts.handleSession(newCh)
		case "direct-tcpip":
			go ts.handleDirectTCPIP(newCh)
		default:
			_ = newCh.Reject(ssh.UnknownChannelType, "unsupported")
		}
	}
}

func (ts *testSSH) handleSession(newCh ssh.NewChannel) {
	ch, reqs, err := newCh.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	for req := range reqs {
		if req.Type != "exec" {
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
			continue
		}
		var payload struct{ Command string }
		_ = ssh.Unmarshal(req.Payload, &payload)
		_ = req.Reply(true, nil)
		if ts.osRelease != "" && strings.Contains(payload.Command, "/etc/os-release") {
			_, _ = fmt.Fprint(ch, ts.osRelease)
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
			return
		}
		_, _ = fmt.Fprintf(ch, "server=%s cmd=%s\n", ts.name, payload.Command)
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
		return
	}
}

func (ts *testSSH) handleDirectTCPIP(newCh ssh.NewChannel) {
	var p struct {
		Host       string
		Port       uint32
		OriginAddr string
		OriginPort uint32
	}
	if err := ssh.Unmarshal(newCh.ExtraData(), &p); err != nil {
		_ = newCh.Reject(ssh.ConnectionFailed, "bad payload")
		return
	}
	atomic.AddInt64(&ts.forwards, 1)
	target, err := net.DialTimeout("tcp", net.JoinHostPort(p.Host, strconv.Itoa(int(p.Port))), 3*time.Second)
	if err != nil {
		_ = newCh.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	ch, reqs, err := newCh.Accept()
	if err != nil {
		_ = target.Close()
		return
	}
	go ssh.DiscardRequests(reqs)
	go func() {
		_, _ = io.Copy(ch, target)
		_ = ch.Close()
	}()
	_, _ = io.Copy(target, ch)
	_ = target.Close()
}

func jumpTestDB(t *testing.T) (*gorm.DB, []byte) {
	t.Helper()
	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Host{}, &model.HostGroup{}, &model.JumpRoute{}); err != nil {
		t.Fatal(err)
	}
	key := sha256.Sum256([]byte("jump-test-key"))
	return db, key[:]
}

func mustCreateJumpHost(t *testing.T, db *gorm.DB, key []byte, name string, port int) model.Host {
	t.Helper()
	enc, err := security.Encrypt(key, "secret")
	if err != nil {
		t.Fatal(err)
	}
	h := model.Host{
		Name: name, IP: "127.0.0.1", Port: port, Username: "root",
		AuthType: model.AuthPassword, Password: enc,
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	return h
}

func mustCreateRoute(t *testing.T, db *gorm.DB, name, targetType, targetValue string, jumpHostID uint) model.JumpRoute {
	t.Helper()
	r := model.JumpRoute{
		Name: name, TargetType: targetType, TargetValue: targetValue,
		JumpHostID: jumpHostID, Enabled: true,
	}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	return r
}

func TestHostDialerThroughJumpRoute(t *testing.T) {
	jumpSrv := startTestSSH(t, "jump", "root", "secret")
	targetSrv := startTestSSH(t, "target", "root", "secret")
	db, key := jumpTestDB(t)
	jump := mustCreateJumpHost(t, db, key, "jump", jumpSrv.port)
	target := mustCreateJumpHost(t, db, key, "target", targetSrv.port)
	mustCreateRoute(t, db, "target-via-jump", model.JumpTargetHost, strconv.FormatUint(uint64(target.ID), 10), jump.ID)
	dialer := NewHostDialer(db, key)

	client, err := dialer.Dial(&target, 5*time.Second)
	if err != nil {
		t.Fatalf("dial via jump route: %v", err)
	}
	oc := RunCommandWithClient(client, "hello", 5*time.Second)
	_ = client.Close()
	if !oc.Success || !strings.Contains(oc.Output, "server=target cmd=hello") {
		t.Fatalf("unexpected outcome via jump route: %+v", oc)
	}
	if atomic.LoadInt64(&jumpSrv.forwards) == 0 {
		t.Fatal("jump server did not handle any direct-tcpip forward")
	}

	oc = dialer.RunCommand(&target, "echo via jump", 5*time.Second)
	if !oc.Success || !strings.Contains(oc.Output, "server=target cmd=echo via jump") {
		t.Fatalf("RunCommand via jump route failed: %+v", oc)
	}

	// 未被路由命中的主机仍走直连
	oc = dialer.RunCommand(&jump, "ping", 5*time.Second)
	if !oc.Success || !strings.Contains(oc.Output, "server=jump cmd=ping") {
		t.Fatalf("direct RunCommand failed: %+v", oc)
	}
}

func TestHostDialerMultiLevelJumpRoutes(t *testing.T) {
	srvA := startTestSSH(t, "A", "root", "secret")
	srvB := startTestSSH(t, "B", "root", "secret")
	srvC := startTestSSH(t, "C", "root", "secret")
	db, key := jumpTestDB(t)
	hA := mustCreateJumpHost(t, db, key, "A", srvA.port)
	hB := mustCreateJumpHost(t, db, key, "B", srvB.port)
	hC := mustCreateJumpHost(t, db, key, "C", srvC.port)
	mustCreateRoute(t, db, "B-via-A", model.JumpTargetHost, strconv.FormatUint(uint64(hB.ID), 10), hA.ID)
	mustCreateRoute(t, db, "C-via-B", model.JumpTargetHost, strconv.FormatUint(uint64(hC.ID), 10), hB.ID)

	oc := NewHostDialer(db, key).RunCommand(&hC, "deep", 5*time.Second)
	if !oc.Success || !strings.Contains(oc.Output, "server=C cmd=deep") {
		t.Fatalf("multi-level jump route failed: %+v", oc)
	}
	if atomic.LoadInt64(&srvA.forwards) == 0 || atomic.LoadInt64(&srvB.forwards) == 0 {
		t.Fatalf("expected direct-tcpip forwards on A and B, got A=%d B=%d",
			atomic.LoadInt64(&srvA.forwards), atomic.LoadInt64(&srvB.forwards))
	}
}

func TestHostDialerJumpRouteErrors(t *testing.T) {
	db, key := jumpTestDB(t)
	dialer := NewHostDialer(db, key)

	// 路由指向不存在的跳板机
	h := mustCreateJumpHost(t, db, key, "x", 22)
	mustCreateRoute(t, db, "bad-jump", model.JumpTargetHost, strconv.FormatUint(uint64(h.ID), 10), 99999)
	if _, err := dialer.Dial(&h, time.Second); err == nil || !strings.Contains(err.Error(), "跳板机不存在") {
		t.Fatalf("missing jump host error = %v", err)
	}

	// 路由循环引用
	db2, key2 := jumpTestDB(t)
	h1 := mustCreateJumpHost(t, db2, key2, "h1", 22)
	h2 := mustCreateJumpHost(t, db2, key2, "h2", 22)
	mustCreateRoute(t, db2, "h1-via-h2", model.JumpTargetHost, strconv.FormatUint(uint64(h1.ID), 10), h2.ID)
	mustCreateRoute(t, db2, "h2-via-h1", model.JumpTargetHost, strconv.FormatUint(uint64(h2.ID), 10), h1.ID)
	if _, err := NewHostDialer(db2, key2).Dial(&h1, time.Second); err == nil || !strings.Contains(err.Error(), "循环引用") {
		t.Fatalf("cycle error = %v", err)
	}

	// 超过最大层级：d6 -> d5 -> ... -> d0（6 跳）
	db3, key3 := jumpTestDB(t)
	var chain []model.Host
	for i := 0; i <= MaxJumpDepth+1; i++ {
		chain = append(chain, mustCreateJumpHost(t, db3, key3, fmt.Sprintf("d%d", i), 22))
	}
	for i := 1; i < len(chain); i++ {
		mustCreateRoute(t, db3, fmt.Sprintf("d%d-via-d%d", i, i-1), model.JumpTargetHost, strconv.FormatUint(uint64(chain[i].ID), 10), chain[i-1].ID)
	}
	deepest := chain[len(chain)-1]
	if _, err := NewHostDialer(db3, key3).Dial(&deepest, time.Second); err == nil || !strings.Contains(err.Error(), "层级过深") {
		t.Fatalf("depth limit error = %v", err)
	}
}

func TestJumpRouteMatchPriority(t *testing.T) {
	db, key := jumpTestDB(t)
	parent := model.HostGroup{Name: "内网"}
	if err := db.Create(&parent).Error; err != nil {
		t.Fatal(err)
	}
	child := model.HostGroup{Name: "生产", ParentID: &parent.ID}
	if err := db.Create(&child).Error; err != nil {
		t.Fatal(err)
	}
	jA := mustCreateJumpHost(t, db, key, "jumpA", 1)
	jB := mustCreateJumpHost(t, db, key, "jumpB", 1)
	jC := mustCreateJumpHost(t, db, key, "jumpC", 1)
	jD := mustCreateJumpHost(t, db, key, "jumpD", 1)

	app := model.Host{Name: "app", IP: "10.0.0.5", Port: 22, Username: "root", AuthType: model.AuthPassword, GroupName: "生产"}
	if err := db.Create(&app).Error; err != nil {
		t.Fatal(err)
	}

	rHost := mustCreateRoute(t, db, "host-route", model.JumpTargetHost, strconv.FormatUint(uint64(app.ID), 10), jD.ID)
	rChild := mustCreateRoute(t, db, "child-group", model.JumpTargetGroup, "生产", jB.ID)
	rParent := mustCreateRoute(t, db, "parent-group", model.JumpTargetGroup, "内网", jA.ID)
	rCIDR24 := mustCreateRoute(t, db, "cidr-24", model.JumpTargetCIDR, "10.0.0.0/24", jC.ID)
	rCIDR16 := mustCreateRoute(t, db, "cidr-16", model.JumpTargetCIDR, "10.0.0.0/16", jA.ID)

	ctx, err := LoadJumpRouteContext(db)
	if err != nil {
		t.Fatal(err)
	}
	drop := func(routes []model.JumpRoute, id uint) []model.JumpRoute {
		out := make([]model.JumpRoute, 0, len(routes))
		for _, r := range routes {
			if r.ID != id {
				out = append(out, r)
			}
		}
		return out
	}
	matchJump := func(routes []model.JumpRoute) uint {
		ctx.Routes = routes
		r := ctx.Match(&app)
		if r == nil {
			return 0
		}
		return r.JumpHostID
	}

	all := append([]model.JumpRoute{}, ctx.Routes...)
	if got := matchJump(all); got != jD.ID {
		t.Fatalf("host route should win, got jump %d", got)
	}
	routes := drop(all, rHost.ID)
	if got := matchJump(routes); got != jB.ID {
		t.Fatalf("child group route should win, got jump %d", got)
	}
	routes = drop(routes, rChild.ID)
	if got := matchJump(routes); got != jA.ID {
		t.Fatalf("parent group route should win, got jump %d", got)
	}
	routes = drop(drop(routes, rParent.ID), rCIDR16.ID)
	if got := matchJump(routes); got != jC.ID {
		t.Fatalf("longest prefix cidr route should win, got jump %d", got)
	}
	routes = []model.JumpRoute{rCIDR16}
	if got := matchJump(routes); got != jA.ID {
		t.Fatalf("cidr /16 route should match, got jump %d", got)
	}
	routes = append(routes, rCIDR24)
	if got := matchJump(routes); got != jC.ID {
		t.Fatalf("cidr /24 should beat /16, got jump %d", got)
	}
	// 禁用路由不参与匹配（LoadJumpRouteContext 只加载 enabled=true）
	if err := db.Model(&model.JumpRoute{}).Where("id = ?", rHost.ID).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	ctx2, err := LoadJumpRouteContext(db)
	if err != nil {
		t.Fatal(err)
	}
	if r := ctx2.Match(&app); r == nil || r.JumpHostID != jB.ID {
		t.Fatalf("disabled host route should be ignored, matched %+v", r)
	}
}
