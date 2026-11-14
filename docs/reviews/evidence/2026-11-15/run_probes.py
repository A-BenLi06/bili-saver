"""Run independent review probes through Go overlays without changing application files."""

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parents[4]
TEMPLATES = Path(__file__).resolve().parent


def main():
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--include-boundaries", action="store_true",
                        help="Also demonstrate documented backup and writable-link limitations")
    args = parser.parse_args()
    sys.path.insert(0, str(ROOT / "scripts"))
    from check import CheckError, find_tool

    try:
        go = find_tool("go")
    except CheckError as error:
        print(error, file=sys.stderr)
        return 2
    packages = ["app", "resolver", "collector", "server", "biliapi", "store"]
    if args.include_boundaries:
        packages += ["archiveops", "media"]
    for package in packages:
        virtual = ROOT / "internal" / package / "independent_review_probe_test.go"
        if virtual.exists():
            print(f"Refusing to overlay an existing file: {virtual}", file=sys.stderr)
            return 2
    output = Path(tempfile.mkdtemp(prefix="bili-independent-review-"))
    replacements = {}
    for package in packages:
        backing = output / (package + "_review_test.go")
        backing.write_bytes((TEMPLATES / (package + "_review.go.txt")).read_bytes())
        replacements[str(ROOT / "internal" / package / "independent_review_probe_test.go")] = str(backing)
    overlay = output / "overlay.json"
    overlay.write_text(json.dumps({"Replace": replacements}, indent=2), encoding="utf-8")
    env = dict(os.environ)
    env.setdefault("GOPROXY", "https://goproxy.cn,direct")
    command = [go, "test", "-mod=readonly", "-overlay", str(overlay), "-run", "^TestIndependentReview",
               "-count=1", "-v", "-timeout", "60s", *("./internal/" + package for package in packages)]
    print(f"Probe artifacts: {output}", flush=True)
    print("Failures are expected on the reviewed revision; see the review report for their interpretation.", flush=True)
    with (output / "probe-output.txt").open("w", encoding="utf-8") as log:
        with subprocess.Popen(command, cwd=ROOT, env=env, stdout=subprocess.PIPE,
                              stderr=subprocess.STDOUT, text=True, encoding="utf-8", errors="replace") as process:
            for line in process.stdout:
                sys.stdout.write(line)
                sys.stdout.flush()
                log.write(line)
            return process.wait()


if __name__ == "__main__":
    sys.exit(main())
