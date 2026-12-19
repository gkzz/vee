# Architecture

vee compares Go, npm and mise declarations in locally available Git snapshots. The staged mode compares HEAD with the selected index. The revision mode compares a merge base with a target commit. Both modes feed captured manifest contents to the same declaration comparator.

## Package boundaries

- `cmd/vee` starts the command-line program.
- `internal/cli` parses arguments, classifies version changes and builds a [shared report](adr/0012-shared-report.md) for text and JSON.
- `internal/staged` reads Git snapshots and revalidates the staged snapshot.
- `internal/diff` matches manifests, matches declarations across types and compares their values.

The comparison reads Git object IDs, does not fetch missing objects and does not change the index or worktree. See the [Git snapshot specification](specs/git-snapshot.md) for capture and manifest correspondence rules.

## Limits

vee compares declarations recorded in `go.mod`, [`package.json`](specs/package-json.md) and supported [mise files](specs/mise.md). It does not resolve dependency graphs, assess vulnerabilities, judge compatibility or decide whether a change should be committed. CI callers provide the commits and Git history needed for comparison. See [ADR 0011](adr/0011-package-json.md) and [ADR 0013](adr/0013-mise.md).
