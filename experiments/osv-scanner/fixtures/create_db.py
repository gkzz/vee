"""Build disposable OSV-format archives from a fictional advisory set."""

import argparse
import json
from pathlib import Path
from zipfile import ZipFile, ZipInfo


def advisory(identifier, target, introduced, fixed=None, *, withdrawn=False, aliases=()):
    events = [{"introduced": introduced}]
    if fixed is not None:
        events.append({"fixed": fixed})
    result = {
        "schema_version": "1.6.0",
        "id": identifier,
        "modified": "2026-01-02T00:00:00Z",
        "affected": [{
            "package": {"ecosystem": "Go", "name": f"example.invalid/{target}"},
            "ranges": [{"type": "SEMVER", "events": events}],
        }],
    }
    if withdrawn:
        result["withdrawn"] = "2026-01-02T00:00:00Z"
    if aliases:
        result["aliases"] = list(aliases)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("destination", type=Path, help="New directory for a fixture revision")
    parser.add_argument("--corrupt-member", action="store_true")
    args = parser.parse_args()

    path = args.destination / "osv-scalibr" / "Go"
    path.mkdir(parents=True, exist_ok=False)
    advisories = [
        advisory("VEE-FIXTURE-01", "affected", "1.0.0", "1.3.0", aliases=["VEE-ALIAS-01"]),
        advisory("VEE-FIXTURE-02", "affected", "1.0.0"),
        advisory("VEE-FIXTURE-03", "fixed", "1.0.0", "1.3.0"),
        advisory("VEE-FIXTURE-04", "major/v2", "2.0.0"),
        advisory("VEE-FIXTURE-05", "pseudo", "0.0.0-20260101000000-0123456789ab"),
        advisory("VEE-FIXTURE-06", "affected", "1.0.0", withdrawn=True),
    ]
    with ZipFile(path / "all.zip", "x") as archive:
        for entry in advisories:
            data = json.dumps(entry, sort_keys=True, separators=(",", ":"))
            if args.corrupt_member and entry["id"] == "VEE-FIXTURE-05":
                data = data[:-1]
            archive.writestr(ZipInfo(f'{entry["id"]}.json'), data)


if __name__ == "__main__":
    main()
