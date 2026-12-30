"""Offline regressions for release naming and immutable publication boundaries."""

import contextlib
import io
import json
import unittest
import tempfile
from pathlib import Path
from unittest.mock import patch
from urllib.error import HTTPError, URLError

import release


class VersionTests(unittest.TestCase):
    def test_compose_pins_image_for_stable_and_preview(self):
        with tempfile.TemporaryDirectory() as temp:
            for tag in ("v0.1.0", "v0.2.0-rc.1"):
                path = release.build_compose(tag, "Owner/Project", Path(temp))
                config = path.read_text(encoding="utf-8")
                self.assertIn(f"image: ghcr.io/owner/project:{tag}\n", config)
                self.assertNotIn("latest", config)
                self.assertIn("./data:/data", config)
                self.assertIn("127.0.0.1:8080:8080", config)

    def test_official_stable_and_preview_tags(self):
        for tag in ("v0.0.0", "v0.2.1", "v10.20.30", "v1.2.3-alpha.1", "v1.2.3-beta.12", "v1.2.3-rc.2"):
            with self.subTest(tag=tag):
                self.assertEqual(release.validate_tag(tag), tag[1:])

    def test_invalid_official_names(self):
        for tag in ("1.2.3", "vv1.2.3", "v1.2", "v01.2.3", "v1.02.3", "v1.2.03",
                    "v1.2.3-rc", "v1.2.3-rc.0", "v1.2.3-rc.01", "v1.2.3-RC.1",
                    "v1.2.3-preview.1", "v1.2.3-alpha.1.extra", "v1.2.3-ci", "v1.2.3+build",
                    "v1.2.3-rc.1+build", " v1.2.3", "v1.2.3\n", "v1.2.3-rc.-1"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                release.validate_tag(tag)

    def test_local_packaging_versions_remain_compatible(self):
        for version in ("0.0.0-ci", "0.2.0", "0.2.0-preview.1", "1.0.0-alpha-x.0"):
            self.assertEqual(release.validate_version(version), version)
        for version in ("v1.2.3", "01.2.3", "1.2.3-01", "1.2.3+build", "1.2.3/../../x", "1.2.3\n"):
            with self.subTest(version=version), self.assertRaises(ValueError):
                release.validate_version(version)

    def test_oci_tag_length_limit(self):
        # The prefixed official tag must fit within OCI's 128-character limit.
        tag = "v" + "1" * 123 + ".0.0"
        self.assertEqual(len(tag), 128)
        release.validate_tag(tag)
        with self.assertRaises(ValueError):
            release.validate_tag("v" + "1" * 124 + ".0.0")

    def test_preview_never_updates_latest(self):
        stable = release.release_metadata("v1.2.3", "Example/Bili-Saver")
        self.assertFalse(stable["prerelease"])
        self.assertEqual(stable["tags"], ["ghcr.io/example/bili-saver:v1.2.3", "ghcr.io/example/bili-saver:latest"])
        for channel in ("alpha", "beta", "rc"):
            tag = "v1.2.3-" + channel + ".1"
            preview = release.release_metadata(tag, "Example/Bili-Saver")
            self.assertTrue(preview["prerelease"])
            self.assertEqual(preview["version"], tag[1:])
            self.assertEqual(preview["tags"], ["ghcr.io/example/bili-saver:" + tag])

    def test_invalid_repository(self):
        for name in (None, "", "owner", "owner/repo/extra", "owner/..", "../repo", "owner/repo\n"):
            with self.subTest(name=name), self.assertRaises(ValueError):
                release.release_metadata("v1.2.3", name)


class PublicationTests(unittest.TestCase):
    def response(self, **changes):
        document = {"tag_name": "v1.2.3", "draft": True, "published_at": None}
        document.update(changes)
        return io.BytesIO(json.dumps(document).encode("utf-8"))

    def test_draft_retry_is_allowed(self):
        with patch.object(release, "urlopen", return_value=self.response()) as request:
            release.ensure_unpublished("v1.2.3", "owner/repo", "fake-test-token")
        args, kwargs = request.call_args
        self.assertEqual(args[0].get_method(), "GET")
        self.assertEqual(args[0].get_header("Authorization"), "Bearer fake-test-token")
        self.assertEqual(kwargs["timeout"], 30)

    def test_absent_release_is_allowed(self):
        responses = [HTTPError("test", 404, "Not found", {}, None), io.BytesIO(b"[]")]
        with patch.object(release, "urlopen", side_effect=responses) as request:
            release.ensure_unpublished("v1.2.3", "owner/repo", "fake-test-token")
        self.assertEqual(request.call_count, 2)
        self.assertTrue(request.call_args.args[0].full_url.endswith("/releases?per_page=1"))

    def test_missing_release_requires_readable_release_listing(self):
        failures = [HTTPError("test", code, "Hidden", {}, None) for code in (403, 404)]
        failures += [io.BytesIO(b"{}"), io.BytesIO(b"[null]")]
        for failure in failures:
            with self.subTest(failure=type(failure).__name__):
                responses = [HTTPError("test", 404, "Not found", {}, None), failure]
                with patch.object(release, "urlopen", side_effect=responses):
                    with self.assertRaisesRegex(release.ReleaseError, "publishing refused"):
                        release.ensure_unpublished("v1.2.3", "owner/repo", "fake-test-token")

    def test_published_release_cannot_be_replaced(self):
        for draft in (False, True):
            with self.subTest(draft=draft):
                with patch.object(release, "urlopen", return_value=self.response(draft=draft, published_at="2026-11-14T00:00:00Z")):
                    with self.assertRaisesRegex(release.ReleaseError, "already published"):
                        release.ensure_unpublished("v1.2.3", "owner/repo", "fake-test-token")

    def test_http_and_transport_errors_fail_closed(self):
        errors = [HTTPError("test", code, "Unavailable", {}, None) for code in (401, 403, 429, 500)]
        errors += [URLError("offline"), TimeoutError("timed out")]
        for error in errors:
            with self.subTest(error=error):
                with patch.object(release, "urlopen", side_effect=error):
                    with self.assertRaisesRegex(release.ReleaseError, "publishing refused"):
                        release.ensure_unpublished("v1.2.3", "owner/repo", "fake-test-token")

    def test_malformed_or_wrong_release_fails_closed(self):
        documents = [b"not JSON", b"[]", b"{}", b'{"tag_name":"v1.2.3","draft":true}',
                     b'{"tag_name":"v1.2.3","draft":"true","published_at":null}',
                     b'{"tag_name":"v9.9.9","draft":true,"published_at":null}']
        for document in documents:
            with self.subTest(document=document):
                with patch.object(release, "urlopen", return_value=io.BytesIO(document)):
                    with self.assertRaisesRegex(release.ReleaseError, "publishing refused"):
                        release.ensure_unpublished("v1.2.3", "owner/repo", "fake-test-token")

    def test_invalid_tag_or_missing_token_never_sends_request(self):
        with patch.object(release, "urlopen") as request:
            with self.assertRaises(ValueError):
                release.ensure_unpublished("v1.2.3-ci", "owner/repo", "fake-test-token")
            with self.assertRaises(release.ReleaseError):
                release.ensure_unpublished("v1.2.3", "owner/repo", "")
            request.assert_not_called()

    def test_cli_returns_nonzero_before_packaging_when_publication_is_rejected(self):
        with patch.object(release.sys, "argv", ["release.py", "--check-publish", "v1.2.3", "--repository", "owner/repo"]), \
                patch.object(release, "ensure_unpublished", side_effect=release.ReleaseError("already published")), \
                patch.object(release, "build_archive") as build, contextlib.redirect_stderr(io.StringIO()) as errors:
            self.assertEqual(release.main(), 1)
            build.assert_not_called()
        self.assertIn("already published", errors.getvalue())


if __name__ == "__main__":
    unittest.main()
