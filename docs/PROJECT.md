# OpsDeck 项目文档

> 文档版本：2026-12-24
> 对应代码：本仓库当前版本（Go 1.27.5 / 单二进制 + 内嵌前端）

## 1. 项目概述

OpsDeck 是一个单二进制、开箱即用的轻量运维平台，面向中小规模服务器与 Windows 虚拟机的日常运维场景，提供：

- 主机资产（CMDB）与多级分组管理
- 资产账号管理（可复用的主机登录账号与凭据）
- SSH Web 终端、多会话标签页与终端操作记录
- 浏览器内 RDP 远程 Windows 桌面（内置 IronRDP WASM 客户端）
- 一键部署（Shell 多步骤模板、Docker Compose 模板与挂载管理）
- 批量 SSH 执行、定时任务
- SSH 跳板路由（类 ProxyJump，按主机 / 分组 / 网段匹配）
- 主机在线监测、工作台、审计日志、多角色用户管理、系统设置、插件中心（按需安装扩展插件）

设计目标：

1. **部署简单**：后端与前端资源打包为一个静态二进制，默认 SQLite 存储，零外部依赖。
2. **浏览器即可运维**：无需安装 SSH 客户端或远程桌面客户端，打开浏览器即可操作 Linux 与 Windows 主机。
3. **可追溯**：关键操作写入审计日志，Web 终端会话记录命令与终端输出并支持回放。
4. **可容器化**：提供多架构 Dockerfile，可构建 `linux/amd64` 与 `linux/arm64` 镜像。

## 2. 功能模块

| 模块 | 说明 |
| --- | --- |
| 主机资产 | 按分组层级展示主机；支持多级子分组（最多 5 级）、折叠分组、分组内添加主机、分组删除与主机迁移；支持 SSH / RDP 两种协议；SSH 支持密码 / 私钥认证，RDP 使用 Windows 账户密码；凭据 AES-256-GCM 加密存储；支持新增弹窗内测试连接及主机列表一键测试：SSH 走完整登录认证，RDP 通过 NLA/CredSSP（NTLMv2）验证 Windows 账号密码，失败、密码错误或服务器未启用 NLA 都会明确提示 |
| 资产账号 | 集中管理可复用的主机登录账号（账号名称、登录用户、密码 / SSH 私钥、备注）；凭据 AES-256-GCM 加密、页面不回显；主机新增 / 编辑时可绑定资产账号，登录用户与凭据由账号统一提供，支持一账号多主机复用；修改账号后引用主机自动使用最新凭据；显示引用主机数，被引用账号不可删除；RDP 主机只能绑定密码认证账号；写操作记入审计 |
| 跳板路由 | 按主机、分组（含子分组）或 IP/CIDR 网段指定跳板机；优先级：主机 > 分组（子分组优先，沿父级继承）> 网段（最长前缀优先）；跳板机本身支持递归跳板（最多 5 级），保存时校验循环引用与层级；仅作用于 SSH 类功能 |
| Web 终端 | 基于 xterm.js + WebSocket + SSH PTY；左侧主机目录树（仅 SSH 主机，按分组层级、可折叠 / 搜索 / 刷新），点击主机直接连接，支持多主机标签页同时会话；窗口大小同步；终端页内置 SFTP 文件传输（目录浏览、上传多选、下载，单文件上限 1 GiB） |
| 操作记录 | 记录 Web 终端与 RDP 远程桌面会话。Web 终端记录主机、登录用户、平台操作人、起止时间、逐行命令与完整终端输出（含 ANSI 流），支持 xterm 只读回放，单会话输出最多 1 MiB；RDP 记录主机、Windows 用户、平台操作人、起止时间、时长、分辨率、断开原因与浏览器内录制的桌面画面（分片存储，支持视频回放，单会话录像上限 512 MiB）；支持按协议筛选、搜索、详情查看与删除；保存期限可配置并自动清理（含录像分片） |
| RDP 远程桌面 | 浏览器内原生 RDP（内嵌 IronRDP WASM，约 4.9 MiB）；左侧 RDP 主机目录树（仅 RDP 主机，分组层级、折叠 / 搜索 / 刷新）；点击主机自动连接；支持断开 / 重连、分辨率选择（1024×768 至 3840×2160，连接中切换失败自动重连生效）、画布等比自适应窗口、键盘 / 鼠标 / 滚轮输入；支持基于 RDP 剪贴板的文件传输（Ctrl+V 上传、Ctrl+C 下载）；支持本地 ↔ 远程 Windows 双向文本剪贴板同步；通过后端 RDCleanPath WebSocket 代理转发到目标 3389 |
| 一键部署 | 模板类型：`shell`（多步骤命令、`{{dir}}` / `{{file:相对路径}}` 占位符）与 `docker-compose`（Compose 操作、项目名、主 Compose 文件、额外参数、挂载目录 / 文件、自动生成 override 文件）；支持模板文件 / 目录上传；可设置远程部署目录；按主机或分组部署，主机并发、单机步骤顺序执行；实时轮询查看每台主机每步输出、退出码与耗时 |
| 批量执行 | 按主机或分组筛选并勾选目标，最多 16 并发执行 Shell 命令；单条命令超时 60 秒；记录每台主机输出、退出码、耗时，支持执行历史与详情查看 |
| 定时任务 | 标准 5 段 Cron（分 时 日 月 周，使用服务器本地时区）；目标支持分组或主机；支持启用 / 停用、立即执行、查看上次运行状态 |
| 主机监测 | 后台每 30 秒 TCP 探测主机端口（SSH 默认 22，命中跳板路由时经跳板探测；RDP 默认 3389 直接探测），维护在线 / 离线 / 未知状态与最近在线时间 |
| 工作台 | 主机总数 / 在线率 / 今日执行 / 定时任务统计，分组在线情况，最近执行与最近审计 |
| 审计日志 | 记录登录成功 / 失败、主机与分组变更、跳板路由、批量执行、定时任务、部署模板与部署操作、SFTP 上传 / 下载、RDP 代理连接 / 超时、删除操作记录、系统设置修改、用户变更等；支持筛选、分页 |
| 插件中心 | 只负责插件安装、升级、启停与卸载：支持 `.zip`（根目录 `plugin.json` + 可选脚本 / `ui` 管理页面）或仅远程动作的 `.json`；插件启用后在左侧按插件名生成独立目录和功能入口（插件中心归入「系统」目录），声明 `ui.entry` 的插件加载自带单文件 HTML 管理页面，其余插件由平台自动生成通用动作页；`remote` 类型在所选 SSH 主机执行命令（支持跳板路由、参数 Shell 转义、RDP 主机不可选），`local` 类型在平台服务器执行插件包内脚本 / 二进制（仅管理员）；示例插件见 `examples/plugins/` |
| 系统设置 | 仅管理员：操作记录保存时间（0-3650 天，0 = 永久保留；保存时清理 + 每小时自动清理）、会话无操作超时时间（0-1440 分钟，0 = 不限制；对 Web 终端与 RDP 桌面生效，已连接会话数秒内生效）；支持手动立即清理过期记录 |
| 用户与角色 | `admin` 管理员 / `operator` 操作员 / `viewer` 只读成员；JWT 登录（24 小时有效）；支持修改密码、管理员用户管理 |

