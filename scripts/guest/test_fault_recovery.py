"""Check the fault review's rejection paths without devices or guest privileges."""
import hashlib
from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock, patch

import fault_recovery as fault


class GuardTests(unittest.TestCase):
    def setUp(self):
        self.command = self.enterContext(patch.object(fault, "run"))
        self.disk = self.enterContext(patch.object(fault, "Disk"))
        self.enterContext(patch.object(fault, "mount"))
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.enterContext(patch.object(fault, "ROOT", self.root))

    def test_refuse_arbitrary_cases_before_preflight(self):
        with patch.object(fault, "preflight") as preflight:
            for args in ([], ["unknown"], ["full", "extra"]):
                with patch.object(fault.sys, "argv", ["review", *args]), self.assertRaises(RuntimeError):
                    fault.main()
            preflight.assert_not_called()

    def test_refuse_existing_data_and_redirected_mounts_before_allocation(self):
        empty = self.root / "empty"
        empty.mkdir()
        link = self.root / "link"
        link.symlink_to(empty)
        occupied = self.root / "occupied"
        occupied.mkdir()
        (occupied / "file").touch()
        for path in (link, occupied, self.root.parent):
            with self.subTest(path=path.name), self.assertRaises(RuntimeError):
                fault.volume("A", path)
        self.disk.assert_not_called()
        self.command.assert_not_called()

    def test_refuse_wrong_binding_or_size_before_unmount(self):
        disk = Mock(size=32 * fault.MIB)
        disk.check.return_value = "/dev/loop1"
        for fs, blocks in (("/dev/loop2 ext4", 8000), ("/dev/loop1 ext4", 8193)):
            self.command.return_value = fs
            stats = Mock(f_blocks=blocks, f_frsize=4096)
            with patch.object(fault.os, "statvfs", return_value=stats), self.assertRaises(RuntimeError):
                fault.unplug(disk, self.root)
            disk.detach.assert_not_called()
        self.assertTrue(all(call.args[0] == "findmnt" for call in self.command.call_args_list))
        with patch.object(fault.os, "statvfs", return_value=Mock(f_blocks=8192, f_frsize=4096)):
            fault.unplug(disk, self.root)
        disk.detach.assert_called_once_with()

    def test_detect_lost_writes_and_changed_metadata(self):
        path = self.root / "sample"
        expected = {path.name: hashlib.sha256(b"seed").hexdigest()}
        info = Mock(st_uid=0, st_gid=0, st_mode=0o100640)
        self.enterContext(patch.object(Path, "lstat", return_value=info))
        self.enterContext(patch.object(fault.os, "posix_fadvise", create=True))
        self.enterContext(patch.object(fault.os, "POSIX_FADV_DONTNEED", create=True))
        self.enterContext(patch("builtins.print"))
        with self.assertRaises(RuntimeError):
            fault.check_data(self.root, expected)
        path.write_bytes(b"seed")
        fault.check_data(self.root, expected)
        for field, value in (("st_uid", 1), ("st_gid", 1), ("st_mode", 0o100644)):
            with patch.object(info, field, value), self.assertRaises(RuntimeError):
                fault.check_data(self.root, expected)
        path.write_bytes(b"edit")
        with self.assertRaises(RuntimeError):
            fault.check_data(self.root, expected)

    def test_skip_is_not_evidence(self):
        with patch.object(fault.subprocess, "Popen") as start, patch("builtins.print"):
            child = start.return_value.__enter__.return_value
            child.wait.return_value = 0
            child.stdout = ["--- SKIP: TestFaultFullMove (0.00s)\n", "PASS\n"]
            with self.assertRaisesRegex(RuntimeError, "failed or skipped"):
                fault.run_test("full", "TestFaultFullMove")
