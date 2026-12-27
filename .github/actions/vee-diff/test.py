"""Exercise the Renovate adapter without a runner or network access."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

import yaml

ACTION = Path(__file__).resolve().parent
WORKFLOW = ACTION.parents[1] / "workflows/test.yml"


class Wiring(unittest.TestCase):
    def test_optional_summary_build(self):
        steps = yaml.safe_load(WORKFLOW.read_text())["jobs"]["vee-diff"]["steps"]
        build, = [s for s in steps if "cmd/summary" in s.get("run", "")]
        self.assertIs(build.get("continue-on-error"), True)
        self.assertEqual(steps[-1]["env"]["VEE_GITHUB_SUMMARY"],
                         "${{ steps.summary.outputs.path }}")
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "output"
            mise = Path(directory) / "mise"
            mise.write_text('#!/bin/bash\nexit "$BUILD_STATUS"\n')
            mise.chmod(0o700)
            for status in (1, 0):
                output.write_text("")
                result = subprocess.run(["bash", "-ec", build["run"]], env=dict(
                    PATH=directory + os.pathsep + os.environ["PATH"], RUNNER_TEMP=directory, GITHUB_OUTPUT=str(output),
                    BUILD_STATUS=str(status)))
                self.assertEqual(result.returncode, status)
                self.assertEqual(output.read_text(), "" if status else f"path={directory}/vee-summary\n")

    def test_pnpm_summary_failure_preserves_status(self):
        action = ACTION.parent / "vee-pnpm-experimental" / "action.yml"
        step, = yaml.safe_load(action.read_text())["runs"]["steps"]
        with tempfile.TemporaryDirectory() as directory:
            (Path(directory) / "run.sh").write_text('exit "$COMPARE_STATUS"\n')
            go = Path(directory) / "go"
            go.write_text("""#!/bin/sh
