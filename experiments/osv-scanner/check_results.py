"""Check the expected observations from the pinned v2.7.1 replay."""

import json
from pathlib import Path
import sys

from inventory import read_inventory
from probe import SCANNER_SHA256


OFFICIAL_DB_SHA256 = "0eb4fdaa70505f5175d5ad945a04bf4e5fe827fb249e33ecf12acf15d477f924"
OFFICIAL_DB_CASES = {
    "before", "after", "before-gomod", "before-cdx", "both", "fixed",
    "stdout-limit", "stderr-limit", "timeout",
}
AFFECTED = ("Go", "example.invalid/affected", "v1.2.0")
AFFECTED_FINDINGS = {"VEE-FIXTURE-01": {"VEE-ALIAS-01"}, "VEE-FIXTURE-02": set()}
FILTERED_PACKAGES = {
    "unscannable": {"name": "example.invalid/no-version", "version": "", "ecosystem": "Go",
                   "purl": "pkg:golang/example.invalid/no-version"},
    "unscannable-cdx": {"name": "no-go-coordinate", "version": "1.0", "ecosystem": ""},
}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def findings_by_id(findings):
    by_id = {}
    for finding in findings:
        identifier = finding["id"]
        require(identifier not in by_id, f"duplicate advisory ID: {identifier}")
        by_id[identifier] = set(finding["aliases"])
    return by_id


def check_run(case, run, outcome, status=None):
    require(run["outcome"] == outcome, f"{case}: expected {outcome}, got {run['outcome']}")
    if status is not None:
        require(run["status"] == status, f"{case}: expected status {status}, got {run['status']}")
    for phase in ("before", "after"):
        require(run[f"scanner_sha256_{phase}"] == SCANNER_SHA256,
                f"{case}: scanner digest does not match the pinned binary {phase} execution")
    require(run["input_sha256"] == run["input_sha256_after"], f"{case}: input digest changed")
    before, after = run["db_sha256_before"], run["db_sha256_after"]
    require(before == after, f"{case}: DB digest changed during execution")
    if case in OFFICIAL_DB_CASES:
        require(before == OFFICIAL_DB_SHA256, f"{case}: DB digest does not match the pinned archive")


def check_unscannable(case, raw, stderr):
    diagnostic = "Filtered 1 local/unscannable package/s from the scan."
    require(diagnostic in stderr.splitlines(), f"{case}: missing filtered-package diagnostic")
    rows, issues = read_inventory(raw, {AFFECTED})
    require(len(issues) == 1 and issues[0].endswith(" has an invalid package coordinate"),
            f"{case}: expected one invalid package coordinate, got {issues}")
    require(findings_by_id(rows.get(AFFECTED, [])) == AFFECTED_FINDINGS,
            f"{case}: known Go findings were not retained")
    packages = [
        entry.get("package")
        for result in json.loads(raw)["results"]
        for entry in result["packages"]
    ]
    require(FILTERED_PACKAGES[case] in packages,
            f"{case}: expected filtered package missing from scanner JSON")


def check_synthetic(observations):
    # Empty findings are expected scanner output only.
    expected = {
        AFFECTED: AFFECTED_FINDINGS,
        ("Go", "example.invalid/fixed", "v1.3.0"): {},
        ("Go", "example.invalid/major/v2", "v2.1.0"): {"VEE-FIXTURE-04": set()},
        ("Go", "example.invalid/pseudo", "v0.0.0-20260101000000-0123456789ab"): {
            "VEE-FIXTURE-05": set(),
        },
        ("Go", "example.invalid/unknown", "v1.0.0"): {},
    }
    require(observations == expected, f"synthetic: unexpected reported findings: {observations!r}")


def check_public_findings(before, after):
    for module, old, new, counts, go_id, ghsa, cve in (
        ("github.com/gogo/protobuf", "v1.3.1", "v1.3.2", (2, 0), "GO-2021-0053",
         "GHSA-c3h9-896r-86jm", "CVE-2021-3121"),
        ("golang.org/x/crypto", "v0.30.0", "v0.31.0", (38, 36), "GO-2024-3321",
         "GHSA-v778-237x-gjrc", "CVE-2024-45337"),
    ):
        findings = before[("Go", module, old)]
        after_findings = after[("Go", module, new)]
        require({ghsa, cve} <= findings.get(go_id, set()) and {go_id, cve} <= findings.get(ghsa, set()),
                f"before: missing public findings or aliases for {module} {old}")
        after_identifiers = set(after_findings).union(*after_findings.values())
        require({go_id, ghsa, cve}.isdisjoint(after_identifiers),
                f"after: a fixed advisory was reported for {module} {new}")
        for phase, version, actual, expected in (
            ("before", old, len(findings), counts[0]),
            ("after", new, len(after_findings), counts[1]),
        ):
            require(actual == expected,
                    f"{phase}: expected {expected} advisory records for {module} {version}, got {actual}")


def check(results):
    def read(case, filename):
        return json.loads((results / case / filename).read_text())

    def observations(case):
        output = read(case, "inventory.json")
        require(not output["inventory_issues"], f"{case}: {output['inventory_issues']}")
        return {
            tuple(row["coordinate"]): findings_by_id(row["reported_findings"])
            for row in output["reported_rows"]
        }

    for case, status in {
        "before": 1, "after": 1, "before-gomod": 1, "before-cdx": 1, "both": 1,
        "fixed": 0, "synthetic": 1, "pseudo-ok": 1, "pseudo-bad-member": 0,
        "unscannable": 1, "unscannable-cdx": 1,
        "missing-db": 127, "bad-zip": 127, "malformed": 127, "empty": 128,
    }.items():
        check_run(case, read(case, "run.json"), "exited", status)

    before, after = observations("before"), observations("after")
    require(before == observations("before-gomod") == observations("before-cdx"),
            "before: reported findings differ across input formats")
    require(observations("both") == before | after,
            "both: reported findings differ from the combined Before and After results")
    check_public_findings(before, after)
    require(list(observations("fixed").values()) == [{}], "fixed: expected one row without findings")
    check_synthetic(observations("synthetic"))
    require(list(observations("pseudo-ok").values()) == [{"VEE-FIXTURE-05": set()}],
            "pseudo-ok: expected the pseudo-version finding")
    for case in ("pseudo-bad-member", "missing-db", "bad-zip"):
        require(list(observations(case).values()) == [{}], f"{case}: expected one row without findings")
    for case in FILTERED_PACKAGES:
        check_unscannable(case, (results / case / "stdout").read_bytes(),
                          (results / case / "stderr").read_text())
    for stream in ("stdout", "stderr"):
        case = f"{stream}-limit"
        check_run(case, read(case, "run.json"), f"{stream}_limit")
        require((results / case / stream).stat().st_size == 64,
                f"{case}: expected exactly 64 bytes of captured output")
    check_run("timeout", read("timeout", "run.json"), "timeout")


if __name__ == "__main__":
    try:
        check(Path(sys.argv[1]))
    except (ValueError, OSError, KeyError, TypeError) as error:
        sys.exit(f"Replay verification failed: {error}")
    print("Pinned profile observations matched the experiment expectations.")
