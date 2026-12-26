#!/usr/bin/env python3
"""whisper-subtitle 插件：subtitle.missing 事件 → 本地转录 → save_subtitle。

协议：stdin 收一行事件 JSON；stdout 每行一个 op JSON。只允许写 derived 层。
"""
import json
import sqlite3
from contextlib import closing
from pathlib import Path
import os
import shutil
import subprocess
import sys
import tempfile


def find_video(data_dir: str, bvid: str, page) -> str | None:
    if not bvid or not page:
        return None
    root = Path(data_dir).resolve()
    database = root / "bili-saver.db"
    if database.is_file():
        with closing(sqlite3.connect(database.as_uri() + "?mode=ro", uri=True)) as db:
            current = db.execute("SELECT cid FROM current_pages WHERE bvid=? AND page=?",
                                 (bvid, page)).fetchone()
            if current:
                cid = current[0]
                row = db.execute("""
                    SELECT storage_key FROM archive_assets
                    WHERE bvid=? AND cid=? AND role='video'
                    ORDER BY policy_hash=(SELECT a.policy_hash FROM archive_assets a
                        JOIN videos v ON v.bvid=a.bvid AND v.local_path=a.storage_key
                        WHERE a.bvid=? AND a.role='video' ORDER BY a.id DESC LIMIT 1) DESC,
                        id DESC LIMIT 1""", (bvid, cid, bvid)).fetchone()
                if row:
                    path = (root / row[0]).resolve()
                    return str(path) if root in path.parents and path.is_file() else None
                binding = db.execute("SELECT page FROM legacy_part_bindings WHERE bvid=? AND cid=?",
                                     (bvid, cid)).fetchone()
                if not binding:
                    return None
                page = binding[0]
            elif db.execute("SELECT 1 FROM page_sets WHERE bvid=?", (bvid,)).fetchone():
                return None
    folder = (root / "media" / bvid / f"p{page}").resolve()
    if root not in folder.parents:
        return None
    for ext in ("mp4", "mkv", "m4s"):
        candidate = folder / f"{bvid}-p{page}.{ext}"
        if candidate.is_file():
            return str(candidate)
    return None


def transcribe(cmd: list[str], media: str, language: str, out_fmt: str) -> str | None:
    """统一调用转录后端，返回字幕文本。"""
    try:
        subprocess.run(cmd[:1], check=True, capture_output=True)
    except Exception:
        return None  # 后端不可用
    with tempfile.TemporaryDirectory() as td:
        out = subprocess.run(cmd + ["--output_dir", td, "--output_format", out_fmt, media],
                             capture_output=True, text=True, timeout=3500)
        for f in sorted(os.listdir(td)):
            if f.endswith("." + out_fmt):
                with open(os.path.join(td, f), encoding="utf-8") as fh:
                    return fh.read()
        sys.stderr.write(out.stderr[-500:])
    return None


def macwhisper_cli(media: str) -> str | None:
    """MacWhisper 是 macOS GUI 应用：优先找其 CLI/Shortcuts 桥，找不到就放弃。"""
    for c in (shutil.which("macwhisper"), "/usr/local/bin/macwhisper"):
        if c and os.path.exists(c):
            out = subprocess.run([c, "--output", "srt", media], capture_output=True, text=True, timeout=3500)
            if out.returncode == 0 and out.stdout.strip():
                return out.stdout
    return None


def main():
    ev = json.loads(sys.stdin.readline())
    cfg = ev.get("config") or {}
    ctx = ev.get("context") or {}
    payload = ev.get("payload") or {}
    bvid = payload.get("bvid")
    media = find_video(ctx.get("data_dir", ""), bvid, payload.get("page"))
    if not media:
        print(json.dumps({"op": "log", "params": {"msg": "视频文件未下载，跳过转录"}}))
        return

    backend = (cfg.get("backend") or "auto").lower()
    model = cfg.get("model") or "small"
    language = cfg.get("language") or "zh"
    text = None

    if backend in ("auto", "faster-whisper") and shutil.which("whisper-ctranslate2"):
        text = transcribe(["whisper-ctranslate2", "--model", model, "--language", language],
                          media, language, "srt")
    elif backend in ("auto", "whisper.cpp") and shutil.which("whisper-cli"):
        text = transcribe(["whisper-cli", "-m", model, "-l", language], media, language, "srt")
    elif backend in ("auto", "macwhisper"):
        text = macwhisper_cli(media)

    if not text:
        print(json.dumps({"op": "log", "params": {"msg": "无可用转录后端（faster-whisper/whisper.cpp/MacWhisper）"}}))
        return

    print(json.dumps({
        "op": "save_subtitle",
        "params": {
            "bvid": bvid,
            "cid": str(payload.get("cid", "")),
            "lang": f"ai-{language}",
            "lang_doc": f"AI转录（{model}）",
            "format": "srt",
            "content": text,
            "model": model,
        },
    }, ensure_ascii=False))


if __name__ == "__main__":
    main()
