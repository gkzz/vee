"""Prepare a version PR or publish the archives checked for its merge SHA."""

import base64
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path


def github(*args, stdin=None):
    result = subprocess.run(["gh", *args], input=stdin, stdout=subprocess.PIPE,
                            text=True, check=True)
    if args[0] == "api" and "--jq" not in args:
        return json.loads(result.stdout)
    return result.stdout.strip()


def validate(version):
    if not re.fullmatch(r"(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}", version):
        raise ValueError("Expected VERSION in X.Y.Z format")


def bump(version, kind):
    validate(version)
    index = ("major", "minor", "patch").index(kind)
    parts = list(map(int, version.split(".")))
    parts[index] += 1
    parts[index + 1:] = [0] * (2 - index)
    return ".".join(map(str, parts))


def prepare(version, kind, gh=github):
    repo = os.environ["GITHUB_REPOSITORY"]
    api = f"repos/{repo}"
    sha = os.environ["GITHUB_SHA"]
    new = bump(version, kind)
    branch, tag = f"release/{new}", f"v{new}"
    pages = gh("api", f"{api}/pulls?state=open&per_page=100", "--paginate", "--slurp")
    for page in pages:
        for pr in page:
            head = pr["head"]
            if head["ref"].startswith("release/") and (head["repo"] or {}).get("full_name") == repo:
                raise ValueError("Review the open release PR first")
    refs = gh("api", f"{api}/git/matching-refs/tags/{tag}")
    if any(ref["ref"] == f"refs/tags/{tag}" for ref in refs):
        raise ValueError("Tag already exists")

    previous = "archive/review-engine-v1" if version == "0.0.0" else f"v{version}"
    notes = gh("api", f"{api}/releases/generate-notes", "-f", f"tag_name={tag}",
               "-f", f"target_commitish={sha}", "-f", f"previous_tag_name={previous}")["body"]
    if not notes.strip():
        raise ValueError("Empty release notes")

    # Creating the ref fails if a closed PR or an interrupted run left it behind.
    gh("api", f"{api}/git/refs", "-f", f"ref=refs/heads/{branch}", "-f", f"sha={sha}")
    path = f"{api}/contents/VERSION"
    blob = gh("api", f"{path}?ref={sha}")["sha"]
    content = base64.b64encode(f"{new}\n".encode()).decode()
    gh("api", path, "-X", "PUT", "-f", f"branch={branch}", "-f", f"sha={blob}",
       "-f", f"message=chore(release): {tag}", "-f", f"content={content}")
    return gh("pr", "create", "--repo", repo, "--base", "main", "--head", branch,
              "--title", tag, "--body", notes, "--label", "Type: Release",
              "--assignee", os.environ["GITHUB_ACTOR"])


def candidate(pr, repo, version):
    validate(version)
    sha = pr["merge_commit_sha"]
    if not (pr["merged"] is True and pr["base"]["ref"] == "main"
            and (pr["head"]["repo"] or {}).get("full_name") == repo
            and pr["head"]["ref"] == f"release/{version}"
            and pr["title"] == f"v{version}" and (pr["body"] or "").strip()
            and any(label["name"] == "Type: Release" for label in pr["labels"])
            and re.fullmatch("[0-9a-f]{40}", sha or "")):
        raise ValueError("PR does not match the release contract")
    return sha


def assets(dist, sha):
    files = []
    for system in ("linux", "darwin", "windows"):
        for arch in ("amd64", "arm64"):
            ext = "zip" if system == "windows" else "tar.gz"
            files.append(dist / f"vee_{sha}_{system}_{arch}.{ext}")
    manifest = dist / "checksums.txt"
    if set(dist.iterdir()) != {*files, manifest} or any(
        p.is_symlink() or not p.is_file() or not p.stat().st_size for p in [*files, manifest]
    ):
        raise ValueError("Unexpected release files")
    expected = "".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in files)
    if manifest.read_text() != expected:
        raise ValueError("Checksum mismatch")
    return [str(p) for p in [*files, manifest]]


def publish(dist, tag, sha, notes, gh=github):
    files = assets(dist, sha)
    repo = os.environ["GITHUB_REPOSITORY"]
    api = f"repos/{repo}"
    # The by-tag endpoint only finds published releases. Include drafts here.
    existing = gh("api", f"{api}/releases?per_page=100", "--paginate", "--jq",
                  f'.[] | select(.tag_name == "{tag}") | .html_url')
    if existing:
        raise ValueError(f"Inspect existing release or draft: {existing}")
    refs = gh("api", f"{api}/git/matching-refs/tags/{tag}")
    ref = f"refs/tags/{tag}"
    if not any(item["ref"] == ref for item in refs):
        gh("api", f"{api}/git/refs", "-f", f"ref={ref}", "-f", f"sha={sha}")
    # Resolve lightweight and annotated tags. --verify-tag only checks existence.
    if gh("api", f"{api}/commits/tags/{tag}")["sha"] != sha:
        raise ValueError("Tag points to a different commit")
    return gh("release", "create", tag, "--repo", repo, "--verify-tag",
              "--title", tag, "--notes-file", "-", *files, stdin=notes)


def main(command):
    env = os.environ
    version = Path("VERSION").read_text().removesuffix("\n")
    if command == "prepare":
        if env["GITHUB_REF"] != "refs/heads/main":
            raise ValueError("Select main")
        url = prepare(version, env["SEMVER"])
        with open(env["GITHUB_STEP_SUMMARY"], "a") as summary:
            print(url, file=summary)
        return

    pr = json.loads(Path(env["GITHUB_EVENT_PATH"]).read_text())["pull_request"]
    sha = candidate(pr, env["GITHUB_REPOSITORY"], version)
    if subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip() != sha:
        raise ValueError("Wrong checkout")
    if command == "publish":
        url = publish(Path(env["RUNNER_TEMP"]) / "dist", pr["title"], sha, pr["body"])
        with open(env["GITHUB_OUTPUT"], "a") as output:
            print(f"url={url}", file=output)
    elif command != "check":
        raise ValueError("Unknown command")


if __name__ == "__main__":
    main(sys.argv[1])
