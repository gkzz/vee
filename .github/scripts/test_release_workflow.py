import json
import subprocess
import tempfile
import unittest
from pathlib import Path

import yaml


WORKFLOW = Path(__file__).resolve().parents[1] / "workflows/release.yml"
JOBS = yaml.load(WORKFLOW.read_text(), Loader=yaml.BaseLoader)["jobs"]
SHA = "a" * 40


class ReleaseTests(unittest.TestCase):
    def test_dispatch_gate(self):
        job = JOBS["tag"]
        self.assertEqual(job["needs"], "archives")
        self.assertEqual(job["permissions"], {"contents": "write"})
        self.assertIn("github.event_name == 'workflow_dispatch'", job["if"])
        self.assertIn("github.ref == 'refs/heads/main'", job["if"])
        self.assertIn("inputs.tag != ''", job["if"])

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
        script = JOBS["tag"]["steps"][-2]["run"]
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


    def test_publish(self):
        upload = JOBS["archives"]["steps"][-1]
        self.assertIn("inputs.publish", upload["if"])
        download, verify, _, publish = JOBS["tag"]["steps"]
        self.assertEqual(download["with"]["name"], upload["with"]["name"])
        for step in (download, verify, publish):
            self.assertEqual(step["if"], "inputs.publish")
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            gh = root / "gh"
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
  "release upload v0.0.1 "*) [[ $MODE != failure ]] ;;
  "api repos/o/r/commits/tags/v0.0.1 --jq .sha")
    if [[ $MODE == tag_error ]]; then exit 1; fi
    if [[ $MODE == moved ]]; then echo other; else echo "$GITHUB_SHA"; fi ;;
  "api repos/o/r/releases/42")
    if [[ $MODE == unavailable ]]; then exit 1; fi
    echo "$AFTER" ;;
  "api -X PATCH repos/o/r/releases/42 -F draft=false") ;;
  *) exit 2 ;;
esac
""")
            gh.chmod(0o700)
            dist = root / "dist"
            dist.mkdir()
            for system in ("linux", "darwin", "windows"):
                ext = "zip" if system == "windows" else "tar.gz"
                for arch in ("amd64", "arm64"):
                    (dist / f"vee_{SHA}_{system}_{arch}.{ext}").write_text("fixture")
            subprocess.run(["bash", "-ec", "sha256sum vee_*_linux_* vee_*_darwin_* vee_*_windows_* > checksums.txt"], cwd=dist, check=True)
            env = dict(PATH=tmp + ":/usr/bin", GITHUB_SHA=SHA, RELEASE_TAG="v0.0.1",
                       GITHUB_SERVER_URL="https://github.com", GH_REPO="o/r",
                       GITHUB_STEP_SUMMARY=str(root / "summary"))
            subprocess.run(["bash", "-c", verify["run"]], cwd=tmp, env=env, check=True)
            modes = ("new", "draft", "public", "extra", "failure", "error", "malformed",
                     "duplicate", "moved", "unavailable", "published", "retagged", "missing",
                     "added", "replaced", "incomplete", "tag_error", "changed_id")
            for mode in modes:
                with self.subTest(mode=mode):
                    draft = dict(id=42, tag_name="v0.0.1", draft=mode != "public", assets=[])
                    if mode == "draft":
                        draft["assets"].append({"name": "checksums.txt"})
                    if mode == "extra":
                        draft["assets"].append({"name": "stale.zip"})
                    assets = [dict(name=p.name, state="uploaded") for p in dist.iterdir()]
                    after = dict(draft, assets=assets)
                    if mode == "published":
                        after["draft"] = False
                    if mode == "changed_id":
                        after["id"] = 43
                    if mode == "retagged":
                        after["tag_name"] = "v0.0.2"
                    if mode == "missing":
                        assets.pop()
                    if mode == "added":
                        assets.append(dict(name="unexpected", state="uploaded"))
                    if mode == "replaced":
                        assets[0]["name"] = "unexpected"
                    if mode == "incomplete":
                        assets[0]["state"] = "starter"
                    calls = root / "calls"
                    calls.write_text("")
                    result = subprocess.run(["bash", "-c", publish["run"]], cwd=tmp,
                        env=dict(env, MODE=mode, DRAFT=json.dumps(draft), AFTER=json.dumps(after)),
                        capture_output=True)
                    success = mode in ("new", "draft")
                    self.assertEqual(result.returncode == 0, success, result.stderr)
                    log = calls.read_text()
                    self.assertEqual("POST" in log, mode == "new")
                    blocked = mode in ("public", "extra", "error", "malformed", "duplicate")
                    self.assertEqual("release upload" in log, not blocked)
                    self.assertEqual("PATCH" in log, success)
                    if success:
                        self.assertLess(log.index("release upload"), log.index("api repos/o/r/releases/42"))
                        self.assertLess(log.index("release upload"), log.index("commits/tags"))
                        self.assertLess(log.index("commits/tags"), log.index("PATCH"))
                        for asset in dist.iterdir():
                            self.assertIn(asset.name, log)
            next(dist.glob("*.zip")).write_text("corrupt")
            result = subprocess.run(["bash", "-c", verify["run"]], cwd=tmp, env=env, capture_output=True)
            self.assertNotEqual(result.returncode, 0)


if __name__ == "__main__":
    unittest.main()
