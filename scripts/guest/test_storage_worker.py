"""Approval boundaries without privileges, block devices or a running guest."""
import unittest
from unittest.mock import Mock, patch

import storage_worker as worker


class ReviewTests(unittest.TestCase):
    def setUp(self):
        self.pool = pool = worker.Pool.__new__(worker.Pool)
        pool.pending, pool.members, pool.phase = {}, [], "ready"
        self.disk = Mock(size=896, writes=Mock(return_value=0))
        pool.drives = {"D-123456": self.disk}
        pool.component, pool.offset = 511, 1
        pool.snapshot = Mock(return_value=1)
        pool.baseline = 1
        pool.view = Mock(return_value={})
        self.fields = {"degraded": "0", "sync_action": "idle", "reshape_position": "none"}
        self.enterContext(patch.object(worker, "field", self.fields.__getitem__))
        self.command = self.enterContext(patch.object(worker, "run", return_value=""))
        self.thread = self.enterContext(patch.object(worker, "Thread"))
        self.clock = self.enterContext(patch.object(worker, "monotonic", return_value=0))
        self.req = dict(actor="robin", session="a" * 64, policy=1, expires=worker.time() + 300,
                        action="review", input=dict(target="D-123456"))
        approval = pool.request(self.req)
        self.req.update(action="confirm", input=dict(target="D-123456", token=approval["token"], acknowledge=True))

    def test_consumed_once_and_bound_to_session(self):
        other = dict(self.req, session="b" * 64)
        self.assertEqual(self.pool.request(other)["code"], "REVIEW_EXPIRED")
        self.pool.request(self.req)
        self.thread.return_value.start.assert_called_once()
        self.assertEqual(self.pool.request(self.req)["code"], "REVIEW_EXPIRED")

    def test_recheck_expiry_after_inspection(self):
        self.clock.side_effect = [119, 120]
        self.assertEqual(self.pool.request(self.req)["code"], "REVIEW_EXPIRED")
        self.thread.assert_not_called()

    def test_reduced_protection(self):
        self.fields["degraded"] = "1"
        self.assertEqual(worker.health(), "reduced")
        self.assertEqual(self.pool.request(self.req)["code"], "STORAGE_CHANGED")
        self.thread.assert_not_called()

    def test_changed_disk_or_signature_invalidates_review(self):
        for change in ("counter", "signature"):
            with self.subTest(change=change):
                approval = self.pool.request(dict(self.req, action="review"))
                self.req["input"]["token"] = approval["token"]
                self.disk.writes.return_value = int(change == "counter")
                self.command.return_value = "ext4" if change == "signature" else ""
                self.assertEqual(self.pool.request(self.req)["code"], "STORAGE_CHANGED")
                self.disk.writes.return_value, self.command.return_value = 0, ""
                self.assertEqual(self.pool.request(self.req)["code"], "REVIEW_EXPIRED")
        self.thread.assert_not_called()
