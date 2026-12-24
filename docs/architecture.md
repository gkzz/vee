# Architecture

Both [comparison modes](specs/git-snapshot.md) pass the captured manifests to the same comparison code.

## Package boundaries

- `cmd/vee` starts the command-line program.
- `internal/cli` parses arguments, coordinates comparison and output, and maps results to exit codes.
- `internal/compare` classifies changes and builds a [shared report](adr/0012-shared-report.md) from the confirmed changes and diagnostics in `diff.Result`.
- `internal/report` defines the report types, checks [saved JSON v1, v2 and v3 reports](specs/show.md) and produces text and JSON. It can render a report without Git or the comparison core. See [ADR 0014](adr/0014-report-consumers.md).
- `internal/staged` reads Git snapshots and revalidates the staged snapshot. It also selects the baseline for [project settings](specs/project-settings.md).
- `internal/diff` matches manifests, matches declarations across types and compares their values.

See [ADR 0015](adr/0015-go-package-layout.md) for the layout and the [report dependency check](specs/internal/report/README.md#package-dependencies) for the import rules.

The `vee show` command starts at the report reader and bypasses Git, project settings and comparison.

## Limits

The [comparison contracts](specs/README.md#comparison-contracts) define which manifests and [mise lockfile pairs](specs/mise-lock.md#root-level-grouping) vee reads. The caller supplies the commits and Git history. See [non-goals](non-goals.md) for decisions outside vee's scope.
