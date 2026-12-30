"""Build release archives and validate official tags and publication state."""

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
from urllib.error import HTTPError, URLError
from urllib.parse import quote
from urllib.request import Request, urlopen
import zipfile


ROOT = Path(__file__).resolve().parents[1]
NUMBER = r"(?:0|[1-9][0-9]*)"
IDENTIFIER = rf"(?:{NUMBER}|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
VERSION = re.compile(rf"{NUMBER}\.{NUMBER}\.{NUMBER}(?:-{IDENTIFIER}(?:\.{IDENTIFIER})*)?")
RELEASE_TAG = re.compile(rf"v{NUMBER}\.{NUMBER}\.{NUMBER}(?:-(?:alpha|beta|rc)\.[1-9][0-9]*)?")
REPOSITORY = re.compile(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+")


class ReleaseError(RuntimeError):
    pass


def validate_version(value):
    # Build metadata (+...) is excluded because OCI image tags do not support it.
    if not VERSION.fullmatch(value) or len(value) > 127:
        raise ValueError("Use MAJOR.MINOR.PATCH or MAJOR.MINOR.PATCH-prerelease (without +metadata)")
    return value


def validate_tag(value):
    if not RELEASE_TAG.fullmatch(value):
        raise ValueError("Use vMAJOR.MINOR.PATCH or vMAJOR.MINOR.PATCH-{alpha|beta|rc}.N (N starts at 1)")
    return validate_version(value[1:])


def validate_repository(value):
    if not value or not REPOSITORY.fullmatch(value) or any(part in (".", "..") for part in value.split("/")):
        raise ValueError("Use a GitHub repository in OWNER/REPOSITORY form")
    return value


def release_metadata(tag, repository):
    version = validate_tag(tag)
    validate_repository(repository)
    image = "ghcr.io/" + repository.lower()
    prerelease = "-" in version
    tags = [f"{image}:{tag}"]
    if not prerelease:
        tags.append(f"{image}:latest")
    return {"version": version, "prerelease": prerelease, "image": image, "tags": tags}


def read_release_api(endpoint, token, tag, allow_missing=False):
    request = Request(endpoint, headers={
        "Accept": "application/vnd.github+json",
        "Authorization": "Bearer " + token,
        "User-Agent": "bili-saver-release",
    })
    try:
        with urlopen(request, timeout=30) as response:
            release = json.load(response)
    except HTTPError as error:
        code = error.code
        error.close()
        if code == 404 and allow_missing:
            return False, None
        raise ReleaseError(f"Cannot check {tag}: HTTP {code}; publishing refused") from None
    except (URLError, OSError, ValueError):
        raise ReleaseError(f"Cannot verify publication state for {tag}; publishing refused") from None
    return True, release


def ensure_unpublished(tag, repository, token, api_url="https://api.github.com"):
    """Reject published releases; missing releases and unpublished drafts may retry.

    The by-tag API documents published releases only. Confirm read access using
    the releases listing after a 404, so hidden permission failures cannot be
    mistaken for absence. Draft visibility is not needed for this read check.
    """
    validate_tag(tag)
    validate_repository(repository)
    if not token:
        raise ReleaseError("A GitHub token with contents:read is required to check publication state")
    endpoint = f"{api_url.rstrip('/')}/repos/{repository}/releases"
    found, release = read_release_api(f"{endpoint}/tags/{quote(tag, safe='')}", token, tag, allow_missing=True)
    if not found:
        _, listing = read_release_api(endpoint + "?per_page=1", token, tag)
        if (not isinstance(listing, list) or any(
                not isinstance(item, dict) or not isinstance(item.get("tag_name"), str)
                or not isinstance(item.get("draft"), bool) or "published_at" not in item for item in listing)):
            raise ReleaseError(f"Invalid release listing for {tag}; publishing refused")
        # Normally this page contains another release or is empty. Still reject
        # a matching published entry if the two endpoints disagree.
        release = next((item for item in listing if item["tag_name"] == tag), None)
        if release is None:
            return
    if (not isinstance(release, dict) or release.get("tag_name") != tag
            or not isinstance(release.get("draft"), bool) or "published_at" not in release):
        raise ReleaseError(f"Invalid release response for {tag}; publishing refused")
    if not release["draft"] or release["published_at"] is not None:
        raise ReleaseError(f"Release {tag} is already published; use a new version instead of overwriting it")


def build_compose(tag, repository, output):
    image = release_metadata(tag, repository)["tags"][0]
    template = (ROOT / "deploy" / "compose.release.yaml").read_text(encoding="utf-8")
    rendered, count = re.subn(r"\$\{BILI_SAVER_IMAGE:[^}]+\}", image, template)
    if count != 1:
        raise ReleaseError("Expected one Compose image placeholder")
    output.mkdir(parents=True, exist_ok=True)
    target = output / "compose.yaml"
    target.write_bytes(rendered.encode("utf-8"))
    return target


def build_archive(version, target_os, arch, output):
    validate_version(version)
    output.mkdir(parents=True, exist_ok=True)
    name = f"bili-saver_{version}_{target_os}_{arch}"
    with tempfile.TemporaryDirectory(prefix=".release-", dir=output) as temporary:
        package = Path(temporary) / name
        package.mkdir()
        binary = package / ("bili-saver.exe" if target_os == "windows" else "bili-saver")
        env = dict(os.environ, CGO_ENABLED="0", GOOS=target_os, GOARCH=arch)
        subprocess.run(
            ["go", "build", "-mod=readonly", "-trimpath", "-ldflags",
             f"-s -w -X main.version={version}", "-o", str(binary), "./cmd/bili-saver"],
            cwd=ROOT, env=env, check=True,
        )
        binary.chmod(0o755)
        for filename in ("config.example.yaml", "README.md"):
            shutil.copyfile(ROOT / filename, package / filename)
        if target_os == "windows":
            archive = output / f"{name}.zip"
            with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as bundle:
                for path in sorted(package.iterdir()):
                    bundle.write(path, f"{name}/{path.name}")
        else:
            archive = output / f"{name}.tar.gz"
            def permissions(member):
                # Windows chmod cannot set POSIX execute bits for tar headers.
                member.mode = 0o755 if member.isdir() or member.name == f"{name}/bili-saver" else 0o644
                return member

            with tarfile.open(archive, "w:gz") as bundle:
                bundle.add(package, arcname=name, filter=permissions)
    return archive


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--version", type=validate_version, help="Version to inject into a local archive")
    mode.add_argument("--compose", metavar="TAG", help="Write a version-pinned Compose file")
    mode.add_argument("--check-publish", metavar="TAG", help="Readonly guard against replacing a published release")
    parser.add_argument("--repository", default=os.environ.get("GITHUB_REPOSITORY"), help="OWNER/REPOSITORY for publication checks")
    parser.add_argument("--os", choices=("linux", "darwin", "windows"))
    parser.add_argument("--arch", choices=("amd64", "arm64"))
    parser.add_argument("--output", type=Path, default=ROOT / "dist")
    args = parser.parse_args()
    if args.version and (not args.os or not args.arch):
        parser.error("--version requires --os and --arch")
    try:
        if args.compose:
            print(build_compose(args.compose, args.repository, args.output.resolve()))
        elif args.check_publish:
            ensure_unpublished(args.check_publish, args.repository,
                               os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN"),
                               os.environ.get("GITHUB_API_URL", "https://api.github.com"))
            print(f"{args.check_publish}: publication guard passed (missing release or unpublished draft)")
        else:
            print(build_archive(args.version, args.os, args.arch, args.output.resolve()))
    except (ReleaseError, ValueError, OSError, subprocess.CalledProcessError) as error:
        print(f"Release failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
