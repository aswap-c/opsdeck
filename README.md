# OpsDeck · Go 运维平台

一个单二进制、开箱即用的轻量运维平台：主机资产（CMDB）、一键部署、批量 SSH 执行、Web 终端、浏览器 RDP 远程桌面、定时任务、主机在线监测、审计日志与多角色用户管理。前端管理后台通过 `embed` 内嵌在 Go 二进制里，部署时只需要拷贝一个文件。

## 文档

- [项目文档](docs/PROJECT.md)：功能模块、技术架构、数据模型、API、关键机制与开发指南
- [部署文档](docs/DEPLOYMENT.md)：systemd / Docker / Docker Compose 部署、HTTPS 反向代理、备份恢复、RDP 注意事项与故障排查
- [插件标准 v1.1](docs/PLUGIN_STANDARD.md)：插件清单字段、ZIP 包结构、`ui` 管理页面与宿主桥接、远程 / 本地动作执行协议、输出限制、权限与安全要求（附 [JSON Schema](docs/plugin.schema.json)）

## 界面截图

以下截图使用脱敏示例数据，真实主机地址与名称已替换为 `192.0.2.x` / `demo-*`。

### 工作台

![工作台](docs/screenshots/workbench.png)

### 主机资产

![主机资产](docs/screenshots/hosts.png)

### Web 终端

![Web 终端](docs/screenshots/web-terminal.png)

### RDP 桌面

![RDP 桌面](docs/screenshots/rdp-desktop.png)

### 插件中心

![插件中心](docs/screenshots/plugin-center.png)

### ESXi 管理 · 快照管理器

![ESXi 管理插件 · 快照管理器（脱敏示例数据）](docs/screenshots/esxi-snapshot-manager.png)

## 功能特性

