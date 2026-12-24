"""Offline tests for release preparation and publication guards."""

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
    def valid_pr(self):
        return {
            "merged": True,
            "base": {"ref": "main"},
            "head": {
                "repo": {"full_name": "gkzz/vee"},
                "ref": "release/0.0.1",
            },
            "title": "v0.0.1",
            "labels": [{"name": "Type: Release"}],
            "body": "Reviewed notes",
            "merge_commit_sha": "b" * 40,
        }

    def test_accepts_release_pr_and_returns_its_merge_commit(self):
        self.assertEqual(
            release.candidate(self.valid_pr(), "gkzz/vee", "0.0.1"),
            "b" * 40,
        )

    def test_rejects_non_release_or_inconsistent_pr(self):
        mutations = (
            lambda pr: pr.update(merged=False),
            lambda pr: pr["base"].update(ref="other"),
            lambda pr: pr["head"]["repo"].update(full_name="fork/vee"),
            lambda pr: pr["head"].update(ref="feature/0.0.1"),
            lambda pr: pr.update(title="Release 0.0.1"),
            lambda pr: pr.update(labels=[]),
            lambda pr: pr.update(merge_commit_sha="not-a-sha"),
        )
        for mutate in mutations:
            pr = self.valid_pr()
            mutate(pr)
            with self.subTest(pr=pr), self.assertRaises(ValueError):
                release.candidate(pr, "gkzz/vee", "0.0.1")


@patch.dict("os.environ", GITHUB_REPOSITORY="gkzz/vee", GITHUB_SHA="a" * 40, GITHUB_ACTOR="maintainer")
class ReleasePreparationTests(unittest.TestCase):
    def test_prepares_version_file_notes_branch_and_pr(self):
        gh = Mock(
            side_effect=[
                [[]],  # no open release PRs
                [],  # no matching tag refs
                {"body": "Generated notes"},
                {},  # create git ref
                {"sha": "version-file-sha"},
                {},  # update VERSION
                "https://github.com/gkzz/vee/pull/300",
            ]
        )
        result = release.prepare("0.0.0", "patch", gh=gh)

        calls = [call.args for call in gh.call_args_list]
        self.assertEqual(calls[0], (
            "api",
            "repos/gkzz/vee/pulls?state=open&per_page=100",
            "--paginate",
            "--slurp",
        ))
        self.assertIn("repos/gkzz/vee/git/matching-refs/tags/v0.0.1", calls[1])
        self.assertIn("repos/gkzz/vee/releases/generate-notes", calls[2])
        self.assertIn("previous_tag_name=archive/review-engine-v1", calls[2])
        self.assertIn("target_commitish=" + "a" * 40, calls[2])
        self.assertIn("message=chore(release): v0.0.1", calls[5])
        self.assertIn("content=MC4wLjEK", calls[5])
        self.assertIn("maintainer", calls[6])
        self.assertIn("repos/gkzz/vee/git/refs", calls[3])
        self.assertIn("repos/gkzz/vee/contents/VERSION?ref=" + "a" * 40, calls[4])
        self.assertIn("repos/gkzz/vee/contents/VERSION", calls[5])
        self.assertEqual(calls[6][0:2], ("pr", "create"))
        self.assertIn("--body", calls[6])
        self.assertIn("Generated notes", calls[6])
        self.assertIn("--head", calls[6])
        self.assertIn("release/0.0.1", calls[6])
        self.assertIn("--label", calls[6])
        self.assertIn("Type: Release", calls[6])
        self.assertIn("--title", calls[6])
        self.assertIn("v0.0.1", calls[6])
        self.assertEqual(result, "https://github.com/gkzz/vee/pull/300")

    def test_later_notes_start_at_previous_version(self):
        gh = Mock(side_effect=[[[]], [], {"body": ""}])
        with self.assertRaises(ValueError):
            release.prepare("0.0.1", "minor", gh=gh)
        self.assertIn("previous_tag_name=v0.0.1", gh.call_args.args)
        self.assertIn("tag_name=v0.1.0", gh.call_args.args)

    def test_stops_before_writes_when_release_pr_exists(self):
        gh = Mock(return_value=[[{"head": {"ref": "release/0.0.1", "repo": {"full_name": "gkzz/vee"}}}]])
        with self.assertRaises((ValueError, RuntimeError)):
            release.prepare("0.0.0", "patch", gh=gh)
        self.assertEqual(gh.call_count, 1)

    def test_stops_when_tag_exists(self):
        gh = Mock(side_effect=[ [[]], [{"ref": "refs/tags/v0.0.1"}] ])
        with self.assertRaises((ValueError, RuntimeError)):
            release.prepare("0.0.0", "patch", gh=gh)
        self.assertEqual(gh.call_count, 2)

    def test_stops_when_release_notes_generation_fails(self):
        gh = Mock(side_effect=[[[]], [], RuntimeError("API unavailable")])
        with self.assertRaises(RuntimeError):
            release.prepare("0.0.0", "patch", gh=gh)
        self.assertEqual(gh.call_count, 3)


class WorkflowTests(unittest.TestCase):
    def test_merge_only_and_permissions(self):
        workflows = Path(__file__).resolve().parents[1] / "workflows"
        workflow = yaml.load((workflows / "release.yml").read_text(), Loader=yaml.BaseLoader)
        self.assertEqual(workflow["on"], {"pull_request": {"branches": ["main"], "types": ["closed"]}})
        self.assertEqual(workflow["permissions"], {})
        jobs = workflow["jobs"]
        self.assertEqual(jobs["archives"]["permissions"], {"contents": "read"})
        self.assertIn("vars.RELEASE_APPROVED_TAG", jobs["archives"]["if"])
        self.assertEqual(jobs["publish"]["needs"], "archives")
        self.assertEqual(jobs["publish"]["permissions"], {"contents": "write"})
        self.assertEqual(jobs["comment"]["permissions"], {"pull-requests": "write"})
        for job in ("archives", "publish"):
            checkout = next(step for step in jobs[job]["steps"]
                            if step.get("uses", "").startswith("actions/checkout@"))
            self.assertEqual(checkout["with"]["ref"], "${{ github.event.pull_request.merge_commit_sha }}")
            self.assertEqual(checkout["with"]["persist-credentials"], "false")
