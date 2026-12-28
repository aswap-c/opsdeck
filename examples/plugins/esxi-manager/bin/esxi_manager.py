#!/usr/bin/env python3
"""OpsDeck local plugin: manage a standalone VMware ESXi host over the vSphere SOAP API."""

import base64
import hashlib
import hmac
import json
import sys
import unicodedata
from datetime import datetime, timezone
from urllib.parse import quote, urlsplit

from esxi_client import (
    HOST_ID_RE,
    ConfigError,
    EsxiClient,
    EsxiError,
    _first,
    _local,
    _text,
    add_configured_host,
    decrypt_host_password,
    host_public_key_der,
    list_config_hosts,
    load_config,
    parse_snapshot_info,
    remove_configured_host,
    set_default_configured_host,
    update_configured_host,
    xml_escape,
)


class PluginError(Exception):
    """Invalid action, parameters or unsupported operation state."""


POWER_LABELS = {"poweredOn": "开机", "poweredOff": "关机", "suspended": "挂起"}
TOOLS_LABELS = {
    "guestToolsRunning": "运行中",
    "guestToolsNotRunning": "未运行",
    "guestToolsExecutingScripts": "执行脚本中",
    "guestToolsNotInstalled": "未安装",
    "guestToolsUnmanaged": "未受管理",
    "guestToolsTooOld": "版本过旧",
    "guestToolsTooNew": "版本过新",
    "guestToolsBlacklisted": "已禁用",
    "guestToolsNeedUpgrade": "需要升级",
    "guestToolsSupportedOld": "受支持的旧版本",
    "guestToolsSupportedNew": "受支持的新版本",
}
HOST_STATUS_LABELS = {"green": "正常", "yellow": "警告", "red": "错误", "gray": "未监控"}
CONNECTION_LABELS = {"connected": "已连接", "disconnected": "已断开", "notResponding": "无响应", "unknown": "未知"}
HOST_POWER_LABELS = {"poweredOn": "开机", "poweredOff": "关机", "standby": "待机", "unknown": "未知"}


def clean(value):
    """Normalize untrusted display text to one line."""
    text = "" if value is None else str(value)
    return " ".join(text.replace("\r", " ").replace("\n", " ").split())


def display_width(text):
    width = 0
    for char in str(text):
        if unicodedata.combining(char):
            continue
        width += 2 if unicodedata.east_asian_width(char) in ("W", "F") else 1
    return width


def pad(text, width):
    text = str(text)
    return text + " " * max(0, width - display_width(text))


def render_table(headers, rows):
    widths = [display_width(str(cell)) for cell in headers]
    for row in rows:
        for index, cell in enumerate(row):
            widths[index] = max(widths[index], display_width(str(cell)))
    lines = ["  ".join(pad(cell, widths[index]) for index, cell in enumerate(headers)).rstrip()]
    lines.append("  ".join("-" * widths[index] for index in range(len(headers))))
    for row in rows:
        lines.append("  ".join(pad(cell, widths[index]) for index, cell in enumerate(row)).rstrip())
    return "\n".join(lines)


def fmt_bytes(value):
    try:
        number = float(value)
    except (TypeError, ValueError):
        return "-"
    units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"]
    index = 0
    while number >= 1024 and index < len(units) - 1:
        number /= 1024.0
        index += 1
    if index == 0:
        return "%d %s" % (int(number), units[index])
    return "%.2f %s" % (number, units[index])


def fmt_gb_from_mb(mb_text):
    try:
        mb = float(mb_text)
    except (TypeError, ValueError):
        return "-"
    gb = mb / 1024.0
    if abs(gb - round(gb)) < 0.001:
        return "%d GB" % int(round(gb))
    return "%.1f GB" % gb


def fmt_duration(seconds_text):
    try:
        total = int(float(seconds_text))
    except (TypeError, ValueError):
        return "-"
    if total < 0:
        total = 0
    days, rem = divmod(total, 86400)
    hours, rem = divmod(rem, 3600)
    minutes = rem // 60
    if days:
        return "%d 天 %d 小时 %d 分钟" % (days, hours, minutes)
    if hours:
        return "%d 小时 %d 分钟" % (hours, minutes)
    return "%d 分钟" % minutes


def fmt_time(iso_text):
    text = clean(iso_text)
    if not text:
        return "-"
    try:
        parsed = datetime.fromisoformat(text.replace("Z", "+00:00"))
        if parsed.tzinfo is None:
            parsed = parsed.replace(tzinfo=timezone.utc)
        return parsed.astimezone().strftime("%Y-%m-%d %H:%M:%S")
    except ValueError:
        return text


def power_label(state):
    return POWER_LABELS.get(state, clean(state) or "未知")


def tools_label(state):
    return TOOLS_LABELS.get(state, clean(state) or "未知")


def load_params():
    raw = sys.stdin.read().strip()
    if not raw:
        return {}
    try:
        params = json.loads(raw)
    except ValueError:
        raise PluginError("插件参数不是有效 JSON")
    if not isinstance(params, dict):
        raise PluginError("插件参数必须是对象")
    clean_params = {}
    for key, value in params.items():
        if not isinstance(key, str) or not isinstance(value, str):
            raise PluginError("插件参数必须是键和值均为字符串的对象")
        clean_params[key] = value
    return clean_params


# ---------------------------------------------------------------------------- overview

HOST_PATHS = [
    "name",
    "config.product.fullName",
    "hardware.systemInfo.vendor",
    "hardware.systemInfo.model",
    "summary.hardware.cpuModel",
    "summary.hardware.cpuMhz",
    "summary.hardware.numCpuCores",
    "summary.hardware.numCpuThreads",
    "summary.hardware.memorySize",
    "summary.overallStatus",
    "summary.quickStats.uptime",
    "summary.quickStats.overallCpuUsage",
    "summary.quickStats.overallMemoryUsage",
    "runtime.bootTime",
    "runtime.connectionState",
    "runtime.powerState",
    "runtime.inMaintenanceMode",
]


def get_host_list():
    """Return configured ESXi host metadata for the UI selector; never includes passwords."""
    try:
        hosts = list_config_hosts()
    except ConfigError as exc:
        # A freshly installed plugin may not have a host config yet. Keep the
        # page usable so the first host can be added from the management UI.
        if "未找到 ESXi 插件配置文件" not in str(exc):
            raise
        hosts = []
    default_id = next((item["id"] for item in hosts if item.get("default")), hosts[0]["id"] if hosts else "")
    payload = {
        "hosts": [
            {
                "id": item["id"],
                "name": item["name"],
                "scheme": item["scheme"],
                "address": item["address"],
                "port": item["port"],
                "path": item["path"],
                "username": item["username"],
                "insecure_tls": item["insecure_tls"],
                "default": item["id"] == default_id,
            }
            for item in hosts
        ],
        "default_host": default_id,
    }
    try:
        payload["host_public_key"] = host_public_key_der()
    except ConfigError as exc:
        payload["host_public_key"] = ""
        payload["host_add_unavailable"] = str(exc)
    return json.dumps(payload, ensure_ascii=False)


def get_host_add(params):
    host_id = clean(params.get("host_id", ""))
    if not HOST_ID_RE.match(host_id):
        raise PluginError("主机标识仅允许字母、数字、_ . -，最长 32 字符，例如 esxi-2")
    name = clean(params.get("name", ""))
    if len(name) > 64:
        raise PluginError("主机显示名称最多 64 个字符")
    address = clean(params.get("host", ""))
    if not address or "://" in address or "/" in address or any(ch.isspace() for ch in address):
        raise PluginError("ESXi 地址请填写纯主机名或 IP，例如 192.0.2.11")
    port_text = clean(params.get("port", "")) or "443"
    try:
        port = int(port_text)
    except ValueError:
        raise PluginError("HTTPS 端口必须是 1-65535 的整数")
    if port < 1 or port > 65535:
        raise PluginError("HTTPS 端口必须是 1-65535 的整数")
    api_path = clean(params.get("api_path", "")) or "/sdk"
    if not api_path.startswith("/"):
        raise PluginError("API 路径必须以 / 开头，例如 /sdk")
    username = clean(params.get("username", ""))
    if not username:
        raise PluginError("请填写 ESXi 用户名")
    insecure_raw = clean(params.get("insecure_tls", "true")).lower() or "true"
    if insecure_raw not in ("true", "false"):
        raise PluginError("TLS 选项参数无效")
    cipher = str(params.get("password_ciphertext", "") or "").strip()
    if not cipher:
        raise PluginError("请填写 ESXi 密码")
    decrypted = decrypt_host_password(cipher)
    try:
        envelope = json.loads(decrypted)
    except ValueError:
        raise PluginError("密码密文格式无效，请关闭添加对话框后重新填写")
    if not isinstance(envelope, dict) or envelope.get("v") != 1 or not isinstance(envelope.get("p"), str):
        raise PluginError("密码密文格式无效，请关闭添加对话框后重新填写")
    binding_text = "\x1f".join([host_id, name, address, port_text, api_path, username, insecure_raw])
    expected_binding = base64.b64encode(hashlib.sha256(binding_text.encode("utf-8")).digest()).decode("ascii")
    if not isinstance(envelope.get("b"), str) or not hmac.compare_digest(envelope["b"], expected_binding):
        raise PluginError("密码密文与当前主机参数不匹配，请关闭添加对话框后重新填写")
    password = envelope["p"]
    if not password:
        raise PluginError("解密后的密码为空，请重新填写")
    added = add_configured_host(
        {
            "id": host_id,
            "name": name or host_id,
            "scheme": "https",
            "host": address,
            "port": port,
            "path": api_path,
            "username": username,
            "password": password,
            "insecure_tls": insecure_raw == "true",
            "timeout_seconds": 20.0,
        }
    )
    return "\n".join(
        [
            "已添加 ESXi 主机配置",
            "=" * 32,
            "主机标识: %s" % added["id"],
            "显示名称: %s" % added["name"],
            "管理地址: https://%s:%d%s" % (added["host"], added["port"], added["path"]),
            "用户名: %s" % added["username"],
            "TLS 校验: %s" % ("已关闭（接受自签名证书）" if added["insecure_tls"] else "已启用（系统 CA）"),
            "密码已通过插件公钥加密传输，仅保存在权限 600 的本地配置文件中，不会出现在动作参数或运行记录里。",
        ]
    )


def get_host_edit(params):
    """Update an existing host; an empty password keeps the stored credential."""
    host_id = clean(params.get("host_id", ""))
    if not HOST_ID_RE.match(host_id):
        raise PluginError("主机标识仅允许字母、数字、_ . -，最长 32 字符，例如 esxi-2")
    name = clean(params.get("name", ""))
    if len(name) > 64:
        raise PluginError("主机显示名称最多 64 个字符")
    address = clean(params.get("host", ""))
    if not address or "://" in address or "/" in address or any(ch.isspace() for ch in address):
        raise PluginError("ESXi 地址请填写纯主机名或 IP，例如 192.0.2.11")
    port_text = clean(params.get("port", "")) or "443"
    try:
        port = int(port_text)
    except ValueError:
        raise PluginError("HTTPS 端口必须是 1-65535 的整数")
    if port < 1 or port > 65535:
        raise PluginError("HTTPS 端口必须是 1-65535 的整数")
    api_path = clean(params.get("api_path", "")) or "/sdk"
    if not api_path.startswith("/"):
        raise PluginError("API 路径必须以 / 开头，例如 /sdk")
    username = clean(params.get("username", ""))
    if not username:
        raise PluginError("请填写 ESXi 用户名")
    insecure_raw = clean(params.get("insecure_tls", "true")).lower() or "true"
    if insecure_raw not in ("true", "false"):
        raise PluginError("TLS 选项参数无效")

    cipher = str(params.get("password_ciphertext", "") or "").strip()
    password = None
    if cipher:
        decrypted = decrypt_host_password(cipher)
        try:
            envelope = json.loads(decrypted)
        except ValueError:
            raise PluginError("密码密文格式无效，请关闭编辑对话框后重新填写")
        if not isinstance(envelope, dict) or envelope.get("v") != 1 or not isinstance(envelope.get("p"), str):
            raise PluginError("密码密文格式无效，请关闭编辑对话框后重新填写")
        binding_text = "\x1f".join([host_id, name, address, port_text, api_path, username, insecure_raw])
        expected_binding = base64.b64encode(hashlib.sha256(binding_text.encode("utf-8")).digest()).decode("ascii")
        if not isinstance(envelope.get("b"), str) or not hmac.compare_digest(envelope["b"], expected_binding):
            raise PluginError("密码密文与当前主机参数不匹配，请关闭编辑对话框后重新填写")
        password = envelope["p"]
        if not password:
            raise PluginError("解密后的密码为空，请重新填写")

    updates = {
        "name": name or host_id,
        "scheme": "https",
        "host": address,
        "port": port,
        "path": api_path,
        "username": username,
        "insecure_tls": insecure_raw == "true",
    }
    if password is not None:
        updates["password"] = password
    try:
        updated = update_configured_host(host_id, updates)
        if clean(params.get("make_default", "")).lower() == "是":
            set_default_configured_host(host_id)
    except ConfigError as exc:
        raise PluginError(str(exc))
    lines = [
        "已更新 ESXi 主机配置",
        "=" * 32,
        "主机标识: %s" % updated["id"],
        "显示名称: %s" % updated["name"],
        "管理地址: https://%s:%d%s" % (updated["host"], updated["port"], updated["path"]),
        "用户名: %s" % updated["username"],
        "TLS 校验: %s" % ("已关闭（接受自签名证书）" if updated["insecure_tls"] else "已启用（系统 CA）"),
        "密码: %s" % ("已更新（加密传输，不写入运行记录）" if password is not None else "保持不变"),
    ]
    if clean(params.get("make_default", "")).lower() == "是":
        lines.append("默认主机: 已设为 %s" % host_id)
    return "\n".join(lines)

