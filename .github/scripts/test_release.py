"""Offline tests for release preparation and publication guards."""

import hashlib
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch

import yaml

import release


class VersionBumpTests(unittest.TestCase):
    def test_patch_minor_and_major(self):
        self.assertEqual(release.bump("0.0.0", "patch"), "0.0.1")
        self.assertEqual(release.bump("0.0.1", "minor"), "0.1.0")
        self.assertEqual(release.bump("0.1.0", "major"), "1.0.0")

    def test_rejects_invalid_versions_and_kinds(self):
        for version in ("", "v1.2.3", "01.2.3", "1.2", "1.2.3-rc.1"):
            with self.subTest(version=version), self.assertRaises(ValueError):
                release.bump(version, "patch")
        with self.assertRaises(ValueError):
            release.bump("1.2.3", "pre")


class ReleaseCandidateTests(unittest.TestCase):
    def test_release_pr(self):
        head = {"repo": {"full_name": "gkzz/vee"}, "ref": "release/0.0.1"}
        pr = dict(merged=True, base={"ref": "main"}, head=head, title="v0.0.1",
                  labels=[{"name": "Type: Release"}], body="Notes", merge_commit_sha="b" * 40)
        self.assertEqual(release.candidate(pr, "gkzz/vee", "0.0.1"), "b" * 40)
        for change in (
            dict(merged=False), dict(base={"ref": "other"}), dict(labels=[]),
            dict(head=dict(head, repo={"full_name": "fork/vee"})),
            dict(head=dict(head, ref="feature/0.0.1")),
            dict(title="Release 0.0.1"), dict(body=" "), dict(merge_commit_sha="invalid"),
        ):
            with self.subTest(change=change), self.assertRaises(ValueError):
                release.candidate(pr | change, "gkzz/vee", "0.0.1")


@patch.dict("os.environ", GITHUB_REPOSITORY="gkzz/vee", GITHUB_SHA="a" * 40, GITHUB_ACTOR="maintainer")
class ReleasePreparationTests(unittest.TestCase):
    def test_prepares_version_file_notes_branch_and_pr(self):
        gh = Mock(side_effect=[[], [], {"body": "Generated notes"}, {},
                               {"sha": "blob"}, {}, "url"])
        self.assertEqual(release.prepare("0.0.0", "patch", gh=gh), "url")
        pulls, tags, notes, branch, blob, update, pr = [c.args for c in gh.call_args_list]
        api = "repos/gkzz/vee"
        self.assertEqual(pulls, ("api", f"{api}/pulls?state=open&per_page=100", "--paginate", "--slurp"))
        self.assertIn(f"{api}/git/matching-refs/tags/v0.0.1", tags)
        self.assertIn(f"{api}/releases/generate-notes", notes)
        self.assertIn("previous_tag_name=archive/review-engine-v1", notes)
        self.assertIn("target_commitish=" + "a" * 40, notes)
        self.assertIn(f"{api}/git/refs", branch)
        self.assertIn(f"{api}/contents/VERSION?ref=" + "a" * 40, blob)
        self.assertIn(f"{api}/contents/VERSION", update)
        self.assertIn("message=chore(release): v0.0.1", update)
        self.assertIn("content=MC4wLjEK", update)
        self.assertEqual(pr[:2], ("pr", "create"))
        self.assertEqual(dict(zip(pr[2::2], pr[3::2])), {
            "--repo": "gkzz/vee", "--base": "main", "--head": "release/0.0.1",
            "--title": "v0.0.1", "--body": "Generated notes",
            "--label": "Type: Release", "--assignee": "maintainer",
        })

    def test_later_notes_start_at_previous_version(self):
        gh = Mock(side_effect=[[], [], {"body": ""}])
        with self.assertRaises(ValueError):
            release.prepare("0.0.1", "minor", gh=gh)
        self.assertIn("previous_tag_name=v0.0.1", gh.call_args.args)
        self.assertIn("tag_name=v0.1.0", gh.call_args.args)

    def test_stops_before_writes(self):
        head = {"ref": "release/0.0.1", "repo": {"full_name": "gkzz/vee"}}
        pages = [[], [{"head": head}]]
        for responses, error in (
            ([pages], ValueError),
            ([[], [{"ref": "refs/tags/v0.0.1"}]], ValueError),
            ([[], [], RuntimeError("API unavailable")], RuntimeError),
        ):
            gh = Mock(side_effect=responses)
            with self.subTest(responses=responses), self.assertRaises(error):
                release.prepare("0.0.0", "patch", gh=gh)
            self.assertEqual(gh.call_count, len(responses))


