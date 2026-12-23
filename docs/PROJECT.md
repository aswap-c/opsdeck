# OpsDeck 项目文档

> 文档版本：2026-12-23  
> 对应代码：本仓库当前版本（Go 1.27.5 / 单二进制 + 内嵌前端）

## 1. 项目概述

OpsDeck 是一个单二进制、开箱即用的轻量运维平台，面向中小规模服务器与 Windows 虚拟机的日常运维场景，提供：

- 主机资产（CMDB）与多级分组管理
- SSH Web 终端、多会话标签页与终端操作记录
- 浏览器内 RDP 远程 Windows 桌面（内置 IronRDP WASM 客户端）
- 一键部署（Shell 多步骤模板、Docker Compose 模板与挂载管理）
- 批量 SSH 执行、定时任务
- SSH 跳板路由（类 ProxyJump，按主机 / 分组 / 网段匹配）
- 主机在线监测、工作台、审计日志、多角色用户管理、系统设置

设计目标：

1. **部署简单**：后端与前端资源打包为一个静态二进制，默认 SQLite 存储，零外部依赖。
2. **浏览器即可运维**：无需安装 SSH 客户端或远程桌面客户端，打开浏览器即可操作 Linux 与 Windows 主机。
3. **可追溯**：关键操作写入审计日志，Web 终端会话记录命令与终端输出并支持回放。
4. **可容器化**：提供多架构 Dockerfile，可构建 `linux/amd64` 与 `linux/arm64` 镜像。

## 2. 功能模块

| 模块 | 说明 |
| --- | --- |
| 主机资产 | 按分组层级展示主机；支持多级子分组（最多 5 级）、折叠分组、分组内添加主机、分组删除与主机迁移；支持 SSH / RDP 两种协议；SSH 支持密码 / 私钥认证，RDP 使用 Windows 账户密码；凭据 AES-256-GCM 加密存储；支持新增弹窗内测试连接及主机列表一键测试 |
| 跳板路由 | 按主机、分组（含子分组）或 IP/CIDR 网段指定跳板机；优先级：主机 > 分组（子分组优先，沿父级继承）> 网段（最长前缀优先）；跳板机本身支持递归跳板（最多 5 级），保存时校验循环引用与层级；仅作用于 SSH 类功能 |
| Web 终端 | 基于 xterm.js + WebSocket + SSH PTY；左侧主机目录树（仅 SSH 主机，按分组层级、可折叠 / 搜索 / 刷新），点击主机直接连接，支持多主机标签页同时会话；窗口大小同步；终端页内置 SFTP 文件传输（目录浏览、上传多选、下载，单文件上限 1 GiB） |
| 操作记录 | 记录 Web 终端会话的主机、登录用户、平台操作人、起止时间、逐行命令与完整终端输出（含 ANSI 流）；支持列表搜索、详情查看、xterm 只读回放与删除；单会话输出最多保留 1 MiB；保存期限可配置并自动清理 |
| RDP 远程桌面 | 浏览器内原生 RDP（内嵌 IronRDP WASM，约 4.9 MiB）；左侧 RDP 主机目录树（仅 RDP 主机，分组层级、折叠 / 搜索 / 刷新）；点击主机自动连接；支持断开 / 重连、分辨率选择（1024×768 至 3840×2160，连接中切换失败自动重连生效）、画布等比自适应窗口、键盘 / 鼠标 / 滚轮输入；支持基于 RDP 剪贴板的文件传输（Ctrl+V 上传、Ctrl+C 下载）；通过后端 RDCleanPath WebSocket 代理转发到目标 3389 |
| 一键部署 | 模板类型：`shell`（多步骤命令、`{{dir}}` / `{{file:相对路径}}` 占位符）与 `docker-compose`（Compose 操作、项目名、主 Compose 文件、额外参数、挂载目录 / 文件、自动生成 override 文件）；支持模板文件 / 目录上传；可设置远程部署目录；按主机或分组部署，主机并发、单机步骤顺序执行；实时轮询查看每台主机每步输出、退出码与耗时 |
| 批量执行 | 按主机或分组筛选并勾选目标，最多 16 并发执行 Shell 命令；单条命令超时 60 秒；记录每台主机输出、退出码、耗时，支持执行历史与详情查看 |
| 定时任务 | 标准 5 段 Cron（分 时 日 月 周，使用服务器本地时区）；目标支持分组或主机；支持启用 / 停用、立即执行、查看上次运行状态 |
| 主机监测 | 后台每 30 秒 TCP 探测主机端口（SSH 默认 22，命中跳板路由时经跳板探测；RDP 默认 3389 直接探测），维护在线 / 离线 / 未知状态与最近在线时间 |
| 工作台 | 主机总数 / 在线率 / 今日执行 / 定时任务统计，分组在线情况，最近执行与最近审计 |
| 审计日志 | 记录登录成功 / 失败、主机与分组变更、跳板路由、批量执行、定时任务、部署模板与部署操作、SFTP 上传 / 下载、RDP 代理连接 / 超时、删除操作记录、系统设置修改、用户变更等；支持筛选、分页 |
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

