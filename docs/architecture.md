# Architecture

vee compares Go dependency declarations in locally available Git snapshots. The staged mode compares HEAD with the selected index. The revision mode compares a merge base with a target commit. Both modes feed captured `go.mod` contents to the same declaration comparator.

## Package boundaries

- `cmd/vee` starts the command-line program.
- `internal/cli` parses arguments, classifies version changes and presents text or JSON results.
- `internal/staged` reads Git snapshots and revalidates the staged snapshot.
- `internal/diff` matches manifests and compares declared versions.

The comparison reads Git object IDs, does not fetch missing objects and does not change the index or worktree. See the [Git snapshot specification](specs/git-snapshot.md) for capture and manifest correspondence rules.

## Limits

vee compares declarations recorded in `go.mod`. It does not resolve dependency graphs, assess vulnerabilities, judge compatibility or decide whether a change should be committed. CI callers provide the commits and Git history needed for comparison. See [ADR 0010](adr/0010-deterministic-dependency-diffs.md).