## 3. 技术架构

### 3.1 技术栈

| 层次 | 技术 |
| --- | --- |
| 后端语言 | Go 1.27.5（`CGO_ENABLED=0` 纯静态编译） |
| HTTP 框架 | Gin v1.12 |
| ORM / 数据库 | GORM v1.31 + `github.com/glebarez/sqlite`（纯 Go SQLite，WAL 模式，单连接） |
| 认证 | `golang-jwt/jwt/v5`（HS256，24h）、`golang.org/x/crypto/bcrypt` |
| 凭据加密 | AES-256-GCM（`internal/security`，密钥由 `OPS_SECRET_KEY` SHA-256 派生） |
| SSH / SFTP | `golang.org/x/crypto/ssh`、`github.com/pkg/sftp` |
| WebSocket | `github.com/gorilla/websocket` |
| 定时调度 | `github.com/robfig/cron/v3` |
| 前端 | 原生 HTML / CSS / JS 单页应用（无构建步骤），`embed` 内嵌；xterm.js 5.5；IronRDP WASM 1.3.0 |
| 容器 | 多阶段 Dockerfile，Alpine 3.22 运行时 |

### 3.2 总体架构

```mermaid
flowchart LR
    Browser["浏览器 SPA<br/>xterm.js / IronRDP WASM"]
    Gin["Gin HTTP + WebSocket<br/>JWT / RBAC 中间件"]
    DB[("SQLite<br/>data/ops.db")]
    Services["Service 层<br/>SSH Dialer / Exec / Deploy / Scheduler / Monitor / Recorder / Settings"]
    SSH["SSH 主机<br/>22 端口 / 自定义端口"]
    Jump["跳板机 SSH<br/>direct-tcpip 隧道"]
    RDP["Windows RDP 主机<br/>3389 端口"]
    Web["内嵌静态资源<br/>web.FS embed"]

    Browser -->|"HTTP /api/*<br/>WS /api/terminal<br/>WS /api/rdp/proxy"| Gin
    Gin --> Services
    Services --> DB
    Gin --> DB
    Gin --> Web
    Services -->|"SSH / SFTP"| SSH
    Services -->|"ProxyJump 隧道"| Jump
    Jump --> SSH
    Gin -->|"RDCleanPath 代理<br/>TCP + X.224 + TLS"| RDP
    Gin -->|"SSH PTY"| SSH
```

### 3.3 关键数据流

#### SSH 跳板路由

1. `HostDialer.Dial(host)` 若主机绑定了资产账号，则先解析账号中的登录用户、认证方式与加密凭据，再读取启用状态的跳板路由与分组树；
2. 按主机 / 分组继承链 / CIDR 最长前缀匹配跳板机；
3. 递归解析跳板机自身路由（最多 5 级，检测循环）；
4. 通过每一级跳板机 SSH 打开 `direct-tcpip` 通道，最终连接到目标主机 SSH 端口；
5. 测试连接、批量执行、定时任务、Web 终端、SFTP、一键部署、主机监测统一复用 `HostDialer`，绑定账号的主机与跳板机均自动使用账号凭据。

#### Web 终端与操作记录

1. 浏览器通过 `/api/terminal?host_id=&token=` 建立 WebSocket；
2. 后端经 `HostDialer` 连接 SSH，申请 PTY 并启动 shell；
3. 启动 `TerminalRecorder` 创建 `terminal_sessions` 记录（`status=running`）；
4. 输入写入 SSH stdin 并交给记录器解析命令；输出通过 `wsWriter` 写回浏览器并记入输出缓冲；
5. 记录器每 800ms 落库一次输出、命令与截断标记；单会话输出上限 1 MiB；
6. 会话结束（用户关闭、shell 退出、超时断开）时 `rec.Stop()` 刷出数据并更新 `status=closed`、`ended_at`；
7. 服务重启或正常关闭时，启动逻辑/关闭逻辑会把残留 `running` 记录标记为 `closed`，避免记录一直停在“进行中”。

#### RDP 远程桌面

1. 前端获取 `/api/hosts/:id/rdp-credentials`（仅 admin/operator，审计“打开远程桌面”）；
2. 动态加载内嵌 `/vendor/ironrdp/rdp_client.js` + `rdp_client_bg.wasm`；
3. 浏览器建立 WebSocket `/api/rdp/proxy?host_id=&token=`（RDCleanPath 协议）；
4. 后端校验主机协议与角色，忽略客户端上报的 destination，强制连接数据库登记的主机 `IP:port`；
5. 后端转发 X.224 协商，完成到 RDP 服务器的 TLS 握手，并把服务器证书链通过 RDCleanPath Response 交回 WASM 客户端；
6. 双向转发 WebSocket 二进制帧 ↔ TLS 连接；
7. 前端在 canvas 渲染远程桌面，绑定键鼠/滚轮输入；分辨率切换优先走 Display Control（`session.resize`），未生效则自动断开并以新分辨率重连；
8. 文本剪贴板同步：WASM 的 `remoteClipboardChangedCallback` 回调远程复制的文本，前端优先通过 `navigator.clipboard.writeText` 写回本机（不再等待本机剪贴板读取）；写回失败会保留待同步内容，在页面重新聚焦 / 可见时重试；剪贴板读写带超时保护，避免未完成的 Promise 卡住后续同步；前端在 RDP 连接期间每 500ms 用 `navigator.clipboard.readText` 轮询本机剪贴板，变化时调用 `session.onClipboardPaste(ClipboardData)` 推送到远程；`forceClipboardUpdateCallback` 在通道就绪时发送当前本机文本；写回远程的文本会记入 `lastLocal` 避免回环；仅支持纯文本，浏览器需处于 HTTPS / localhost 安全上下文并允许剪贴板权限；浏览器要求页面有焦点时才能写剪贴板，复制后若已切走窗口，回到 OpsDeck 页面会自动补写；
9. 通过 CLIPRDR 扩展实现文件传输：上传 = `initiate_file_copy` 写入远程剪贴板后由 Windows 粘贴时按需回传文件内容；下载 = 远程 Ctrl+C 后回调文件列表，前端请求文件大小 / 内容并触发浏览器下载。