1. `HostDialer.Dial(host)` 读取启用状态的跳板路由与分组树；
2. 按主机 / 分组继承链 / CIDR 最长前缀匹配跳板机；
3. 递归解析跳板机自身路由（最多 5 级，检测循环）；
4. 通过每一级跳板机 SSH 打开 `direct-tcpip` 通道，最终连接到目标主机 SSH 端口；
5. 测试连接、批量执行、定时任务、Web 终端、SFTP、一键部署、主机监测统一复用 `HostDialer`。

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
8. 通过 CLIPRDR 扩展实现文件传输：上传 = `initiate_file_copy` 写入远程剪贴板后由 Windows 粘贴时按需回传文件内容；下载 = 远程 Ctrl+C 后回调文件列表，前端请求文件大小 / 内容并触发浏览器下载。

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
│   └── DEPLOYMENT.md            # 部署文档
├── internal/
│   ├── api/                     # Gin 路由与 HTTP / WebSocket 处理器
│   │   ├── router.go            # 路由注册、登录、内嵌静态资源服务
│   │   ├── hosts.go             # 主机 CRUD、主机测试 / 表单连接测试、RDP 凭据接口
│   │   ├── groups.go            # 分组新增 / 删除 / 迁移
│   │   ├── jump_routes.go       # 跳板路由 CRUD 与校验
│   │   ├── exec.go              # 批量执行与执行记录
│   │   ├── deploy.go            # 部署模板、模板文件、部署运行接口
│   │   ├── cron.go              # 定时任务接口
│   │   ├── terminal.go          # WebSocket ↔ SSH PTY 桥接、空闲超时监控
│   │   ├── terminal_sessions.go # 操作记录列表 / 详情 / 删除
│   │   ├── rdp_proxy.go         # RDCleanPath WebSocket 代理、空闲超时
│   │   ├── session_idle.go      # 会话无操作超时公共判断与测试钩子
│   │   ├── sftp.go              # SFTP 列表 / 上传 / 下载
│   │   ├── dashboard.go         # 工作台汇总
│   │   ├── audit.go             # 审计日志
│   │   ├── settings.go          # 系统设置 / 操作记录清理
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
│       ├── exec.go              # 并发批量执行
│       ├── deploy.go            # 部署执行、Compose 配置 / 挂载 / override 生成
│       ├── sftp.go              # SFTP 会话与文件操作
│       ├── terminal_record.go   # 终端记录器、命令解析、残留会话清理
│       ├── scheduler.go         # Cron 调度与任务执行
│       ├── monitor.go           # 主机在线探测
│       ├── settings.go          # 系统设置读写、操作记录清理、会话超时读取
│       └── record_cleaner.go    # 操作记录定时清理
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
| `hosts` (`Host`) | `id`, `name`, `ip`, `port`, `username`, `protocol`(ssh/rdp), `auth_type`(password/key), `password`(AES 密文), `private_key`(AES 密文), `group_name`, `tags`, `os`, `remark`, `status`, `last_seen_at` | 主机资产；`protocol` 默认 ssh；RDP 主机固定密码认证、默认端口 3389；旧数据启动时补齐 protocol |
| `host_groups` (`HostGroup`) | `id`, `name`, `parent_id` | 多级分组（最多 5 级） |
| `jump_routes` (`JumpRoute`) | `id`, `name`, `target_type`(host/group/cidr), `target_value`, `jump_host_id`, `enabled`, `remark` | SSH 跳板路由 |
| `executions` (`Execution`) | `id`, `command`, `host_ids`, `status`, `success_count`, `total`, `operator`, `source`, `results_json`, 时间 | 批量执行 / 定时任务执行记录 |
| `cron_tasks` (`CronTask`) | `id`, `name`, `cron_expr`, `command`, `target_type`, `target_value`, `enabled`, `last_run_at`, `last_status`, `operator` | 定时任务 |
| `deploy_templates` (`DeployTemplate`) | `id`, `name`, `description`, `type`(shell/docker-compose), `work_dir`, `steps_json`, `compose_action`, `compose_project`, `compose_file`, `compose_extra_args`, `compose_mounts_json` | 部署模板 |
| `deploy_template_files` (`DeployTemplateFile`) | `id`, `template_id`, `name`, `path`, `size`, `content` | 模板文件内容（存 SQLite） |
| `deploy_runs` (`DeployRun`) | `id`, `template_id`, `template_name`, `status`, `operator`, `host_results_json`, `host_ids`, `total`, `success_count`, 时间 | 部署运行记录 |
| `terminal_sessions` (`TerminalSession`) | `id`, `host_id`, `host_name`, `ip`, `host_user`, `operator`, `status`(running/closed), `command_count`, `commands_json`, `output_data`, `truncated`, `started_at`, `ended_at` | Web 终端操作记录 |
| `system_settings` (`SystemSetting`) | `key`(PK), `value`, `updated_at` | 系统设置键值：`operation_record_retention_days`、`session_idle_timeout_minutes` |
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
| GET/POST | `/api/hosts` | 登录 / operator+ | 主机列表（`search` / `group`）/ 新增（`protocol` 为 ssh 或 rdp） |
| GET | `/api/hosts/:id` | 登录 | 主机详情 |
| PUT/DELETE | `/api/hosts/:id` | operator+ | 编辑 / 删除主机 |
| POST | `/api/hosts/:id/test` | operator+ | 测试已保存主机（SSH 登录测试 / RDP 端口探测） |
| POST | `/api/host-check` | operator+ | 用表单未保存信息测试连接（不写库） |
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
| GET | `/api/terminal-sessions` | 登录 | 操作记录列表（`page`, `page_size`, `search`, `status`） |
| GET | `/api/terminal-sessions/:id` | 登录 | 操作记录详情（`commands`、`output`） |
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
| GET | `/api/dashboard/summary` | 登录 | 工作台统计 |
| GET | `/api/audits` | 登录 | 审计日志（分页 / 搜索 / 操作 / 用户筛选） |
| GET | `/api/settings` | admin | 读取系统设置（含 `operation_record_retention_days`、`operation_record_total`、`session_idle_timeout_minutes`） |
| PUT | `/api/settings` | admin | 更新设置（可只传需要修改的字段）：`operation_record_retention_days`（0-3650，0 为永久保留）、`session_idle_timeout_minutes`（0-1440，0 为不限制） |
| POST | `/api/settings/cleanup-records` | admin | 按当前策略立即清理过期操作记录 |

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
- 定时清理器每小时按 `operation_record_retention_days` 清理已结束且过期记录（`status <> 'running'`）。

