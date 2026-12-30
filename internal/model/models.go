package model

import "time"

const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

const (
	HostOnline  = "online"
	HostOffline = "offline"
	HostUnknown = "unknown"
)

const (
	ExecRunning = "running"
	ExecSuccess = "success"
	ExecPartial = "partial"
	ExecFailed  = "failed"
)

const (
	AuthPassword = "password"
	AuthKey      = "key"
)

// 主机连接协议。
const (
	ProtocolSSH = "ssh"
	ProtocolRDP = "rdp"
)

const (
	ScriptStatusPending = "pending"
	ScriptStatusRunning = "running"
	ScriptStatusSuccess = "success"
	ScriptStatusPartial = "partial"
	ScriptStatusFailed  = "failed"
	ScriptStatusSkipped = "skipped"
)

// 脚本解释器：auto 时按脚本首行 shebang 识别，未写 shebang 默认使用 bash。
const (
	ScriptInterpreterAuto   = "auto"
	ScriptInterpreterBash   = "bash"
	ScriptInterpreterSh     = "sh"
	ScriptInterpreterPython = "python3"
)

// User 平台登录用户。密码只保存 bcrypt 哈希，不参与 JSON 序列化。
type User struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Username    string    `gorm:"uniqueIndex;size:64;not null" json:"username"`
	Password    string    `gorm:"size:255;not null" json:"-"`
	DisplayName string    `gorm:"size:64" json:"display_name"`
	Role        string    `gorm:"size:16;default:operator" json:"role"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// UserGroup 用户组，用于后续按组分配权限；成员关系支持一个用户加入多个组。
type UserGroup struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"uniqueIndex;size:64;not null" json:"name"`
	Description string    `gorm:"size:255" json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type UserGroupMember struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	GroupID   uint      `gorm:"not null;index;uniqueIndex:idx_user_group_member_pair" json:"group_id"`
	UserID    uint      `gorm:"not null;index;uniqueIndex:idx_user_group_member_pair" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

// AssetAccount 可复用的资产登录账号（登录用户 + 密码/私钥），可被多台主机引用。
// 凭据使用 AES-GCM 加密后落库；主机绑定账号后连接时以账号中的凭据为准。
type AssetAccount struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Name       string    `gorm:"uniqueIndex;size:128;not null" json:"name"`
	Username   string    `gorm:"size:64;not null" json:"username"`
	AuthType   string    `gorm:"size:16;default:password" json:"auth_type"`
	Password   string    `gorm:"type:text" json:"-"`
	PrivateKey string    `gorm:"type:text" json:"-"`
	Remark     string    `gorm:"size:255" json:"remark"`
	HostCount  int64     `gorm:"-" json:"host_count"`
	HasSecret  bool      `gorm:"-" json:"has_secret"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Host 被管理的主机资产。登录密码/私钥使用 AES-GCM 加密后落库。
// 当 AccountID 指向资产账号时，连接使用该账号的登录用户、认证方式与凭据，主机自身凭据字段为空。
type Host struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	Name          string     `gorm:"size:128;not null" json:"name"`
	IP            string     `gorm:"size:128;not null;index" json:"ip"`
	Port          int        `gorm:"default:22" json:"port"`
	Username      string     `gorm:"size:64;not null" json:"username"`
	Protocol      string     `gorm:"size:16;default:ssh" json:"protocol"`
	AuthType      string     `gorm:"size:16;default:password" json:"auth_type"`
	Password      string     `gorm:"type:text" json:"-"`
	PrivateKey    string     `gorm:"type:text" json:"-"`
	AccountID     *uint      `gorm:"index" json:"account_id"`
	AccountName   string     `gorm:"-" json:"account_name"`
	JumpHostID    *uint      `gorm:"index" json:"-"`
	JumpHostName  string     `gorm:"-" json:"jump_host_name"`
	JumpRouteName string     `gorm:"-" json:"jump_route_name"`
	GroupName     string     `gorm:"size:64;index" json:"group_name"`
	Tags          string     `gorm:"size:255" json:"tags"`
	OS            string     `gorm:"size:64" json:"os"`
	Remark        string     `gorm:"size:255" json:"remark"`
	Status        string     `gorm:"size:16;default:unknown" json:"status"`
	LastSeenAt    *time.Time `json:"last_seen_at"`
	HasSecret     bool       `gorm:"-" json:"has_secret"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// HostGroup 主机分组。主机通过 group_name 关联分组名；分组可独立存在（允许暂时没有主机），
