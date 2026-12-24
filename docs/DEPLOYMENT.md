# OpsDeck 部署文档

> 文档版本：2026-12-23  
> 适用架构：`linux/amd64`（x86_64）、`linux/arm64`（aarch64），以及 macOS / Windows 本地运行

## 1. 部署前准备

### 1.1 服务器要求

| 项目 | 建议 |
| --- | --- |
| 操作系统 | Linux（Ubuntu 22.04+/Debian 12+/Rocky 9+/Alpine 3.22 等） |
| 架构 | amd64 或 arm64 |
| CPU / 内存 | 1 核 1 GB 可运行；建议 2 核 2 GB 以上（并发执行与 RDP 转发） |
| 磁盘 | 程序约 35 MB；数据主要为 SQLite 数据库、操作记录（RDP 录像单会话最多 512 MiB）与模板文件，建议预留 10 GB 以上 |
| 时区 | 建议系统时区为 `Asia/Shanghai`；容器镜像已内置 `TZ=Asia/Shanghai` 与 Go 时区数据 |
| 浏览器 | 新版 Chrome / Edge / Firefox / Safari（RDP 需要 WebAssembly） |

### 1.2 网络与端口

| 方向 | 端口 / 协议 | 用途 |
| --- | --- | --- |
| 入站 | `8080/tcp` 或 `443/tcp`（经反向代理） | 浏览器访问管理后台与 API / WebSocket |
| 出站 | 目标主机 SSH 端口（默认 `22`，可为自定义） | Web 终端、SFTP、批量执行、部署、监测、跳板机连接 |
| 出站 | 目标主机 RDP 端口（默认 `3389`，可为自定义） | RDP 远程桌面代理直连 |
| 出站 | 跳板机 SSH 端口 | SSH 跳板路由隧道 |
| 出站 | 目标主机 Docker Engine / Compose | 一键部署 Docker Compose 模板时在目标主机执行 |

说明：

- 平台服务端必须能直连目标主机的 SSH / RDP 端口；跳板路由仅作用于 SSH 连接，RDP 主机不走跳板路由。
- 目标主机无需开放入站端口给平台之外的其他来源。
- 反向代理需支持 WebSocket Upgrade，并调大长连接超时（见第 6 节）。

## 2. 部署方式总览

| 方式 | 适用场景 | 说明 |
| --- | --- | --- |
| 二进制 + systemd | 物理机 / 虚拟机直接部署 | 单个静态二进制，前端资源已内嵌 |
| Docker 单容器 | 已有 Docker 环境 | 官方多架构镜像；数据卷挂载 `/app/data` |
| Docker Compose | 需要编排 / 统一管理配置 | 推荐配合 `.env` 文件与 Nginx 反向代理 |
| 源码运行 | 本地开发 / 调试 | `make run` 或 `go run .` |

## 3. 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `OPS_ADDR` | `:8080` | HTTP 监听地址 |
| `OPS_DB` | `data/ops.db`（容器内 `/app/data/ops.db`） | SQLite 数据库文件路径；首次启动自动创建目录与数据库 |
| `OPS_PLUGIN_DIR` | `OPS_DB` 同目录下 `plugins/`（容器内 `/app/data/plugins`） | 插件包解压与本地脚本目录；随数据目录一起备份 |
| `OPS_JWT_SECRET` | 开发用默认值 | JWT 签名密钥，**生产必须修改为足够长的随机字符串**；修改后所有已登录会话失效 |
| `OPS_SECRET_KEY` | 开发用默认值 | 主机密码 / 私钥加密密钥（SHA-256 派生 AES-256）；**生产必须修改**；修改后既有凭据无法解密 |
| `OPS_ADMIN_PASSWORD` | `admin123` | 仅当 `users` 表为空（首次初始化）时用于创建默认管理员 `admin`；后续修改该变量不会改变已有密码 |
| `TZ` | 镜像内 `Asia/Shanghai` | 调度任务与日志使用的本地时区；二进制部署需系统安装 tzdata |

