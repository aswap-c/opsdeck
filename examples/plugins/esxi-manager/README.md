# ESXi 管理插件（`esxi-manager`）

符合 [OpsDeck 插件标准 v1.1](../../../docs/PLUGIN_STANDARD.md) 的 `local` 插件，通过 HTTPS vSphere SOAP API 接入并管理一台或多台独立 VMware ESXi 主机。后端只依赖 Python 3 标准库，不需要在平台安装 `pyvmomi`、`govc` 等组件；远程控制台前端内嵌 noVNC 1.7.0（许可证见 [third_party/novnc](third_party/novnc/)）。

![ESXi 快照管理器（脱敏示例数据）](../../../docs/screenshots/esxi-snapshot-manager.png)

## 功能页面

插件安装并启用后，**插件中心只负责安装 / 升级 / 启停 / 卸载**；实际管理功能在左侧「ESXi 管理」目录的「管理页面」中提供（页面由插件包内 `ui/index.html` 提供，经 OpsDeck 宿主桥接调用本插件动作）。页面包含：

- 主操作区顶部标签保留 **主机概览 / 虚拟机 / 数据存储**；配置多台 ESXi 主机时，页头显示「当前 ESXi 主机」下拉框（显示名称 + 地址），切换主机后清空原主机的虚拟机清单、详情、数据存储和待保存编辑、输入提示与缓存并重新加载当前页；仅配置一台时隐藏下拉框。
- **主机管理页面**：页头「管理主机」入口打开独立的主机管理页面（隐藏主操作区标签和主机统计，提供「← 返回主机」）。页面列出全部已配置 ESXi 主机的显示名称、主机标识、地址、端口、API 路径、登录用户、TLS 校验状态，以及「默认主机」「当前主机」标记和「进入主机 / 编辑 / 设为默认 / 删除」操作。点击「进入主机」会切换到该主机并打开它的主机概览；可在该页点击「＋ 添加主机」新增主机（密码在浏览器内使用插件 RSA 公钥按 RSA-OAEP-SHA256 加密，后端解密后写入权限 `600` 的本地配置文件）。编辑可修改显示名称、地址、端口、API 路径、用户名、TLS 校验和密码（密码留空表示保持原密码）；「设为默认」通过 `host_edit` 的 `make_default=是` 设置未指定主机时使用的默认主机；「删除」需确认且只会删除 OpsDeck 本地配置，不会删除 ESXi 主机上的虚拟机或数据，并强制至少保留一台主机。
- **后台登录**：页头提供「后台登录」按钮，按当前选中的 ESXi 主机在新窗口打开 Host Client 登录页 `https://<主机>:<端口>/ui/`；切换 ESXi 主机后链接与标题同步切换，多主机配置不会跳错主机。该入口使用浏览器访问 ESXi，首次访问自签名证书需要按浏览器提示信任；OpsDeck 不会把保存的 ESXi 密码带入或自动填充，登录时需手动输入 ESXi 账号密码。
- **主机概览**标签：顶部摘要卡片 + 结构化仪表盘，支持刷新；仪表盘展示主机状态标签（连接 / 电源等）、运行时长与启动时间、主机信息（管理地址、硬件型号、处理器、API 信息、TLS 校验、维护模式）、CPU / 内存 / 数据存储使用率进度条、虚拟机开机 / 关机 / 挂起数量、数据存储与网络清单；许可证卡片会在免费 Hypervisor 等限制 API 写操作的许可下高亮提示；原始文本输出收进「查看原始输出」折叠区
- **虚拟机**标签：ESXi Host Client 风格主从布局——左侧可搜索虚拟机清单（状态点 / 系统 / IP），点击后右侧显示该虚拟机的状态与管理页：右侧操作区提供 **电源下拉框 / 控制台 / 编辑 / 克隆 / 快照 / 删除**（克隆与删除在源虚拟机开机或挂起时禁用并提示先关机）；点击「电源」下拉框选择开机、关机、强制断电、重启、强制重启或挂起后，只弹出确认框询问是否对当前虚拟机执行该操作，点击「确认执行」即提交（确认参数自动为「是」），无需再填写虚拟机名称、操作或确认执行选项；下方展示基本信息、IP、VMware Tools、CPU / 内存、磁盘 / 网卡 / CD-DVD 硬件详情与快照摘要
- **数据存储**标签：顶部汇总数据存储数量、可访问数量、总容量、已用 / 可用空间与总使用率；下方表格列出每个数据存储的名称（附数据存储 URL）、类型（VMFS / NFS 等）、容量、已用、可用、使用率进度条和可访问状态，每行提供「浏览文件」。进入文件浏览器后可沿面包屑导航、返回存储列表、刷新、新建文件夹；文件表格显示名称、类型、大小、修改时间，可进入文件夹、重命名 / 移动到其他文件夹或其他数据存储、删除文件 / 文件夹（需在对话框确认，文件夹递归删除并有风险提示）。以 `.` 开头的 VMFS 系统隐藏目录不显示且禁止操作；不可访问的数据存储禁用浏览按钮；切换主机时文件浏览器状态会重置。文件浏览使用 `HostDatastoreBrowser.SearchDatastore_Task`，新建、移动、删除分别使用 `FileManager.MakeDirectory`、`MoveDatastoreFile_Task`、`DeleteDatastoreFile_Task`。当前页面不提供文件上传 / 下载。
- **虚拟机远程控制台**：点击「控制台」打开大尺寸控制台窗口，内嵌 noVNC 在浏览器中显示虚拟机画面并转发键盘 / 鼠标输入；支持点击画面聚焦、`Ctrl+Alt+Del`、重新连接和关闭。控制台仅对开机中的虚拟机可用（关机 / 挂起时按钮禁用）。平台后端使用一次性 WebMKS 票据连接 ESXi 并中转 WebSocket，浏览器不会拿到票据；需要当前 ESXi 账号具有控制台交互权限，且平台到 ESXi 的 443 端口可访问。
- **编辑设置**：点击「编辑」按 ESXi Host Client「编辑设置」样式展示：顶部为「添加硬盘 / 添加网络适配器 / 添加其他设备」工具栏，下方为 CPU、内存、硬盘、SCSI / SATA / USB 控制器、网络适配器、CD/DVD 驱动器、显卡的硬件清单；支持修改 vCPU、内存（GB / MB）、硬盘容量（只能增大）、控制器类型（SCSI：LSI Logic SAS / LSI Logic / BusLogic / VMware Paravirtual；USB：USB 3.1 / USB 2.0；SATA 仅支持 AHCI）、网络适配器所属网络与连接状态、CD/DVD 的介质类型（数据存储 ISO 文件可点击「选择 ISO…」填写路径，或切换为客户端设备）与连接状态、显卡（默认设置，或自定义显示器数量 1-10 与显存 4-2048 MB）；名称与备注收在折叠的「名称与备注」区域；保存即确认（确认参数自动为「是」）。
- **添加与移除设备**：「添加硬盘」输入容量（多数据存储时选择存储，可选精简 / 厚置备）、「添加网络适配器」选择网络与类型、「添加其他设备」可添加 CD/DVD 驱动器（填写 ISO 路径）、USB / SCSI / SATA 控制器，加入后进入「待保存」列表；每行的「×」可标记移除硬盘、网络适配器、CD/DVD 驱动器或控制器（再次点击可撤销）。硬盘移除只从虚拟机摘除，数据存储中的 VMDK 文件保留；控制器仍连接有未同时移除的硬盘 / CD-ROM 时，保存会提示先移除其下设备，可将控制器与子设备一起标记移除后保存。点击「保存修改」统一提交。修改 vCPU / 内存仍需虚拟机处于关机状态；虚拟机开机时，虚拟硬件变更会直接提交给 ESXi，由 ESXi 与客户机热插拔能力决定：网卡切换网络 / 连接状态、CD/DVD 连接与介质切换等通常可在线生效，移除网卡 / 设备等热操作需要 VMware Tools 与客户机支持，失败时 ESXi 返回原因（插件会附加“可能需要关闭虚拟机”的提示）；保存失败时不会保留这批「待保存」新增设备并恢复原硬件列表，失败后需重新添加。
- **单功能操作对话框**：点击 **控制台 / 编辑 / 克隆 / 快照 / 删除** 时只显示对应操作的表单（编辑为硬件设置样式，控制台为独立的远程画面窗口）；从「电源」下拉框选择操作后只显示确认框（标题、当前虚拟机与所选操作、警告提示和「确认执行 / 取消」按钮），不再显示可编辑字段。弹窗只保留操作标题、当前虚拟机（如 `my-vm · 开机`）和必要表单，提示精简，结果区域执行后才显示。完整入口收在虚拟机清单顶部「更多操作」下拉菜单中（电源管理 / 创建虚拟机 / 克隆虚拟机 / 编辑配置 / 从清单移除 / 彻底删除 / 注册虚拟机 / 快照管理）；其中「电源管理」仍打开原手动表单（可查看状态或手动选择操作与确认项）。
- **克隆虚拟机**：点击虚拟机右侧「克隆」打开独立克隆对话框，自动填入当前虚拟机作为源；填写新虚拟机名称、可选目标数据存储（留空与源相同）、克隆后是否开机，并将「确认执行」选为「是」后提交 `clone_vm`（`CloneVM_Task`）。源虚拟机必须关机；克隆成功后会重新加载虚拟机清单，新虚拟机出现在同一 ESXi 主机上。
- **快照管理**：点击虚拟机右侧「快照」打开 ESXi 风格快照管理器：顶部工具栏提供 **生成快照 / 还原快照 / 删除快照 / 全部删除 / 编辑快照 / 整合快照 / 刷新**；下方是虚拟机根节点与「您在此处」当前状态标记的树形快照列表（缩进表示层级、当前快照带标记），点击快照行选中后对应按钮启用，底部显示所选快照的创建时间、状态与说明。删除快照只删除所选快照并保留子快照；「全部删除」删除整棵快照树；「整合快照」调用 `ConsolidateVMDisks_Task` 合并可合并的快照磁盘增量（不一定改变快照树）。
- 顶部概况卡和虚拟机详情仍会显示数据存储摘要；完整清单和文件管理在「数据存储」标签页中。`datastores` 默认保持文本表格输出（`format=json` 返回结构化概览），并通过 `operation=browse|mkdir|move|delete` 提供文件浏览与变更；文件变更操作必须传 `confirm=是`。

