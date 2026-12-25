import os
import subprocess
import tempfile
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
        cls.steps = cls.labeler["jobs"]["label"]["steps"]
        cls.github_script = next(
            step for step in cls.steps if step.get("uses", "").startswith("actions/github-script@")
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

    def assert_locked(self, action):
        lock = yaml.safe_load((WORKFLOWS / "actions.lock").read_text())
        self.assertIn(action, lock["workflows"][".github/workflows/label-pr.yml"])
        self.assertRegex(lock["dependencies"][action]["commit"], r"^sha1-[0-9a-f]{40}$")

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

        checkout = next(step for step in self.steps if step.get("uses", "").startswith("actions/checkout@"))
        self.assertEqual(checkout["with"]["ref"], "${{ github.sha }}")
        self.assertEqual(checkout["with"]["persist-credentials"], "false")
        self.assert_locked(checkout["uses"])

        labeler = self.github_script
        self.assert_locked(labeler["uses"])
        self.assertIn("await import(process.env.GITHUB_WORKSPACE + '/.github/scripts/label-pr.mjs')", labeler["with"]["script"])
        self.assertIn("await label(", labeler["with"]["script"])

    def test_label_script_runs_outside_workspace(self):
        runner = """
            import assert from 'node:assert/strict'
            import { readFileSync } from 'node:fs'
            const { fixture } = await import(process.argv[1])
            const f = fixture('ci/smoke')
            process.env.ACTIVE_FROM = f.activation
            const AsyncFunction = (async () => {}).constructor
            const run = new AsyncFunction('github', 'context', 'core', readFileSync(0, 'utf8'))
            for (let attempt = 0; attempt < 2; attempt++) {
              await run(f.github, f.context, f.core)
              assert.deepEqual(f.writes, ['Type: CI'])
              assert.deepEqual(f.pr.labels, [{ name: 'keep' }, { name: 'Type: CI' }])
              assert.deepEqual(f.warnings, [])
            }
        """
        fixture = ROOT / ".github" / "scripts" / "label-pr.fixture.mjs"
        # Ignore TMPDIR overrides that could place the runner inside the checkout.
        with tempfile.TemporaryDirectory(dir="/tmp") as cwd:
            subprocess.run(
                ["node", "--input-type=module", "-e", runner, fixture.as_uri()],
                input=self.github_script["with"]["script"],
                text=True,
                cwd=cwd,
                env={"PATH": os.environ["PATH"], "GITHUB_WORKSPACE": str(ROOT)},
                check=True,
                timeout=15,
            )


if __name__ == "__main__":
    unittest.main()