#### 一键部署

1. 模板保存步骤、Compose 配置、挂载配置及模板文件（存 SQLite）；
2. 触发部署时解析目标主机（排除 RDP 主机），主机之间并发（最多 16），单台主机内步骤顺序执行；
3. 每台主机经 `HostDialer` 建立 SSH + SFTP，上传模板文件到远程部署目录；
4. Compose 模板按挂载配置创建宿主机目录 / 写入文件挂载源文件，并生成 `docker-compose.opsdeck.yml` override；
5. 执行 shell 步骤或 compose 命令，记录每步输出、退出码、耗时与状态。

## 4. 目录结构

```text
.
├── main.go                      # 入口：配置、DB、调度器、监测、清理器、优雅退出与残留会话清理
├── go.mod / go.sum
├── Makefile                     # run / build / test
├── Dockerfile                   # 多阶段多架构镜像构建
├── .dockerignore
├── README.md                    # 项目说明与快速上手
├── docs/
│   ├── PROJECT.md               # 本文档（项目文档）
│   ├── DEPLOYMENT.md            # 部署文档
│   ├── PLUGIN_STANDARD.md       # OpsDeck 插件标准 v1.1（清单 / 打包 / ui 页面 / 执行契约）
│   └── plugin.schema.json       # 插件清单 JSON Schema（Draft 2020-12）
├── internal/
│   ├── api/                     # Gin 路由与 HTTP / WebSocket 处理器
│   │   ├── router.go            # 路由注册、登录、内嵌静态资源服务
│   │   ├── hosts.go             # 主机 CRUD、主机测试 / 表单连接测试、RDP 凭据接口
│   │   ├── accounts.go          # 资产账号 CRUD（可复用登录凭据）
│   │   ├── groups.go            # 分组新增 / 删除 / 迁移
│   │   ├── jump_routes.go       # 跳板路由 CRUD 与校验
│   │   ├── exec.go              # 批量执行与执行记录
│   │   ├── deploy.go            # 部署模板、模板文件、部署运行接口
│   │   ├── cron.go              # 定时任务接口
│   │   ├── terminal.go          # WebSocket ↔ SSH PTY 桥接、空闲超时监控
│   │   ├── terminal_sessions.go # 操作记录列表 / 详情 / 删除
│   │   ├── rdp_records.go      # RDP 操作记录、录像分片上传与回放
│   │   ├── rdp_proxy.go         # RDCleanPath WebSocket 代理、空闲超时
│   │   ├── session_idle.go      # 会话无操作超时公共判断与测试钩子
│   │   ├── sftp.go              # SFTP 列表 / 上传 / 下载
│   │   ├── dashboard.go         # 工作台汇总
│   │   ├── audit.go             # 审计日志
│   │   ├── settings.go          # 系统设置 / 操作记录清理
│   │   ├── plugins.go           # 插件中心接口（上传 / 列表 / 启停 / 卸载 / 运行 / 运行记录）
│   │   ├── users.go             # 用户管理
│   │   └── helpers.go           # 通用响应、审计、跳板信息填充等
│   ├── auth/jwt.go              # JWT 签发与解析
│   ├── config/config.go         # 环境变量配置
│   ├── database/database.go     # SQLite 初始化、AutoMigrate、旧数据迁移、默认管理员
│   ├── middleware/auth.go       # JWT 认证与角色校验（支持 ?token= 用于 WebSocket）
│   ├── model/models.go          # 全部 GORM 数据模型
│   ├── security/crypto.go       # AES-256-GCM 加解密
│   └── service/
│       ├── ssh.go               # SSH 认证、HostDialer 与跳板路由解析
│       ├── account.go           # 资产账号凭据解析与主机账号信息填充
│       ├── exec.go              # 并发批量执行
│       ├── deploy.go            # 部署执行、Compose 配置 / 挂载 / override 生成
│       ├── sftp.go              # SFTP 会话与文件操作
│       ├── terminal_record.go   # 终端记录器、命令解析、残留会话清理
│       ├── scheduler.go         # Cron 调度与任务执行
│       ├── monitor.go           # 主机在线探测
│       ├── rdp_check.go         # RDP 测试连接：X.224 / TLS / NLA（CredSSP + NTLMv2）账号密码验证
│       ├── settings.go          # 系统设置读写、操作记录清理、会话超时读取
│       ├── plugin.go            # 插件包解析、安装 / 卸载、远程 / 本地动作执行
│       └── record_cleaner.go    # 操作记录定时清理
├── examples/plugins/            # 插件示例（disk-check.json、local-demo/、esxi-manager/ ESXi 管理本地插件）
└── web/                         # 内嵌前端
    ├── embed.go                 # //go:embed index.html app.js style.css vendor
    ├── index.html
    ├── app.js                   # 单页应用全部页面与交互逻辑
    ├── style.css
    └── vendor/                  # xterm.js / FitAddon / IronRDP WASM（本地内嵌，无 CDN）
```

## 5. 数据模型

存储为单个 SQLite 文件（默认 `data/ops.db`，WAL 模式），启动时由 GORM AutoMigrate 自动建表 / 增量迁移。

