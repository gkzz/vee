"""Prepare the public and synthetic Go inventories for the v2.7.1 probe."""

import argparse
import json
from pathlib import Path
import subprocess


PUBLIC = (
    ("github.com/gogo/protobuf", "v1.3.1", "v1.3.2"),
    ("golang.org/x/crypto", "v0.30.0", "v0.31.0"),
    ("golang.org/x/mod", "v0.42.0", "v0.43.0"),
)


def manifest(targets):
    requires = "".join(f"\nrequire {module} {version}\n" for module, version in targets)
    return "module example.invalid/probe\n" + requires


def custom(packages):
    return json.dumps({"results": [{"packages": [{"package": p} for p in packages]}]}) + "\n"


def inventory(directory, targets):
    directory.mkdir()
    (directory / "go.mod").write_text(manifest(targets))
    (directory / "targets.json").write_text(custom([
        {"name": module, "version": version, "ecosystem": "Go"} for module, version in targets
    ]))
    (directory / "inventory.cdx.json").write_text(json.dumps({
        "bomFormat": "CycloneDX", "specVersion": "1.5", "version": 1,
        "components": [
            {"type": "library", "name": module, "version": version,
             "purl": f"pkg:golang/{module}@{version}"}
            for module, version in targets
        ],
    }) + "\n")
    (directory / "expected.json").write_text(json.dumps([
        ["Go", module, version] for module, version in targets
    ]) + "\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="New directory under a private scratch directory")
    args = parser.parse_args()
    args.output.mkdir()
    before = [(module, old) for module, old, _ in PUBLIC]
    after = [(module, new) for module, _, new in PUBLIC]
    inventory(args.output / "before", before)
    inventory(args.output / "after", after)
    inventory(args.output / "both", before + after)
    inventory(args.output / "fixed", [after[0]])
    inventory(args.output / "synthetic", [
        ("example.invalid/affected", "v1.2.0"),
        ("example.invalid/fixed", "v1.3.0"),
        ("example.invalid/major/v2", "v2.1.0"),
        ("example.invalid/pseudo", "v0.0.0-20260101000000-0123456789ab"),
        ("example.invalid/unknown", "v1.0.0"),
    ])
    inventory(args.output / "pseudo", [
        ("example.invalid/pseudo", "v0.0.0-20260101000000-0123456789ab"),
    ])
    inventory(args.output / "unscannable", [("example.invalid/affected", "v1.2.0")])
    (args.output / "unscannable/targets.json").write_text(custom([
        {"name": "example.invalid/affected", "version": "v1.2.0", "ecosystem": "Go"},
        {"name": "example.invalid/no-version", "ecosystem": "Go"},
    ]))
    (args.output / "unscannable/inventory.cdx.json").write_text(json.dumps({
        "bomFormat": "CycloneDX", "specVersion": "1.5", "version": 1,
        "components": [
            {"type": "library", "name": "example.invalid/affected", "version": "v1.2.0",
             "purl": "pkg:golang/example.invalid/affected@v1.2.0"},
            {"type": "library", "name": "no-go-coordinate", "version": "1.0",
             "cpe": "cpe:2.3:a:example:no_go_coordinate:1.0:*:*:*:*:*:*:*"},
        ],
    }) + "\n")
    (args.output / "empty.json").write_text(custom([]))
    (args.output / "malformed.json").write_text('{"results": [')

    repo = args.output / "staged"
    repo.mkdir()
    manifest_path = repo / "go.mod"

    def git(*command):
        return subprocess.check_output(
            ["git", "-C", str(repo), "-c", "core.hooksPath=/dev/null", *command],
            env={"PATH": "/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null",
                 "GIT_AUTHOR_NAME": "Fixture", "GIT_AUTHOR_EMAIL": "fixture@example.invalid",
                 "GIT_COMMITTER_NAME": "Fixture", "GIT_COMMITTER_EMAIL": "fixture@example.invalid"},
            text=True,
        )

    git("init", "--quiet")
    manifest_path.write_text(manifest(before))
    git("add", "go.mod")
    git("commit", "--quiet", "-m", "Fixture baseline")
    manifest_path.write_text(manifest(after))
    git("add", "go.mod")
    manifest_path.write_text(manifest([("golang.org/x/mod", "v0.99.0")]))
    for ref, snapshot in (("HEAD:go.mod", "before"), (":go.mod", "after")):
        if git("show", ref) != (args.output / snapshot / "go.mod").read_text():
            raise SystemExit(f"{ref} differs from the {snapshot} fixture")


if __name__ == "__main__":
    main()
