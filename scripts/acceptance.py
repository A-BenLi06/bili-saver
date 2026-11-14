"""Run named local acceptance journeys and retain auditable raw Go test events.

Output must be a new directory outside the repository. Elapsed times describe
test execution, including setup; they are not product performance benchmarks.
"""

import argparse
from datetime import datetime
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import sys

from check import ROOT, find_tool


def passed_tests(events, package, expected):
    """Require explicit completion of every named top-level test and its package."""
    completed = set()
    package_passed = False
    bad = False
    for line in events.splitlines():
        event = json.loads(line)
        if event.get("Package") != package:
            continue
        action = event.get("Action")
        name = event.get("Test")
        if action in ("fail", "skip"):
            bad = True
        if action == "pass":
            if name:
                completed.add(name)
            else:
                package_passed = True
    return package_passed and not bad and set(expected) <= completed


def capture(command, root, env):
    return subprocess.run(command, cwd=root, env=env, capture_output=True,
                          text=True, encoding="utf-8", errors="replace")


def run(root, suite, output):
    root = root.resolve()
    output = output.resolve()
    if output == root or root in output.parents:
        raise ValueError("Evidence output must be outside the repository")
    manifest = json.loads(suite.read_text(encoding="utf-8"))
    if manifest["version"] != 1 or not manifest["journeys"]:
        raise ValueError("Unsupported or empty journey manifest")
    go, git = find_tool("go"), find_tool("git")
    env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
    env.setdefault("GOPROXY", "https://goproxy.cn,direct")
    output.mkdir(parents=True, exist_ok=False)
    revision = capture([git, "rev-parse", "HEAD"], root, env)
    revision.check_returncode()
    status = capture([git, "status", "--porcelain"], root, env)
    status.check_returncode()
    report = {
        "version": 1, "started_at": datetime.now().astimezone().isoformat(),
        "revision": revision.stdout.strip(), "working_tree": status.stdout,
        "platform": platform.platform(), "processor": platform.processor(),
        "logical_cpus": os.cpu_count(), "python": sys.version,
        "go": capture([go, "version"], root, env).stdout.strip(),
        "configuration": "isolated per-test fixtures; no live Bilibili calls",
        "suite": manifest, "journeys": [],
        "measurement": "behavioral assertions; elapsed values are not benchmarks",
    }
    for index, journey in enumerate(manifest["journeys"], 1):
        names = journey["tests"]
        pattern = "^(" + "|".join(re.escape(name) for name in names) + ")$"
        command = [go, "test", "-mod=readonly", "-json", "-count=1",
                   "-timeout", "5m", journey["package"], "-run", pattern]
        result = capture(command, root, env)
        raw = f"{index:02d}.jsonl"
        (output / raw).write_text(result.stdout, encoding="utf-8")
        (output / f"{index:02d}.stderr.txt").write_text(result.stderr, encoding="utf-8")
        package = "bili-saver/" + journey["package"].removeprefix("./")
        ok = result.returncode == 0 and passed_tests(result.stdout, package, names)
        report["journeys"].append({"name": journey["name"], "command": command,
                                   "returncode": result.returncode, "passed": ok, "raw": raw})
        print(f"{journey['name']}: {'PASS' if ok else 'FAIL'}", flush=True)
    report["passed"] = all(item["passed"] for item in report["journeys"])
    (output / "report.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    return 0 if report["passed"] else 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=ROOT)
    parser.add_argument("--suite", type=Path, default=Path(__file__).with_suffix(".json"))
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    return run(args.root, args.suite, args.output)


if __name__ == "__main__":
    sys.exit(main())