页面中的虚拟机名称输入框带自动补全（从 `vm_inventory` 结构化清单读取）；所有执行结果直接显示在对应操作对话框下方。核心动作同时仍可通过插件运行 API 调用。

## 动作（页面底层能力）

所有面向主机的动作都支持可选参数 `target_host`（配置文件中的主机标识，例如 `esxi-1`）；留空时使用默认主机（旧版单主机配置隐式标识为 `default`）。页面会自动携带当前选中的主机标识。

| 动作 ID | 名称 | 超时 | 说明 |
| --- | --- | --- | --- |
| `host_list` | 已配置主机列表 | 15s | 返回 `{hosts, default_host, host_public_key}` JSON：主机标识、显示名称、地址、端口、用户名、默认标记与添加主机用的 RSA 公钥（SPKI DER Base64）；不返回密码，不连接 ESXi |
| `host_add` | 添加 ESXi 主机 | 30s | 向本地受保护配置追加一台主机（不立即连接）。密码必须先用 `host_list` 返回的公钥按 RSA-OAEP-SHA256 加密，通过 `password_ciphertext`（Base64）提交；明文不会进入动作参数或运行记录；主机标识重复会拒绝 |
| `host_edit` | 编辑 ESXi 主机 | 30s | 修改已有主机的显示名称、地址、端口、API 路径、用户名与 TLS 校验；`password_ciphertext` 留空保持原密码，填写新密码时同样使用插件公钥加密并绑定新参数摘要；`make_default=是` 可同时将主机设为默认 |
| `host_delete` | 删除 ESXi 主机 | 30s | 从本地配置删除指定主机，需 `confirm=是`；至少保留一台主机，不影响 ESXi 上的虚拟机或数据 |
| `overview` | 主机概览 | 30s | ESXi 产品版本 / API 版本、CPU / 内存用量、运行状态、启动时间与运行时长、虚拟机数量、数据存储汇总、网络 |
| `list_vms` | 虚拟机列表 | 45s | 虚拟机名称、电源状态、vCPU、内存、客户机系统、IP、VMware Tools 状态；支持关键字与电源状态筛选 |
| `vm_inventory` | 虚拟机清单（JSON） | 30s | 供左侧虚拟机列表使用的结构化只读清单（名称、电源、客户机系统、IP、Tools 等） |
| `vm_detail` | 虚拟机详情（JSON） | 30s | 供右侧状态 / 管理页使用的结构化只读详情：基本信息、磁盘 / 网卡 / CD-DVD、快照摘要 |
| `vm_power` | 虚拟机电源管理 | 180s | 查看状态、开机、正常关机、强制断电、正常重启、强制重启、挂起 |
| `vm_console_ticket` | 控制台连接票据 | 30s | 通过 `AcquireTicket(webmks)` 为开机虚拟机申请一次性控制台票据并返回平台代理连接地址；由控制台对话框经管理员专用的平台 WebSocket 代理调用，不保存为插件运行记录 |
| `snapshot_data` | 快照树数据（JSON） | 30s | 供快照管理界面渲染树、当前快照与选择状态使用的只读结构 |
| `snapshots` | 快照管理 | 240s | 查看快照树、创建快照（不含内存）、恢复到指定快照、编辑名称 / 说明、删除单个快照、全部删除、整合快照磁盘（`ConsolidateVMDisks_Task`） |
| `datastores` | 数据存储与文件管理 | 120s | 默认 `operation=overview`：数据存储名称、类型、状态、容量、已用、可用、使用率（`format=json` 返回结构化清单和汇总）；`operation=browse` 浏览文件夹；`operation=mkdir` 新建文件夹；`operation=move` 移动 / 重命名文件或文件夹；`operation=delete` 递归删除文件或文件夹。文件写操作需 `confirm=是`；系统隐藏目录禁止操作 |
| `guest_os_list` | 客户机系统选项 | 30s | 查询当前 ESXi 支持创建的 `guestId` 与显示名称 |
| `create_vm` | 创建虚拟机 | 240s | 创建空白虚拟机：客户机系统、vCPU、内存、磁盘、精简/厚置备、BIOS/EFI、网络、创建后开机 |
| `clone_vm` | 克隆虚拟机 | 240s | 从已关机虚拟机克隆，指定新名称、可选目标数据存储与是否开机 |
| `reconfigure_vm` | 修改虚拟机配置 | 180s | 修改名称 / 备注与虚拟硬件（开机时由 ESXi 按热插拔能力处理）；修改 vCPU / 内存需关机 |
| `register_vm` | 注册虚拟机 | 240s | 将数据存储中的 `.vmx` 注册回虚拟机清单 |
| `unregister_vm` | 从清单移除 | 60s | 注销已关机虚拟机，保留数据存储中的磁盘与配置文件 |
| `delete_vm` | 彻底删除虚拟机 | 240s | 销毁已关机虚拟机并删除其磁盘和配置文件，不可恢复 |

