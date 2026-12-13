"""Replay #29 against disposable copies of the pinned Go export."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED

from prepare import custom
from probe import sha256, SCANNER_SHA256

DB = Path("osv-scalibr/Go/all.zip")
PIN = "0eb4fdaa70505f5175d5ad945a04bf4e5fe827fb249e33ecf12acf15d477f924"
GO = "GO-2021-0053.json"
GHSA = "GHSA-c3h9-896r-86jm.json"

# Expected scanner behavior for this pinned experiment, including silent misses.
FOUND = (1, [Path(GHSA).stem, Path(GO).stem])
EMPTY = (0, [])
FAILED = (127, [])
EXPECTED = {
    "official": {"P1": FOUND, "P2": EMPTY},
    "stale": {"P1": EMPTY, "P2": EMPTY},
    "missing": {"P1": FAILED, "P2": FAILED},
    "omit": {"P1": EMPTY, "P2": EMPTY},
    "partial": {"P1": (1, [Path(GHSA).stem]), "P2": EMPTY},
    "broken": {"P1": EMPTY, "P2": EMPTY},
    "old": {"P1": FOUND, "P2": EMPTY},
    "repacked": {"P1": FOUND, "P2": EMPTY},
}


def copy_db(source, dest, case):
    dest.parent.mkdir(parents=True)
    if case == "missing":
        return
    if case == "old":
        shutil.copyfile(source, dest)
        os.utime(dest, (1577836800, 1577836800))
        return
    corrupt = {"partial": {GO}, "broken": {GO, GHSA}}.get(case, set())
    with ZipFile(source) as src, ZipFile(dest, "x", ZIP_DEFLATED) as out:
        if not {GO, GHSA}.issubset(src.namelist()):
            raise ValueError("missing control records")
        for name in src.namelist():
            if case == "omit" and name in (GO, GHSA):
                continue
            data = src.read(name)
            if case == "stale" and json.loads(data)["modified"][:10] >= "2026-01-01":
                continue
            if name in corrupt:
                data = b"{"
            out.writestr(ZipInfo(name), data, compress_type=ZIP_DEFLATED)
    with ZipFile(dest) as archive:
        if archive.testzip() is not None:
            raise ValueError("bad ZIP checksum")


def main(root):
    source = root / "official" / DB
    if sha256(source) != PIN:
        raise ValueError("unexpected Go export")
    work = root / "replay"
    work.mkdir()
    records = []
    for case in ("official", "stale", "missing", "omit", "partial", "broken", "old", "repacked"):
        cache = root / "official" if case == "official" else work / case
        if case != "official":
            copy_db(source, cache / DB, case)
        digest = sha256(cache / DB)
        for side, version in (("P1", "v1.3.1"), ("P2", "v1.3.2")):
            target = work / f"{side}.json"
            target.write_text(custom([{
                "name": "github.com/gogo/protobuf", "ecosystem": "Go", "version": version,
            }]))
            output = work / f"{case}-{side}"
            subprocess.run([
                sys.executable, "-B", Path(__file__).with_name("probe.py"),
                root / "scanner", cache, target, output,
            ], check=True)
            run = json.loads((output / "run.json").read_text())
            if (run["db_sha256_before"] != digest or run["db_sha256_after"] != digest
                    or run["input_sha256"] != run["input_sha256_after"]):
                raise ValueError("input changed")
            if run["outcome"] != "exited" or run["scanner_sha256_after"] != SCANNER_SHA256:
                raise ValueError(f"invalid run: {output}")
            result = json.loads((output / "stdout").read_text())
            row, = [p for group in result["results"] for p in group["packages"]]
            package = row["package"]
            if (package["ecosystem"], package["name"], package["version"]) != (
                    "Go", "github.com/gogo/protobuf", version):
                raise ValueError(f"unexpected target: {output}")
            records.append({
                "case": case, "side": side, "package": package,
                "archive_sha256": digest,
                "ids": sorted(v["id"] for v in row.get("vulnerabilities", [])),
                "stdout_sha256": sha256(output / "stdout"),
                **{key: run[key] for key in ("observed_at", "status", "elapsed_seconds")},
            })
            print(output.name, run["status"], records[-1]["ids"], flush=True)
    write_observations(work, records)


def write_observations(work, records):
    pending = {(case, side) for case in EXPECTED for side in EXPECTED[case]}
    for record in records:
        case, side = record["case"], record["side"]
        if (case, side) not in pending:
            raise ValueError(f"unexpected or duplicate observation: {case}-{side}")
        pending.remove((case, side))
        expected = EXPECTED[case][side]
        actual = record["status"], record["ids"]
        if actual != expected:
            raise ValueError(f"{case}-{side}: expected {expected}, got {actual}")
    if pending:
        raise ValueError(f"missing observations: {sorted(pending)}")
    (work / "observations.json").write_text(json.dumps(records, indent=2) + "\n")


if __name__ == "__main__":
    main(Path(sys.argv[1]).resolve())
