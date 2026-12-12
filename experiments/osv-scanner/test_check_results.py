import json
import unittest

from check_results import (
    OFFICIAL_DB_SHA256, SCANNER_SHA256, check_run, check_synthetic, check_unscannable, findings_by_id,
)


class SyntheticFindingsTest(unittest.TestCase):
    def test_rejects_findings_on_negative_controls(self):
        fixed = ("Go", "example.invalid/fixed", "v1.3.0")
        unknown = ("Go", "example.invalid/unknown", "v1.0.0")
        observations = {
            ("Go", "example.invalid/affected", "v1.2.0"): {
                "VEE-FIXTURE-01": {"VEE-ALIAS-01"}, "VEE-FIXTURE-02": set(),
            },
            fixed: {},
            ("Go", "example.invalid/major/v2", "v2.1.0"): {"VEE-FIXTURE-04": set()},
            ("Go", "example.invalid/pseudo", "v0.0.0-20260101000000-0123456789ab"): {
                "VEE-FIXTURE-05": set(),
            },
            unknown: {},
        }
        check_synthetic(observations)
        for coordinate, advisory in ((fixed, "VEE-FIXTURE-03"), (unknown, "VEE-FIXTURE-01")):
            unexpected = observations | {coordinate: {advisory: set()}}
            with self.subTest(coordinate=coordinate), self.assertRaisesRegex(ValueError, "synthetic:"):
                check_synthetic(unexpected)


class AdvisoryFindingsTest(unittest.TestCase):
    def test_rejects_duplicate_advisory_ids(self):
        findings = [
            {"id": "VEE-FIXTURE-01", "aliases": ["VEE-ALIAS-01"]},
            {"id": "VEE-FIXTURE-01", "aliases": []},
        ]
        with self.assertRaisesRegex(ValueError, "duplicate advisory ID: VEE-FIXTURE-01"):
            findings_by_id(findings)


class CheckRunTest(unittest.TestCase):
    def setUp(self):
        self.run_record = {
            "outcome": "exited",
            "status": 0,
            "scanner_sha256": SCANNER_SHA256,
            "input_sha256": "same",
            "input_sha256_after": "same",
            "db_sha256_before": OFFICIAL_DB_SHA256,
            "db_sha256_after": OFFICIAL_DB_SHA256,
        }

    def test_rejects_wrong_status(self):
        self.run_record["status"] = 127
        with self.assertRaisesRegex(ValueError, "fixed: expected status 0, got 127"):
            check_run("fixed", self.run_record, "exited", 0)

    def test_rejects_wrong_scanner_digest(self):
        self.run_record["scanner_sha256"] = "a" * 64
        with self.assertRaisesRegex(ValueError, "pinned binary"):
            check_run("fixed", self.run_record, "exited", 0)

    def test_rejects_alternate_db_even_when_stable_during_run(self):
        self.run_record["db_sha256_before"] = self.run_record["db_sha256_after"] = "a" * 64
        for case, outcome in (("after", "exited"), ("stdout-limit", "stdout_limit"),
                              ("stderr-limit", "stderr_limit"), ("timeout", "timeout")):
            self.run_record["outcome"] = outcome
            with self.subTest(case=case), self.assertRaisesRegex(ValueError, "pinned archive"):
                check_run(case, self.run_record, outcome)


class FilteredPackageTest(unittest.TestCase):
    diagnostic = "Filtered 1 local/unscannable package/s from the scan.\n"
    positive = {
        "package": {"ecosystem": "Go", "name": "example.invalid/affected", "version": "v1.2.0"},
        "vulnerabilities": [
            {"id": "VEE-FIXTURE-01", "aliases": ["VEE-ALIAS-01"]},
            {"id": "VEE-FIXTURE-02"},
        ],
    }

    def test_requires_expected_row_and_diagnostic(self):
        for case, package in (
            ("unscannable", {"ecosystem": "Go", "name": "example.invalid/no-version", "version": "",
                            "purl": "pkg:golang/example.invalid/no-version"}),
            ("unscannable-cdx", {"ecosystem": "", "name": "no-go-coordinate", "version": "1.0"}),
        ):
            with self.subTest(case=case):
                raw = self.output_with({"package": package})
                check_unscannable(case, raw, self.diagnostic)
                with self.assertRaisesRegex(ValueError, "missing filtered-package diagnostic"):
                    check_unscannable(case, raw, "")
                with self.assertRaisesRegex(ValueError, "invalid package coordinate"):
                    check_unscannable(case, self.output_with(self.positive), self.diagnostic)
                package["name"] = "other-invalid-package"
                with self.assertRaisesRegex(ValueError, "filtered package missing"):
                    check_unscannable(case, self.output_with({"package": package}), self.diagnostic)

    def output_with(self, other):
        return json.dumps({"results": [{"packages": [self.positive, other]}]}).encode()