| 表 / 模型 | 关键字段 | 说明 |
| --- | --- | --- |
| `users` (`User`) | `id`, `username`(unique), `password`(bcrypt), `display_name`, `role` | 平台用户；角色 admin / operator / viewer |
| `hosts` (`Host`) | `id`, `name`, `ip`, `port`, `username`, `protocol`(ssh/rdp), `auth_type`(password/key), `password`(AES 密文), `private_key`(AES 密文), `account_id`, `group_name`, `tags`, `os`, `remark`, `status`, `last_seen_at` | 主机资产；`protocol` 默认 ssh；RDP 主机固定密码认证、默认端口 3389；旧数据启动时补齐 protocol；`account_id` 指向资产账号时连接使用账号凭据（主机自身 `password` / `private_key` 为空） |
| `asset_accounts` (`AssetAccount`) | `id`, `name`(unique), `username`, `auth_type`(password/key), `password`(AES 密文), `private_key`(AES 密文), `remark` | 可复用的资产登录账号；可被多台主机通过 `hosts.account_id` 引用；列表返回 `host_count`；被主机引用时禁止删除，被 RDP 主机引用时禁止切换为私钥认证 |
| `host_groups` (`HostGroup`) | `id`, `name`, `parent_id` | 多级分组（最多 5 级） |
| `jump_routes` (`JumpRoute`) | `id`, `name`, `target_type`(host/group/cidr), `target_value`, `jump_host_id`, `enabled`, `remark` | SSH 跳板路由 |
| `executions` (`Execution`) | `id`, `command`, `host_ids`, `status`, `success_count`, `total`, `operator`, `source`, `results_json`, 时间 | 批量执行 / 定时任务执行记录 |
| `cron_tasks` (`CronTask`) | `id`, `name`, `cron_expr`, `command`, `target_type`, `target_value`, `enabled`, `last_run_at`, `last_status`, `operator` | 定时任务 |
| `deploy_templates` (`DeployTemplate`) | `id`, `name`, `description`, `type`(shell/docker-compose), `work_dir`, `steps_json`, `compose_action`, `compose_project`, `compose_file`, `compose_extra_args`, `compose_mounts_json` | 部署模板 |
| `deploy_template_files` (`DeployTemplateFile`) | `id`, `template_id`, `name`, `path`, `size`, `content` | 模板文件内容（存 SQLite） |
| `deploy_runs` (`DeployRun`) | `id`, `template_id`, `template_name`, `status`, `operator`, `host_results_json`, `host_ids`, `total`, `success_count`, 时间 | 部署运行记录 |
| `terminal_sessions` (`TerminalSession`) | `id`, `protocol`(ssh/rdp), `host_id`, `host_name`, `ip`, `host_user`, `operator`, `status`(running/closed), `command_count`, `commands_json`, `output_data`, `truncated`, `started_at`, `ended_at`, `resolution`, `video_mime`, `video_size`, `video_truncated`, `disconnect_reason`, `session_ref` | Web 终端与 RDP 操作记录 |
| `rdp_video_chunks` (`RdpVideoChunk`) | `id`, `session_id`, `seq`, `size`, `data`(BLOB), `created_at` | RDP 会话录像分片，按 `seq` 顺序拼接回放 |
| `system_settings` (`SystemSetting`) | `key`(PK), `value`, `updated_at` | 系统设置键值：`operation_record_retention_days`、`session_idle_timeout_minutes` |
| `plugins` (`Plugin`) | `id`, `key`(unique), `name`, `version`, `description`, `author`, `icon`, `type`(remote/local), `manifest_json`, `enabled`, 时间 | 已安装插件；`key` 即清单中的插件 `id`，同 key 上传视为升级 |
| `plugin_runs` (`PluginRun`) | `id`, `plugin_id`, `plugin_key`, `plugin_name`, `action_id`, `action_name`, `operator`, `params_json`, `status`, `host_count`, `success_count`, `results_json`, `started_at`, `ended_at`, `created_at` | 插件动作执行记录与结果 |
| `audit_logs` (`AuditLog`) | `id`, `username`, `action`, `target`, `detail`, `ip`, `created_at` | 审计日志 |

## 6. API 设计

- 统一前缀：`/api`
- 除 `/api/health`、`/api/auth/login` 外均需 `Authorization: Bearer <JWT>`
- WebSocket 接口支持查询参数 `?token=<JWT>`（浏览器 WebSocket 无法自定义 Header）
- 角色：`viewer` 只读；`operator` 可执行运维操作；`admin` 额外管理用户与系统设置

### 6.1 认证与用户

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/health` | 公开 | 健康检查，返回 `{status, time}` |
| POST | `/api/auth/login` | 公开 | 登录，返回 JWT、过期时间与用户信息 |
| GET | `/api/auth/me` | 登录 | 当前用户信息 |
| POST | `/api/auth/password` | 登录 | 修改本人密码 |
| GET/POST | `/api/users` | admin | 用户列表 / 新建 |
| PUT/DELETE | `/api/users/:id` | admin | 编辑 / 删除用户 |

### 6.2 主机、分组与跳板

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET/POST | `/api/hosts` | 登录 / operator+ | 主机列表（`search` / `group`；返回 `account_id` / `account_name`）/ 新增（`protocol` 为 ssh 或 rdp；可选 `account_id` 绑定资产账号，绑定后无需填写凭据） |
| GET | `/api/hosts/:id` | 登录 | 主机详情 |
| PUT/DELETE | `/api/hosts/:id` | operator+ | 编辑（`account_id=0` 解绑并改用手动凭据）/ 删除主机 |
| POST | `/api/hosts/:id/test` | operator+ | 测试已保存主机（SSH 登录测试 / RDP 通过 NLA/CredSSP 验证账号密码） |
| POST | `/api/host-check` | operator+ | 用表单未保存信息测试连接（不写库；可选 `account_id` 使用账号凭据；RDP 通过 NLA/CredSSP 验证账号密码，编辑已有主机且密码留空时复用已保存凭据） |
| GET/POST | `/api/accounts` | 登录 / operator+ | 资产账号列表（`search`，含 `host_count` / `has_secret`）/ 新增（`name`, `username`, `auth_type`, `password?` / `private_key?`, `remark?`） |
| PUT/DELETE | `/api/accounts/:id` | operator+ | 编辑（`password` / `private_key` 留空保持原值；切换认证方式需提供新凭据）/ 删除（被主机引用时拒绝） |
| GET | `/api/hosts/:id/rdp-credentials` | operator+ | 获取 RDP 主机连接凭据（仅 RDP 主机） |
| GET | `/api/groups` | 登录 | 分组列表与统计（含 `parent_id`、主机总数 / 在线数） |
| POST | `/api/groups` | operator+ | 新增分组 / 子分组 |
| DELETE | `/api/groups/:id?move_to=` | operator+ | 删除分组（有主机时需 `move_to` 指定迁移目标；有子分组时拒绝） |
| GET/POST | `/api/jump-routes` | 登录 / operator+ | 跳板路由列表 / 新增 |
| PUT/DELETE | `/api/jump-routes/:id` | operator+ | 更新 / 删除跳板路由 |

### 6.3 终端、SFTP 与 RDP

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/terminal?host_id=&token=&cols=&rows=` | operator+ | WebSocket SSH 终端 |
| GET | `/api/terminal-sessions` | 登录 | 操作记录列表（`page`, `page_size`, `search`, `status`, `protocol`） |
| GET | `/api/terminal-sessions/:id` | 登录 | 操作记录详情（Web 终端 `commands`、`output`；RDP 录像与元数据） |
| DELETE | `/api/terminal-sessions/:id` | operator+ | 删除已结束记录（running 状态拒绝删除） |
| GET | `/api/sftp/list?host_id=&path=` | operator+ | SFTP 列目录 |
| GET | `/api/sftp/download?host_id=&path=` | operator+ | SFTP 下载文件 |
| POST | `/api/sftp/upload` | operator+ | SFTP 上传（multipart：`host_id`, `path`, `file`） |
| GET | `/api/rdp/proxy?host_id=&token=` | operator+ | WebSocket RDCleanPath RDP 代理（仅 RDP 主机） |

