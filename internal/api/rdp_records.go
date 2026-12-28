package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

const (
	// maxRdpVideoBytes 是单个 RDP 操作记录最多保存的录像大小。
	maxRdpVideoBytes int64 = 512 << 20
	// maxRdpChunkBytes 是单个录像分片允许的最大大小。
	maxRdpChunkBytes int64 = 16 << 20
)

// sanitizeVideoMime 只接受 video/* 类型并去除换行，避免响应头注入。
func sanitizeVideoMime(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 || !strings.HasPrefix(s, "video/") {
		return ""
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return s
}

// sanitizeSessionRef 校验前端生成的会话关联标识。
func sanitizeSessionRef(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 0 || len(s) > 64 {
		return ""
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return ""
	}
	return s
}

// finalizeRdpSessionByRef 在 RDP 代理连接断开时兜底结束对应记录（浏览器崩溃等未主动结束的场景）。
func finalizeRdpSessionByRef(db *gorm.DB, ref string) {
	if db == nil || ref == "" {
		return
	}
	_ = db.Model(&model.TerminalSession{}).
		Where("session_ref = ? AND protocol = ? AND status = ?", ref, model.ProtocolRDP, "running").
		Updates(map[string]any{
			"status":            "closed",
			"ended_at":          time.Now(),
			"disconnect_reason": "连接已断开",
		}).Error
}

// createRdpSession 在远程桌面连接建立后创建一条 RDP 操作记录。
func (h *handler) createRdpSession(c *gin.Context) {
	var req struct {
		HostID     uint   `json:"host_id"`
		AccountID  uint   `json:"account_id"`
		Resolution string `json:"resolution"`
		VideoMime  string `json:"video_mime"`
		SessionRef string `json:"session_ref"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.HostID == 0 {
		fail(c, http.StatusBadRequest, "缺少主机参数")
		return
	}
	var host model.Host
	if err := h.db.First(&host, req.HostID).Error; err != nil {
		fail(c, http.StatusNotFound, "主机不存在")
		return
	}
	accountID, ok := h.selectConnectionAccount(c, &host, strconv.FormatUint(uint64(req.AccountID), 10))
	if !ok {
		return
	}
	if accountID > 0 {
		host.AccountID = &accountID
	}
	if host.Protocol != model.ProtocolRDP {
		fail(c, http.StatusBadRequest, "该主机未配置为 RDP 远程桌面协议")
		return
	}
	// 资产账号绑定的主机会在这里解析出真实登录用户；解析失败不影响记录创建。
	_ = service.ResolveHostCredentials(h.db, &host)

	sess := &model.TerminalSession{
		Protocol:   model.ProtocolRDP,
		HostID:     host.ID,
		HostName:   host.Name,
		IP:         host.IP,
		HostUser:   host.Username,
		Operator:   ctxUsername(c),
		Status:     "running",
		StartedAt:  time.Now(),
		Resolution: truncate(strings.TrimSpace(req.Resolution), 32),
		VideoMime:  sanitizeVideoMime(req.VideoMime),
		SessionRef: sanitizeSessionRef(req.SessionRef),
	}
	if err := h.db.Create(sess).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建远程桌面操作记录失败")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": sess.ID, "protocol": sess.Protocol})
}

// uploadRdpChunk 追加一个录像分片。分片按 seq 顺序保存，播放时顺序拼接。
func (h *handler) uploadRdpChunk(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	seq, err := strconv.Atoi(strings.TrimSpace(c.Query("seq")))
	if err != nil || seq < 0 {
		fail(c, http.StatusBadRequest, "缺少有效的分片序号")
		return
	}
	var sess model.TerminalSession
	if err := h.db.First(&sess, id).Error; err != nil {
		fail(c, http.StatusNotFound, "操作记录不存在")
		return
	}
	if sess.Protocol != model.ProtocolRDP {
		fail(c, http.StatusBadRequest, "该操作记录不是 RDP 会话")
		return
	}
	if sess.Operator != ctxUsername(c) {
		fail(c, http.StatusForbidden, "只能向自己的操作记录写入录像")
		return
	}
	if sess.Status != "running" {
		fail(c, http.StatusConflict, "会话已结束，无法继续写入录像")
		return
	}

	reader := http.MaxBytesReader(c.Writer, c.Request.Body, maxRdpChunkBytes+1)
	data, err := io.ReadAll(reader)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			fail(c, http.StatusRequestEntityTooLarge, "录像分片过大")
			return
		}
		fail(c, http.StatusBadRequest, "读取录像分片失败")
		return
	}
	if len(data) == 0 {
		fail(c, http.StatusBadRequest, "录像分片为空")
		return
	}

	var existing int64
	if err := h.db.Model(&model.RdpVideoChunk{}).Where("session_id = ? AND seq = ?", id, seq).Count(&existing).Error; err == nil && existing > 0 {
		c.JSON(http.StatusOK, gin.H{"message": "分片已存在"})
		return
	}

	if sess.VideoSize+int64(len(data)) > maxRdpVideoBytes {
		_ = h.db.Model(&model.TerminalSession{}).Where("id = ?", id).Update("video_truncated", true).Error
		fail(c, http.StatusRequestEntityTooLarge, "录像已超过单会话上限，停止录制")
		return
	}

	err = h.db.Transaction(func(tx *gorm.DB) error {
		chunk := &model.RdpVideoChunk{SessionID: id, Seq: seq, Size: len(data), Data: data}
		if err := tx.Create(chunk).Error; err != nil {
			return err
		}
		return tx.Model(&model.TerminalSession{}).
			Where("id = ? AND status = ?", id, "running").
			UpdateColumn("video_size", gorm.Expr("video_size + ?", len(data))).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存录像分片失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "分片已保存"})
}

// finishRdpSession 结束远程桌面操作记录，写入断开原因与最终分辨率。
func (h *handler) finishRdpSession(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		DisconnectReason string `json:"disconnect_reason"`
		Resolution       string `json:"resolution"`
	}
	_ = c.ShouldBindJSON(&req)

	var sess model.TerminalSession
	if err := h.db.First(&sess, id).Error; err != nil {
		fail(c, http.StatusNotFound, "操作记录不存在")
		return
	}
	if sess.Protocol != model.ProtocolRDP {
		fail(c, http.StatusBadRequest, "该操作记录不是 RDP 会话")
		return
	}
	if sess.Operator != ctxUsername(c) {
		fail(c, http.StatusForbidden, "只能结束自己的操作记录")
		return
	}
	updates := map[string]any{
		"status":            "closed",
		"ended_at":          time.Now(),
		"disconnect_reason": truncate(strings.TrimSpace(req.DisconnectReason), 255),
	}
	if res := strings.TrimSpace(req.Resolution); res != "" {
		updates["resolution"] = truncate(res, 32)
	}
	if err := h.db.Model(&model.TerminalSession{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "结束远程桌面操作记录失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "操作记录已结束"})
}

// getRdpSessionVideo 按分片顺序输出完整录像，供操作记录详情页回放。
func (h *handler) getRdpSessionVideo(c *gin.Context) {
	id, err := parseUintParam(c, "id")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	var sess model.TerminalSession
	if err := h.db.First(&sess, id).Error; err != nil {
		fail(c, http.StatusNotFound, "操作记录不存在")
		return
	}
	if sess.Protocol != model.ProtocolRDP {
		fail(c, http.StatusBadRequest, "该操作记录不是 RDP 会话")
		return
	}
	var chunks []model.RdpVideoChunk
	if err := h.db.Select("id", "seq", "size").Where("session_id = ?", id).Order("seq asc").Find(&chunks).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取录像失败")
		return
	}
	if len(chunks) == 0 {
		fail(c, http.StatusNotFound, "该会话没有录像")
		return
	}
	var total int64
	for _, ch := range chunks {
		total += int64(ch.Size)
	}
	mime := sanitizeVideoMime(sess.VideoMime)
	if mime == "" {
		mime = "video/webm"
	}
	c.Header("Content-Type", mime)
	c.Header("Content-Length", strconv.FormatInt(total, 10))
	c.Header("Cache-Control", "private, no-store")
	c.Status(http.StatusOK)
	for _, meta := range chunks {
		var ch model.RdpVideoChunk
		if err := h.db.Select("data").First(&ch, meta.ID).Error; err != nil {
			return
		}
		if _, err := c.Writer.Write(ch.Data); err != nil {
			return
		}
	}
}