echo "private build path" >&2
echo "::warning::private module"
exit 42
""")
            go.chmod(0o700)
            for status in (0, 2):
                with self.subTest(status=status):
                    result = subprocess.run(["bash", "-ec", step["run"]],
                                            capture_output=True, text=True, env=dict(
                        PATH=directory + os.pathsep + os.environ["PATH"],
                        COMPARE_STATUS=str(status), GITHUB_ACTION_PATH=directory))
                    self.assertEqual(result.returncode, status)
                    self.assertEqual(result.stdout, "")
                    self.assertEqual(result.stderr, "Summary unavailable.\n")

    def test_experimental_failure_summary(self):
        action = ACTION.parent / "vee-pnpm-experimental" / "action.yml"
        step, = yaml.safe_load(action.read_text())["runs"]["steps"]
        with tempfile.TemporaryDirectory() as directory:
            summary = Path(directory) / "summary"
            result = subprocess.run(["bash", "-ec", step["run"]], env=dict(
                os.environ, GOPROXY="off", BASE="invalid", HEAD_SHA="invalid",
                GITHUB_ACTION_PATH=str(action.parent), GITHUB_STEP_SUMMARY=str(summary)))
            self.assertEqual(result.returncode, 1)
            self.assertIn("pnpm-research", summary.read_text())
            self.assertIn("Check the Git diff", summary.read_text())

    def test_trial_policy(self):
        workflow = yaml.safe_load(WORKFLOW.read_text())
        job = workflow["jobs"]["vee-diff"]
        permissions = job.get("permissions", workflow.get("permissions"))
        self.assertEqual(permissions, {"contents": "read"})
        self.assertEqual(" ".join(job["if"].split()), (
            "github.event_name == 'pull_request' && "
            "github.event.pull_request.user.login == 'renovate[bot]' && "
            "github.event.pull_request.head.repo.full_name == github.repository"
        ))
        checkout, = [step for step in job["steps"]
                     if step.get("uses", "").startswith("actions/checkout@")]
        options = checkout["with"]
        self.assertEqual(options["ref"], "${{ github.event.pull_request.base.sha }}")
        self.assertEqual(options["fetch-depth"], 0)
        self.assertIs(options["persist-credentials"], False)

    def test_caller_and_action(self):
        workflow = yaml.safe_load(WORKFLOW.read_text())
        job = workflow["jobs"]["vee-diff"]
        self.assertIs(job["continue-on-error"], True)
        calls = [step for step in job["steps"]
                 if step.get("uses") == "./.github/actions/vee-diff"]
        self.assertEqual(len(calls), 1)
        inputs = {
            "base-sha": "${{ github.event.pull_request.base.sha }}",
            "head-sha": "${{ github.event.pull_request.head.sha }}",
            "vee-path": "${{ runner.temp }}/vee",
            "mise-lock": "true",
            "mise-min-version": "true",
        }
        self.assertEqual(calls[0].get("with"), inputs)
        for step in job["steps"]:
            self.assertNotIn("git diff --stat", step.get("run", ""))

        action = yaml.safe_load((ACTION / "action.yml").read_text())
        self.assertEqual(action["inputs"].keys(), inputs.keys())
        for name in ("vee-path", "base-sha", "head-sha"):
            self.assertIs(action["inputs"][name]["required"], False)
        for name in ("mise-lock", "mise-min-version"):
            self.assertEqual(action["inputs"][name]["default"], "false")
        self.assertEqual(action["runs"]["using"], "composite")
        compare, = action["runs"]["steps"]
        self.assertEqual(compare["id"], "compare")
        self.assertEqual(compare["shell"], "bash")
        self.assertEqual(compare["run"], 'bash "$GITHUB_ACTION_PATH/run.sh"')
        self.assertTrue((ACTION / "run.sh").is_file())
        for side in ("base", "head"):
            self.assertEqual(compare["env"]["PR_" + side.upper() + "_SHA"],
                             "${{ github.event.pull_request." + side + ".sha }}")
        for name in inputs:
            env = name.upper().replace("-", "_")
            self.assertEqual(compare["env"][env], "${{ inputs." + name + " }}")
        for name in ("diff-status", "show-status"):
            output = action["outputs"].get(name, {})
            self.assertEqual(output.get("value"), "${{ steps.compare.outputs." + name + " }}")


class Adapter(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        self.env = dict(PATH=os.environ["PATH"], HOME=tmp.name,
                        GIT_CONFIG_NOSYSTEM="1", RUNNER_TEMP=tmp.name,
                        GITHUB_OUTPUT=str(self.repo / "outputs"),
                        VEE_PATH=str(self.repo / "trusted vee"),
                        MISE_LOCK="true", MISE_MIN_VERSION="true")

        def git(*args):
            return subprocess.check_output(["git", *args], cwd=self.repo,
                                           env=self.env, text=True).strip()

        git("init", "-q")
        git("config", "user.name", "Trial")
        git("config", "user.email", "trial@example.invalid")
        git("commit", "--allow-empty", "-qm", "base")
        self.env["BASE_SHA"] = git("rev-parse", "HEAD")
        (self.repo / "::warning::filename").write_text("change\n")
        git("add", ".")
        git("commit", "-qm", "update")
        self.env["HEAD_SHA"] = git("rev-parse", "HEAD")
        binary = Path(self.env["VEE_PATH"])
        binary.write_text("""#!/usr/bin/env bash
