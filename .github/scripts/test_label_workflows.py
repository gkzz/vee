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
        self.assertEqual(self.labeler["permissions"], {})
        job = self.labeler["jobs"]["label"]
        self.assertEqual(
            job["permissions"],
            {"contents": "read", "pull-requests": "write"},
        )

        steps = job["steps"]
        self.assertEqual(len(steps), 1)
        labeler = steps[0]
        self.assertRegex(labeler["uses"], r"^actions/github-script@[0-9a-f]{40}$")
        script = labeler["with"]["script"]
        self.assertIn("github.rest.repos.getContent", script)
        self.assertIn("ref: context.sha", script)
        self.assertIn("github.rest.issues.addLabels", script)
        self.assertNotIn("actions/checkout@", str(steps))
        self.assertNotIn("require('./.github/scripts/label-pr.cjs')", script)


if __name__ == "__main__":
    unittest.main()
