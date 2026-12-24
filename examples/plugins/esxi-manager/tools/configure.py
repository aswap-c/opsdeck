#!/usr/bin/env python3
"""Create or update the protected local configuration for the ESXi manager plugin.

Supports one host (legacy single-host JSON) or multiple named ESXi hosts under
a ``hosts`` array with a ``default_host`` selector. Passwords never print.
"""

import argparse
import getpass
import json
import os
import re
import sys
from pathlib import Path

HOST_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$")


def default_config_path():
    override = os.environ.get("OPS_ESXI_MANAGER_CONFIG", "").strip()
    if override:
        return Path(override).expanduser()
    plugin_dir = os.environ.get("PLUGIN_DIR", "").strip()
    if plugin_dir:
        return Path(plugin_dir).resolve().parent.parent / "plugin-config" / "esxi-manager.json"
    return Path.cwd() / "data" / "plugin-config" / "esxi-manager.json"


def load_document(path):
    if not path.exists():
        return {}
    try:
        document = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        print("错误：配置文件无法读取或不是有效 JSON：%s（%s）" % (path, exc), file=sys.stderr)
        raise SystemExit(1)
    if not isinstance(document, dict):
        print("错误：配置文件必须是 JSON 对象：%s" % path, file=sys.stderr)
        raise SystemExit(1)
    return document


def document_to_hosts(document):
    """Return (host entries, default id, was_multi)."""
    if "hosts" in document:
        entries = document.get("hosts")
        if not isinstance(entries, list) or not entries:
            print("错误：配置中的 hosts 必须是非空数组", file=sys.stderr)
            raise SystemExit(1)
        hosts = []
        seen = set()
        for index, entry in enumerate(entries):
            if not isinstance(entry, dict):
                print("错误：hosts[%d] 必须是 JSON 对象" % index, file=sys.stderr)
                raise SystemExit(1)
            copied = dict(entry)
            host_id = str(copied.get("id", "")).strip()
            if not HOST_ID_RE.match(host_id):
                print("错误：hosts[%d] 缺少合法 id（仅允许字母、数字、_ . -，最长 32 字符）" % index, file=sys.stderr)
                raise SystemExit(1)
            if host_id in seen:
                print("错误：hosts 中存在重复的主机标识：%s" % host_id, file=sys.stderr)
                raise SystemExit(1)
            copied["id"] = host_id
            seen.add(host_id)
            hosts.append(copied)
        default_id = str(document.get("default_host", "")).strip() or hosts[0]["id"]
        if default_id not in seen:
            print("错误：default_host「%s」未在 hosts 中定义" % default_id, file=sys.stderr)
            raise SystemExit(1)
        return hosts, default_id, True
    if document.get("host"):
        legacy = {k: v for k, v in document.items() if k not in ("id", "hosts", "default_host")}
        legacy["id"] = "default"
        legacy.setdefault("name", str(document.get("name") or "默认主机"))
        return [legacy], "default", False
    return [], "", False


