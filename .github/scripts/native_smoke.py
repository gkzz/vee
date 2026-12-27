#!/usr/bin/env python3
"""Verify and run the packaged vee binary for this native runner."""

from __future__ import annotations

import hashlib
import json
import os
import platform
import re
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path


def fail(message: str) -> None:
    raise SystemExit(f"native smoke test: {message}")


def required_env(name: str) -> str:
    value = os.environ.get(name, "")
    if not value:
        fail(f"{name} is required")
    return value


def target() -> tuple[str, str]:
    system = platform.system()
    goos = {"Darwin": "darwin", "Linux": "linux", "Windows": "windows"}.get(system)
    goarch = {"AMD64": "amd64", "x86_64": "amd64", "ARM64": "arm64", "aarch64": "arm64"}.get(
        platform.machine()
    )
    if goos is None or goarch is None:
        fail(f"unsupported native runner {system}/{platform.machine()}")
    return goos, goarch


def extract_binary(archive: Path, binary_name: str, destination: Path) -> None:
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as bundle:
            matches = [item for item in bundle.infolist() if item.filename == binary_name]
            if len(matches) != 1 or matches[0].is_dir():
                fail(f"{archive.name} must contain exactly one regular {binary_name}")
            with bundle.open(matches[0]) as source, destination.open("wb") as output:
                output.write(source.read())
    else:
        with tarfile.open(archive, "r:gz") as bundle:
            matches = [item for item in bundle.getmembers() if item.name == binary_name]
            if len(matches) != 1 or not matches[0].isreg():
                fail(f"{archive.name} must contain exactly one regular {binary_name}")
            source = bundle.extractfile(matches[0])
            if source is None:
                fail(f"cannot read {binary_name} from {archive.name}")
            with source, destination.open("wb") as output:
                output.write(source.read())
    if os.name != "nt":
        destination.chmod(0o755)


def run(argv: list[str], cwd: Path, env: dict[str, str], *, capture: bool = False) -> subprocess.CompletedProcess[str]:
    try:
        result = subprocess.run(
            argv,
            cwd=cwd,
            env=env,
            check=True,
            text=True,
            stdout=subprocess.PIPE if capture else None,
            stderr=subprocess.PIPE if capture else None,
        )
    except subprocess.CalledProcessError as error:
        detail = (error.stderr or error.stdout or "").strip()
        fail(f"{argv[0]} exited {error.returncode}" + (f": {detail}" if detail else ""))
    except OSError as error:
        fail(f"could not start {argv[0]}: {error}")
    return result


def verify_report(report: object) -> None:
    if not isinstance(report, dict):
        fail("diff did not emit one JSON object")
    changes = report.get("changes")
    if (
        report.get("schemaVersion") != 1
        or report.get("complete") is not True
        or report.get("diagnostics") != []
        or not isinstance(changes, list)
        or len(changes) != 1
    ):
        fail("diff report must be complete, have no diagnostics, and contain one change")
    change = changes[0]
    expected = {
        "manager": "gomod",
        "packageFile": "go.mod",
        "depName": "example.org/lib",
        "changeType": "modified",
        "versionChange": "upgrade",
    }
    if not isinstance(change, dict) or any(change.get(key) != value for key, value in expected.items()):
        fail("diff report does not contain the expected Go module upgrade")
    before = change.get("before")
    after = change.get("after")
    if (
        not isinstance(before, dict)
        or not isinstance(after, dict)
        or before.get("value") != "v1.0.0"
        or after.get("value") != "v1.1.0"
    ):
        fail("diff report has unexpected before or after versions")


