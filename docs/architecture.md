# Architecture

vee compares Go, npm and mise declarations in locally available Git snapshots. The staged mode compares HEAD with the selected index. The revision mode compares a merge base with a target commit. Both modes feed captured manifest contents to the same declaration comparator.

## Package boundaries

- `cmd/vee` starts the command-line program.
- `internal/actionrun` runs [dependency reviews](specs/internal/actionrun/README.md) against local Git history and replays saved reports.
- `internal/adapter/github` handles [GitHub Actions](specs/internal/adapter/github/README.md) inputs, log protection, status outputs and summaries. The CI adapter uses the layout from [Discussion #98](https://github.com/gkzz/vee/discussions/98#discussioncomment-20490971). It runs outside the product CLI and makes no API requests.
- `internal/cli` parses arguments, coordinates comparison and output, and maps results to exit codes.
- `internal/compare` classifies changes and builds a [shared report](adr/0012-shared-report.md) from the confirmed changes and diagnostics in `diff.Result`.
- `internal/report` defines the report types, checks [saved JSON v1, v2 and v3 reports](specs/show.md) and produces text and JSON. It can render a report without Git or the comparison core. See [ADR 0014](adr/0014-report-consumers.md).
- `internal/staged` reads Git snapshots and revalidates the staged snapshot. With `--config`, it reads [project settings](specs/project-settings.md) from HEAD for staged comparisons or the merge base for revision comparisons.
- `internal/diff` matches manifests, matches declarations across types and compares their values.

See [ADR 0015](adr/0015-go-package-layout.md) for the layout and the [report dependency check](specs/internal/report/README.md#package-dependencies) for the import rules.

`vee show` reads [JSON v3](specs/mise-lock.md#json-v3) without Git or settings. With `--json`, the resolved scope selects v1 for declarations, v2 for the fixed pair or v3 for expanded locks. See [project settings](specs/project-settings.md).

The comparison reads Git object IDs, does not fetch missing objects and does not change the index or worktree. See the [Git snapshot specification](specs/git-snapshot.md) for capture and manifest correspondence rules.

[ADR 0016](adr/0016-vee-diff-action.md) assigns comparison and replay steps to the local composite action. Callers keep control of trusted inputs and workflow policy.

## Limits

vee compares declarations recorded in `go.mod`, [`package.json`](specs/package-json.md) and supported [mise files](specs/mise.md). The optional [mise lock comparison](specs/mise-lock.md) also reads locked versions from `.config/mise/mise.lock`. vee does not resolve dependency graphs, assess vulnerabilities, judge compatibility or decide whether a change should be committed. CI callers provide the commits and Git history needed for comparison. See [ADR 0011](adr/0011-package-json.md) and [ADR 0013](adr/0013-mise.md).
