"""Minimal VMware ESXi vSphere SOAP client using only the Python standard library."""

import base64
import binascii
import http.client
import json
import os
import re
import ssl
import subprocess
import time
import xml.etree.ElementTree as ET
from pathlib import Path
from xml.sax.saxutils import escape as xml_escape


class EsxiError(Exception):
    """ESXi communication or API error."""


class ConfigError(Exception):
    """Plugin configuration error."""


def _local(tag):
    return tag.split("}", 1)[-1] if isinstance(tag, str) else ""


def _children(element, name=None):
    if element is None:
        return []
    if name is None:
        return list(element)
    return [child for child in element if _local(child.tag) == name]


def _first(element, name):
    for child in element:
        if _local(child.tag) == name:
            return child
    return None


def _text(element, name, default=""):
    child = _first(element, name)
    if child is None or child.text is None:
        return default
    return child.text


def _scalar(value):
    if value is None:
        return ""
    return (value.text or "").strip()


def _mors(value):
    """Extract [(type, id)] from a val wrapping ArrayOfManagedObjectReference."""
    result = []
    if value is None:
        return result
    if _local(value.tag) == "ManagedObjectReference":
        return [(value.attrib.get("type", ""), (value.text or "").strip())]
    for child in list(value):
        if _local(child.tag) == "ManagedObjectReference":
            result.append((child.attrib.get("type", ""), (child.text or "").strip()))
    if not result and value.attrib.get("type") and (value.text or "").strip():
        # Single ManagedObjectReference properties are encoded directly on <val type="..." xsi:type="ManagedObjectReference">.
        result.append((value.attrib.get("type", ""), value.text.strip()))
    return result


def _fault_text(fault):
    fault_string = _text(fault, "faultstring").strip()
    if fault_string:
        message = re.sub(r"\s+", " ", fault_string)[:800]
        if "Current license or ESXi version prohibits execution of the requested operation" in message:
            return (
                "当前 ESXi 许可证或版本禁止执行该操作（LicenseRestricted）。"
                "vSphere Hypervisor 免费许可通常只允许只读 vSphere API；"
                "通过 API 创建、克隆、注册、删除或修改虚拟机需要 vSphere Essentials / Standard 等付费许可或有效评估许可。"
            )
        return message
    detail = _first(fault, "detail")
    if detail is not None:
        pieces = []
        first = next(iter(detail), None)
        if first is not None:
            name = first.attrib.get("{http://www.w3.org/2001/XMLSchema-instance}type", "") or _local(first.tag)
            pieces.append(name)
            for el in first.iter():
                if el is first:
                    continue
                value = (el.text or "").strip()
                if value:
                    pieces.append(value[:200])
        if pieces:
            return re.sub(r"\s+", " ", " / ".join(pieces))[:800]
    return "ESXi 返回未知 SOAP 错误"


def default_config_path():
    override = os.environ.get("OPS_ESXI_MANAGER_CONFIG", "").strip()
    if override:
        return Path(override).expanduser()
    plugin_dir = os.environ.get("PLUGIN_DIR", "").strip()
    if plugin_dir:
        return Path(plugin_dir).resolve().parent.parent / "plugin-config" / "esxi-manager.json"
    return Path.cwd() / "data" / "plugin-config" / "esxi-manager.json"


HOST_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$")