> 密钥生成示例：`openssl rand -base64 48`

## 4. 方式一：二进制 + systemd 部署

### 4.1 构建

在开发机或目标机执行：

```bash
make build
# 等价于：CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o opsdeck .
```

产物为单个静态二进制 `opsdeck`（约 35 MB，前端与 WASM 资源已内嵌）。如需在 amd64 机器上为 arm64 构建：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o opsdeck-arm64 .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o opsdeck-amd64 .
```

### 4.2 安装

```bash
sudo useradd --system --home-dir /opt/opsdeck --shell /usr/sbin/nologin opsdeck
sudo mkdir -p /opt/opsdeck/data /etc/opsdeck
sudo cp opsdeck /opt/opsdeck/opsdeck
sudo chmod 755 /opt/opsdeck/opsdeck
sudo chown -R opsdeck:opsdeck /opt/opsdeck
```

创建环境变量文件 `/etc/opsdeck/opsdeck.env`（权限 `600`）：

```bash
sudo tee /etc/opsdeck/opsdeck.env >/dev/null <<'EOF'
OPS_ADDR=:8080
OPS_DB=/opt/opsdeck/data/ops.db
OPS_JWT_SECRET=请替换为随机字符串
OPS_SECRET_KEY=请替换为随机字符串
EOF
sudo chmod 600 /etc/opsdeck/opsdeck.env
sudo chown root:root /etc/opsdeck/opsdeck.env
```

创建 systemd 单元 `/etc/systemd/system/opsdeck.service`：

```ini
[Unit]
Description=OpsDeck 运维平台
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=opsdeck
Group=opsdeck
WorkingDirectory=/opt/opsdeck
EnvironmentFile=/etc/opsdeck/opsdeck.env
ExecStart=/opt/opsdeck/opsdeck
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
```

启动并设置开机自启：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now opsdeck
sudo systemctl status opsdeck
curl http://127.0.0.1:8080/api/health
```

查看日志：

```bash
sudo journalctl -u opsdeck -f
```

## 5. 方式二：Docker 部署

仓库提供多阶段 `Dockerfile`，构建上下文排除 `data/`、二进制与数据库文件。

### 5.1 拉取已推送镜像

镜像地址（多架构 manifest，自动匹配宿主架构）：

```bash
docker pull ccr.ccs.tencentyun.com/muzhou/opsdeck:latest
```

运行：

```bash
docker run -d --name opsdeck \
  --restart unless-stopped \
  -p 8080:8080 \
  -v opsdeck-data:/app/data \
  -e OPS_JWT_SECRET="$(openssl rand -base64 48)" \
  -e OPS_SECRET_KEY="$(openssl rand -base64 48)" \
  ccr.ccs.tencentyun.com/muzhou/opsdeck:latest
```

> 注意：上面示例会把随机密钥通过环境变量传入，容器重建后若密钥改变将导致登录态失效 / 凭据无法解密。**生产环境请将密钥固定保存在 `.env` 或密钥管理系统中**。

容器内默认：

- `OPS_ADDR=:8080`
- `OPS_DB=/app/data/ops.db`
- `TZ=Asia/Shanghai`
- 时区数据已内嵌到二进制（`time/tzdata`），无需额外安装 `tzdata`
- 已安装 `ca-certificates`（Alpine 基础镜像自带）
- 数据目录 `/app/data`（声明为 `VOLUME`）
- 健康检查：每 30 秒请求 `http://127.0.0.1:8080/api/health`

### 5.2 Docker Compose 示例

`docker-compose.yml`：

```yaml
services:
  opsdeck:
    image: ccr.ccs.tencentyun.com/muzhou/opsdeck:latest
    container_name: opsdeck
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:8080"
    env_file:
      - .env
    volumes:
      - opsdeck-data:/app/data
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/api/health"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 5s

volumes:
  opsdeck-data:
```

`.env`（权限建议 `600`）：