def main() -> None:
    release_dir = Path(required_env("VEE_RELEASE_DIR"))
    sha = required_env("GITHUB_SHA").lower()
    runner_temp = Path(required_env("RUNNER_TEMP"))
    if re.fullmatch(r"[0-9a-f]{40}", sha) is None:
        fail("GITHUB_SHA must be a full 40-character commit SHA")
    goos, goarch = target()
    extension = ".zip" if goos == "windows" else ".tar.gz"
    archive_name = f"vee_{sha}_{goos}_{goarch}{extension}"
    archive = release_dir / archive_name
    if not archive.is_file() or archive.is_symlink():
        fail(f"missing regular archive {archive}")

    checksum_path = release_dir / "checksums.txt"
    if not checksum_path.is_file() or checksum_path.is_symlink():
        fail("checksums.txt is missing or is not a regular file")
    checksum_rows = [line.split() for line in checksum_path.read_text(encoding="utf-8").splitlines()]
    matching = [row for row in checksum_rows if len(row) == 2 and row[1].lstrip("* ") == archive_name]
    if len(matching) != 1 or re.fullmatch(r"[0-9a-fA-F]{64}", matching[0][0]) is None:
        fail(f"checksums.txt must contain exactly one valid checksum for {archive_name}")
    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
    if digest.lower() != matching[0][0].lower():
        fail(f"SHA-256 mismatch for {archive_name}")

    binary_name = "vee.exe" if goos == "windows" else "vee"
    run_env = os.environ.copy()
    for key in list(run_env):
        if key.startswith("GIT_"):
            run_env.pop(key)
    run_env.update(
        {
            "GIT_CONFIG_GLOBAL": os.devnull,
            "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_ALLOW_PROTOCOL": "file",
            "GIT_NO_LAZY_FETCH": "1",
            "GOTOOLCHAIN": "local",
            "GOWORK": "off",
            "GOPROXY": "off",
            "GOSUMDB": "off",
        }
    )
    with tempfile.TemporaryDirectory(prefix="vee-native-smoke-", dir=runner_temp) as temporary:
        work = Path(temporary)
        binary = work / binary_name
        extract_binary(archive, binary_name, binary)
        repo = work / "fixture"
        repo.mkdir()
        run(["git", "init", "-q", str(repo)], work, run_env)
        module = repo / "go.mod"
        module.write_text("module example.org/app\n\ngo 1.26\n\nrequire example.org/lib v1.0.0\n", encoding="utf-8")
        run(["git", "add", "go.mod"], repo, run_env)
        run(["git", "-c", "user.name=vee", "-c", "user.email=vee@example.org", "commit", "-qm", "baseline"], repo, run_env)
        module.write_text("module example.org/app\n\ngo 1.26\n\nrequire example.org/lib v1.1.0\n", encoding="utf-8")
        run(["git", "add", "go.mod"], repo, run_env)
        diff = run([str(binary), "diff", "--staged", "--json"], repo, run_env, capture=True)
        try:
            report = json.loads(diff.stdout)
        except json.JSONDecodeError as error:
            fail(f"diff output is invalid JSON: {error}")
        verify_report(report)
        report_path = work / "report.json"
        report_path.write_text(diff.stdout, encoding="utf-8")
        shown = run([str(binary), "show", str(report_path)], work, run_env, capture=True)
        expected_text = run([str(binary), "diff", "--staged"], repo, run_env, capture=True)
        if shown.stdout != expected_text.stdout:
            fail("vee show output differs from the direct staged comparison")

    go_version = os.environ.get("VEE_BUILD_GO_VERSION", "unspecified")
    print(f"Verified commit {sha}")
    print(f"Native target {goos}/{goarch} on {platform.platform()}")
    print(f"Archive {archive_name} (SHA-256 {digest})")
    print(f"Packaged binary passed staged diff and offline show replay (Go build {go_version})")
    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary:
        with Path(summary).open("a", encoding="utf-8") as output:
            output.write(
                f"### Native packaged CLI smoke test\n\n"
                f"- Commit: `{sha}`\n- Runner: `{goos}/{goarch}` ({platform.platform()})\n"
                f"- Archive: `{archive_name}`\n- SHA-256: `{digest}`\n"
                f"- Build Go: `{go_version}`\n- Result: checksum, extraction, staged upgrade and `vee show` replay passed.\n"
            )


if __name__ == "__main__":
    main()
