package service

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRDPNegotiationHelpers(t *testing.T) {
	req := rdpBuildConnectionRequest(rdpProtoSSL | rdpProtoHybrid)
	if len(req) != 19 || req[0] != 3 || req[5] != 0xe0 || req[11] != rdpNegTypeReq {
		t.Fatalf("unexpected connection request: %x", req)
	}
	if got := binary.BigEndian.Uint16(req[2:4]); got != 19 {
		t.Fatalf("TPKT length = %d, want 19", got)
	}
	if got := binary.LittleEndian.Uint32(req[15:19]); got != 3 {
		t.Fatalf("requested protocols = %d, want 3", got)
	}

	// 协商成功：选择 NLA（HYBRID）
	resp := []byte{3, 0, 0, 19, 0x0e, 0xd0, 0, 0, 0x12, 0x34, 0, rdpNegTypeRsp, 0, 8, 0, byte(rdpProtoHybrid), 0, 0, 0}
	selected, err := rdpParseNegotiationResponse(resp)
	if err != nil || selected != rdpProtoHybrid {
		t.Fatalf("parse hybrid response: selected=%d err=%v", selected, err)
	}

	// 只选择 SSL：服务器未启用 NLA
	resp[15] = byte(rdpProtoSSL)
	selected, err = rdpParseNegotiationResponse(resp)
	if err != nil || selected != rdpProtoSSL {
		t.Fatalf("parse ssl response: selected=%d err=%v", selected, err)
	}

	// 协商失败响应
	failResp := []byte{3, 0, 0, 19, 0x0e, 0xd0, 0, 0, 0x12, 0x34, 0, rdpNegTypeFail, 0, 8, 0, 5, 0, 0, 0}
	if _, err := rdpParseNegotiationResponse(failResp); err == nil || !strings.Contains(err.Error(), "错误码 5") || !strings.Contains(err.Error(), "NLA") {
		t.Fatalf("parse failure response err = %v", err)
	}

	// 无协商数据：传统 RDP 安全
	legacy := []byte{3, 0, 0, 11, 0x0e, 0xd0, 0, 0, 0x12, 0x34, 0}
	if selected, err := rdpParseNegotiationResponse(legacy); err != nil || selected != rdpProtoRDP {
		t.Fatalf("parse legacy response: selected=%d err=%v", selected, err)
	}
}

func TestSplitRDPUsername(t *testing.T) {
	if d, u := splitRDPUsername(`CORP\admin`); d != "CORP" || u != "admin" {
		t.Fatalf("split domain user = %q/%q", d, u)
	}
	if d, u := splitRDPUsername(" admin "); d != "" || u != "admin" {
		t.Fatalf("split plain user = %q/%q", d, u)
	}
	if d, u := splitRDPUsername("admin@corp.example"); d != "" || u != "admin@corp.example" {
		t.Fatalf("split UPN = %q/%q", d, u)
	}
}

func TestFriendlyRDPAuthError(t *testing.T) {
	cases := map[string]string{
		"credssp: server error 0xC000006D STATUS_LOGON_FAILURE (wrong username or password)": "用户名或密码错误",
		"STATUS_WRONG_PASSWORD":         "密码错误",
		"STATUS_NO_SUCH_USER":           "用户名不存在",
		"STATUS_ACCOUNT_LOCKED_OUT":     "账号已被锁定",
		"STATUS_ACCOUNT_DISABLED":       "账号已被禁用",
		"STATUS_LOGON_TYPE_NOT_GRANTED": "该账号不允许远程桌面登录",
		"some other error":              "some other error",
	}
	for in, want := range cases {
		if got := friendlyRDPAuthError(errors.New(in)); got != want {
			t.Errorf("friendlyRDPAuthError(%q) = %q, want %q", in, got, want)
		}
	}
}

// startFakeRDPServerForCheck 启动一个只处理协议协商的假 RDP 服务器，后续连接都会被关闭。
func startFakeRDPServerForCheck(t *testing.T, respond func(net.Conn)) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				buf := make([]byte, 19)
				_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
				if _, err := io.ReadFull(conn, buf); err != nil {
					return
				}
				respond(conn)
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestCheckRDPAuthNegotiationOutcomes(t *testing.T) {
	// 服务器要求 NLA 时协商失败
	port := startFakeRDPServerForCheck(t, func(c net.Conn) {
		_, _ = c.Write([]byte{3, 0, 0, 19, 0x0e, 0xd0, 0, 0, 0x12, 0x34, 0, rdpNegTypeFail, 0, 8, 0, 5, 0, 0, 0})
	})
	if _, err := CheckRDPAuth("127.0.0.1", port, "Administrator", "wrong", 2*time.Second); err == nil || !strings.Contains(err.Error(), "错误码 5") {
		t.Fatalf("negotiation failure error = %v", err)
	}

	// 服务器只选择 SSL（未启用 NLA），无法验证账号密码
	port = startFakeRDPServerForCheck(t, func(c net.Conn) {
		_, _ = c.Write([]byte{3, 0, 0, 19, 0x0e, 0xd0, 0, 0, 0x12, 0x34, 0, rdpNegTypeRsp, 0, 8, 0, byte(rdpProtoSSL), 0, 0, 0})
	})
	if _, err := CheckRDPAuth("127.0.0.1", port, "Administrator", "wrong", 2*time.Second); !errors.Is(err, ErrRDPNoNLA) {
		t.Fatalf("ssl-only server error = %v, want ErrRDPNoNLA", err)
	}

	// 选择 NLA 后直接断开：TLS 握手失败（不能判定为认证成功）
	port = startFakeRDPServerForCheck(t, func(c net.Conn) {
		_, _ = c.Write([]byte{3, 0, 0, 19, 0x0e, 0xd0, 0, 0, 0x12, 0x34, 0, rdpNegTypeRsp, 0, 8, 0, byte(rdpProtoHybrid), 0, 0, 0})
	})
	if _, err := CheckRDPAuth("127.0.0.1", port, "Administrator", "wrong", 2*time.Second); err == nil {
		t.Fatal("TLS failure should not report auth success")
	}

	// 缺少密码直接报错
	if _, err := CheckRDPAuth("127.0.0.1", port, "Administrator", "", time.Second); err == nil {
		t.Fatal("empty password should fail")
	}

	// 端口不可达
	closedLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := closedLn.Addr().(*net.TCPAddr).Port
	_ = closedLn.Close()
	if _, err := CheckRDPAuth("127.0.0.1", closedPort, "Administrator", "wrong", 2*time.Second); err == nil {
		t.Fatal("closed port should fail")
	}
}