```dotenv
OPS_JWT_SECRET=请替换为随机字符串
OPS_SECRET_KEY=请替换为随机字符串
OPS_ADMIN_PASSWORD=请替换为初始管理员密码
TZ=Asia/Shanghai
```

启动：

```bash
docker compose up -d
docker compose logs -f opsdeck
curl http://127.0.0.1:8080/api/health
```

### 5.3 自行构建并推送多架构镜像

需要 Docker Buildx 且支持 `linux/amd64`、`linux/arm64`：

```bash
# 如使用私有镜像仓库，先登录
# docker login ccr.ccs.tencentyun.com

docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t ccr.ccs.tencentyun.com/muzhou/opsdeck:latest \
  --push .
```

说明：

- 构建阶段使用 `golang:1.27-alpine`，通过 `TARGETOS/TARGETARCH` 交叉编译纯静态二进制；模块代理默认 `GOPROXY=https://goproxy.cn,direct`，可用 `--build-arg GOPROXY=...` 覆盖；
- 运行阶段使用 `alpine:3.22`，仅包含二进制、CA 证书与基础工具（busybox wget 用于健康检查）；
- 镜像默认以 root 运行以便直接挂载宿主机目录；如需非 root 运行，请自行在 Dockerfile 中创建用户并确保 `/app/data` 可写；
- 可用以下命令确认多架构 manifest：

```bash
docker buildx imagetools inspect ccr.ccs.tencentyun.com/muzhou/opsdeck:latest
```

输出应包含 `linux/amd64` 与 `linux/arm64` 两个平台（Buildx 可能同时生成 `unknown/unknown` 的 attestation manifest，可忽略）。

## 6. 反向代理与 HTTPS（生产推荐）

RDP 凭据与 WebSocket 认证 token 会在浏览器与平台之间传输，**公网 / 跨网段部署务必启用 HTTPS / WSS**。同时 Web 终端与 RDP 代理都是长连接 WebSocket，反向代理需要：

- 转发 `Upgrade` / `Connection` 头；
- 关闭代理缓冲（`proxy_buffering off`）；
- 调大读写超时（例如 1 小时），否则空闲会话会被代理断开；
- 允许 SFTP 上传的大请求体（单文件上限 1 GiB；不通过代理使用 SFTP 时可适当减小）。

### 6.1 Nginx 示例

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}

server {
    listen 443 ssl http2;
    server_name ops.example.com;

    ssl_certificate     /etc/nginx/ssl/ops.example.com.crt;
    ssl_certificate_key /etc/nginx/ssl/ops.example.com.key;

    # SFTP 上传单文件上限 1 GiB；如不使用 SFTP 可调小
    client_max_body_size 1100m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_buffering off;
    }
}

server {
    listen 80;
    server_name ops.example.com;
    return 301 https://$host$request_uri;
}
```

### 6.2 Caddy 示例

```caddy
ops.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

Caddy 默认支持 WebSocket 与 HTTPS 自动证书，可按需通过 `transport http { read_timeout 1h write_timeout 1h }` 调整长连接超时。

### 6.3 纯 HTTP 场景

内网临时使用可直接访问 `http://服务器IP:8080`。如通过 HTTP 访问，**RDP 凭据接口返回的密码为明文传输**，请确保处于可信内网，或改用 HTTPS。

## 7. 首次启动与初始化

1. 启动后访问 `http://<服务器IP>:8080`（或反向代理域名）；
2. 首次启动且用户表为空时自动创建管理员：
   - 用户名：`admin`
   - 密码：`OPS_ADMIN_PASSWORD`（未设置则为 `admin123`）
3. 登录后立即在右上角「修改密码」中修改管理员密码；
4. 确认 `OPS_JWT_SECRET`、`OPS_SECRET_KEY` 已设置为生产密钥（不要使用默认值）；
5. 在「主机资产」中新增主机 / 分组，按需配置「跳板路由」「一键部署」等。

> 说明：`OPS_ADMIN_PASSWORD` 只在用户表为空时生效；后续修改环境变量不会重置已有管理员密码。若忘记管理员密码，可恢复备份数据库或重新初始化数据（会丢失业务数据）。