def _read_config_file(path=None):
    cfg_path = Path(path).expanduser() if path else default_config_path()
    if not cfg_path.is_file():
        raise ConfigError("未找到 ESXi 插件配置文件：%s（请先运行 configure.py 生成配置）" % cfg_path)
    if os.name == "posix":
        mode = cfg_path.stat().st_mode & 0o777
        if mode & 0o077:
            raise ConfigError("ESXi 配置文件权限过于宽松（%o），请执行 chmod 600 %s" % (mode, cfg_path))
    try:
        document = json.loads(cfg_path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        raise ConfigError("ESXi 插件配置文件无法读取或不是有效 JSON：%s" % cfg_path)
    if not isinstance(document, dict):
        raise ConfigError("ESXi 插件配置必须是 JSON 对象")
    return document


def _host_env_password(host_id, legacy=False):
    if legacy:
        return os.environ.get("OPS_ESXI_MANAGER_PASSWORD")
    key = "OPS_ESXI_MANAGER_PASSWORD_" + re.sub(r"[^A-Za-z0-9]", "_", host_id).upper()
    return os.environ.get(key)


def _validate_host_entry(entry, host_id, legacy=False, use_env=True):
    if not isinstance(entry, dict):
        raise ConfigError("ESXi 主机「%s」的配置必须是 JSON 对象" % host_id)
    prefix = "ESXi 主机「%s」" % host_id
    scheme = str(entry.get("scheme", "https")).strip().lower()
    if scheme != "https":
        raise ConfigError("%s仅允许通过 HTTPS 连接（scheme 必须为 https）" % prefix)
    host = str(entry.get("host", "")).strip()
    if not host or "/" in host or "://" in host or any(ch.isspace() for ch in host):
        raise ConfigError("%s的 host 必须是纯主机名或 IP 地址，例如 192.0.2.10" % prefix)
    try:
        port = int(entry.get("port", 443))
    except (TypeError, ValueError):
        raise ConfigError("%s的 port 必须是 1-65535 的整数" % prefix)
    if port < 1 or port > 65535:
        raise ConfigError("%s的 port 必须是 1-65535 的整数" % prefix)
    api_path = str(entry.get("path", "/sdk")).strip() or "/sdk"
    if not api_path.startswith("/"):
        raise ConfigError("%s的 path 必须以 / 开头，例如 /sdk" % prefix)
    username = str(entry.get("username", "")).strip()
    password = _host_env_password(host_id, legacy=legacy) if use_env else None
    if password is None:
        password = str(entry.get("password", ""))
    if not username or not password:
        raise ConfigError("%s缺少用户名或密码" % prefix)
    try:
        timeout = float(entry.get("timeout_seconds", 20))
    except (TypeError, ValueError):
        raise ConfigError("%s的 timeout_seconds 必须是数字" % prefix)
    if timeout <= 0 or timeout > 120:
        raise ConfigError("%s的 timeout_seconds 必须在 (0, 120] 范围内" % prefix)
    name = str(entry.get("name", "")).strip() or ("默认主机" if legacy else host_id)
    return {
        "id": host_id,
        "name": name,
        "scheme": scheme,
        "host": host,
        "port": port,
        "path": api_path,
        "username": username,
        "password": password,
        "insecure_tls": bool(entry.get("insecure_tls", True)),
        "timeout_seconds": timeout,
    }


def configured_hosts(path=None):
    """Return (validated host configs, default host id) without exposing secrets to callers."""
    document = _read_config_file(path)
    if "hosts" in document:
        entries = document.get("hosts")
        if not isinstance(entries, list) or not entries:
            raise ConfigError("ESXi 插件配置中的 hosts 必须是非空数组")
        hosts = []
        seen = set()
        for index, entry in enumerate(entries):
            if not isinstance(entry, dict):
                raise ConfigError("ESXi 插件配置 hosts[%d] 必须是 JSON 对象" % index)
            host_id = str(entry.get("id", "")).strip()
            if not HOST_ID_RE.match(host_id):
                raise ConfigError(
                    "ESXi 插件配置 hosts[%d] 缺少合法 id（仅允许字母、数字、_ . -，最长 32 字符，例如 esxi-1）" % index
                )
            if host_id in seen:
                raise ConfigError("ESXi 插件配置中存在重复的主机标识：%s" % host_id)
            seen.add(host_id)
            hosts.append(_validate_host_entry(entry, host_id, legacy=False))
        default_id = str(document.get("default_host", "")).strip() or hosts[0]["id"]
        if default_id not in seen:
            raise ConfigError("ESXi 插件配置 default_host「%s」未在 hosts 中定义" % default_id)
        for item in hosts:
            item["default"] = item["id"] == default_id
        return hosts, default_id
    legacy = _validate_host_entry(document, "default", legacy=True)
    legacy["default"] = True
    return [legacy], "default"


def load_config(path=None, target_host=None):
    """Load a host's protected config; target_host selects an entry from a multi-host config."""
    hosts, default_id = configured_hosts(path)
    selected_id = str(target_host or "").strip() or default_id
    for item in hosts:
        if item["id"] == selected_id:
            result = dict(item)
            result.pop("default", None)
            return result
    choices = "、".join(item["id"] for item in hosts)
    raise ConfigError("未找到目标 ESXi 主机「%s」（已配置：%s）" % (selected_id, choices))


def list_config_hosts(path=None):
    """Return sanitized metadata for all configured hosts (never includes passwords)."""
    hosts, default_id = configured_hosts(path)
    return [
        {
            "id": item["id"],
            "name": item["name"],
            "scheme": item["scheme"],
            "address": item["host"],
            "port": item["port"],
            "path": item["path"],
            "username": item["username"],
            "insecure_tls": item["insecure_tls"],
            "default": item["id"] == default_id,
        }
        for item in hosts
    ]


def _write_private_document(path, document):
    path = Path(path)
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
        raise ConfigError("无法写入 ESXi 配置文件：%s" % exc)


def add_configured_host(entry, path=None):
    """Append a validated host to the protected config; never returns the password."""
    cfg_path = Path(path).expanduser() if path else default_config_path()
    if cfg_path.exists():
        configured_hosts(cfg_path)  # validate existing config and file permissions first
        document = _read_config_file(cfg_path)
    else:
        document = {}
    if "hosts" in document:
        raw_hosts = document.get("hosts")
        hosts = []
        for item in raw_hosts:
            copied = dict(item)
            copied["id"] = str(copied.get("id", "")).strip()
            hosts.append(copied)
        default_id = str(document.get("default_host", "")).strip() or hosts[0]["id"]
    elif document.get("host"):
        legacy = dict(document)
        legacy_id = "default"
        legacy["id"] = legacy_id
        legacy.setdefault("name", str(document.get("name") or "默认主机"))
        hosts = [legacy]
        default_id = legacy_id
    else:
        hosts = []
        default_id = ""
    existing_ids = [item["id"] for item in hosts]
    host_id = str(entry.get("id", "")).strip()
    if not HOST_ID_RE.match(host_id):
        raise ConfigError("主机标识仅允许字母、数字、_ . -，最长 32 字符，例如 esxi-2")
    if host_id in existing_ids:
        raise ConfigError("主机标识「%s」已存在，请更换标识（修改已有主机请使用 configure.py）" % host_id)
    validated = _validate_host_entry(entry, host_id, legacy=False, use_env=False)
    hosts.append(validated)
    if not default_id or default_id not in existing_ids + [host_id]:
        default_id = host_id
    _write_private_document(cfg_path, {"hosts": hosts, "default_host": default_id})
    result = dict(validated)
    result.pop("password", None)
    return result


def _mutable_host_document(path=None):
    """Return a validated, editable host document with legacy config normalized."""
    cfg_path = Path(path).expanduser() if path else default_config_path()
    configured_hosts(cfg_path)  # validate permissions and all currently configured hosts
    document = _read_config_file(cfg_path)
    if "hosts" in document:
        hosts = []
        for item in document["hosts"]:
            copied = dict(item)
            copied["id"] = str(copied.get("id", "")).strip()
            hosts.append(copied)
        default_id = str(document.get("default_host", "")).strip() or hosts[0]["id"]
        return cfg_path, hosts, default_id
    legacy = dict(document)
    legacy["id"] = "default"
    legacy.setdefault("name", str(document.get("name") or "默认主机"))
    return cfg_path, [legacy], "default"


def update_configured_host(host_id, updates, path=None):
    """Update an existing host without returning its password.

    Only known fields in *updates* are replaced. The stored password is
    preserved when the caller omits it (for example when only the address or
    display name changes).
    """
    host_id = str(host_id or "").strip()
    if not HOST_ID_RE.match(host_id):
        raise ConfigError("主机标识仅允许字母、数字、_ . -，最长 32 字符，例如 esxi-2")
    cfg_path, hosts, default_id = _mutable_host_document(path)
    index = next((i for i, item in enumerate(hosts) if item.get("id") == host_id), None)
    if index is None:
        raise ConfigError("未找到要编辑的 ESXi 主机「%s」" % host_id)
    merged = dict(hosts[index])
    updated = dict(updates or {})
    updated.pop("id", None)
    for key in ("name", "scheme", "host", "port", "path", "username", "insecure_tls", "password", "timeout_seconds"):
        if key in updated:
            merged[key] = updated[key]
    merged["id"] = host_id
    validated = _validate_host_entry(merged, host_id, legacy=False, use_env=False)
    hosts[index] = validated
    _write_private_document(cfg_path, {"hosts": hosts, "default_host": default_id})
    result = dict(validated)
    result.pop("password", None)
    return result


def set_default_configured_host(host_id, path=None):
    """Mark an existing ESXi host as the default host."""
    host_id = str(host_id or "").strip()
    cfg_path, hosts, default_id = _mutable_host_document(path)
    if not any(item.get("id") == host_id for item in hosts):
        raise ConfigError("未找到要设为默认的 ESXi 主机「%s」" % host_id)
    if default_id != host_id:
        _write_private_document(cfg_path, {"hosts": hosts, "default_host": host_id})
    return host_id


def remove_configured_host(host_id, path=None):
    """Remove a configured host, keeping at least one host in the config."""
    host_id = str(host_id or "").strip()
    cfg_path, hosts, default_id = _mutable_host_document(path)
    index = next((i for i, item in enumerate(hosts) if item.get("id") == host_id), None)
    if index is None:
        raise ConfigError("未找到要删除的 ESXi 主机「%s」" % host_id)
    if len(hosts) <= 1:
        raise ConfigError("至少保留一台 ESXi 主机，无法删除最后一台主机")
    removed = hosts.pop(index)
    if default_id == host_id:
        default_id = hosts[0]["id"]
    _write_private_document(cfg_path, {"hosts": hosts, "default_host": default_id})
    result = dict(removed)
    result.pop("password", None)
    return result, default_id


def _host_key_path(path=None):
    cfg_path = Path(path).expanduser() if path else default_config_path()
    return cfg_path.with_name(cfg_path.name + ".hostkey.pem")


def _check_private_key_mode(key_path):
    if os.name == "posix":
        mode = key_path.stat().st_mode & 0o777
        if mode & 0o077:
            raise ConfigError("ESXi 主机密钥文件权限过于宽松（%o），请执行 chmod 600 %s" % (mode, key_path))


def ensure_host_key(path=None):
    """Create (once) the local RSA private key used to decrypt passwords sent by the UI."""
    key_path = _host_key_path(path)
    if key_path.is_file():
        _check_private_key_mode(key_path)
        return key_path
    lock_path = key_path.with_name(key_path.name + ".lock")
    try:
        key_path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    except OSError as exc:
        raise ConfigError("无法创建 ESXi 主机密钥目录：%s" % exc)
    acquired = False
    deadline = time.time() + 10
    while time.time() < deadline:
        try:
            fd = os.open(str(lock_path), os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            os.close(fd)
            acquired = True
            break
        except FileExistsError:
            if key_path.is_file():
                _check_private_key_mode(key_path)
                return key_path
            time.sleep(0.05)
        except OSError as exc:
            raise ConfigError("无法创建 ESXi 主机密钥锁文件：%s" % exc)
    if not acquired:
        if key_path.is_file():
            _check_private_key_mode(key_path)
            return key_path
        raise ConfigError("生成 ESXi 主机密钥超时，请稍后重试")
    temp = key_path.with_name(".%s.tmp-%d" % (key_path.name, os.getpid()))
    try:
        if key_path.is_file():
            _check_private_key_mode(key_path)
            return key_path
        _run_openssl(["genpkey", "-algorithm", "RSA", "-pkeyopt", "rsa_keygen_bits:2048", "-out", str(temp)], timeout=30)
        try:
            os.chmod(str(temp), 0o600)
            os.replace(str(temp), str(key_path))
            os.chmod(str(key_path), 0o600)
        except OSError as exc:
            raise ConfigError("无法保存 ESXi 主机密钥：%s" % exc)
        return key_path
    finally:
        try:
            if temp.exists():
                temp.unlink()
        except OSError:
            pass
        try:
            lock_path.unlink()
        except OSError:
            pass


def _run_openssl(arguments, input_data=None, timeout=20):
    try:
        proc = subprocess.run(
            ["openssl"] + list(arguments),
            input=input_data,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=timeout,
            check=False,
        )
    except FileNotFoundError:
        raise ConfigError("服务器未安装 openssl，无法使用页面添加主机或加密密码")
    except (OSError, subprocess.TimeoutExpired):
        raise ConfigError("调用 openssl 处理 ESXi 主机密钥失败")
    if proc.returncode != 0:
        raise ConfigError("调用 openssl 处理 ESXi 主机密钥失败（退出码 %d）" % proc.returncode)
    return proc.stdout


def host_public_key_der(path=None):
    """Return the RSA SPKI public key as Base64 (DER) for browser-side password encryption."""
    key_path = ensure_host_key(path)
    der = _run_openssl(["pkey", "-in", str(key_path), "-pubout", "-outform", "DER"], timeout=10)
    return base64.b64encode(der).decode("ascii")


def decrypt_host_password(ciphertext_b64, path=None):
    """Decrypt an RSA-OAEP-SHA256 password envelope produced by the plugin UI."""
    key_path = ensure_host_key(path)
    try:
        cipher = base64.b64decode(str(ciphertext_b64 or "").strip(), validate=True)
    except (ValueError, binascii.Error):
        raise ConfigError("密码密文不是有效的 Base64，请刷新页面后重试")
    if len(cipher) != 256:
        raise ConfigError("密码密文长度无效，请刷新页面后重试")
    try:
        proc = subprocess.run(
            [
                "openssl", "pkeyutl", "-decrypt", "-inkey", str(key_path),
                "-pkeyopt", "rsa_padding_mode:oaep",
                "-pkeyopt", "rsa_oaep_md:sha256",
                "-pkeyopt", "rsa_mgf1_md:sha256",
            ],
            input=cipher,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=10,
            check=False,
        )
    except FileNotFoundError:
        raise ConfigError("服务器未安装 openssl，无法解密主机密码")
    except (OSError, subprocess.TimeoutExpired):
        raise ConfigError("解密主机密码失败，请刷新页面后重试")
    if proc.returncode != 0:
        raise ConfigError("解密主机密码失败，请刷新页面后重试")
    try:
        password = proc.stdout.decode("utf-8")
    except UnicodeDecodeError:
        raise ConfigError("解密后的主机密码不是有效的 UTF-8 文本")
    if not password:
        raise ConfigError("解密后的主机密码为空，请重新填写")
    return password


class EsxiClient:
    """Small subset of the vSphere API needed by the ESXi manager plugin."""

    def __init__(self, config):
        self.host = config["host"]
        self.port = int(config["port"])
        self.path = config["path"]
        self.username = config["username"]
        self.password = config["password"]
        self.timeout = float(config.get("timeout_seconds", 20))
        self.endpoint = "https://%s:%d%s" % (self.host, self.port, self.path)
        if config.get("insecure_tls", True):
            self._ssl_context = ssl._create_unverified_context()
        else:
            self._ssl_context = ssl.create_default_context()
        self.cookie = None
        self.about = {}
        self._session_manager = None
        self._root_folder = None
        self._property_collector = None
        self._license_manager = None
        self._file_manager = None
        self._folders = None

    def __enter__(self):
        self.connect()
        return self

    def __exit__(self, exc_type, exc, tb):
        self.disconnect()
        return False

    def _request(self, body, allow_empty=False):
        envelope = (
            '<?xml version="1.0" encoding="UTF-8"?>'
            '<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/" '
            'xmlns:urn="urn:vim25" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">'
            "<soapenv:Body>" + body + "</soapenv:Body></soapenv:Envelope>"
        )
        headers = {
            "Content-Type": "text/xml; charset=utf-8",
            "SOAPAction": "urn:vim25/8.0.3.0",
            "Connection": "close",
        }
        if self.cookie:
            headers["Cookie"] = self.cookie
        conn = None
        try:
            conn = http.client.HTTPSConnection(
                self.host, self.port, context=self._ssl_context, timeout=self.timeout
            )
            conn.request("POST", self.path, envelope.encode("utf-8"), headers)
            response = conn.getresponse()
            raw = response.read()
            status = response.status
            response_headers = response.getheaders()
        except (OSError, http.client.HTTPException) as exc:
            raise EsxiError(
                "无法连接 ESXi %s:%d（%s：%s）"
                % (self.host, self.port, type(exc).__name__, str(exc)[:200])
            )
        finally:
            if conn is not None:
                conn.close()

        for name, value in response_headers:
            if name.lower() == "set-cookie" and value.startswith("vmware_soap_session="):
                self.cookie = value.split(";", 1)[0]

        if not raw:
            raise EsxiError("ESXi 返回空响应（HTTP %d）" % status)
        try:
            root = ET.fromstring(raw)
        except ET.ParseError:
            raise EsxiError("ESXi 响应不是有效 XML（HTTP %d）" % status)
        fault = next((el for el in root.iter() if _local(el.tag) == "Fault"), None)
        if fault is not None:
            raise EsxiError("ESXi API 错误：" + _fault_text(fault))
        if status < 200 or status >= 300:
            raise EsxiError("ESXi 请求失败（HTTP %d）" % status)
        body_el = next((el for el in root.iter() if _local(el.tag) == "Body"), None)
        if body_el is None:
            raise EsxiError("ESXi 响应缺少 SOAP Body")
        if len(body_el) == 0:
            if allow_empty:
                return None
            raise EsxiError("ESXi 响应缺少 SOAP Body")
        return body_el[0]

    def connect(self):
        response = self._request(
            '<urn:RetrieveServiceContent><urn:_this type="ServiceInstance">ServiceInstance</urn:_this>'
            "</urn:RetrieveServiceContent>"
        )
        value = _first(response, "returnval")
        if value is None:
            raise EsxiError("ESXi 未返回 ServiceContent")
        self._root_folder = _text(value, "rootFolder")
        self._session_manager = _text(value, "sessionManager")
        self._property_collector = _text(value, "propertyCollector")
        self._license_manager = _text(value, "licenseManager")
        self._file_manager = _text(value, "fileManager")
        about_el = _first(value, "about")
        if about_el is not None:
            self.about = {_local(child.tag): (child.text or "").strip() for child in about_el}
        if not self._root_folder or not self._session_manager or not self._property_collector:
            raise EsxiError("ESXi ServiceContent 缺少必要服务引用")

        login = (
            "<urn:Login>"
            '<urn:_this type="SessionManager">%s</urn:_this>'
            "<urn:userName>%s</urn:userName>"
            "<urn:password>%s</urn:password>"
            "</urn:Login>"
        ) % (
            xml_escape(self._session_manager),
            xml_escape(self.username),
            xml_escape(self.password),
        )
        self._request(login)
        if not self.cookie:
            raise EsxiError("ESXi 登录成功但未返回会话 Cookie")

    def disconnect(self):
        if self._session_manager and self.cookie:
            try:
                self._request(
                    '<urn:Logout><urn:_this type="SessionManager">%s</urn:_this></urn:Logout>'
                    % xml_escape(self._session_manager)
                )
            except EsxiError:
                pass
        self.cookie = None

    # ------------------------------------------------------------------ properties

    def license_info(self):
        """Return assigned license names/edition keys without exposing license keys."""
        if not self._license_manager:
            return []
        props = self.retrieve("LicenseManager", [self._license_manager], ["licenses"])
        value = props.get(self._license_manager, {}).get("licenses")
        if value is None:
            return []
        result = []
        for item in list(value):
            if _local(item.tag) != "LicenseManagerLicenseInfo":
                continue
            result.append(
                {
                    "name": _text(item, "name"),
                    "edition": _text(item, "editionKey"),
                    "total": _text(item, "total"),
                    "used": _text(item, "used"),
                }
            )
        return result

    @staticmethod
    def _decode_objects(response):
        result = {}
        returnval = _first(response, "returnval")
        if returnval is None:
            return result, ""
        for obj in _children(returnval, "objects"):
            ref = _first(obj, "obj")
            if ref is None:
                continue
            values = {}
            for prop_set in _children(obj, "propSet"):
                values[_text(prop_set, "name")] = _first(prop_set, "val")
            result[(ref.text or "").strip()] = values
        return result, _text(returnval, "token").strip()

    def retrieve(self, obj_type, ids, paths):
        ids = [str(item) for item in ids if str(item)]
        if not ids:
            return {}
        prop_set = (
            "<urn:propSet><urn:type>%s</urn:type>%s</urn:propSet>"
            % (
                xml_escape(obj_type),
                "".join("<urn:pathSet>%s</urn:pathSet>" % xml_escape(path) for path in paths),
            )
        )
        object_set = "".join(
            '<urn:objectSet><urn:obj type="%s">%s</urn:obj><urn:skip>false</urn:skip></urn:objectSet>'
            % (xml_escape(obj_type), xml_escape(item))
            for item in ids
        )
        body = (
            '<urn:RetrievePropertiesEx><urn:_this type="PropertyCollector">%s</urn:_this>'
            "<urn:specSet>%s%s</urn:specSet><urn:options/></urn:RetrievePropertiesEx>"
            % (xml_escape(self._property_collector), prop_set, object_set)
        )
        result = {}
        response = self._request(body)
        chunk, token = self._decode_objects(response)
        result.update(chunk)
        guard = 0
        while token and guard < 1000:
            guard += 1
            response = self._request(
                '<urn:ContinueRetrievePropertiesEx><urn:_this type="PropertyCollector">%s</urn:_this>'
                "<urn:token>%s</urn:token></urn:ContinueRetrievePropertiesEx>"
                % (xml_escape(self._property_collector), xml_escape(token))
            )
            chunk, token = self._decode_objects(response)
            result.update(chunk)
        return result

    # ------------------------------------------------------------------ inventory

    def _folder_children(self, folder_ref):
        if not folder_ref:
            return []
        props = self.retrieve("Folder", [folder_ref], ["childEntity"])
        value = props.get(folder_ref, {}).get("childEntity")
        return _mors(value)

    def _datacenters(self):
        if self._folders is not None:
            return self._folders
        result = []
        pending = [self._root_folder]
        seen = set()
        datacenters = []
        while pending:
            folder = pending.pop(0)
            if not folder or folder in seen:
                continue
            seen.add(folder)
            for child_type, child_id in self._folder_children(folder):
                if child_type == "Datacenter":
                    datacenters.append(child_id)
                elif child_type == "Folder":
                    pending.append(child_id)
        for datacenter in datacenters:
            props = self.retrieve(
                "Datacenter",
                [datacenter],
                ["name", "hostFolder", "vmFolder", "datastoreFolder", "networkFolder"],
            )
            values = props.get(datacenter, {})
            folders = {}
            for key in ("hostFolder", "vmFolder", "datastoreFolder", "networkFolder"):
                refs = _mors(values.get(key))
                folders[key] = refs[0][1] if refs else ""
            result.append({"name": _scalar(values.get("name")), "folders": folders})
        self._folders = result
        return result

    def _collect_entities(self, folder_key):
        found = []
        seen_ids = set()
        prefix = {"hostFolder": "host", "vmFolder": "vm", "datastoreFolder": "ds", "networkFolder": "net"}[folder_key]

        def walk(folder_ref):
            for child_type, child_id in self._folder_children(folder_ref):
                if child_type == "Folder":
                    walk(child_id)
                    continue
                key = (prefix, child_type, child_id)
                if key not in seen_ids:
                    seen_ids.add(key)
                    found.append((child_type, child_id))

        for datacenter in self._datacenters():
            walk(datacenter["folders"].get(folder_key, ""))
        return found

    def host_ids(self):
        hosts = []
        seen = set()
        for child_type, child_id in self._collect_entities("hostFolder"):
            if child_type == "HostSystem":
                candidates = [child_id]
            elif child_type in ("ComputeResource", "ClusterComputeResource"):
                props = self.retrieve(child_type, [child_id], ["host"])
                candidates = [ref for ref_type, ref in _mors(props.get(child_id, {}).get("host")) if ref_type == "HostSystem"]
            else:
                continue
            for host in candidates:
                if host not in seen:
                    seen.add(host)
                    hosts.append(host)
        return hosts

    def datastore_search(self, datastore_name, path=""):
        """List one datastore folder. Returns raw HostDatastoreBrowser file records."""
        hosts = self.host_ids()
        if not hosts:
            raise EsxiError("未找到 ESXi 主机")
        host_id = hosts[0]
        props = self.retrieve("HostSystem", [host_id], ["datastoreBrowser"])
        browser_refs = _mors(props.get(host_id, {}).get("datastoreBrowser"))
        if not browser_refs:
            raise EsxiError("无法定位主机的数据存储浏览器")
        browser_id = browser_refs[0][1]
        datastore_path = "[%s]" % datastore_name
        if path:
            datastore_path += " " + path
        body = (
            '<urn:SearchDatastore_Task><urn:_this type="HostDatastoreBrowser">%s</urn:_this>'
            "<urn:datastorePath>%s</urn:datastorePath>"
            "<urn:searchSpec><urn:details>"
            "<urn:fileType>true</urn:fileType><urn:fileSize>true</urn:fileSize>"
            "<urn:modification>true</urn:modification><urn:fileOwner>false</urn:fileOwner>"
            "</urn:details><urn:matchPattern>*</urn:matchPattern><urn:sortFoldersFirst>true</urn:sortFoldersFirst>"
            "</urn:searchSpec></urn:SearchDatastore_Task>"
            % (xml_escape(browser_id), xml_escape(datastore_path))
        )
        response = self._request(body)
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回数据存储浏览任务")
        self.wait_task(task_id, timeout=60)
        task_props = self.retrieve("Task", [task_id], ["info.result"])
        result_value = task_props.get(task_id, {}).get("info.result")
        if result_value is None:
            raise EsxiError("ESXi 数据存储浏览任务未返回结果")
        entries = []
        for file_el in _children(result_value, "file"):
            raw_path = _text(file_el, "path")
            name = raw_path.rstrip("/").rsplit("/", 1)[-1]
            if not name:
                continue
            xsi_type = file_el.attrib.get("{http://www.w3.org/2001/XMLSchema-instance}type", "") or _text(file_el, "fileType")
            size_text = _text(file_el, "fileSize")
            try:
                size = int(float(size_text)) if size_text else None
            except (TypeError, ValueError):
                size = None
            entries.append(
                {
                    "name": name,
                    "kind": "folder" if xsi_type == "FolderFileInfo" else "file",
                    "xsi_type": xsi_type,
                    "size": size,
                    "modified": _text(file_el, "modification"),
                }
            )
        return entries

    def _file_manager_body(self, method, fields):
        if not self._file_manager:
            raise EsxiError("ESXi 未返回 FileManager 服务引用")
        return '<urn:%s><urn:_this type="FileManager">%s</urn:_this>%s</urn:%s>' % (
            method,
            xml_escape(self._file_manager),
            fields,
            method,
        )

    def datastore_make_directory(self, datastore_path):
        self._request(
            self._file_manager_body(
                "MakeDirectory",
                "<urn:name>%s</urn:name><urn:createParentDirectories>false</urn:createParentDirectories>"
                % xml_escape(datastore_path),
            ),
            allow_empty=True,
        )

    def datastore_delete(self, datastore_path, timeout=60):
        response = self._request(
            self._file_manager_body(
                "DeleteDatastoreFile_Task",
                "<urn:name>%s</urn:name><urn:force>true</urn:force>" % xml_escape(datastore_path),
            )
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回数据存储删除任务")
        self.wait_task(task_id, timeout)
        return task_id

    def datastore_move(self, source_path, destination_path, force=False, timeout=120):
        response = self._request(
            self._file_manager_body(
                "MoveDatastoreFile_Task",
                "<urn:sourceName>%s</urn:sourceName><urn:destinationName>%s</urn:destinationName><urn:force>%s</urn:force>"
                % (xml_escape(source_path), xml_escape(destination_path), "true" if force else "false"),
            )
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回数据存储移动任务")
        self.wait_task(task_id, timeout)
        return task_id

    def vm_ids(self):
        return [ref for typ, ref in self._collect_entities("vmFolder") if typ == "VirtualMachine"]

    def datastore_ids(self):
        return [(typ, ref) for typ, ref in self._collect_entities("datastoreFolder") if typ == "Datastore"]

    def network_ids(self):
        return [(typ, ref) for typ, ref in self._collect_entities("networkFolder") if typ in ("Network", "OpaqueNetwork", "DistributedVirtualPortgroup")]

    def vm_folder_ref(self):
        for datacenter in self._datacenters():
            folder = datacenter["folders"].get("vmFolder", "")
            if folder:
                return ("Folder", folder)
        raise EsxiError("未找到虚拟机目录（vmFolder）")

    def resource_pool_ref(self, host_id=None):
        host = host_id or (self.host_ids() or [""])[0]
        if not host:
            raise EsxiError("未找到 ESXi 主机")
        props = self.retrieve("HostSystem", [host], ["parent"])
        parent = _mors(props.get(host, {}).get("parent"))
        if not parent:
            raise EsxiError("无法定位主机的计算资源")
        parent_type, parent_id = parent[0]
        parent_props = self.retrieve(parent_type, [parent_id], ["resourcePool"])
        pools = _mors(parent_props.get(parent_id, {}).get("resourcePool"))
        if not pools:
            raise EsxiError("无法定位主机的资源池")
        return pools[0]

    def guest_os_options(self, host_id=None):
        """Return guest OS descriptors supported for creating a VM on this host."""
        host = host_id or (self.host_ids() or [""])[0]
        if not host:
            raise EsxiError("未找到 ESXi 主机")
        parent = _mors(self.retrieve("HostSystem", [host], ["parent"]).get(host, {}).get("parent"))
        if not parent:
            raise EsxiError("无法定位主机的计算资源")
        parent_type, parent_id = parent[0]
        browser = _mors(self.retrieve(parent_type, [parent_id], ["environmentBrowser"]).get(parent_id, {}).get("environmentBrowser"))
        if not browser:
            raise EsxiError("无法定位主机的 EnvironmentBrowser")
        browser_id = browser[0][1]
        response = self._request(
            '<urn:QueryConfigOption><urn:_this type="EnvironmentBrowser">%s</urn:_this>'
            '<urn:host type="HostSystem">%s</urn:host></urn:QueryConfigOption>'
            % (xml_escape(browser_id), xml_escape(host))
        )
        returnval = _first(response, "returnval")
        result = []
        if returnval is None:
            return result
        for desc in _children(returnval, "guestOSDescriptor"):
            if _text(desc, "supportedForCreate", "false") != "true":
                continue
            result.append(
                {
                    "id": _text(desc, "id"),
                    "name": _text(desc, "fullName"),
                    "family": _text(desc, "family"),
                    "recommended_firmware": _text(desc, "recommendedFirmware"),
                    "supported_firmware": [_scalar(v) for v in _children(desc, "supportedFirmware")],
                    "max_cpus": _text(desc, "supportedMaxCPUs"),
                    "min_memory_mb": _text(desc, "supportedMinMemMB"),
                    "max_memory_mb": _text(desc, "supportedMaxMemMB"),
                    "recommended_memory_mb": _text(desc, "recommendedMemMB"),
                }
            )
        return result

    # ------------------------------------------------------------------ VM operations

    def invoke_vm_task(self, method, vm_id, extra="", timeout=120):
        response = self._request(
            "<urn:%s><urn:_this type=\"VirtualMachine\">%s</urn:_this>%s</urn:%s>"
            % (method, xml_escape(vm_id), extra, method)
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：" + method)
        self.wait_task(task_id, timeout)
        return task_id

    def invoke_vm_void(self, method, vm_id):
        self._request(
            '<urn:%s><urn:_this type="VirtualMachine">%s</urn:_this></urn:%s>'
            % (method, xml_escape(vm_id), method)
        )

    def acquire_ticket(self, vm_id, ticket_type="webmks"):
        """Return a one-time console ticket; the caller must not log or persist it."""
        response = self._request(
            '<urn:AcquireTicket><urn:_this type="VirtualMachine">%s</urn:_this>'
            "<urn:ticketType>%s</urn:ticketType></urn:AcquireTicket>"
            % (xml_escape(vm_id), xml_escape(ticket_type))
        )
        value = _first(response, "returnval")
        if value is None:
            raise EsxiError("ESXi 未返回虚拟机控制台票据")
        return {
            "ticket": _text(value, "ticket"),
            "url": _text(value, "url"),
            "port": _text(value, "port"),
            "ssl_thumbprint": _text(value, "sslThumbprint"),
        }

    def create_vm(
        self,
        folder_ref,
        vm_name,
        guest_id,
        num_cpus,
        memory_mb,
        disk_gb,
        datastore_ref,
        datastore_name,
        network_ref=None,
        network_name="",
        thin_provisioned=True,
        firmware="bios",
        pool_ref=None,
        host_id=None,
        timeout=180,
    ):
        host = host_id or (self.host_ids() or [""])[0]
        if not host:
            raise EsxiError("未找到 ESXi 主机")
        if pool_ref is None:
            pool_ref = self.resource_pool_ref(host)
        capacity_kb = int(disk_gb) * 1024 * 1024
        vmdk_path = "[%s] %s/%s.vmdk" % (datastore_name, vm_name, vm_name)
        devices = [
            '<urn:deviceChange><urn:operation>add</urn:operation>'
            '<urn:device xsi:type="urn:VirtualLsiLogicController">'
            "<urn:key>-100</urn:key><urn:busNumber>0</urn:busNumber><urn:sharedBus>noSharing</urn:sharedBus>"
            "</urn:device></urn:deviceChange>",
            "<urn:deviceChange><urn:operation>add</urn:operation><urn:fileOperation>create</urn:fileOperation>"
            '<urn:device xsi:type="urn:VirtualDisk">'
            "<urn:key>-101</urn:key>"
            '<urn:backing xsi:type="urn:VirtualDiskFlatVer2BackingInfo">'
            "<urn:fileName>%s</urn:fileName>"
            "<urn:datastore type=\"Datastore\">%s</urn:datastore>"
            "<urn:diskMode>persistent</urn:diskMode>"
            "<urn:thinProvisioned>%s</urn:thinProvisioned>"
            "</urn:backing>"
            "<urn:controllerKey>-100</urn:controllerKey><urn:unitNumber>0</urn:unitNumber>"
            "<urn:capacityInKB>%d</urn:capacityInKB>"
            "</urn:device></urn:deviceChange>"
            % (
                xml_escape(vmdk_path),
                xml_escape(datastore_ref[1]),
                "true" if thin_provisioned else "false",
                capacity_kb,
            ),
        ]
        if network_ref is not None:
            devices.append(
                "<urn:deviceChange><urn:operation>add</urn:operation>"
                '<urn:device xsi:type="urn:VirtualVmxnet3">'
                "<urn:key>-201</urn:key>"
                '<urn:backing xsi:type="urn:VirtualEthernetCardNetworkBackingInfo">'
                "<urn:deviceName>%s</urn:deviceName>"
                '<urn:network type="%s">%s</urn:network>'
                "</urn:backing>"
                "<urn:connectable><urn:startConnected>true</urn:startConnected>"
                "<urn:allowGuestControl>true</urn:allowGuestControl><urn:connected>true</urn:connected></urn:connectable>"
                "<urn:addressType>generated</urn:addressType>"
                "</urn:device></urn:deviceChange>"
                % (
                    xml_escape(network_name),
                    xml_escape(network_ref[0]),
                    xml_escape(network_ref[1]),
                )
            )
        config = (
            "<urn:config>"
            "<urn:name>%s</urn:name>"
            "<urn:guestId>%s</urn:guestId>"
            "<urn:files><urn:vmPathName>[%s] %s</urn:vmPathName></urn:files>"
            "<urn:numCPUs>%d</urn:numCPUs>"
            "<urn:memoryMB>%d</urn:memoryMB>"
            "%s"
            "<urn:firmware>%s</urn:firmware>"
            "</urn:config>"
            % (
                xml_escape(vm_name),
                xml_escape(guest_id),
                xml_escape(datastore_name),
                xml_escape(vm_name),
                int(num_cpus),
                int(memory_mb),
                "".join(devices),
                xml_escape(firmware),
            )
        )
        response = self._request(
            '<urn:CreateVM_Task><urn:_this type="Folder">%s</urn:_this>%s'
            '<urn:pool type="%s">%s</urn:pool><urn:host type="HostSystem">%s</urn:host></urn:CreateVM_Task>'
            % (
                xml_escape(folder_ref[1]),
                config,
                xml_escape(pool_ref[0]),
                xml_escape(pool_ref[1]),
                xml_escape(host),
            )
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：CreateVM_Task")
        self.wait_task(task_id, timeout)
        return task_id

    def clone_vm(self, source_id, folder_ref, name, pool_ref, host_id, datastore_ref=None, power_on=False, timeout=180):
        location_parts = [
            '<urn:folder type="Folder">%s</urn:folder>' % xml_escape(folder_ref[1]),
        ]
        if datastore_ref is not None:
            location_parts.append(
                '<urn:datastore type="Datastore">%s</urn:datastore>' % xml_escape(datastore_ref[1])
            )
        location_parts.extend(
            [
                '<urn:pool type="%s">%s</urn:pool>' % (xml_escape(pool_ref[0]), xml_escape(pool_ref[1])),
                '<urn:host type="HostSystem">%s</urn:host>' % xml_escape(host_id),
            ]
        )
        spec = (
            "<urn:spec><urn:location>%s</urn:location><urn:template>false</urn:template>"
            "<urn:powerOn>%s</urn:powerOn></urn:spec>"
            % ("".join(location_parts), "true" if power_on else "false")
        )
        response = self._request(
            '<urn:CloneVM_Task><urn:_this type="VirtualMachine">%s</urn:_this>'
            '<urn:folder type="Folder">%s</urn:folder><urn:name>%s</urn:name>%s</urn:CloneVM_Task>'
            % (xml_escape(source_id), xml_escape(folder_ref[1]), xml_escape(name), spec)
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：CloneVM_Task")
        self.wait_task(task_id, timeout)
        return task_id

    def register_vm(self, folder_ref, vmx_path, name="", pool_ref=None, host_id=None, timeout=180):
        extra = ""
        if name:
            extra += "<urn:name>%s</urn:name>" % xml_escape(name)
        extra += "<urn:asTemplate>false</urn:asTemplate>"
        if pool_ref is not None:
            extra += '<urn:pool type="%s">%s</urn:pool>' % (xml_escape(pool_ref[0]), xml_escape(pool_ref[1]))
        if host_id:
            extra += '<urn:host type="HostSystem">%s</urn:host>' % xml_escape(host_id)
        response = self._request(
            '<urn:RegisterVM_Task><urn:_this type="Folder">%s</urn:_this>'
            "<urn:path>%s</urn:path>%s</urn:RegisterVM_Task>"
            % (xml_escape(folder_ref[1]), xml_escape(vmx_path), extra)
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：RegisterVM_Task")
        self.wait_task(task_id, timeout)
        return task_id

    def unregister_vm(self, vm_id):
        self._request(
            '<urn:UnregisterVM><urn:_this type="VirtualMachine">%s</urn:_this></urn:UnregisterVM>'
            % xml_escape(vm_id)
        )

    def destroy_vm(self, vm_id, timeout=180):
        response = self._request(
            '<urn:DestroyVM_Task><urn:_this type="VirtualMachine">%s</urn:_this></urn:DestroyVM_Task>'
            % xml_escape(vm_id)
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：DestroyVM_Task")
        self.wait_task(task_id, timeout)
        return task_id

    def reconfig_vm(self, vm_id, spec_xml, timeout=180):
        response = self._request(
            '<urn:ReconfigVM_Task><urn:_this type="VirtualMachine">%s</urn:_this>'
            "<urn:spec>%s</urn:spec></urn:ReconfigVM_Task>"
            % (xml_escape(vm_id), spec_xml)
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：ReconfigVM_Task")
        self.wait_task(task_id, timeout)
        return task_id

    def wait_task(self, task_id, timeout=120):
        deadline = time.monotonic() + timeout
        last_state = ""
        while True:
            props = self.retrieve("Task", [task_id], ["info.state", "info.error", "info.progress"])
            values = props.get(task_id, {})
            state = _scalar(values.get("info.state"))
            last_state = state or last_state
            if state == "success":
                return
            if state == "error":
                message = self._task_error(values.get("info.error"))
                raise EsxiError("ESXi 任务执行失败：%s" % message)
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise EsxiError(
                    "等待 ESXi 任务完成超时（任务 %s，最后状态 %s）" % (task_id, last_state or "unknown")
                )
            time.sleep(min(0.5, remaining))

    @staticmethod
    def _task_error(error_val):
        if error_val is None:
            return "未知错误"
        messages = []
        for el in error_val.iter():
            if _local(el.tag) == "localizedMessage" and (el.text or "").strip():
                messages.append(el.text.strip())
        if messages:
            return re.sub(r"\s+", " ", messages[0])[:500]
        texts = [el.text.strip() for el in error_val.iter() if el.text and el.text.strip()]
        return re.sub(r"\s+", " ", " / ".join(texts[:4]))[:500] if texts else "未知错误"

    def create_snapshot(self, vm_id, name, description="", timeout=180):
        extra = (
            "<urn:name>%s</urn:name><urn:description>%s</urn:description>"
            "<urn:memory>false</urn:memory><urn:quiesce>false</urn:quiesce>"
            % (xml_escape(name), xml_escape(description))
        )
        return self.invoke_vm_task("CreateSnapshot_Task", vm_id, extra, timeout)

    def revert_snapshot(self, snapshot_id, timeout=180):
        response = self._request(
            '<urn:RevertToSnapshot_Task><urn:_this type="VirtualMachineSnapshot">%s</urn:_this>'
            "<urn:suppressPowerOn>false</urn:suppressPowerOn></urn:RevertToSnapshot_Task>"
            % xml_escape(snapshot_id)
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：RevertToSnapshot_Task")
        self.wait_task(task_id, timeout)
        return task_id

    def remove_snapshot(self, snapshot_id, remove_children=True, consolidate=True, timeout=180):
        response = self._request(
            '<urn:RemoveSnapshot_Task><urn:_this type="VirtualMachineSnapshot">%s</urn:_this>'
            "<urn:removeChildren>%s</urn:removeChildren><urn:consolidate>%s</urn:consolidate>"
            "</urn:RemoveSnapshot_Task>"
            % (
                xml_escape(snapshot_id),
                "true" if remove_children else "false",
                "true" if consolidate else "false",
            )
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：RemoveSnapshot_Task")
        self.wait_task(task_id, timeout)
        return task_id

    def rename_snapshot(self, snapshot_id, name=None, description=None):
        parts = []
        if name is not None:
            parts.append("<urn:name>%s</urn:name>" % xml_escape(name))
        if description is not None:
            parts.append("<urn:description>%s</urn:description>" % xml_escape(description))
        if not parts:
            return
        self._request(
            '<urn:RenameSnapshot><urn:_this type="VirtualMachineSnapshot">%s</urn:_this>%s</urn:RenameSnapshot>'
            % (xml_escape(snapshot_id), "".join(parts))
        )

    def remove_all_snapshots(self, vm_id, consolidate=True, timeout=180):
        response = self._request(
            '<urn:RemoveAllSnapshots_Task><urn:_this type="VirtualMachine">%s</urn:_this>'
            "<urn:consolidate>%s</urn:consolidate></urn:RemoveAllSnapshots_Task>"
            % (xml_escape(vm_id), "true" if consolidate else "false")
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：RemoveAllSnapshots_Task")
        self.wait_task(task_id, timeout)
        return task_id

    def consolidate_vm_disks(self, vm_id, timeout=180):
        response = self._request(
            '<urn:ConsolidateVMDisks_Task><urn:_this type="VirtualMachine">%s</urn:_this></urn:ConsolidateVMDisks_Task>'
            % xml_escape(vm_id)
        )
        task_id = _scalar(_first(response, "returnval"))
        if not task_id:
            raise EsxiError("ESXi 未返回任务引用：ConsolidateVMDisks_Task")
        self.wait_task(task_id, timeout)
        return task_id


def parse_snapshot_info(value):
    """Parse VirtualMachine.snapshot value into current ref + flattened tree."""
    info = {"current": "", "snapshots": []}
    if value is None:
        return info
    current = _first(value, "currentSnapshot")
    if current is not None:
        info["current"] = (current.text or "").strip()
    roots = _first(value, "rootSnapshotList")

    def walk(container, depth):
        if container is None:
            return
        trees = [child for child in list(container) if _local(child.tag) == "VirtualMachineSnapshotTree"]
        if not trees and _local(container.tag) == "VirtualMachineSnapshotTree":
            trees = [container]
        for tree in trees:
            entry = {
                "ref": _text(tree, "snapshot").strip(),
                "name": _text(tree, "name"),
                "description": _text(tree, "description"),
                "created": _text(tree, "createTime"),
                "state": _text(tree, "state"),
                "id": _text(tree, "id"),
                "depth": depth,
            }
            info["snapshots"].append(entry)
            child_list = _first(tree, "childSnapshotList")
            if child_list is not None:
                walk(child_list, depth + 1)

    walk(roots, 0)
    return info