## 安全与配置

- 插件为 `local` 类型，由 OpsDeck 服务进程的系统账号执行，仅管理员可运行。
- **不要**把 ESXi 密码写进 `plugin.json`、动作参数或命令历史：参数与输出会保存在插件运行记录中。
- 连接信息（主机、用户名、密码、TLS 选项）保存在平台本地配置文件：
  - 优先使用环境变量 `OPS_ESXI_MANAGER_CONFIG` 指定的路径；
  - 否则使用 `PLUGIN_DIR` 上两层目录下的 `plugin-config/esxi-manager.json`；默认安装即 `data/plugin-config/esxi-manager.json`；
  - 从仓库手动运行时默认 `data/plugin-config/esxi-manager.json`。
- 配置文件在 POSIX 系统上必须为 `0600`（插件会拒绝 group/other 可访问的配置）；单主机配置可用环境变量 `OPS_ESXI_MANAGER_PASSWORD` 覆盖密码。
- 页面添加主机使用 `host_list` 返回的 RSA 公钥加密密码；对应的 RSA-2048 私钥自动生成在配置文件同目录的 `esxi-manager.json.hostkey.pem`（权限 `600`，如 `host_list` 或首次添加时创建；服务器需安装 `openssl`）。私钥只用于解密页面提交的密码密文，不会返回给页面；动作运行记录中仅保存密码密文。密文内绑定主机标识、名称、地址、端口、API 路径、用户名与 TLS 选项的 SHA-256 摘要，修改动作参数后将无法通过后端校验，避免密文被改用到其他主机。
- 默认 `insecure_tls: true`，用于接受 ESXi 常见的自签名证书；如果 ESXi 已配置受信任证书，可在添加对话框取消「接受自签名证书」，或执行 `configure.py --verify-tls` 启用证书校验。控制台票据动作会把该设置传给平台的 WebSocket 代理，由平台到 ESXi 的 TLS 连接使用相同校验策略。
- ESXi root 是最高权限账号；建议仅在受信任内网使用，或为 ESXi 建立仅拥有所需虚拟机 / 快照权限的专用账号。配置文件属于敏感数据，请勿提交到 Git 或随插件包分发。

