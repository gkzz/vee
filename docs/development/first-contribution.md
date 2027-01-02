# Your first contribution to vee

Pick a task below. Open the source file and [choose a test](#choose-relevant-tests-and-specifications).
See the [development guide](README.md) for setup and checks.

## Find where to make your change

| Task | Start here | Also check |
| --- | --- | --- |
| Change a `vee diff` flag or default | [diff.go](../../internal/cli/diff.go), [settings.go](../../internal/cli/settings.go) | [Help tests](../../internal/cli/usage_test.go), [settings precedence](../specs/project-settings.md#precedence-and-examples) |
| Select Git snapshots | [`CaptureStaged`](../../internal/staged/changes.go), [`CaptureRevisions`](../../internal/staged/revisions.go) | [Snapshot rules](../specs/git-snapshot.md) |
| Read npm declarations | [package_json.go](../../internal/diff/package_json.go) | [Parser tests](../../internal/diff/package_json_test.go), [supported fields](../specs/package-json.md) |
| Match a moved `go.mod` | [`matchManifestMoves`](../../internal/diff/manifests.go) | [Manifest tests](../../internal/diff/manifests_test.go) |
| Handle a moved `package.json` | [Path comparison](../../internal/diff/changes.go) | [`TestPackageJSONPathMove`](../../internal/diff/package_json_test.go) |
| Read Go requirements | [`declarations`](../../internal/diff/changes.go) | [Comparison tests](../../internal/diff/changes_test.go) |
| Match declarations across types | [`compareEntries`](../../internal/diff/changes.go) | [Type transitions](../../internal/cli/report_transition_test.go) |
| Classify version changes | [`classifyVersionChange`](../../internal/compare/report.go) | [Classification tests](../../internal/compare/version_test.go) |
| Read Dockerfile or workflow references | [dockerrefs](../../internal/dockerrefs), [workflowrefs](../../internal/workflowrefs) | [`NewChecks`](../../internal/manager/manager.go), [manager spec](../specs/internal/manager/README.md) |
| Format text | [`Report.Text`](../../internal/report/text.go) | [Report tests](../../internal/report/report_test.go) |
| Write `vee diff --json` output | [`Report.JSON`](../../internal/report/report.go) | [JSON contract](../specs/staged-diff.md#json-output) |
| Validate saved reports | [`ReadJSON`](../../internal/report/read.go) | [Reader tests](../../internal/report/read_test.go), [replay](../../internal/cli/show.go) |
| Change GitHub Actions summaries or outputs | [summary.go](../../internal/adapter/github/summary.go), [runner](../../internal/adapter/github/cmd/runner/main.go) | [Review status](../../internal/actionrun/run.go), [Action usage](../usage/github-actions.md) |

## Follow a comparison

The arrows show how data flows through a successful `vee diff --staged` run with text output.
For Go dependencies, see the [CLI import diagram](architecture.md#cli-package-imports).

```mermaid
flowchart TD
    A["cli selects staged mode"] --> B["staged captures HEAD and relevant index entries"]
    B --> C["diff reads file contents through staged and matches declarations"]
    C --> D["diff.Result"]
    D --> E["compare classifies changes and builds the report"]
    E --> F["report.Report"]
    F --> G["report renders text"]
    G --> H["cli asks staged to recheck the snapshot, then writes the text"]
```

<details>
<summary>Trace the functions behind <code>vee diff --staged</code></summary>

| Step | Function | What happens? |
| --- | --- | --- |
| 1 | [`main`](../../cmd/vee/main.go) | Start vee |
| 2 | [`cli.Run`](../../internal/cli/cli.go) | Select the command |
| 3 | [`runDiff`](../../internal/cli/diff.go) | Call [`runDiffWithFormat`](../../internal/cli/diff.go) to parse options and coordinate the comparison |
| 4 | [`staged.CaptureStaged`](../../internal/staged/changes.go) | Capture the baseline and index entries |
| 5 | [`Changes.Compare`](../../internal/staged/changes.go) | Pass file lists and a [reader for file contents](../../internal/staged/git.go) to [`diff.Plan.CompareWithPreflight`](../../internal/diff/changes.go) |
| 6 | [`compare.Build`](../../internal/compare/report.go) | Classify changes and build a report from `diff.Result` |
| 7 | [`Report.Text`](../../internal/report/text.go) | Format the report |
| 8 | [`writeDiff`](../../internal/cli/diff.go) | Write only if the [snapshot check](../../internal/cli/git_test.go) passes |

</details>

**Saved reports.** [`vee show`](../../internal/cli/show.go) reads saved JSON and validates it with [`report.ReadJSON`](../../internal/report/read.go).
It uses [`Report.Text`](../../internal/report/text.go) without Git, project settings or snapshot revalidation.

## Understand package boundaries

| Package | Responsibility |
| --- | --- |
| `cli` | Parse arguments, coordinate commands and set the exit status |
| `staged` | Read Git snapshots and recheck staged input before output |
| [`diff`](../specs/internal/diff/README.md) | Match declarations and record confirmed changes and comparison issues |
| [`compare`](../specs/internal/compare/README.md) | Classify changes and build a report from `diff.Result` |
| [`report`](../specs/internal/report/README.md) | Validate saved reports and render output without Git |

### Example — an npm version change

Suppose you stage this edit in the `dependencies` section of `package.json`.

```diff
- "example-linter": "^1.0.0"
+ "example-linter": "^2.0.0"
```

vee matches the declaration by name and section. It keeps both ranges.
It orders only [exact numeric npm versions](../specs/package-json.md).
Expect `"versionChange": "unknown"` in `vee diff --staged --json` and `?` in the text output.

| What looks wrong? | Where to look |
| --- | --- |
| vee pairs the wrong declarations | [`compareEntries` in diff](../../internal/diff/changes.go) |
| Both ranges are correct but the direction is wrong | [`classifyVersionChange` in compare](../../internal/compare/report.go) |
| JSON says `unknown` but text shows an upgrade arrow | [`versionPair` in report](../../internal/report/text.go) |

### Import rules

The [dependency tests](../../internal/dependencies_test.go) check these [package boundaries](architecture.md#package-boundaries) across direct and indirect production imports.

| Package | Must not depend on |
| --- | --- |
| `diff` | `staged`, `report` |
| `compare` | `staged` |
| `report` | Other internal package groups |

A separate test checks direct imports only.
`diff` uses `manager` to reach `dockerrefs` and `workflowrefs` and must not import either directly.
See [ADR 0015](adr/0015-go-package-layout.md) for the layout and [ADR 0026](adr/0026-manager-factory.md) for these checks.

## Preserve existing behavior

An unknown version direction alone leaves the comparison complete.
Check [output and exit status](../specs/staged-diff.md#output-and-exit-status) together.

| `vee diff` result | What you can conclude | Exit |
| --- | --- | --- |
| `"complete": true` | If the report contains no changes, vee found none in scope | 0 |
| `"complete": false` | [Confirmed changes](../../internal/compare/report_test.go) still count. Gaps may hide others. | 1 |
| Fatal parse error or failed snapshot check | No report. Read the error on stderr. | 1 |

For example, a [staged symlink at `package.json`](../../internal/cli/package_json_test.go) can leave Go changes visible.
A regular `package.json` file with invalid JSON stops the comparison.

| Area | What to check |
| --- | --- |
| [Git](../specs/git-snapshot.md) | Read local snapshots only. Leave the index and worktree untouched. |
| Staged changes | Exclude unstaged edits. Recheck the snapshot before writing. |
| Incomplete comparisons | Send [diagnostics](../specs/staged-diff.md#diagnostics) to stderr in text mode. Include them in JSON reports. |
| [Output](../specs/internal/report/README.md) | Keep ordering stable. Escape control characters in repository data. |
| [JSON](../specs/staged-diff.md#json-output) | Check the schema version, writer and reader together. |
| [Replay](../specs/show.md) | Open supported reports outside a Git repository. |

## Choose relevant tests and specifications

Match the source directory to its [package spec](../specs/internal/README.md).
For shared behavior, see the [product specs](../specs/README.md).

These example tests use in-memory inputs without calling Git.
Each command runs the whole package from the repository root.

| Change | Example test | Package command |
| --- | --- | --- |
| Declaration matching | [`TestCompareLocalDeclarations`](../../internal/diff/changes_test.go) | `go test ./internal/diff` |
| Version classification | [`TestClassifyVersionChange`](../../internal/compare/version_test.go) | `go test ./internal/compare` |
| Text and JSON output | [`TestIncompleteReportOutput`](../../internal/report/report_test.go) | `go test ./internal/report` |

- **Unit tests.** Give `diff` sample file contents and [`compare.Build`](../../internal/compare/report_test.go) a `diff.Result`. Neither needs a Git repository.
- **Git integration.** [Staged](../../internal/cli/index_test.go) and [revision](../../internal/cli/revision_diff_test.go) tests create temporary repositories.
- **Replay.** [`TestShowWithoutGit`](../../internal/cli/show_test.go) checks replay with Git unavailable.
- **Imports.** Run `go test -count=1 -v ./internal` after changing imports. This forces the dependency tests to rerun `go list`.

If the expected behavior is unclear, [start a Discussion](discussions.md).
For agreed behavior changes, follow the [TDD workflow](tdd.md) and [testing guide](testing.md).

Before opening a PR, run the [full checks](../../CONTRIBUTING.md#prepare-and-verify-a-change) and use the [PR template](../../.github/pull_request_template.md).
