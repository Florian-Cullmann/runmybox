"""Run with unittest discovery in this directory. No daemon or network required."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock, call, patch

import run as review


class ReferenceTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.enterContext(patch.object(review, "BASE", self.root))
        self.enterContext(patch.object(review, "IMAGES", self.root / "images"))

    def test_refuse_wrong_host_before_preparation(self):
        with patch.object(review.socket, "gethostname", return_value="other"), \
                patch.object(review, "process") as process, self.assertRaises(RuntimeError):
            review.review(False)
        process.assert_not_called()

    def test_wait_for_desktop_listener_only(self):
        request = Mock(side_effect=[ConnectionRefusedError, b"ready"])
        with patch.object(review.time, "sleep"):
            self.assertEqual(review.login_page(request), "ready")
            self.assertEqual(request.call_args_list, [call("GET", 200, "/login")] * 2)
            failed = Mock(side_effect=ConnectionRefusedError)
            with self.assertRaises(ConnectionRefusedError):
                review.login_page(failed)
            self.assertEqual(failed.call_count, 100)
            tls_error = Mock(side_effect=review.ssl.SSLCertVerificationError)
            with self.assertRaises(review.ssl.SSLCertVerificationError):
                review.login_page(tls_error)
            tls_error.assert_called_once()

    def test_only_the_expected_slots_and_mounts_are_exposed(self):
        for app in review.APPS:
            for trial in (False, True):
                with self.subTest(app=app, trial=trial):
                    folder = review.IMAGES / (app if trial else app + "-base")
                    folder.mkdir(parents=True)
                    image = "sha256:" + ("a" if trial else "b") * 64
                    (folder / "manifest.json").write_text(json.dumps({"config": {"digest": image}}))
                    args = review.definition(app, trial)
                    self.assertIn(image, args)
                    self.assertIn("--pull=never", args)
                    self.assertIn("--cap-drop=ALL", args)
                    self.assertIn("--security-opt=no-new-privileges", args)
                    self.assertEqual(args[args.index("--network") + 1], app)
                    for word in ("--privileged", "--device", "--publish", "NET_ADMIN", "docker.sock", "unrelated"):
                        self.assertNotIn(word, " ".join(args))
                    mounts = [args[i + 1] for i, value in enumerate(args) if value == "--mount"]
                    target = "/etc/pihole" if app == "pihole" else "/config"
                    slot = "trial" if trial else "state"
                    expected = [f"type=bind,src={self.root}/{app}/{slot},dst={target}"]
                    if app == "pihole":
                        expected.append(f"type=bind,src={self.root}/webpass,dst=/run/secrets/webpass,readonly")
                        self.assertEqual([arg.partition("=")[2] for arg in args
                                          if arg.startswith("WEBPASSWORD_FILE=")], ["webpass"])
                        self.assertIn("FTLCONF_dhcp_active=false", args)
                        self.assertFalse(any("password=" in arg.lower() for arg in args))
                    else:
                        self.assertNotEqual(args[args.index("--user") + 1].split(":")[0], "0")
                        if app == "jellyfin":
                            cache = "trial-cache" if trial else "cache"
                            expected += [f"type=bind,src={self.root}/media,dst=/media,readonly",
                                         f"type=bind,src={self.root}/jellyfin/{cache},dst=/cache"]
                    self.assertCountEqual(mounts, expected)

    def test_reject_empty_occupied_and_linked_state(self):
        source, candidate = self.root / "original", self.root / "trial"
        source.mkdir()
        with patch.object(review.shutil, "copytree") as copy:
            with self.assertRaises(RuntimeError):
                review.stage(source, candidate)
            (source / "config").write_text("test")
            candidate.mkdir()
            with self.assertRaises(RuntimeError):
                review.stage(source, candidate)
            candidate.rmdir()
            (source / "link").symlink_to(self.root)
            with self.assertRaises(RuntimeError):
                review.stage(source, candidate)
            copy.assert_not_called()

    def test_refuse_dirty_shutdown(self):
        with patch.object(review, "start") as start, patch.object(review, "docker", return_value="137"), \
                patch.object(review, "stage") as stage, self.assertRaisesRegex(RuntimeError, "clean stop"):
            review.exercise("assistant")
        start.assert_called_once_with("assistant", initial=True)
        stage.assert_not_called()

    def test_refuse_changed_original_after_trial(self):
        with patch.object(review, "start", return_value="same") as start, \
                patch.object(review, "docker", side_effect=["", "0", "", "", "137", "false", ""]), \
                patch.object(review, "stage", return_value={"config": "old"}), \
                patch.object(review, "contents", return_value={"config": "new"}), \
                self.assertRaisesRegex(RuntimeError, "changed original"):
            review.exercise("assistant")
        self.assertEqual(start.call_count, 2)

    def test_unprotected_configuration_is_a_failure(self):
        with patch.object(review, "request", return_value=(200, {}, b"<html>")):
            for app in review.APPS:
                with self.subTest(app=app), self.assertRaisesRegex(RuntimeError, "anonymous"):
                    review.probe(app)