// 并通过 ParentID 支持多级子分组（顶级分组 ParentID 为空）。
type HostGroup struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"uniqueIndex;size:64;not null" json:"name"`
	ParentID  *uint     `gorm:"index" json:"parent_id"`
	CreatedAt time.Time `json:"created_at"`
}

// 跳板路由的目标类型。
const (
	JumpTargetHost  = "host"  // 单台主机
	JumpTargetGroup = "group" // 分组（含子分组）
	JumpTargetCIDR  = "cidr"  // IP 网段（支持单个 IP，自动转为 /32 或 /128）
)

// JumpRoute 跳板路由：为命中的主机指定 SSH 跳板机。
// 匹配优先级：主机路由 > 分组路由（从主机所在分组沿父分组向上查找，越具体越优先）> 网段路由（最长前缀优先）。
type JumpRoute struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Name         string    `gorm:"size:128;not null" json:"name"`
	TargetType   string    `gorm:"size:16;not null" json:"target_type"`
	TargetValue  string    `gorm:"size:255;not null" json:"target_value"`
	JumpHostID   uint      `gorm:"not null;index" json:"jump_host_id"`
	Enabled      bool      `gorm:"default:true" json:"enabled"`
	Remark       string    `gorm:"size:255" json:"remark"`
	Operator     string    `gorm:"size:64" json:"operator"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	JumpHostName string    `gorm:"-" json:"jump_host_name"`
}

// ExecResult 单台主机的命令执行结果。
type ExecResult struct {
	HostID     uint   `json:"host_id"`
	HostName   string `json:"host_name"`
	IP         string `json:"ip"`
	Output     string `json:"output"`
	ExitCode   int    `json:"exit_code"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	Success    bool   `json:"success"`
}

// Execution 一次批量执行记录，Results 为 []ExecResult 的 JSON 字符串。
type Execution struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	Command      string     `gorm:"type:text" json:"command"`
	HostIDs      string     `gorm:"type:text" json:"-"`
	Results      string     `gorm:"type:text" json:"-"`
	Total        int        `json:"total"`
	SuccessCount int        `json:"success_count"`
	FailCount    int        `json:"fail_count"`
	Status       string     `gorm:"size:16;default:running;index" json:"status"`
	Operator     string     `gorm:"size:64" json:"operator"`
	Source       string     `gorm:"size:16;default:manual" json:"source"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

// CronTask 定时任务。TargetType 为 group 时 TargetValue 是分组名；为 hosts 时是主机 ID 列表（逗号分隔）。
type CronTask struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	Name        string     `gorm:"size:128;not null" json:"name"`
	CronExpr    string     `gorm:"size:64;not null" json:"cron_expr"`
	Command     string     `gorm:"type:text;not null" json:"command"`
	TargetType  string     `gorm:"size:16;default:group" json:"target_type"`
	TargetValue string     `gorm:"size:255" json:"target_value"`
	Enabled     bool       `gorm:"default:true" json:"enabled"`
	LastRunAt   *time.Time `json:"last_run_at"`
	LastStatus  string     `gorm:"size:16" json:"last_status"`
	Operator    string     `gorm:"size:64" json:"operator"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ScriptStep 脚本中的一个步骤。只有一个步骤时即「单段脚本」。
type ScriptStep struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// Script 可复用的脚本。StepsJSON 为 []ScriptStep 的 JSON 字符串。
// Interpreter 为 auto 时按脚本首行 shebang 识别，无 shebang 默认 bash。
type Script struct {
	ID          uint         `gorm:"primaryKey" json:"id"`
	Name        string       `gorm:"uniqueIndex;size:128;not null" json:"name"`
	Description string       `gorm:"size:255" json:"description"`
	Interpreter string       `gorm:"size:16;default:auto" json:"interpreter"`
	WorkDir     string       `gorm:"size:255" json:"work_dir"`
	StepsJSON   string       `gorm:"column:steps;type:text" json:"-"`
	Steps       []ScriptStep `gorm:"-" json:"steps"`
	StepCount   int          `gorm:"-" json:"step_count"`
	Operator    string       `gorm:"size:64" json:"operator"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// ScriptStepResult 单台主机上某个脚本步骤的执行结果。
type ScriptStepResult struct {
	Name       string `json:"name"`
	Content    string `json:"content"`
	Status     string `json:"status"`
	Output     string `json:"output,omitempty"`
	ExitCode   int    `json:"exit_code"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	Success    bool   `json:"success"`
}

// ScriptHostResult 单台主机的脚本执行结果，Steps 按脚本顺序排列。
type ScriptHostResult struct {
	HostID     uint               `json:"host_id"`
	HostName   string             `json:"host_name"`
	IP         string             `json:"ip"`
	WorkDir    string             `json:"work_dir,omitempty"`
	Status     string             `json:"status"`
	Success    bool               `json:"success"`
	Error      string             `json:"error,omitempty"`
	Steps      []ScriptStepResult `json:"steps"`
	DurationMs int64              `json:"duration_ms"`
}

// ScriptRun 一次脚本执行记录。ResultsJSON 为 []ScriptHostResult 的 JSON 字符串。
type ScriptRun struct {
	ID           uint               `gorm:"primaryKey" json:"id"`
	ScriptID     uint               `gorm:"index" json:"script_id"`
	ScriptName   string             `gorm:"size:128" json:"script_name"`
	HostIDs      string             `gorm:"type:text" json:"-"`
	Total        int                `json:"total"`
	SuccessCount int                `json:"success_count"`
	FailCount    int                `json:"fail_count"`
	Status       string             `gorm:"size:16;default:running;index" json:"status"`
	Operator     string             `gorm:"size:64" json:"operator"`
	ResultsJSON  string             `gorm:"column:results;type:text" json:"-"`
	Results      []ScriptHostResult `gorm:"-" json:"results,omitempty"`
	StartedAt    time.Time          `json:"started_at"`
	FinishedAt   *time.Time         `json:"finished_at"`
	CreatedAt    time.Time          `json:"created_at"`
}

// TerminalCommand 是终端会话中识别到的一条命令行。
type TerminalCommand struct {
	At      time.Time `json:"at"`
	Command string    `json:"command"`
}

// TerminalSession 是一次连接会话的操作记录。
// Protocol 为 ssh 时记录 Web 终端的命令与输出；为 rdp 时记录远程桌面会话元数据与录像。
type TerminalSession struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	Protocol     string     `gorm:"size:16;default:'ssh';index" json:"protocol"`
	HostID       uint       `gorm:"index" json:"host_id"`
	HostName     string     `gorm:"size:128" json:"host_name"`
	IP           string     `gorm:"size:128" json:"ip"`
	HostUser     string     `gorm:"size:64" json:"host_user"`
	Operator     string     `gorm:"size:64;index" json:"operator"`
	Status       string     `gorm:"size:16;default:running;index" json:"status"`
	CommandCount int        `json:"command_count"`
	CommandsJSON string     `gorm:"type:text" json:"-"`
	OutputData   string     `gorm:"type:text" json:"-"`
	Truncated    bool       `json:"truncated"`
	StartedAt    time.Time  `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at"`
	CreatedAt    time.Time  `json:"created_at"`
	// 以下字段仅用于 RDP 远程桌面会话。
	Resolution       string `gorm:"size:32" json:"resolution"`
	VideoMime        string `gorm:"size:64" json:"video_mime"`
	VideoSize        int64  `json:"video_size"`
	VideoTruncated   bool   `json:"video_truncated"`
	DisconnectReason string `gorm:"size:255" json:"disconnect_reason"`
	// SessionRef 是前端为 RDP 会话生成的唯一标识，用于代理连接结束时兜底结束记录。
	SessionRef string `gorm:"size:64;index" json:"-"`
}

// RdpVideoChunk 是一次 RDP 会话录像的一个分片，按 seq 顺序拼接后为完整 WebM/MP4 视频。
type RdpVideoChunk struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	SessionID uint      `gorm:"index;uniqueIndex:idx_rdp_chunk_session_seq" json:"session_id"`
	Seq       int       `gorm:"uniqueIndex:idx_rdp_chunk_session_seq" json:"seq"`
	Size      int       `json:"size"`
	Data      []byte    `gorm:"type:blob" json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

// SystemSetting 系统设置键值对。
type SystemSetting struct {
	Key       string    `gorm:"primaryKey;size:64" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AuditLog 操作审计日志。
type AuditLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Username  string    `gorm:"size:64;index" json:"username"`
	Action    string    `gorm:"size:64" json:"action"`
	Target    string    `gorm:"size:255" json:"target"`
	Detail    string    `gorm:"type:text" json:"detail"`
	IP        string    `gorm:"size:64" json:"ip"`
	CreatedAt time.Time `json:"created_at"`
}

