# Architecture

vee compares Go, npm and mise declarations in locally available Git snapshots. The staged mode compares HEAD with the selected index. The revision mode compares a merge base with a target commit. Both modes feed captured manifest contents to the same declaration comparator.

## Package boundaries

### CLI package imports

Each arrow points from a Go package to a package it imports directly.
The diagram starts at `cmd/vee` and shows production imports within vee.
For the order in which data moves through a staged comparison, [follow a comparison](contributing/first-contribution.md#follow-a-comparison).

```mermaid
flowchart TD
    main["cmd/vee"] --> cli
    cli --> staged
    cli --> compare
    cli --> diff
    cli --> report
    cli --> custommanager
    staged --> diff
    compare --> diff
    compare --> report
    diff --> manager
    diff --> custommanager
    manager --> custommanager
    manager --> dockerrefs
    manager --> workflowrefs
```

For example, `compare` imports `diff` to consume `diff.Result`.
It also imports `report` to build `report.Report`, keeping presentation out of `diff`.
The [dependency tests](../../internal/dependencies_test.go) forbid `diff` from depending on `report`, even through another package.

### Package responsibilities

- `cmd/vee` starts the command-line program.
- `internal/actionrun` runs [dependency reviews](../specs/internal/actionrun/README.md) against local Git history and replays saved reports.
- `internal/adapter/github` handles [GitHub Actions](../specs/internal/adapter/github/README.md) inputs, log protection, status outputs and summaries. The CI adapter uses the layout from [Discussion #98](https://github.com/gkzz/vee/discussions/98#discussioncomment-20490971). It runs outside the product CLI and makes no API requests.
- `internal/cli` parses arguments, coordinates comparison and output, and maps results to exit codes.
- `internal/compare` classifies changes and builds a [shared report](adr/0012-shared-report.md) from the confirmed changes and diagnostics in `diff.Result`.
- `internal/report` defines the report types, checks [saved JSON reports](../specs/show.md) and produces text and JSON. It can render a report without Git or the comparison core. See [ADR 0014](adr/0014-report-consumers.md).
- `internal/staged` reads Git snapshots and revalidates the staged snapshot. With `--config`, it reads [project settings](../specs/project-settings.md) from HEAD for staged comparisons or the merge base for revision comparisons.
- `internal/diff` matches manifests, matches declarations across types and compares their values.
- `internal/manager` builds [independent checks](../specs/internal/manager/README.md) from effective settings. See [ADR 0026](adr/0026-manager-factory.md).

See [ADR 0015](adr/0015-go-package-layout.md) for the layout and the [report dependency check](../specs/internal/report/README.md#package-dependencies) for the import rules.

The effective [comparison scope](../usage/dependency-coverage.md) determines the [JSON report version](../specs/staged-diff.md#json-output). [`vee show`](../specs/show.md) reads the report without Git or settings.

The comparison reads Git object IDs, does not fetch missing objects and does not change the index or worktree. See the [Git snapshot specification](../specs/git-snapshot.md) for capture and manifest correspondence rules.

[ADR 0016](adr/0016-vee-diff-action.md) assigns comparison and replay steps to the local composite action. Callers keep control of trusted inputs and workflow policy.

## Limits

vee compares declarations recorded in `go.mod`, [`package.json`](../specs/package-json.md) and supported [mise files](../specs/mise.md). The optional [mise lock comparison](../specs/mise-lock.md) also reads locked versions for the selected config and lockfile pairs. vee does not resolve dependency graphs, assess vulnerabilities, judge compatibility or decide whether a change should be committed. CI callers provide the commits and Git history needed for comparison. See [ADR 0011](adr/0011-package-json.md) and [ADR 0013](adr/0013-mise.md).

## Threat model

vee reads Git metadata and manifest contents from local snapshots and prints a comparison. Git repository data is untrusted input.

| Boundary | Risk and control |
| --- | --- |
| Git process | Repository configuration or partial clones could trigger helpers or fetches. Disable lazy fetching and unsafe inherited behavior for reads. |
| Git objects and paths | Malformed manifests, unusual paths, symlinks and gitlinks can obscure correspondence. Read captured object IDs, validate paths and report ambiguity instead of inventing additions or removals. |
| npm input | Reject malformed JSON, duplicate keys and invalid Unicode before comparing [package.json](../specs/package-json.md) declarations. |
| Snapshot to output | The index may change during comparison. Revalidate the relevant snapshot before printing and report failure if it changed. |
| Output | Manifest names can contain terminal control characters. Escape terminal values and encode JSON structurally. |

Comparison performs no network requests and does not change the worktree or Git index. It does not assess vulnerability, compatibility or upgrade safety. See the [Git snapshot contract](../specs/git-snapshot.md).