def get_host_delete(params):
    if clean(params.get("confirm", "")) != "是":
        raise PluginError("删除 ESXi 主机前请将「确认删除」选为「是」")
    host_id = clean(params.get("host_id", ""))
    if not host_id:
        raise PluginError("缺少主机标识")
    try:
        removed, default_id = remove_configured_host(host_id)
    except ConfigError as exc:
        raise PluginError(str(exc))
    return "\n".join(
        [
            "已删除 ESXi 主机配置",
            "=" * 32,
            "主机标识: %s" % removed["id"],
            "显示名称: %s" % removed["name"],
            "当前默认主机: %s" % default_id,
        ]
    )


def get_overview(client, _params, config):
    about = client.about
    lines = ["OpsDeck · ESXi 主机概览", "=" * 36]
    lines.append("管理地址: %s" % client.endpoint)
    lines.append("产品版本: %s" % clean(about.get("fullName") or about.get("name") or "-"))
    lines.append(
        "API 信息: %s %s · %s"
        % (clean(about.get("apiType") or "-"), clean(about.get("apiVersion") or "-"), clean(about.get("osType") or "-"))
    )
    lines.append(
        "TLS 校验: %s"
        % ("已关闭（使用自签名证书）" if config.get("insecure_tls", True) else "已启用（系统 CA）")
    )
    try:
        licenses = client.license_info()
        for lic in licenses:
            note = ""
            if "hypervisor" in (lic.get("name", "") + " " + lic.get("edition", "")).lower():
                note = "（该许可可能限制 vSphere API 写操作）"
            lines.append(
                "许可证: %s · %s%s"
                % (clean(lic.get("name") or "-"), clean(lic.get("edition") or "-"), note)
            )
    except EsxiError:
        pass

    host_ids = client.host_ids()
    if not host_ids:
        lines.append("管理主机: 未发现 HostSystem")
    else:
        hosts = client.retrieve("HostSystem", host_ids, HOST_PATHS)
        for host_id in host_ids:
            values = hosts.get(host_id, {})

            def val(path):
                element = values.get(path)
                return (element.text or "").strip() if element is not None else ""

            vendor = val("hardware.systemInfo.vendor")
            model = val("hardware.systemInfo.model")
            lines.append("")
            lines.append("主机: %s" % clean(val("name") or host_id))
            if vendor or model:
                lines.append("硬件型号: %s %s" % (clean(vendor), clean(model)))
            cores = val("summary.hardware.numCpuCores") or "-"
            threads = val("summary.hardware.numCpuThreads") or "-"
            lines.append("处理器: %s · %s 核 / %s 线程" % (clean(val("summary.hardware.cpuModel") or "-"), cores, threads))
            total_memory = val("summary.hardware.memorySize")
            try:
                memory_mb = float(val("summary.quickStats.overallMemoryUsage"))
                memory_total = float(total_memory)
                memory_pct = "%.1f%%" % (memory_mb * 1024 * 1024 / memory_total * 100) if memory_total > 0 else "-"
                lines.append(
                    "内存: %s · 已使用 %s（%s）"
                    % (fmt_bytes(total_memory), fmt_bytes(memory_mb * 1024 * 1024), memory_pct)
                )
            except (TypeError, ValueError):
                lines.append("内存: %s" % fmt_bytes(total_memory))
            try:
                cpu_mhz = float(val("summary.hardware.cpuMhz"))
                cores_n = float(val("summary.hardware.numCpuCores"))
                usage = float(val("summary.quickStats.overallCpuUsage"))
                capacity = cpu_mhz * cores_n
                pct = "%.1f%%" % (usage / capacity * 100) if capacity > 0 else "-"
                lines.append("CPU 使用: %.0f MHz / %.0f MHz（%s）" % (usage, capacity, pct))
            except (TypeError, ValueError):
                pass
            status = val("summary.overallStatus")
            lines.append(
                "运行状态: %s · %s · 电源 %s"
                % (
                    HOST_STATUS_LABELS.get(status, status or "-"),
                    CONNECTION_LABELS.get(val("runtime.connectionState"), clean(val("runtime.connectionState") or "-")),
                    HOST_POWER_LABELS.get(val("runtime.powerState"), clean(val("runtime.powerState") or "-")),
                )
            )
            lines.append("维护模式: %s" % ("是" if val("runtime.inMaintenanceMode") == "true" else "否"))
            lines.append("启动时间: %s" % fmt_time(val("runtime.bootTime")))
            lines.append("运行时长: %s" % fmt_duration(val("summary.quickStats.uptime")))

    vm_ids = client.vm_ids()
    counts = {"poweredOn": 0, "poweredOff": 0, "suspended": 0, "other": 0}
    if vm_ids:
        vm_props = client.retrieve("VirtualMachine", vm_ids, ["name", "runtime.powerState"])
        for vm_id in vm_ids:
            element = vm_props.get(vm_id, {}).get("runtime.powerState")
            state = (element.text or "").strip() if element is not None else ""
            if state in counts:
                counts[state] += 1
            else:
                counts["other"] += 1
    vm_summary = "虚拟机: %d 台（开机 %d / 关机 %d / 挂起 %d）" % (
        len(vm_ids),
        counts["poweredOn"],
        counts["poweredOff"],
        counts["suspended"],
    )
    if counts["other"]:
        vm_summary += " / 其他 %d" % counts["other"]
    lines.append("")
    lines.append(vm_summary)

    datastore_refs = client.datastore_ids()
    if datastore_refs:
        ds_groups = {}
        for ds_type, ds_id in datastore_refs:
            ds_groups.setdefault(ds_type, []).append(ds_id)
        total_capacity = 0
        total_free = 0
        names = []
        for ds_type, ids in ds_groups.items():
            props = client.retrieve(ds_type, ids, ["name", "summary.capacity", "summary.freeSpace", "summary.accessible"])
            for ds_id in ids:
                values = props.get(ds_id, {})
                raw_name = values.get("name")
                raw_capacity = values.get("summary.capacity")
                raw_free = values.get("summary.freeSpace")
                accessible = values.get("summary.accessible")
                if raw_name is not None:
                    names.append(clean(raw_name.text or "-"))
                try:
                    total_capacity += int(float(raw_capacity.text)) if raw_capacity is not None else 0
                    total_free += int(float(raw_free.text)) if raw_free is not None else 0
                except (TypeError, ValueError):
                    pass
        lines.append(
            "数据存储: %d 个（%s） · 总容量 %s / 可用 %s"
            % (len(datastore_refs), "、".join(names) or "-", fmt_bytes(total_capacity), fmt_bytes(total_free))
        )
    else:
        lines.append("数据存储: 0 个")

    network_refs = client.network_ids()
    network_names = []
    if network_refs:
        net_groups = {}
        for net_type, net_id in network_refs:
            net_groups.setdefault(net_type, []).append(net_id)
        for net_type, ids in net_groups.items():
            props = client.retrieve(net_type, ids, ["name"])
            for net_id in ids:
                element = props.get(net_id, {}).get("name")
                if element is not None:
                    network_names.append(clean(element.text or "-"))
    lines.append("网络: %d 个（%s）" % (len(network_names), "、".join(network_names) or "-"))
    return "\n".join(lines)


# ---------------------------------------------------------------------------- VMs

VM_PATHS = [
    "name",
    "runtime.powerState",
    "runtime.host",
    "config.hardware.numCPU",
    "config.hardware.memoryMB",
    "config.guestFullName",
    "guest.guestFullName",
    "guest.ipAddress",
    "guest.hostName",
    "guest.toolsRunningStatus",
    "config.uuid",
    "config.instanceUuid",
]


def vm_rows(client):
    vm_ids = client.vm_ids()
    if not vm_ids:
        return []
    props = client.retrieve("VirtualMachine", vm_ids, VM_PATHS)
    rows = []
    for vm_id in vm_ids:
        values = props.get(vm_id)
        if values is None:
            continue

        def val(path):
            element = values.get(path)
            return (element.text or "").strip() if element is not None else ""

        rows.append({"id": vm_id, "values": values, "name": val("name") or vm_id})
    rows.sort(key=lambda row: row["name"].lower())
    return rows


def vm_field(row, path):
    element = row["values"].get(path)
    return (element.text or "").strip() if element is not None else ""


def get_vms(client, params, _config):
    keyword = clean(params.get("keyword", "")).lower()
    power_filter = clean(params.get("power_state", "全部")) or "全部"
    expected_state = {"全部": "", "开机": "poweredOn", "关机": "poweredOff", "挂起": "suspended"}
    if power_filter not in expected_state:
        raise PluginError("「电源状态」仅支持：全部、开机、关机、挂起")
    rows = vm_rows(client)
    if not rows:
        return "当前 ESXi 主机上没有虚拟机。"
    filtered = []
    for row in rows:
        state = vm_field(row, "runtime.powerState")
        if expected_state[power_filter] and state != expected_state[power_filter]:
            continue
        haystack = " ".join(
            [
                row["name"],
                vm_field(row, "guest.ipAddress"),
                vm_field(row, "guest.guestFullName"),
                vm_field(row, "config.guestFullName"),
                vm_field(row, "guest.hostName"),
                POWER_LABELS.get(state, state),
            ]
        ).lower()
        if keyword and keyword not in haystack:
            continue
        filtered.append(row)
    if not filtered:
        return "共 %d 台虚拟机，没有符合筛选条件的虚拟机。" % len(rows)
    table_rows = []
    counts = {"poweredOn": 0, "poweredOff": 0, "suspended": 0}
    for row in rows:
        state = vm_field(row, "runtime.powerState")
        if state in counts:
            counts[state] += 1
    for row in filtered:
        state = vm_field(row, "runtime.powerState")
        guest_os = vm_field(row, "guest.guestFullName") or vm_field(row, "config.guestFullName") or "-"
        table_rows.append(
            [
                clean(row["name"]),
                power_label(state),
                clean(vm_field(row, "config.hardware.numCPU") or "-"),
                fmt_gb_from_mb(vm_field(row, "config.hardware.memoryMB")),
                clean(guest_os),
                clean(vm_field(row, "guest.ipAddress") or "-"),
                tools_label(vm_field(row, "guest.toolsRunningStatus")),
            ]
        )
    lines = ["ESXi 虚拟机列表", "=" * 36]
    lines.append(
        "共 %d 台（开机 %d / 关机 %d / 挂起 %d）；当前显示 %d 台"
        % (len(rows), counts["poweredOn"], counts["poweredOff"], counts["suspended"], len(filtered))
    )
    lines.append("")
    lines.append(render_table(["名称", "电源", "vCPU", "内存", "客户机系统", "IP 地址", "VMware Tools"], table_rows))
    return "\n".join(lines)


def _xsi_type(element):
    return element.attrib.get("{http://www.w3.org/2001/XMLSchema-instance}type", "") if element is not None else ""


def _device_label(device, fallback):
    info = _first(device, "deviceInfo")
    label = _text(info, "label") if info is not None else ""
    return clean(label) or fallback