### 7.4 会话无操作超时

- 设置项 `session_idle_timeout_minutes`（0-1440，0 不限制），默认 0；
- Web 终端：仅客户端输入 / resize 消息刷新活动时间；超时写回 `exit` 消息“长时间无操作，会话超时已自动断开”并关闭 WebSocket，对应操作记录自动结束；
- RDP 代理：仅客户端 WebSocket 二进制输入帧刷新活动时间（远程画面刷新不计为操作）；超时关闭连接、发送 close reason 并写审计「RDP 会话超时」；
- 后台每 2 秒读取一次设置并检查，因此新设置对已连接会话也会生效，超时最多延迟约 2 秒。

### 7.5 RDP 代理与浏览器客户端

- 前端内嵌 IronRDP WASM 1.3.0；后端 Go 实现最小 ASN.1 DER 编解码，处理 RDCleanPath 请求 / 响应 / 错误 PDU；
- 代理强制使用数据库登记的主机地址，不信任客户端 `destination`，避免成为任意 TCP 代理；
- 后端对 RDP 服务器 TLS 证书不校验（RDP 常见自签名证书），证书链回传浏览器端 WASM；
- 分辨率选择：`1024×768` 至 `3840×2160` 共 11 档并记住上次选择；连接前决定初始 `DesktopSize`，连接中优先 `session.resize`，1.2 秒内未生效自动断开并以新分辨率重连；重连后被服务端限制为较低分辨率时提示实际分辨率；
- 文件传输依赖 CLIPRDR 通道（`files_available_callback`、`file_contents_request_callback`、`file_contents_response_callback` 及 `initiate_file_copy` / `request_file_contents` / `submit_file_contents` 扩展）；不支持文件夹下载，大文件占用浏览器内存；
- RDP 主机不进入 Web 终端目录，也不参与 SSH 批量执行 / 定时任务 / 一键部署目标；监测使用直接 TCP 3389 探测。

