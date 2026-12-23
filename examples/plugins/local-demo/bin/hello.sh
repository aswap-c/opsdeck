#!/bin/sh
# 本地插件示例入口脚本：参数通过 args 传入，同时标准输入为参数 JSON
echo "hello $1"
echo "params=$(cat)"
echo "plugin=$PLUGIN_ID action=$PLUGIN_ACTION"
