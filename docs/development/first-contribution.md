# Your first contribution to vee

Pick a task below. Open the source file and [choose a test](#choose-relevant-tests-and-specifications).
See the [development guide](README.md) for setup and checks.

## Find where to make your change

| Task | Start here | Also check |
| --- | --- | --- |
| `vee diff` flags and defaults | [Arguments](../../internal/cli/diff.go) | [Help tests](../../internal/cli/usage_test.go), [settings precedence](../specs/project-settings.md#precedence-and-examples) |
| Git snapshot selection | [Staged changes](../../internal/staged/changes.go), [revisions](../../internal/staged/revisions.go) | [Snapshot rules](../specs/git-snapshot.md) |
| Read npm declarations | [package_json.go](../../internal/diff/package_json.go) | [Tests](../../internal/diff/package_json_test.go), [supported fields](../specs/package-json.md) |
| Match a moved `go.mod` | [manifests.go](../../internal/diff/manifests.go) | [Manifest tests](../../internal/diff/manifests_test.go) |
| Handle a moved `package.json` | [Path comparison](../../internal/diff/changes.go) | [`TestPackageJSONPathMove`](../../internal/diff/package_json_test.go) |
| Read Go requirements | [`declarations`](../../internal/diff/changes.go) | [Tests](../../internal/diff/changes_test.go) |
| Match declarations across types | [`compareEntries`](../../internal/diff/changes.go) | [Matching tests](../../internal/diff/changes_test.go) |
| Classify version changes | [Report builder](../../internal/compare/report.go) | [Classification tests](../../internal/compare/version_test.go) |
| Dockerfile or workflow references | [dockerrefs](../../internal/dockerrefs), [workflowrefs](../../internal/workflowrefs) | [Check setup](../specs/internal/manager/README.md) |
| Format text | [text.go](../../internal/report/text.go) | [Report tests](../../internal/report/report_test.go) |
| Write JSON | [Report types](../../internal/report/report.go) | [JSON contract](../specs/staged-diff.md#json-output) |
| Validate saved reports | [Reader](../../internal/report/read.go) | [Tests](../../internal/report/read_test.go), [replay](../../internal/cli/show.go) |
| GitHub Actions summaries and outputs | [GitHub adapter](../../internal/adapter/github) | [Review runner](../../internal/actionrun), [Action usage](../usage/github-actions.md) |

## Follow a comparison

The arrows show data flow for `vee diff --staged`.
For imports, see the [CLI import diagram](architecture.md#cli-package-imports).

```mermaid
flowchart TD
    A["cli selects staged mode"] --> B["staged captures HEAD and relevant index entries"]
    B --> C["diff matches declarations"]
    C --> D["diff.Result"]
    D --> E["compare classifies changes"]
    E --> F["report.Report"]
    F --> G["report renders text"]
    G --> H["cli revalidates the snapshot before writing"]
```

| Step | Function | What happens? |
| --- | --- | --- |
| 1 | [`main`](../../cmd/vee/main.go) | Start vee |
| 2 | [`cli.Run`](../../internal/cli/cli.go) | Select the command |
| 3 | [`runDiff`](../../internal/cli/diff.go) | Call `runDiffWithFormat` to parse options |
| 4 | [`staged.CaptureStaged`](../../internal/staged/changes.go) | Read HEAD and the index |
| 5 | [`Changes.Compare`](../../internal/staged/changes.go) | Pass file lists and a reader to [`diff.Plan.CompareWithPreflight`](../../internal/diff/changes.go) |
| 6 | [`compare.Build`](../../internal/compare/report.go) | Build a report from `diff.Result` |
| 7 | [`Report.Text`](../../internal/report/text.go) | Format the report |
| 8 | [`writeDiff`](../../internal/cli/diff.go) | Write only if the [snapshot check](../../internal/cli/git_test.go) passes |

**Saved reports.** [`vee show`](../../internal/cli/show.go) starts at `runShow`.
[`report.ReadJSON`](../../internal/report/read.go) validates the report.
Replay skips to step 7 without Git or project settings.

## Understand package boundaries

| Package | Question | Job |
| --- | --- | --- |
| `cli` | What did the user request? | Parse arguments and control output |
| `staged` | Which files should vee read? | Capture Git snapshots and recheck staged input |
| [`diff`](../specs/internal/diff/README.md) | What changed? | Match declarations and keep both values |
| [`compare`](../specs/internal/compare/README.md) | Which way did the version change? | Classify changes and build reports |
| [`report`](../specs/internal/report/README.md) | What should users see? | Validate and render reports |

### Example — an npm version change

Consider this example in `package.json`.

```diff
- "example-linter": "^1.0.0"
+ "example-linter": "^2.0.0"
```

Both values are ranges. vee orders only [exact numeric npm versions](../specs/package-json.md).
Compare `vee diff --staged --json` with the text output.

| What looks wrong? | Check |
| --- | --- |
| The edit pairs the wrong declarations | [`diff.compareEntries`](../../internal/diff/changes.go) |
| Both ranges are correct, but `versionChange` differs from `unknown` | [`compare.classifyVersionChange`](../../internal/compare/report.go) |
| JSON says `unknown`, but text shows ↑ instead of `?` | [`report.versionPair`](../../internal/report/text.go) |

### Import rules

These [package boundaries](architecture.md#package-boundaries) cover direct and indirect imports.

| Package | Must not depend on |
| --- | --- |
| `diff` | `staged`, `report` |
| `compare` | `staged` |
| `report` | Other internal package groups |

See [ADR 0015](adr/0015-go-package-layout.md) for the layout.
[ADR 0026](adr/0026-manager-factory.md) explains why `diff` uses `manager` for workflow and Dockerfile checks.

## Preserve existing behavior

| Signal | Meaning |
| --- | --- |
| `"versionChange": "unknown"` | vee found a change but cannot order the versions |
| `"complete": false` | vee could not compare everything in scope |

An unknown direction alone leaves the comparison complete.
If one file fails to parse, [keep confirmed changes](../../internal/compare/report_test.go) from other files.
If the comparison is incomplete, an empty list does not prove that nothing changed.

| Area | What to check |
| --- | --- |
| [Git](../specs/git-snapshot.md) | Read locally. Never fetch or change the index or worktree. |
| Staged changes | Exclude unstaged edits. |
| Incomplete comparisons | Explain gaps in [diagnostics](../specs/staged-diff.md#diagnostics). Check the [exit status](../specs/staged-diff.md#output-and-exit-status). |
| [Output](../specs/internal/report/README.md) | Keep ordering stable. Escape control characters. |
| [JSON](../specs/staged-diff.md#json-output) | Check the schema version, writer and reader together. |
| [Replay](../specs/show.md) | Open supported reports outside a Git repository. |

## Choose relevant tests and specifications

Match the source directory to its [package spec](../specs/internal/README.md).
For shared behavior, see the [product specs](../specs/README.md).

Start with one package. Run its tests from the repository root.

| Change | Example test | Run without Git |
| --- | --- | --- |
| Declaration matching | [`TestCompareLocalDeclarations`](../../internal/diff/changes_test.go) | `go test ./internal/diff` |
| Version classification | [`TestClassifyVersionChange`](../../internal/compare/version_test.go) | `go test ./internal/compare` |
| Text and JSON output | [`TestIncompleteReportOutput`](../../internal/report/report_test.go) | `go test ./internal/report` |

- **Git integration.** [Staged](../../internal/cli/index_test.go) and [revision](../../internal/cli/revision_diff_test.go) tests create temporary repositories.
- **Replay.** [`TestShowWithoutGit`](../../internal/cli/show_test.go) runs without Git.
- **Imports.** Run `go test -count=1 -v ./internal` after changing imports. This forces the [dependency tests](../../internal/dependencies_test.go) to rerun `go list`.

If the expected behavior is unclear, [start a Discussion](discussions.md).
For agreed behavior changes, follow the [TDD workflow](tdd.md) and [testing guide](testing.md).

Before opening a PR, run the [full checks](../../CONTRIBUTING.md#prepare-and-verify-a-change) and use the [PR template](../../.github/pull_request_template.md).
