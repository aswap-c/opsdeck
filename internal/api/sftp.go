package api

import (
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"opsplatform/internal/model"
	"opsplatform/internal/service"
)

// maxSFTPUploadBytes 限制单次上传的文件大小（1 GiB）。
const maxSFTPUploadBytes = 1 << 30

func (h *handler) loadSFTPHost(c *gin.Context, rawID string) (*model.Host, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(rawID), 10, 64)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "缺少主机参数")
		return nil, false
	}
	var host model.Host
	if err := h.db.First(&host, id).Error; err != nil {
		fail(c, http.StatusNotFound, "主机不存在")
		return nil, false
	}
	accountID, ok := h.selectConnectionAccount(c, &host, func() string {
		if raw := strings.TrimSpace(c.Query("account_id")); raw != "" {
			return raw
		}
		return strings.TrimSpace(c.PostForm("account_id"))
	}())
	if !ok {
		return nil, false
	}
	if accountID > 0 {
		host.AccountID = &accountID
	}
	return &host, true
}

func (h *handler) openSFTP(c *gin.Context, host *model.Host) (*service.SFTPClient, bool) {
	sshClient, err := h.dialer.Dial(host, 10*time.Second)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return nil, false
	}
	cli, err := service.OpenSFTPClient(sshClient)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return nil, false
	}
	return cli, true
}

// sftpList 列出远程目录内容。
func (h *handler) sftpList(c *gin.Context) {
	host, ok := h.loadSFTPHost(c, c.Query("host_id"))
	if !ok {
		return
	}
	cli, ok := h.openSFTP(c, host)
	if !ok {
		return
	}
	defer cli.Close()

	real, entries, err := cli.List(c.Query("path"))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"path": real, "entries": entries})
}

// sftpDownload 下载远程文件。
func (h *handler) sftpDownload(c *gin.Context) {
	host, ok := h.loadSFTPHost(c, c.Query("host_id"))
	if !ok {
		return
	}
	p := strings.TrimSpace(c.Query("path"))
	if p == "" {
		fail(c, http.StatusBadRequest, "缺少文件路径")
		return
	}
	cli, ok := h.openSFTP(c, host)
	if !ok {
		return
	}
	defer cli.Close()

	real, err := cli.RealPath(p)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	info, err := cli.Stat(real)
	if err != nil {
		fail(c, http.StatusNotFound, "文件不存在或无法访问: "+err.Error())
		return
	}
	if info.IsDir() {
		fail(c, http.StatusBadRequest, "不能下载目录")
		return
	}
	f, err := cli.Open(real)
	if err != nil {
		fail(c, http.StatusBadRequest, "打开文件失败: "+err.Error())
		return
	}
	defer f.Close()

	writeAudit(c, h.db, "SFTP 下载", host.Name, real)

	name := path.Base(real)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if disposition == "" {
		disposition = "attachment"
	}
	c.Header("Content-Disposition", disposition)
	c.Header("Content-Type", "application/octet-stream")
	if info.Size() >= 0 {
		c.Header("Content-Length", strconv.FormatInt(info.Size(), 10))
	}
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, f)
}

// sftpUpload 上传文件到远程目录（同名文件会被覆盖）。
func (h *handler) sftpUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSFTPUploadBytes+(1<<20))
	fileHeader, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "请选择要上传的文件（单个文件不超过 1 GiB）")
		return
	}
	host, ok := h.loadSFTPHost(c, c.PostForm("host_id"))
	if !ok {
		return
	}
	name := path.Base(strings.ReplaceAll(fileHeader.Filename, "\\", "/"))
	if name == "" || name == "." || name == "/" {
		fail(c, http.StatusBadRequest, "文件名无效")
		return
	}
	src, err := fileHeader.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	defer src.Close()

	cli, ok := h.openSFTP(c, host)
	if !ok {
		return
	}
	defer cli.Close()

	dir, err := cli.RealPath(c.PostForm("path"))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	info, err := cli.Stat(dir)
	if err != nil {
		fail(c, http.StatusNotFound, "目标目录不存在或无法访问: "+err.Error())
		return
	}
	if !info.IsDir() {
		fail(c, http.StatusBadRequest, "目标路径不是目录")
		return
	}

	remotePath := path.Join(dir, name)
	dst, err := cli.Create(remotePath)
	if err != nil {
		fail(c, http.StatusBadRequest, "创建远程文件失败: "+err.Error())
		return
	}
	n, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = cli.Remove(remotePath)
		msg := "写入远程文件失败"
		if copyErr != nil {
			msg += ": " + copyErr.Error()
		} else {
			msg += ": " + closeErr.Error()
		}
		fail(c, http.StatusBadGateway, msg)
		return
	}

	writeAudit(c, h.db, "SFTP 上传", host.Name, remotePath)
	c.JSON(http.StatusOK, gin.H{
		"message": "上传成功",
		"name":    name,
		"path":    remotePath,
		"size":    n,
	})
}
