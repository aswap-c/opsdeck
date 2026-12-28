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
	DeployPending = "pending"
	DeployRunning = "running"
	DeploySuccess = "success"
	DeployPartial = "partial"
	DeployFailed  = "failed"
	DeploySkipped = "skipped"
)

const (
	DeployTypeShell   = "shell"
	DeployTypeCompose = "docker-compose"
)

// Docker Compose 模板支持的操作。
const (
	ComposeActionUp      = "up"       // up -d
	ComposeActionUpBuild = "up_build" // up -d --build
	ComposeActionPullUp  = "pull_up"  // pull && up -d
	ComposeActionUpForce = "up_force" // up -d --force-recreate
	ComposeActionRestart = "restart"  // restart
	ComposeActionDown    = "down"     // down
)

// Compose 模板挂载类型：目录挂载会在部署前创建宿主机目录，文件挂载会把模板文件写入宿主机目标路径。
const (
	ComposeMountDir  = "dir"
	ComposeMountFile = "file"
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

// 主机资产的授权操作位。管理员不受这些规则限制。
const (
	HostActionView = 1 << iota
	HostActionList
	HostActionCreate
	HostActionUpdate
	HostActionDelete
	HostActionConnect
	HostActionExecute
)

type HostGrant struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	UserGroupID uint       `gorm:"not null;index" json:"user_group_id"`
	UserID      uint       `gorm:"index" json:"user_id"`
	TargetType  string     `gorm:"size:16;not null" json:"target_type"`
	TargetID    uint       `gorm:"not null" json:"target_id"`
	Actions     int        `gorm:"not null" json:"actions"`
	Enabled     bool       `gorm:"default:true" json:"enabled"`
	ExpiresAt   *time.Time `json:"expires_at"`
	Remark      string     `gorm:"size:255" json:"remark"`
	CreatedBy   string     `gorm:"size:64" json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	GroupName   string     `gorm:"-" json:"group_name"`
	Username    string     `gorm:"-" json:"username"`
	TargetName  string     `gorm:"-" json:"target_name"`
	ActionNames []string   `gorm:"-" json:"action_names"`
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

// DeployStep 部署模板中的一个步骤。
type DeployStep struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}

// ComposeMount 是 Docker Compose 模板的挂载配置。
// HostPath 支持绝对路径（如 /data/nginx/html）或相对远程工作目录的路径（如 ./html）；
// 挂载会通过系统生成的 override 文件注入到 Service 对应的 Compose 服务。
// 文件挂载的 SourceFile 可为空：为空时直接挂载宿主机上已存在的文件，非空时先把对应模板文件写入 HostPath。
type ComposeMount struct {
	Kind          string `json:"kind"`
	Service       string `json:"service"`
	HostPath      string `json:"host_path"`
	ContainerPath string `json:"container_path"`
	ReadOnly      bool   `json:"read_only"`
	SourceFile    string `json:"source_file,omitempty"`
}

// DeployTemplate 一键部署模板。Type 为 shell 或 docker-compose；
// StepsJSON 为 []DeployStep 的 JSON 字符串（docker-compose 类型为空）。
// docker-compose 类型使用 ComposeAction（操作）、ComposeProject（-p 项目名，留空默认 opsdeck-<ID>）、
// ComposeFile（主 Compose 文件名，留空自动识别）与 ComposeExtraArgs（附加到子命令末尾的参数）。
type DeployTemplate struct {
	ID                uint             `gorm:"primaryKey" json:"id"`
	Name              string           `gorm:"uniqueIndex;size:128;not null" json:"name"`
	Description       string           `gorm:"size:255" json:"description"`
	Type              string           `gorm:"size:32;default:shell" json:"type"`
	WorkDir           string           `gorm:"size:255" json:"work_dir"`
	ComposeAction     string           `gorm:"size:32" json:"compose_action"`
	ComposeProject    string           `gorm:"size:64" json:"compose_project"`
	ComposeFile       string           `gorm:"size:255" json:"compose_file"`
	ComposeExtraArgs  string           `gorm:"size:255" json:"compose_extra_args"`
	ComposeMountsJSON string           `gorm:"column:compose_mounts;type:text" json:"-"`
	ComposeMounts     []ComposeMount   `gorm:"-" json:"compose_mounts"`
	StepsJSON         string           `gorm:"column:steps;type:text" json:"-"`
	Steps             []DeployStep     `gorm:"-" json:"steps"`
	StepCount         int              `gorm:"-" json:"step_count"`
	Files             []DeployFileMeta `gorm:"-" json:"files"`
	Operator          string           `gorm:"size:64" json:"operator"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
}

// DeployFileMeta 是部署模板附带文件的元数据（不包含文件内容）。
type DeployFileMeta struct {
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`
}

// DeployTemplateFile 是部署模板附带的上传文件，内容以 BLOB 存入 SQLite。
type DeployTemplateFile struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	TemplateID uint      `gorm:"index;not null" json:"template_id"`
	Name       string    `gorm:"size:255;not null;index" json:"name"`
	Size       int64     `json:"size"`
	SHA256     string    `gorm:"size:64" json:"sha256"`
	Content    []byte    `gorm:"type:blob" json:"-"`
	CreatedAt  time.Time `json:"created_at"`
}

// DeployStepResult 单台主机上某个部署步骤的执行结果。
type DeployStepResult struct {
	Name       string `json:"name"`
	Command    string `json:"command"`
	Status     string `json:"status"`
	Output     string `json:"output,omitempty"`
	ExitCode   int    `json:"exit_code"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	Success    bool   `json:"success"`
}

// DeployHostResult 单台主机的部署结果，Steps 按模板顺序排列。
type DeployHostResult struct {
	HostID     uint               `json:"host_id"`
	HostName   string             `json:"host_name"`
	IP         string             `json:"ip"`
	WorkDir    string             `json:"work_dir,omitempty"`
	Status     string             `json:"status"`
	Success    bool               `json:"success"`
	Error      string             `json:"error,omitempty"`
	Steps      []DeployStepResult `json:"steps"`
	DurationMs int64              `json:"duration_ms"`
}

// DeployRun 一次一键部署记录。ResultsJSON 为 []DeployHostResult 的 JSON 字符串。
type DeployRun struct {
	ID           uint               `gorm:"primaryKey" json:"id"`
	TemplateID   uint               `gorm:"index" json:"template_id"`
	TemplateName string             `gorm:"size:128" json:"template_name"`
	HostIDs      string             `gorm:"type:text" json:"-"`
	Total        int                `json:"total"`
	SuccessCount int                `json:"success_count"`
	FailCount    int                `json:"fail_count"`
	Status       string             `gorm:"size:16;default:running;index" json:"status"`
	Operator     string             `gorm:"size:64" json:"operator"`
	ResultsJSON  string             `gorm:"column:results;type:text" json:"-"`
	Results      []DeployHostResult `gorm:"-" json:"results,omitempty"`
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