### 多台 ESXi 主机

- 单主机旧配置继续有效（隐式标识 `default`）。多主机配置在同一个受保护 JSON 中用 `hosts` 数组保存各自主机信息，并用 `default_host` 指定默认主机标识；每台主机分别保存地址、端口、API 路径、用户名、密码与 TLS 选项。
- **推荐直接在插件页面管理**：在「主机管理」页面点击「＋ 添加主机」新增、点击「编辑」修改已有主机、点击「设为默认」切换默认主机或点击「删除」移除配置。主机标识不可通过页面编辑修改；删除最后一台主机会被拒绝。下方命令行工具仍可用于自动化配置。
- 使用配置工具（源码目录或插件包内的 `tools/configure.py`；写入本机 `data/plugin-config/esxi-manager.json`）：

```bash
# 新增 / 更新主机（已有单主机配置时自动迁移为 hosts 数组）
python3 tools/configure.py --host-id esxi-1 --name "机房A-ESXi-1" --host 192.0.2.10 --username root --password-stdin < password.txt
python3 tools/configure.py --host-id esxi-2 --name "机房B-ESXi-2" --host 192.0.2.11 --username root --password-stdin < password2.txt

# 查看主机清单（不显示密码）、设置默认主机、删除主机
python3 tools/configure.py --list
python3 tools/configure.py --default esxi-2
python3 tools/configure.py --remove esxi-1
```