### 6.4 执行、部署、定时任务

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/exec` | operator+ | 提交批量执行 `{command, host_ids}` |
| GET | `/api/executions` | 登录 | 执行历史（分页 / 状态 / 搜索） |
| GET/DELETE | `/api/executions/:id` | 登录 / operator+ | 执行详情 / 删除记录 |
| GET/POST | `/api/deploy/templates` | 登录 / operator+ | 部署模板列表 / 新建 |
| PUT/DELETE | `/api/deploy/templates/:id` | operator+ | 编辑 / 删除模板（同步清理模板文件） |
| POST | `/api/deploy/templates/:id/files` | operator+ | 上传模板文件（multipart `file`, 可选 `path`） |
| DELETE | `/api/deploy/templates/:id/files/:fileId` | operator+ | 删除模板文件 |
| GET/POST | `/api/deploy/runs` | 登录 / operator+ | 部署记录 / 发起部署（`{template_id, host_ids?}` 或 `{template_id, group_id?}`） |
| GET/DELETE | `/api/deploy/runs/:id` | 登录 / operator+ | 部署详情 / 删除部署记录 |
| GET/POST | `/api/cron` | 登录 / operator+ | 定时任务列表 / 新建 |
| PUT/DELETE | `/api/cron/:id` | operator+ | 更新 / 删除 |
| POST | `/api/cron/:id/run` | operator+ | 立即执行 |

### 6.5 工作台、审计与系统设置

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/plugins` | 登录 | 插件列表（普通用户仅启用插件，admin 返回全部，含动作与字段定义） |
| POST | `/api/plugins` | admin | 上传安装 / 升级插件（multipart `file`，`.zip` 或 `.json`，最大 20 MiB） |
| PUT/DELETE | `/api/plugins/:id` | admin | 启用 / 停用（`{enabled}`） / 卸载插件（删除插件文件、记录与运行历史） |
| POST | `/api/plugins/:id/run` | admin/operator | 运行插件动作（远程动作 admin/operator；本地动作仅 admin） |
| GET | `/api/plugins/:id/console?action_id=&params=&token=` | admin | WebSocket 控制台代理：瞬时执行本地插件动作并解析 `websocket_url`，由服务端中转 WebSocket（不保存该动作的插件运行记录，写「打开虚拟机控制台」审计） |
| GET | `/api/plugins/runs` | 登录 | 插件运行记录（分页，可按 `plugin_id` 过滤） |
| GET | `/api/plugins/runs/:id` | 登录 | 插件运行详情（参数与各目标输出） |
| GET | `/api/dashboard/summary` | 登录 | 工作台统计 |
| GET | `/api/audits` | 登录 | 审计日志（分页 / 搜索 / 操作 / 用户筛选） |
| GET | `/api/settings` | admin | 读取系统设置（含 `operation_record_retention_days`、`operation_record_total`、`session_idle_timeout_minutes`） |
| PUT | `/api/settings` | admin | 更新设置（可只传需要修改的字段）：`operation_record_retention_days`（0-3650，0 为永久保留）、`session_idle_timeout_minutes`（0-1440，0 为不限制） |
| POST | `/api/settings/cleanup-records` | admin | 按当前策略立即清理过期操作记录 |
| POST | `/api/rdp-sessions` | operator/admin | RDP 连接建立后创建操作记录 |
| POST | `/api/rdp-sessions/:id/chunks?seq=N` | operator/admin（记录创建者） | 上传 RDP 录像分片（原始二进制，单分片 ≤ 16 MiB） |
| POST | `/api/rdp-sessions/:id/finish` | operator/admin（记录创建者） | 结束 RDP 操作记录，写入断开原因与最终分辨率 |
| GET | `/api/rdp-sessions/:id/video` | 登录 | 按分片顺序输出 RDP 录像 |

## 7. 关键设计细节

### 7.1 认证、角色与凭据

- 密码使用 bcrypt 哈希存储；JWT 使用 HS256，有效期 24 小时；角色写入 JWT claims，请求经中间件校验。
- 主机密码 / 私钥以 AES-256-GCM 加密落库；密钥由 `OPS_SECRET_KEY` 经 SHA-256 派生，接口不返回明文（RDP 凭据接口仅对 admin/operator 返回，用于浏览器端 RDP 登录）。
- 修改 `OPS_SECRET_KEY` 会导致既有主机凭据无法解密；修改 `OPS_JWT_SECRET` 会使全部登录态失效。

### 7.2 SSH 跳板（`HostDialer`）

- 路由优先级：主机 > 分组（当前分组 → 父分组链，子分组优先）> CIDR（最长前缀优先）；
- 跳板机同样按路由解析，最多 5 级，保存路由时通过模拟解析校验循环与超深；
- 通过 `x/crypto/ssh` 的 `direct-tcpip` 通道逐级建链；
- Web 终端、SFTP、批量执行、定时任务、部署、主机监测、测试连接统一复用同一解析逻辑（RDP 主机不使用 SSH 跳板）。

### 7.3 终端记录器

