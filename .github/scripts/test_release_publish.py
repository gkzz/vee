import hashlib
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch

import release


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
