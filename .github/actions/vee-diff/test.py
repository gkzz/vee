"""Check workflow and composite action wiring without a hosted runner."""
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
            go = Path(directory) / "go"
            go.write_text("""#!/bin/sh
case "$*" in
  *--action)
    echo "private comparison error" >&2
    echo "$COMPARE_LOG"
    echo "public summary"
    exit "$COMPARE_STATUS" ;;
  *cmd/summary*)
    echo called > "$GITHUB_ACTION_PATH/writer"
    echo "private build path" >&2
    echo "::warning::private module"
    exit 42 ;;
  *) exit 3 ;;
esac
""")
            go.chmod(0o700)
            valid = "pnpm: inputs=changed coverage=partial"
            for status, line in ((0, valid), (0, "::warning::private module"), (2, valid)):
                with self.subTest(status=status, line=line):
                    writer = Path(directory) / "writer"
                    writer.unlink(missing_ok=True)
                    result = subprocess.run(["bash", "-ec", step["run"]],
                                            capture_output=True, text=True, env=dict(
                        PATH=directory + os.pathsep + os.environ["PATH"],
                        COMPARE_STATUS=str(status), COMPARE_LOG=line, GITHUB_ACTION_PATH=directory))
                    self.assertEqual(result.returncode, status)
                    self.assertTrue(writer.exists())
                    self.assertEqual(result.stdout, valid + "\n" if not status and line == valid else "")
                    failure = f"pnpm: comparison command failed (exit {status}).\n" if status else ""
                    self.assertEqual(result.stderr, failure + "Summary unavailable.\n")

    def test_experimental_failure_summary(self):
        action = ACTION.parent / "vee-pnpm-experimental" / "action.yml"
        step, = yaml.safe_load(action.read_text())["runs"]["steps"]
        with tempfile.TemporaryDirectory() as directory:
            summary = Path(directory) / "summary"
            result = subprocess.run(["bash", "-ec", step["run"]], env=dict(
                os.environ, GOPROXY="off", BASE="invalid", HEAD_SHA="invalid",
                GITHUB_ACTION_PATH=str(action.parent), GITHUB_STEP_SUMMARY=str(summary)))
            self.assertEqual(result.returncode, 1)
            self.assertIn("vee-pnpm-research", summary.read_text())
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
        self.assertEqual(calls[0]["env"]["VEE_ACTION_RUNNER"], "${{ runner.temp }}/vee-runner")
        self.assertTrue(any("./internal/adapter/github/cmd/runner" in step.get("run", "")
                            for step in job["steps"]))
        for step in job["steps"]:
            self.assertNotIn("git diff --stat", step.get("run", ""))

        action = yaml.safe_load((ACTION / "action.yml").read_text())
        names = inputs.keys() | {"config-path", "mise-lock-expanded", "mise-lock-dirs", "mise-task-tools", "job-summary"}
        self.assertEqual(action["inputs"].keys(), names)
        self.assertEqual(action["inputs"]["mise-lock-dirs"]["default"], "")
        self.assertEqual(action["inputs"]["config-path"]["default"], "")
        for name in ("vee-path", "base-sha", "head-sha"):
            self.assertIs(action["inputs"][name]["required"], False)
        for name in ("mise-lock", "mise-min-version", "mise-lock-expanded", "mise-task-tools", "job-summary"):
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
        for name in names:
            env = name.upper().replace("-", "_")
            self.assertEqual(compare["env"][env], "${{ inputs." + name + " }}")
        for name in ("diff-status", "show-status"):
            output = action["outputs"].get(name, {})
            self.assertEqual(output.get("value"), "${{ steps.compare.outputs." + name + " }}")


if __name__ == "__main__":
    unittest.main()
