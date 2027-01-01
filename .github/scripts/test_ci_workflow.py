"""Check the Test workflow's required jobs without a hosted runner."""
import json
import unittest
from pathlib import Path

import yaml


WORKFLOW = Path(__file__).resolve().parents[1] / "workflows/test.yml"
LINUX = "runner.os == 'Linux'"
GO_TEST = "mise exec go -- go test -count=1 ./..."
SETTINGS = "mise exec go -- go run ./cmd/vee diff HEAD...HEAD --config --json"
SMOKE = "mise exec go -- make smoke-test-archives"


class TestWorkflow(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workflow = yaml.load(WORKFLOW.read_text(), Loader=yaml.BaseLoader)
        cls.jobs = cls.workflow["jobs"]

    def test_workflow_triggers(self):
        events = self.workflow["on"]
        self.assertEqual(events["pull_request"], "")
        self.assertEqual(events["push"], {"branches": ["main"]})
        macos = events["workflow_dispatch"]["inputs"]["include_macos"]
        self.assertEqual(macos["type"], "boolean")
        self.assertEqual(macos["default"], "false")
        self.assertEqual(self.workflow["permissions"], {"contents": "read"})

    def test_runner_matrix(self):
        checks = self.jobs["checks"]
        self.assertEqual(checks["name"], "Go checks (${{ matrix.os }})")
        self.assertEqual(checks["runs-on"], "${{ matrix.os }}")
        self.assertNotIn("if", checks)
        self.assertEqual(checks["strategy"]["fail-fast"], "false")
        # Pin the opt-in expression, including both outcomes and no matrix exclusions.
        self.assertEqual(checks["strategy"]["matrix"], {
            "os": """${{ fromJSON((github.event_name == 'workflow_dispatch' && inputs.include_macos) && '["ubuntu-latest","macos-latest"]' || '["ubuntu-latest"]') }}"""
        })

    def test_parallel_archive_build(self):
        self.assertNotIn("test", self.jobs)
        archives = self.jobs["archives"]
        self.assertEqual(archives["name"], "Archive smoke test")
        self.assertEqual(archives["if"], "github.event_name != 'push'")
        self.assertEqual(archives["runs-on"], "ubuntu-latest")
        for job in ("checks", "archives", "candidate"):
            with self.subTest(job=job):
                self.assertNotIn("needs", self.jobs[job])
                self.assertNotIn("continue-on-error", self.jobs[job])
                self.assertEqual(self.jobs[job]["timeout-minutes"], "10")
                self.assertEqual(self.jobs[job]["env"]["GOTOOLCHAIN"], "local")

    def required_step(self, job, key, value, condition=None):
        steps = self.jobs[job]["steps"]
        indices = [i for i, step in enumerate(steps) if step.get(key, "").strip() == value]
        label = f"{job}: {value}"
        self.assertEqual(len(indices), 1, f"{label} must run exactly once")
        index = indices[0]
        step = steps[index]
        self.assertEqual(step.get("if"), condition, label)
        self.assertNotIn("continue-on-error", step, label)
        return index, step

    def test_shared_setup(self):
        for job in ("checks", "archives", "candidate"):
            with self.subTest(job=job):
                steps = self.jobs[job]["steps"]
                checkouts = [s["uses"] for s in steps if s.get("uses", "").startswith("actions/checkout@")]
                self.assertEqual(len(checkouts), 1)
                checkout, step = self.required_step(job, "uses", checkouts[0])
                self.assertEqual(step["with"]["persist-credentials"], "false")
                self.assertNotIn("ref", step["with"])
                mise, _ = self.required_step(job, "uses", "./.github/actions/setup-mise")
                trust, _ = self.required_step(job, "run", "mise trust .config/mise/config.toml")
                install, _ = self.required_step(job, "run", "make install-go-apply")
                self.assertLess(checkout, mise)
                self.assertLess(mise, trust)
                self.assertLess(trust, install)

    def test_required_go_steps(self):
        install, _ = self.required_step("checks", "run", "make install-go-apply")
        for command in (
            GO_TEST,
            SETTINGS,
            "make test-release",
            "node --test .github/scripts/label-pr.test.mjs\n/usr/bin/python3 .github/scripts/test_label_workflows.py",
            "mise exec go -- /usr/bin/python3 .github/actions/vee-diff/test.py",
            "/usr/bin/python3 .github/scripts/test_ci_workflow.py",
        ):
            with self.subTest(command=command):
                condition = None if command == GO_TEST else LINUX
                index, step = self.required_step("checks", "run", command, condition)
                self.assertLess(install, index)
                if command in (GO_TEST, SETTINGS):
                    self.assertEqual(step["env"]["GOPROXY"], "off")
                    self.assertEqual(step["env"]["GOSUMDB"], "off")

    def test_candidate_matrix(self):
        job = self.jobs["candidate"]
        self.assertNotIn("if", job)
        self.assertEqual(job["runs-on"], "ubuntu-latest")
        self.assertEqual(job["strategy"]["fail-fast"], "false")
        cases = [
            "mixed", "empty", "custom", "overlap", "independent", "partial",
            "total", "deleted", "overflow", "unsupported", "references",
            "references-incomplete", "references-unavailable",
        ]
        full = json.dumps(cases, separators=(",", ":"))
        matrix = job["strategy"]["matrix"]
        self.assertEqual(set(matrix), {"scenario"})
        expression = " ".join(matrix["scenario"].split())
        expected = """${{ fromJSON(github.event_name == 'workflow_dispatch' && '%s' || '["mixed"]') }}"""
        self.assertEqual(expression, expected % full)
        self.assertEqual(job["env"]["CASE"], "${{ matrix.scenario }}")

    def test_candidate_verification(self):
        setup, fixture = self.required_step(
            "candidate", "run", "mise exec go -- bash .github/scripts/candidate-action.sh")
        self.assertEqual(fixture["id"], "fixture")
        verify, verifier = self.required_step(
            "candidate", "run", "bash .github/scripts/check-candidate.sh")
        steps = self.jobs["candidate"]["steps"]
        actions = [i for i, step in enumerate(steps)
                   if step.get("uses") == "./.github/actions/vee-diff"]
        self.assertEqual(len(actions), 1)
        self.assertLess(setup, actions[0])
        self.assertLess(actions[0], verify)
        action = steps[actions[0]]
        self.assertNotIn("if", action)
        self.assertEqual(action["id"], "candidate_action")
        self.assertEqual(action["continue-on-error"], "true")
        self.assertEqual(action["with"]["job-summary"], "true")
        self.assertEqual(verifier["env"], {
            "OUTCOME": "${{ steps.candidate_action.outcome }}",
            "FIXTURE": "${{ steps.fixture.outputs.dir }}",
            "DIFF_STATUS": "${{ steps.candidate_action.outputs.diff-status }}",
            "SHOW_STATUS": "${{ steps.candidate_action.outputs.show-status }}",
        })

    def test_archive_verification(self):
        install, _ = self.required_step("archives", "run", "make install-go-apply")
        smoke, _ = self.required_step("archives", "run", SMOKE)
        self.assertLess(install, smoke)


if __name__ == "__main__":
    unittest.main()