def save_document(path, document):
    try:
        path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        temp = path.with_name(".%s.tmp-%d" % (path.name, os.getpid()))
        fd = os.open(str(temp), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        try:
            with os.fdopen(fd, "w", encoding="utf-8") as handle:
                json.dump(document, handle, ensure_ascii=False, indent=2)
                handle.write("\n")
        finally:
            try:
                os.chmod(str(temp), 0o600)
            except OSError:
                pass
        os.replace(str(temp), str(path))
        os.chmod(str(path), 0o600)
    except OSError as exc:
        print("错误：无法写入配置文件：%s" % exc, file=sys.stderr)
        raise SystemExit(1)


def host_address(entry):
    scheme = str(entry.get("scheme") or "https").strip().lower()
    host = str(entry.get("host") or "").strip()
    port = entry.get("port") or 443
    api_path = str(entry.get("path") or "/sdk").strip()
    return "%s://%s:%s%s" % (scheme, host, port, api_path)


def main():
    parser = argparse.ArgumentParser(description="配置 OpsDeck ESXi 管理插件（支持多台主机；密码不会回显或写入命令历史）")
    parser.add_argument("--config", default=None, help="配置文件路径；默认 data/plugin-config/esxi-manager.json")
    parser.add_argument("--host-id", default=None, help="主机标识（如 esxi-1）；新增多台或修改多主机配置时必填")
    parser.add_argument("--name", default=None, help="主机显示名称，例如 机房A-ESXi-1")
    parser.add_argument("--host", default=None, help="ESXi 主机名或 IP，例如 192.0.2.10")
    parser.add_argument("--port", type=int, default=None, help="HTTPS 端口，默认 443")
    parser.add_argument("--api-path", default=None, help="SOAP API 路径，默认 /sdk")
    parser.add_argument("--username", default=None, help="ESXi 登录用户名，例如 root")
    parser.add_argument("--password-stdin", action="store_true", help="从标准输入读取一行密码，适合自动化")
    parser.add_argument("--verify-tls", action="store_true", help="启用 TLS 证书校验（默认接受 ESXi 自签名证书）")
    parser.add_argument("--list", action="store_true", help="列出已配置主机（不显示密码）")
    parser.add_argument("--remove", metavar="HOST_ID", default=None, help="删除指定主机（至少保留一台）")
    parser.add_argument("--default", metavar="HOST_ID", default=None, help="将指定主机设为默认主机")
    args = parser.parse_args()

    path = Path(args.config).expanduser() if args.config else default_config_path()
    original = load_document(path)
    hosts, default_id, was_multi = document_to_hosts(original)

    if args.list:
        if not hosts:
            print("尚未配置任何 ESXi 主机：%s" % path)
            return 0
        for item in hosts:
            marker = "*" if item["id"] == default_id else " "
            name = str(item.get("name") or item["id"])
            print("%s %-16s %-18s %-36s 用户: %s" % (marker, item["id"], name, host_address(item), item.get("username") or "-"))
        return 0

    if args.remove is not None:
        target = args.remove.strip()
        if target not in [item["id"] for item in hosts]:
            print("错误：未找到主机标识「%s」" % target, file=sys.stderr)
            return 1
        if len(hosts) <= 1:
            print("错误：至少保留一台 ESXi 主机；如不再使用插件请直接删除配置文件", file=sys.stderr)
            return 1
        hosts = [item for item in hosts if item["id"] != target]
        if default_id == target:
            default_id = hosts[0]["id"]
        save_document(path, {"hosts": hosts, "default_host": default_id})
        print("已删除主机 %s；当前默认主机：%s；配置已保存：%s（权限 600）" % (target, default_id, path))
        return 0

    if args.default is not None:
        target = args.default.strip()
        if target not in [item["id"] for item in hosts]:
            print("错误：未找到主机标识「%s」" % target, file=sys.stderr)
            return 1
        save_document(path, {"hosts": hosts, "default_host": target})
        print("默认主机已设为：%s；配置已保存：%s（权限 600）" % (target, path))
        return 0

    if was_multi and not args.host_id:
        print("错误：当前已是多主机配置，请使用 --host-id 指定要新增或修改的主机，或使用 --list 查看", file=sys.stderr)
        return 1

    final_multi = was_multi or bool(args.host_id and args.host_id.strip() != "default")
    if final_multi:
        target_id = (args.host_id or "").strip()
        if not HOST_ID_RE.match(target_id):
            print("错误：多主机配置必须提供合法 --host-id（仅允许字母、数字、_ . -，最长 32 字符，例如 esxi-1）", file=sys.stderr)
            return 1
    else:
        target_id = "default"

    existing = next((item for item in hosts if item["id"] == target_id), None)
    if existing is None:
        existing = {}

    host = args.host if args.host is not None else (existing.get("host") or input("ESXi 主机/IP: ").strip())
    port = args.port if args.port is not None else int(existing.get("port") or 443)
    api_path = args.api_path if args.api_path is not None else (existing.get("path") or "/sdk")
    username = args.username if args.username is not None else (existing.get("username") or input("ESXi 用户名: ").strip())
    name = args.name if args.name is not None else (existing.get("name") or ("默认主机" if target_id == "default" else target_id))

    if args.password_stdin:
        password = sys.stdin.readline().rstrip("\r\n")
    else:
        password = getpass.getpass("ESXi 密码（%s，输入不回显）: " % target_id)

    if not host or not username or not password:
        print("错误：主机、用户名、密码均不能为空", file=sys.stderr)
        return 1
    if "://" in host or "/" in host or any(ch.isspace() for ch in host):
        print("错误：--host 请填写纯主机名或 IP，不要带 https:// 或路径", file=sys.stderr)
        return 1
    if port < 1 or port > 65535:
        print("错误：--port 必须在 1-65535 之间", file=sys.stderr)
        return 1
    api_path = api_path.strip() or "/sdk"
    if not api_path.startswith("/"):
        print("错误：--api-path 必须以 / 开头，例如 /sdk", file=sys.stderr)
        return 1

    if args.verify_tls:
        insecure = False
    else:
        insecure = bool(existing.get("insecure_tls", True))

    entry = {
        "scheme": "https",
        "host": host.strip(),
        "port": port,
        "path": api_path,
        "username": username.strip(),
        # 密码保存在权限 600 的本地配置文件中；多主机按 OPS_ESXI_MANAGER_PASSWORD_<HOST_ID> 覆盖
        "password": password,
        "insecure_tls": insecure,
        "timeout_seconds": float(existing.get("timeout_seconds") or 20),
    }
    display_name = str(name).strip() or target_id

    if final_multi:
        entry = {"id": target_id, "name": display_name, **entry}
        replaced = False
        for index, item in enumerate(hosts):
            if item["id"] == target_id:
                hosts[index] = entry
                replaced = True
                break
        if not replaced:
            hosts.append(entry)
        if not default_id or default_id not in [item["id"] for item in hosts]:
            default_id = hosts[0]["id"]
        save_document(path, {"hosts": hosts, "default_host": default_id})
        count = len(hosts)
    else:
        legacy = dict(entry)
        if display_name != "默认主机":
            legacy["name"] = display_name
        save_document(path, legacy)
        count = 1
    print("配置已保存：%s（主机 id=%s，共 %d 台，默认主机：%s，权限 600）" % (path, target_id, count, default_id or target_id))
    return 0


if __name__ == "__main__":
    sys.exit(main())