@patch.dict("os.environ", GITHUB_REPOSITORY="gkzz/vee")
class PublishTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dist = Path(tmp.name)
        self.sha = "a" * 40
        self.notes = "Reviewed $(false)\n\n'quoted'"
        lines = []
        for system in ("linux", "darwin", "windows"):
            for arch in ("amd64", "arm64"):
                ext = "zip" if system == "windows" else "tar.gz"
                self.file = self.dist / f"vee_{self.sha}_{system}_{arch}.{ext}"
                self.file.write_bytes(b"archive")
                lines.append(f"{hashlib.sha256(b'archive').hexdigest()}  {self.file.name}\n")
        (self.dist / "checksums.txt").write_text("".join(lines))

    def publish(self, *responses):
        self.gh = Mock(side_effect=responses)
        return release.publish(self.dist, "v0.0.1", self.sha, self.notes, gh=self.gh)

    def test_new_tag_and_reviewed_notes(self):
        self.publish("", [], {}, {"sha": self.sha}, "url")
        calls = [c.args for c in self.gh.call_args_list]
        self.assertIn("sha=" + self.sha, calls[2])
        self.assertIn("ref=refs/tags/v0.0.1", calls[2])
        self.assertEqual(calls[-1][:3], ("release", "create", "v0.0.1"))
        self.assertIn("--verify-tag", calls[-1])
        self.assertIn("--notes-file", calls[-1])
        self.assertEqual(self.gh.call_args.kwargs["stdin"], self.notes)
        self.assertIn(str(self.file), calls[-1])

    def test_resume_and_propagate_failure(self):
        refs = [{"ref": "refs/tags/v0.0.1"}]
        with self.assertRaises(subprocess.CalledProcessError):
            self.publish("", refs, {"sha": self.sha}, subprocess.CalledProcessError(1, "gh"))
        self.assertEqual(self.gh.call_count, 4)
        self.publish("", refs, {"sha": self.sha}, "url")
        self.assertEqual(self.gh.call_count, 4)

    def test_conflict_or_existing_release(self):
        with self.assertRaises(ValueError):
            self.publish("", [{"ref": "refs/tags/v0.0.1"}], {"sha": "b"*40})
        for state in ("draft", "published"):
            with self.assertRaises(ValueError):
                self.publish(state)
            self.assertEqual(self.gh.call_count, 1)

    def test_bad_artifacts_never_reach_github(self):
        for change in (lambda: self.file.write_bytes(b"changed"), self.file.unlink,
                       lambda: self.file.rename(self.dist / "extra")):
            self.file.write_bytes(b"archive")
            change()
            with self.assertRaises(ValueError):
                self.publish()
            self.gh.assert_not_called()

    def test_extra_file(self):
        (self.dist / "extra").write_bytes(b"extra")
        with self.assertRaises(ValueError):
            self.publish()
        self.gh.assert_not_called()

    def test_tag_creation_failure(self):
        with self.assertRaises(subprocess.CalledProcessError):
            self.publish("", [], subprocess.CalledProcessError(1, "gh"))
        self.assertEqual(self.gh.call_count, 3)


class WorkflowTests(unittest.TestCase):
    def test_archive_smoke_test_and_publish_permissions(self):
        workflows = Path(__file__).resolve().parents[1] / "workflows"
        workflow = yaml.load((workflows / "release.yml").read_text(), Loader=yaml.BaseLoader)
        self.assertIn("workflow_dispatch", workflow["on"])
        self.assertEqual(workflow["on"]["pull_request"]["types"],
                         ["opened", "reopened", "synchronize", "closed"])
        self.assertEqual(workflow["permissions"], {})
        jobs = workflow["jobs"]
        self.assertEqual(jobs["archives"]["permissions"], {"contents": "read"})
        self.assertIn("vars.RELEASE_APPROVED_TAG", jobs["archives"]["if"])
        self.assertEqual(jobs["publish"]["needs"], "archives")
        self.assertIn("github.event.action == 'closed'", jobs["publish"]["if"])
        steps = jobs["archives"]["steps"]
        self.assertIn("mise exec go -- make smoke-test-archives", [s.get("run") for s in steps])
        upload = next(s for s in steps if s.get("id") == "upload")
        self.assertEqual(upload["if"], "github.event.action == 'closed'")
        self.assertEqual(jobs["publish"]["permissions"], {"contents": "write"})
        self.assertEqual(jobs["comment"]["permissions"], {"pull-requests": "write"})
        for job in ("archives", "publish"):
            checkout = next(step for step in jobs[job]["steps"]
                            if step.get("uses", "").startswith("actions/checkout@"))
            self.assertIn("github.event.pull_request.merge_commit_sha", checkout["with"]["ref"])
            self.assertEqual(checkout["with"]["persist-credentials"], "false")
