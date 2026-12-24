import hashlib
import json
import subprocess
import tempfile
import unittest
from pathlib import Path

import yaml


WORKFLOW = Path(__file__).resolve().parents[1] / "workflows/release.yml"
CONFIG = yaml.load(WORKFLOW.read_text(), Loader=yaml.BaseLoader)
JOBS = CONFIG["jobs"]
SHA = "a" * 40


class ReleaseTests(unittest.TestCase):
    def test_dispatch_gate(self):
        self.assertEqual(CONFIG["permissions"], {"contents": "read"})
        self.assertEqual(set(CONFIG["on"]), {"pull_request", "workflow_dispatch"})
        self.assertEqual(CONFIG["on"]["workflow_dispatch"]["inputs"]["publish"]["default"], "false")
        self.assertEqual(set(JOBS), {"archives", "tag", "publish"})
        self.assertEqual(JOBS["archives"].get("permissions", CONFIG["permissions"]), {"contents": "read"})
        gate = "github.event_name == 'workflow_dispatch' && github.ref == 'refs/heads/main' && inputs.tag != ''"
        self.assertEqual(JOBS["tag"]["needs"], "archives")
        self.assertEqual(JOBS["tag"]["if"], gate)
        self.assertEqual(JOBS["publish"]["needs"], ["archives", "tag"])
        self.assertEqual(JOBS["publish"]["if"], gate + " && inputs.publish")
        for name in ("tag", "publish"):
            job = JOBS[name]
            self.assertNotIn("environment", job)
            self.assertEqual(job["permissions"], {"contents": "write"})
            self.assertEqual(job["concurrency"], {
                "group": "release-tag-${{ inputs.tag }}", "cancel-in-progress": "false"
            })
        steps = JOBS["archives"]["steps"]
        self.assertEqual(steps[0]["if"], "github.event_name == 'workflow_dispatch' && (inputs.tag != '' || inputs.publish)")
        self.assertNotIn("commits/tags/", str(steps))
        self.assertEqual(steps[-1]["if"], "github.event_name == 'workflow_dispatch' && inputs.publish && inputs.tag != ''")
        self.assertEqual(steps[-1]["with"]["name"], JOBS["publish"]["steps"][0]["with"]["name"])
        self.assertNotIn("git/refs", str(JOBS["publish"]))
        self.assertNotIn("--clobber", str(JOBS["publish"]))
        self.assertNotIn("DELETE", str(JOBS["publish"]))

    def test_validation(self):
        script = JOBS["archives"]["steps"][0]["run"]
        for tag in ["", "v0.0.1", "v12.3.45", "v01.2.3", "v1.0", "1.2.3", "v1.2.3-rc", "v1.2.3\n"]:
            for ref in ["refs/heads/main", "refs/heads/topic"]:
                result = subprocess.run(["bash", "-c", script], env={
                    "GITHUB_REF": ref, "RELEASE_TAG": tag
                }, capture_output=True)
                valid = tag in ("v0.0.1", "v12.3.45") and ref == "refs/heads/main"
                self.assertEqual(result.returncode == 0, valid, (tag, ref))

    def test_create_and_resolve(self):
        script = JOBS["tag"]["steps"][0]["run"]
        with tempfile.TemporaryDirectory() as tmp:
            gh = Path(tmp) / "gh"
            gh.write_text("""#!/bin/bash
echo "$*" >> calls
case "$*" in
  "api repos/o/r/git/matching-refs/tags/v0.0.1")
    if [[ $MODE == error ]]; then exit 1; fi
    if [[ $MODE == invalid ]]; then echo null; exit 0; fi
    if [[ $MODE == new || $MODE == race ]]; then echo '[]'; else
      echo '[{"ref":"refs/tags/v0.0.1","object":{"type":"'$MODE'"}}]'
    fi ;;
  "api -X POST repos/o/r/git/refs -f ref=refs/tags/v0.0.1 -f sha=$GITHUB_SHA") [[ $MODE == new ]] ;;
  "api repos/o/r/commits/tags/v0.0.1 --jq .sha") echo "$TARGET" ;;
  *) exit 2 ;;
esac
""")
            gh.chmod(0o700)
            for mode in ["new", "commit", "tag", "error", "invalid", "race"]:
                for target in [SHA, "b" * 40]:
                    calls = Path(tmp) / "calls"
                    summary = Path(tmp) / "summary"
                    calls.write_text("")
                    summary.write_text("")
                    result = subprocess.run(["bash", "-c", script], cwd=tmp, capture_output=True,
                        env=dict(PATH=tmp + ":/usr/bin", MODE=mode, TARGET=target,
                                 GITHUB_REPOSITORY="o/r", GITHUB_SHA=SHA, RELEASE_TAG="v0.0.1",
                                 GITHUB_SERVER_URL="https://github.com", GITHUB_STEP_SUMMARY=str(summary)))
                    success = target == SHA and mode not in ("error", "invalid")
                    self.assertEqual(result.returncode == 0, success, (mode, result.stderr))
                    self.assertEqual(calls.read_text().count("POST"), int(mode in ("new", "race")))
                    if success:
                        self.assertIn("/tree/v0.0.1", summary.read_text())
                        self.assertIn("/commit/" + SHA, summary.read_text())
                    else:
                        self.assertEqual(summary.read_text(), "")


class PublishTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.calls = self.root / "calls"
        self.dist = self.root / "dist"
        self.dist.mkdir()
        for system in ("linux", "darwin", "windows"):
            ext = "zip" if system == "windows" else "tar.gz"
            for arch in ("amd64", "arm64"):
                name = f"vee_{SHA}_{system}_{arch}.{ext}"
                (self.dist / name).write_text(name)
        subprocess.run(["bash", "-ec", "sha256sum vee_*_linux_* vee_*_darwin_* vee_*_windows_* > checksums.txt"],
                       cwd=self.dist, check=True)
        self.assets = [
            dict(name=p.name, state="uploaded", digest="sha256:" + hashlib.sha256(p.read_bytes()).hexdigest())
            for p in sorted(self.dist.iterdir())
        ]
        self.draft = dict(id=42, tag_name="v0.0.1", draft=True, assets=[])
        self.after = dict(self.draft, assets=self.assets)
        self.env = dict(PATH=tmp.name + ":/usr/bin", GITHUB_SHA=SHA, RELEASE_TAG="v0.0.1",
                        GITHUB_SERVER_URL="https://github.com", GH_REPO="o/r", GITHUB_REPOSITORY="o/r",
                        GITHUB_STEP_SUMMARY=str(self.root / "summary"))
        gh = self.root / "gh"
        gh.write_text("""#!/bin/bash
echo "$*" >> calls
case "$*" in
  "api --paginate --slurp repos/o/r/releases?per_page=100")
    case "$MODE" in
      error) exit 1 ;;
      malformed) echo '[{}]' ;;
      new) echo '[[]]' ;;
      duplicate) echo "[[$DRAFT],[$DRAFT]]" ;;
      *) echo "[[],[$DRAFT]]" ;;
    esac ;;
  "api -X POST repos/o/r/releases -f tag_name=v0.0.1 -F draft=true "*) echo "$DRAFT" ;;
  "release upload v0.0.1 "*)
    if [[ $MODE == failure ]]; then echo "$4" > transferred; exit 1; fi ;;
  "api repos/o/r/commits/tags/v0.0.1 --jq .sha")
    if [[ $MODE == absent ]]; then exit 1; fi
    if [[ $MODE == wrong ]]; then echo other; exit 0; fi
    if grep -q 'api repos/o/r/releases/42' calls; then
      if [[ $MODE == tag_error ]]; then exit 1; fi
      if [[ $MODE == moved ]]; then echo other; exit 0; fi
    fi
    echo "$GITHUB_SHA" ;;
  "api repos/o/r/releases/42")
    if [[ $MODE == unavailable ]]; then exit 1; fi
    echo "$AFTER" ;;
  "api -X PATCH repos/o/r/releases/42 -F draft=false") ;;
  *) exit 2 ;;
esac
""")
        gh.chmod(0o700)

    def run_step(self, step, mode="draft", **data):
        return subprocess.run(["bash", "-c", step["run"]], cwd=self.root, capture_output=True,
                              env=dict(self.env, MODE=mode, **data))

    def publish(self, mode="draft", *, success=False, draft=None, after=None):
        self.calls.write_text("")
        result = self.run_step(JOBS["publish"]["steps"][-1], mode,
                               DRAFT=json.dumps(draft or self.draft), AFTER=json.dumps(after or self.after))
        log = self.calls.read_text()
        self.assertNotIn("--clobber", log)
        self.assertNotIn("DELETE", log)
        self.assertNotIn("git/refs", log)
        self.assertEqual(log.count("PATCH"), int(success), log)
        self.assertEqual(log.count("POST"), int(mode == "new"), log)
        self.assertEqual(result.returncode == 0, success, result.stderr)
        if success:
            self.assertLess(log.index("commits/tags"), log.index("releases?"))
            self.assertLess(log.index("api repos/o/r/releases/42"), log.rindex("commits/tags"))
            self.assertLess(log.rindex("commits/tags"), log.index("PATCH"))
            if "release upload" in log:
                self.assertLess(log.rindex("release upload"), log.index("api repos/o/r/releases/42"))
        return [path for line in log.splitlines() if line.startswith("release upload ")
                for path in line.split()[3:]]

    def test_download(self):
        verify = JOBS["publish"]["steps"][1]
        self.assertEqual(self.run_step(verify).returncode, 0)
        next(self.dist.glob("*.zip")).write_text("corrupt")
        self.assertNotEqual(self.run_step(verify).returncode, 0)

    def test_stop_if_tag_disappears_or_moves_after_tag_job(self):
        for mode in ("absent", "wrong"):
            self.assertEqual(self.publish(mode), [])
            self.assertNotIn("releases?", self.calls.read_text())

    def test_resume(self):
        paths = ["dist/" + a["name"] for a in self.assets]
        self.assertCountEqual(self.publish("new", success=True), paths)
        self.assertCountEqual(self.publish(success=True), paths)
        self.assertCountEqual(self.publish(success=True, draft=dict(self.draft, assets=self.assets[:3])), paths[3:])
        self.assertEqual(self.publish(success=True, draft=self.after), [])
        self.assertNotIn("release upload", self.calls.read_text())

    def test_interrupted_upload(self):
        self.publish("failure")
        saved = Path((self.root / "transferred").read_text().strip()).name
        existing = [a for a in self.assets if a["name"] == saved]
        self.assertEqual(len(existing), 1)
        uploaded = self.publish(success=True, draft=dict(self.draft, assets=existing))
        self.assertCountEqual(uploaded, ["dist/" + a["name"] for a in self.assets if a["name"] != saved])

    def test_lookup_and_publication_errors(self):
        for mode in ("error", "malformed", "duplicate"):
            with self.subTest(mode=mode):
                self.assertEqual(self.publish(mode), [])
        for mode in ("unavailable", "moved", "tag_error"):
            with self.subTest(mode=mode):
                self.assertEqual(len(self.publish(mode)), 7)
        self.assertEqual(self.publish(draft=dict(self.draft, draft=False)), [])
        for change in (dict(draft=False), dict(id=43), dict(tag_name="v0.0.2"), dict(assets=self.assets[:-1])):
            with self.subTest(change=list(change)):
                self.assertEqual(len(self.publish(after=dict(self.after, **change))), 7)

    def test_reject_invalid_assets_before_and_after_upload(self):
        manifest, archive, *rest = self.assets
        self.assertEqual(manifest["name"], "checksums.txt")
        wrong = "sha256:" + "0" * 64
        cases = {
            "checksum mismatch": [dict(manifest, digest=wrong), archive, *rest],
            "archive mismatch": [manifest, dict(archive, digest=wrong), *rest],
            "missing digest": [manifest, dict(name=archive["name"], state="uploaded"), *rest],
            "null digest": [manifest, dict(archive, digest=None), *rest],
            "invalid digest": [manifest, dict(archive, digest="sha256:xyz"), *rest],
            "duplicate": [manifest, manifest, *rest],
            "additional duplicate": [*self.assets, archive],
            "unexpected": [manifest, dict(archive, name="unexpected"), *rest],
            "extra": [*self.assets, dict(archive, name="stale.zip")],
            "incomplete": [manifest, dict(archive, state="starter"), *rest],
        }
        for name, assets in cases.items():
            with self.subTest(case=name):
                self.assertEqual(self.publish(draft=dict(self.draft, assets=assets)), [])
                self.assertEqual(len(self.publish(after=dict(self.after, assets=assets))), 7)
        # A conflict must also block uploads of unrelated missing files.
        self.assertEqual(self.publish(draft=dict(self.draft, assets=[dict(archive, digest=wrong)])), [])


if __name__ == "__main__":
    unittest.main()