set -eu
printf '%s\\n' "$@" >> calls
case "$1" in
  diff) printf '%s' "$REPORT"; exit "$DIFF" ;;
  show) [[ $# == 2 && $(cat "$2") == "$REPORT" ]] || exit 99
        if [[ $REPORT != invalid ]]; then
          python3 -c 'import json, sys
for value in json.load(sys.stdin).get("changes", []):
    print(value)' < "$2"
        fi
        exit "$SHOW" ;;
  *) exit 98 ;;
esac
""")
        binary.chmod(0o700)

    def invoke(self, report, diff, show, timeout=10):
        return subprocess.run(
            ["bash", ACTION / "run.sh"], cwd=self.repo,
            env=dict(self.env, REPORT=report, DIFF=str(diff), SHOW=str(show)),
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=timeout,
        )

    def check_case(self, report, diff, show, flags):
        for name in ("calls", "outputs"):
            (self.repo / name).unlink(missing_ok=True)
        result = self.invoke(report, diff, show)
        log = result.stdout
        self.assertEqual(result.returncode, int(bool(diff or show or not report)), log)
        args = (self.repo / "calls").read_text().splitlines()
        expected = ["diff", self.env["BASE_SHA"] + "..." + self.env["HEAD_SHA"], *flags, "--json"]
        if report:
            expected += ["show", args[-1]]
        self.assertEqual(args, expected)
        self.assertEqual(set((self.repo / "outputs").read_text().splitlines()),
                         {f"diff-status={diff}", f"show-status={show if report else 'skipped'}"})
        lines = log.splitlines()
        self.assertRegex(lines[0], r"^::stop-commands::[a-f0-9-]+$")
        self.assertEqual(lines[-1], "::" + lines[0].split("::")[-1] + "::")
        guarded = lines[1:-1]
        self.assertIn("::warning::filename", "\n".join(guarded))
        if report and report != "invalid":
            for value in json.loads(report).get("changes", []):
                self.assertIn(str(value), guarded)
        self.assertEqual(log.count(lines[-1]), 1)
        self.assertFalse(list(self.repo.glob("vee-diff.*")))

    def enable_summary(self):
        writer = self.repo / "summary-writer"
        subprocess.run(["go", "build", "-o", writer, "./internal/adapter/github/cmd/summary"],
                       cwd=ACTION.parents[2], env=dict(os.environ, GOPROXY="off"), check=True)
        self.env["VEE_GITHUB_SUMMARY"] = str(writer)
        summary = self.repo / "summary"
        self.env["GITHUB_STEP_SUMMARY"] = str(summary)
        return summary

    def test_review_summary(self):
        summary = self.enable_summary()
        change = "golang.org/x/mod v0.43.0 → v0.44.0"
        for status in (0, 1):
            summary.write_text("Earlier step\n")
            report = json.dumps({"changes": [change, "```\r# unexpected"]})
            result = self.invoke(report, status, status)
            self.assertEqual(result.returncode, status)
            text = summary.read_text()
            self.assertTrue(text.startswith("Earlier step\n"))
            self.assertIn("    " + change, text)
            self.assertIn("    # unexpected", text)
            self.assertEqual("diagnostics" in text, bool(status))
        for report in ("", "invalid"):
            summary.write_text("")
            self.assertEqual(self.invoke(report, 1, 1).returncode, 1)
            self.assertIn("No report", summary.read_text())

    def test_writer_failure_preserves_comparison_and_outputs(self):
        writer = self.repo / "failing writer"
        writer.write_text("#!/bin/sh\necho writer-called >&2\nexit 42\n")
        writer.chmod(0o700)
        self.env.update(VEE_GITHUB_SUMMARY=str(writer),
                        GITHUB_STEP_SUMMARY=str(self.repo / "summary"))
        for diff, show in [(0, 0), (1, 0), (0, 2), (1, 1)]:
            with self.subTest(diff=diff, show=show):
                outputs = self.repo / "outputs"
                outputs.unlink(missing_ok=True)
                result = self.invoke("{}", diff, show)
                self.assertIn("writer-called", result.stdout)
                self.assertIn("Summary unavailable.", result.stdout)
                self.assertEqual(result.returncode, int(bool(diff or show)))
                self.assertEqual(outputs.read_text().splitlines(),
                                 [f"diff-status={diff}", f"show-status={show}"])

    def test_large_summary_keeps_full_log(self):
        summary = self.enable_summary()
        binary = Path(self.env["VEE_PATH"])
        binary.write_text("""#!/usr/bin/env bash
if [[ $1 == diff ]]; then echo '{}'; exit; fi
printf '%0150000d\\nlast line\\n' 1
""")
        result = self.invoke("", 0, 0)
        self.assertEqual(result.returncode, 0)
        self.assertIn("last line", result.stdout)
        self.assertIn("Preview only", summary.read_text())
        self.assertNotIn("last line", summary.read_text())

    def test_pr_endpoints(self):
        self.env.update(GITHUB_EVENT_NAME="pull_request",
                        PR_BASE_SHA=self.env["BASE_SHA"], PR_HEAD_SHA=self.env["HEAD_SHA"],
                        BASE_SHA="", HEAD_SHA="")
        result = self.invoke("{}", 0, 0)
        self.assertEqual(result.returncode, 0, result.stdout)
        self.assertEqual((self.repo / "calls").read_text().splitlines()[1],
                         self.env["PR_BASE_SHA"] + "..." + self.env["PR_HEAD_SHA"])

    def test_explicit_inputs_skip_go_and_override_event(self):
        go = self.repo / "go"
        go.write_text("#!/bin/sh\ntouch called-go\nexit 1\n")
        go.chmod(0o700)
        self.env.update(PATH=str(self.repo) + os.pathsep + self.env["PATH"],
                        GITHUB_EVENT_NAME="pull_request", PR_BASE_SHA="bad", PR_HEAD_SHA="bad")
        self.check_case("{}", 0, 0, ["--mise-min-version", "--mise-lock"])
        self.assertFalse((self.repo / "called-go").exists())

    def test_reject_partial_or_unavailable_endpoints(self):
        base, head = self.env["BASE_SHA"], self.env["HEAD_SHA"]
        self.env.update(PR_BASE_SHA=base, PR_HEAD_SHA=head)
        for event, left, right in [("push", "", ""), ("pull_request", base, ""),
                                   ("pull_request", "", head)]:
            with self.subTest(event=event, left=left, right=right):
                self.env.update(GITHUB_EVENT_NAME=event, BASE_SHA=left, HEAD_SHA=right)
                result = self.invoke("{}", 0, 0)
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse((self.repo / "calls").exists())

    def test_build_from_action_source(self):
        # A caller workspace must not redirect the build or supply the CLI.
        (self.repo / "go.work").write_text("invalid workspace\n")
        (self.repo / "go.mod").write_text("module example.org/caller\n")
        cache, modules = subprocess.check_output(
            ["go", "env", "GOCACHE", "GOMODCACHE"], cwd=ACTION, text=True,
        ).splitlines()
        self.env.update(VEE_PATH="", GITHUB_ACTION_PATH=str(ACTION),
                        GOCACHE=cache, GOMODCACHE=modules, GOPROXY="off", GOSUMDB="off",
                        GOWORK=str(self.repo / "go.work"), MISE_MIN_VERSION="false", MISE_LOCK="false")
        config = self.repo / "goenv"
        config.write_text(f"GOFLAGS=-modfile=caller.mod\nGOMODCACHE={modules}\n")
        original = self.env
        for overrides in ({}, {"GOOS": "windows", "GOARCH": "arm64"}, {"GOENV": str(config)}):
            with self.subTest(overrides=overrides):
                self.env = dict(original, **overrides)
                if "GOENV" in overrides:
                    del self.env["GOMODCACHE"]
                (self.repo / "outputs").unlink(missing_ok=True)
                result = self.invoke("", 0, 0, timeout=120)
                self.assertEqual(result.returncode, 0, result.stdout)
                self.assertIn("No dependency changes.", result.stdout)
                self.assertEqual((self.repo / "outputs").read_text().splitlines(),
                                 ["diff-status=0", "show-status=0"])
                self.assertFalse(list(self.repo.glob("vee-diff.*")))

    def test_build_failure_skips_comparison(self):
        go = self.repo / "go"
        go.write_text("""#!/bin/sh
case "$1" in
  env) if [ "$2" = GOHOSTOS ]; then echo linux; else echo amd64; fi ;;
  list) echo 'github.com/gkzz/vee github.com/gkzz/vee/cmd/vee main' ;;
  build) echo '::warning::build failed' >&2; exit 1 ;;
  *) exit 2 ;;