- 命令按行从原始输入流提取，处理退格、Ctrl+C、Ctrl+U、ESC/CSI/SS3 转义序列，单条命令最多 4000 字符；
- 输出按原始字节流保存用于回放，单会话超过 1 MiB 截断并标记；
- 每 800ms 合并写库一次；结束时刷出剩余内容并更新 `ended_at`；
- 服务启动 / 关闭时清理残留 `running` 记录（结束时间取最后一条命令时间或开始时间），避免卡在“进行中”；
- 定时清理器每小时按 `operation_record_retention_days` 清理已结束且过期记录（`status <> 'running'`），清理时会同步删除对应 RDP 录像分片。

#### RDP 操作记录与录像

- RDP 连接建立后由前端调用 `POST /api/rdp-sessions` 创建 `protocol='rdp'` 的会话记录，并生成 `session_ref` 传入代理连接；记录归属创建者，只有创建者可以上传分片与结束记录；
- 浏览器用 `canvas.captureStream(8)` + `MediaRecorder` 录制桌面画布（优先 `video/mp4`，不支持时回退 WebM），每 5 秒产生一个分片，按 `seq` 顺序上传到 `/api/rdp-sessions/:id/chunks`；后端存入 `rdp_video_chunks` 并累加 `video_size`，单会话上限 512 MiB，超出后标记 `video_truncated` 并拒绝后续分片；
- 会话结束（主动断开、超时、切换主机 / 分辨率、页面关闭）时前端停止录制、等待分片上传完成并调用 `finish` 写入断开原因与最终分辨率；页面关闭时用 `sendBeacon` 兜底；
- RDP 代理 WebSocket 结束时按 `session_ref` 兜底结束仍处于 `running` 的记录（浏览器崩溃、网络中断），服务重启时也会清理残留 `running` 记录；
- 回放接口按 `seq` 顺序拼接分片输出，详情页以 `<video>` 播放（MP4 可拖动进度，WebM 回退格式可能缺少时长元数据）；浏览器不支持录制或录制失败时仍保留会话元数据，仅无录像。

### 7.4 会话无操作超时

- 设置项 `session_idle_timeout_minutes`（0-1440，0 不限制），默认 0；
- Web 终端：仅客户端输入 / resize 消息刷新活动时间；超时写回 `exit` 消息“长时间无操作，会话超时已自动断开”并关闭 WebSocket，对应操作记录自动结束；
- RDP 代理：仅客户端 WebSocket 二进制输入帧刷新活动时间（远程画面刷新不计为操作）；超时关闭连接、发送 close reason 并写审计「RDP 会话超时」；
- 后台每 2 秒读取一次设置并检查，因此新设置对已连接会话也会生效，超时最多延迟约 2 秒。

### 7.5 RDP 连接测试（凭据验证）

- `POST /api/hosts/:id/test` 与 `POST /api/host-check` 对 RDP 主机不再只做 TCP 端口探测：`service.CheckRDPAuth` 完成 X.224 协议协商（请求 SSL | HYBRID）、TLS 握手和 NLA（CredSSP / NTLMv2，依赖 `gopher-rdp` 的 `protocol/nla` 包）认证，账号密码错误会返回 `ErrRDPAuthFailed` 并转换为中文提示（用户名或密码错误、密码错误、用户名不存在、账号锁定 / 禁用等）；
- 选择资产账号时使用账号中的登录用户与密码；`/api/host-check` 编辑已有主机且密码留空时复用数据库中该主机（或其绑定资产账号）的已保存密码；`/api/hosts/:id/test` 使用主机保存的凭据并支持资产账号；
- 认证失败或服务器仅选择传统 SSL（未启用 NLA）时返回 `ok=false` 与明确原因；此时端口仍可达，`/api/hosts/:id/test` 将主机状态保持 / 置为在线（网络错误才置为离线）；TLS 或 CredSSP 版本不兼容时按 TLS 1.2 / 1.0 与 CredSSP 3 / 2 回退重试；
- 用户名支持 `DOMAIN\user` 形式拆分域，`user@domain`（UPN）原样作为用户名；密码仅在内存中用于认证，不落库、不写日志。

### 7.6 RDP 代理与浏览器客户端

- 前端内嵌 IronRDP WASM 1.3.0；后端 Go 实现最小 ASN.1 DER 编解码，处理 RDCleanPath 请求 / 响应 / 错误 PDU；
- 代理强制使用数据库登记的主机地址，不信任客户端 `destination`，避免成为任意 TCP 代理；
- 后端对 RDP 服务器 TLS 证书不校验（RDP 常见自签名证书），证书链回传浏览器端 WASM；
- 分辨率选择：`1024×768` 至 `3840×2160` 共 11 档并记住上次选择；连接前决定初始 `DesktopSize`，连接中优先 `session.resize`，1.2 秒内未生效自动断开并以新分辨率重连；重连后被服务端限制为较低分辨率时提示实际分辨率；
- 文本剪贴板同步基于 CLIPRDR 的文本格式：远程复制由 `remoteClipboardChangedCallback` 取回并**优先**写入本机剪贴板；写回失败会保留 `pendingRemote`，在窗口重新聚焦 / 标签页恢复时立即重试，读写 Promise 有超时保护；本机复制由前端每 500ms 轮询（`rdpClipState`）并在窗口聚焦 / 标签页恢复时立即检查，调用 `session.onClipboardPaste` 推送 `text/plain`；需在 HTTPS 或 localhost 下访问且浏览器允许剪贴板权限，否则会 toast 提示并跳过同步；Chrome 要求当前页面有焦点才能写剪贴板，因此复制后请稍候或回到 OpsDeck 页面让内容补写到本机剪贴板；
- 文件传输依赖 CLIPRDR 通道（`files_available_callback`、`file_contents_request_callback`、`file_contents_response_callback` 及 `initiate_file_copy` / `request_file_contents` / `submit_file_contents` 扩展）；不支持文件夹下载，大文件占用浏览器内存；
- RDP 主机不进入 Web 终端目录，也不参与 SSH 批量执行 / 定时任务 / 一键部署目标；监测使用直接 TCP 3389 探测。

### 7.6 一键部署与 Compose

- Shell 模板：步骤顺序执行，失败即停止该主机后续步骤；`{{dir}}` 替换为远程部署目录，`{{file:相对路径}}` 替换为上传后的文件路径；
- Compose 模板：操作支持 `up -d`、`up -d --build`、`pull && up -d`、`up -d --force-recreate`、`restart`、`down`；
- 项目名默认 `opsdeck-<模板ID>`；支持指定主 Compose 文件相对路径与额外参数（规范化空白）；
- 挂载配置支持目录（部署前 `mkdir -p`）与文件（可选模板源文件写入宿主机目标路径）；通过自动生成的保留文件 `docker-compose.opsdeck.yml` 作为 `-f` override 注入；
- 自动探测 `docker compose`（v2），不可用时回退 `docker-compose`（v1）。