| 模块 | 说明 |
| --- | --- |
| 主机资产 | 按分组层级展示主机（支持多级子分组、分组可折叠、分组内添加主机；默认分组下无主机且无子分组时自动隐藏）；分组可独立新增和删除；主机增删改查、标签、备注；支持 **SSH** 与 **RDP（Windows 远程桌面）** 两种连接协议：SSH 支持密码 / 私钥认证，RDP 使用 Windows 账户密码（默认端口 3389）；凭据使用 AES-256-GCM 加密落库、页面不回显；一键测试连通性（SSH 与 RDP 均走完整登录认证：SSH 验证密码 / 私钥登录，RDP 通过 NLA/CredSSP 验证 Windows 账号密码，失败或密码错误会明确提示）；主机列表按协议显示「终端」或「桌面」入口 |
| 资产账号 | 集中管理可复用的主机登录账号（账号名称、登录用户、密码 / SSH 私钥、备注），凭据 AES-256-GCM 加密落库、页面不回显；新增 / 编辑主机时可直接选择资产账号，登录用户与凭据由账号统一提供，可被多台主机同时复用；修改账号凭据或登录用户后，所有引用主机自动使用最新信息；显示每个账号的引用主机数，被引用的账号需先解除绑定才能删除；RDP 主机仅支持密码认证的账号；账号的新增 / 编辑 / 删除写入审计日志 |
| 跳板路由 | 独立管理 SSH 跳板路由：按主机、分组（含子分组）或 IP 网段指定跳板机，支持启用 / 停用；匹配优先级 主机 > 分组（子分组优先，沿父分组继承）> 网段（最长前缀优先）；跳板机本身按路由解析，可形成多级跳板（最多 5 级），保存时自动拦截循环引用与层级过深 |
| 一键部署 | 模板区分 `shell` 与 `docker-compose` 两种类型，并可附带上传模板文件（脚本、配置、compose 文件、目录等，存 SQLite，支持子目录路径与目录上传）：支持为模板设置**远程部署目录**（默认 `~/opsdeck-deploy/<模板ID>/`）；Shell 模板配置多步骤命令，步骤中用 `{{dir}}` / `{{file:相对路径}}` 引用远程部署目录与模板文件；Docker Compose 模板上传 compose 文件（及可选的 `.env`、配置目录等）后，可选择操作（`up -d`、`up -d --build`、`pull && up -d`、`up -d --force-recreate`、`restart`、`down`），支持指定 `-p` 项目名（默认 `opsdeck-<模板ID>`）、主 Compose 文件相对路径与附加参数（如 `--remove-orphans`），可配置**挂载目录 / 文件**（部署前自动创建宿主机目录；文件挂载可写入模板文件或直接使用宿主机已有文件；通过自动生成的 `docker-compose.opsdeck.yml` override 注入对应服务），Compose 相对路径统一以远程部署目录为基准（`--project-directory .`），自动探测并可回退 `docker-compose`；选择主机或分组一键执行，主机之间并发（最多 16 台）、单台主机内步骤顺序执行且失败即停止；实时轮询展示每台主机每个步骤的状态、输出、退出码与耗时；保留部署模板与部署记录 |
| 批量执行 | 选主机（支持按分组筛选、全选当前）并发执行 Shell 命令；最多 16 并发、单条命令超时 60 秒；记录每台主机的输出、退出码、耗时；执行中轮询刷新；保留执行历史 |
| RDP 远程桌面 | 浏览器内原生 RDP 远程桌面（内嵌 IronRDP WASM 客户端，无需安装远程桌面客户端或浏览器插件）：在主机表单将「连接协议」设为 RDP 并填写 Windows 登录用户 / 密码，保存后从主机列表点「桌面」可直接连接；进入左侧「RDP 桌面」页面时左侧为 RDP 主机目录树（仅显示 RDP 主机、按分组层级展示，可折叠、搜索、刷新），点击主机即可直接连接，连接中点击其他主机自动切换；页面提供断开 / 重连与分辨率选择（1024×768 至 3840×2160，连接前选择或连接中调节，动态切换不生效时自动重连应用），画面自动等比缩放适应窗口，支持键盘、鼠标、滚轮输入与本地 ↔ 远程 Windows 双向文本剪贴板同步（复制后可直接 Ctrl+V 粘贴，远程复制的文本会写回本机剪贴板），连接经由 Go 后端内置的 RDCleanPath WebSocket 代理（TCP + X.224 + TLS）转发到目标 3389 端口；RDP 主机仅用于桌面连接，不会出现在 Web 终端目录、批量执行 / 定时任务 / 一键部署的 SSH 目标中，也不受 SSH 跳板路由影响；支持基于 RDP 剪贴板（CLIPRDR）的 Windows 文件传输：选择文件上传（在 Windows 中 Ctrl+V 粘贴），在 Windows 中 Ctrl+C 复制文件后在「文件传输」面板下载；打开桌面与 RDP 代理连接均有审计记录；RDP 会话也会作为 RDP 类型记录进入「操作记录」，保存画面录像并支持回放（浏览器不支持画面录制或录制失败时仍保存会话元数据） |
| Web 终端 | 基于 xterm.js + WebSocket + SSH PTY 的浏览器交互式终端，左侧提供分组目录树选择主机（点击主机直接连接，可折叠目录、搜索、刷新），支持**同时连接多台主机**（每个会话独立标签页，可自由切换、单独关闭，互不影响），窗口大小自动同步，支持 vim、top 等全屏程序；终端页内置 SFTP 文件传输，可浏览远程目录、上传（支持多选，单文件上限 1 GiB）与下载文件；终端会话自动记录到「操作记录」 |
| 定时任务 | 标准 5 段 Cron（分 时 日 月 周，按服务器本地时区）；目标支持「按分组」或「按主机」；可启用 / 停用、立即执行、查看上次运行状态 |
| 主机监测 | 后台每 30 秒对主机端口做 TCP 探测（SSH 默认 22 / RDP 默认 3389，SSH 主机命中跳板路由时经跳板探测），维护 在线 / 离线 / 未知 状态与最近在线时间 |
| 工作台 | 主机 / 在线率 / 今日执行 / 定时任务统计，分组在线情况、最近执行、最近操作 |
| 审计日志 | 登录（含失败）、主机变更、一键部署、部署模板变更、批量执行、定时任务、SFTP 上传/下载、用户变更等操作留痕，支持筛选与分页 |
| 操作记录 | 自动记录会话，支持 Web 终端与 RDP 远程桌面两种类型：Web 终端记录主机、登录用户、平台操作人、起止时间与时长，逐行提取键入的命令（处理退格、Ctrl+C、Ctrl+U 与 ANSI 转义序列），并保存完整终端返回流（含 ANSI 颜色，支持只读终端回放，单会话最多保留 1 MiB）；RDP 桌面记录主机、Windows 用户、平台操作人、起止时间、时长、分辨率、断开原因，并在浏览器内录制桌面画面（MediaRecorder，约 8fps / 1.2 Mbps），分片上传保存，支持在线回放，单会话录像上限 512 MiB（超出截断并标记）；操作记录页支持按协议类型筛选、按主机 / IP / 用户搜索、查看详情与删除；保存时间可在「系统设置」中配置 |
| 插件中心 | 只负责插件的安装、升级、启停与卸载：支持上传 `.zip` 插件包（根目录含 `plugin.json` 与可选脚本 / `ui` 管理页面）或仅含远程动作的 `.json` 清单；支持按相同 `id` 上传升级、停用 / 启用、卸载，管理仅管理员可用。已启用的插件会在左侧按插件名生成独立目录并拥有自己的功能页，插件中心归入「系统」目录：声明了 `ui.entry` 的插件使用自带单文件 HTML 管理页面，其余插件由平台自动生成通用动作页；动作执行、结果展示在插件自己的功能页中完成。插件类型支持 `remote`（所选 SSH 主机执行命令，走跳板路由、参数自动 Shell 转义）与 `local`（平台服务器执行脚本，仅管理员可运行）；安装 / 启停 / 卸载 / 运行写入审计日志 |
| 系统设置 | 仅管理员可用：配置操作记录的保存时间（天，0 表示永久保留，最大 3650），保存设置时立即清理一次过期记录，后台每小时自动清理一次（仅清理已结束且超过期限的记录，进行中的会话不受影响），支持手动「立即清理过期记录」；配置**会话无操作超时时间**（分钟，0 表示不限制，最大 1440）：Web 终端与 RDP 远程桌面在指定时间内无键盘 / 鼠标操作时自动断开，新设置对已连接会话也会在数秒内生效 |
| 用户与角色 | 角色仅作为后端内部权限标识；用户管理界面不再选择或展示角色，新增用户默认普通用户；`admin` 管理员仍拥有系统管理权限；JWT 登录（24h 有效）；支持修改密码、管理员重置密码 |
| 用户与用户组 | 「用户管理」在侧栏以目录形式展示，下面包含「用户」「用户组」两个子入口；用户组可新增 / 编辑 / 删除，编辑时从用户列表中勾选成员，一个用户可加入多个用户组；用户列表展示所属用户组；用户组和单个用户都可以作为主机授权对象：授权对象 → 主机/主机分组 → 操作 |
| 主机授权 | 「权限管理 → 主机授权」可按用户组或单个用户配置主机或主机分组的查看、列表、创建、修改、删除、连接、执行权限；支持到期时间和启停；管理员全量，普通用户默认无权访问主机；主机详情、增删改、测试、Web 终端、RDP、SFTP、批量执行、部署、定时任务、远程插件均已接入后端校验 |

## 技术栈

- **后端**：Go（`gin` + `gorm` + 纯 Go SQLite 驱动 `glebarez/sqlite`，无需 CGO）、`golang-jwt/jwt/v5`、`golang.org/x/crypto/ssh`、`github.com/pkg/sftp`、`gorilla/websocket`、`robfig/cron/v3`
- **前端**：原生 HTML / CSS / JS 单页应用 + xterm.js 5.5 + IronRDP WASM 1.3.0（均已随仓库内嵌，无需 Node 构建、无外部 CDN）
- **存储**：SQLite（默认 `data/ops.db`），单文件、零依赖

