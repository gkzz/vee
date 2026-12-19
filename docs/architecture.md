# Architecture

vee compares Go and npm dependency declarations in locally available Git snapshots. The staged mode compares HEAD with the selected index. The revision mode compares a merge base with a target commit. Both modes feed captured `go.mod` and `package.json` contents to the same declaration comparator.

## Package boundaries

- `cmd/vee` starts the command-line program.
- `internal/cli` parses arguments, classifies version changes and builds a [shared report](adr/0012-shared-report.md) for text and JSON.
- `internal/staged` reads Git snapshots and revalidates the staged snapshot.
- `internal/diff` matches manifests and matches declarations across types and compares their values.

The comparison reads Git object IDs, does not fetch missing objects and does not change the index or worktree. See the [Git snapshot specification](specs/git-snapshot.md) for capture and manifest correspondence rules.

## Limits

vee compares declarations recorded in `go.mod` and [`package.json`](specs/package-json.md). It does not resolve dependency graphs, assess vulnerabilities, judge compatibility or decide whether a change should be committed. CI callers provide the commits and Git history needed for comparison. See [ADR 0011](adr/0011-package-json.md).
