#!/usr/bin/env python3
"""Offline tests for datastore file browsing and management actions."""

import json
import sys
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path

PLUGIN_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(PLUGIN_ROOT / "bin"))

import esxi_manager  # noqa: E402
from esxi_client import EsxiClient  # noqa: E402

XSI = "{http://www.w3.org/2001/XMLSchema-instance}"


def val(text):
    return ET.fromstring("<val>%s</val>" % text)


class FakeDatastoreClient:
    def __init__(self):
        self.created = []
        self.deleted = []
        self.moved = []
        self.search_calls = []
        self.entries = [
            {"name": ".sdd.sf", "kind": "folder", "xsi_type": "FolderFileInfo", "size": 69632, "modified": "2026-01-01T00:00:00Z"},
            {"name": "z-file.iso", "kind": "file", "xsi_type": "IsoImageFileInfo", "size": 2048, "modified": "2026-01-02T00:00:00Z"},
            {"name": "ISO", "kind": "folder", "xsi_type": "FolderFileInfo", "size": 73728, "modified": "2026-01-03T00:00:00Z"},
        ]

    def datastore_ids(self):
        return [("Datastore", "ds1"), ("Datastore", "ds2")]

    def retrieve(self, typ, ids, paths):
        if typ == "Datastore":
            return {"ds1": {"name": val("datastore1")}, "ds2": {"name": val("2TDiskHDD")}}
        raise AssertionError((typ, ids, paths))

    def datastore_search(self, datastore_name, path=""):
        self.search_calls.append((datastore_name, path))
        return list(self.entries)

    def datastore_make_directory(self, path):
        self.created.append(path)

    def datastore_delete(self, path):
        self.deleted.append(path)

    def datastore_move(self, source_path, destination_path, force=False):
        self.moved.append((source_path, destination_path, force))


class DatastoreActionTests(unittest.TestCase):
    def test_browse_filters_hidden_and_sorts_folders_first(self):
        client = FakeDatastoreClient()
        output = esxi_manager.get_datastore_browse(client, {"datastore": "datastore1", "path": "/ISO/"}, {})
        data = json.loads(output)
        self.assertEqual((data["datastore"], data["path"]), ("datastore1", "ISO"))
        self.assertEqual([item["name"] for item in data["entries"]], ["ISO", "z-file.iso"])
        self.assertEqual(data["entries"][0]["path"], "ISO/ISO")
        self.assertEqual(data["entries"][0]["kind"], "folder")
        self.assertEqual(data["entries"][0]["type_label"], "文件夹")
        self.assertEqual(data["entries"][1]["type_label"], "ISO 镜像")
        self.assertEqual(data["entries"][1]["size"], 2048)
        self.assertEqual(client.search_calls, [("datastore1", "ISO")])

    def test_browse_normalizes_and_rejects_unsafe_paths(self):
        client = FakeDatastoreClient()
        esxi_manager.get_datastore_browse(client, {"datastore": "datastore1", "path": "//ISO/./"}, {})
        self.assertEqual(client.search_calls[-1], ("datastore1", "ISO"))
        for path in ("../etc", "ISO/../secret", ".sdd.sf", "ISO/.fbb.sf", "a\\b"):
            with self.assertRaises(esxi_manager.PluginError):
                esxi_manager.get_datastore_browse(client, {"datastore": "datastore1", "path": path}, {})

    def test_mkdir_requires_confirm_and_validates_name(self):
        client = FakeDatastoreClient()
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastore_mkdir(client, {"datastore": "datastore1", "name": "备份"}, {})
        self.assertEqual(client.created, [])
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastore_mkdir(client, {"datastore": "datastore1", "path": "ISO", "name": "../x", "confirm": "是"}, {})
        output = esxi_manager.get_datastore_mkdir(
            client, {"datastore": "datastore1", "path": "ISO", "name": "备份", "confirm": "是"}, {}
        )
        self.assertIn("已创建文件夹", output)
        self.assertEqual(client.created, ["[datastore1] ISO/备份"])

    def test_delete_rejects_root_and_requires_confirm(self):
        client = FakeDatastoreClient()
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastore_delete(client, {"datastore": "datastore1", "path": "ISO/old.iso"}, {})
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastore_delete(client, {"datastore": "datastore1", "path": "", "confirm": "是"}, {})
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastore_delete(client, {"datastore": "datastore1", "path": ".sdd.sf", "confirm": "是"}, {})
        output = esxi_manager.get_datastore_delete(
            client, {"datastore": "datastore1", "path": "/ISO/old.iso", "confirm": "是"}, {}
        )
        self.assertIn("已删除", output)
        self.assertEqual(client.deleted, ["[datastore1] ISO/old.iso"])

    def test_move_rename_and_cross_datastore(self):
        client = FakeDatastoreClient()
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastore_move(
                client,
                {
                    "source_datastore": "datastore1", "source_path": "ISO/a.iso",
                    "dest_path": "ISO", "new_name": "a.iso", "confirm": "是",
                },
                {},
            )
        output = esxi_manager.get_datastore_move(
            client,
            {
                "source_datastore": "datastore1",
                "source_path": "ISO/a.iso",
                "dest_datastore": "datastore1",
                "dest_path": "ISO",
                "new_name": "b.iso",
                "confirm": "是",
            },
            {},
        )
        self.assertIn("→", output)
        self.assertEqual(client.moved[-1], ("[datastore1] ISO/a.iso", "[datastore1] ISO/b.iso", False))
        esxi_manager.get_datastore_move(
            client,
            {
                "source_datastore": "datastore1",
                "source_path": "ISO/b.iso",
                "dest_datastore": "2TDiskHDD",
                "dest_path": "archive/2026",
                "new_name": "b.iso",
                "confirm": "是",
            },
            {},
        )
        self.assertEqual(client.moved[-1], ("[datastore1] ISO/b.iso", "[2TDiskHDD] archive/2026/b.iso", False))
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastore_move(
                client,
                {
                    "source_datastore": "datastore1",
                    "source_path": "ISO/b.iso",
                    "dest_datastore": "2TDiskHDD",
                    "dest_path": "archive",
                    "new_name": "bad/name.iso",
                    "confirm": "是",
                },
                {},
            )


    def test_consolidated_datastores_action_dispatches_operations(self):
        client = FakeDatastoreClient()
        data = json.loads(esxi_manager.get_datastores(client, {"operation": "browse", "datastore": "datastore1"}, {}))
        self.assertEqual([item["name"] for item in data["entries"]], ["ISO", "z-file.iso"])
        esxi_manager.get_datastores(
            client,
            {"operation": "mkdir", "datastore": "datastore1", "name": "新目录", "confirm": "是"},
            {},
        )
        self.assertEqual(client.created[-1], "[datastore1] 新目录")
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastores(client, {"operation": "unknown"}, {})
        with self.assertRaises(esxi_manager.PluginError):
            esxi_manager.get_datastores(client, {"operation": "delete", "datastore": "datastore1", "path": "ISO/x.iso"}, {})