## 快速开始

环境要求：Go 1.27+（`go.mod` 指定的工具链；Go 1.25+ 在 `GOTOOLCHAIN=auto` 下会自动下载对应工具链）。

```bash
go run .
# 或
make run
```

启动后访问 <http://localhost:8080>。

- 默认管理员账号：`admin` / `admin123`（首次启动自动创建，请登录后尽快在右上角「修改密码」中修改）
- 数据库文件默认生成在 `data/ops.db`

### 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `OPS_ADDR` | `:8080` | HTTP 监听地址 |
| `OPS_DB` | `data/ops.db` | SQLite 数据库文件路径 |
| `OPS_PLUGIN_DIR` | 数据库同目录下 `plugins/`（如 `data/plugins`） | 插件文件解压目录；容器内默认为 `/app/data/plugins`（随 `/app/data` 数据卷持久化） |
| `OPS_JWT_SECRET` | 开发用默认值 | JWT 签名密钥，**生产环境必须修改**；修改后所有登录态失效 |
| `OPS_SECRET_KEY` | 开发用默认值 | 主机密码 / 私钥加密密钥（经 SHA-256 派生 AES-256 密钥），**生产环境必须修改**；修改后已保存的凭据无法解密 |
| `OPS_ADMIN_PASSWORD` | `admin123` | 仅首次初始化（用户表为空）时创建 admin 使用的密码 |

## 使用流程

1. **添加分组与主机**：进入「主机资产」，点击右上角「新增分组/主机」：
   - 选择「新增分组」可创建顶级分组，也可在弹窗的「上级分组」里选择已有分组来创建子分组；分组标题栏右侧的「添加」下拉菜单可直接在当前分组下新增主机或创建子分组（最多 5 级）；
   - 空分组也会按层级显示在主机列表中，并可随时点分组标题栏的「添加主机」在该分组下添加主机；
   - 选择「新增主机」填写 IP、端口、登录用户与凭据，并在「连接协议」中选择 `SSH` 或 `RDP（Windows 远程桌面）`：选择 RDP 时端口自动设为 3389、认证方式固定为密码（Windows 登录密码），主机列表会显示 `RDP` 标记与「桌面」入口；SSH 支持密码或 SSH 私钥认证；「分组」下拉框可选择已有分组（含子分组），或选「＋ 新建分组…」输入新名称（随主机保存自动创建）；保存后可点「测试连接」验证连通性（RDP 通过 NLA/CredSSP 验证 Windows 账号密码，SSH 与私钥/密码登录测试）。SSH 目标主机无法直连时，请到「跳板路由」页面单独配置路由（见下方说明）。
2. **跳板路由**：进入「跳板路由」页面，点击「新增路由」：填写路由名称，选择目标类型（按主机 / 按分组（含子分组）/ 按 IP 网段，支持单个 IP 或 CIDR），选择跳板机并设置是否启用。命中路由的主机在「主机资产」列表中会显示「跳板：xxx」。优先级：主机路由 > 分组路由（子分组优先，沿父分组向上继承）> 网段路由（最长前缀优先）；跳板机本身也会按路由匹配，因此可以给跳板机配置路由形成多级跳板（最多 5 级）。
3. **删除分组**：分组标题栏右侧的垃圾桶按钮可删除分组：空分组直接确认删除；分组下还有主机时，需在弹窗中选择这些主机要移动到的目标分组（默认为上级分组或「默认分组」）；若分组下还有子分组，需先删除子分组。
4. **一键部署**：进入「一键部署」先「新建部署模板」，选择模板类型：
   - **远程部署目录（可选）**：支持绝对路径（如 `/opt/app`）、`~/apps/app` 或相对用户主目录的路径；留空默认 `~/opsdeck-deploy/<模板ID>/`。模板文件、`{{dir}}`、Shell 步骤以及 Compose 的相对挂载/构建路径都以该目录为基准。
   - `Shell`：按顺序添加多个步骤（每步为一条多行 Shell 命令，编辑时自动展开高度，可上移/下移步骤调整顺序），可附加文件并在命令中用 `{{dir}}` 表示远程部署目录、`{{file:相对路径}}` 表示模板文件路径（例如 `sh {{file:scripts/install.sh}}`）。
   - `Docker Compose`：上传 `docker-compose.yml`（推荐标准文件名）及可选的其他文件（如 `.env` 会被 Compose 自动加载，也可上传子目录文件作为挂载或构建上下文）。可配置：Compose 操作（启动/更新 `up -d`、构建并启动 `up -d --build`、拉取镜像后启动 `pull && up -d`、强制重建 `up -d --force-recreate`、重启 `restart`、停止移除 `down`）、项目名（`-p`，留空默认 `opsdeck-<模板ID>`）、Compose 文件相对路径（上传多个 YAML 时指定主文件，如 `app/docker-compose.yml`）与额外参数（如 `--remove-orphans`）。部署时在远程部署目录执行 `docker compose --project-directory . -f <文件> [-f docker-compose.opsdeck.yml] -p <项目名> <操作>`（无 compose 插件时自动回退 `docker-compose`）。
   - **挂载目录 / 文件（可选）**：在 Compose 配置里添加挂载项：类型（目录 / 文件）、Compose 服务名（如 `web`）、宿主机路径（绝对路径如 `/data/nginx/html`，或相对部署目录如 `./html`、`./conf/nginx.conf`）、容器路径、是否只读。目录挂载会在部署前自动 `mkdir -p` 创建宿主机目录；文件挂载可选择源模板文件，把模板文件（支持子目录路径）写入宿主机目标路径；不选择源模板文件时直接使用宿主机上已存在的文件（部署前会检查存在且不是目录）。对应的 volume 由系统生成 `docker-compose.opsdeck.yml` override 自动注入到指定服务，无需修改 compose 文件本身。
   - **模板文件上传**：支持直接“添加文件”或“添加目录”（保留所选目录名），每个待上传文件都可以编辑相对路径（如 `conf/nginx.conf`）；部署时自动创建上级目录。
   在模板行点击「部署」，选择目标主机或分组后「开始部署」，页面会实时刷新每台主机每个步骤的进度与日志。
