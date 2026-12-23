import unittest
from pathlib import Path

import yaml


ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = ROOT / ".github" / "workflows"


class LabelWorkflowTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.trigger = yaml.load(
            (WORKFLOWS / "label-trigger.yml").read_text(),
            Loader=yaml.BaseLoader,
        )
        cls.labeler = yaml.load(
            (WORKFLOWS / "label-pr.yml").read_text(),
            Loader=yaml.BaseLoader,
        )

    def test_trigger_is_read_only_and_unprivileged(self):
        self.assertEqual(self.trigger["name"], "PR label trigger")
        self.assertEqual(
            self.trigger["on"]["pull_request"]["types"],
            ["opened", "reopened", "synchronize"],
        )
        self.assertEqual(self.trigger["permissions"], {})
        for job in self.trigger["jobs"].values():
            for step in job.get("steps", []):
                self.assertFalse(step.get("uses", "").startswith("actions/checkout@"))

    def test_privileged_workflow_validates_then_labels(self):
        self.assertEqual(
            self.labeler["on"]["workflow_run"]["workflows"],
            ["PR label trigger"],
        )
        self.assertEqual(self.labeler["on"]["workflow_run"]["types"], ["completed"])
        self.assertEqual(
            self.labeler["permissions"],
            {"contents": "read", "pull-requests": "write"},
        )

        steps = [
            step
            for job in self.labeler["jobs"].values()
            for step in job.get("steps", [])
        ]
        checkout = next(step for step in steps if step.get("uses", "").startswith("actions/checkout@"))
        self.assertEqual(checkout["with"]["ref"], "${{ github.sha }}")
        self.assertEqual(checkout["with"]["persist-credentials"], "false")
        self.assertRegex(checkout["uses"], r"^actions/checkout@[0-9a-f]{40}$")

        labeler = next(step for step in steps if step.get("uses", "").startswith("actions/github-script@"))
        self.assertRegex(labeler["uses"], r"^actions/github-script@[0-9a-f]{40}$")
        self.assertIn("require('./.github/scripts/label-pr.cjs')", labeler["with"]["script"])
        self.assertIn("await label(", labeler["with"]["script"])


if __name__ == "__main__":
    unittest.main()