// 插件类型。
const (
	PluginTypeRemote = "remote"
	PluginTypeLocal  = "local"
)

// Plugin 已安装的扩展插件。ManifestJSON 保存规范化后的 plugin.json 清单。
type Plugin struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Key          string    `gorm:"uniqueIndex;size:64;not null" json:"key"`
	Name         string    `gorm:"size:128;not null" json:"name"`
	Version      string    `gorm:"size:32" json:"version"`
	Description  string    `gorm:"size:500" json:"description"`
	Author       string    `gorm:"size:128" json:"author"`
	Icon         string    `gorm:"size:32" json:"icon"`
	Type         string    `gorm:"size:16;not null;default:remote" json:"type"`
	ManifestJSON string    `gorm:"type:text" json:"-"`
	Enabled      bool      `gorm:"default:true" json:"enabled"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// PluginRun 插件动作的一次执行记录。
type PluginRun struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	PluginID     uint       `gorm:"index" json:"plugin_id"`
	PluginKey    string     `gorm:"size:64;index" json:"plugin_key"`
	PluginName   string     `gorm:"size:128" json:"plugin_name"`
	ActionID     string     `gorm:"size:64" json:"action_id"`
	ActionName   string     `gorm:"size:128" json:"action_name"`
	Operator     string     `gorm:"size:64;index" json:"operator"`
	ParamsJSON   string     `gorm:"type:text" json:"-"`
	Status       string     `gorm:"size:16;index" json:"status"`
	HostCount    int        `json:"host_count"`
	SuccessCount int        `json:"success_count"`
	ResultsJSON  string     `gorm:"type:text" json:"-"`
	StartedAt    time.Time  `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at"`
	CreatedAt    time.Time  `json:"created_at"`
}
