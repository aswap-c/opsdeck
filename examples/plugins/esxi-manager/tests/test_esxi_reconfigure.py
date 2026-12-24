#!/usr/bin/env python3
"""Offline tests for edit-settings hardware reconfiguration XML generation."""

import json
import sys
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path

PLUGIN_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(PLUGIN_ROOT / "bin"))

import esxi_manager  # noqa: E402

NS = 'xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"'
DEVICES = (
    '<config.hardware.device %s>'
    '<VirtualLsiLogicSASController xsi:type="VirtualLsiLogicSASController"><key>1000</key><busNumber>0</busNumber><sharedBus>noSharing</sharedBus><deviceInfo><label>SCSI controller 0</label></deviceInfo></VirtualLsiLogicSASController>'
    '<VirtualAHCIController xsi:type="VirtualAHCIController"><key>15000</key><busNumber>0</busNumber><deviceInfo><label>SATA controller 0</label></deviceInfo></VirtualAHCIController>'
    '<VirtualUSBXHCIController xsi:type="VirtualUSBXHCIController"><key>14000</key><busNumber>0</busNumber><autoConnectDevices>false</autoConnectDevices><deviceInfo><label>USB xHCI controller</label></deviceInfo></VirtualUSBXHCIController>'
    '<VirtualDisk xsi:type="VirtualDisk"><key>2000</key><controllerKey>1000</controllerKey><unitNumber>0</unitNumber><capacityInKB>83886080</capacityInKB><backing xsi:type="VirtualDiskFlatVer2BackingInfo"><fileName>[2TDiskHDD] vm/vm.vmdk</fileName></backing><deviceInfo><label>Hard disk 1</label></deviceInfo></VirtualDisk>'
    '<VirtualE1000e xsi:type="VirtualE1000e"><key>4000</key><backing xsi:type="VirtualEthernetCardNetworkBackingInfo"><deviceName>VM Network</deviceName></backing><connectable><connected>true</connected><startConnected>true</startConnected></connectable><deviceInfo><label>Network adapter 1</label></deviceInfo></VirtualE1000e>'
    '<VirtualCdrom xsi:type="VirtualCdrom"><key>16000</key><controllerKey>15000</controllerKey><unitNumber>0</unitNumber><backing xsi:type="VirtualCdromIsoBackingInfo"><fileName>[2TDiskHDD] ISO/old.iso</fileName></backing><connectable><connected>true</connected></connectable><deviceInfo><label>CD/DVD drive 1</label></deviceInfo></VirtualCdrom>'
    '<VirtualMachineVideoCard xsi:type="VirtualMachineVideoCard"><key>500</key><numDisplays>1</numDisplays><useAutoDetect>true</useAutoDetect><videoRamSizeInKB>16384</videoRamSizeInKB></VirtualMachineVideoCard>'
    "</config.hardware.device>"
) % NS


def val(text):
    return ET.fromstring("<val>%s</val>" % text)


class EditClient:
    def __init__(self, state="poweredOff"):
        self.spec = None
        self.state = state

    def vm_ids(self):
        return ["9"]

    def network_ids(self):
        return [("Network", "net-1")]

    def datastore_ids(self):
        return [("Datastore", "ds-1")]

    def retrieve(self, obj_type, ids, paths):
        if obj_type == "Network":
            return {"net-1": {"name": val("biz-win")}}
        if obj_type == "Datastore":
            return {"ds-1": {"name": val("2TDiskHDD")}}
        if obj_type == "VirtualMachine":
            values = {
                "name": val("vm"),
                "runtime.powerState": val(self.state),
                "config.hardware.numCPU": val("2"),
                "config.hardware.memoryMB": val("4096"),
                "guest.guestFullName": val("Test OS"),
                "config.guestFullName": val("Test OS"),
                "guest.ipAddress": val(""),
                "guest.hostName": val(""),
                "guest.toolsRunningStatus": val(""),
                "config.uuid": val("u"),
                "config.instanceUuid": val("iu"),
            }
            out = {path: values[path] for path in paths if path in values}
            if "config.hardware.device" in paths:
                out["config.hardware.device"] = ET.fromstring(DEVICES)
            return {"9": out}
        raise KeyError((obj_type, paths))

    def reconfig_vm(self, vm_id, spec, timeout=180):
        self.spec = spec
        return "task-1"


def run(hardware_changes, state="poweredOff"):
    client = EditClient(state)
    output = esxi_manager.get_reconfigure_vm(
        client,
        {"vm_name": "vm", "hardware_json": json.dumps(hardware_changes), "confirm": "是"},
        {},
    )
    return client, output


