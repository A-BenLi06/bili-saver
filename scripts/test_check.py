"""Regression tests for the readonly gate's failure and scope boundaries."""

import contextlib
import io
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import check


class CheckTests(unittest.TestCase):
    def test_format_failure_preserves_source_and_ignores_runtime_data(self):
        gofmt = check.find_tool("gofmt")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for name in ("internal", "cmd", "data", "scratch"):
                (root / name).mkdir()
            source = root / "internal" / "example.go"
            original = b"package example\nfunc Example( ){ }\n"
            source.write_bytes(original)
            # Invalid runtime/scratch code must not be parsed by this gate.
            for name in ("data", "scratch"):
                (root / name / "unrelated.go").write_text("invalid Go", encoding="utf-8")
            with self.assertRaises(check.CheckError), contextlib.redirect_stdout(io.StringIO()):
                check.check_format(gofmt, root, os.environ)
            self.assertEqual(source.read_bytes(), original)
            source.write_bytes(b"package example\n\nfunc Example() {}\n")
            with contextlib.redirect_stdout(io.StringIO()):
                check.check_format(gofmt, root, os.environ)

    def test_build_failure_stops_later_checks(self):
        calls = []

        def child(command, **kwargs):
            calls.append(command)
            if command[1] == "build":
                raise subprocess.CalledProcessError(7, command)
            return subprocess.CompletedProcess(command, 0, stdout="")

        with patch.object(check, "find_tool", side_effect=lambda name: name), \
                patch.object(check.subprocess, "run", side_effect=child), \
                contextlib.redirect_stdout(io.StringIO()):
            with self.assertRaises(subprocess.CalledProcessError) as caught:
                check.run_checks()
        self.assertEqual(caught.exception.returncode, 7)
        self.assertEqual(len(calls), 2)
        self.assertIn("-mod=readonly", calls[-1])
        self.assertNotIn("./...", calls[-1])

    def test_staged_whitespace_is_rejected_without_rewriting(self):
        git = check.find_tool("git")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            subprocess.run([git, "init", "--quiet", str(root)], check=True, capture_output=True)
            source = root / "example.txt"
            original = b"trailing whitespace  \n"
            source.write_bytes(original)
            subprocess.run([git, "-C", str(root), "add", "example.txt"], check=True, capture_output=True)
            subprocess.run([git, "-C", str(root), "config", "core.whitespace", "trailing-space"], check=True, capture_output=True)

            def quiet(command, root, env):
                return subprocess.run(command, cwd=root, env=env, check=True, capture_output=True)

            with self.assertRaises(subprocess.CalledProcessError), patch.object(check, "run", side_effect=quiet):
                check.check_diff(git, root, os.environ)
            self.assertEqual(source.read_bytes(), original)

    def test_entrypoint_reports_failure(self):
        with patch.object(check.sys, "argv", ["check.py"]), \
                patch.object(check, "run_checks", side_effect=check.CheckError("formatting failed")), \
                contextlib.redirect_stderr(io.StringIO()) as errors:
            self.assertEqual(check.main(), 1)
        self.assertIn("formatting failed", errors.getvalue())

    def test_race_is_opt_in_and_enables_cgo(self):
        for race in (False, True):
            with self.subTest(race=race):
                with patch.object(check, "find_tool", side_effect=lambda name: name), \
                        patch.object(check.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, stdout="")) as child, \
                        contextlib.redirect_stdout(io.StringIO()):
                    check.run_checks(race=race)
                race_calls = [call for call in child.call_args_list if "-race" in call.args[0]]
                self.assertEqual(len(race_calls), int(race))
                if race:
                    self.assertEqual(race_calls[0].kwargs["env"]["CGO_ENABLED"], "1")


if __name__ == "__main__":
    unittest.main()