5. **批量执行**：进入「批量执行」勾选目标主机、输入命令并「开始执行」，结果区会实时刷新每台主机的输出与退出码，历史记录保存在下方。
6. **RDP 远程桌面**：在主机列表中点击 RDP 主机的「桌面」按钮，或进入左侧「RDP 桌面」页面在左侧 **RDP 主机目录树**中点击主机，都会**直接发起连接**并在浏览器内打开 Windows 桌面。目录树仅显示连接协议为 RDP 的主机，按分组层级展示（隐藏无 RDP 主机的分组），支持折叠分组、搜索与刷新；连接中点击目录中的其他主机会自动断开当前会话并连接新主机。断开后可点击「连接」重新连接。连接过程：平台校验权限并读取该主机的 RDP 凭据 → 浏览器加载内嵌的 IronRDP WASM 客户端 → 通过 `/api/rdp/proxy` WebSocket 建立 RDCleanPath 隧道（后端连接 `主机IP:端口`，完成 X.224 协商与 TLS 握手并把服务器证书链交回浏览器）→ 浏览器直接在 canvas 上渲染远程桌面并发送键鼠输入。工具栏可选择远程桌面分辨率（1024×768 至 3840×2160，连接前选择或连接中切换：优先动态调整，若当前会话不支持则自动断开并以新分辨率重新连接），画面自动等比缩放填满窗口可用区域；支持「断开」重连。连接后点击工具栏「文件传输」：
   - **上传到 Windows**：点击「选择文件」选取本地文件，文件会放入远程剪贴板，随后在远程 Windows 的资源管理器或桌面按 `Ctrl+V` 粘贴保存（支持多选，远程端按需拉取文件内容）；
   - **从 Windows 下载**：在远程 Windows 资源管理器中选中文件按 `Ctrl+C` 复制，文件列表会出现在「文件传输」面板（工具栏按钮会显示红色数量角标），点击「下载」或「全部下载」保存到浏览器默认下载目录。
   首次连接会加载约 5 MB 的 WASM 组件，请耐心等待。
7. **Web 终端与文件传输**：在主机列表点「终端」或进入「Web 终端」，页面左侧为常驻的**主机目录树**（按分组层级显示文件夹与数量，可展开 / 折叠，支持按名称、IP、分组搜索与刷新）；**点击目录中的某台主机即可直接打开对应终端标签**，再次点击其他主机可同时打开多个主机会话（每个会话一个标签页，标签上有连接状态圆点，可点击切换或点 × 关闭，关闭某个标签不影响其他会话；点击已有会话的主机会直接切换到该标签，不会重复打开；当前会话主机在目录树中高亮）。点击终端页「文件传输」可通过 SFTP 浏览远程目录、上传或下载文件（无需先连接终端，默认使用当前选中的主机）。连接后的操作命令与返回内容会自动记录到「操作记录」页面，可查看命令清单与终端回放。
8. **定时任务**：进入「定时任务」新建任务，填写 Cron 表达式（例如 `*/5 * * * *` 每 5 分钟、`0 2 * * *` 每天 02:00）、选择目标分组或主机、填写命令；支持立即执行。
9. **用户管理**：管理员可创建账号；界面不再选择或展示角色，新增账号默认普通用户，主机权限在「权限管理 → 主机授权」中按用户组或单个用户配置。
10. **系统设置**：管理员进入「系统设置」可配置「操作记录保存时间」（单位：天，0 表示永久保留）；超过保存期限的已结束操作记录会在保存设置时立即清理，并每小时自动清理一次，也可点击「立即清理过期记录」手动触发（当前为永久保留时不会清理）。下方「会话设置」可配置「会话无操作超时时间」（单位：分钟，0 表示不限制，最长 1440 分钟）：Web 终端和 RDP 远程桌面在指定时间内无键盘、鼠标操作会自动断开；后台每约 2 秒检查一次，对已经连接的会话同样生效。
11. **插件中心**：插件中心只管理插件的安装和生命周期——管理员点击「上传插件」安装 / 升级扩展（`.zip` 或仅远程动作的 `.json`，最大 20 MiB），可在插件卡片上启停或卸载。插件启用后会在左侧按其名称生成独立目录和功能入口（插件中心已归入「系统」目录）：声明了 `ui.entry` 的插件打开自带的管理页面（如 `esxi-manager` 的 ESXi 管理控制台），未提供 `ui` 的插件自动使用按 `actions` 生成的通用功能页，参数表单、目标主机选择与运行结果都在插件自己的页面内完成。开发插件必须遵循 [OpsDeck 插件标准 v1.1](docs/PLUGIN_STANDARD.md)：清单必填 SemVer 格式 `version` 与显式 `type`，禁止未知字段，参数键使用小写 snake_case；完整字段、运行时契约与 `ui` 管理页面规范见标准文档及 [JSON Schema](docs/plugin.schema.json)。示例插件见 `examples/plugins/`（`disk-check.json` 远程插件、`local-demo/` 本地脚本插件、`esxi-manager/` ESXi 管理本地插件），页面「插件标准」也可查看摘要。
12. **资产账号（凭据复用）**：进入左侧「资产账号」可新增 / 编辑 / 删除可复用的登录账号（登录用户 + 密码或 SSH 私钥），列表中展示每个账号被多少台主机引用；在「主机资产」新增或编辑主机时，在「资产账号（可复用）」下拉框选择已有账号后，登录用户与凭据即由账号统一提供，无需重复填写，同一账号可被多台主机复用；修改账号凭据或登录用户后，引用该账号的所有主机自动使用最新凭据。RDP 主机仅支持密码认证的账号；被主机引用的账号需先解除主机绑定后才能删除。

