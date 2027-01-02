# Key concepts

vee compares dependency declarations in two local Git snapshots.
A declaration is what a file asks for, such as `"example-linter": "^1.0.0"` in `package.json`.
vee cannot tell you which version a build will select or whether an upgrade is safe.

## Detection, classification and reporting

The command `vee diff` uses several packages. The Go package `diff` handles only part of that work.

| Package | Question | Result |
| --- | --- | --- |
| [`staged`](../../specs/internal/staged/README.md) | Which inputs should vee compare? | Local snapshots and a reader for file contents |
| [`diff`](../../specs/internal/diff/README.md) | Which declarations changed? | A `diff.Result` with confirmed changes and comparison issues |
| [`compare`](../../specs/internal/compare/README.md) | What kind of change is it? | A `report.Report` with classifications, diagnostics and a completeness flag |
| [`report`](../../specs/internal/report/README.md) | How should users see the result? | Text or JSON |
| [`cli`](../../specs/internal/cli/README.md) | What did the user request? | Command selection, output and exit status |

### Why separate detection from classification?

vee can confirm a change even when its direction is unknown.

Suppose the same dependency stays in the `dependencies` section of the same `package.json`.
In each example, `diff` matches the name and section and keeps both values.

| Before | After | What `diff` detects | Direction from `compare` |
| --- | --- | --- | --- |
| `1.0.0` | `2.0.0` | Value changed | `upgrade` |
| `2.0.0` | `1.0.0` | Value changed | `downgrade` |
| `^1.0.0` | `^2.0.0` | Value changed | `unknown` |

The last edit changes a range.
Under the [npm rules](../../specs/package-json.md), vee orders exact numeric versions only.
The ranges still appear in the report, with `?` in the text output.

You can [test matching and classification separately](first-contribution.md#choose-relevant-tests-and-specifications) without creating a Git repository.
See [ADR 0015](../adr/0015-go-package-layout.md) for the package layout.

### What if the dependency moves and its version changes?

vee matches files first, then declarations within each file pair.
Only a matched declaration has two versions to compare.

Suppose `example-linter` appears once in each snapshot and changes from `1.0.0` to `2.0.0`.

| Where did the npm declaration move? | `changeType` | `versionChange` |
| --- | --- | --- |
| From `dependencies` to `devDependencies` in the same `package.json` | One `modified` row | `upgrade` |
| From `a/package.json` to `b/package.json` | One `removed` row and one `added` row | `null` on both rows |

Within a file, [same-section matches take priority](../../specs/staged-diff.md#how-vee-matches-declarations).
For a [section change](../../../internal/cli/report_transition_test.go), the row records both sections in `before.depType` and `after.depType`.
If only the section changes, `versionChange` is `unchanged`.

**Go files follow different [file matching rules](../../specs/git-snapshot.md#manifest-correspondence).**
vee matches `go.mod` files at the same path first if their module declarations agree.
It can pair two remaining paths if the same module declaration occurs exactly once in each snapshot.
For a matched move, changing a dependency from `v1.0.0` to `v1.1.0` produces [one upgrade at the new path](../../../internal/cli/diff_test.go).
The move itself adds no dependency change.

## Complete, incomplete or no report

`versionChange` describes one edit. `complete` describes coverage across the whole comparison.
An unknown direction alone leaves the comparison complete.

| Confirmed changes | `complete: true` | `complete: false` |
| --- | --- | --- |
| None | No changes found in scope | Gaps may hide changes |
| Some | All checks in scope completed | Keep [confirmed changes](../../../internal/compare/report_test.go) and explain the gaps |

An incomplete comparison and a fatal error both return exit code 1.
Only the incomplete comparison produces a report.

For example, the [staged npm tests](../../../internal/cli/package_json_test.go) cover two cases.

- A symlink at `package.json` leaves the comparison incomplete. Confirmed Go changes remain visible.
- A regular `package.json` with invalid JSON stops the comparison. The CLI writes an error to stderr and leaves stdout empty.

See [output and exit status](../../specs/staged-diff.md#output-and-exit-status) for the full set of outcomes.

## Comparison and replay

Both commands render a `report.Report`. They get it from different sources.

| Step | `vee diff --staged` | `vee show report.json` |
| --- | --- | --- |
| Input | The baseline and the selected Git index | Saved JSON |
| Git required | Yes | No |
| How vee gets the report | [`compare.Build`](../../../internal/compare/report.go) classifies detected changes | [`report.ReadJSON`](../../../internal/report/read.go) validates the saved report and keeps its classifications |
| Text output | `Report.Text` | `Report.Text` |
| Before writing | Recheck the staged snapshot | No snapshot check |

For `vee diff --staged`, the baseline is normally `HEAD`.
Before the first commit on a branch, vee uses an empty snapshot.
An explicit [`--config-path`](../../specs/project-settings.md) requires a committed settings file and fails in that case.

[`vee show`](../../../internal/cli/show.go) needs no project settings.
It reuses [`Report.Text`](../../../internal/report/text.go) without running the comparison again.
See the [replay contract](../../specs/show.md) and [ADR 0014](../adr/0014-report-consumers.md).

To follow the code, [trace a staged comparison](first-contribution.md#follow-a-comparison).
