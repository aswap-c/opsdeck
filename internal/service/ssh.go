package service

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"

	"opsplatform/internal/model"
	"opsplatform/internal/security"
)

// CmdOutcome 是单次 SSH 命令执行的结果。
type CmdOutcome struct {
	Output   string
	ExitCode int
	Err      string
	Success  bool
}

func hostAuth(host *model.Host, key []byte) ([]ssh.AuthMethod, error) {
	if host.AuthType == model.AuthKey {
		plain, err := security.Decrypt(key, host.PrivateKey)
		if err != nil {
			return nil, fmt.Errorf("私钥解密失败: %v", err)
		}
		if strings.TrimSpace(plain) == "" {
			return nil, errors.New("未配置登录私钥")
		}
		signer, err := ssh.ParsePrivateKey([]byte(plain))
		if err != nil {
			return nil, errors.New("解析私钥失败（暂不支持带口令的私钥）")
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	}

	plain, err := security.Decrypt(key, host.Password)
	if err != nil {
		return nil, fmt.Errorf("密码解密失败: %v", err)
	}
	if plain == "" {
		return nil, errors.New("未配置登录密码")
	}
	return []ssh.AuthMethod{ssh.Password(plain)}, nil
}

func buildSSHClientConfig(host *model.Host, key []byte, timeout time.Duration) (*ssh.ClientConfig, error) {
	if strings.TrimSpace(host.IP) == "" {
		return nil, errors.New("主机 IP 为空")
	}
	auths, err := hostAuth(host, key)
	if err != nil {
		return nil, err
	}
	return &ssh.ClientConfig{
		User:            host.Username,
		Auth:            auths,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         timeout,
	}, nil
}

func hostAddress(host *model.Host) string {
	port := host.Port
	if port <= 0 {
		port = 22
	}
	return net.JoinHostPort(host.IP, strconv.Itoa(port))
}

// DialHost 直接连接目标主机（不经过跳板机），使用主机保存的凭据建立 SSH 连接。
func DialHost(host *model.Host, key []byte, timeout time.Duration) (*ssh.Client, error) {
	cfg, err := buildSSHClientConfig(host, key, timeout)
	if err != nil {
		return nil, err
	}
	client, err := ssh.Dial("tcp", hostAddress(host), cfg)
	if err != nil {
		return nil, fmt.Errorf("SSH 连接失败: %v", err)
	}
	return client, nil
}

// MaxJumpDepth 是主机跳板机链的最大层级（最多经过 5 台跳板机）。
const MaxJumpDepth = 5

// JumpRouteContext 是一次连接或列表查询时加载的跳板路由解析上下文（仅包含已启用的路由）。
type JumpRouteContext struct {
	Routes      []model.JumpRoute
	GroupByName map[string]*model.HostGroup
	GroupByID   map[uint]*model.HostGroup
}

// LoadJumpRouteContext 加载所有启用的跳板路由与分组索引。
func LoadJumpRouteContext(db *gorm.DB) (*JumpRouteContext, error) {
	ctx := &JumpRouteContext{
		Routes:      make([]model.JumpRoute, 0),
		GroupByName: make(map[string]*model.HostGroup),
		GroupByID:   make(map[uint]*model.HostGroup),
	}
	if db == nil {
		return ctx, nil
	}
	if err := db.Where("enabled = ?", true).Order("id ASC").Find(&ctx.Routes).Error; err != nil {
		return nil, err
	}
	var groups []model.HostGroup
	if err := db.Find(&groups).Error; err != nil {
		return nil, err
	}
	for i := range groups {
		g := &groups[i]
		ctx.GroupByName[g.Name] = g
		ctx.GroupByID[g.ID] = g
	}
	return ctx, nil
}

// GroupChain 返回分组及其父分组链（从自身到根分组）。
func (c *JumpRouteContext) GroupChain(groupName string) []string {
	out := make([]string, 0)
	cur := strings.TrimSpace(groupName)
	seen := map[string]bool{}
	for cur != "" && !seen[cur] && len(out) < 32 {
		seen[cur] = true
		out = append(out, cur)
		g, ok := c.GroupByName[cur]
		if !ok || g.ParentID == nil || *g.ParentID == 0 {
			break
		}
		parent, ok := c.GroupByID[*g.ParentID]
		if !ok {
			break
		}
		cur = parent.Name
	}
	return out
}

// Match 返回主机命中的跳板路由（仅应包含已启用的路由）。
// 优先级：主机路由 > 分组路由（从主机所在分组沿父分组向上查找，越具体越优先）> 网段路由（最长前缀优先，同前缀取先创建者）。
func (c *JumpRouteContext) Match(host *model.Host) *model.JumpRoute {
	if c == nil || host == nil {
		return nil
	}
	if host.ID > 0 {
		hostKey := strconv.FormatUint(uint64(host.ID), 10)
		for i := range c.Routes {
			r := &c.Routes[i]
			if r.TargetType == model.JumpTargetHost && r.TargetValue == hostKey {
				return r
			}
		}
	}
	groupRoutes := make(map[string]*model.JumpRoute)
	for i := range c.Routes {
		r := &c.Routes[i]
		if r.TargetType == model.JumpTargetGroup {
			if _, ok := groupRoutes[r.TargetValue]; !ok {
				groupRoutes[r.TargetValue] = r
			}
		}
	}
	for _, name := range c.GroupChain(host.GroupName) {
		if r, ok := groupRoutes[name]; ok {
			return r
		}
	}
	ip := net.ParseIP(strings.TrimSpace(host.IP))
	if ip != nil {
		var best *model.JumpRoute
		bestBits := -1
		for i := range c.Routes {
			r := &c.Routes[i]
			if r.TargetType != model.JumpTargetCIDR {
				continue
			}
			_, network, err := net.ParseCIDR(r.TargetValue)
			if err != nil || !network.Contains(ip) {
				continue
			}
			bits, _ := network.Mask.Size()
			if bits > bestBits {
				bestBits = bits
				best = r
			}
		}
		return best
	}
	return nil
}

// HostDialer 按跳板路由建立 SSH 连接；未命中任何路由时等价于直连。
// 连接目标主机时通过跳板机 SSH 连接的 direct-tcpip 通道建立隧道（相当于 ProxyJump），
// 关闭返回的 *ssh.Client 会一并关闭上游跳板机连接链。
type HostDialer struct {
	db  *gorm.DB
	key []byte
}

func NewHostDialer(db *gorm.DB, key []byte) *HostDialer {
	return &HostDialer{db: db, key: key}
}

// chainConn 在关闭隧道连接时一并关闭上游跳板机的 SSH 连接链。
type chainConn struct {
	net.Conn
	closers []io.Closer
}

func (c *chainConn) Close() error {
	err := c.Conn.Close()
	for i := len(c.closers) - 1; i >= 0; i-- {
		if c.closers[i] != nil {
			_ = c.closers[i].Close()
		}
	}
	return err
}

func (d *HostDialer) Dial(host *model.Host, timeout time.Duration) (*ssh.Client, error) {
	client, err := d.dial(host, timeout, map[uint]bool{}, 0)
	if err != nil {
		return nil, err
	}
	d.detectAndSaveHostOS(host, client)
	return client, nil
}

// ResolveJumpHost 返回主机命中的跳板机与路由（兼容尚未迁移的旧版 host.JumpHostID 字段）。
func (d *HostDialer) ResolveJumpHost(host *model.Host) (*model.Host, *model.JumpRoute, error) {
	if d.db == nil {
		return nil, nil, nil
	}
	ctx, err := LoadJumpRouteContext(d.db)
	if err != nil {
		return nil, nil, fmt.Errorf("加载跳板路由失败: %v", err)
	}
	route := ctx.Match(host)
	if route != nil {
		var jump model.Host
		if err := d.db.First(&jump, route.JumpHostID).Error; err != nil {
			return nil, nil, fmt.Errorf("跳板路由「%s」指向的跳板机不存在（ID %d）", route.Name, route.JumpHostID)
		}
		return &jump, route, nil
	}
	if host.JumpHostID != nil && *host.JumpHostID > 0 {
		var jump model.Host
		if err := d.db.First(&jump, *host.JumpHostID).Error; err != nil {
			return nil, nil, fmt.Errorf("跳板机不存在（ID %d）", *host.JumpHostID)
		}
		return &jump, nil, nil
	}
	return nil, nil, nil
}

func (d *HostDialer) dial(host *model.Host, timeout time.Duration, visited map[uint]bool, depth int) (*ssh.Client, error) {
	if host == nil {
		return nil, errors.New("主机不存在")
	}
	// 主机绑定资产账号时，以账号中的登录用户、认证方式与凭据建立连接。
	if err := ResolveHostCredentials(d.db, host); err != nil {
		return nil, err
	}
	if host.ID > 0 {
		if visited[host.ID] {
			return nil, errors.New("跳板路由存在循环引用")
		}
		visited[host.ID] = true
	}
	jumpHost, _, err := d.ResolveJumpHost(host)
	if err != nil {
		return nil, err
	}
	if jumpHost == nil {
		return DialHost(host, d.key, timeout)
	}
	if depth >= MaxJumpDepth {
		return nil, fmt.Errorf("跳板层级过深（最多 %d 级）", MaxJumpDepth)
	}
	if jumpHost.ID > 0 && visited[jumpHost.ID] {
		return nil, errors.New("跳板路由存在循环引用")
	}
	jumpClient, err := d.dial(jumpHost, timeout, visited, depth+1)
	if err != nil {
		return nil, fmt.Errorf("连接跳板机「%s」失败: %v", jumpHost.Name, err)
	}

	cfg, err := buildSSHClientConfig(host, d.key, timeout)
	if err != nil {
		_ = jumpClient.Close()
		return nil, err
	}
	targetAddr := hostAddress(host)

	type dialResult struct {
		conn net.Conn
		err  error
	}
	ch := make(chan dialResult, 1)
	go func() {
		conn, err := jumpClient.Dial("tcp", targetAddr)
		ch <- dialResult{conn: conn, err: err}
	}()
	var tunnel net.Conn
	select {
	case r := <-ch:
		if r.err != nil {
			_ = jumpClient.Close()
			return nil, fmt.Errorf("经跳板机「%s」连接目标主机失败: %v", jumpHost.Name, r.err)
		}
		tunnel = r.conn
	case <-time.After(timeout):
		_ = jumpClient.Close()
		return nil, fmt.Errorf("经跳板机「%s」连接目标主机超时（%s）", jumpHost.Name, timeout)
	}

	conn := &chainConn{Conn: tunnel, closers: []io.Closer{jumpClient}}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	cc, chans, reqs, err := ssh.NewClientConn(conn, targetAddr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("SSH 连接失败: %v", err)
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(cc, chans, reqs), nil
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// RunCommand 在单台主机上执行一条命令（自动按主机的跳板机配置建立连接）。
// 非零退出码不算传输错误，Error 为空、Success 为 false。
func (d *HostDialer) RunCommand(host *model.Host, command string, timeout time.Duration) CmdOutcome {
	dialTimeout := 10 * time.Second
	if timeout < dialTimeout {
		dialTimeout = timeout
	}
	client, err := d.Dial(host, dialTimeout)
	if err != nil {
		return CmdOutcome{ExitCode: -1, Err: err.Error()}
	}
	defer client.Close()
	return RunCommandWithClient(client, command, timeout)
}

// RunCommandWithClient 复用已建立的 SSH 连接执行一条命令。
func RunCommandWithClient(client *ssh.Client, command string, timeout time.Duration) CmdOutcome {
	session, err := client.NewSession()
	if err != nil {
		return CmdOutcome{ExitCode: -1, Err: "创建 SSH 会话失败: " + err.Error()}
	}
	defer session.Close()

	out := &syncBuffer{}
	session.Stdout = out
	session.Stderr = out

	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()

	select {
	case err := <-done:
		oc := CmdOutcome{Output: strings.TrimRight(out.String(), "\n")}
		if err == nil {
			oc.Success = true
			return oc
		}
		var exitErr *ssh.ExitError
		if errors.As(err, &exitErr) {
			oc.ExitCode = exitErr.ExitStatus()
			return oc
		}
		oc.ExitCode = -1
		oc.Err = err.Error()
		return oc
	case <-time.After(timeout):
		_ = session.Close()
		return CmdOutcome{
			Output:   strings.TrimRight(out.String(), "\n"),
			ExitCode: -1,
			Err:      fmt.Sprintf("执行超时（%s）", timeout),
		}
	}
}