### 角色权限

> 角色不再在用户管理界面展示或分配，仅作为后端功能权限标识；主机资产的访问范围由「权限管理 → 主机授权」决定。

| 能力 | admin | operator | viewer |
| --- | --- | --- | --- |
| 查看工作台 / 主机 / 执行记录 / 部署记录 / 定时任务 / 操作记录 / 审计日志 | ✅ | ✅ | ✅ |
| 新增 / 编辑 / 删除主机、测试连接 | ✅ | ✅ | — |
| 新增 / 编辑 / 删除资产账号、在主机上绑定 / 解绑资产账号 | ✅ | ✅ | — |
| 一键部署与部署模板管理、批量执行、Web 终端与 SFTP 文件传输、RDP 远程桌面、删除操作记录、管理定时任务、运行远程插件 | ✅ | ✅ | — |
| 插件安装 / 启停 / 卸载（仅 admin）、运行本地脚本插件（仅 admin） | ✅ | — | — |
| 用户管理、系统设置 | ✅ | — | — |

## 构建与部署

```bash
make build          # 等价于 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o opsdeck .
./opsdeck
```

产物是单个静态二进制（前端资源与 xterm.js 已内嵌）。常见部署方式是 systemd，例如 `/etc/systemd/system/opsdeck.service`：

```ini
[Unit]
Description=OpsDeck 运维平台
After=network.target

[Service]
WorkingDirectory=/opt/opsdeck
ExecStart=/opt/opsdeck/opsdeck
Environment=OPS_ADDR=:8080
Environment=OPS_DB=/opt/opsdeck/data/ops.db
Environment=OPS_JWT_SECRET=请替换为足够长的随机字符串
Environment=OPS_SECRET_KEY=请替换为足够长的随机字符串
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
```

备份时只需拷贝 `OPS_DB` 指向的 SQLite 文件（运行中 WAL 模式建议同时拷贝 `-wal` / `-shm` 文件或使用 `sqlite3 .backup`）。

### Docker 镜像

仓库内置多阶段 `Dockerfile`，支持构建并推送 `linux/amd64`（x86）与 `linux/arm64` 多架构镜像（构建阶段默认使用 `GOPROXY=https://goproxy.cn,direct`，可用 `--build-arg GOPROXY=https://proxy.golang.org,direct` 覆盖）：

```bash
docker buildx build --platform linux/amd64,linux/arm64 \
  -t ccr.ccs.tencentyun.com/muzhou/opsdeck:latest --push .
```

运行容器（数据目录挂载到 `/app/data`）：

```bash
docker run -d --name opsdeck -p 8080:8080 \
  -v opsdeck-data:/app/data \
  -e OPS_JWT_SECRET=请替换为足够长的随机字符串 \
  -e OPS_SECRET_KEY=请替换为足够长的随机字符串 \
  ccr.ccs.tencentyun.com/muzhou/opsdeck:latest
```

容器内默认 `OPS_ADDR=:8080`、`OPS_DB=/app/data/ops.db`、`TZ=Asia/Shanghai`，内置健康检查 `GET /api/health`；首次启动会自动创建默认管理员 `admin` / `admin123`。

## 目录结构

```text
.
├── main.go                     # 入口：配置加载、DB 初始化、调度器/监测启动、优雅退出
├── internal/
│   ├── api/                    # Gin 路由与 HTTP 处理器
│   │   ├── router.go           # 路由注册、登录、内嵌静态资源服务
│   │   ├── hosts.go            # 主机 CRUD、测试连接、未保存主机的连通性测试
│   │   ├── accounts.go         # 资产账号 CRUD（可复用登录凭据）
│   │   ├── groups.go           # 新增分组/子分组、删除分组（主机迁移）
│   │   ├── deploy.go           # 一键部署模板、模板文件与部署记录
│   │   ├── exec.go             # 批量执行与执行记录
│   │   ├── terminal.go         # WebSocket ↔ SSH PTY 桥接（含操作记录钩子）
│   │   ├── rdp_proxy.go        # RDCleanPath WebSocket 代理（TCP + X.224 + TLS）与 RDP 凭据接口
│   │   ├── terminal_sessions.go # 操作记录列表 / 详情 / 删除
│   │   ├── rdp_records.go      # RDP 操作记录、录像分片上传与回放
│   │   ├── sftp.go             # SFTP 目录列表 / 上传 / 下载
│   │   ├── cron.go             # 定时任务 CRUD / 立即执行
│   │   ├── dashboard.go        # 工作台汇总
│   │   ├── audit.go            # 审计日志查询
│   │   ├── settings.go         # 系统设置 / 操作记录清理
│   │   ├── plugins.go          # 插件中心接口（上传 / 列表 / 启停 / 卸载 / 运行 / 运行记录）
│   │   └── users.go            # 用户管理（仅 admin）
│   ├── auth/                   # JWT 签发与校验
│   ├── config/                 # 环境变量配置
│   ├── database/               # SQLite 初始化、迁移、默认管理员
│   ├── middleware/             # 鉴权与角色校验中间件
│   ├── model/                  # GORM 数据模型
│   ├── security/               # AES-256-GCM 加解密（含单元测试）
│   └── service/
│       ├── ssh.go              # SSH 连接与命令执行
│       ├── account.go          # 资产账号凭据解析（主机连接时使用绑定账号凭据）
│       ├── deploy.go           # 多步骤部署执行服务（含文件上传与 compose 模式）
│       ├── exec.go             # 并发批量执行服务
│       ├── sftp.go             # SFTP 会话与远程目录操作
│       ├── terminal_record.go  # 终端会话记录器（命令识别 + 输出落库 + 截断）
│       ├── scheduler.go        # Cron 调度（数据库为准，启动时加载）
│       ├── plugin.go           # 插件包解析、安装 / 卸载、远程 / 本地动作执行
│       ├── rdp_check.go        # RDP 账号密码验证（X.224 / TLS / NLA CredSSP）
│       └── monitor.go          # 主机端口探测
├── examples/plugins/           # 插件示例（disk-check.json、local-demo 本地插件）
└── web/                        # 内嵌前端（index.html / style.css / app.js / vendor/xterm* / vendor/ironrdp*）
```

