#!/usr/bin/env python3
"""Offline tests for multi-host configuration, CLI management and host_list action."""

import base64
import hashlib
import json
import os
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

PLUGIN_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(PLUGIN_ROOT / "bin"))

import esxi_manager  # noqa: E402
from esxi_client import (  # noqa: E402
    ConfigError,
    add_configured_host,
    decrypt_host_password,
    ensure_host_key,
    host_public_key_der,
    list_config_hosts,
    load_config,
    remove_configured_host,
    set_default_configured_host,
    update_configured_host,
)

CONFIGURE = PLUGIN_ROOT / "tools" / "configure.py"
MANAGER = PLUGIN_ROOT / "bin" / "esxi_manager.py"


def write_private(path, document):
    path.write_text(json.dumps(document, ensure_ascii=False), encoding="utf-8")
    os.chmod(str(path), 0o600)


def host_entry(host_id, address, password, **extra):
    entry = {
        "id": host_id,
        "name": extra.pop("name", host_id),
        "scheme": "https",
        "host": address,
        "port": 443,
        "path": "/sdk",
        "username": "root",
        "password": password,
        "insecure_tls": True,
    }
    entry.update(extra)
    return entry


class MultiHostConfigTests(unittest.TestCase):
    def test_selects_default_and_named_host(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(
                path,
                {
                    "hosts": [
                        host_entry("esxi-1", "192.0.2.11", "secret-1", name="机房 A"),
                        host_entry("esxi-2", "192.0.2.12", "secret-2", name="机房 B"),
                    ],
                    "default_host": "esxi-2",
                },
            )
            default = load_config(str(path))
            self.assertEqual((default["id"], default["host"], default["password"]), ("esxi-2", "192.0.2.12", "secret-2"))
            selected = load_config(str(path), target_host="esxi-1")
            self.assertEqual((selected["id"], selected["name"], selected["password"]), ("esxi-1", "机房 A", "secret-1"))
            listed = list_config_hosts(str(path))
            self.assertEqual([item["id"] for item in listed], ["esxi-1", "esxi-2"])
            self.assertEqual([item["default"] for item in listed], [False, True])
            self.assertTrue(all("password" not in item for item in listed))
            with mock.patch.dict(os.environ, {"OPS_ESXI_MANAGER_PASSWORD_ESXI_2": "env-2"}):
                self.assertEqual(load_config(str(path), target_host="esxi-2")["password"], "env-2")
                self.assertEqual(load_config(str(path), target_host="esxi-1")["password"], "secret-1")
            with self.assertRaises(ConfigError) as raised:
                load_config(str(path), target_host="missing")
            self.assertIn("未找到目标 ESXi 主机", str(raised.exception))

    def test_rejects_invalid_multi_host_documents(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            invalid_docs = [
                {"hosts": []},
                {"hosts": [host_entry("bad id", "192.0.2.11", "x")]},
                {"hosts": [host_entry("same", "192.0.2.11", "x"), host_entry("same", "192.0.2.12", "y")]},
                {"hosts": [host_entry("h1", "192.0.2.11", "x")], "default_host": "missing"},
                {"hosts": [host_entry("h1", "192.0.2.11", "x", scheme="http")]},
                {"hosts": [host_entry("h1", "", "x")]},
            ]
            for document in invalid_docs:
                write_private(path, document)
                with self.assertRaises(ConfigError):
                    list_config_hosts(str(path))

    def test_host_list_action_returns_json_without_passwords(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(
                path,
                {
                    "hosts": [
                        host_entry("esxi-1", "192.0.2.11", "secret-1", name="机房 A"),
                        host_entry("esxi-2", "192.0.2.12", "secret-2", name="机房 B"),
                    ],
                    "default_host": "esxi-1",
                },
            )
            env = dict(os.environ, OPS_ESXI_MANAGER_CONFIG=str(path))
            proc = subprocess.run(
                [sys.executable, str(MANAGER), "host_list"],
                input="{}\n",
                text=True,
                capture_output=True,
                env=env,
                check=False,
            )
            self.assertEqual(proc.returncode, 0, proc.stderr)
            payload = json.loads(proc.stdout)
            self.assertEqual(payload["default_host"], "esxi-1")
            self.assertEqual([item["address"] for item in payload["hosts"]], ["192.0.2.11", "192.0.2.12"])
            self.assertNotIn("secret-1", proc.stdout)
            self.assertNotIn("secret-2", proc.stdout)

            missing = subprocess.run(
                [sys.executable, str(MANAGER), "overview"],
                input=json.dumps({"target_host": "missing"}) + "\n",
                text=True,
                capture_output=True,
                env=env,
                check=False,
            )
            self.assertEqual(missing.returncode, 1)
            self.assertIn("未找到目标 ESXi 主机", missing.stderr)

    def test_add_host_appends_to_config_without_returning_password(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(path, {"scheme": "https", "host": "192.0.2.11", "port": 443, "path": "/sdk", "username": "root", "password": "legacy-secret", "insecure_tls": True})
            added = add_configured_host(
                {
                    "id": "esxi-2",
                    "name": "机房 B",
                    "scheme": "https",
                    "host": "192.0.2.12",
                    "port": 8443,
                    "path": "/sdk",
                    "username": "admin",
                    "password": "new-secret",
                    "insecure_tls": False,
                    "timeout_seconds": 20.0,
                },
                path=str(path),
            )
            self.assertEqual((added["id"], added["name"], added["host"]), ("esxi-2", "机房 B", "192.0.2.12"))
            self.assertNotIn("password", added)
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            document = json.loads(path.read_text(encoding="utf-8"))
            self.assertEqual(document["default_host"], "default")
            self.assertEqual([item["id"] for item in document["hosts"]], ["default", "esxi-2"])
            self.assertEqual(document["hosts"][0]["password"], "legacy-secret")
            self.assertEqual(document["hosts"][1]["password"], "new-secret")
            saved = load_config(str(path), target_host="esxi-2")
            self.assertEqual((saved["host"], saved["port"], saved["username"], saved["insecure_tls"]), ("192.0.2.12", 8443, "admin", False))
            with self.assertRaises(ConfigError) as raised:
                add_configured_host(
                    {"id": "esxi-2", "host": "192.0.2.13", "username": "root", "password": "x", "port": 443, "path": "/sdk"},
                    path=str(path),
                )
            self.assertIn("已存在", str(raised.exception))
            self.assertEqual(len(json.loads(path.read_text(encoding="utf-8"))["hosts"]), 2)

    @unittest.skipUnless(shutil.which("openssl"), "需要 openssl 才能测试页面添加主机加密流程")
    def test_host_key_roundtrip_oaep_sha256(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(path, {"scheme": "https", "host": "192.0.2.11", "port": 443, "path": "/sdk", "username": "root", "password": "legacy", "insecure_tls": True})
            key_path = ensure_host_key(str(path))
            self.assertEqual(stat.S_IMODE(key_path.stat().st_mode), 0o600)
            public_b64 = host_public_key_der(str(path))
            self.assertTrue(public_b64 and public_b64 != "legacy")
            public_pem = subprocess.run(
                ["openssl", "pkey", "-in", str(key_path), "-pubout"],
                stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True,
            ).stdout
            pub_path = Path(temp_dir) / "pub.pem"
            pub_path.write_bytes(public_pem)
            plaintext = "p@ss word-密码-123"
            cipher = subprocess.run(
                [
                    "openssl", "pkeyutl", "-encrypt", "-pubin", "-inkey", str(pub_path),
                    "-pkeyopt", "rsa_padding_mode:oaep",
                    "-pkeyopt", "rsa_oaep_md:sha256",
                    "-pkeyopt", "rsa_mgf1_md:sha256",
                ],
                input=plaintext.encode("utf-8"), stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True,
            ).stdout
            self.assertEqual(len(cipher), 256)
            cipher_b64 = base64.b64encode(cipher).decode("ascii")
            self.assertEqual(decrypt_host_password(cipher_b64, path=str(path)), plaintext)
            for bad in ("not-base64!!", base64.b64encode(b"short").decode("ascii")):
                with self.assertRaises(ConfigError):
                    decrypt_host_password(bad, path=str(path))

    @unittest.skipUnless(shutil.which("openssl"), "需要 openssl 才能测试 host_add 动作")
    def test_host_add_action_decrypts_password_and_never_prints_it(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(path, {"scheme": "https", "host": "192.0.2.11", "port": 443, "path": "/sdk", "username": "root", "password": "legacy-secret", "insecure_tls": True})
            ensure_host_key(str(path))
            public_pem = subprocess.run(
                ["openssl", "pkey", "-in", str(ensure_host_key(str(path))), "-pubout"],
                stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True,
            ).stdout
            pub_path = Path(temp_dir) / "pub.pem"
            pub_path.write_bytes(public_pem)
            plaintext = "super-secret-password"
            env = dict(os.environ, OPS_ESXI_MANAGER_CONFIG=str(path))
            params = {
                "host_id": "esxi-2", "name": "机房 B", "host": "192.0.2.12", "port": "443",
                "api_path": "/sdk", "username": "root", "password_ciphertext": "",
                "insecure_tls": "true",
            }
            binding = "\x1f".join([params["host_id"], params["name"], params["host"], params["port"], params["api_path"], params["username"], params["insecure_tls"]])
            binding_hash = base64.b64encode(hashlib.sha256(binding.encode("utf-8")).digest()).decode("ascii")
            envelope = json.dumps({"v": 1, "p": plaintext, "b": binding_hash}, ensure_ascii=False, separators=(",", ":"))
            cipher = subprocess.run(
                [
                    "openssl", "pkeyutl", "-encrypt", "-pubin", "-inkey", str(pub_path),
                    "-pkeyopt", "rsa_padding_mode:oaep",
                    "-pkeyopt", "rsa_oaep_md:sha256",
                    "-pkeyopt", "rsa_mgf1_md:sha256",
                ],
                input=envelope.encode("utf-8"), stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True,
            ).stdout
            cipher_b64 = base64.b64encode(cipher).decode("ascii")
            params["password_ciphertext"] = cipher_b64
            proc = subprocess.run(
                [sys.executable, str(MANAGER), "host_add"],
                input=json.dumps(params),
                text=True, capture_output=True, env=env, check=False,
            )
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertIn("esxi-2", proc.stdout)
            self.assertNotIn(plaintext, proc.stdout + proc.stderr)
            self.assertNotIn(cipher_b64, proc.stdout + proc.stderr)
            document = json.loads(path.read_text(encoding="utf-8"))
            added = [item for item in document["hosts"] if item["id"] == "esxi-2"][0]
            self.assertEqual(added["password"], plaintext)
            self.assertEqual(added["name"], "机房 B")
            self.assertEqual(load_config(str(path), target_host="esxi-2")["host"], "192.0.2.12")
            self.assertEqual(load_config(str(path))["host"], "192.0.2.11")

            tampered = dict(params, host_id="esxi-evil", host="198.51.100.66")
            refused = subprocess.run(
                [sys.executable, str(MANAGER), "host_add"],
                input=json.dumps(tampered),
                text=True, capture_output=True, env=env, check=False,
            )
            self.assertEqual(refused.returncode, 1)
            self.assertIn("密码密文与当前主机参数不匹配", refused.stderr)
            self.assertEqual(len(json.loads(path.read_text(encoding="utf-8"))["hosts"]), 2)

    def test_host_list_json_action_has_no_passwords(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(
                path,
                {
                    "hosts": [
                        host_entry("esxi-1", "192.0.2.11", "secret-1"),
                        host_entry("esxi-2", "192.0.2.12", "secret-2"),
                    ],
                    "default_host": "esxi-2",
                },
            )
            with mock.patch.dict(os.environ, {"OPS_ESXI_MANAGER_CONFIG": str(path)}):
                payload = json.loads(esxi_manager.get_host_list())
            self.assertEqual(payload["default_host"], "esxi-2")
            self.assertEqual([item["default"] for item in payload["hosts"]], [False, True])
            self.assertNotIn("secret-1", json.dumps(payload))
            self.assertNotIn("secret-2", json.dumps(payload))

    @unittest.skipUnless(shutil.which("openssl"), "需要 openssl 才能测试 host_list 公钥")
    def test_host_list_without_config_returns_empty_list_and_public_key(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            with mock.patch.dict(os.environ, {"OPS_ESXI_MANAGER_CONFIG": str(path)}):
                payload = json.loads(esxi_manager.get_host_list())
            self.assertEqual(payload["hosts"], [])
            self.assertEqual(payload["default_host"], "")
            self.assertTrue(payload["host_public_key"])

    def test_edit_default_and_delete_host_config(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(
                path,
                {
                    "hosts": [
                        host_entry("esxi-1", "192.0.2.11", "secret-1", name="机房 A"),
                        host_entry("esxi-2", "192.0.2.12", "secret-2", name="机房 B"),
                    ],
                    "default_host": "esxi-1",
                },
            )
            updated = update_configured_host(
                "esxi-1",
                {
                    "name": "机房 A2",
                    "host": "192.0.2.21",
                    "port": 8443,
                    "path": "/sdk2",
                    "username": "admin",
                    "insecure_tls": False,
                },
                path=str(path),
            )
            self.assertEqual((updated["name"], updated["host"], updated["port"]), ("机房 A2", "192.0.2.21", 8443))
            self.assertNotIn("password", updated)
            saved = load_config(str(path), target_host="esxi-1")
            self.assertEqual(saved["password"], "secret-1")
            self.assertEqual(saved["username"], "admin")
            self.assertFalse(saved["insecure_tls"])
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            self.assertEqual(load_config(str(path))["id"], "esxi-1")

            update_configured_host("esxi-1", {"password": "new-secret"}, path=str(path))
            self.assertEqual(load_config(str(path), target_host="esxi-1")["password"], "new-secret")
            self.assertEqual(load_config(str(path), target_host="esxi-2")["password"], "secret-2")
            with self.assertRaises(ConfigError):
                update_configured_host("missing", {"name": "x"}, path=str(path))

            self.assertEqual(set_default_configured_host("esxi-2", path=str(path)), "esxi-2")
            self.assertEqual(load_config(str(path))["id"], "esxi-2")
            with self.assertRaises(ConfigError):
                set_default_configured_host("missing", path=str(path))

            removed, default_id = remove_configured_host("esxi-1", path=str(path))
            self.assertEqual(removed["id"], "esxi-1")
            self.assertEqual(default_id, "esxi-2")
            self.assertEqual([item["id"] for item in list_config_hosts(str(path))], ["esxi-2"])
            with self.assertRaises(ConfigError):
                remove_configured_host("esxi-2", path=str(path))
            self.assertEqual(load_config(str(path))["id"], "esxi-2")

    def test_host_edit_default_delete_actions(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(
                path,
                {
                    "hosts": [
                        host_entry("esxi-1", "192.0.2.11", "secret-1", name="机房 A"),
                        host_entry("esxi-2", "192.0.2.12", "secret-2", name="机房 B"),
                    ],
                    "default_host": "esxi-1",
                },
            )
            env = dict(os.environ, OPS_ESXI_MANAGER_CONFIG=str(path))
            with mock.patch.dict(os.environ, {"OPS_ESXI_MANAGER_CONFIG": str(path)}):
                text = esxi_manager.get_host_edit(
                    {
                        "host_id": "esxi-1",
                        "name": "机房 A-改",
                        "host": "192.0.2.21",
                        "port": "443",
                        "api_path": "/sdk",
                        "username": "root",
                        "password_ciphertext": "",
                        "insecure_tls": "false",
                    }
                )
                self.assertIn("已更新 ESXi 主机配置", text)
                self.assertNotIn("secret-1", text)
                edited = load_config(str(path), target_host="esxi-1")
                self.assertEqual((edited["name"], edited["host"], edited["username"]), ("机房 A-改", "192.0.2.21", "root"))
                self.assertEqual(edited["password"], "secret-1")
                self.assertFalse(edited["insecure_tls"])

                default_output = esxi_manager.get_host_edit(
                    {
                        "host_id": "esxi-2",
                        "name": "机房 B",
                        "host": "192.0.2.12",
                        "port": "443",
                        "api_path": "/sdk",
                        "username": "root",
                        "password_ciphertext": "",
                        "insecure_tls": "true",
                        "make_default": "是",
                    }
                )
                self.assertIn("默认主机: 已设为 esxi-2", default_output)
                self.assertEqual(load_config(str(path))["id"], "esxi-2")

                with self.assertRaises(esxi_manager.PluginError):
                    esxi_manager.get_host_delete({"host_id": "esxi-1", "confirm": "否"})
                self.assertEqual(len(list_config_hosts(str(path))), 2)
                esxi_manager.get_host_delete({"host_id": "esxi-1", "confirm": "是"})
                self.assertEqual([item["id"] for item in list_config_hosts(str(path))], ["esxi-2"])
                with self.assertRaises(esxi_manager.PluginError):
                    esxi_manager.get_host_delete({"host_id": "esxi-2", "confirm": "是"})

            refused = subprocess.run(
                [sys.executable, str(MANAGER), "host_delete"],
                input=json.dumps({"host_id": "esxi-2", "confirm": "否"}),
                text=True,
                capture_output=True,
                env=env,
                check=False,
            )
            self.assertEqual(refused.returncode, 1)
            self.assertIn("确认删除", refused.stderr)

    def test_host_edit_accepts_new_encrypted_password(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            write_private(
                path,
                {
                    "hosts": [
                        host_entry("esxi-1", "192.0.2.11", "secret-1", name="机房 A"),
                        host_entry("esxi-2", "192.0.2.12", "secret-2", name="机房 B"),
                    ],
                    "default_host": "esxi-1",
                },
            )
            params = {
                "host_id": "esxi-1",
                "name": "机房 A",
                "host": "192.0.2.31",
                "port": "443",
                "api_path": "/sdk",
                "username": "admin",
                "password_ciphertext": "fake-ciphertext",
                "insecure_tls": "false",
            }
            binding = "\x1f".join([params["host_id"], params["name"], params["host"], params["port"], params["api_path"], params["username"], params["insecure_tls"]])
            binding_hash = base64.b64encode(hashlib.sha256(binding.encode("utf-8")).digest()).decode("ascii")
            envelope = json.dumps({"v": 1, "p": "new-secret", "b": binding_hash})
            with mock.patch.dict(os.environ, {"OPS_ESXI_MANAGER_CONFIG": str(path)}), mock.patch.object(
                esxi_manager, "decrypt_host_password", return_value=envelope
            ) as decrypt:
                output = esxi_manager.get_host_edit(params)
            decrypt.assert_called_once_with("fake-ciphertext")
            saved = load_config(str(path), target_host="esxi-1")
            self.assertEqual(saved["password"], "new-secret")
            self.assertEqual(saved["host"], "192.0.2.31")
            self.assertEqual(saved["username"], "admin")
            self.assertFalse(saved["insecure_tls"])
            self.assertNotIn("new-secret", output)
            self.assertNotIn("fake-ciphertext", output)

            with mock.patch.dict(os.environ, {"OPS_ESXI_MANAGER_CONFIG": str(path)}), mock.patch.object(
                esxi_manager, "decrypt_host_password", return_value=envelope
            ):
                with self.assertRaises(esxi_manager.PluginError):
                    esxi_manager.get_host_edit(dict(params, name="被篡改的名称"))


class ConfigureCliTests(unittest.TestCase):
    def run_configure(self, path, *args, password="pw\n"):
        proc = subprocess.run(
            [sys.executable, str(CONFIGURE), "--config", str(path), *args],
            input=password,
            text=True,
            capture_output=True,
            check=False,
        )
        return proc

    def test_legacy_then_add_second_list_default_remove(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            first = self.run_configure(
                path,
                "--host", "192.0.2.11", "--username", "root", "--password-stdin",
                password="first-secret\n",
            )
            self.assertEqual(first.returncode, 0, first.stderr)
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            legacy = json.loads(path.read_text(encoding="utf-8"))
            self.assertNotIn("hosts", legacy)
            self.assertEqual(legacy["host"], "192.0.2.11")
            self.assertNotIn("first-secret", first.stdout + first.stderr)

            second = self.run_configure(
                path,
                "--host-id", "esxi-2", "--name", "机房 B",
                "--host", "192.0.2.12", "--username", "admin", "--password-stdin",
                password="second-secret\n",
            )
            self.assertEqual(second.returncode, 0, second.stderr)
            self.assertNotIn("second-secret", second.stdout + second.stderr)
            document = json.loads(path.read_text(encoding="utf-8"))
            self.assertEqual(document["default_host"], "default")
            self.assertEqual([item["id"] for item in document["hosts"]], ["default", "esxi-2"])
            self.assertEqual(document["hosts"][0]["password"], "first-secret")
            self.assertEqual(document["hosts"][1]["name"], "机房 B")
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)

            listed = self.run_configure(path, "--list")
            self.assertEqual(listed.returncode, 0, listed.stderr)
            self.assertIn("esxi-2", listed.stdout)
            self.assertIn("192.0.2.12", listed.stdout)
            self.assertNotIn("first-secret", listed.stdout)
            self.assertNotIn("second-secret", listed.stdout)

            made_default = self.run_configure(path, "--default", "esxi-2")
            self.assertEqual(made_default.returncode, 0, made_default.stderr)
            self.assertEqual(load_config(str(path))["id"], "esxi-2")

            update = self.run_configure(
                path, "--host-id", "esxi-2", "--verify-tls", "--password-stdin",
                password="new-secret\n",
            )
            self.assertEqual(update.returncode, 0, update.stderr)
            updated = load_config(str(path), target_host="esxi-2")
            self.assertEqual(updated["password"], "new-secret")
            self.assertEqual(updated["host"], "192.0.2.12")
            self.assertFalse(updated["insecure_tls"])
            self.assertEqual(updated["name"], "机房 B")
            self.assertEqual(load_config(str(path), target_host="default")["host"], "192.0.2.11")

            removed = self.run_configure(path, "--remove", "default")
            self.assertEqual(removed.returncode, 0, removed.stderr)
            remaining = json.loads(path.read_text(encoding="utf-8"))
            self.assertEqual([item["id"] for item in remaining["hosts"]], ["esxi-2"])
            self.assertEqual(remaining["default_host"], "esxi-2")

            refused = self.run_configure(path, "--remove", "esxi-2")
            self.assertEqual(refused.returncode, 1)
            self.assertIn("至少保留一台", refused.stderr)
            self.assertEqual(load_config(str(path))["host"], "192.0.2.12")

    def test_multi_requires_host_id_for_changes(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            for host_id, address, password in (("esxi-1", "192.0.2.21", "pw1\n"), ("esxi-2", "192.0.2.22", "pw2\n")):
                proc = self.run_configure(
                    path, "--host-id", host_id, "--host", address, "--username", "root",
                    "--password-stdin", password=password,
                )
                self.assertEqual(proc.returncode, 0, proc.stderr)
            document = json.loads(path.read_text(encoding="utf-8"))
            self.assertEqual(document["default_host"], "esxi-1")
            self.assertEqual([item["id"] for item in document["hosts"]], ["esxi-1", "esxi-2"])
            refused = self.run_configure(path, "--host", "192.0.2.99", "--username", "root", "--password-stdin", password="x\n")
            self.assertEqual(refused.returncode, 1)
            self.assertIn("--host-id", refused.stderr)


if __name__ == "__main__":
    unittest.main()