def parse_vm_devices(value):
    """Parse config.hardware.device into disks, network adapters and CD/DVD drives."""
    disks, nics, cdroms = [], [], []
    for device in list(value) if value is not None else []:
        device_type = _xsi_type(device)
        if device_type == "VirtualDisk":
            backing = _first(device, "backing")
            file_name = _text(backing, "fileName") if backing is not None else ""
            datastore_name = ""
            if file_name.startswith("[") and "]" in file_name:
                datastore_name = file_name[1 : file_name.index("]")]
            try:
                capacity_kb = float(_text(device, "capacityInKB") or 0)
                capacity_gb = round(capacity_kb / 1048576.0, 2)
            except ValueError:
                capacity_gb = 0
            disks.append(
                {
                    "label": _device_label(device, "Hard disk"),
                    "capacity_gb": capacity_gb,
                    "datastore": datastore_name or "-",
                    "thin_provisioned": _text(backing, "thinProvisioned") == "true" if backing is not None else False,
                    "disk_mode": _text(backing, "diskMode") if backing is not None else "",
                    "file_name": file_name or "-",
                    "key": _text(device, "key"),
                    "controller_key": _text(device, "controllerKey"),
                    "unit_number": _text(device, "unitNumber"),
                }
            )
        elif (
            "Ethernet" in device_type
            or device_type.startswith("VirtualE1000")
            or device_type in ("VirtualVmxnet3", "VirtualVmxnet", "VirtualPCNet32")
        ):
            backing = _first(device, "backing")
            connectable = _first(device, "connectable")
            nics.append(
                {
                    "label": _device_label(device, "Network adapter"),
                    "type": device_type,
                    "network": clean(_text(backing, "deviceName") if backing is not None else "") or "-",
                    "mac": _text(device, "macAddress") or "-",
                    "connected": _text(connectable, "connected") == "true" if connectable is not None else False,
                    "start_connected": _text(connectable, "startConnected") == "true" if connectable is not None else False,
                    "key": _text(device, "key"),
                    "controller_key": _text(device, "controllerKey"),
                    "backing_type": _xsi_type(backing) if backing is not None else "",
                }
            )
        elif device_type == "VirtualCdrom":
            backing = _first(device, "backing")
            connectable = _first(device, "connectable")
            file_name = _text(backing, "fileName") if backing is not None else ""
            cdroms.append(
                {
                    "label": _device_label(device, "CD/DVD drive"),
                    "iso": clean(file_name) or "-",
                    "connected": _text(connectable, "connected") == "true" if connectable is not None else False,
                    "start_connected": _text(connectable, "startConnected") == "true" if connectable is not None else False,
                    "key": _text(device, "key"),
                    "controller_key": _text(device, "controllerKey"),
                    "backing_type": _xsi_type(backing) if backing is not None else "",
                }
            )
    return disks, nics, cdroms


def _controller_category(device_type):
    if device_type in ("VirtualLsiLogicController", "VirtualLsiLogicSasController", "VirtualLsiLogicSASController", "VirtualBusLogicController", "ParaVirtualSCSIController"):
        return "scsi"
    if device_type in ("VirtualAHCIController", "VirtualSATAController"):
        return "sata"
    if device_type in ("VirtualUSBController", "VirtualUSBXHCIController"):
        return "usb"
    return ""


def parse_vm_controllers(value):
    """Return storage/USB controller metadata and the virtual video-card info."""
    controllers = []
    video = None
    for device in list(value) if value is not None else []:
        device_type = _xsi_type(device)
        category = _controller_category(device_type)
        if category:
            controllers.append(
                {
                    "kind": category,
                    "type": device_type,
                    "label": _device_label(device, category.upper() + " controller"),
                    "key": _text(device, "key"),
                    "bus": _text(device, "busNumber"),
                }
            )
        elif device_type == "VirtualMachineVideoCard":
            video = {
                "type": device_type,
                "label": _device_label(device, "Video card"),
                "key": _text(device, "key"),
                "video_ram_kb": _text(device, "videoRamSizeInKB"),
                "num_displays": _text(device, "numDisplays"),
                "use_auto_detect": _text(device, "useAutoDetect"),
            }
    return controllers, video


def _datastore_name_map(client):
    refs = client.datastore_ids()
    groups = {}
    for typ, ref in refs:
        groups.setdefault(typ, []).append(ref)
    names = {}
    for typ, ids in groups.items():
        props = client.retrieve(typ, ids, ["name"])
        for ds_id in ids:
            element = props.get(ds_id, {}).get("name")
            if element is not None:
                names[ds_id] = clean(element.text or ds_id)
    return names


def get_vm_inventory(client, _params, _config):
    rows = vm_rows(client)
    vms = []
    for row in rows:
        state = vm_field(row, "runtime.powerState")
        tools_state = vm_field(row, "guest.toolsRunningStatus")
        vms.append(
            {
                "id": row["id"],
                "name": row["name"],
                "power_state": state,
                "power_label": power_label(state),
                "guest_os": vm_field(row, "guest.guestFullName") or vm_field(row, "config.guestFullName") or "-",
                "ip": vm_field(row, "guest.ipAddress") or "",
                "hostname": vm_field(row, "guest.hostName") or "",
                "cpu": vm_field(row, "config.hardware.numCPU") or "",
                "memory_mb": vm_field(row, "config.hardware.memoryMB") or "",
                "tools_status": tools_state,
                "tools_label": tools_label(tools_state),
                "uuid": vm_field(row, "config.uuid") or "",
            }
        )
    return json.dumps({"total": len(vms), "vms": vms}, ensure_ascii=False)


VM_DETAIL_PATHS = VM_PATHS + [
    "config.hardware.device",
    "config.version",
    "config.firmware",
    "config.guestId",
    "config.annotation",
    "config.files.vmPathName",
    "guest.guestState",
    "guest.net",
    "guest.toolsVersion",
    "guest.toolsVersionStatus2",
    "datastore",
    "snapshot",
]


def get_vm_detail(client, params, _config):
    row = find_vm(client, params.get("vm_name", ""))
    vm_id = row["id"]
    props = client.retrieve("VirtualMachine", [vm_id], VM_DETAIL_PATHS).get(vm_id, {})

    def val(path):
        element = props.get(path)
        return (element.text or "").strip() if element is not None else ""

    guest_os = val("guest.guestFullName") or val("config.guestFullName") or "-"
    configured_guest_os = val("config.guestFullName") or "-"
    ips = []
    primary_ip = val("guest.ipAddress")
    if primary_ip:
        ips.append(primary_ip)
    guest_net = props.get("guest.net")
    if guest_net is not None:
        for nic in list(guest_net):
            if _local(nic.tag) != "GuestNicInfo":
                continue
            network = _text(nic, "network")
            device_id = _text(nic, "deviceConfigId")
            if not network and (not device_id or device_id.startswith("-")):
                continue
            for ip_element in [item for item in list(nic) if _local(item.tag) == "ipAddress"]:
                address = (ip_element.text or "").strip()
                if address and address not in ips:
                    ips.append(address)
    disks, nics, cdroms = parse_vm_devices(props.get("config.hardware.device"))
    controllers, video = parse_vm_controllers(props.get("config.hardware.device"))
    ds_names = _datastore_name_map(client)
    network_names = []
    for net_typ, net_id in client.network_ids():
        net_props = client.retrieve(net_typ, [net_id], ["name"]).get(net_id, {})
        net_name = clean(net_props.get("name").text if net_props.get("name") is not None else "")
        if net_name and net_name not in network_names:
            network_names.append(net_name)
    datastores = [ds_names.get(ref, ref) for _, ref in [(item.attrib.get("type", ""), (item.text or "").strip()) for item in list(props["datastore"])]] if props.get("datastore") is not None else []
    host_id = val("runtime.host")
    host_name = host_id
    if host_id:
        host_props = client.retrieve("HostSystem", [host_id], ["name"])
        element = host_props.get(host_id, {}).get("name")
        if element is not None and element.text:
            host_name = element.text
    snapshot_data = parse_snapshot_info(props.get("snapshot"))
    snapshot_items = []
    for entry in snapshot_data["snapshots"]:
        snapshot_items.append(
            {
                "ref": entry["ref"],
                "id": entry["id"],
                "name": clean(entry["name"]),
                "depth": entry["depth"],
                "created": entry["created"],
                "state": entry["state"],
                "description": clean(entry["description"]),
                "is_current": entry["ref"] == snapshot_data["current"],
            }
        )
    current_snapshot = ""
    for item in snapshot_items:
        if item["is_current"]:
            current_snapshot = item["name"]
            break
    detail = {
        "id": vm_id,
        "name": row["name"],
        "power_state": val("runtime.powerState"),
        "power_label": power_label(val("runtime.powerState")),
        "guest_state": val("guest.guestState") or "unknown",
        "guest_os": guest_os,
        "configured_guest_os": configured_guest_os,
        "guest_id": val("config.guestId"),
        "hostname": val("guest.hostName") or "",
        "ip_addresses": ips,
        "cpu": val("config.hardware.numCPU") or "",
        "memory_mb": val("config.hardware.memoryMB") or "",
        "tools_status": val("guest.toolsRunningStatus"),
        "tools_label": tools_label(val("guest.toolsRunningStatus")),
        "tools_version": val("guest.toolsVersion") or "",
        "tools_version_status": val("guest.toolsVersionStatus2") or "",
        "firmware": val("config.firmware") or "-",
        "hardware_version": val("config.version") or "-",
        "host_version": clean((client.about or {}).get("fullName") or ""),
        "host_id": host_id,
        "host_name": host_name or "-",
        "datastores": datastores,
        "vmx_path": val("config.files.vmPathName") or "",
        "annotation": val("config.annotation") or "",
        "uuid": val("config.uuid") or "",
        "instance_uuid": val("config.instanceUuid") or "",
        "disks": disks,
        "nics": nics,
        "cdroms": cdroms,
        "controllers": controllers,
        "video": video,
        "networks": network_names,
        "snapshots": {
            "current": current_snapshot,
            "count": len(snapshot_items),
            "items": snapshot_items,
        },
    }
    return json.dumps(detail, ensure_ascii=False)


def find_vm(client, name):
    wanted = clean(name)
    if not wanted:
        raise PluginError("请填写虚拟机名称（vm_name）")
    rows = vm_rows(client)
    exact = [row for row in rows if row["name"] == wanted]
    if not exact:
        exact = [row for row in rows if row["name"].lower() == wanted.lower()]
    if not exact:
        available = "、".join(row["name"] for row in rows[:20]) or "（无）"
        raise PluginError("未找到名称为「%s」的虚拟机。可用虚拟机：%s" % (wanted, available))
    if len(exact) > 1:
        raise PluginError("存在多台同名虚拟机「%s」，无法唯一确定目标" % wanted)
    return exact[0]


def vm_exists(client, name):
    wanted = clean(name).lower()
    return any(row["name"].lower() == wanted for row in vm_rows(client))


def validate_vm_name(name):
    name = clean(name)
    if not name:
        raise PluginError("虚拟机名称不能为空")
    if "/" in name or "\\" in name:
        raise PluginError("虚拟机名称不能包含路径分隔符 / 或 \\")
    if "[" in name or "]" in name:
        raise PluginError("虚拟机名称不能包含方括号 [ 或 ]")
    if len(name) > 80:
        raise PluginError("虚拟机名称不能超过 80 个字符")
    return name


def parse_int_param(params, key, label, default=None):
    raw = clean(params.get(key, ""))
    if raw == "":
        if default is None:
            return None
        raw = str(default)
    try:
        value = int(raw, 10)
    except ValueError:
        raise PluginError("「%s」必须是整数" % label)
    return value


def parse_yes_no(value, label):
    value = clean(value)
    if value not in ("是", "否"):
        raise PluginError("「%s」仅支持：是、否" % label)
    return value == "是"


def require_confirm(params, message="该操作会创建、修改或删除虚拟机，请先将「确认执行」设为「是」再执行"):
    if clean(params.get("confirm") or "否") != "是":
        raise PluginError(message)


def find_datastore(client, name):
    wanted = clean(name)
    if not wanted:
        raise PluginError("请填写数据存储名称（datastore）")
    refs = client.datastore_ids()
    groups = {}
    for typ, ref in refs:
        groups.setdefault(typ, []).append(ref)
    candidates = []
    for typ, ids in groups.items():
        props = client.retrieve(typ, ids, ["name"])
        for ds_id in ids:
            element = props.get(ds_id, {}).get("name")
            ds_name = clean(element.text or "") if element is not None else ""
            if ds_name:
                candidates.append(((typ, ds_id), ds_name))
    for ref, ds_name in candidates:
        if ds_name == wanted:
            return ref, ds_name
    for ref, ds_name in candidates:
        if ds_name.lower() == wanted.lower():
            return ref, ds_name
    available = "、".join(ds_name for _, ds_name in candidates) or "（无）"
    raise PluginError("未找到数据存储「%s」。可用数据存储：%s" % (wanted, available))


