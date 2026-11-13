"""Run the shared, source-readonly development gate from any directory."""

import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE_PACKAGES = ("./internal/...", "./cmd/...")


class CheckError(RuntimeError):
    pass


def find_tool(name):
    path = shutil.which(name)
    if path:
        return path
    if os.name == "nt" and name in ("go", "gofmt"):
        profile = os.environ.get("USERPROFILE")
        if profile:
            path = Path(profile) / ".local" / "go" / "bin" / (name + ".exe")
            if path.is_file():
                return str(path)
    raise CheckError(f"Required tool not found: {name}. See CONTRIBUTING.md for setup.")


def run(command, root, env, capture=False):
    print("+ " + subprocess.list2cmdline([str(arg) for arg in command]), flush=True)
    return subprocess.run(
        command, cwd=root, env=env, check=True, text=True, encoding="utf-8",
        stdout=subprocess.PIPE if capture else None,
    )


def check_format(gofmt, root, env):
    result = run([gofmt, "-l", "internal", "cmd"], root, env, capture=True)
    if result.stdout.strip():
        raise CheckError("Run gofmt on the intended files before committing:\n" + result.stdout.strip())


def check_diff(git, root, env):
    run([git, "diff", "--check"], root, env)
    run([git, "diff", "--cached", "--check"], root, env)


def run_checks(root=ROOT, race=False):
    go = find_tool("go")
    gofmt = find_tool("gofmt")
    git = find_tool("git")
    env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
    env.setdefault("GOPROXY", "https://goproxy.cn,direct")
    check_format(gofmt, root, env)
    run([go, "build", "-mod=readonly", *SOURCE_PACKAGES], root, dict(env, CGO_ENABLED="0"))
    run([go, "vet", "-mod=readonly", *SOURCE_PACKAGES], root, env)
    run([go, "test", "-mod=readonly", "-count=1", "-timeout", "5m", *SOURCE_PACKAGES], root, env)
    run([sys.executable, "-B", "-m", "unittest", "discover", "-s", "scripts", "-p", "test_*.py", "-v"], root, env)
    if race:
        run([go, "test", "-mod=readonly", "-race", "-count=1", "-timeout", "10m", *SOURCE_PACKAGES],
            root, dict(env, CGO_ENABLED="1"))
    check_diff(git, root, env)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--race", action="store_true", help="Also run the full Go race suite (requires a C compiler)")
    args = parser.parse_args()
    try:
        run_checks(race=args.race)
    except (CheckError, subprocess.CalledProcessError, OSError) as error:
        print(f"Check failed: {error}", file=sys.stderr)
        return 1
    print("Development gate passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
