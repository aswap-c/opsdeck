package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"opsplatform/internal/auth"
	"opsplatform/internal/model"
)

func (e *rdpTestEnv) postRaw(t *testing.T, path, token string, data []byte) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, e.server.URL+path, strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(res.Body)
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func TestRdpRecordLifecycle(t *testing.T) {
	env := newRDPTestEnv(t)
	host := &model.Host{Name: "win-01", IP: "10.0.0.5", Port: 3389, Username: "Administrator", Protocol: model.ProtocolRDP}
	if err := env.db.Create(host).Error; err != nil {
		t.Fatal(err)
	}

	status, out := env.do(t, http.MethodPost, "/api/rdp-sessions", env.token, map[string]any{
		"host_id": host.ID, "resolution": "1280x720", "video_mime": "video/webm;codecs=vp9", "session_ref": "ref-abc-123",
	})
	if status != http.StatusCreated {
		t.Fatalf("create rdp record failed: status=%d out=%v", status, out)
	}
	id := uint(out["id"].(float64))

	// 运行中的记录不能删除
	status, _ = env.do(t, http.MethodDelete, "/api/terminal-sessions/"+uintToString(id), env.token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("delete running record should be 400, got %d", status)
	}

	// 写入两个分片，重复序号保持幂等
	status, _ = env.postRaw(t, "/api/rdp-sessions/"+uintToString(id)+"/chunks?seq=0", env.token, []byte("hello"))
	if status != http.StatusOK {
		t.Fatalf("upload chunk 0 failed: %d", status)
	}
	status, _ = env.postRaw(t, "/api/rdp-sessions/"+uintToString(id)+"/chunks?seq=1", env.token, []byte("world"))
	if status != http.StatusOK {
		t.Fatalf("upload chunk 1 failed: %d", status)
	}
	status, _ = env.postRaw(t, "/api/rdp-sessions/"+uintToString(id)+"/chunks?seq=0", env.token, []byte("hello"))
	if status != http.StatusOK {
		t.Fatalf("duplicate chunk should be idempotent, got %d", status)
	}

	// 列表可按协议筛选，并汇总录像大小
	status, out = env.do(t, http.MethodGet, "/api/terminal-sessions?protocol=rdp", env.token, nil)
	if status != http.StatusOK {
		t.Fatalf("list records failed: %d", status)
	}
	items, _ := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 rdp record, got %v", out)
	}
	item := items[0].(map[string]any)
	if item["protocol"] != "rdp" || item["video_size"].(float64) != 10 || item["resolution"] != "1280x720" {
		t.Fatalf("unexpected record item: %v", item)
	}

	// 录像按分片顺序拼接
	req, _ := http.NewRequest(http.MethodGet, env.server.URL+"/api/rdp-sessions/"+uintToString(id)+"/video", nil)
	req.Header.Set("Authorization", "Bearer "+env.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	video, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || string(video) != "helloworld" {
		t.Fatalf("video playback failed: status=%d body=%q", res.StatusCode, string(video))
	}
	if ct := res.Header.Get("Content-Type"); ct != "video/webm;codecs=vp9" {
		t.Fatalf("unexpected video content type: %q", ct)
	}

	// 结束记录并写入原因
	status, _ = env.do(t, http.MethodPost, "/api/rdp-sessions/"+uintToString(id)+"/finish", env.token, map[string]any{
		"disconnect_reason": "用户主动断开", "resolution": "1920x1080",
	})
	if status != http.StatusOK {
		t.Fatalf("finish record failed: %d", status)
	}
	status, out = env.do(t, http.MethodGet, "/api/terminal-sessions/"+uintToString(id), env.token, nil)
	if status != http.StatusOK {
		t.Fatalf("get record failed: %d", status)
	}
	if out["status"] != "closed" || out["disconnect_reason"] != "用户主动断开" || out["resolution"] != "1920x1080" {
		t.Fatalf("unexpected finished record: %v", out)
	}

	// 删除记录同时清理录像分片
	status, _ = env.do(t, http.MethodDelete, "/api/terminal-sessions/"+uintToString(id), env.token, nil)
	if status != http.StatusOK {
		t.Fatalf("delete record failed: %d", status)
	}
	var chunkCount int64
	if err := env.db.Model(&model.RdpVideoChunk{}).Count(&chunkCount).Error; err != nil {
		t.Fatal(err)
	}
	if chunkCount != 0 {
		t.Fatalf("video chunks should be deleted, got %d", chunkCount)
	}
}

func TestRdpRecordOwnershipAndProxyFallback(t *testing.T) {
	env := newRDPTestEnv(t)
	host := &model.Host{Name: "win-02", IP: "10.0.0.6", Port: 3389, Username: "Administrator", Protocol: model.ProtocolRDP}
	if err := env.db.Create(host).Error; err != nil {
		t.Fatal(err)
	}
	opToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 2, Username: "op", Role: model.RoleOperator})
	viewerToken, _, _ := auth.GenerateToken(env.cfg.JWTSecret, &model.User{ID: 3, Username: "viewer", Role: model.RoleViewer})
	if err := env.db.Create(&model.AccessGrant{Name: "operator test grant", UserID: 2, TargetType: "host", TargetID: host.ID, Permissions: model.AccessView | model.AccessConnect, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}

	// viewer 不能创建记录
	status, _ := env.do(t, http.MethodPost, "/api/rdp-sessions", viewerToken, map[string]any{"host_id": host.ID})
	if status != http.StatusForbidden {
		t.Fatalf("viewer create should be 403, got %d", status)
	}

	status, out := env.do(t, http.MethodPost, "/api/rdp-sessions", opToken, map[string]any{
		"host_id": host.ID, "resolution": "1280x720", "session_ref": "ref-op-1",
	})
	if status != http.StatusCreated {
		t.Fatalf("operator create failed: status=%d out=%v", status, out)
	}
	id := uint(out["id"].(float64))

	// 其他用户不能写入或结束该记录
	if status, _ = env.postRaw(t, "/api/rdp-sessions/"+uintToString(id)+"/chunks?seq=0", env.token, []byte("x")); status != http.StatusForbidden {
		t.Fatalf("other user chunk upload should be 403, got %d", status)
	}
	if status, _ = env.do(t, http.MethodPost, "/api/rdp-sessions/"+uintToString(id)+"/finish", env.token, map[string]any{}); status != http.StatusForbidden {
		t.Fatalf("other user finish should be 403, got %d", status)
	}

	// 代理连接断开时按 session_ref 兜底结束记录
	finalizeRdpSessionByRef(env.db, "ref-op-1")
	var sess model.TerminalSession
	if err := env.db.First(&sess, id).Error; err != nil {
		t.Fatal(err)
	}
	if sess.Status != "closed" || sess.DisconnectReason == "" {
		t.Fatalf("record should be closed by proxy fallback: %+v", sess)
	}
}

func uintToString(v uint) string {
	return strconv.FormatUint(uint64(v), 10)
}
