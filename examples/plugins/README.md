# 插件示例

## 远程主机插件

`disk-check.json` 是一个只包含远程动作的插件清单，可直接在「插件中心 → 上传插件」中上传（也支持打包为 ZIP，根目录放 `plugin.json`）。

动作命令通过 `{{参数key}}` 引用输入参数，平台会自动做 Shell 转义，无需自行加引号。

## 本地脚本插件

`local-demo/` 是平台本地脚本插件示例（`type: "local"`），需要打包为 ZIP 上传：

```bash
cd examples/plugins/local-demo
zip -r ../local-demo.zip plugin.json bin
```

脚本入口 `bin/hello.sh` 需要可执行（带 shebang 即可，平台也会在安装时自动设置执行权限）。参数通过 `args` 传入，同时提供：

- 标准输入：参数 JSON
- 环境变量：`PLUGIN_ID`、`PLUGIN_ACTION`、`PLUGIN_DIR`、`PLUGIN_PARAMS`（JSON）、`PLUGIN_PARAM_<KEY>`
