"""Host-side guards. No mount, guest, disk or privileged operation."""
import hashlib
import json
from pathlib import Path
import runpy
import subprocess
import unittest
from unittest.mock import Mock, call, patch

HERE = Path(__file__).resolve().parent
updates = runpy.run_path(str(HERE.parent / "updates.py"))
review = runpy.run_path(str(HERE / "review.py"), init_globals={"updates": updates})
Deployment = review["Deployment"]

ROLES = ["vda:rmb-data:1:65536", "vdb:source-A:0:98304", "vdc:source-B:0:131072",
         "vdd:source-C:0:163840", "vde:source-D:0:163840"]


def classify(*roles):
    # Source only the pure role matcher. Never call identify or mount devices.
    match = 'set -eu; . "$1"; shift; family=source; members "$@"; echo "$a $b $c $spare $vault"'
    return subprocess.run(["sh", "-c", match, "roles", str(HERE / "init"), *roles],
                          capture_output=True, timeout=3, text=True)


class TestDeployment(unittest.TestCase):
    def test_documented_fixture_lengths_and_hashes(self):
        boot = runpy.run_path(str(HERE.parent / "check.py"))
        guide = (HERE.parents[3] / "docs/development/home-server.md").read_text()
        for name, data in [("client.bin", boot["SAMPLE"]), ("web.bin", review["WEB"]),
                           ("journal.json", boot["LEDGER"]), ("after.txt", review["AFTER"])]:
            row, = (line for line in guide.splitlines() if line.startswith(f"| `{name}` |"))
            self.assertIn(f"| {len(data)} | `{hashlib.sha256(data).hexdigest()}` |", row)

    def test_device_roles_do_not_depend_on_probe_order(self):
        for suffix, expected in (([], "none"), (["vdf:rmb-vault:1:65536"], "read"),
                                 (["vdf:rmb-vault:0:65536"], "save")):
            result = classify(*reversed(ROLES + suffix))
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(result.stdout.strip(), "/dev/vdb /dev/vdc /dev/vdd /dev/vde " + expected)

    def test_invalid_fixtures_stop_before_mutation(self):
        for roles in [ROLES[1:], ROLES + ROLES[-1:], ROLES + ["vdx:unknown"],
                      ["vda:rmb-data:0:65536", *ROLES[1:]], [*ROLES[:-1], "vde:source-C:0:163840"],
                      [*ROLES[:-1], "vde:clean-D:0:163840"], [*ROLES[:-1], "vde:source-D:0:42"]]:
            with self.subTest(roles=roles):
                self.assertNotEqual(classify(*roles).returncode, 0)

    def test_backup_attaches_only_for_checkpoint_and_restore(self):
        checks = Deployment(True)
        for checks.round in range(3):
            self.assertNotIn("vault", " ".join(checks.disks(None)))
        checks.round = 0
        occupied = " ".join(checks.disks("occupied"))
        self.assertNotIn("source-A.img", occupied)
        self.assertIn("file=occupied.img", occupied)
        checks.round = 3
        self.assertNotIn("vault", " ".join(checks.disks("trial")))
        self.assertIn("file=vault.img,format=raw,readonly=off", " ".join(checks.disks(None)))
        checks.round = 4
        restored = " ".join(checks.disks(None))
        self.assertNotIn("state.img", restored)
        self.assertNotIn("source-", restored)
        self.assertIn("file=vault.img,format=raw,readonly=on", restored)
        self.assertIn("file=clean.img", restored)
        self.assertEqual(restored.count("file=clean-"), 4)
        with self.assertRaises(AssertionError):
            review["disk_args"](True, True)

    def test_only_one_normal_update_and_one_recovery_without_reinstallation(self):
        checks = Deployment(True)
        self.assertEqual(checks.recover_rounds, (3,))
        for i, current, target in [(0, 1, None), (1, 1, 2), (2, 2, 3), (3, 2, None), (4, 2, None)]:
            checks.round = i
            self.assertEqual(checks.current(), f"0.0.{current}")
            self.assertEqual(checks.target(), target)
        for invalid in ({"failed": "0.0.3", "interrupted": False},
                        {"failed": "0.0.2", "interrupted": True}):
            with self.assertRaises(AssertionError):
                checks.release(None, invalid)

    def test_changed_smb_content_or_bad_checkpoint_is_a_failure(self):
        checks = Deployment(True)
        checks.channel(lambda marker: marker + "0" * 64, lambda _: None)
        with self.assertRaises(AssertionError):
            checks.command("verify")
        checks.round = 3
        checks.channel(lambda _: "bad  /vault/snapshot.tar", lambda _: None)
        with self.assertRaises(AssertionError):
            checks.finish()
        digest = hashlib.sha256(b"example").hexdigest()
        checks.channel(lambda _: digest + "  /vault/snapshot.tar", lambda _: None)
        checks.finish()
        self.assertEqual(checks.seal, digest)

    def test_busy_writer_retries_only_metadata_and_has_a_deadline(self):
        request = Mock(side_effect=['{"code":"CONFLICT"}', '{"name":"client.bin"}'])
        review["await_close"](request, "client.bin")
        lookup = call("GET", review["FILES"] + "client.bin", expected=(200, 409))
        self.assertEqual(request.call_args_list, [lookup, lookup])
        request = Mock(return_value='{"code":"CONFLICT"}')
        with patch("time.monotonic", side_effect=[0, 3]), self.assertRaisesRegex(AssertionError, "remained open"):
            review["await_close"](request, "client.bin")
        self.assertEqual(request.call_args_list, [lookup])

    def test_unrelated_or_stale_monitor_is_not_evidence(self):
        for source, stale in [("boot", False), ("pool", True)]:
            result = {"source": source, "checks": [{"resource": "drive", "level": "ok", "stale": stale}]}
            with self.assertRaises(AssertionError):
                review["levels"](lambda *_: json.dumps(result))