## 主要 API

除 `/api/health`、`/api/auth/login` 外均需 `Authorization: Bearer <token>`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/auth/login` | 登录，返回 JWT 与用户信息 |
| GET | `/api/auth/me` | 当前用户 |
| POST | `/api/auth/password` | 修改本人密码 |
| GET/POST | `/api/hosts` | 主机列表（`search` / `group`）/ 新增（`protocol` 为 `ssh` 或 `rdp`，默认 `ssh`；可选 `account_id` 绑定资产账号，绑定后无需传 `password` / `private_key`；返回 `account_id` / `account_name` 与由跳板路由计算出的 `jump_host_name` / `jump_route_name`） |
| PUT/DELETE | `/api/hosts/:id` | 编辑（`account_id=0` 表示解绑并改用手动凭据）/ 删除主机 |
| GET/POST | `/api/accounts` | 资产账号列表（`search`，返回 `host_count` / `has_secret`，不返回密文）/ 新增（`{name, username, auth_type, password? / private_key?, remark?}`） |
| PUT/DELETE | `/api/accounts/:id` | 编辑（`password` / `private_key` 留空表示保持原值；切换认证方式需提供新凭据；被 RDP 主机引用时不可切换为私钥）/ 删除（被主机引用时拒绝） |
| POST | `/api/hosts/:id/test` | 测试已保存主机的连接（SSH 登录测试 / RDP 通过 NLA/CredSSP 验证账号密码） |
| POST | `/api/host-check` | 用表单中的连接信息测试连通性（不保存到数据库，新增/编辑主机弹窗使用；SSH 按 IP / 分组匹配跳板路由，RDP 通过 NLA/CredSSP 验证账号密码；已保存的 RDP 主机凭据留空时复用数据库中的密码或资产账号） |
| GET | `/api/hosts/:id/rdp-credentials` | 获取 RDP 主机连接凭据（`{host_id, name, ip, port, username, password}`，仅 admin / operator，写入审计「打开远程桌面」） |
| GET | `/api/rdp/proxy?host_id=&token=` | RDCleanPath WebSocket 代理（仅 RDP 主机，目标地址强制取自数据库登记的主机 IP:端口；写入审计「RDP 连接」/「RDP 连接失败」） |
| GET/POST | `/api/jump-routes` | 跳板路由列表 / 新增（`{name, target_type, target_value, jump_host_id, enabled?, remark?}`，`target_type` 为 `host` / `group` / `cidr`） |
| PUT/DELETE | `/api/jump-routes/:id` | 更新（支持部分字段，如仅切换 `enabled`）/ 删除 |
| GET | `/api/groups` | 分组列表与统计（包含空分组，附带 `parent_id` 与主机总数 / 在线数） |
| POST | `/api/groups` | 新增分组/子分组 `{name, parent_id?}`，最多 5 级 |
| DELETE | `/api/groups/:id?move_to=` | 删除分组；分组下有主机时必须用 `move_to` 指定这些主机要移动到的分组；有子分组时需先删除子分组 |
| GET/POST | `/api/deploy/templates` | 部署模板列表 / 新建（`{name, description, type, work_dir?, steps:[{name, command}]}`，`type` 为 `shell` 或 `docker-compose`；Compose 模板可选 `compose_action` / `compose_project` / `compose_file` / `compose_extra_args` / `compose_mounts:[{kind, service, host_path, container_path, read_only, source_file?}]`） |
| PUT/DELETE | `/api/deploy/templates/:id` | 编辑 / 删除部署模板（删除时同时清理模板文件） |
| POST | `/api/deploy/templates/:id/files` | 上传模板文件（multipart `file`，可选 `path` 相对路径如 `conf/nginx.conf`；单文件 ≤ 10 MiB，每模板最多 20 个、总大小 ≤ 20 MiB） |
| DELETE | `/api/deploy/templates/:id/files/:fileId` | 删除模板文件 |
| GET/POST | `/api/deploy/runs` | 部署记录（`page` / `page_size` / `status` / `search`）/ 发起部署（`{template_id, host_ids?}` 或 `{template_id, group_id?}`） |
| GET/DELETE | `/api/deploy/runs/:id` | 部署详情（含每台主机每步进度与输出）/ 删除记录 |
| POST | `/api/exec` | 提交批量执行 `{command, host_ids}` |
| GET | `/api/executions` | 执行历史（`page` / `page_size` / `status` / `search`） |
| GET/DELETE | `/api/executions/:id` | 执行详情（含每台主机结果）/ 删除记录 |
| GET | `/api/terminal?host_id=&token=` | WebSocket 终端（`token` 走查询参数） |
| GET | `/api/terminal-sessions` | 操作记录列表（`page` / `page_size` / `search` / `status` / `protocol`，`protocol=ssh|rdp`） |
| GET | `/api/terminal-sessions/:id` | 操作记录详情（Web 终端含 `commands` 命令清单与 `output` 终端返回流；RDP 含 `resolution` / `video_size` / `disconnect_reason` 等元数据） |
| DELETE | `/api/terminal-sessions/:id` | 删除已结束的操作记录（同时删除录像分片） |
| GET | `/api/rdp-sessions/:id/video` | 回放 RDP 会话录像（按分片顺序拼接输出） |
| POST | `/api/rdp-sessions` | RDP 连接建立后创建操作记录（`host_id` / `resolution` / `video_mime` / `session_ref`） |
| POST | `/api/rdp-sessions/:id/chunks?seq=N` | 上传一个 RDP 录像分片（原始二进制，单分片 ≤ 16 MiB） |
| POST | `/api/rdp-sessions/:id/finish` | 结束 RDP 操作记录（写入断开原因与最终分辨率） |
| GET | `/api/sftp/list?host_id=&path=` | 列出远程目录（空路径为登录用户默认目录） |
| GET | `/api/sftp/download?host_id=&path=` | 下载远程文件 |
| POST | `/api/sftp/upload` | 上传文件（multipart：`host_id`、`path` 目标目录、`file`），同名覆盖 |
| GET/POST | `/api/cron` | 定时任务列表 / 新建 |
| PUT/DELETE | `/api/cron/:id` | 更新（支持部分字段）/ 删除 |
| POST | `/api/cron/:id/run` | 立即执行 |
| GET | `/api/dashboard/summary` | 工作台汇总 |
| GET | `/api/audits` | 审计日志（分页与筛选） |
| GET | `/api/plugins` | 插件列表（含解析后的动作 / 字段；普通用户仅返回已启用插件，admin 返回全部） |
| POST | `/api/plugins` | 上传并安装 / 升级插件（multipart `file`，支持 `.zip` 或 `.json`，最大 20 MiB；仅 admin） |
| PUT/DELETE | `/api/plugins/:id` | 启用 / 停用插件（`{enabled}`） / 卸载插件（删除文件、记录与运行历史；仅 admin） |
| POST | `/api/plugins/:id/run` | 运行插件动作（`{action_id, params, host_ids?}`；远程动作 admin / operator，本地动作仅 admin） |
| GET | `/api/plugins/:id/console?action_id=&params=&token=` | WebSocket 控制台代理：瞬时执行本地插件动作并由服务端中转连接（admin；不保存该动作的插件运行记录） |
| GET | `/api/plugins/runs` | 插件运行记录列表（`page` / `page_size` / `plugin_id`） |
| GET | `/api/plugins/runs/:id` | 插件运行详情（含参数 `params` 与各目标结果 `results`） |
| GET | `/api/settings` | 读取系统设置（含 `operation_record_retention_days`、`operation_record_total`、`session_idle_timeout_minutes`；仅 admin） |
| PUT | `/api/settings` | 更新系统设置（可只传需要修改的字段）：`operation_record_retention_days`（0-3650，0 为永久保留；保存后立即清理过期记录）、`session_idle_timeout_minutes`（0-1440，0 为不限制会话无操作超时；仅 admin） |
| POST | `/api/settings/cleanup-records` | 按当前保存策略立即清理过期操作记录（仅 admin） |
| GET/POST | `/api/users` | 用户列表 / 新建（仅 admin） |
| PUT/DELETE | `/api/users/:id` | 编辑 / 删除（仅 admin） |
| GET/POST | `/api/user-groups` | 用户组列表 / 新建用户组（`name`、`description`、`user_ids`，仅 admin） |
| PUT/DELETE | `/api/user-groups/:id` | 编辑用户组和成员（`user_ids` 省略时保持成员不变）/ 删除用户组（仅 admin） |
| GET/POST | `/api/host-grants` | 主机授权规则列表 / 新建（`user_group_id` 或 `user_id` 二选一，`target_type`, `target_id`, `actions`, `expires_at?`, `enabled?`, `remark?`，仅 admin） |
| PUT/DELETE | `/api/host-grants/:id` | 编辑 / 删除主机授权规则（仅 admin） |

## 已知限制与安全建议

- **主机指纹未校验**：SSH 客户端使用 `InsecureIgnoreHostKey`（运维平台常见的首次连接即信任模式），适合内网可信环境；若需防中间人，可在 `internal/service/ssh.go` 中接入 `known_hosts` 校验。
- **资产账号**：绑定资产账号的主机不在主机记录中保存独立凭据，连接（SSH、SFTP、Web 终端、批量执行、定时任务、一键部署、插件、主机监测与 RDP 凭据接口）时统一从账号解析登录用户、认证方式与凭据；修改账号后立即影响所有引用该账号的主机；账号仍使用同一 `OPS_SECRET_KEY` 加密，更换密钥后需重新录入凭据；RDP 主机仅可使用密码认证的账号；删除被引用的账号会被拒绝，需先在主机编辑弹窗中改回手动凭据或改绑其他账号。
- **私钥口令**：暂不支持带 passphrase 的私钥。
- **SSH 跳板路由**：跳板机需先作为主机登记在资产中（使用其自身的 IP / 端口 / 凭据），在「跳板路由」页面按主机 / 分组 / 网段配置；目标连接通过跳板机 SSH 的 `direct-tcpip` 通道建立隧道（相当于 `ProxyJump`），支持多级跳板（最多 5 级）；测试连接、批量执行、定时任务、Web 终端、SFTP、一键部署与在线监测都会自动按路由走跳板隧道；同一目标只允许一条路由；被跳板路由引用为跳板机的主机不可直接删除，需先修改或删除对应路由；删除主机时会自动清理以该主机为目标的跳板路由。旧版主机上的 `jump_host_id` 字段会在启动时自动迁移为主机跳板路由。
- **运行模式**：SQLite 单连接、任务调度与状态监测都在进程内，面向单实例部署；如要多副本部署，需要把存储换成 MySQL/PostgreSQL 并重新设计调度与监测的单例约束。
- **命令超时**：单条命令固定 60 秒超时，超时后强制关闭 SSH 会话并记录超时错误。
- **默认密钥**：`OPS_JWT_SECRET` 与 `OPS_SECRET_KEY` 的默认值仅供本地开发，上线前必须通过环境变量替换；请同时修改默认管理员密码。
- **RDP 操作记录与录像**：连接成功后浏览器创建 RDP 记录，用 `canvas.captureStream()` + `MediaRecorder` 录制桌面画面（编码优先级 MP4 > WebM（VP9 > VP8）），每约 5 秒产生一个分片并按 `seq` 顺序上传；后端将分片存入 `rdp_video_chunks` 表并累加 `video_size`，单会话上限 512 MiB（超限标记 `video_truncated` 并停止接收分片）。会话结束时前端停止录制、等待分片上传完成并调用结束接口写入断开原因与最终分辨率；WebSocket 连接断开时后端按前端生成的 `session_ref` 兜底结束仍未结束的记录（浏览器崩溃、网络中断等场景）；浏览器不支持录制或录制失败时仍保存会话元数据，仅无录像。回放时按 `seq` 顺序拼接分片输出，详情页以视频播放器展示。
- **操作记录**：Web 终端会话的命令按行识别并记录（全屏 TUI 程序内的按键只能按行部分识别），终端输出保留原始 ANSI 流用于回放，单会话最多保留 1 MiB（超出截断并标记）；进行中的会话每约 0.8 秒落库一次，结束后保存完整记录；会话记录不随主机删除而删除。保存时间在「系统设置」中配置（默认永久保留，可设 1-3650 天）；会话无操作超时时间也在「系统设置」中配置（默认 0 不限制，可设 1-1440 分钟），超时断开后 Web 终端操作记录会自动结束，RDP 远程桌面超时会写入审计「RDP 会话超时」；启用保存期限后，已结束且超过期限的记录会在保存设置时立即清理，并每小时自动清理一次；运行中的会话不会被清理；服务重启或正常关闭时，残留的「进行中」会话会自动标记为已结束（结束时间取最后一条命令 / 录像分片时间），避免记录长期停留在进行中。保存期限策略同时适用于 Web 终端与 RDP 操作记录，清理时会一并删除录像分片。
- **审计**：记录登录成功/失败与关键写操作（含 SFTP 上传/下载、删除操作记录）；Web 终端内的操作与返回内容记录在「操作记录」中，不写入审计日志。
- **一键部署**：部署时会把模板文件（含子目录）上传到目标主机的远程部署目录（默认 `~/opsdeck-deploy/<模板ID>/`，可在模板中自定义），Shell 步骤都在该目录下执行；步骤逐台主机顺序执行、失败即停止该主机后续步骤，主机之间最多 16 并发；单步命令超时 10 分钟，单步输出超过 5 万字符会截断保存；模板文件保存在 SQLite 中（单文件 ≤ 10 MiB，每模板最多 20 个、总大小 ≤ 20 MiB）；模板命令直接以主机登录用户执行，请谨慎编写并先在测试主机验证。
- **Docker Compose 模板**：项目名留空默认 `opsdeck-<模板ID>`（自定义仅支持小写字母、数字、`-`、`_`，最多 63 字符）；模板文件支持子目录路径，Compose 相对路径（挂载、构建上下文、env_file 等）以远程部署目录为基准（命令带 `--project-directory .`）；「拉取最新镜像后启动」对只有 `build` 没有 `image` 的服务可能失败，此类服务请使用「启动 / 更新」或「构建镜像并启动」；Compose 操作由主机上的 Docker Compose v2（`docker compose`）或 v1（`docker-compose`）执行。挂载的宿主机相对路径均位于远程部署目录内；绝对路径目录/文件需要登录用户有创建或写入权限；文件挂载若选择源模板文件，会把模板文件写入宿主机目标路径（保持主机路径，不保留模板内的子目录结构）；若不选择源模板文件，则要求目标文件已存在且不是目录；`docker-compose.opsdeck.yml` 为系统保留文件名，不可作为模板文件或 Compose 文件使用。
- **SFTP 文件操作**：仅支持浏览目录、上传和下载文件（同名覆盖），暂不支持在页面新建目录、重命名或删除；单文件上传上限 1 GiB，权限与 Web 终端一致（admin / operator）。
- **RDP 远程桌面**：需要浏览器支持 WebAssembly（Chrome / Edge / Firefox / Safari 新版）；支持 1024×768 至 3840×2160 常用分辨率：连接前选择直接以该分辨率建立会话；连接中切换优先通过 RDP Display Control 动态调整，未生效时自动断开并以新分辨率重新连接；若重连后远程主机仍只返回较低分辨率（例如虚拟机虚拟显卡/显示驱动最大仅支持 1280×720），页面会提示实际分辨率，需要到虚拟机宿主机调整虚拟显卡最大分辨率或安装增强驱动；画面自动等比缩放适应窗口大小；RDP 主机由平台后端直连目标 `IP:端口`，不使用 SSH 跳板路由，也不参与批量执行 / 定时任务 / 一键部署 / Web 终端；后端对 RDP 服务器 TLS 证书采用不校验策略（RDP 服务常见自签名证书），浏览器与平台之间传输的 RDP 密码来自 `/api/hosts/:id/rdp-credentials`，因此**公网部署务必启用 HTTPS/WSS**；Windows 需开启远程桌面（推荐启用 NLA / CredSSP），登录用户填写 Windows 账户名（如 `Administrator` 或 `DOMAIN\\user`）；支持键盘、鼠标、滚轮输入与本机 ↔ 远程 Windows 双向文本剪贴板同步：连接期间自动轮询本机剪贴板，本机新复制的内容会同步到远程（在 Windows 中 Ctrl+V 粘贴），在远程 Ctrl+C 复制的文本会优先写回本机剪贴板，写回失败会保留内容并在页面重新聚焦时重试；浏览器剪贴板 API 仅在 HTTPS 或 localhost 安全上下文可用，首次读取时请在浏览器地址栏允许剪贴板权限，仅支持纯文本（不支持图片 / 富文本）；Chrome 要求当前页面有焦点才能写剪贴板，复制后若已切走窗口，回到 OpsDeck 页面会自动补写；Windows 文件传输基于 RDP 剪贴板通道（CLIPRDR）实现：上传需在远程 Windows 中按 `Ctrl+V` 粘贴，下载需在 Windows 中按 `Ctrl+C` 复制文件后再点击下载，仅支持单个文件（不支持文件夹），大文件会占用浏览器内存，且依赖 Windows 端允许剪贴板文件传输（若被组策略禁用则无法使用）；不支持音频、打印机、驱动器重定向等功能。
