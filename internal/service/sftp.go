package service

import (
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// SFTPEntry 是远程目录中的一项。
type SFTPEntry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"is_dir"`
	Size    int64     `json:"size"`
	Mode    string    `json:"mode"`
	ModTime time.Time `json:"mod_time"`
}

// SFTPClient 封装 SSH 连接上的 SFTP 会话。
type SFTPClient struct {
	sshClient *ssh.Client
	client    *sftp.Client
}

// OpenSFTPClient 在已建立的 SSH 连接上创建 SFTP 会话；关闭 SFTPClient 时会同时释放底层 SSH 连接（含跳板机链路）。
func OpenSFTPClient(sshClient *ssh.Client) (*SFTPClient, error) {
	client, err := sftp.NewClient(sshClient)
	if err != nil {
		_ = sshClient.Close()
		return nil, fmt.Errorf("创建 SFTP 会话失败: %v", err)
	}
	return &SFTPClient{sshClient: sshClient, client: client}, nil
}

func (c *SFTPClient) Close() {
	if c == nil {
		return
	}
	if c.client != nil {
		_ = c.client.Close()
	}
	if c.sshClient != nil {
		_ = c.sshClient.Close()
	}
}

// RealPath 规整远程路径；空路径表示登录用户的默认目录。
func (c *SFTPClient) RealPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		p = "."
	}
	real, err := c.client.RealPath(p)
	if err != nil {
		return "", fmt.Errorf("无效的远程路径: %v", err)
	}
	if real == "" {
		real = "/"
	}
	return path.Clean(real), nil
}

// List 返回远程目录项，目录排在文件前面。
func (c *SFTPClient) List(p string) (string, []SFTPEntry, error) {
	real, err := c.RealPath(p)
	if err != nil {
		return "", nil, err
	}
	infos, err := c.client.ReadDir(real)
	if err != nil {
		return "", nil, fmt.Errorf("读取目录失败: %v", err)
	}
	entries := make([]SFTPEntry, 0, len(infos))
	for _, info := range infos {
		entries = append(entries, SFTPEntry{
			Name:    info.Name(),
			Path:    path.Join(real, info.Name()),
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			Mode:    info.Mode().String(),
			ModTime: info.ModTime(),
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return real, entries, nil
}

// Stat 返回远程路径的文件信息。
func (c *SFTPClient) Stat(p string) (os.FileInfo, error) {
	return c.client.Stat(p)
}

// Open 打开远程文件用于读取。
func (c *SFTPClient) Open(p string) (*sftp.File, error) {
	return c.client.Open(p)
}

// Create 创建或截断远程文件用于写入。
func (c *SFTPClient) Create(p string) (*sftp.File, error) {
	return c.client.Create(p)
}

// Remove 删除远程文件（用于清理上传失败留下的残缺文件）。
func (c *SFTPClient) Remove(p string) error {
	return c.client.Remove(p)
}