def find_network(client, name):
    wanted = clean(name)
    if not wanted:
        return None, ""
    refs = client.network_ids()
    groups = {}
    for typ, ref in refs:
        groups.setdefault(typ, []).append(ref)
    candidates = []
    for typ, ids in groups.items():
        props = client.retrieve(typ, ids, ["name"])
        for net_id in ids:
            element = props.get(net_id, {}).get("name")
            net_name = clean(element.text or "") if element is not None else ""
            if net_name:
                candidates.append(((typ, net_id), net_name))
    for ref, net_name in candidates:
        if net_name == wanted:
            return ref, net_name
    for ref, net_name in candidates:
        if net_name.lower() == wanted.lower():
            return ref, net_name
    available = "、".join(net_name for _, net_name in candidates) or "（无）"
    raise PluginError("未找到网络「%s」。可用网络：%s" % (wanted, available))


def vm_status_text(row):
    values = {
        "名称": row["name"],
        "电源状态": power_label(vm_field(row, "runtime.powerState")),
        "客户机系统": vm_field(row, "guest.guestFullName") or vm_field(row, "config.guestFullName") or "-",
        "vCPU": vm_field(row, "config.hardware.numCPU") or "-",
        "内存": fmt_gb_from_mb(vm_field(row, "config.hardware.memoryMB")),
        "IP 地址": vm_field(row, "guest.ipAddress") or "-",
        "客户机主机名": vm_field(row, "guest.hostName") or "-",
        "VMware Tools": tools_label(vm_field(row, "guest.toolsRunningStatus")),
        "UUID": vm_field(row, "config.uuid") or "-",
        "实例 UUID": vm_field(row, "config.instanceUuid") or "-",
    }
    return "\n".join("%s: %s" % (key, clean(value)) for key, value in values.items())


def get_vm_power(client, params, _config):
    operation = clean(params.get("operation") or "查看状态")
    confirm = clean(params.get("confirm") or "否")
    operations = ["查看状态", "开机", "关机", "强制断电", "重启", "强制重启", "挂起"]
    if operation not in operations:
        raise PluginError("不支持的电源操作：%s" % operation)
    row = find_vm(client, params.get("vm_name", ""))
    vm_id = row["id"]
    name = row["name"]
    before_state = vm_field(row, "runtime.powerState")
    tools_state = vm_field(row, "guest.toolsRunningStatus")
    if operation == "查看状态":
        return "OpsDeck · ESXi 虚拟机状态\n" + "=" * 32 + "\n" + vm_status_text(row)
    if confirm != "是":
        raise PluginError("该操作会改变虚拟机状态，请先将「确认执行」设为「是」再执行")

    messages = []
    task_method = None
    void_method = None
    wait_timeout = 120
    if operation == "开机":
        if before_state == "poweredOn":
            return "虚拟机「%s」当前已是开机状态，无需操作。" % name
        if before_state not in ("poweredOff", "suspended"):
            raise PluginError("虚拟机当前状态为 %s，无法执行开机" % power_label(before_state))
        task_method = "PowerOnVM_Task"
    elif operation == "关机":
        if before_state == "poweredOff":
            return "虚拟机「%s」当前已是关机状态，无需操作。" % name
        if before_state != "poweredOn":
            raise PluginError("虚拟机当前状态为 %s，无法执行正常关机" % power_label(before_state))
        if tools_state != "guestToolsRunning":
            raise PluginError("VMware Tools 当前状态为「%s」，无法执行正常关机；如确认可中断业务，可使用「强制断电」" % tools_label(tools_state))
        void_method = "ShutdownGuest"
        messages.append("已向虚拟机发送正常关机请求（依赖正在运行的 VMware Tools，实际关机可能需要一些时间）。")
    elif operation == "强制断电":
        if before_state == "poweredOff":
            return "虚拟机「%s」当前已是关机状态，无需操作。" % name
        if before_state != "poweredOn":
            raise PluginError("虚拟机当前状态为 %s，无法执行强制断电" % power_label(before_state))
        task_method = "PowerOffVM_Task"
    elif operation == "重启":
        if before_state != "poweredOn":
            raise PluginError("只有开机状态的虚拟机才能执行正常重启，当前为 %s" % power_label(before_state))
        if tools_state != "guestToolsRunning":
            raise PluginError("VMware Tools 当前状态为「%s」，无法执行正常重启；如确认可中断业务，可使用「强制重启」" % tools_label(tools_state))
        void_method = "RebootGuest"
        messages.append("已向虚拟机发送正常重启请求（依赖正在运行的 VMware Tools，实际重启可能需要一些时间）。")
    elif operation == "强制重启":
        if before_state != "poweredOn":
            raise PluginError("只有开机状态的虚拟机才能执行强制重启，当前为 %s" % power_label(before_state))
        task_method = "ResetVM_Task"
    elif operation == "挂起":
        if before_state == "suspended":
            return "虚拟机「%s」当前已处于挂起状态，无需操作。" % name
        if before_state != "poweredOn":
            raise PluginError("只有开机状态的虚拟机才能挂起，当前为 %s" % power_label(before_state))
        task_method = "SuspendVM_Task"

    if task_method:
        client.invoke_vm_task(task_method, vm_id, timeout=wait_timeout)
        messages.append("ESXi 任务 %s 执行成功。" % task_method)
    elif void_method:
        client.invoke_vm_void(void_method, vm_id)
    else:
        raise PluginError("未识别的操作")

    fresh = find_vm(client, name)
    after_state = vm_field(fresh, "runtime.powerState")
    lines = [
        "OpsDeck · ESXi 虚拟机操作结果",
        "=" * 36,
        "虚拟机: %s" % name,
        "操作: %s" % operation,
        "电源状态: %s → %s" % (power_label(before_state), power_label(after_state)),
    ]
    lines.extend(messages)
    if void_method:
        lines.append("当前状态（可能仍在处理中）: %s" % power_label(after_state))
    return "\n".join(lines)


# ---------------------------------------------------------------------------- provisioning / VM management

def get_guest_os_list(client, params, _config):
    keyword = clean(params.get("keyword", "")).lower()
    options = client.guest_os_options()
    options.sort(key=lambda item: item["name"].lower())
    if keyword:
        options = [item for item in options if keyword in (item["id"] + " " + item["name"] + " " + item["family"]).lower()]
    lines = ["ESXi 支持的客户机操作系统（共 %d 个）" % len(options), "id|名称"]
    for item in options:
        lines.append("%s|%s" % (item["id"], item["name"]))
    return "\n".join(lines)


def get_create_vm(client, params, _config):
    require_confirm(params)
    name = validate_vm_name(params.get("vm_name", ""))
    if vm_exists(client, name):
        raise PluginError("已存在同名虚拟机「%s」，请更换名称" % name)
    guest_id = clean(params.get("guest_id") or "otherGuest64")
    cpu = parse_int_param(params, "cpu", "vCPU 数量", 2)
    memory_mb = parse_int_param(params, "memory_mb", "内存 (MB)", 2048)
    disk_gb = parse_int_param(params, "disk_gb", "磁盘大小 (GB)", 20)
    if cpu < 1 or cpu > 1024:
        raise PluginError("vCPU 数量必须在 1-1024 之间")
    if memory_mb < 64 or memory_mb > 16 * 1024 * 1024:
        raise PluginError("内存 MB 必须在 64 到 16777216 之间")
    if disk_gb < 1 or disk_gb > 65536:
        raise PluginError("磁盘大小必须在 1-65536 GB 之间")
    host_ids = client.host_ids()
    if not host_ids:
        raise PluginError("当前 ESXi 上没有可用主机")
    host_id = host_ids[0]
    options = client.guest_os_options(host_id)
    descriptor = next((item for item in options if item["id"] == guest_id), None)
    if descriptor is None:
        raise PluginError("客户机系统 guest_id「%s」不被当前 ESXi 支持；请先运行「客户机系统选项」查询" % guest_id)
    try:
        max_cpus = int(descriptor.get("max_cpus") or 0)
        if max_cpus and cpu > max_cpus:
            raise PluginError("客户机系统 %s 最多支持 %d 个 vCPU" % (guest_id, max_cpus))
        min_mem = int(descriptor.get("min_memory_mb") or 0)
        max_mem = int(descriptor.get("max_memory_mb") or 0)
        if min_mem and memory_mb < min_mem:
            raise PluginError("客户机系统 %s 至少需要 %d MB 内存" % (guest_id, min_mem))
        if max_mem and memory_mb > max_mem:
            raise PluginError("客户机系统 %s 最多支持 %d MB 内存" % (guest_id, max_mem))
    except ValueError:
        pass
    firmware_req = clean(params.get("firmware") or "推荐")
    if firmware_req == "推荐":
        firmware = descriptor.get("recommended_firmware") or "bios"
    elif firmware_req.lower() in ("bios", "efi"):
        firmware = firmware_req.lower()
    else:
        raise PluginError("固件类型仅支持：推荐、bios、efi")
    supported_fw = [clean(item).lower() for item in descriptor.get("supported_firmware") or []]
    if supported_fw and firmware.lower() not in supported_fw:
        raise PluginError("客户机系统 %s 不支持 %s 固件，可选：%s" % (guest_id, firmware, "、".join(supported_fw)))
    thin = parse_yes_no(params.get("thin_provision") or "是", "精简置备")
    power_on = parse_yes_no(params.get("power_on") or "否", "创建后开机")
    datastore_ref, datastore_name = find_datastore(client, params.get("datastore", ""))
    network_raw = clean(params.get("network", ""))
    if network_raw:
        network_ref, network_name = find_network(client, network_raw)
    else:
        network_ref, network_name = None, ""
    folder_ref = client.vm_folder_ref()
    pool_ref = client.resource_pool_ref(host_id)

    task_id = client.create_vm(
        folder_ref,
        name,
        guest_id,
        cpu,
        memory_mb,
        disk_gb,
        datastore_ref,
        datastore_name,
        network_ref,
        network_name,
        thin,
        firmware,
        pool_ref,
        host_id,
        timeout=180,
    )
    row = find_vm(client, name)
    if power_on and vm_field(row, "runtime.powerState") != "poweredOn":
        client.invoke_vm_task("PowerOnVM_Task", row["id"], timeout=120)
        row = find_vm(client, name)
    lines = [
        "OpsDeck · ESXi 创建虚拟机结果",
        "=" * 36,
        "虚拟机: %s" % name,
        "任务: %s（执行成功）" % task_id,
        "客户机系统: %s（%s）" % (clean(descriptor.get("name") or guest_id), guest_id),
        "CPU / 内存: %d vCPU / %d MB" % (cpu, memory_mb),
        "磁盘: %d GB（%s，数据存储 %s）" % (disk_gb, "精简置备" if thin else "厚置备", datastore_name),
        "固件: %s" % firmware,
        "网络: %s" % (network_name or "未添加网卡"),
    ]
    if power_on:
        lines.append("电源状态: %s" % power_label(vm_field(row, "runtime.powerState")))
    else:
        lines.append("提示: 虚拟机保持关机状态，尚未安装客户机操作系统。")
    return "\n".join(lines)


def get_clone_vm(client, params, _config):
    require_confirm(params)
    source = find_vm(client, params.get("source_vm", ""))
    if vm_field(source, "runtime.powerState") != "poweredOff":
        raise PluginError("克隆前请先关闭源虚拟机「%s」（当前电源状态：%s）" % (source["name"], power_label(vm_field(source, "runtime.powerState"))))
    new_name = validate_vm_name(params.get("new_vm_name", ""))
    if vm_exists(client, new_name):
        raise PluginError("已存在同名虚拟机「%s」，请更换名称" % new_name)
    power_on = parse_yes_no(params.get("power_on") or "否", "克隆后开机")
    datastore_raw = clean(params.get("datastore", ""))
    if datastore_raw:
        datastore_ref, datastore_name = find_datastore(client, datastore_raw)
    else:
        datastore_ref, datastore_name = None, "与源虚拟机相同"
    host_ids = client.host_ids()
    if not host_ids:
        raise PluginError("当前 ESXi 上没有可用主机")
    host_id = host_ids[0]
    folder_ref = client.vm_folder_ref()
    pool_ref = client.resource_pool_ref(host_id)
    task_id = client.clone_vm(
        source["id"],
        folder_ref,
        new_name,
        pool_ref,
        host_id,
        datastore_ref,
        power_on,
        timeout=180,
    )
    row = find_vm(client, new_name)
    lines = [
        "OpsDeck · ESXi 克隆虚拟机结果",
        "=" * 36,
        "源虚拟机: %s" % source["name"],
        "新虚拟机: %s" % new_name,
        "任务: %s（执行成功）" % task_id,
        "目标数据存储: %s" % datastore_name,
        "电源状态: %s" % power_label(vm_field(row, "runtime.powerState")),
    ]
    return "\n".join(lines)