- 主机标识 `id` 仅允许字母、数字、`_`、`.`、`-`（最长 32 字符），同一配置内不可重复；至少保留一台主机。未指定 `--host-id` 时仍按旧版单主机方式配置/更新 `default`。删除默认主机后会自动选择剩余第一台为默认主机。
- 多主机模式可用环境变量按主机覆盖密码：`OPS_ESXI_MANAGER_PASSWORD_<HOST_ID>`（标识转为大写，非字母数字替换为 `_`，例如 `esxi-1` → `OPS_ESXI_MANAGER_PASSWORD_ESXI_1`）。
- 每台 ESXi 主机的许可、连通性与凭据权限独立生效；页面切换不会改变或绕过各自主机的许可限制。
- 当前平台插件标准 v1.1 不包含密钥托管字段，本插件采用受保护本地配置文件保存连接凭据；后续可迁移到平台密钥服务。

### 首次配置

全新安装且尚无 `data/plugin-config/esxi-manager.json` 时，打开插件会自动进入「主机管理」空状态页，直接点击「＋ 添加主机」填写连接信息即可；平台会自动生成 RSA 密钥和权限 `600` 的配置文件，无需先运行命令行工具。

也可以在 OpsDeck 所在服务器执行（交互输入密码，不回显）：

```bash
python3 examples/plugins/esxi-manager/tools/configure.py \
  --config data/plugin-config/esxi-manager.json \
  --host 192.0.2.10 --port 443 --path /sdk --username root
```

自动化场景可从标准输入传入密码（避免出现在进程参数中）：

```bash
printf '%s\n' "$ESXI_PASSWORD" | python3 examples/plugins/esxi-manager/tools/configure.py \
  --config data/plugin-config/esxi-manager.json \
  --host 192.0.2.10 --username root --password-stdin
```

若 OpsDeck 以容器 / 其他系统账号运行，请确认该服务账号可读取此文件，或通过 `OPS_ESXI_MANAGER_CONFIG` 指向对该账号可读的 `0600` 配置。

### 打包与安装

```bash
cd examples/plugins/esxi-manager
zip -r esxi-manager.zip plugin.json bin ui third_party
```