## 8. 数据持久化、备份与恢复

### 8.1 数据位置

- 二进制部署：`OPS_DB`（默认 `data/ops.db`）及同目录 `ops.db-wal`、`ops.db-shm`；插件文件目录 `plugins/`（`OPS_PLUGIN_DIR`，默认与数据库同目录）
- 容器部署：数据卷 `/app/data`（含 `ops.db`、`-wal`、`-shm` 及 `plugins/`）
- 数据库采用 WAL 模式，运行中直接拷贝单个 `.db` 文件可能不一致

### 8.2 备份

推荐使用 SQLite 在线备份（需要 `sqlite3` 客户端）：

```bash
sqlite3 /opt/opsdeck/data/ops.db ".backup '/opt/opsdeck/backup/ops-$(date +%Y%m%d-%H%M%S).db'"
```

容器内备份（示例）：

```bash
docker exec opsdeck sh -c 'sqlite3 /app/data/ops.db ".backup /app/data/backup.db"' 2>/dev/null || \
docker run --rm -v opsdeck-data:/data -v "$PWD":/backup alpine:3.22 \
  sh -c 'apk add --no-cache sqlite >/dev/null 2>&1 || true; cp /data/ops.db /backup/ops-$(date +%Y%m%d).db'
```

如未安装 sqlite3，也可在停止服务后同时拷贝 `ops.db`、`ops.db-wal`、`ops.db-shm` 三个文件。

备份内容包含主机凭据密文、审计与操作记录，请按敏感数据妥善保管；恢复时需使用与备份时相同的 `OPS_SECRET_KEY` 才能解密主机凭据。如使用插件，请同时备份 `OPS_PLUGIN_DIR`（插件文件及其清单），数据库中的 `plugins` / `plugin_runs` 表会记录插件元数据与运行历史。

### 8.3 恢复

```bash
sudo systemctl stop opsdeck
sudo cp /opt/opsdeck/backup/ops-YYYYMMDD-HHMMSS.db /opt/opsdeck/data/ops.db
sudo rm -f /opt/opsdeck/data/ops.db-wal /opt/opsdeck/data/ops.db-shm
sudo chown opsdeck:opsdeck /opt/opsdeck/data/ops.db
sudo systemctl start opsdeck
```

容器部署：停止容器后用备份替换卷内 `ops.db`，删除旧 `-wal` / `-shm`，再启动容器。

## 9. 升级与回滚

1. 升级前备份数据库；
2. 二进制部署：替换 `/opt/opsdeck/opsdeck` 后 `systemctl restart opsdeck`；
3. Docker 部署：`docker pull ...` 后 `docker compose up -d`（或重建容器）；
4. 启动时自动执行 GORM AutoMigrate 增量建表 / 加列（例如新增 `protocol`、`session_idle_timeout_minutes` 等设置），并自动修复残留的 `running` 操作记录；
5. 回滚：停止服务 → 恢复旧版本二进制 / 镜像 → 恢复对应时期数据库备份（旧版本通常可兼容新库结构，但涉及破坏性迁移时请同时回滚数据库）。

## 10. 监控与日志

- 健康检查：`GET /api/health` 返回 `{"status":"ok","time":"..."}`；
- 容器已内置 `HEALTHCHECK`；Kubernetes / 负载均衡可直接探测该接口；
- 二进制部署日志输出到 stdout/stderr，由 systemd journal 收集；
- 主机在线状态：后台每 30 秒 TCP 探测一次（SSH 主机命中跳板路由时经跳板探测，RDP 主机直接探测 3389）；
- 应用内「审计日志」记录关键写操作；「操作记录」记录 Web 终端与 RDP 远程桌面会话（RDP 含画面录像）；
- 注意：请确保日志与备份目录权限受控，不要在公开渠道泄露数据库备份。

## 11. RDP 远程桌面部署注意事项

