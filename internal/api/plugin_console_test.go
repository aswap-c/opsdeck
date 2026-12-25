package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"opsplatform/internal/auth"
	"opsplatform/internal/model"
)

func TestPluginConsoleProxy(t *testing.T) {
	env := newRDPTestEnv(t)

	upstreamUpgrader := websocket.Upgrader{Subprotocols: []string{"binary"}}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upstreamUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			messageType, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if err := conn.WriteMessage(messageType, data); err != nil {
				return
			}
		}
	}))
	defer upstream.Close()
	upstreamURL := "wss" + strings.TrimPrefix(upstream.URL, "https") + "/ticket/test"

	manifest := map[string]any{
		"id": "console-api", "name": "控制台测试插件", "version": "1.0.0", "type": "local",
		"actions": []map[string]any{{
			"id": "ticket", "name": "申请控制台票据", "entry": "bin/ticket.sh",
			"args":   []string{"{{ws}}"},
			"fields": []map[string]any{{"key": "ws", "label": "连接地址", "required": true}},
		}},
	}
	script := "#!/bin/sh\nprintf '{\"websocket_url\":\"%s\",\"protocols\":[\"binary\"],\"insecure_tls\":true}' \"$1\"\n"
	zipData := makeAPIPluginZip(t, manifest, map[string]string{"bin/ticket.sh": script})
	status, out := env.uploadPlugin(t, env.token, "console-api.zip", zipData)
	if status != http.StatusOK {
		t.Fatalf("upload console test plugin failed: status=%d out=%v", status, out)
	}
	pluginID := uint(out["id"].(float64))

	paramsJSON, _ := json.Marshal(map[string]string{"ws": upstreamURL})
	query := url.Values{}
	query.Set("action_id", "ticket")
	query.Set("params", string(paramsJSON))
	query.Set("token", env.token)
	proxyPath := "/api/plugins/" + strconv.FormatUint(uint64(pluginID), 10) + "/console?" + query.Encode()
	proxyURL := "ws" + strings.TrimPrefix(env.server.URL, "http") + proxyPath

	// Only administrators may open a local-plugin console socket.
	opToken, _, err := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 2, Username: "op", Role: model.RoleOperator})
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := env.do(t, http.MethodGet, proxyPath, opToken, nil); status != http.StatusForbidden {
		t.Fatalf("operator console proxy should be 403, got %d", status)
	}
	anonQuery := url.Values{}
	anonQuery.Set("action_id", "ticket")
	anonQuery.Set("params", string(paramsJSON))
	anonPath := "/api/plugins/" + strconv.FormatUint(uint64(pluginID), 10) + "/console?" + anonQuery.Encode()
	if status, _ := env.do(t, http.MethodGet, anonPath, "", nil); status != http.StatusUnauthorized {
		t.Fatalf("anonymous console proxy should be 401, got %d", status)
	}

	dialer := websocket.Dialer{Subprotocols: []string{"binary"}, HandshakeTimeout: 5 * time.Second}
	conn, response, err := dialer.Dial(proxyURL, nil)
	if err != nil {
		if response != nil {
			t.Fatalf("dial console proxy failed: status=%d err=%v", response.StatusCode, err)
		}
		t.Fatalf("dial console proxy failed: %v", err)
	}
	defer conn.Close()
	if conn.Subprotocol() != "binary" {
		t.Fatalf("console proxy should select binary subprotocol, got %q", conn.Subprotocol())
	}

	payload := []byte("rfb-frame-test")
	if err := conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	messageType, got, err := conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if messageType != websocket.BinaryMessage || string(got) != string(payload) {
		t.Fatalf("relay mismatch type=%d data=%q", messageType, got)
	}

	// The ticket action is ephemeral: no ticket-bearing plugin run is stored.
	var runCount int64
	if err := env.db.Model(&model.PluginRun{}).Where("plugin_id = ?", pluginID).Count(&runCount).Error; err != nil {
		t.Fatal(err)
	}
	if runCount != 0 {
		t.Fatalf("console ticket action must not create a plugin run, got %d", runCount)
	}
	var auditCount int64
	if err := env.db.Model(&model.AuditLog{}).Where("action = ?", "打开虚拟机控制台").Count(&auditCount).Error; err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("opening console should write one audit entry, got %d", auditCount)
	}

	// Missing console parameters are rejected before any WebSocket handshake.
	badQuery := url.Values{}
	badQuery.Set("action_id", "ticket")
	badQuery.Set("params", `{"missing":"x"}`)
	badQuery.Set("token", env.token)
	badPath := "/api/plugins/" + strconv.FormatUint(uint64(pluginID), 10) + "/console?" + badQuery.Encode()
	if status, _ := env.do(t, http.MethodGet, badPath, env.token, nil); status != http.StatusBadRequest {
		t.Fatalf("invalid console parameters should fail before upgrade, got %d", status)
	}
}
