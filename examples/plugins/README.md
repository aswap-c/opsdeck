# 插件示例

所有插件必须符合 [OpsDeck 插件标准 v1.1](../../docs/PLUGIN_STANDARD.md)（机器可读约束见 [plugin.schema.json](../../docs/plugin.schema.json)）。本目录示例仅作为最小实现参考：

- 清单必填 `id`、`name`、SemVer 格式 `version`、显式 `type`（`remote` / `local`）与 `actions`，未知字段会被拒绝安装。
- 参数 `key` 使用小写 snake_case（如 `path`、`target`），同动作唯一；`text` 类型不能定义 `options`，`select` 必须定义 `options` 且默认值在选项内。
- `remote` 动作只写 `command` / `fields` 等远程字段；`local` 动作只写 `entry` / `args` / `fields` 等本地字段。

## 远程主机插件

`disk-check.json` 是一个只包含远程动作的插件清单，可直接在「插件中心 → 上传插件」中上传（也支持打包为 ZIP，根目录放 `plugin.json`）。

动作命令通过 `{{参数key}}` 引用已声明的输入参数，平台会自动做 POSIX Shell 单引号转义，无需自行加引号，也不要手动包裹引号；引用未声明参数会在安装时被拒绝。单次运行选择 1-100 台 SSH 主机（RDP 主机不可选），最多 16 并发，各主机按 `timeout_seconds` 独立超时，单主机输出最多保留 100 KiB。

## 本地脚本插件

`local-demo/` 是平台本地脚本插件示例（`type: "local"`），需要打包为 ZIP 上传：

```bash
cd examples/plugins/local-demo
zip -r ../local-demo.zip plugin.json bin
```

仅管理员可运行本地插件。脚本入口 `bin/hello.sh` 必须存在于包内且位于插件根目录下；需要带 shebang（或使用与平台服务器匹配的可执行二进制），平台会在安装时自动为入口设置可执行权限。平台直接执行入口文件，不经过 Shell；`args` 中每个占位符按原值替换，每个数组元素对应一个独立 argv 参数（例如 `{{name}}` 的值包含空格时也不会拆分）。同时提供：

- 标准输入：参数 JSON
- 环境变量：`PLUGIN_ID`、`PLUGIN_ACTION`、`PLUGIN_DIR`、`PLUGIN_PARAMS`（JSON）、`PLUGIN_PARAM_<KEY>`

本地插件工作目录为安装后的插件根目录，标准输出与标准错误合并返回并记录（最多 256 KiB）；退出码 `0` 表示成功，非零或超时表示失败。注意：插件会继承 OpsDeck 服务进程的环境变量，以服务进程系统账号运行且无沙箱，请只使用可信插件，不要在参数或输出中传递密钥。

## ESXi 管理插件

`esxi-manager/` 是一个完整的本地插件示例，通过 HTTPS vSphere SOAP API 管理一台或多台独立 ESXi 主机：主机概览、ESXi Host Client 风格的虚拟机主从状态页（左侧清单、右侧状态与硬件详情）、电源管理、创建 / 克隆 / 注册 / 注销 / 删除虚拟机、修改名称与 CPU / 内存 / 备注、快照管理和数据存储概览。它通过清单 `ui` 声明自带单文件管理页面 `ui/index.html`，安装启用后显示在左侧「ESXi 管理」目录的「管理页面」入口，而不是在插件中心执行动作。它只依赖 Python 3 标准库，包含离线单元测试与配置工具；连接凭据保存在独立的 `0600` 本地配置文件（`data/plugin-config/esxi-manager.json`），不进入清单、插件包或运行参数。配置、打包与安全说明见 [esxi-manager/README.md](esxi-manager/README.md)。
