#!/usr/bin/env python3
"""Offline unit tests for the ESXi manager plugin. No live ESXi mutations are performed."""

import json
import os
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path
from unittest import mock

PLUGIN_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(PLUGIN_ROOT / "bin"))

import esxi_manager  # noqa: E402
from esxi_client import (  # noqa: E402
    ConfigError,
    EsxiClient,
    EsxiError,
    _fault_text,
    _mors,
    load_config,
    parse_snapshot_info,
)


def val(text):
    return ET.fromstring("<val>%s</val>" % text)


class SnapshotParsingTests(unittest.TestCase):
    def test_parse_nested_snapshot_tree(self):
        value = ET.fromstring(
            """
            <val>
              <currentSnapshot type="VirtualMachineSnapshot">snapshot-current</currentSnapshot>
              <rootSnapshotList>
                <VirtualMachineSnapshotTree>
                  <snapshot type="VirtualMachineSnapshot">snapshot-root</snapshot>
                  <name>基线</name>
                  <description>初始基线</description>
                  <id>1</id>
                  <createTime>2026-12-24T01:00:00Z</createTime>
                  <state>poweredOn</state>
                  <childSnapshotList>
                    <VirtualMachineSnapshotTree>
                      <snapshot type="VirtualMachineSnapshot">snapshot-current</snapshot>
                      <name>升级前</name>
                      <description></description>
                      <id>2</id>
                      <createTime>2026-12-24T02:00:00Z</createTime>
                      <state>poweredOff</state>
                    </VirtualMachineSnapshotTree>
                  </childSnapshotList>
                </VirtualMachineSnapshotTree>
              </rootSnapshotList>
            </val>
            """
        )
        info = parse_snapshot_info(value)
        self.assertEqual(info["current"], "snapshot-current")
        self.assertEqual(len(info["snapshots"]), 2)
        root = info["snapshots"][0]
        child = info["snapshots"][1]
        self.assertEqual((root["name"], root["depth"], root["ref"]), ("基线", 0, "snapshot-root"))
        self.assertEqual((child["name"], child["depth"], child["ref"]), ("升级前", 1, "snapshot-current"))
        self.assertEqual(child["state"], "poweredOff")

    def test_empty_snapshot_info(self):
        self.assertEqual(parse_snapshot_info(None), {"current": "", "snapshots": []})
        self.assertEqual(parse_snapshot_info(val("")), {"current": "", "snapshots": []})


