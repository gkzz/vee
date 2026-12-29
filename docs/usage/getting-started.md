# Get started with vee

## Install

From the root of this repository, run the following command with Go 1.26 or later. Include your Go binary directory in `PATH` so your shell can find `vee`.

```sh
go install ./cmd/vee
```

## Run your first comparison

Use Bash, Git and `vee` to try an npm upgrade before committing. It creates a temporary repository and removes it on exit. The subshell clears repository-specific Git variables before initialization. The sample commit supplies its own identity and skips signing. No npm install is needed.

```bash
(
  set -eu
  local_vars=$(git rev-parse --local-env-vars)
  while read -r name; do unset "$name"; done <<< "$local_vars"
  workdir=$(mktemp -d /tmp/vee.XXXXXXXX)
  trap 'rm -rf "$workdir"' EXIT
  cd "$workdir"
  git init -q
  echo '{"dependencies":{"example":"1.0.0"}}' > package.json
  git add package.json
  git -c user.name=Example -c user.email=example@example.invalid \
    commit --no-gpg-sign -qm "Initial dependencies"
  vee diff HEAD...HEAD

  echo '{"dependencies":{"example":"2.0.0"}}' > package.json
  git add package.json
  vee diff --staged
  vee diff --staged --json > report.json
  vee show report.json
)
```

1. Comparing the current commit with itself (`HEAD...HEAD`) prints `No dependency changes.` and exits 0.
2. `vee diff --staged` reports the upgrade you staged with `git add`. It ignores later edits until you stage them.
3. Redirecting the JSON output saves the comparison in `report.json`. Replay with `vee show` displays the upgrade offline without running the comparison again.

Expect this output twice, once from the staged comparison and once from replay.

```text
package.json
  ↑ dependencies:example  1.0.0 → 2.0.0

1 changed requirement
```

See [command outputs](outputs.md#quick-reference) to interpret other results. For a pull request, fetch both revisions and their history. Choose a [revision range](commands.md#compare-dependencies) or [set up GitHub Actions](github-actions.md).
