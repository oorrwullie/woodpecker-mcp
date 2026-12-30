"""Local orchestration contract tests; no external host contact."""
import importlib.util
from pathlib import Path
from types import SimpleNamespace
import unittest
from unittest.mock import patch, call
import tempfile

spec = importlib.util.spec_from_file_location("commission", Path(__file__).with_name("commission-laptop.py"))
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)


class CoordinatorTests(unittest.TestCase):
    def test_no_apply_no_host_access(self):
        with patch.object(m, "remote") as remote:
            with self.assertRaises(SystemExit):
                m.install(SimpleNamespace(apply=False))
            with self.assertRaises(SystemExit):
                m.acceptance(SimpleNamespace(apply=False))
            remote.assert_not_called()

    def test_strict_ssh(self):
        with patch.object(m, "run") as run:
            m.remote("user@gary", "printf", "hello; no injection")
            args = run.call_args.args
            self.assertIn("StrictHostKeyChecking=yes", args)
            self.assertIn("ControlPath=none", args)
            self.assertEqual(args[-1], "printf 'hello; no injection'")
            with self.assertRaises(ValueError):
                m.remote("-bad", "true")

    def test_public_ingress_rejects_wrong_status(self):
        a = SimpleNamespace(project="woodpecker", hostname="ci.example.com")
        with patch.object(m, "run", return_value="502") as run:
            with self.assertRaises(ValueError):
                m.verify(a)
            self.assertNotIn("-k", run.call_args.args)
        with patch.object(m, "run", return_value="401"):
            m.verify(a)

    def test_enrollment_public_only_and_independent_host_key(self):
        a = SimpleNamespace(gary="gary")
        with tempfile.TemporaryDirectory() as d, patch.object(m, "sudo") as sudo, \
                patch.object(m, "export_public") as export, patch.object(m, "public_copy") as copy, \
                patch.object(m, "remote", side_effect=[None, "256 SHA256:test host (ED25519)"]) as remote, \
                patch.object(m, "run", return_value="256 SHA256:test host (ED25519)"), \
                patch("builtins.input", return_value="yes"):
            key, fp = m.enroll(a, "terry", "/tmp/t/deploy", "/tmp/g/deploy", "woodpecker-mcp-tunnel", Path(d))
            self.assertEqual((key,fp), ("/tmp/g/host.pub","SHA256:test"))
            sudo.assert_has_calls([call("terry","systemctl","reload","ssh")])
            remote.assert_any_call("terry","true")
            self.assertTrue(all(str(c.args[1]).endswith(".pub") for c in export.call_args_list))
            self.assertEqual(copy.call_count, 4)

    def test_direct_lan_install_and_failure_stop(self):
        a = SimpleNamespace(project="woodpecker", apply=True, repo="/tmp/wp", repos="1,3",
                            ci="1:main,3:main", gary="gary", terry="terry", reg="reg")
        r = {"commit": "a" * 40, "binary": "/tmp/release/woodpecker-mcp", "sha256": "b" * 64}
        for blocked in (False, True):
            with self.subTest(blocked=blocked), patch.object(m, "read_receipt", return_value=r), \
                    patch.object(m, "check_host"), patch("builtins.input", return_value="yes"), \
                    patch.object(m, "distribute", return_value="/tmp/stage/deploy") as distribute, \
                    patch.object(m, "digest", return_value=r["sha256"]), patch.object(m, "public_copy"), \
                    patch.object(m, "enroll") as enroll, patch.object(m, "sudo") as sudo, \
                    patch.object(m, "remote", side_effect=[None, m.subprocess.CalledProcessError(1, "probe") if blocked else None]) as remote:
                if blocked:
                    with self.assertRaises(m.subprocess.CalledProcessError):
                        m.install(a)
                    sudo.assert_called_with("terry", "systemctl", "disable", "--now", "woodpecker-mcp.service")
                else:
                    m.install(a)
                    sudo.assert_called_with("terry", "systemctl", "enable", "woodpecker-mcp.service")
                distribute.assert_called_once_with("terry", Path(a.repo) / "deploy")
                enroll.assert_not_called()
                self.assertEqual(sudo.call_args_list[0].args[-2:], (m.HOSTS["terry"], m.HOSTS["gary"]))
                self.assertEqual([c.args[0] for c in remote.call_args_list], ["gary", "reg"])

    def test_path_validation(self):
        for p in ("relative", "/tmp/../etc/key", "/tmp/x;cmd", "/tmp/foo bar"):
            with self.assertRaises(ValueError):
                m.verify_path(p)


if __name__ == "__main__":
    unittest.main()