### 7.7 插件中心

- **标准文档**：插件开发、打包、安装与执行的强制规则统一以 [PLUGIN_STANDARD.md](PLUGIN_STANDARD.md)（**OpsDeck 插件标准 v1.1**）为准，机器可读清单约束见 [plugin.schema.json](plugin.schema.json)。页面「插件中心 → 插件标准」提供摘要；服务端按同一规则做严格校验。
- **插件页面与入口**：插件中心只做生命周期管理（安装 / 升级 / 启停 / 卸载），不承载动作执行或运行记录。每个已启用插件都会在左侧以插件名生成独立目录并拥有功能页，插件中心归入「系统」目录：可选顶层字段 `ui`（`entry` 必填，为 ZIP 内单文件 `.html`，≤2 MiB；`title`、`icon` 可选）声明自带管理页面，由平台以同源 `iframe.srcdoc` 托管，页面通过 `window.parent.OpsDeckPlugins.runAction(pluginId, actionId, params)` 调用本插件动作（沿用当前用户权限、运行记录与审计）；需要长连接的页面可通过 `window.parent.OpsDeckPlugins.openActionSocket(...)` 让平台代为连接本地动作返回的 WebSocket 隧道；未声明 `ui` 的插件由平台按 `actions` 自动生成通用功能页。`api.GET /api/plugins/:id/ui` 返回 `{html}`，停用插件对非管理员不可见 / 不可访问；纯 `.json` 清单不能声明 `ui`。示例：`esxi-manager` 通过 `ui/index.html` 提供 ESXi 管理控制台，支持多台 ESXi 主机配置与切换、独立的主机管理页面（新增 / 编辑 / 删除 / 设为默认）、当前主机 Host Client 后台登录跳转、主机概览、ESXi Host Client 风格虚拟机清单 / 详情、电源、编辑设置、浏览器远程控制台（WebMKS + noVNC）、树形快照管理（含全部删除与整合快照）、独立的数据存储页面、创建 / 克隆 / 注册 / 注销 / 删除和存储概览。
- **插件包格式**：`.zip` 根目录（或单层子目录）包含 `plugin.json`（兼容 `manifest.json`），可附带脚本 / 文件；仅含远程动作的插件可直接上传单个 `.json` 清单，`local` 插件必须使用包含入口文件的 ZIP。ZIP 不允许符号链接、加密、绝对路径、路径穿越或规范化后的重复路径；安装文件（含清单）最多 200 个，清单 ≤ 512 KiB，解压后总计 ≤ 50 MiB，上传 ≤ 20 MiB；插件文件安装到 `OPS_PLUGIN_DIR/<id>/`（默认数据库同目录 `plugins/<id>/`），入口与带可执行位文件权限 `0755`，其余 `0644`。
- **清单结构**：严格 JSON 对象，未知字段、字段类型错误或多余内容会被拒绝。必填 `id`（小写字母开头，2-49 位小写字母/数字/`-`/`_`）、`name`（≤64 字符）、`version`（SemVer 2.0.0，≤32 字符）、`type`（必须显式填写 `remote` 或 `local`）、`actions`（1-20 个，动作 `id` 唯一）；可选 `description`（≤500 字符）、`author`（≤64 字符）、`icon`（内置图标名，默认 `puzzle`）。动作包含 `id`（字母或数字开头，1-49 位字母/数字/`-`/`_`）、`name`、`description`、`timeout_seconds`（1-300 整数秒，默认 60）、`fields`（最多 20 个），以及：
  - 输入参数：`key` 必须是小写 snake_case（`^[a-z][a-z0-9_]{0,31}$`），`type` 为 `text` / `select`，可选 `label`、`default`、`placeholder`、`required`；`select` 必须提供 1-100 个 `options`，默认值必须属于选项，`text` 禁止定义 `options`。运行时未知参数、缺失必填项、非法选项值、含 NUL 或超过 4000 字符的值均被拒绝。
  - `remote`：必须定义 `command`（≤8000 字节），禁止 `entry` / `args`；`{{参数key}}` 占位符只能引用已声明参数，执行时服务端自动做 POSIX Shell 单引号转义，插件不得自行加引号。
  - `local`：必须定义 `entry`（包内相对路径，不能是清单文件，安装时校验入口文件存在且为常规文件），可选 `args`（最多 20 项，每项 ≤1000 字符，可含占位符）；禁止 `command`。
- **执行**：
  - 远程动作：仅可选 SSH 主机（排除 RDP 主机），同一动作最多 100 台主机、16 并发，经 `HostDialer` 自动走跳板路由，每台主机独立使用动作超时，成功以退出码 0 判定，单主机输出超过 100 KiB 截断存储；同步返回并按主机展示结果；
  - 本地动作：仅 admin 可运行；以服务进程系统账号运行，不经过 Shell，直接以参数数组（占位符原值替换，每个 `args` 元素对应一个 argv）执行入口文件，工作目录为插件目录；标准输入传入最终参数 JSON，并追加环境变量 `PLUGIN_ID`、`PLUGIN_ACTION`、`PLUGIN_DIR`、`PLUGIN_PARAMS`、`PLUGIN_PARAM_<KEY>`（键转大写）；输出上限 256 KiB，超时终止入口进程并记为失败；退出码 0 成功；
  - 每次运行写入 `plugin_runs`，记录操作人、参数、各目标状态 / 退出码 / 输出 / 耗时；整体状态为 success / partial / failed。
- **生命周期、权限与审计**：新安装默认启用；同 `id` 上传视为升级，替换文件与元数据、保留启用状态与历史运行记录，建议按 SemVer 递增版本；卸载删除插件文件、插件记录与全部运行历史。插件上传、启停、卸载仅 admin；远程动作 admin / operator 可运行，viewer 只读且不可运行；本地动作仅 admin。安装 / 升级 / 启停 / 卸载 / 运行均写审计日志（不记录参数值，但最终参数与输出会保存在运行记录中）。禁用插件对普通用户不可见且不可运行。插件无签名与沙箱，仅安装可信插件，禁止通过参数或输出传递敏感信息；自带 `ui` 页面同样在与宿主同源的浏览器上下文中运行，仅允许安装可信插件。