在 OpsDeck「插件中心 → 上传插件」上传 `esxi-manager.zip`，安装后默认启用，左侧会出现「ESXi 管理」目录及「管理页面」功能页。也可通过管理 API `POST /api/plugins`（admin）上传。

## 安全确认规则

- `vm_power` 中「查看状态」不会修改虚拟机；「开机、关机、强制断电、重启、强制重启、挂起」必须把 `确认执行` 从默认值「否」改为「是」。
- `create_vm`、`clone_vm`、`reconfigure_vm`、`register_vm`、`unregister_vm`、`delete_vm` 都必须将 `确认执行` 改为「是」；克隆 / 移除 / 删除要求虚拟机为关机状态；`reconfigure_vm` 修改 vCPU / 内存要求关机，其余虚拟硬件变更在开机时提交给 ESXi 按热插拔能力处理。
- 「从清单移除」仅注销，不删除数据存储中的 VMX / VMDK；「彻底删除」使用 `DestroyVM_Task`，会删除虚拟机及其磁盘文件且不可恢复。
- `snapshots` 中「查看快照」只读；「创建快照、恢复快照、编辑快照、删除快照、全部删除、整合快照」必须确认「是」。
- 正常关机和正常重启要求 VMware Tools 处于运行中；Tools 未运行时应使用强制操作（可能造成客户机数据丢失）。
- 「删除快照」删除所选单个快照并保留子快照，随后请求合并磁盘增量；「全部删除」使用 `RemoveAllSnapshots_Task` 删除全部快照；「整合快照」使用 `ConsolidateVMDisks_Task` 合并可合并的磁盘增量，建议在业务低峰执行。恢复到快照会把虚拟机磁盘状态回退到快照时刻，请谨慎操作。
- 界面操作使用快照引用 `snapshot_ref` 精确选择目标，不要求快照名称唯一；API 未传 `snapshot_ref` 时按快照名称匹配。编辑快照用 `new_snapshot_name` 设置新名称，`snapshot_description` 留空会清空说明；创建时不允许与现有快照重名。快照操作不创建内存快照，也不启用文件系统静默（quiesce）。
- 所有写操作最终由目标 ESXi 主机执行并受其权限与状态约束；每次插件运行都会写入 OpsDeck 插件运行记录与审计日志。

## ESXi 许可要求

创建、克隆、注册、从清单移除、删除、修改配置、电源操作和快照写操作均通过 vSphere SOAP API 执行。**ESXi 免费版 `vSphere 8 Hypervisor` 许可通常只允许只读 API**，写入时会返回 `LicenseRestricted`（当前 ESXi 许可或版本禁止执行该操作）；本插件会把该错误翻译为中文提示。

- 只读功能（概览、虚拟机列表、快照查看、存储概览、guestId 列表）不受此限制。
- 要使用页面里的所有写操作，需要为 ESXi 分配支持 vSphere API 写入的许可（如 vSphere Essentials / Standard 等商业许可或有效评估许可）。
- 免费版仍可在 ESXi Host Client 中手动创建 / 修改虚拟机；不要把本插件的 API 写操作当作绕过许可限制的方式。
- 主机概览会显示当前许可证名称与 editionKey。常见 ESXi 免费版许可（如 `vSphere Hypervisor`）通常只允许只读 API，具体以主机实际许可证为准。

## 实现与限制

- 面向独立 ESXi 主机的 HostAgent SOAP API（`/sdk`）；插件可配置多台独立主机并在页面切换，但不面向 vCenter 集中管理。
- 当前提供主机概览、虚拟机查询、电源操作、浏览器远程控制台、创建、克隆、注册、从清单移除、彻底删除、虚拟机硬件与名称 / 备注修改、快照管理和存储概览；暂不包含迁移、主机重启、主机服务 / 网络 / 防火墙 / 用户配置。
- 运行超时：`vm_power` 任务等待最多 120 秒；快照任务等待最多 180 秒；整体超时由清单 `timeout_seconds` 控制。
- 直接通过 SOAP 调用 vSphere API，不依赖第三方库；TLS 默认接受自签名证书。

## 离线测试

```bash
python3 -m unittest discover -s examples/plugins/esxi-manager/tests -v
```

离线测试覆盖 SOAP 请求构造、任务状态轮询、快照树解析、控制台票据、配置权限与危险操作确认；不会修改真实虚拟机。