def get_vm_console_ticket(client, params, config):
    """Create a short-lived WebMKS ticket for the platform-side console proxy."""
    vm = find_vm(client, params.get("vm_name", ""))
    state = vm_field(vm, "runtime.powerState")
    if state != "poweredOn":
        raise PluginError(
            "虚拟机开机后才能打开控制台「%s」（当前电源状态：%s）" % (vm["name"], power_label(state))
        )
    ticket = client.acquire_ticket(vm["id"], "webmks")
    ticket_value = clean(ticket.get("ticket", ""))
    if not ticket_value:
        raise PluginError("ESXi 未返回可用的控制台连接票据")

    path = ""
    raw_url = clean(ticket.get("url", ""))
    if raw_url:
        parsed = urlsplit(raw_url)
        if parsed.path.startswith("/ticket/"):
            path = parsed.path
    if not path:
        path = "/ticket/" + quote(ticket_value, safe="")

    host = clean(config.get("host", ""))
    if not host:
        raise PluginError("未配置 ESXi 主机地址")
    try:
        port = int(clean(ticket.get("port", "")) or config.get("port") or 443)
    except (TypeError, ValueError):
        port = int(config.get("port") or 443)
    host_for_url = "[%s]" % host if host.count(":") > 1 else host
    return json.dumps(
        {
            "vm_name": vm["name"],
            "websocket_url": "wss://%s:%d%s" % (host_for_url, port, path),
            "protocols": ["binary"],
            "insecure_tls": bool(config.get("insecure_tls", True)),
        },
        ensure_ascii=False,
    )


