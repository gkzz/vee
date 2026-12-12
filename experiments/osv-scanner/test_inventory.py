"""Local tests for the experimental OSV-Scanner JSON decoder."""

import json
import unittest

from inventory import read_inventory


class InventoryTest(unittest.TestCase):
    def setUp(self):
        self.affected = ("Go", "example.invalid/affected", "v1.2.0")
        self.fixed = ("Go", "example.invalid/fixed", "v1.3.0")
        self.expected = {self.affected, self.fixed}

    def envelope(self, packages):
        return json.dumps({"results": [{"packages": packages}]}).encode()

    def package(self, name, version, vulnerabilities=None, ecosystem="Go"):
        result = {
            "package": {"ecosystem": ecosystem, "name": name, "version": version}
        }
        if vulnerabilities is not None:
            result["vulnerabilities"] = vulnerabilities
        return result

    def test_decodes_findings_and_no_finding_rows_with_go_version_prefix(self):
        raw = self.envelope([
            self.package("example.invalid/affected", "1.2.0", [{
                "id": "GO-2026-0001",
                "aliases": ["GHSA-aaaa-bbbb-cccc", "CVE-2026-0001"],
            }]),
            self.package("example.invalid/fixed", "v1.3.0"),
        ])

        rows, issues = read_inventory(raw, self.expected)

        self.assertEqual(issues, [])
        self.assertEqual(rows[self.affected], [{
            "id": "GO-2026-0001",
            "aliases": ["GHSA-aaaa-bbbb-cccc", "CVE-2026-0001"],
        }])
        self.assertEqual(rows[self.fixed], [])

    def test_reports_missing_extra_and_duplicate_rows_but_keeps_findings(self):
        raw = self.envelope([
            self.package("example.invalid/affected", "v1.2.0", [{"id": "GO-1"}]),
            self.package("example.invalid/affected", "1.2.0"),
            self.package("example.invalid/extra", "1.0.0"),
        ])

        rows, issues = read_inventory(raw, self.expected)

        self.assertEqual(rows[self.affected], [{"id": "GO-1", "aliases": []}])
        self.assertTrue(any("duplicate package" in issue for issue in issues))
        self.assertTrue(any("unexpected package" in issue for issue in issues))
        self.assertTrue(any("missing package" in issue for issue in issues))

    def test_keeps_valid_observations_when_a_finding_is_invalid(self):
        raw = self.envelope([
            self.package("example.invalid/affected", "1.2.0", [
                {"id": "GO-1", "aliases": ["CVE-1"]},
                {"id": "  ", "aliases": []},
            ]),
            self.package("example.invalid/fixed", "1.3.0"),
        ])

        rows, issues = read_inventory(raw, self.expected)

        self.assertEqual(rows[self.affected], [{"id": "GO-1", "aliases": ["CVE-1"]}])
        self.assertEqual(rows[self.fixed], [])
        self.assertTrue(any("invalid id" in issue for issue in issues))

    def test_rejects_malformed_truncated_and_duplicate_key_json(self):
        malformed = [
            b'{"results": [',
            b'{"results": [], "other": NaN}',
            b'{"results": [], "results": []}',
            b'{"results": [{"packages": [{"package":{"ecosystem":"Go","name":"x","name":"y","version":"v1.0.0"}}]}]}',
        ]

        for raw in malformed:
            with self.subTest(raw=raw):
                rows, issues = read_inventory(raw, self.expected)
                self.assertEqual(rows, {})
                self.assertTrue(any("invalid scanner JSON" in issue for issue in issues))

    def test_invalid_row_does_not_discard_an_independent_valid_row(self):
        raw = self.envelope([
            {"package": {"ecosystem": "Go", "name": "broken"}},
            self.package("example.invalid/affected", "1.2.0", [{"id": "GO-1"}]),
            self.package("example.invalid/fixed", "1.3.0"),
        ])

        rows, issues = read_inventory(raw, self.expected)

        self.assertEqual(rows[self.affected], [{"id": "GO-1", "aliases": []}])
        self.assertEqual(rows[self.fixed], [])
        self.assertTrue(any("invalid package coordinate" in issue for issue in issues))

    def test_does_not_rewrite_module_paths_or_non_go_versions(self):
        expected = {
            ("Go", "example.invalid/module/v2", "v2.1.0"),
            ("npm", "example.invalid/package", "1.2.0"),
        }
        raw = self.envelope([
            self.package("example.invalid/module/v2", "2.1.0"),
            self.package("example.invalid/package", "1.2.0", ecosystem="npm"),
        ])

        rows, issues = read_inventory(raw, expected)

        self.assertEqual(issues, [])
        self.assertEqual(rows, {coordinate: [] for coordinate in expected})


if __name__ == "__main__":
    unittest.main()
