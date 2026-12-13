import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from prepared import write_observations


class PreparedReplayTest(unittest.TestCase):
    def setUp(self):
        self.records = json.loads(Path(__file__).with_name("prepared-observations.json").read_text())
        scratch = TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.work = Path(scratch.name)
        self.output = self.work / "observations.json"

    def test_saved_replay(self):
        write_observations(self.work, self.records)
        self.assertEqual(json.loads(self.output.read_text()), self.records)

    def check_rejected(self, records):
        with self.assertRaises(ValueError):
            write_observations(self.work, records)
        self.assertFalse(self.output.exists())

    def test_incorrect_status_or_ids(self):
        for i, row in enumerate(self.records):
            for change in ({"status": 2}, {"ids": [] if row["ids"] else ["unexpected"]}):
                with self.subTest(case=row["case"], side=row["side"], change=change):
                    records = self.records.copy()
                    records[i] = {**row, **change}
                    self.check_rejected(records)

    def test_incomplete_or_duplicate_replay(self):
        self.check_rejected(self.records[:-1])
        self.check_rejected(self.records + self.records[:1])