def get_reconfigure_vm(client, params, _config):
    require_confirm(params)
    row = find_vm(client, params.get("vm_name", ""))
    power_state = vm_field(row, "runtime.powerState")
    powered_on = power_state != "poweredOff"
    current_name = row["name"]
    new_name = clean(params.get("new_name", ""))
    cpu = parse_int_param(params, "cpu", "vCPU 数量", None)
    memory_mb = parse_int_param(params, "memory_mb", "内存 (MB)", None)
    notes = clean(params.get("notes", ""))
    if powered_on and (cpu is not None or memory_mb is not None):
        raise PluginError("修改 vCPU / 内存前请先关闭虚拟机「%s」（当前电源状态：%s）" % (row["name"], power_label(power_state)))
    if cpu is not None and (cpu < 1 or cpu > 1024):
        raise PluginError("vCPU 数量必须在 1-1024 之间")
    if memory_mb is not None and (memory_mb < 64 or memory_mb > 16 * 1024 * 1024):
        raise PluginError("内存 MB 必须在 64 到 16777216 之间")
    parts = []
    removals = []
    changes = []
    if new_name and new_name != current_name:
        new_name = validate_vm_name(new_name)
        if vm_exists(client, new_name):
            raise PluginError("已存在同名虚拟机「%s」，无法重命名为该名称" % new_name)
        parts.append("<urn:name>%s</urn:name>" % new_name.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;"))
        changes.append("名称: %s → %s" % (current_name, new_name))
    if cpu is not None:
        parts.append("<urn:numCPUs>%d</urn:numCPUs>" % cpu)
        changes.append("vCPU: %s → %d" % (vm_field(row, "config.hardware.numCPU") or "-", cpu))
    if memory_mb is not None:
        parts.append("<urn:memoryMB>%d</urn:memoryMB>" % memory_mb)
        changes.append("内存: %s → %d MB" % (vm_field(row, "config.hardware.memoryMB") or "-", memory_mb))
    if notes:
        parts.append("<urn:annotation>%s</urn:annotation>" % notes.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;"))
        changes.append("备注已更新")
    hardware_raw = (params.get("hardware_json") or "").strip()
    if hardware_raw:
        try:
            hardware_changes = json.loads(hardware_raw)
        except ValueError:
            raise PluginError("硬件变更参数（hardware_json）不是有效的 JSON")
        if not isinstance(hardware_changes, list) or len(hardware_changes) > 100:
            raise PluginError("硬件变更参数（hardware_json）必须是变更数组")
        dev_values = client.retrieve("VirtualMachine", [row["id"]], ["config.hardware.device"]).get(row["id"], {}).get("config.hardware.device")
        dev_list = list(dev_values) if dev_values is not None else []
        devices_by_key = {}
        for device in dev_list:
            devices_by_key[_text(device, "key")] = device
        next_key = [-1000]

        def alloc_key():
            next_key[0] -= 1
            return next_key[0]

        def free_unit(controller_key, start=0, end=30):
            used = set(_text(d, "unitNumber") for d in dev_list if _text(d, "controllerKey") == controller_key)
            for unit in range(start, end):
                if str(unit) not in used and unit != 7:
                    return unit
            return None

        def category_devices(kind, exclude=()):
            return [d for d in dev_list if _controller_category(_xsi_type(d)) == kind and _text(d, "key") not in exclude]

        def is_nic_type(device_type):
            return "Ethernet" in device_type or device_type.startswith("VirtualE1000") or device_type in ("VirtualVmxnet3", "VirtualVmxnet", "VirtualPCNet32")

        for item in hardware_changes:
            if not isinstance(item, dict):
                raise PluginError("硬件变更项格式错误")

        # 先校验移除项：仅允许移除非核心设备，且控制器必须先清空其下挂载的设备。
        remove_keys = set()
        for change in hardware_changes:
            if clean(change.get("op", "")) != "remove":
                continue
            rkey = clean(change.get("key", ""))
            rdev = devices_by_key.get(rkey)
            if rdev is None:
                raise PluginError("未找到要移除的硬件设备（key=%s）" % (rkey or "-"))
            rtype = _xsi_type(rdev)
            if not (rtype in ("VirtualDisk", "VirtualCdrom") or is_nic_type(rtype) or _controller_category(rtype)):
                raise PluginError("不支持移除该硬件设备：%s" % _device_label(rdev, rtype))
            if rkey in remove_keys:
                raise PluginError("硬件设备 %s 被重复移除" % rkey)
            remove_keys.add(rkey)
        for rkey in list(remove_keys):
            rdev = devices_by_key[rkey]
            rtype = _xsi_type(rdev)
            if _controller_category(rtype):
                remain = [d for d in dev_list if _text(d, "controllerKey") == rkey and _text(d, "key") not in remove_keys]
                if remain:
                    names = "、".join(_device_label(d, _xsi_type(d)) or _xsi_type(d) for d in remain)
                    raise PluginError("控制器 %s 仍连接有 %s，请先移除这些设备后再移除控制器" % (_device_label(rdev, rtype), names))

        for change in hardware_changes:
            op = clean(change.get("op", "")) or "edit"
            if op == "remove":
                rkey = clean(change.get("key", ""))
                rdev = devices_by_key[rkey]
                rtype = _xsi_type(rdev)
                spec = (
                    "<urn:deviceChange><urn:operation>remove</urn:operation>"
                    '<urn:device xsi:type="urn:%s"><urn:key>%s</urn:key></urn:device></urn:deviceChange>'
                    % (rtype, rkey)
                )
                if rtype == "VirtualDisk":
                    label = "移除硬盘 %s（VMDK 文件保留在数据存储）" % _device_label(rdev, "Hard disk")
                    priority = 0
                elif _controller_category(rtype):
                    label = "移除控制器 %s" % _device_label(rdev, rtype)
                    priority = 1
                elif rtype == "VirtualCdrom":
                    label = "移除 CD/DVD 驱动器 %s" % _device_label(rdev, "CD/DVD drive")
                    priority = 0
                else:
                    label = "移除网络适配器 %s" % _device_label(rdev, "Network adapter")
                    priority = 0
                removals.append((priority, spec, label))
                continue
            if op == "add_disk":
                try:
                    add_gb = float(change.get("capacity_gb") or 20)
                except (TypeError, ValueError):
                    raise PluginError("新增硬盘容量必须是数字（GB）")
                if add_gb < 1 or add_gb > 65536:
                    raise PluginError("硬盘容量必须在 1-65536 GB 之间")
                ds_name = clean(change.get("datastore", ""))
                if not ds_name:
                    raise PluginError("请选择新硬盘所在的数据存储")
                ds_ref, ds_name = find_datastore(client, ds_name)
                chosen = None
                for ctrl in category_devices("scsi", remove_keys):
                    unit = free_unit(_text(ctrl, "key"), 1, 16)
                    if unit is not None:
                        chosen = (_text(ctrl, "key"), unit)
                        break
                if chosen is None:
                    raise PluginError("没有可用的 SCSI 控制器，请先添加 SCSI 控制器")
                existing_names = set(_text(_first(d, "backing"), "fileName") for d in dev_list if _xsi_type(d) == "VirtualDisk")
                suffix = 1
                while True:
                    disk_name = "%s_%d.vmdk" % (row["name"], suffix)
                    vmdk_path = "[%s] %s/%s" % (ds_name, row["name"], disk_name)
                    if vmdk_path not in existing_names:
                        break
                    suffix += 1
                thin = "true" if change.get("thin", True) else "false"
                disk_key = alloc_key()
                parts.append(
                    "<urn:deviceChange><urn:operation>add</urn:operation><urn:fileOperation>create</urn:fileOperation>"
                    '<urn:device xsi:type="urn:VirtualDisk"><urn:key>%d</urn:key>'
                    '<urn:backing xsi:type="urn:VirtualDiskFlatVer2BackingInfo"><urn:fileName>%s</urn:fileName>'
                    '<urn:datastore type="Datastore">%s</urn:datastore><urn:diskMode>persistent</urn:diskMode><urn:thinProvisioned>%s</urn:thinProvisioned></urn:backing>'
                    "<urn:controllerKey>%s</urn:controllerKey><urn:unitNumber>%d</urn:unitNumber><urn:capacityInKB>%d</urn:capacityInKB>"
                    "</urn:device></urn:deviceChange>"
                    % (disk_key, xml_escape(vmdk_path), xml_escape(ds_ref[1]), thin, chosen[0], chosen[1], int(round(add_gb * 1048576)))
                )
                changes.append("新增硬盘: %.1f GB（%s，%s）" % (add_gb, ds_name, "精简置备" if thin == "true" else "厚置备"))
                continue
            if op == "add_nic":
                net_name = clean(change.get("network", ""))
                if not net_name:
                    raise PluginError("请选择网络")
                net_ref, net_name = find_network(client, net_name)
                nic_type = clean(change.get("type", "")) or "VirtualVmxnet3"
                if nic_type not in ("VirtualVmxnet3", "VirtualE1000e", "VirtualE1000"):
                    raise PluginError("不支持的网卡类型")
                connected = "true" if change.get("connected", True) else "false"
                parts.append(
                    "<urn:deviceChange><urn:operation>add</urn:operation>"
                    '<urn:device xsi:type="urn:%s"><urn:key>%d</urn:key>'
                    '<urn:backing xsi:type="urn:VirtualEthernetCardNetworkBackingInfo"><urn:deviceName>%s</urn:deviceName>'
                    '<urn:network type="%s">%s</urn:network></urn:backing>'
                    "<urn:connectable><urn:startConnected>%s</urn:startConnected><urn:connected>%s</urn:connected><urn:allowGuestControl>true</urn:allowGuestControl></urn:connectable>"
                    "<urn:addressType>generated</urn:addressType></urn:device></urn:deviceChange>"
                    % (nic_type, alloc_key(), xml_escape(net_name), xml_escape(net_ref[0]), xml_escape(net_ref[1]), connected, connected)
                )
                changes.append("新增网络适配器（%s，%s）" % (nic_type, net_name))
                continue
            if op == "add_cdrom":
                iso = clean(change.get("iso", ""))
                if not (iso.startswith("[") and "]" in iso):
                    raise PluginError("ISO 路径格式应类似 [datastore1] iso/windows.iso")
                ds_name = iso[1:iso.index("]")]
                ds_ref, ds_name = find_datastore(client, ds_name)
                ctrl = category_devices("sata", remove_keys)
                if not ctrl:
                    raise PluginError("没有可用的 SATA 控制器，请先添加 SATA 控制器")
                unit = free_unit(_text(ctrl[0], "key"), 0, 30)
                if unit is None:
                    raise PluginError("SATA 控制器没有可用的端口")
                connected = "true" if change.get("connected", True) else "false"
                parts.append(
                    "<urn:deviceChange><urn:operation>add</urn:operation>"
                    '<urn:device xsi:type="urn:VirtualCdrom"><urn:key>%d</urn:key>'
                    '<urn:backing xsi:type="urn:VirtualCdromIsoBackingInfo"><urn:fileName>%s</urn:fileName>'
                    '<urn:datastore type="Datastore">%s</urn:datastore></urn:backing>'
                    "<urn:controllerKey>%s</urn:controllerKey><urn:unitNumber>%d</urn:unitNumber>"
                    "<urn:connectable><urn:startConnected>%s</urn:startConnected><urn:connected>%s</urn:connected></urn:connectable>"
                    "</urn:device></urn:deviceChange>"
                    % (alloc_key(), xml_escape(iso), xml_escape(ds_ref[1]), _text(ctrl[0], "key"), unit, connected, connected)
                )
                changes.append("新增 CD/DVD 驱动器（%s）" % iso)
                continue
            if op == "add_controller":
                ctype = clean(change.get("type", "")).lower()
                mapping = {"scsi": "VirtualLsiLogicSASController", "sata": "VirtualAHCIController", "usb": "VirtualUSBXHCIController"}
                if ctype not in mapping:
                    raise PluginError("仅支持添加 scsi / sata / usb 控制器")
                bus = 0
                used_bus = set(_text(d, "busNumber") for d in category_devices(ctype, remove_keys))
                while str(bus) in used_bus:
                    bus += 1
                dev_type = mapping[ctype]
                extra = "<urn:busNumber>%d</urn:busNumber>" % bus
                if ctype == "scsi":
                    extra += "<urn:sharedBus>noSharing</urn:sharedBus>"
                if ctype == "usb":
                    extra += "<urn:autoConnectDevices>true</urn:autoConnectDevices>"
                parts.append('<urn:deviceChange><urn:operation>add</urn:operation><urn:device xsi:type="urn:%s"><urn:key>%d</urn:key>%s</urn:device></urn:deviceChange>' % (dev_type, alloc_key(), extra))
                changes.append("新增 %s 控制器" % ctype.upper())
                continue
            kind = clean(change.get("kind", ""))
            key = clean(change.get("key", ""))
            if key in remove_keys:
                raise PluginError("设备 %s 不能在同一批变更中同时修改并移除" % key)
            device = devices_by_key.get(key)
            if device is None:
                raise PluginError("未找到要修改的硬件设备（key=%s）" % (key or "-"))
            device_type = _xsi_type(device)
            if kind == "disk":
                if device_type != "VirtualDisk":
                    raise PluginError("设备 %s 不是虚拟磁盘" % key)
                try:
                    new_gb = float(change.get("capacity_gb"))
                except (TypeError, ValueError):
                    raise PluginError("硬盘容量必须是数字（GB）")
                if new_gb <= 0 or new_gb > 65536:
                    raise PluginError("硬盘容量必须在 1-65536 GB 之间")
                old_kb = float(_text(device, "capacityInKB") or 0)
                old_gb = old_kb / 1048576.0
                new_kb = int(round(new_gb * 1048576))
                if new_kb <= int(round(old_kb)):
                    raise PluginError("硬盘容量只能增大，不能缩小（%s → %s GB）" % ("%.2f" % old_gb, "%.2f" % new_gb))
                parts.append(
                    "<urn:deviceChange><urn:operation>edit</urn:operation>"
                    '<urn:device xsi:type="urn:VirtualDisk"><urn:key>%s</urn:key>'
                    "<urn:capacityInKB>%d</urn:capacityInKB></urn:device></urn:deviceChange>"
                    % (key, new_kb)
                )
                changes.append("硬盘 %s: %.2f → %.2f GB" % (_device_label(device, "Hard disk"), old_gb, new_gb))
            elif kind == "nic":
                if not is_nic_type(device_type):
                    raise PluginError("设备 %s 不是网络适配器" % key)
                has_connected = "connected" in change
                has_network = "network" in change
                if not has_connected and not has_network:
                    raise PluginError("网络适配器 %s 没有可应用的修改" % key)
                inner = "<urn:key>%s</urn:key>" % key
                labels = []
                if has_network:
                    net_ref, net_name = find_network(client, change.get("network", ""))
                    inner += (
                        '<urn:backing xsi:type="urn:VirtualEthernetCardNetworkBackingInfo"><urn:deviceName>%s</urn:deviceName>'
                        '<urn:network type="%s">%s</urn:network></urn:backing>'
                        % (xml_escape(net_name), xml_escape(net_ref[0]), xml_escape(net_ref[1]))
                    )
                    labels.append("网络 → %s" % net_name)
                if has_connected:
                    connected = change.get("connected")
                    if not isinstance(connected, bool):
                        raise PluginError("连接状态必须是布尔值")
                    value = "true" if connected else "false"
                    inner += "<urn:connectable><urn:connected>%s</urn:connected><urn:startConnected>%s</urn:startConnected></urn:connectable>" % (value, value)
                    labels.append("已连接" if connected else "已断开")
                parts.append(
                    "<urn:deviceChange><urn:operation>edit</urn:operation>"
                    '<urn:device xsi:type="urn:%s">%s</urn:device></urn:deviceChange>'
                    % (device_type, inner)
                )
                changes.append("网络适配器 %s: %s" % (_device_label(device, "Network adapter"), "，".join(labels)))
            elif kind == "cdrom":
                if device_type != "VirtualCdrom":
                    raise PluginError("设备 %s 不是 CD/DVD 驱动器" % key)
                has_connected = "connected" in change
                has_iso = "iso" in change
                client_mode = clean(change.get("mode", "")) == "client"
                if not (has_connected or has_iso or client_mode):
                    raise PluginError("CD/DVD 驱动器 %s 没有可应用的修改" % key)
                inner = "<urn:key>%s</urn:key>" % key
                labels = []
                if client_mode:
                    inner += (
                        '<urn:backing xsi:type="urn:VirtualCdromRemotePassthroughBackingInfo">'
                        "<urn:deviceName></urn:deviceName><urn:exclusive>false</urn:exclusive></urn:backing>"
                    )
                    labels.append("客户端设备")
                elif has_iso:
                    iso = clean(change.get("iso", ""))
                    if not (iso.startswith("[") and "]" in iso and iso.lower().endswith(".iso")):
                        raise PluginError("ISO 路径格式应类似 [datastore1] iso/windows.iso")
                    ds_name = iso[1:iso.index("]")]
                    ds_ref, ds_name = find_datastore(client, ds_name)
                    inner += (
                        '<urn:backing xsi:type="urn:VirtualCdromIsoBackingInfo"><urn:fileName>%s</urn:fileName>'
                        '<urn:datastore type="Datastore">%s</urn:datastore></urn:backing>'
                        % (xml_escape(iso), xml_escape(ds_ref[1]))
                    )
                    labels.append("ISO → %s" % iso)
                if has_connected:
                    connected = change.get("connected")
                    if not isinstance(connected, bool):
                        raise PluginError("连接状态必须是布尔值")
                    value = "true" if connected else "false"
                    inner += "<urn:connectable><urn:connected>%s</urn:connected><urn:startConnected>%s</urn:startConnected></urn:connectable>" % (value, value)
                    labels.append("已连接" if connected else "已断开")
                parts.append(
                    "<urn:deviceChange><urn:operation>edit</urn:operation>"
                    '<urn:device xsi:type="urn:%s">%s</urn:device></urn:deviceChange>'
                    % (device_type, inner)
                )
                changes.append("CD/DVD 驱动器 %s: %s" % (_device_label(device, "CD/DVD drive"), "，".join(labels)))
            elif kind == "controller":
                category = _controller_category(device_type)
                if not category:
                    raise PluginError("设备 %s 不是可修改类型的控制器" % key)
                new_type = clean(change.get("type", ""))
                allowed = {
                    "scsi": ("VirtualLsiLogicSASController", "VirtualLsiLogicController", "VirtualBusLogicController", "ParaVirtualSCSIController"),
                    "sata": ("VirtualAHCIController",),
                    "usb": ("VirtualUSBXHCIController", "VirtualUSBController"),
                }
                if new_type not in allowed[category]:
                    raise PluginError("控制器 %s 不支持类型「%s」" % (_device_label(device, device_type), new_type or "-"))
                if new_type == device_type:
                    continue
                bus = _text(device, "busNumber") or "0"
                inner = "<urn:key>%s</urn:key><urn:busNumber>%s</urn:busNumber>" % (key, bus)
                if category == "scsi":
                    inner += "<urn:sharedBus>%s</urn:sharedBus>" % (_text(device, "sharedBus") or "noSharing")
                elif category == "usb":
                    inner += "<urn:autoConnectDevices>%s</urn:autoConnectDevices>" % (_text(device, "autoConnectDevices") or "false")
                    if new_type == "VirtualUSBController":
                        inner += "<urn:ehciEnabled>%s</urn:ehciEnabled>" % (_text(device, "ehciEnabled") or "true")
                parts.append(
                    "<urn:deviceChange><urn:operation>edit</urn:operation>"
                    '<urn:device xsi:type="urn:%s">%s</urn:device></urn:deviceChange>'
                    % (new_type, inner)
                )
                changes.append("控制器 %s: %s → %s" % (_device_label(device, device_type), device_type, new_type))
            elif kind == "video":
                if device_type != "VirtualMachineVideoCard":
                    raise PluginError("设备 %s 不是虚拟显卡" % key)
                auto = change.get("auto_detect")
                if not isinstance(auto, bool):
                    raise PluginError("显卡设置参数无效")
                inner = "<urn:key>%s</urn:key>" % key
                if auto:
                    inner += "<urn:useAutoDetect>true</urn:useAutoDetect>"
                    changes.append("显卡: 默认设置")
                else:
                    try:
                        nd = int(change.get("num_displays"))
                    except (TypeError, ValueError):
                        raise PluginError("显示器数量必须是整数")
                    if nd < 1 or nd > 10:
                        raise PluginError("显示器数量必须在 1-10 之间")
                    try:
                        ram_mb = float(change.get("video_ram_mb"))
                    except (TypeError, ValueError):
                        raise PluginError("显存大小必须是数字（MB）")
                    if ram_mb < 4 or ram_mb > 2048:
                        raise PluginError("显存大小必须在 4-2048 MB 之间")
                    inner += "<urn:useAutoDetect>false</urn:useAutoDetect><urn:numDisplays>%d</urn:numDisplays><urn:videoRamSizeInKB>%d</urn:videoRamSizeInKB>" % (nd, int(round(ram_mb * 1024)))
                    changes.append("显卡: 自定义（%d 个显示器，%.0f MB 显存）" % (nd, ram_mb))
                parts.append(
                    "<urn:deviceChange><urn:operation>edit</urn:operation>"
                    '<urn:device xsi:type="urn:VirtualMachineVideoCard">%s</urn:device></urn:deviceChange>'
                    % inner
                )
            else:
                raise PluginError("不支持的硬件变更类型：%s" % (kind or "-"))
        if removals:
            removals.sort(key=lambda item: item[0])
            for _priority, spec, label in removals:
                parts.append(spec)
                changes.append(label)
    if not parts:
        raise PluginError("没有可应用的修改：请修改 vCPU、内存、硬盘容量、设备连接状态或名称 / 备注")
    try:
        task_id = client.reconfig_vm(row["id"], "".join(parts), timeout=180)
    except EsxiError as exc:
        if powered_on:
            raise EsxiError(
                "%s。当前虚拟机「%s」处于%s状态：修改网卡网络 / 连接、CD/DVD 介质等可能支持在线生效；"
                "但移除设备、调整控制器或显卡、修改磁盘容量等需要客户机支持热插拔，否则请关闭虚拟机后重试"
                % (exc, row["name"], power_label(power_state))
            )
        raise
    target_name = new_name if new_name else current_name
    fresh = find_vm(client, target_name)
    lines = [
        "OpsDeck · ESXi 虚拟机配置修改结果",
        "=" * 36,
        "虚拟机: %s" % target_name,
        "任务: %s（执行成功）" % task_id,
    ]
    lines.extend(changes)
    lines.extend(
        [
            "当前配置: %s vCPU / %s MB 内存" % (vm_field(fresh, "config.hardware.numCPU") or "-", vm_field(fresh, "config.hardware.memoryMB") or "-"),
            "电源状态: %s" % power_label(vm_field(fresh, "runtime.powerState")),
        ]
    )
    return "\n".join(lines)


def get_register_vm(client, params, _config):
    require_confirm(params)
    vmx_path = str(params.get("vmx_path", "")).strip()
    if not (vmx_path.startswith("[") and "]" in vmx_path and vmx_path.lower().endswith(".vmx")):
        raise PluginError("VMX 路径格式应类似 [datastore1] my-vm/my-vm.vmx")
    name = clean(params.get("name", ""))
    if name:
        validate_vm_name(name)
        if vm_exists(client, name):
            raise PluginError("已存在同名虚拟机「%s」，请更换名称" % name)
    host_ids = client.host_ids()
    if not host_ids:
        raise PluginError("当前 ESXi 上没有可用主机")
    host_id = host_ids[0]
    folder_ref = client.vm_folder_ref()
    pool_ref = client.resource_pool_ref(host_id)
    task_id = client.register_vm(folder_ref, vmx_path, name, pool_ref, host_id, timeout=180)
    lines = [
        "OpsDeck · ESXi 注册虚拟机结果",
        "=" * 36,
        "VMX 路径: %s" % vmx_path,
        "任务: %s（执行成功）" % task_id,
    ]
    if name:
        row = find_vm(client, name)
        lines.append("虚拟机: %s" % name)
        lines.append("电源状态: %s" % power_label(vm_field(row, "runtime.powerState")))
    else:
        lines.append("提示: 未指定显示名称，ESXi 已按 VMX 配置注册；请到虚拟机列表确认。")
    return "\n".join(lines)


def get_unregister_vm(client, params, _config):
    require_confirm(params)
    row = find_vm(client, params.get("vm_name", ""))
    if vm_field(row, "runtime.powerState") != "poweredOff":
        raise PluginError("从清单移除前请先关闭虚拟机「%s」（当前电源状态：%s）" % (row["name"], power_label(vm_field(row, "runtime.powerState"))))
    vm_id = row["id"]
    name = row["name"]
    client.unregister_vm(vm_id)
    if vm_exists(client, name):
        raise PluginError("ESXi 未确认虚拟机已从清单移除，请刷新虚拟机列表")
    return "\n".join(
        [
            "OpsDeck · ESXi 从清单移除虚拟机结果",
            "=" * 36,
            "虚拟机: %s" % name,
            "状态: 已从 ESXi 清单移除（UnregisterVM）",
            "说明: 虚拟机磁盘与配置文件仍保留在数据存储中，可通过「注册虚拟机」重新注册。",
        ]
    )


def get_delete_vm(client, params, _config):
    require_confirm(params)
    row = find_vm(client, params.get("vm_name", ""))
    if vm_field(row, "runtime.powerState") != "poweredOff":
        raise PluginError("删除虚拟机前请先关闭虚拟机「%s」（当前电源状态：%s）" % (row["name"], power_label(vm_field(row, "runtime.powerState"))))
    vm_id = row["id"]
    name = row["name"]
    task_id = client.destroy_vm(vm_id, timeout=180)
    if vm_exists(client, name):
        raise PluginError("ESXi 未确认虚拟机已删除，请刷新虚拟机列表")
    return "\n".join(
        [
            "OpsDeck · ESXi 删除虚拟机结果",
            "=" * 36,
            "虚拟机: %s" % name,
            "任务: %s（执行成功）" % task_id,
            "状态: 已彻底删除虚拟机及其磁盘文件（DestroyVM_Task）",
            "注意: 此操作不可恢复。",
        ]
    )


# ---------------------------------------------------------------------------- snapshots

def snapshot_info(client, vm_id):
    props = client.retrieve("VirtualMachine", [vm_id], ["snapshot"])
    value = props.get(vm_id, {}).get("snapshot")
    return parse_snapshot_info(value)


def snapshot_public_items(info):
    items = []
    for entry in info["snapshots"]:
        items.append(
            {
                "ref": entry["ref"],
                "id": entry["id"],
                "name": clean(entry["name"]),
                "depth": entry["depth"],
                "created": entry["created"],
                "state": entry["state"],
                "state_label": power_label(entry["state"]),
                "description": clean(entry["description"]),
                "is_current": entry["ref"] == info["current"],
            }
        )
    return items


def get_snapshot_data(client, params, _config):
    row = find_vm(client, params.get("vm_name", ""))
    info = snapshot_info(client, row["id"])
    current_name = next((clean(item["name"]) for item in info["snapshots"] if item["ref"] == info["current"]), "")
    return json.dumps(
        {
            "vm_id": row["id"],
            "vm_name": row["name"],
            "current_ref": info["current"],
            "current_name": current_name,
            "count": len(info["snapshots"]),
            "snapshots": snapshot_public_items(info),
        },
        ensure_ascii=False,
    )


def snapshot_tree_text(vm_name, info):
    entries = info["snapshots"]
    if not entries:
        return "虚拟机「%s」当前没有快照。" % vm_name
    lines = ["虚拟机「%s」快照列表（共 %d 个）：" % (vm_name, len(entries))]
    for entry in entries:
        indent = "  " * entry["depth"]
        marker = ""
        if entry["ref"] and entry["ref"] == info["current"]:
            marker = "  ← 当前快照"
        lines.append("%s- %s%s" % (indent, clean(entry["name"]), marker))
        detail_parts = [
            "创建时间: %s" % fmt_time(entry["created"]),
            "快照时电源: %s" % power_label(entry["state"]),
        ]
        if entry["description"]:
            detail_parts.append("描述: %s" % clean(entry["description"]))
        lines.append("%s  %s" % (indent, " · ".join(detail_parts)))
    if info["current"]:
        lines.append("当前快照: %s" % clean(next((e["name"] for e in entries if e["ref"] == info["current"]), info["current"])))
    else:
        lines.append("当前快照: 无")
    return "\n".join(lines)


def find_snapshot(info, name):
    wanted = clean(name)
    if not wanted:
        raise PluginError("请填写快照名称（snapshot_name）")
    matches = [entry for entry in info["snapshots"] if entry["name"] == wanted]
    if not matches:
        matches = [entry for entry in info["snapshots"] if entry["name"].lower() == wanted.lower()]
    if not matches:
        available = "、".join(entry["name"] for entry in info["snapshots"]) or "（无）"
        raise PluginError("未找到名称为「%s」的快照。可用快照：%s" % (wanted, available))
    if len(matches) > 1:
        raise PluginError("存在多个同名快照「%s」，无法唯一确定目标；请先清理同名快照" % wanted)
    return matches[0]


SNAPSHOT_OPERATIONS = ("查看快照", "创建快照", "恢复快照", "删除快照", "全部删除", "编辑快照", "整合快照")


def snapshot_target(info, params):
    ref = clean(params.get("snapshot_ref", ""))
    if ref:
        matches = [entry for entry in info["snapshots"] if entry["ref"] == ref]
        if not matches:
            raise PluginError("所选快照不存在或已被删除，请刷新快照列表后重试")
        return matches[0]
    return find_snapshot(info, params.get("snapshot_name", ""))


def get_snapshots(client, params, _config):
    operation = clean(params.get("operation") or "查看快照")
    confirm = clean(params.get("confirm") or "否")
    if operation not in SNAPSHOT_OPERATIONS:
        raise PluginError("不支持的快照操作：%s" % operation)
    row = find_vm(client, params.get("vm_name", ""))
    vm_id = row["id"]
    vm_name = row["name"]
    if operation == "查看快照":
        info = snapshot_info(client, vm_id)
        return "OpsDeck · ESXi 快照管理\n" + "=" * 32 + "\n" + snapshot_tree_text(vm_name, info)
    if confirm != "是":
        raise PluginError("该操作会创建、恢复、删除、编辑或整合快照，请先将「确认执行」设为「是」再执行")
    snapshot_name = clean(params.get("snapshot_name", ""))
    snapshot_description = clean(params.get("snapshot_description", ""))
    timeout = 180

    if operation == "创建快照":
        if not snapshot_name:
            raise PluginError("创建快照时必须填写快照名称（snapshot_name）")
        info = snapshot_info(client, vm_id)
        if any(entry["name"].lower() == snapshot_name.lower() for entry in info["snapshots"]):
            raise PluginError("虚拟机「%s」已存在名为「%s」的快照，请使用其他名称" % (vm_name, snapshot_name))
        task_id = client.create_snapshot(vm_id, snapshot_name, snapshot_description, timeout)
        fresh = snapshot_info(client, vm_id)
        lines = [
            "OpsDeck · ESXi 快照操作结果",
            "=" * 36,
            "虚拟机: %s" % vm_name,
            "操作: 创建快照",
            "快照名称: %s" % snapshot_name,
            "任务: %s（执行成功）" % task_id,
        ]
        if snapshot_description:
            lines.append("快照描述: %s" % snapshot_description)
        lines.append("")
        lines.append(snapshot_tree_text(vm_name, fresh))
        return "\n".join(lines)

    info = snapshot_info(client, vm_id)

    if operation == "全部删除":
        if not info["snapshots"]:
            raise PluginError("虚拟机「%s」当前没有可删除的快照" % vm_name)
        task_id = client.remove_all_snapshots(vm_id, consolidate=True, timeout=timeout)
        fresh = snapshot_info(client, vm_id)
        return "\n".join(
            [
                "OpsDeck · ESXi 快照操作结果",
                "=" * 36,
                "虚拟机: %s" % vm_name,
                "操作: 全部删除快照",
                "任务: %s（执行成功）" % task_id,
                "状态: 已删除全部 %d 个快照，并请求合并磁盘增量。" % len(info["snapshots"]),
                "当前剩余快照: %d 个" % len(fresh["snapshots"]),
            ]
        )

    if operation == "整合快照":
        task_id = client.consolidate_vm_disks(vm_id, timeout=timeout)
        fresh = snapshot_info(client, vm_id)
        lines = [
            "OpsDeck · ESXi 快照操作结果",
            "=" * 36,
            "虚拟机: %s" % vm_name,
            "操作: 整合快照",
            "任务: %s（执行成功）" % task_id,
            "状态: 已合并可合并的快照磁盘增量文件（ConsolidateVMDisks_Task）。",
            "提示: 整合只处理可合并的 redo 日志；快照树本身不会被删除。",
            "",
            snapshot_tree_text(vm_name, fresh),
        ]
        return "\n".join(lines)

    target = snapshot_target(info, params)

    if operation == "恢复快照":
        task_id = client.revert_snapshot(target["ref"], timeout)
        fresh = snapshot_info(client, vm_id)
        return "\n".join(
            [
                "OpsDeck · ESXi 快照操作结果",
                "=" * 36,
                "虚拟机: %s" % vm_name,
                "操作: 恢复到快照",
                "快照名称: %s" % clean(target["name"]),
                "任务: %s（执行成功）" % task_id,
                "提示: 虚拟机已恢复到该快照时的电源与磁盘状态。",
                "",
                snapshot_tree_text(vm_name, fresh),
            ]
        )

    if operation == "编辑快照":
        new_name = clean(params.get("new_snapshot_name") or "") or clean(target["name"])
        description = clean(params.get("snapshot_description") or "")
        if any(
            entry["name"].lower() == new_name.lower() and entry["ref"] != target["ref"]
            for entry in info["snapshots"]
        ):
            raise PluginError("已存在名为「%s」的快照，请换一个名称" % new_name)
        client.rename_snapshot(target["ref"], new_name, description)
        fresh = snapshot_info(client, vm_id)
        return "\n".join(
            [
                "OpsDeck · ESXi 快照操作结果",
                "=" * 36,
                "虚拟机: %s" % vm_name,
                "操作: 编辑快照",
                "原快照名称: %s" % clean(target["name"]),
                "新快照名称: %s" % new_name,
                "快照描述: %s" % (description or "（空）"),
                "状态: 快照名称 / 描述已更新。",
                "",
                snapshot_tree_text(vm_name, fresh),
            ]
        )

    # 删除快照
    task_id = client.remove_snapshot(target["ref"], remove_children=False, consolidate=True, timeout=timeout)
    lines = [
        "OpsDeck · ESXi 快照操作结果",
        "=" * 36,
        "虚拟机: %s" % vm_name,
        "操作: 删除快照",
        "快照名称: %s" % clean(target["name"]),
        "任务: %s（执行成功）" % task_id,
        "状态: 已删除所选快照并请求合并磁盘增量；其子快照保留。",
    ]
    fresh = snapshot_info(client, vm_id)
    remaining = len(fresh["snapshots"])
    lines.append("虚拟机当前剩余快照: %d 个" % remaining)
    return "\n".join(lines)


# ---------------------------------------------------------------------------- datastores

DATASTORE_FILE_TYPE_LABELS = {
    "FolderFileInfo": "文件夹",
    "IsoImageFileInfo": "ISO 镜像",
    "VmDiskFileInfo": "虚拟磁盘",
    "VmConfigFileInfo": "虚拟机配置",
    "VmLogFileInfo": "日志文件",
    "VmNvramFileInfo": "虚拟 NVRAM",
    "VmTemplateFileInfo": "模板文件",
    "FloppyImageFileInfo": "软盘镜像",
    "FileInfo": "文件",
}


def normalize_datastore_path(value, allow_empty=True, label="数据存储路径"):
    """Normalize a path relative to a datastore root and reject traversal/system paths."""
    raw = str(value if value is not None else "").strip()
    if "\\" in raw or any(ord(ch) < 32 for ch in raw):
        raise PluginError("%s包含非法字符" % label)
    raw = raw.strip("/")
    parts = [part for part in raw.split("/") if part not in ("", ".")]
    if any(part == ".." for part in parts):
        raise PluginError("%s不能包含 .." % label)
    if any(part.startswith(".") for part in parts):
        raise PluginError("%s不能指向以 . 开头的系统隐藏文件或目录" % label)
    if not parts and not allow_empty:
        raise PluginError("请填写%s" % label)
    return "/".join(parts)


def validate_datastore_entry_name(value, label="名称"):
    name = str(value if value is not None else "").strip()
    if not name:
        raise PluginError("请填写%s" % label)
    if name in (".", "..") or name.startswith("."):
        raise PluginError("%s不能以 . 开头" % label)
    if any(ch in name for ch in ("/", "\\", "\\x00", "[", "]")):
        raise PluginError("%s不能包含 / \\ [ ] 或控制字符" % label)
    if any(ord(ch) < 32 for ch in name):
        raise PluginError("%s不能包含控制字符" % label)
    if len(name) > 200:
        raise PluginError("%s最多 200 个字符" % label)
    return name


def datastore_full_path(datastore_name, relative_path=""):
    if relative_path:
        return "[%s] %s" % (datastore_name, relative_path)
    return "[%s]" % datastore_name


def get_datastore_browse(client, params, _config):
    _ref, datastore_name = find_datastore(client, params.get("datastore", ""))
    path = normalize_datastore_path(params.get("path", ""), allow_empty=True, label="文件夹路径")
    try:
        raw_entries = client.datastore_search(datastore_name, path)
    except EsxiError as exc:
        message = str(exc)
        if "was not found" in message or "FileNotFound" in message:
            raise PluginError("数据存储文件夹不存在：[%s] %s" % (datastore_name, path or "/"))
        raise
    entries = []
    for item in raw_entries:
        name = str(item.get("name") or "")
        if not name or name in (".", "..") or name.startswith("."):
            # VMFS metadata folders such as .sdd.sf are system files and are hidden from management.
            continue
        kind = "folder" if item.get("kind") == "folder" else "file"
        raw_type = str(item.get("xsi_type") or "")
        size = None if kind == "folder" else item.get("size")
        if kind != "folder" and size is None:
            size = 0
        entries.append(
            {
                "name": name,
                "path": (path + "/" + name) if path else name,
                "kind": kind,
                "type": raw_type or ("FolderFileInfo" if kind == "folder" else "FileInfo"),
                "type_label": DATASTORE_FILE_TYPE_LABELS.get(raw_type, "文件夹" if kind == "folder" else "文件"),
                "size": size,
                "modified": str(item.get("modified") or ""),
            }
        )
    entries.sort(key=lambda item: (0 if item["kind"] == "folder" else 1, item["name"].lower()))
    return json.dumps(
        {
            "datastore": datastore_name,
            "path": path,
            "entries": entries,
        },
        ensure_ascii=False,
    )


def get_datastore_mkdir(client, params, _config):
    require_confirm(params, "创建文件夹前请先将「确认执行」设为「是」再执行")
    _ref, datastore_name = find_datastore(client, params.get("datastore", ""))
    parent = normalize_datastore_path(params.get("path", ""), allow_empty=True, label="父文件夹路径")
    name = validate_datastore_entry_name(params.get("name", ""), "文件夹名称")
    target = (parent + "/" + name) if parent else name
    client.datastore_make_directory(datastore_full_path(datastore_name, target))
    return "已创建文件夹：[%s] %s" % (datastore_name, target)


def get_datastore_delete(client, params, _config):
    require_confirm(params, "删除数据存储文件会永久删除数据，请先将「确认执行」设为「是」再执行")
    _ref, datastore_name = find_datastore(client, params.get("datastore", ""))
    path = normalize_datastore_path(params.get("path", ""), allow_empty=False, label="要删除的文件路径")
    client.datastore_delete(datastore_full_path(datastore_name, path))
    return "已删除：[%s] %s" % (datastore_name, path)


def get_datastore_move(client, params, _config):
    require_confirm(params, "移动或重命名文件前请先将「确认执行」设为「是」再执行")
    _src_ref, source_datastore = find_datastore(client, params.get("source_datastore", "") or params.get("datastore", ""))
    source_path = normalize_datastore_path(params.get("source_path", ""), allow_empty=False, label="源文件路径")
    _dst_ref, dest_datastore = find_datastore(client, params.get("dest_datastore", "") or source_datastore)
    dest_parent = normalize_datastore_path(params.get("dest_path", ""), allow_empty=True, label="目标文件夹路径")
    new_name = validate_datastore_entry_name(params.get("new_name", ""), "新名称")
    dest_path = (dest_parent + "/" + new_name) if dest_parent else new_name
    if source_datastore == dest_datastore and source_path == dest_path:
        raise PluginError("源路径与目标路径相同，无需移动或重命名")
    force = clean(params.get("force", "false")).lower() == "true"
    client.datastore_move(
        datastore_full_path(source_datastore, source_path),
        datastore_full_path(dest_datastore, dest_path),
        force=force,
    )
    return "已移动：[%s] %s → [%s] %s" % (source_datastore, source_path, dest_datastore, dest_path)


def get_datastore_overview(client, params, _config):
    refs = client.datastore_ids()
    if not refs:
        if clean(params.get("format", "")).lower() == "json":
            return json.dumps(
                {
                    "datastores": [],
                    "summary": {"count": 0, "capacity": 0, "used": 0, "free": 0, "percent": "-", "used_percent": None},
                },
                ensure_ascii=False,
            )
        return "当前 ESXi 主机没有数据存储。"
    groups = {}
    for typ, ref in refs:
        groups.setdefault(typ, []).append(ref)
    records = []
    for typ, ids in groups.items():
        props = client.retrieve(
            typ,
            ids,
            [
                "name",
                "summary.type",
                "summary.capacity",
                "summary.freeSpace",
                "summary.accessible",
                "summary.url",
            ],
        )
        for ds_id in ids:
            values = props.get(ds_id, {})

            def val(path):
                element = values.get(path)
                return (element.text or "").strip() if element is not None else ""

            try:
                capacity = int(float(val("summary.capacity")))
            except (TypeError, ValueError):
                capacity = 0
            try:
                free = int(float(val("summary.freeSpace")))
            except (TypeError, ValueError):
                free = 0
            used = max(0, capacity - free)
            percent = ("%.1f%%" % (used * 100.0 / capacity)) if capacity > 0 else "-"
            used_percent = round(used * 100.0 / capacity, 1) if capacity > 0 else None
            records.append(
                {
                    "name": clean(val("name") or ds_id),
                    "type": clean(val("summary.type") or "-"),
                    "accessible": val("summary.accessible") == "true",
                    "capacity": capacity,
                    "free": free,
                    "used": used,
                    "percent": percent,
                    "used_percent": used_percent,
                    "url": clean(val("summary.url") or "-"),
                }
            )
    records.sort(key=lambda item: item["name"].lower())
    total_capacity = sum(item["capacity"] for item in records)
    total_free = sum(item["free"] for item in records)
    total_used = sum(item["used"] for item in records)
    total_used_percent = round(total_used * 100.0 / total_capacity, 1) if total_capacity > 0 else None
    total_pct = ("%.1f%%" % total_used_percent) if total_used_percent is not None else "-"
    if clean(params.get("format", "")).lower() == "json":
        return json.dumps(
            {
                "datastores": records,
                "summary": {
                    "count": len(records),
                    "capacity": total_capacity,
                    "used": total_used,
                    "free": total_free,
                    "percent": total_pct,
                    "used_percent": total_used_percent,
                },
            },
            ensure_ascii=False,
        )
    rows = [
        [
            item["name"],
            item["type"],
            "可访问" if item["accessible"] else "不可访问",
            fmt_bytes(item["capacity"]),
            fmt_bytes(item["used"]),
            fmt_bytes(item["free"]),
            item["percent"],
        ]
        for item in records
    ]
    lines = ["OpsDeck · ESXi 数据存储", "=" * 36]
    lines.append(render_table(["名称", "类型", "状态", "容量", "已用", "可用", "使用率"], rows))
    lines.append("")
    lines.append(
        "合计: %d 个数据存储 · 总容量 %s · 已用 %s · 可用 %s（使用率 %s）"
        % (len(records), fmt_bytes(total_capacity), fmt_bytes(total_used), fmt_bytes(total_free), total_pct)
    )
    return "\n".join(lines)


def get_datastores(client, params, _config):
    operation = clean(params.get("operation", "")).lower() or "overview"
    if operation in ("overview", "概览"):
        return get_datastore_overview(client, params, _config)
    if operation in ("browse", "浏览"):
        return get_datastore_browse(client, params, _config)
    if operation in ("mkdir", "新建文件夹"):
        return get_datastore_mkdir(client, params, _config)
    if operation in ("move", "移动", "重命名"):
        return get_datastore_move(client, params, _config)
    if operation in ("delete", "删除"):
        return get_datastore_delete(client, params, _config)
    raise PluginError("未知的数据存储操作：%s" % operation)


ACTIONS = {
    "host_list": get_host_list,
    "host_add": get_host_add,
    "host_edit": get_host_edit,
    "host_delete": get_host_delete,
    "overview": get_overview,
    "guest_os_list": get_guest_os_list,
    "list_vms": get_vms,
    "vm_inventory": get_vm_inventory,
    "vm_detail": get_vm_detail,
    "vm_power": get_vm_power,
    "create_vm": get_create_vm,
    "clone_vm": get_clone_vm,
    "vm_console_ticket": get_vm_console_ticket,
    "reconfigure_vm": get_reconfigure_vm,
    "register_vm": get_register_vm,
    "unregister_vm": get_unregister_vm,
    "delete_vm": get_delete_vm,
    "snapshot_data": get_snapshot_data,
    "snapshots": get_snapshots,
    "datastores": get_datastores,
}


def main():
    if len(sys.argv) != 2 or sys.argv[1] not in ACTIONS:
        print("错误：用法 esxi_manager.py <host_list|host_add|host_edit|host_delete|overview|list_vms|vm_inventory|vm_detail|vm_power|vm_console_ticket|snapshot_data|snapshots|datastores|guest_os_list|create_vm|clone_vm|reconfigure_vm|register_vm|unregister_vm|delete_vm>", file=sys.stderr)
        return 2
    action = sys.argv[1]
    try:
        if action == "host_list":
            output = get_host_list()
        elif action in ("host_add", "host_edit", "host_delete"):
            output = ACTIONS[action](load_params())
        else:
            params = load_params()
            config = load_config(target_host=params.get("target_host") or "")
            with EsxiClient(config) as client:
                output = ACTIONS[action](client, params, config)
    except (ConfigError, EsxiError, PluginError) as exc:
        print("错误：%s" % exc, file=sys.stderr)
        return 1
    except Exception as exc:  # Keep unexpected failures out of stack traces that might contain secrets.
        print("插件运行异常：%s: %s" % (type(exc).__name__, str(exc)[:300]), file=sys.stderr)
        return 1
    print(output)
    return 0


if __name__ == "__main__":
    sys.exit(main())
