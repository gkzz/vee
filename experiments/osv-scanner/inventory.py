"""Strictly decode the inventory portion of OSV-Scanner JSON output.

This is an experiment helper. A returned row is an observation, not proof that
the provider completed a lookup for that coordinate. Callers must combine rows
with independently established execution and database coverage.
"""

from __future__ import annotations

import json

Coordinate = tuple[str, str, str]


def _object_without_duplicate_keys(pairs: list[tuple[str, object]]) -> dict[str, object]:
    result: dict[str, object] = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"duplicate JSON key: {key}")
        result[key] = value
    return result


def _invalid_constant(value: str) -> None:
    raise ValueError(f"invalid JSON constant: {value}")


def _valid_text(value: object) -> bool:
    return (
        isinstance(value, str)
        and bool(value)
        and value == value.strip()
        and not any(ord(character) < 0x20 for character in value)
    )


def _scanner_coordinate(package: object) -> Coordinate | None:
    if not isinstance(package, dict):
        return None
    ecosystem = package.get("ecosystem")
    name = package.get("name")
    version = package.get("version")
    if not all(_valid_text(value) for value in (ecosystem, name, version)):
        return None
    assert isinstance(ecosystem, str)
    assert isinstance(name, str)
    assert isinstance(version, str)
    if ecosystem == "Go" and not version.startswith("v"):
        version = "v" + version
    return ecosystem, name, version


def _finding(value: object) -> tuple[dict[str, object] | None, str | None]:
    if not isinstance(value, dict):
        return None, "vulnerability entry is not an object"
    identifier = value.get("id")
    if not _valid_text(identifier):
        return None, "vulnerability entry has an invalid id"

    aliases_value = value.get("aliases", [])
    if not isinstance(aliases_value, list):
        return None, f"vulnerability {identifier} has invalid aliases"
    aliases: list[str] = []
    for alias in aliases_value:
        if not _valid_text(alias):
            return None, f"vulnerability {identifier} has an invalid alias"
        aliases.append(alias)

    finding: dict[str, object] = {"id": identifier, "aliases": aliases}
    return finding, None


def read_inventory(
    raw: bytes,
    expected: set[Coordinate],
) -> tuple[dict[Coordinate, list[dict[str, object]]], list[str]]:
    """Decode scanner rows and report inventory mismatches and invalid data.

    A leading ``v`` omitted by OSV-Scanner for a Go version is restored for
    comparison with vee's exact coordinate. No module-path normalization is
    performed. Valid findings from other rows survive row-level errors.
    """
    rows: dict[Coordinate, list[dict[str, object]]] = {}
    issues: list[str] = []

    try:
        document = json.loads(raw, object_pairs_hook=_object_without_duplicate_keys,
                              parse_constant=_invalid_constant)
    except (ValueError, RecursionError) as error:
        return rows, [f"invalid scanner JSON: {error}"]

    if not isinstance(document, dict) or not isinstance(document.get("results"), list):
        return rows, ["scanner JSON has no results array"]

    seen: set[Coordinate] = set()
    for result_index, result in enumerate(document["results"]):
        if not isinstance(result, dict) or not isinstance(result.get("packages"), list):
            issues.append(f"result {result_index} has no packages array")
            continue
        for package_index, entry in enumerate(result["packages"]):
            where = f"result {result_index} package {package_index}"
            if not isinstance(entry, dict):
                issues.append(f"{where} is not an object")
                continue
            coordinate = _scanner_coordinate(entry.get("package"))
            if coordinate is None:
                issues.append(f"{where} has an invalid package coordinate")
                continue
            if coordinate not in expected:
                issues.append(f"unexpected package: {coordinate!r}")
                continue
            if coordinate in seen:
                issues.append(f"duplicate package: {coordinate!r}")
            seen.add(coordinate)
            findings_value = entry.get("vulnerabilities", [])
            if not isinstance(findings_value, list):
                issues.append(f"{where} has invalid vulnerabilities")
                continue
            target_findings = rows.setdefault(coordinate, [])
            for raw_finding in findings_value:
                finding, issue = _finding(raw_finding)
                if issue is not None:
                    issues.append(f"{where}: {issue}")
                elif finding is not None:
                    target_findings.append(finding)

    for coordinate in sorted(expected - seen):
        issues.append(f"missing package: {coordinate!r}")
    return rows, issues
