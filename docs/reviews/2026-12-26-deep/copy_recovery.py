"""Independently exercise the copy library using a freshly built binary and FFmpeg."""
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import unittest


class CopyRecovery(unittest.TestCase):
    def setUp(self):
        workspace = tempfile.TemporaryDirectory(prefix="bili-copy-review-")
        self.addCleanup(workspace.cleanup)
        self.root = Path(workspace.name)
        self.cfg = self.root / "config.yaml"
        self.cfg.write_text("data_dir: ./archive\nmedia:\n  enabled: true\n  link_mode: copy\n"
                            "plugins:\n  enabled: false\n", encoding="utf8")
        self.cli("sync").check_returncode()
        archive = self.root / "archive"
        bvid = "BV1Test00001"
        key = f"media/{bvid}/p1/{bvid}-p1.mp4"
        self.source = archive / key
        self.source.parent.mkdir(parents=True)
        subprocess.run(["ffmpeg", "-nostdin", "-loglevel", "error", "-f", "lavfi",
                        "-i", "testsrc2=size=160x90:rate=10", "-t", "1", "-c:v", "mpeg4",
                        str(self.source)], check=True, timeout=20)
        self.body = self.source.read_bytes()
        self.assertGreater(len(self.body), 1024)
        db = sqlite3.connect(archive / "bili-saver.db")
        try:
            with db:
                db.execute("INSERT INTO videos(bvid,title,first_archived_at,downloaded,local_path) "
                           "VALUES(?,'Review',1,1,?)", (bvid, key))
                db.execute("INSERT INTO pages(bvid,cid,page,first_seen_at,last_seen_at) "
                           "VALUES(?,1,1,1,1)", (bvid,))
        finally:
            db.close()
        self.cli("export-nfo").check_returncode()
        self.output, = (archive / "library").rglob("*.mp4")
        self.assertFalse(self.source.samefile(self.output))
        self.assertTrue(self.output.read_bytes() == self.body)

    def cli(self, command):
        return subprocess.run([binary, "-config", str(self.cfg), command], cwd=self.root,
                              env={k: v for k, v in os.environ.items() if not k.startswith("BILI_SAVER_")},
                              capture_output=True, timeout=30)

    def rebuild(self, scenario):
        if scenario != "healthy":
            self.source.rename(self.source.with_suffix(".offline"))
        if scenario == "empty":
            self.source.touch()
        result = self.cli("export-nfo")
        current = self.output.read_bytes() if self.output.exists() else None
        print(scenario, "exit", result.returncode, "before", len(self.body),
              "after", len(current) if current is not None else "absent")
        self.assertTrue(current == self.body, "last published copy was lost or replaced")
        if scenario == "healthy":
            result.check_returncode()

    def test_healthy(self):
        self.rebuild("healthy")

    def test_offline(self):
        self.rebuild("missing")

    def test_empty(self):
        self.rebuild("empty")


if __name__ == "__main__":
    binary = str(Path(sys.argv.pop(1)).resolve(strict=True))
    unittest.main(verbosity=2)