class ConfigTests(unittest.TestCase):
    def test_config_permissions_and_password_override(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            path.write_text(
                json.dumps(
                    {
                        "scheme": "https",
                        "host": "192.0.2.10",
                        "port": 443,
                        "path": "/sdk",
                        "username": "root",
                        "password": "file-secret",
                        "insecure_tls": True,
                    }
                ),
                encoding="utf-8",
            )
            os.chmod(str(path), 0o644)
            with self.assertRaises(ConfigError):
                load_config(str(path))
            os.chmod(str(path), 0o600)
            cfg = load_config(str(path))
            self.assertEqual((cfg["host"], cfg["username"], cfg["password"]), ("192.0.2.10", "root", "file-secret"))
            with mock.patch.dict(os.environ, {"OPS_ESXI_MANAGER_PASSWORD": "env-secret"}):
                self.assertEqual(load_config(str(path))["password"], "env-secret")

    def test_missing_or_insecure_config_rejected(self):
        with self.assertRaises(ConfigError):
            load_config("/nonexistent/esxi-manager.json")
        with tempfile.TemporaryDirectory() as temp_dir:
            path = Path(temp_dir) / "esxi.json"
            path.write_text(json.dumps({"host": "192.0.2.10", "username": "root", "password": "x"}), encoding="utf-8")
            os.chmod(str(path), 0o600)
            data = json.loads(path.read_text(encoding="utf-8"))
            data["scheme"] = "http"
            path.write_text(json.dumps(data), encoding="utf-8")
            os.chmod(str(path), 0o600)
            with self.assertRaises(ConfigError):
                load_config(str(path))


class SoapEncodingTests(unittest.TestCase):
    def test_single_and_array_mor(self):
        single = ET.fromstring(
            '<val xmlns="urn:vim25" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" '
            'type="Folder" xsi:type="ManagedObjectReference">ha-folder-host</val>'
        )
        self.assertEqual(_mors(single), [("Folder", "ha-folder-host")])
        array = ET.fromstring(
            '<val xmlns="urn:vim25"><ManagedObjectReference type="VirtualMachine">6</ManagedObjectReference></val>'
        )
        self.assertEqual(_mors(array), [("VirtualMachine", "6")])
        self.assertEqual(_mors(None), [])

    def test_license_restriction_error_is_explained(self):
        fault = ET.fromstring(
            "<Fault><faultstring>Current license or ESXi version prohibits execution of the requested operation.</faultstring></Fault>"
        )
        message = _fault_text(fault)
        self.assertIn("LicenseRestricted", message)
        self.assertIn("vSphere Hypervisor", message)


class VmDetailParsingTests(unittest.TestCase):
    def test_parse_vm_devices_for_detail_page(self):
        value = ET.fromstring(
            """
            <val xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
              <VirtualDevice xsi:type="VirtualDisk">
                <deviceInfo><label>Hard disk 1</label></deviceInfo>
                <backing xsi:type="VirtualDiskFlatVer2BackingInfo">
                  <fileName>[datastore1] vm/vm.vmdk</fileName>
                  <thinProvisioned>true</thinProvisioned>
                  <diskMode>persistent</diskMode>
                </backing>
                <capacityInKB>10485760</capacityInKB>
              </VirtualDevice>
              <VirtualDevice xsi:type="VirtualVmxnet3">
                <deviceInfo><label>Network adapter 1</label></deviceInfo>
                <backing xsi:type="VirtualEthernetCardNetworkBackingInfo">
                  <deviceName>VM Network</deviceName>
                </backing>
                <connectable><connected>true</connected><startConnected>true</startConnected></connectable>
                <macAddress>00:0c:29:00:00:01</macAddress>
              </VirtualDevice>
              <VirtualDevice xsi:type="VirtualE1000e">
                <deviceInfo><label>Network adapter 2</label></deviceInfo>
                <backing xsi:type="VirtualEthernetCardNetworkBackingInfo">
                  <deviceName>biz-win</deviceName>
                </backing>
                <macAddress>00:0c:29:00:00:02</macAddress>
              </VirtualDevice>
              <VirtualDevice xsi:type="VirtualCdrom">
                <deviceInfo><label>CD/DVD drive 1</label></deviceInfo>
                <backing xsi:type="VirtualCdromIsoBackingInfo">
                  <fileName>[datastore1] install.iso</fileName>
                </backing>
                <connectable><connected>false</connected></connectable>
              </VirtualDevice>
            </val>
            """
        )
        disks, nics, cdroms = esxi_manager.parse_vm_devices(value)
        self.assertEqual(
            (disks[0]["label"], disks[0]["capacity_gb"], disks[0]["datastore"], disks[0]["thin_provisioned"]),
            ("Hard disk 1", 10.0, "datastore1", True),
        )
        self.assertEqual((nics[0]["network"], nics[0]["mac"], nics[0]["connected"]), ("VM Network", "00:0c:29:00:00:01", True))
        self.assertEqual((nics[1]["label"], nics[1]["network"], nics[1]["mac"]), ("Network adapter 2", "biz-win", "00:0c:29:00:00:02"))
        self.assertEqual((cdroms[0]["iso"], cdroms[0]["connected"]), ("[datastore1] install.iso", False))
        self.assertEqual(esxi_manager.parse_vm_devices(None), ([], [], []))

    def test_vm_inventory_json_from_readonly_client(self):
        data = json.loads(esxi_manager.get_vm_inventory(FakeVmClient(), {}, {}))
        self.assertEqual(data["total"], 1)
        vm = data["vms"][0]
        self.assertEqual((vm["name"], vm["power_state"], vm["power_label"]), ("测试虚拟机", "poweredOn", "开机"))
        self.assertEqual((vm["cpu"], vm["memory_mb"], vm["ip"]), ("2", "4096", "192.0.2.20"))


class RecordingClient(EsxiClient):
    def __init__(self):
        super().__init__(
            {
                "host": "192.0.2.10",
                "port": 443,
                "path": "/sdk",
                "username": "root",
                "password": "x",
                "insecure_tls": True,
            }
        )
        self.bodies = []
        self.waited = []

    def _request(self, body):
        self.bodies.append(body)
        return ET.fromstring('<TaskResponse xmlns="urn:vim25"><returnval type="Task">task-1</returnval></TaskResponse>')

    def wait_task(self, task_id, timeout=120):
        self.waited.append((task_id, timeout))


class SoapRequestTests(unittest.TestCase):
    def test_power_methods(self):
        client = RecordingClient()
        client.invoke_vm_task("PowerOffVM_Task", "6", timeout=77)
        self.assertIn('<urn:_this type="VirtualMachine">6</urn:_this>', client.bodies[-1])
        self.assertIn("</urn:PowerOffVM_Task>", client.bodies[-1])
        self.assertEqual(client.waited, [("task-1", 77)])
        client.invoke_vm_void("ShutdownGuest", "6")
        self.assertIn("<urn:ShutdownGuest>", client.bodies[-1])
        self.assertEqual(client.waited, [("task-1", 77)])

    def test_snapshot_methods_and_escaping(self):
        client = RecordingClient()
        client.create_snapshot("6", "升级前&检查", "desc <x>", timeout=99)
        body = client.bodies[-1]
        self.assertIn("CreateSnapshot_Task", body)
        self.assertIn("<urn:name>升级前&amp;检查</urn:name>", body)
        self.assertIn("<urn:description>desc &lt;x&gt;</urn:description>", body)
        self.assertIn("<urn:memory>false</urn:memory>", body)
        self.assertIn("<urn:quiesce>false</urn:quiesce>", body)

        client.revert_snapshot("snapshot-100", timeout=88)
        body = client.bodies[-1]
        self.assertIn('<urn:_this type="VirtualMachineSnapshot">snapshot-100</urn:_this>', body)
        self.assertIn("<urn:suppressPowerOn>false</urn:suppressPowerOn>", body)
        self.assertNotIn("<urn:snapshot>", body)

        client.remove_snapshot("snapshot-100", remove_children=True, consolidate=True, timeout=66)
        body = client.bodies[-1]
        self.assertIn('<urn:_this type="VirtualMachineSnapshot">snapshot-100</urn:_this>', body)
        self.assertIn("<urn:removeChildren>true</urn:removeChildren>", body)
        self.assertIn("<urn:consolidate>true</urn:consolidate>", body)
        self.assertEqual(client.waited[-3:], [("task-1", 99), ("task-1", 88), ("task-1", 66)])

    def test_extended_snapshot_requests(self):
        client = RecordingClient()
        client.rename_snapshot("snapshot-100", "新名 & 说明", "新描述 <x>")
        body = client.bodies[-1]
        self.assertIn("<urn:RenameSnapshot>", body)
        self.assertIn("<urn:name>新名 &amp; 说明</urn:name>", body)
        self.assertIn("<urn:description>新描述 &lt;x&gt;</urn:description>", body)
        client.remove_all_snapshots("6", consolidate=True, timeout=77)
        body = client.bodies[-1]
        self.assertIn("RemoveAllSnapshots_Task", body)
        self.assertIn("<urn:consolidate>true</urn:consolidate>", body)
        self.assertEqual(client.waited[-1], ("task-1", 77))
        client.consolidate_vm_disks("6", timeout=55)
        self.assertIn("ConsolidateVMDisks_Task", client.bodies[-1])
        self.assertEqual(client.waited[-1], ("task-1", 55))

    def test_acquire_console_ticket_request(self):
        class TicketClient(RecordingClient):
            def _request(self, body):
                self.bodies.append(body)
                return ET.fromstring(
                    '<AcquireTicketResponse xmlns="urn:vim25"><returnval>'
                    "<ticket>ticket-abc</ticket><port>443</port>"
                    "<url>wss://localhost.localdomain:443/ticket/ticket-abc</url>"
                    "<sslThumbprint>AA</sslThumbprint>"
                    "</returnval></AcquireTicketResponse>"
                )

        client = TicketClient()
        ticket = client.acquire_ticket("6", "webmks")
        body = client.bodies[-1]
        self.assertIn("<urn:AcquireTicket>", body)
        self.assertIn('<urn:_this type="VirtualMachine">6</urn:_this>', body)
        self.assertIn("<urn:ticketType>webmks</urn:ticketType>", body)
        self.assertEqual(ticket["ticket"], "ticket-abc")
        self.assertEqual(ticket["port"], "443")
        self.assertEqual(ticket["url"], "wss://localhost.localdomain:443/ticket/ticket-abc")
        self.assertEqual(ticket["ssl_thumbprint"], "AA")

    def test_wait_task_success_and_error(self):
        client = EsxiClient(
            {
                "host": "192.0.2.10",
                "port": 443,
                "path": "/sdk",
                "username": "root",
                "password": "x",
                "insecure_tls": True,
            }
        )
        states = iter(["queued", "running", "success"])

        def retrieve(type_name, ids, paths):
            state = next(states)
            return {"task-1": {"info.state": val(state)}}

        client.retrieve = retrieve
        with mock.patch("esxi_client.time.sleep", return_value=None):
            client.wait_task("task-1", timeout=1)

        def failed(type_name, ids, paths):
            return {
                "task-1": {
                    "info.state": val("error"),
                    "info.error": ET.fromstring("<val><localizedMessage>磁盘空间不足</localizedMessage></val>"),
                }
            }

        client.retrieve = failed
        with self.assertRaises(EsxiError) as raised:
            client.wait_task("task-1", timeout=1)
        self.assertIn("磁盘空间不足", str(raised.exception))

    def test_vm_lifecycle_request_builders(self):
        client = RecordingClient()
        folder = ("Folder", "ha-folder-vm")
        pool = ("ResourcePool", "ha-root-pool")
        datastore = ("Datastore", "datastore-1")
        network = ("Network", "network-1")
        client.create_vm(
            folder,
            "new vm",
            "ubuntu64Guest",
            2,
            2048,
            20,
            datastore,
            "datastore1",
            network,
            "VM Network",
            True,
            "efi",
            pool,
            "ha-host",
            timeout=123,
        )
        body = client.bodies[-1]
        self.assertIn("CreateVM_Task", body)
        self.assertIn("<urn:name>new vm</urn:name>", body)
        self.assertIn("<urn:guestId>ubuntu64Guest</urn:guestId>", body)
        self.assertIn("<urn:numCPUs>2</urn:numCPUs>", body)
        self.assertIn("<urn:memoryMB>2048</urn:memoryMB>", body)
        self.assertIn("<urn:capacityInKB>20971520</urn:capacityInKB>", body)
        self.assertIn("<urn:vmPathName>[datastore1] new vm</urn:vmPathName>", body)
        self.assertIn("<urn:fileName>[datastore1] new vm/new vm.vmdk</urn:fileName>", body)
        self.assertLess(body.index("<urn:fileName>"), body.index("<urn:datastore type=\"Datastore\">"))
        self.assertIn("<urn:datastore type=\"Datastore\">datastore-1</urn:datastore>", body)
        self.assertIn("<urn:network type=\"Network\">network-1</urn:network>", body)
        self.assertIn("<urn:thinProvisioned>true</urn:thinProvisioned>", body)
        self.assertIn("<urn:firmware>efi</urn:firmware>", body)
        self.assertIn('<urn:pool type="ResourcePool">ha-root-pool</urn:pool>', body)
        self.assertIn('<urn:host type="HostSystem">ha-host</urn:host>', body)
        self.assertEqual(client.waited[-1], ("task-1", 123))

        client.clone_vm("6", folder, "clone-vm", pool, "ha-host", datastore, True, timeout=177)
        body = client.bodies[-1]
        self.assertIn("CloneVM_Task", body)
        self.assertIn('<urn:_this type="VirtualMachine">6</urn:_this>', body)
        self.assertIn("<urn:name>clone-vm</urn:name>", body)
        self.assertIn("<urn:powerOn>true</urn:powerOn>", body)
        self.assertIn("<urn:datastore type=\"Datastore\">datastore-1</urn:datastore>", body)
        self.assertEqual(client.waited[-1], ("task-1", 177))
        client.clone_vm("6", folder, "clone-vm2", pool, "ha-host")
        self.assertNotIn("<urn:datastore", client.bodies[-1])

        client.register_vm(folder, "[datastore1] old/old.vmx", "注册名", pool, "ha-host", timeout=166)
        body = client.bodies[-1]
        self.assertIn("RegisterVM_Task", body)
        self.assertIn("<urn:path>[datastore1] old/old.vmx</urn:path>", body)
        self.assertIn("<urn:name>注册名</urn:name>", body)
        self.assertIn("<urn:asTemplate>false</urn:asTemplate>", body)
        self.assertEqual(client.waited[-1], ("task-1", 166))

        client.unregister_vm("6")
        self.assertIn("<urn:UnregisterVM>", client.bodies[-1])
        client.destroy_vm("6", timeout=155)
        self.assertIn("DestroyVM_Task", client.bodies[-1])
        self.assertEqual(client.waited[-1], ("task-1", 155))
        client.reconfig_vm("6", "<urn:numCPUs>4</urn:numCPUs>", timeout=144)
        body = client.bodies[-1]
        self.assertIn("ReconfigVM_Task", body)
        self.assertIn("<urn:spec><urn:numCPUs>4</urn:numCPUs></urn:spec>", body)
        self.assertEqual(client.waited[-1], ("task-1", 144))


class FakeVmClient:
    def __init__(self, state="poweredOn", tools="guestToolsRunning"):
        self.calls = 0
        self.state = state
        self.tools = tools

    def vm_ids(self):
        return ["6"]

    def retrieve(self, type_name, ids, paths):
        values = {
            "name": val("测试虚拟机"),
            "runtime.powerState": val(self.state),
            "config.hardware.numCPU": val("2"),
            "config.hardware.memoryMB": val("4096"),
            "guest.guestFullName": val("Test OS"),
            "config.guestFullName": val("Test OS"),
            "guest.ipAddress": val("192.0.2.20"),
            "guest.hostName": val("test-vm"),
            "guest.toolsRunningStatus": val(self.tools),
            "config.uuid": val("uuid-1"),
            "config.instanceUuid": val("instance-uuid-1"),
        }
        return {"6": {path: values[path] for path in paths if path in values}}

    def invoke_vm_task(self, *args, **kwargs):
        self.calls += 1
        raise AssertionError("mutation must not be called")

    def invoke_vm_void(self, *args, **kwargs):
        self.calls += 1
        raise AssertionError("mutation must not be called")


class FakeDatastoreClient:
    def __init__(self):
        self.rows = {
            "ds-2": {
                "name": val("datastore1"),
                "summary.type": val("VMFS"),
                "summary.capacity": val(str(2 * 1024 ** 3)),
                "summary.freeSpace": val(str(512 * 1024 ** 2)),
                "summary.accessible": val("true"),
                "summary.url": val("ds:///vmfs/volumes/example-2/"),
            },
            "ds-1": {
                "name": val("NFS-Share"),
                "summary.type": val("NFS"),
                "summary.capacity": val(str(1024 ** 3)),
                "summary.freeSpace": val(str(1024 ** 3)),
                "summary.accessible": val("false"),
                "summary.url": val("ds:///vmfs/volumes/example-1/"),
            },
        }

    def datastore_ids(self):
        return [("Datastore", key) for key in self.rows]

    def retrieve(self, obj_type, ids, paths):
        return {key: {path: self.rows[key][path] for path in paths if path in self.rows[key]} for key in ids}


class ActionSafetyTests(unittest.TestCase):
    def test_confirmation_required_for_power_changes(self):
        client = FakeVmClient()
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_vm_power(
                client,
                {"vm_name": "测试虚拟机", "operation": "强制断电", "confirm": "否"},
                {},
            )
        self.assertEqual(client.calls, 0)

    def test_read_only_status_allowed_without_confirm(self):
        client = FakeVmClient()
        output = esxi_manager.get_vm_power(
            client,
            {"vm_name": "测试虚拟机", "operation": "查看状态", "confirm": "否"},
            {},
        )
        self.assertIn("电源状态: 开机", output)
        self.assertIn("VMware Tools: 运行中", output)
        self.assertEqual(client.calls, 0)

    def test_graceful_operations_require_running_tools(self):
        client = FakeVmClient(tools="guestToolsNotRunning")
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_vm_power(
                client,
                {"vm_name": "测试虚拟机", "operation": "关机", "confirm": "是"},
                {},
            )
        self.assertEqual(client.calls, 0)

    def test_snapshot_changes_require_confirmation(self):
        client = FakeVmClient()
        for operation in ("创建快照", "恢复快照", "删除快照", "全部删除", "编辑快照", "整合快照"):
            with self.assertRaises(esxi_manager.PluginError):
                esxi_manager.get_snapshots(
                    client,
                    {
                        "vm_name": "测试虚拟机",
                        "operation": operation,
                        "snapshot_name": "snap1",
                        "snapshot_description": "",
                        "confirm": "否",
                    },
                    {},
                )
        self.assertEqual(client.calls, 0)

    def test_extended_snapshot_action_flows(self):
        client = mock.Mock()
        client.revert_snapshot.return_value = "task-revert"
        client.remove_snapshot.return_value = "task-delete"
        client.remove_all_snapshots.return_value = "task-delete-all"
        client.consolidate_vm_disks.return_value = "task-consolidate"
        info = {
            "current": "snapshot-1",
            "snapshots": [
                {"ref": "snapshot-1", "id": "1", "name": "旧名", "description": "old", "created": "2026-12-24T01:00:00Z", "state": "poweredOn", "depth": 0},
                {"ref": "snapshot-2", "id": "2", "name": "子快照", "description": "", "created": "2026-12-24T02:00:00Z", "state": "poweredOff", "depth": 1},
            ],
        }
        with mock.patch.object(esxi_manager, "find_vm", return_value={"id": "6", "name": "测试虚拟机"}), mock.patch.object(esxi_manager, "snapshot_info", return_value=info):
            esxi_manager.get_snapshots(client, {"vm_name": "测试虚拟机", "operation": "恢复快照", "snapshot_ref": "snapshot-2", "confirm": "是"}, {})
            client.revert_snapshot.assert_called_with("snapshot-2", 180)

            esxi_manager.get_snapshots(client, {"vm_name": "测试虚拟机", "operation": "删除快照", "snapshot_ref": "snapshot-1", "confirm": "是"}, {})
            client.remove_snapshot.assert_called_with("snapshot-1", remove_children=False, consolidate=True, timeout=180)

            esxi_manager.get_snapshots(client, {"vm_name": "测试虚拟机", "operation": "编辑快照", "snapshot_ref": "snapshot-1", "new_snapshot_name": "新名", "snapshot_description": "新描述", "confirm": "是"}, {})
            client.rename_snapshot.assert_called_with("snapshot-1", "新名", "新描述")

            esxi_manager.get_snapshots(client, {"vm_name": "测试虚拟机", "operation": "全部删除", "confirm": "是"}, {})
            client.remove_all_snapshots.assert_called_with("6", consolidate=True, timeout=180)

            esxi_manager.get_snapshots(client, {"vm_name": "测试虚拟机", "operation": "整合快照", "confirm": "是"}, {})
            client.consolidate_vm_disks.assert_called_with("6", timeout=180)

            out = json.loads(esxi_manager.get_snapshot_data(client, {"vm_name": "测试虚拟机"}, {}))
            self.assertEqual(out["vm_name"], "测试虚拟机")
            self.assertEqual(out["count"], 2)
            self.assertEqual(out["snapshots"][0]["ref"], "snapshot-1")
            self.assertTrue(out["snapshots"][0]["is_current"])

    def test_vm_console_ticket_action(self):
        client = mock.Mock()
        client.acquire_ticket.return_value = {
            "ticket": "ticket-abc",
            "url": "wss://localhost.localdomain:443/ticket/ticket-abc",
            "port": "443",
        }
        row = {
            "id": "6",
            "name": "测试虚拟机",
            "values": {"runtime.powerState": val("poweredOn")},
        }
        with mock.patch.object(esxi_manager, "find_vm", return_value=row):
            output = json.loads(
                esxi_manager.get_vm_console_ticket(
                    client,
                    {"vm_name": "测试虚拟机"},
                    {"host": "192.0.2.10", "port": 443, "insecure_tls": True},
                )
            )
        client.acquire_ticket.assert_called_once_with("6", "webmks")
        self.assertEqual(output["websocket_url"], "wss://192.0.2.10:443/ticket/ticket-abc")
        self.assertEqual(output["protocols"], ["binary"])
        self.assertTrue(output["insecure_tls"])

    def test_vm_console_ticket_requires_running_vm(self):
        client = mock.Mock()
        row = {
            "id": "6",
            "name": "测试虚拟机",
            "values": {"runtime.powerState": val("poweredOff")},
        }
        with mock.patch.object(esxi_manager, "find_vm", return_value=row):
            with self.assertRaises(esxi_manager.PluginError):
                esxi_manager.get_vm_console_ticket(client, {"vm_name": "测试虚拟机"}, {"host": "192.0.2.10"})
        client.acquire_ticket.assert_not_called()

    def test_unknown_vm_returns_plugin_error(self):
        class EmptyClient:
            def vm_ids(self):
                return []

        with self.assertRaises(esxi_manager.PluginError) as raised:
            esxi_manager.find_vm(EmptyClient(), "不存在")
        self.assertIn("未找到", str(raised.exception))

    def test_datastores_json_and_text_output(self):
        client = FakeDatastoreClient()
        payload = json.loads(esxi_manager.get_datastores(client, {"format": "json"}, {}))
        self.assertEqual(payload["summary"]["count"], 2)
        self.assertEqual(payload["summary"]["capacity"], 3 * 1024 ** 3)
        self.assertEqual(payload["summary"]["used"], 1536 * 1024 ** 2)
        self.assertEqual(payload["summary"]["free"], 1536 * 1024 ** 2)
        self.assertEqual(payload["summary"]["used_percent"], 50.0)
        self.assertEqual([item["name"] for item in payload["datastores"]], ["datastore1", "NFS-Share"])
        vmfs, nfs = payload["datastores"]
        self.assertEqual((nfs["type"], nfs["accessible"]), ("NFS", False))
        self.assertEqual((vmfs["capacity"], vmfs["used"], vmfs["used_percent"]), (2 * 1024 ** 3, 1536 * 1024 ** 2, 75.0))
        self.assertTrue(vmfs["url"].startswith("ds:///"))
        text = esxi_manager.get_datastores(client, {}, {})
        self.assertIn("ESXi 数据存储", text)
        self.assertIn("NFS-Share", text)
        self.assertIn("75.0%", text)
        self.assertIn("50.0%", text)

    def test_vm_lifecycle_actions_require_confirmation(self):
        dummy = object()
        for action, params in [
            (esxi_manager.get_create_vm, {"vm_name": "new"}),
            (esxi_manager.get_clone_vm, {"source_vm": "src"}),
            (esxi_manager.get_reconfigure_vm, {"vm_name": "vm"}),
            (esxi_manager.get_register_vm, {"vmx_path": "[ds] x/x.vmx"}),
            (esxi_manager.get_unregister_vm, {"vm_name": "vm"}),
            (esxi_manager.get_delete_vm, {"vm_name": "vm"}),
        ]:
            with self.assertRaises(esxi_manager.PluginError):
                action(dummy, dict(params, confirm="否"), {})

    def test_create_rejects_existing_name(self):
        client = FakeVmClient()
        with self.assertRaises(esxi_manager.PluginError) as raised:
            esxi_manager.get_create_vm(
                client,
                {"vm_name": "测试虚拟机", "guest_id": "ubuntu64Guest", "confirm": "是"},
                {},
            )
        self.assertIn("已存在同名虚拟机", str(raised.exception))
        self.assertEqual(client.calls, 0)

    def test_clone_and_reconfigure_require_powered_off(self):
        client = FakeVmClient(state="poweredOn")
        with self.assertRaises(esxi_manager.PluginError) as raised:
            esxi_manager.get_clone_vm(
                client,
                {"source_vm": "测试虚拟机", "new_vm_name": "clone-vm", "confirm": "是"},
                {},
            )
        self.assertIn("关闭源虚拟机", str(raised.exception))
        with self.assertRaises(esxi_manager.PluginError) as raised:
            esxi_manager.get_reconfigure_vm(
                client,
                {"vm_name": "测试虚拟机", "cpu": "4", "confirm": "是"},
                {},
            )
        self.assertIn("请先关闭虚拟机", str(raised.exception))
        self.assertEqual(client.calls, 0)

    def test_validate_vm_name(self):
        self.assertEqual(esxi_manager.validate_vm_name("新 虚拟机"), "新 虚拟机")
        for name in ["", "a/b", "a\\b", "[bad]"]:
            with self.assertRaises(esxi_manager.PluginError):
                esxi_manager.validate_vm_name(name)


class ManifestTests(unittest.TestCase):
    def test_manifest_actions_match_implementation(self):
        manifest = json.loads((PLUGIN_ROOT / "plugin.json").read_text(encoding="utf-8"))
        self.assertEqual(manifest["id"], "esxi-manager")
        self.assertEqual(manifest["type"], "local")
        actions = {action["args"][0]: action for action in manifest["actions"]}
        self.assertEqual(set(actions), set(esxi_manager.ACTIONS))
        for action in manifest["actions"]:
            self.assertEqual(action["entry"], "bin/esxi_manager.py")
            self.assertTrue((PLUGIN_ROOT / action["entry"]).is_file())
        keys = {field["key"] for field in actions["vm_power"]["fields"]}
        self.assertEqual(keys, {"vm_name", "operation", "confirm", "target_host"})
        for action_id, action in actions.items():
            if action_id == "host_list":
                self.assertEqual(action["fields"], [])
            else:
                self.assertIn("target_host", {field["key"] for field in action["fields"]})


if __name__ == "__main__":
    unittest.main()