esac
""")
        go.chmod(0o700)
        self.env.update(VEE_PATH="", GITHUB_ACTION_PATH=str(ACTION),
                        PATH=str(self.repo) + os.pathsep + self.env["PATH"])
        result = self.invoke("", 0, 0)
        self.assertNotEqual(result.returncode, 0)
        lines = result.stdout.splitlines()
        self.assertIn("::warning::build failed", lines[1:-1])
        self.assertEqual(lines[-1], "::" + lines[0].split("::")[-1] + "::")
        self.assertEqual((self.repo / "outputs").read_text().splitlines(),
                         ["diff-status=skipped", "show-status=skipped"])
        self.assertFalse(list(self.repo.glob("vee-diff.*")))

    def test_reject_wrong_action_source(self):
        root = self.repo / "other source"
        action = root / ".github/actions/vee-diff"
        action.mkdir(parents=True)
        (root / "go.mod").write_text("module example.org/other\n")
        (root / "cmd/vee").mkdir(parents=True)
        (root / "cmd/vee/main.go").write_text("package main\nfunc main() {}\n")
        self.env.update(VEE_PATH="", GITHUB_ACTION_PATH=str(action), GOPROXY="off")
        result = self.invoke("", 0, 0)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("unexpected vee source", result.stdout)
        self.assertEqual((self.repo / "outputs").read_text().splitlines(),
                         ["diff-status=skipped", "show-status=skipped"])
        self.assertFalse(list(self.repo.glob("vee-diff.*")))

    def test_outcomes(self):
        for report, diff, show in [
            ('{"complete":true,"changes":["::warning::from-report"]}', 0, 0),
            ('{"complete":true,"changes":[]}', 0, 0),
            ('{"complete":false,"changes":[1]}', 1, 0),
            # Raw statuses cannot distinguish these two replay outcomes.
            ('{"complete":false,"changes":["::stop-commands::from-report"]}', 1, 1),
            ('invalid', 1, 1),
            ('invalid', 0, 1),
            ('invalid', 0, 2),  # Synthetic argument error.
            ('', 0, 0), ('', 2, 0),
        ]:
            with self.subTest(report=report, diff=diff, show=show):
                self.check_case(report, diff, show, ["--mise-min-version", "--mise-lock"])

    def test_independent_options(self):
        self.env.update(MISE_LOCK="false")
        self.check_case("{}", 0, 0, ["--mise-min-version"])
        self.env.update(MISE_LOCK="true", MISE_MIN_VERSION="false")
        self.check_case("{}", 0, 0, ["--mise-lock"])

    def test_missing_commit(self):
        self.env["HEAD_SHA"] = "0" * 40
        result = self.invoke("{}", 0, 0)
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse((self.repo / "calls").exists())
        self.assertEqual((self.repo / "outputs").read_text().splitlines(),
                         ["diff-status=skipped", "show-status=skipped"])
        lines = result.stdout.splitlines()
        self.assertEqual(lines[-1], "::" + lines[0].split("::")[-1] + "::")

    def test_reject_directory_before_comparison(self):
        self.env["VEE_PATH"] = str(self.repo)
        result = self.invoke("{}", 0, 0)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("executable file", result.stdout)
        self.assertNotIn("Git changes", result.stdout)
        self.assertFalse((self.repo / "outputs").exists())

    def test_reject_unknown_option(self):
        self.env.update(MISE_LOCK="--other-option")
        self.assertNotEqual(self.invoke("{}", 0, 0).returncode, 0)
        self.assertFalse((self.repo / "calls").exists())

    def test_defaults(self):
        self.env.update(MISE_LOCK="false", MISE_MIN_VERSION="false")
        self.check_case("{}", 0, 0, [])


if __name__ == "__main__":
    unittest.main()
