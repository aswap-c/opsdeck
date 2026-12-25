package api

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"opsplatform/internal/model"
)

const maxPluginConsoleParams = 32 << 10

// pluginConsoleTarget is returned by a local plugin action that prepares a
// controller tunnel (for example an ESXi WebMKS ticket).
type pluginConsoleTarget struct {
	WebsocketURL string   `json:"websocket_url"`
	Protocols    []string `json:"protocols"`
	InsecureTLS  bool     `json:"insecure_tls"`
}

func pluginConsoleFailureMessage(resultOutput, resultError string) string {
	for _, line := range strings.Split(resultOutput, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "错误：") {
			if message := strings.TrimSpace(strings.TrimPrefix(line, "错误：")); message != "" {
				return message
			}
		}
	}
	if output := strings.TrimSpace(resultOutput); output != "" {
		return output
	}
	if errText := strings.TrimSpace(resultError); errText != "" {
		return errText
	}
	return "插件动作执行失败"
}

// pluginConsole upgrades the browser request and relays WebSocket frames to
// the console endpoint produced by a short-lived local plugin action. The
// browser never receives the upstream ticket; the upstream TLS connection is
// made by the platform so self-signed ESXi certificates work as configured.
func (h *handler) pluginConsole(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	actionID := strings.TrimSpace(c.Query("action_id"))
	if actionID == "" {
		fail(c, http.StatusBadRequest, "缺少 action_id")
		return
	}
	rawParams := strings.TrimSpace(c.Query("params"))
	if len(rawParams) > maxPluginConsoleParams {
		fail(c, http.StatusBadRequest, "控制台参数过长")
		return
	}
	params := map[string]string{}
	if rawParams != "" {
		if err := json.Unmarshal([]byte(rawParams), &params); err != nil {
			fail(c, http.StatusBadRequest, "控制台参数格式错误")
			return
		}
	}
	var p model.Plugin
	if err := h.db.First(&p, id).Error; err != nil {
		fail(c, http.StatusNotFound, "插件不存在")
		return
	}
	result, err := h.plugin.RunLocalEphemeral(&p, actionID, params)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if result.Status != model.ExecSuccess {
		fail(c, http.StatusBadRequest, pluginConsoleFailureMessage(result.Output, result.Error))
		return
	}

	var target pluginConsoleTarget
	if err := json.Unmarshal([]byte(result.Output), &target); err != nil || strings.TrimSpace(target.WebsocketURL) == "" {
		fail(c, http.StatusBadGateway, "插件未返回有效的控制台连接")
		return
	}
	upstreamURL, err := url.Parse(strings.TrimSpace(target.WebsocketURL))
	if err != nil || upstreamURL.Host == "" || (upstreamURL.Scheme != "wss" && upstreamURL.Scheme != "ws") {
		fail(c, http.StatusBadGateway, "插件返回的控制台连接地址无效")
		return
	}
	protocols := make([]string, 0, len(target.Protocols))
	for _, protocol := range target.Protocols {
		protocol = strings.TrimSpace(protocol)
		if protocol != "" && protocol != "binary" {
			protocols = append(protocols, protocol)
		}
	}
	protocols = append(protocols, "binary")

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
		Subprotocols:     protocols,
		// ESXi WebMKS commonly uses a self-signed certificate. The plugin
		// config's insecure_tls setting is forwarded by the ticket action.
		TLSClientConfig: &tls.Config{InsecureSkipVerify: target.InsecureTLS}, //nolint:gosec
	}
	upstream, response, err := dialer.DialContext(c.Request.Context(), upstreamURL.String(), nil)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		fail(c, http.StatusBadGateway, "控制台连接失败，请确认虚拟机正在运行且 ESXi 控制台可访问")
		return
	}
	defer upstream.Close()

	detail := "动作：" + actionID
	if vmName := strings.TrimSpace(params["vm_name"]); vmName != "" {
		detail = "虚拟机：" + vmName
	}
	writeAudit(c, h.db, "打开虚拟机控制台", p.Name, detail)

	upgrader := websocket.Upgrader{
		ReadBufferSize:  8192,
		WriteBufferSize: 8192,
		CheckOrigin:     func(r *http.Request) bool { return true },
		Subprotocols:    protocols,
	}
	client, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer client.Close()

	done := make(chan struct{}, 2)
	go relayPluginConsole(client, upstream, done)
	go relayPluginConsole(upstream, client, done)
	<-done
	_ = client.Close()
	_ = upstream.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

func relayPluginConsole(dst, src *websocket.Conn, done chan<- struct{}) {
	defer func() { done <- struct{}{} }()
	for {
		messageType, data, err := src.ReadMessage()
		if err != nil {
			return
		}
		_ = dst.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := dst.WriteMessage(messageType, data); err != nil {
			return
		}
	}
}
