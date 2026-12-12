"""Capture a bounded OSV-Scanner experiment on an isolated Linux host."""

import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import selectors
import signal
import subprocess
import time

from inventory import read_inventory


SCANNER_SHA256 = "fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8"


def capture(command, timeout, stdout_limit, stderr_limit):
    streams = {"stdout": bytearray(), "stderr": bytearray()}
    limits = {"stdout": stdout_limit, "stderr": stderr_limit}
    started = time.monotonic()
    deadline = started + timeout
    outcome = "exited"
    with subprocess.Popen(
        command, env={"PATH": "/usr/bin:/bin"}, stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, start_new_session=True,
    ) as process, selectors.DefaultSelector() as selector:
        selector.register(process.stdout, selectors.EVENT_READ, "stdout")
        selector.register(process.stderr, selectors.EVENT_READ, "stderr")
        try:
            while selector.get_map():
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    raise subprocess.TimeoutExpired(command, timeout)
                for key, _ in selector.select(remaining):
                    stream = streams[key.data]
                    room = limits[key.data] - len(stream)
                    chunk = os.read(key.fd, min(room + 1, 65536))
                    if not chunk:
                        selector.unregister(key.fileobj)
                        continue
                    stream.extend(chunk[:room])
                    if len(chunk) > room:
                        outcome = key.data + "_limit"
                        break
                if outcome != "exited":
                    break
            if outcome == "exited":
                process.wait(max(0, deadline - time.monotonic()))
        except subprocess.TimeoutExpired:
            outcome = "timeout"
        except KeyboardInterrupt:
            outcome = "interrupted"
        finally:
            if outcome != "exited":
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                process.wait(5)
    return streams, {
        "outcome": outcome,
        "status": process.returncode,
        "observed_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "elapsed_seconds": round(time.monotonic() - started, 3),
    }


def sha256(path):
    if not path.is_file():
        return None
    with path.open("rb") as handle:
        return hashlib.file_digest(handle, "sha256").hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("scanner", type=Path)
    parser.add_argument("db", type=Path, help="Explicit cache root, possibly empty")
    parser.add_argument("input", type=Path)
    parser.add_argument("output", type=Path, help="New directory for this run")
    parser.add_argument("--format", choices=("custom", "gomod", "cyclonedx"), default="custom")
    parser.add_argument("--expected", type=Path, help="Expected [ecosystem, module, version] rows")
    parser.add_argument("--timeout", type=float, default=30)
    parser.add_argument("--stdout-limit", type=int, default=2 * 1024 * 1024)
    parser.add_argument("--stderr-limit", type=int, default=256 * 1024)
    args = parser.parse_args()
    if not 0 < args.timeout <= 120 or min(args.stdout_limit, args.stderr_limit) < 1:
        parser.error("limits must be positive and the timeout must be at most 120 seconds")
    if not args.scanner.is_file() or not args.db.is_dir() or not args.input.is_file():
        parser.error("prepositioned scanner, DB root and input are required")
    if args.input.stat().st_size > 1024 * 1024:
        parser.error("input exceeds 1 MiB")
    expected = None
    if args.expected is not None:
        expected = {tuple(row) for row in json.loads(args.expected.read_text())}

    archive = args.db / "osv-scalibr/Go/all.zip"
    input_path = {"custom": "/input/targets.json", "gomod": "/input/go.mod",
                  "cyclonedx": "/input/inventory.cdx.json"}[args.format]
    lockfile = "osv-scanner:" + input_path if args.format == "custom" else input_path
    command = [
        "/usr/bin/unshare", "-Urn", "--", "/usr/bin/bwrap",
        "--unshare-pid", "--die-with-parent", "--clearenv",
        "--setenv", "OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY", "/db",
        "--ro-bind", str(args.scanner.resolve()), "/scanner",
        "--ro-bind", str(args.input.resolve()), input_path,
        "--dir", "/db/osv-scalibr/Go",
    ]
    if archive.is_file():
        command.extend(["--ro-bind", str(archive.resolve()), "/db/osv-scalibr/Go/all.zip"])
    command.extend([
        "--proc", "/proc", "--dev", "/dev", "--remount-ro", "/", "--chdir", "/input",
        "--", "/scanner", "scan", "source", "--offline", "--no-resolve",
        "--no-call-analysis=go", "--all-packages", "--format=json", "--lockfile", lockfile,
    ])
    expected_db = sha256(archive)
    input_digest = sha256(args.input)
    scanner_before = sha256(args.scanner)
    if scanner_before != SCANNER_SHA256:
        parser.error("scanner digest does not match the pinned binary before execution")
    args.output.mkdir()
    streams, run = capture(command, args.timeout, args.stdout_limit, args.stderr_limit)
    scanner_after = sha256(args.scanner)
    for name, data in streams.items():
        (args.output / name).write_bytes(data)
    run.update({
        "command": command,
        "scanner_sha256_before": scanner_before,
        "scanner_sha256_after": scanner_after,
        "input_sha256": input_digest,
        "db_sha256_before": expected_db,
        "db_sha256_after": sha256(archive),
        "input_sha256_after": sha256(args.input),
        "timeout_seconds": args.timeout,
        "stdout_limit": args.stdout_limit,
        "stderr_limit": args.stderr_limit,
    })
    (args.output / "run.json").write_text(json.dumps(run, indent=2) + "\n")
    if scanner_after != SCANNER_SHA256:
        parser.exit(1, "scanner digest does not match the pinned binary after execution\n")
    if expected is not None and run["outcome"] == "exited":
        rows, issues = read_inventory(bytes(streams["stdout"]), expected)
        observations = {
            "reported_rows": [
                {"coordinate": coordinate, "reported_findings": findings}
                for coordinate, findings in sorted(rows.items())
            ],
            "inventory_issues": issues,
        }
        (args.output / "inventory.json").write_text(json.dumps(observations, indent=2) + "\n")
    return 130 if run["outcome"] == "interrupted" else 0


if __name__ == "__main__":
    raise SystemExit(main())