### 7.6 一键部署与 Compose

- Shell 模板：步骤顺序执行，失败即停止该主机后续步骤；`{{dir}}` 替换为远程部署目录，`{{file:相对路径}}` 替换为上传后的文件路径；
- Compose 模板：操作支持 `up -d`、`up -d --build`、`pull && up -d`、`up -d --force-recreate`、`restart`、`down`；
- 项目名默认 `opsdeck-<模板ID>`；支持指定主 Compose 文件相对路径与额外参数（规范化空白）；
- 挂载配置支持目录（部署前 `mkdir -p`）与文件（可选模板源文件写入宿主机目标路径）；通过自动生成的保留文件 `docker-compose.opsdeck.yml` 作为 `-f` override 注入；
- 自动探测 `docker compose`（v2），不可用时回退 `docker-compose`（v1）。

### 7.7 系统设置与清理

- 操作记录保存时间与清理：见 7.3；
- 会话超时：见 7.4；
- PUT 设置支持部分字段更新，记录审计「修改系统设置」；清理操作记录写审计「清理操作记录」。

## 8. 权限模型

| 能力 | admin | operator | viewer |
| --- | --- | --- | --- |
| 查看工作台 / 主机 / 执行与部署记录 / 定时任务 / 操作记录 / 审计日志 | ✅ | ✅ | ✅ |
| 新增 / 编辑 / 删除主机、分组、跳板路由、测试连接 | ✅ | ✅ | — |
| 一键部署与模板管理、批量执行、Web 终端 / SFTP、RDP 远程桌面、删除记录、管理定时任务 | ✅ | ✅ | — |
| 用户管理、系统设置 | ✅ | — | — |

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
- 测试覆盖：AES 加解密、Compose 配置与挂载生成、SSH 跳板路由、终端记录器、操作记录清理、系统设置、RDCleanPath DER 与 RDP 代理端到端（模拟 RDP 服务器）、会话无操作超时（终端 WebSocket / RDP 代理）、设置 API 等。

## 10. 已知限制与安全建议

- **SSH 主机指纹**：使用 `InsecureIgnoreHostKey`（首次连接即信任），适合内网可信环境；公网环境建议扩展 known_hosts 校验。
- **凭据保护**：生产环境必须替换 `OPS_JWT_SECRET`、`OPS_SECRET_KEY` 与默认管理员密码；`OPS_SECRET_KEY` 变更后既有主机凭据不可解密。
- **单实例部署**：SQLite 单连接、进程内调度与监测，面向单副本；多副本需替换数据库并解决调度单例问题。
- **命令超时**：批量执行单条命令 60 秒超时；部署单步命令 10 分钟超时，单步输出超过 5 万字符截断。
- **RDP 安全**：RDP 凭据经 `/api/hosts/:id/rdp-credentials` 返回明文给浏览器用于登录，公网部署必须启用 HTTPS/WSS；后端对 RDP 服务器证书不校验；RDP 代理直连目标 3389，不走 SSH 跳板。
- **RDP 显示与文件传输**：浏览器需支持 WebAssembly；虚拟机虚拟显卡可能限制最大分辨率（例如仅支持 1280×720），需在宿主机调整虚拟显卡或安装增强驱动；文件传输基于远程剪贴板（CLIPRDR），不支持文件夹，依赖 Windows 未禁用剪贴板重定向，大文件占用浏览器内存。
- **操作记录**：全屏 TUI 程序按键只能按行部分识别；单会话输出最多 1 MiB；清理策略仅删除已结束且过期的记录。
- **依赖许可**：前端内嵌 xterm.js（MIT）与 IronRDP WASM（MIT，许可证文件见 `web/vendor/`）。
