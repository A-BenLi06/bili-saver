"""Windows loopback and CLI checks. Pass a freshly built absolute binary path."""
import json
import os
from pathlib import Path
import secrets
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

binary = str(Path(sys.argv[1]).resolve(strict=True))
workspace = tempfile.TemporaryDirectory(prefix="bili-feature-smoke-")
root = Path(workspace.name)
env = {k: v for k, v in os.environ.items() if not k.startswith("BILI_SAVER_")}
token = secrets.token_hex(32)
with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]
base = f"http://127.0.0.1:{port}"
config = root / "config.yaml"
config.write_text(f"""data_dir: ./archive
listen: 127.0.0.1:{port}
admin:
  token: "{token}"
media:
  enabled: true
  link_mode: copy
collector:
  adaptive_sync: false
  stats_resync_hours: 0
plugins:
  enabled: false
""", encoding="utf-8")
command = [binary, "-config", str(config)]
print("Fixture", root)


def cli(*args):
    r = subprocess.run(command + list(args), env=env, cwd=root, capture_output=True, timeout=40)
    print(args[0], "exit", r.returncode)
    if r.returncode:
        print(r.stderr.decode("utf-8", "replace")[-250:])
    return r


assert cli("sync").returncode == 0
invalid = cli("add", "invalid-fixture-input")
print("invalid input reported", b"invalid-fixture-input" in invalid.stdout)
archive = root / "archive"
db = archive / "bili-saver.db"
assert db.exists()
bvid = "BV1Test00001"
key = f"media/{bvid}/p1/{bvid}-p1.mp4"
file = archive / key
file.parent.mkdir(parents=True)
subprocess.run(["ffmpeg", "-nostdin", "-loglevel", "error", "-f", "lavfi",
                "-i", "testsrc2=size=160x90:rate=10", "-t", "1", "-c:v", "mpeg4",
                str(file)], check=True, timeout=20)
other = root / "second"
conn = sqlite3.connect(db)
with conn:
    conn.execute("INSERT INTO videos(bvid,title,downloaded,local_path,first_archived_at) VALUES(?,?,1,?,1)",
                 (bvid, "Fixture", key))
    conn.execute("INSERT INTO pages(bvid,cid,page,first_seen_at,last_seen_at) VALUES(?,42,1,1,1)", (bvid,))
    conn.execute("INSERT INTO comments(rpid,bvid,content,status,first_seen_at,last_seen_at,deleted_at) VALUES(1,?,'archived text','deleted',1,1,2)", (bvid,))
    conn.execute("INSERT INTO comments_fts(rowid,rpid,content) VALUES(1,1,'archived text')")
    other_id = "BV1Test00002"
    conn.execute("INSERT INTO videos(bvid,title,first_archived_at) VALUES(?,'Second',1)", (other_id,))
    conn.executemany("INSERT INTO embeddings(entity_type,entity_id,model,dim,vec,origin,created_at) "
                     "VALUES('video',?,?,2,?,'plugin:fixture',1)",
                     [(bvid, "model-a", b"[1,0]"), (other_id, "model-b", b"[1,0]")])
    lib, first = conn.execute("SELECT id,root_path FROM media_libraries").fetchone()
    conn.execute("INSERT INTO media_libraries(name,root_path,link_mode,created_at) VALUES('second',?,'copy',1)", (str(other),))
conn.close()
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def get(path, data=None):
    request = urllib.request.Request(base + path, data=data)
    if path.startswith("/api/v1/"):
        request.add_header("Authorization", "Bearer " + token)
    if path.startswith("/media/"):
        request.add_header("Range", "bytes=3-25")
    with opener.open(request, timeout=12) as response:
        body = response.read()
        print(path, response.status, len(body))
        if path.startswith("/media/"):
            assert response.status == 206
        if "application/json" in response.headers.get("Content-Type", ""):
            return json.loads(body)
        return body


with (root / "service.log").open("wb") as log:
    service = subprocess.Popen(command + ["serve"], cwd=root, env=env, stdout=log, stderr=log,
                               creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    try:
        for attempt in range(100):
            if service.poll() is not None:
                raise RuntimeError("fixture service exited")
            try:
                home = get("/")
                break
            except urllib.error.URLError:
                time.sleep(0.1)
        else:
            raise RuntimeError("fixture service did not start")
        assert b"space_scope" in home
        api = "/api/v1/"
        assert get(api + "videos?dl=1")["items"][0]["bvid"] == bvid
        assert get(api + "comments/search?q=archived&status=deleted")["total"] == 1
        similar = get(api + "videos/" + bvid + "/similar")["items"]
        print("similar across models", similar)
        try:
            search = get(api + "search/vector?q=fixture")
            search_available = isinstance(search, (dict, list))
        except urllib.error.HTTPError as error:
            print("vector search status", error.code)
            search_available = False
        assert get("/api/video/getone?vid=" + bvid)["code"] == 200
        assert get("/media/" + key) == file.read_bytes()[3:26]
        for name in ("stats", "jobs", "sources", "config", "plugins", "libraries",
                     "tracks", "users", "tiers", "system/storage", "system/storage/cleanup"):
            assert isinstance(get(api + name), (dict, list))
        assert file.name.encode() in get(api + "system/storage/files.csv")
        print("before rebuild", [len(list(Path(x).rglob("*.nfo"))) for x in (first, other)])
        result = get(api + f"libraries/{lib}/rebuild", b"")
        print("rebuild", ascii(result)[:320])
        counts = [len(list(Path(x).rglob("*.nfo"))) for x in (first, other)]
        print("after rebuild", counts)
        assert counts[0] == 1
        assert get(api + "videos/" + bvid + "/card").startswith(b"\x89PNG")
    finally:
        if service.poll() is None:
            service.terminate()
        service.wait(timeout=15)
assert cli("check").returncode == 0
assert cli("backup", str(root / "backup")).returncode == 0
assert cli("restore", str(root / "backup"), str(root / "restored")).returncode == 0
assert (root / "restored" / key).read_bytes() == file.read_bytes()
print("Restored media matches.")
workspace.cleanup()
issues = []
if invalid.returncode == 0:
    issues.append("add accepted an entirely invalid batch with exit status 0")
if counts[1]:
    issues.append("a library-specific rebuild also wrote to the other library")
if any(item["bvid"] == other_id for item in similar):
    issues.append("similarity compared vectors from unrelated models")
if not search_available:
    issues.append("the vector text search advertised in the example is unavailable")
if issues:
    sys.exit("\n".join(issues))