- 浏览器访问必须能加载 `/vendor/ironrdp/rdp_client.js` 与 `rdp_client_bg.wasm`（由二进制内嵌提供，无需额外静态服务器）；如反向代理设置了静态资源规则，请放行 `/vendor/`；
- 平台服务端需能直连 Windows 主机 RDP 端口（默认 3389）；RDP 代理为 WebSocket 长连接，反向代理需按第 6 节配置；
- 目标 Windows 需开启远程桌面（推荐启用 NLA / CredSSP），并允许登录用户远程登录；
- 虚拟机场景若最大分辨率被限制（例如只有 1280×720），请在宿主机调整虚拟显卡配置 / 安装增强驱动：

  - Hyper-V：`Set-VMVideo -VMName "<VM>" -HorizontalResolution 1920 -VerticalResolution 1080 -ResolutionType Single`（关机后生效，一般最高 1920×1200）
  - VMware：安装 VMware Tools，`.vmx` 中配置 `svga.maxWidth` / `svga.maxHeight` / `svga.vramSize`
  - VirtualBox：安装 Guest Additions，可用 `VBoxManage setextradata "<VM>" CustomVideoMode1 1920x1080x32`
  - Proxmox / KVM：使用 `virtio-gpu` 或 `qxl` 并安装对应 Windows 驱动

- 文件传输依赖 RDP 剪贴板通道（CLIPRDR）：上传时选择文件后在 Windows 中按 `Ctrl+V` 粘贴；下载时在 Windows 中选中文件 `Ctrl+C` 后，在页面「文件传输」面板点击下载；需确保 Windows 未通过组策略禁用剪贴板文件重定向。
- 文本剪贴板同步依赖浏览器的 Clipboard API：必须通过 HTTPS（或 `localhost`）访问 OpsDeck，并在浏览器提示时允许剪贴板权限；HTTP 非 localhost 地址不是安全上下文，浏览器会禁止读写剪贴板。仅同步纯文本，首次授予权限后既支持本机复制 → 远程 Windows `Ctrl+V` 粘贴，也支持远程 `Ctrl+C` → 本机粘贴。

## 12. 常见问题排查

| 现象 | 排查思路 |
| --- | --- |
| 无法登录 | 确认 `users` 表非空后 `OPS_ADMIN_PASSWORD` 不再生效；检查是否修改过 `OPS_JWT_SECRET`；默认账号仅首次初始化创建 |
| 登录后立即掉线 / 401 | 是否修改了 `OPS_JWT_SECRET`，或反向代理未正确转发请求头 / Cookie 无关（JWT 在 localStorage 与 Authorization 头） |
| 主机凭据无法解密 / 连接报解密错误 | 是否修改了 `OPS_SECRET_KEY`；恢复原密钥或重新录入主机凭据 |
| 主机测试连接失败 | 检查平台服务器到目标主机端口连通性（防火墙 / 安全组）；SSH 主机检查跳板路由配置与跳板机连通性；RDP 主机仅探测 TCP 端口 |
| Web 终端连接成功但无输出 / 立即断开 | 检查目标主机 PTY / shell 配置；反向代理是否支持 WebSocket 且超时足够长；查看服务端日志与浏览器控制台 |
| 反向代理下 Web 终端 / RDP 很快断开 | 增大代理 `proxy_read_timeout` / `proxy_send_timeout`，关闭 `proxy_buffering` |
| RDP 提示 WASM 加载失败 | 检查 `/vendor/ironrdp/rdp_client.js`、`rdp_client_bg.wasm` 是否可访问且 MIME 类型为 `application/javascript` / `application/wasm`；清除浏览器缓存或检查反向代理拦截规则 |
| RDP 分辨率不生效 | Windows 虚拟机显示驱动可能限制了最大分辨率；页面会提示实际分辨率并回退；参考第 11 节调整虚拟机显示配置；连接前选择分辨率再连接会以初始尺寸协商 |
| RDP 文件传输无反应 | 确认 Windows 允许剪贴板文件传输（未禁用剪贴板重定向）；上传需要在 Windows 中按 Ctrl+V 粘贴；下载需要在 Windows 中按 Ctrl+C 复制文件后点击「下载」 |
| RDP 剪贴板复制后无法粘贴 | 确认页面通过 HTTPS 或 localhost 访问（HTTP 非 localhost 无法使用浏览器剪贴板 API）；在地址栏允许本站点的剪贴板权限并保持页面在前台；仅支持纯文本，远程 Windows 中需按 Ctrl+V 粘贴；若仍失败可断开后重新连接 |
| 操作记录一直显示进行中 | 升级到包含启动 / 关闭清理逻辑的版本；服务重启会自动把残留 `running` 记录标记为已结束；如仍存在可检查是否被旧进程占用同一数据库 |
| 会话无操作超时没有生效 | 检查「系统设置 → 会话设置」是否保存且非 0；后台每约 2 秒检查一次，Web 终端输入 / resize 与 RDP 输入会刷新活动时间；超时后 Web 终端显示超时退出消息，RDP 写审计「RDP 会话超时」 |
| 数据库锁定 / 写入失败 | 确认只有一个平台实例使用同一个 SQLite 文件；不要把同一 DB 挂给多个副本；检查数据目录磁盘空间与权限 |
| 定时任务时间不对 | 检查 `TZ` 环境变量与系统时区；Cron 使用本地时区；容器镜像默认 `Asia/Shanghai` 且已内嵌时区数据 |
| Docker 镜像拉取架构不匹配 | 使用多架构 manifest 镜像；通过 `docker buildx imagetools inspect` 确认包含目标平台；旧 Docker 需开启 Buildx / containerd 支持 |

