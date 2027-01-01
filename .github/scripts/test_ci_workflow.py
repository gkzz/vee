"""Exercise the required Test check without starting hosted runners."""
import itertools
import subprocess
import unittest
from pathlib import Path

import yaml


WORKFLOW = Path(__file__).resolve().parents[1] / "workflows/test.yml"


class TestWorkflow(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.jobs = yaml.load(WORKFLOW.read_text(), Loader=yaml.BaseLoader)["jobs"]

    def test_parallel_archive_build(self):
        checks = self.jobs["checks"]
        archives = self.jobs["archives"]
        self.assertNotIn("if", checks)
        self.assertEqual(archives["if"], "github.event_name != 'push'")
        self.assertEqual(archives["runs-on"], "ubuntu-latest")
        self.assertEqual(checks["runs-on"], "${{ matrix.os }}")
        self.assertEqual(checks["strategy"]["fail-fast"], "false")
        for job in (checks, archives):
            self.assertNotIn("needs", job)
            self.assertNotIn("continue-on-error", job)
            self.assertEqual(job["env"]["GOTOOLCHAIN"], "local")
        setup = archives["steps"][:-1]
        self.assertEqual(setup, checks["steps"][:len(setup)])
        self.assertEqual(setup[-1]["run"], "make install-go-apply")
        self.assertEqual(archives["steps"][-1]["run"], "mise exec go -- make smoke-test-archives")
        for step in archives["steps"]:
            self.assertNotIn("if", step)
            self.assertNotIn("continue-on-error", step)

    def test_required_check(self):
        gate = self.jobs["test"]
        self.assertEqual(gate["name"], "test (ubuntu-latest)")
        self.assertEqual(gate["runs-on"], "ubuntu-latest")
        self.assertCountEqual(gate["needs"], ["checks", "archives"])
        self.assertEqual(gate["if"], "always()")
        self.assertNotIn("continue-on-error", gate)
        step, = gate["steps"]
        self.assertNotIn("if", step)
        self.assertNotIn("continue-on-error", step)
        self.assertEqual(step["env"]["CHECKS"], "${{ needs.checks.result }}")
        self.assertEqual(step["env"]["ARCHIVES"], "${{ needs.archives.result }}")

        results = ("success", "failure", "cancelled", "skipped")
        for event in ("pull_request", "push", "workflow_dispatch"):
            expected_archives = "skipped" if event == "push" else "success"
            for checks, archives in itertools.product(results, repeat=2):
                with self.subTest(event=event, checks=checks, archives=archives):
                    result = subprocess.run(
                        ["bash", "-ec", step["run"]],
                        env={"GITHUB_EVENT_NAME": event, "CHECKS": checks, "ARCHIVES": archives},
                        capture_output=True,
                    )
                    self.assertEqual(result.returncode == 0, checks == "success" and archives == expected_archives)


if __name__ == "__main__":
    unittest.main()