### 7.8 系统设置与清理

- 操作记录保存时间与清理：见 7.3；
- 会话超时：见 7.4；
- PUT 设置支持部分字段更新，记录审计「修改系统设置」；清理操作记录写审计「清理操作记录」。

## 8. 权限模型

平台角色决定“能使用哪些功能”，主机授权决定“能访问哪些主机”。

| 能力 | admin | operator | viewer |
| --- | --- | --- | --- |
| 平台级查看 | ✅ | ✅ | ✅ |
| 新增 / 编辑 / 删除主机、分组、跳板路由、测试连接 | ✅ 全部主机 | 需要对应主机的执行授权 | — |
| Web 终端 / RDP / SFTP 文件 | ✅ 全部主机 | 需要对应主机的连接授权 | — |
| 批量执行、一键部署、定时任务、远程插件 | ✅ 全部主机 | 需要对应主机的执行授权 | — |
| 插件安装 / 启停 / 卸载、运行本地脚本插件 | ✅ | — | — |
| 用户管理、权限管理、系统设置 | ✅ | — | — |

### 8.1 主机授权

- **管理员**自动拥有全部主机权限（break-glass），不需要授权规则。
- **operator / viewer 默认拒绝**：没有有效主机授权时，主机列表为空，不能查看详情或执行主机操作。
- 一条授权规则绑定：**一个用户 → 一台主机或一个主机分组 → 权限位 → 可选到期时间**。
- 权限位：
  - `view`：查看主机列表、详情和分组统计；
  - `connect`：Web 终端、RDP、SFTP 文件浏览 / 上传 / 下载；
  - `execute`：批量执行、部署、定时任务、远程插件动作，以及修改 / 删除 / 测试主机。
- `connect` / `execute` 会自动包含 `view`；`execute` 不自动包含 `connect`。
- 主机分组授权包含所有子分组；同一用户的多条有效规则取并集，不提供显式拒绝规则和优先级。
- 支持启用 / 停用、到期自动失效、有效权限查询、授权变更审计。
- 删除主机、分组或用户时清理对应授权；用户改为管理员时清理其旧授权，降为只读成员时只保留查看权限。
- 定时任务在触发时按任务创建人的当前权限重新校验目标主机；权限失效则拒绝执行。

权限管理接口仅管理员可用：`GET/POST /api/access-grants`、`PUT/DELETE /api/access-grants/:id`、`GET /api/access-grants/effective?user_id=...`。前端页面入口为「系统 → 权限管理」。

当前第一阶段限制：暂无用户组批量授权、按账号授权、审批流、来源 IP / 时段限制和自定义角色；历史记录、审计日志仍按平台角色可见。升级后原有 operator / viewer 账号需要管理员在「权限管理」中显式授权才能访问主机。

## 9. 开发指南

### 9.1 环境要求

- Go 1.27.5（`go.mod` 指定工具链；Go 1.25+ 在 `GOTOOLCHAIN=auto` 下会自动下载）
- Node.js 仅用于可选的浏览器自动化测试，编译与运行不依赖 Node

### 9.2 常用命令

```bash
make run     # go run .
make build   # CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o opsdeck .
make test    # go test ./...
```

### 9.3 本地开发

- 默认监听 `:8080`，数据库 `data/ops.db`，首次启动创建 `admin / admin123`；
- 修改 `web/` 下的前端文件后需要重新 `go build` 才会嵌入新资源；
- 后端依赖关系：`api` 依赖 `service` / `model` / `security` / `config` / `middleware` / `auth`；`service` 不依赖 `api`；
- 测试覆盖：AES 加解密、Compose 配置与挂载生成、SSH 跳板路由、终端记录器、操作记录清理、系统设置、RDCleanPath DER 与 RDP 代理端到端（模拟 RDP 服务器）、会话无操作超时（终端 WebSocket / RDP 代理）、RDP 操作记录生命周期与权限、设置 API 等。

## 10. 已知限制与安全建议

- **SSH 主机指纹**：使用 `InsecureIgnoreHostKey`（首次连接即信任），适合内网可信环境；公网环境建议扩展 known_hosts 校验。
- **凭据保护**：生产环境必须替换 `OPS_JWT_SECRET`、`OPS_SECRET_KEY` 与默认管理员密码；`OPS_SECRET_KEY` 变更后既有主机凭据不可解密。
- **单实例部署**：SQLite 单连接、进程内调度与监测，面向单副本；多副本需替换数据库并解决调度单例问题。
- **命令超时**：批量执行单条命令 60 秒超时；部署单步命令 10 分钟超时，单步输出超过 5 万字符截断。
- **RDP 安全**：RDP 凭据经 `/api/hosts/:id/rdp-credentials` 返回明文给浏览器用于登录，公网部署必须启用 HTTPS/WSS；后端对 RDP 服务器证书不校验；RDP 代理直连目标 3389，不走 SSH 跳板。
- **RDP 显示与文件传输**：浏览器需支持 WebAssembly；虚拟机虚拟显卡可能限制最大分辨率（例如仅支持 1280×720），需在宿主机调整虚拟显卡或安装增强驱动；文本剪贴板同步需要 HTTPS / localhost 安全上下文并允许浏览器剪贴板权限，仅支持纯文本；文件传输基于远程剪贴板（CLIPRDR），不支持文件夹，依赖 Windows 未禁用剪贴板重定向，大文件占用浏览器内存。
- **操作记录**：全屏 TUI 程序按键只能按行部分识别；Web 终端单会话输出最多 1 MiB；RDP 录像由浏览器端 MediaRecorder 录制画布并分片上传，单会话最多 512 MiB，浏览器不支持录制时仅保存会话元数据；清理策略仅删除已结束且过期的记录。
- **插件安全**：`local` 插件在平台服务器以服务进程身份运行任意插件包内可执行文件，仅管理员可安装与执行，请只安装可信插件；`remote` 插件命令由管理员定义并在目标 SSH 主机以主机登录用户执行，参数会自动转义但命令模板本身需谨慎编写；插件文件与数据库一样需要纳入备份与权限保护。
- **依赖许可**：前端内嵌 xterm.js（MIT）与 IronRDP WASM（MIT，许可证文件见 `web/vendor/`）。
