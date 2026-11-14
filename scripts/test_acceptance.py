import json
from pathlib import Path
import subprocess
import tempfile
import unittest
import zipfile

import acceptance


class AcceptanceTests(unittest.TestCase):
    def test_snapshot_distinguishes_dirty_contents_and_excludes_runtime(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            subprocess.run([acceptance.find_tool("git"), "init", "-q", str(root)], check=True)
            (root / "internal").mkdir()
            (root / "data").mkdir()
            source = root / "internal" / "input.go"
            source.write_bytes(b"package first\n")
            (root / "data" / "credentials.json").write_bytes(b"private fixture")
            identities = []
            for index, body in enumerate([b"package first\n", b"package second\n"]):
                source.write_bytes(body)
                output = root / str(index)
                output.mkdir()
                snapshot = acceptance.source_snapshot(root, output, acceptance.find_tool("git"), {})
                identities.append(snapshot["sha256"])
                with zipfile.ZipFile(output / "source.zip") as archive:
                    self.assertEqual(archive.namelist(), ["internal/input.go"])
                    self.assertEqual(archive.read("internal/input.go"), body)
            self.assertNotEqual(*identities)

    def test_named_test_must_actually_pass(self):
        def event(action, name=None):
            return json.dumps(dict(Package="example", Action=action, Test=name))

        events = "\n".join([event("pass", "TestTask"), event("pass")])
        self.assertTrue(acceptance.passed_tests(events, "example", ["TestTask"]))
        self.assertFalse(acceptance.passed_tests(events, "example", ["TestRenamed"]))
        self.assertFalse(acceptance.passed_tests(event("pass"), "example", ["TestTask"]))
        for action in ("skip", "fail"):
            self.assertFalse(acceptance.passed_tests(events + "\n" + event(action, "TestTask"),
                                                     "example", ["TestTask"]))


if __name__ == "__main__":
    unittest.main()