class DatastoreSoapTests(unittest.TestCase):
    def make_client(self):
        client = EsxiClient({"host": "192.0.2.1", "port": 443, "path": "/sdk", "username": "root", "password": "x"})
        return client

    def test_datastore_search_parses_task_result(self):
        client = self.make_client()
        client.host_ids = lambda: ["ha-host"]
        client._request = lambda body: val("<returnval>task-search</returnval>")
        client.wait_task = lambda task_id, timeout=120: None
        result_xml = val(
            '<folderPath>[datastore1] ISO</folderPath>'
            '<file xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:type="FolderFileInfo">'
            '<path>sub</path><fileSize>73728</fileSize><modification>2026-01-01T00:00:00Z</modification></file>'
            '<file xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:type="IsoImageFileInfo">'
            '<path>a.iso</path><fileSize>2048</fileSize><modification>2026-01-02T00:00:00Z</modification></file>'
        )
        def retrieve(obj_type, ids, paths):
            if obj_type == "HostSystem":
                return {"ha-host": {"datastoreBrowser": val('<ManagedObjectReference type="HostDatastoreBrowser">browser-1</ManagedObjectReference>')}}
            if obj_type == "Task":
                return {"task-search": {"info.result": result_xml}}
            raise AssertionError((obj_type, ids, paths))
        client.retrieve = retrieve
        entries = client.datastore_search("datastore1", "ISO")
        self.assertEqual(len(entries), 2)
        self.assertEqual((entries[0]["name"], entries[0]["kind"]), ("sub", "folder"))
        self.assertEqual((entries[1]["name"], entries[1]["kind"], entries[1]["size"]), ("a.iso", "file", 2048))

    def test_file_manager_requests_use_datastore_paths(self):
        client = self.make_client()
        client._file_manager = "ha-fileManager"
        calls = []
        def request(body, allow_empty=False):
            calls.append((body, allow_empty))
            return val("<returnval>task-file</returnval>")
        client._request = request
        client.wait_task = lambda task_id, timeout=120: None
        client.datastore_make_directory("[datastore1] ISO/备份")
        self.assertTrue(calls[-1][1])
        self.assertIn("MakeDirectory", calls[-1][0])
        self.assertIn("<urn:name>[datastore1] ISO/备份</urn:name>", calls[-1][0])
        self.assertEqual(client.datastore_delete("[datastore1] ISO/a.iso"), "task-file")
        self.assertIn("DeleteDatastoreFile_Task", calls[-1][0])
        self.assertIn("<urn:force>true</urn:force>", calls[-1][0])
        self.assertEqual(client.datastore_move("[datastore1] ISO/a.iso", "[2TDiskHDD] archive/b.iso"), "task-file")
        self.assertIn("MoveDatastoreFile_Task", calls[-1][0])
        self.assertIn("<urn:sourceName>[datastore1] ISO/a.iso</urn:sourceName>", calls[-1][0])
        self.assertIn("<urn:destinationName>[2TDiskHDD] archive/b.iso</urn:destinationName>", calls[-1][0])
        self.assertIn("<urn:force>false</urn:force>", calls[-1][0])


if __name__ == "__main__":
    unittest.main()