class HardwareEditTests(unittest.TestCase):
    def test_controller_network_cdrom_and_video_edit(self):
        client, output = run(
            [
                {"kind": "controller", "key": "1000", "type": "ParaVirtualSCSIController"},
                {"kind": "controller", "key": "14000", "type": "VirtualUSBController"},
                {"kind": "nic", "key": "4000", "network": "biz-win", "connected": False},
                {"kind": "cdrom", "key": "16000", "iso": "[2TDiskHDD] ISO/new.iso"},
                {"kind": "video", "key": "500", "auto_detect": False, "num_displays": 2, "video_ram_mb": 32},
            ]
        )
        spec = client.spec
        self.assertIn('<urn:device xsi:type="urn:ParaVirtualSCSIController"><urn:key>1000</urn:key><urn:busNumber>0</urn:busNumber><urn:sharedBus>noSharing</urn:sharedBus></urn:device>', spec)
        self.assertIn('<urn:device xsi:type="urn:VirtualUSBController"><urn:key>14000</urn:key>', spec)
        self.assertIn("<urn:deviceName>biz-win</urn:deviceName><urn:network type=\"Network\">net-1</urn:network>", spec)
        self.assertIn("<urn:connected>false</urn:connected><urn:startConnected>false</urn:startConnected>", spec)
        self.assertIn("<urn:fileName>[2TDiskHDD] ISO/new.iso</urn:fileName>", spec)
        self.assertIn("<urn:useAutoDetect>false</urn:useAutoDetect><urn:numDisplays>2</urn:numDisplays><urn:videoRamSizeInKB>32768</urn:videoRamSizeInKB>", spec)
        self.assertIn("显卡: 自定义（2 个显示器，32 MB 显存）", output)

    def test_cdrom_client_mode_and_video_default(self):
        client, _ = run(
            [
                {"kind": "cdrom", "key": "16000", "mode": "client"},
                {"kind": "video", "key": "500", "auto_detect": True},
            ]
        )
        self.assertIn('<urn:backing xsi:type="urn:VirtualCdromRemotePassthroughBackingInfo">', client.spec)
        self.assertIn("<urn:useAutoDetect>true</urn:useAutoDetect>", client.spec)

    def test_remove_controller_with_attached_disk_rejected(self):
        with self.assertRaises(esxi_manager.PluginError) as raised:
            run([{"op": "remove", "key": "1000"}])
        self.assertIn("Hard disk 1", str(raised.exception))

    def test_remove_child_and_controller_together(self):
        client, output = run(
            [
                {"op": "remove", "key": "1000"},
                {"op": "remove", "key": "2000"},
                {"op": "remove", "key": "4000"},
            ]
        )
        self.assertLess(client.spec.index('<urn:key>2000</urn:key>'), client.spec.index('<urn:key>1000</urn:key>'))
        self.assertIn("<urn:operation>remove</urn:operation>", client.spec)
        self.assertIn("VMDK 文件保留在数据存储", output)

    def test_cannot_edit_and_remove_same_device(self):
        with self.assertRaises(esxi_manager.PluginError):
            run(
                [
                    {"op": "remove", "key": "4000"},
                    {"kind": "nic", "key": "4000", "network": "biz-win"},
                ]
            )

    def test_hot_hardware_changes_attempted_when_powered_on(self):
        client, output = run([{"op": "remove", "key": "4000"}], state="poweredOn")
        self.assertIn("<urn:operation>remove</urn:operation>", client.spec)
        self.assertIn("<urn:key>4000</urn:key>", client.spec)
        self.assertIn("电源状态: 开机", output)
        other, _ = run([{"kind": "nic", "key": "4000", "connected": False, "network": "biz-win"}], state="poweredOn")
        self.assertIn("<urn:connected>false</urn:connected>", other.spec)
        self.assertIn("<urn:deviceName>biz-win</urn:deviceName>", other.spec)

    def test_cpu_or_memory_change_still_requires_power_off(self):
        for params in ({"cpu": "4"}, {"memory_mb": "8192"}):
            client = EditClient("poweredOn")
            full = {"vm_name": "vm", "confirm": "是"}
            full.update(params)
            with self.assertRaises(esxi_manager.PluginError) as raised:
                esxi_manager.get_reconfigure_vm(client, full, {})
            self.assertIn("请先关闭虚拟机", str(raised.exception))
            self.assertIsNone(client.spec)


if __name__ == "__main__":
    unittest.main()