## 13. 安全加固清单

- [ ] 修改默认管理员密码（登录后右上角「修改密码」）
- [ ] 设置随机且足够长的 `OPS_JWT_SECRET`、`OPS_SECRET_KEY` 并妥善备份
- [ ] 使用 HTTPS / WSS 反向代理对外提供服务，限制来源 IP（安全组 / 防火墙）
- [ ] 不要将 SQLite 数据库、`.env`、备份文件提交到代码仓库或暴露到公网
- [ ] 按最小权限分配角色：只读成员使用 `viewer`，日常运维使用 `operator`，仅管理员保留 `admin`
- [ ] 定期备份数据库并验证可恢复性
- [ ] 限制容器 / 服务运行用户对数据目录的权限；定期更新基础镜像与依赖
- [ ] 审计日志与操作记录按合规要求设置保存期限（系统设置 → 操作记录保存时间 / 会话无操作超时）
- [ ] 目标 Windows 主机使用强密码，开启 NLA，限制 RDP 来源为平台服务器地址
- [ ] 仅单实例运行，避免多个进程同时使用同一 SQLite 数据库
- [ ] 仅安装可信插件：`local` 类型插件会在平台服务器执行插件包内脚本，`remote` 类型插件会在目标主机执行管理员定义的命令；插件文件目录 `OPS_PLUGIN_DIR` 权限应与数据库一致严格限制

## 14. 部署验证清单

部署完成后建议逐项验证：

1. `curl http://127.0.0.1:8080/api/health` 返回 `status: ok`（或 `https://域名/api/health`）；
2. 浏览器登录成功，修改管理员密码；
3. 新增分组与 SSH 主机，点击「测试连接」成功，Web 终端可交互并生成操作记录；
4. 配置跳板路由后，经跳板主机测试连接与 Web 终端成功；
5. 新增 RDP 主机（协议选 RDP，默认 3389），点击「桌面」直接连接成功；切换分辨率、文件传输与键盘鼠标操作正常；
6. 创建 Shell / Docker Compose 部署模板并执行一次部署；
7. 执行批量执行与定时任务（可先「立即执行」验证）；
8. 在「系统设置」中配置操作记录保存时间与会话无操作超时，确认保存成功并写审计日志；
9. 停止并重新启动服务后，历史数据仍在，残留进行中操作记录自动变为已结束。
