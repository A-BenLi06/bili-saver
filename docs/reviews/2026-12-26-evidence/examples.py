"""Offline checks for the four bundled examples. Run with Python 3.10+."""
import contextlib
import hashlib
import io
import json
from pathlib import Path
import runpy
import sqlite3
import tempfile
import unittest
from unittest.mock import patch

PLUGINS = Path(__file__).resolve().parents[3] / "plugins"


class ExampleTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.payload = dict(bvid="BV1Test00001", title="Orchids", description="Plant care")
        self.requests = []

    def model(self, req, **kwargs):
        self.requests.append(json.loads(req.data))
        reply = {"choices": [{"message": {"content": "plant,care,soil"}}],
                 "data": [{"embedding": [0.25, 0.75]}]}
        return io.BytesIO(json.dumps(reply).encode())

    def run_example(self, name, script, event="video.downloaded"):
        body = dict(event=event, payload=self.payload, context={"data_dir": str(self.root)},
                    config={"api_base": "http://fixture.invalid/v1", "model": "fixture"})
        output = io.StringIO()
        with patch("sys.stdin", io.StringIO(json.dumps(body) + "\n")), \
                contextlib.redirect_stdout(output), patch("urllib.request.urlopen", self.model):
            runpy.run_path(str(PLUGINS / name / script), run_name="__main__")
        return [json.loads(line) for line in output.getvalue().splitlines()]

    def test_tag_input(self):
        for title in ("Orchids", "Planetary orbits"):
            self.payload["title"] = title
            self.assertEqual(self.run_example("ai-tagger", "tagger.py")[0]["op"], "save_tag")
        prompts = [r["messages"][0]["content"] for r in self.requests]
        self.assertNotEqual(prompts[0], prompts[1])

    def test_summary_description(self):
        ops = self.run_example("ai-summary", "summarize.py")
        self.assertIn("save_summary", [op["op"] for op in ops])
        self.assertIn(self.payload["description"], self.requests[0]["messages"][0]["content"])

    def test_summary_cc(self):
        folder = self.root / "media" / self.payload["bvid"]
        folder.mkdir(parents=True)
        (folder / "1-en.bcc.json").write_text('{"body":[{"content":"Grow orchids"}]}', encoding="utf8")
        self.assertEqual(self.run_example("ai-summary", "summarize.py")[0]["op"], "save_summary")
        self.assertIn("Grow orchids", self.requests[0]["messages"][0]["content"])

    def test_embedding_input(self):
        op = self.run_example("ai-search", "embed.py")[0]
        self.assertEqual(op["op"], "save_embedding")
        self.assertIn(self.payload["title"], self.requests[0]["input"])

    def test_object_lookup(self):
        body = b"object lookup fixture"
        digest = hashlib.sha256(body).hexdigest()
        key = self.root / "media/objects" / digest[:2] / digest[2:4] / (digest + ".mp4")
        key.parent.mkdir(parents=True)
        key.write_bytes(body)
        self.payload.update(page=1, cid=101)
        db = sqlite3.connect(self.root / "bili-saver.db")
        schema = PLUGINS.parent / "internal/store/schema.sql"
        with contextlib.closing(db), db:
            db.executescript(schema.read_text(encoding="utf8"))
            bvid = self.payload["bvid"]
            name = key.relative_to(self.root).as_posix()
            db.execute("INSERT INTO videos(bvid,first_archived_at,downloaded,local_path) VALUES(?,1,1,?)",
                       (bvid, name))
            db.execute("INSERT INTO pages(bvid,cid,page,first_seen_at,last_seen_at) VALUES(?,101,1,1,1)", (bvid,))
            db.execute("INSERT INTO page_sets VALUES(?,1)", (bvid,))
            db.execute("INSERT INTO current_pages VALUES(?,1,101)", (bvid,))
            db.execute("INSERT INTO archive_assets(bvid,cid,role,origin,sha256,size,storage_key,provenance,"
                       "created_at,verified_at) VALUES(?,101,'video','bilibili',?,?,?,'fixture',1,1)",
                       (bvid, digest, len(body), name))
        with patch("shutil.which", return_value=None):
            ops = self.run_example("whisper-subtitle", "transcribe.py", "subtitle.missing")
        lookup = runpy.run_path(str(PLUGINS / "whisper-subtitle/transcribe.py"))["find_video"]
        self.assertEqual(lookup(str(self.root), self.payload["bvid"], 1), str(key), ops)

    def test_second_part(self):
        bvid = self.payload["bvid"]
        for page in (1, 2):
            file = self.root / "media" / bvid / f"p{page}" / f"{bvid}-p{page}.mp4"
            file.parent.mkdir(parents=True)
            file.touch()
        lookup = runpy.run_path(str(PLUGINS / "whisper-subtitle/transcribe.py"))["find_video"]
        self.assertEqual(lookup(str(self.root), bvid, 2), str(file))


if __name__ == "__main__":
    unittest.main(verbosity=2)
