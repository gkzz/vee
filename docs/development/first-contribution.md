# Your first contribution to vee

Pick the task closest to your change below. You can start with one file and
[a nearby test](#choose-relevant-tests-and-specifications) before exploring the rest of vee.
See the [development guide](README.md) for local setup and checks.

## Find where to make your change

| I want to change… | Start here | Also check |
| --- | --- | --- |
| A `vee diff` flag or its default | [Diff arguments](../../internal/cli/diff.go) | [Help tests](../../internal/cli/usage_test.go) and [settings precedence](../specs/project-settings.md#precedence-and-examples) |
| Which Git snapshots vee reads | [Staged changes](../../internal/staged/changes.go) or [revisions](../../internal/staged/revisions.go) | [Snapshot rules](../specs/git-snapshot.md) |
| How vee reads npm declarations | [package_json.go](../../internal/diff/package_json.go) and [tests](../../internal/diff/package_json_test.go) | [Supported fields](../specs/package-json.md) |
| How vee pairs a moved `go.mod` | [manifests.go](../../internal/diff/manifests.go) | [Manifest tests](../../internal/diff/manifests_test.go) |
| How vee handles a moved `package.json` | [Path comparison](../../internal/diff/changes.go) | [`TestPackageJSONPathMove`](../../internal/diff/package_json_test.go) |
| How vee reads Go requirements or matches declarations across types | [`declarations` or `compareEntries`](../../internal/diff/changes.go) | [Matching tests](../../internal/diff/changes_test.go) |
| The direction of a version change | [Report builder](../../internal/compare/report.go) | [Classification tests](../../internal/compare/version_test.go) |
| Dockerfile or workflow references | [dockerrefs](../../internal/dockerrefs) or [workflowrefs](../../internal/workflowrefs) | [How manager builds checks](../specs/internal/manager/README.md) |
| Text formatting | [text.go](../../internal/report/text.go) | [Report tests](../../internal/report/report_test.go) |
| JSON output or saved report validation | [Report types](../../internal/report/report.go) and [reader](../../internal/report/read.go) with [tests](../../internal/report/read_test.go) | [JSON contract](../specs/staged-diff.md#json-output) and [replay](../../internal/cli/show.go) |
| GitHub Actions summaries or outputs | [GitHub adapter](../../internal/adapter/github) | [Review runner](../../internal/actionrun) and [Action usage](../usage/github-actions.md) |

## Follow a comparison

The arrows trace data through `vee diff --staged`.
To see which packages import each other, use the [CLI import diagram](architecture.md#cli-package-imports).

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

1. Start at [main](../../cmd/vee/main.go). [`cli.Run`](../../internal/cli/cli.go) selects the subcommand. For `diff`, follow [`runDiff` and `runDiffWithFormat`](../../internal/cli/diff.go).
2. In [changes.go](../../internal/staged/changes.go), follow `CaptureStaged` and then `Changes.Compare`. Look for the call to [`diff.Plan.CompareWithPreflight`](../../internal/diff/changes.go) that passes the inventories and a reader for file contents.
3. Follow [`compare.Build`](../../internal/compare/report.go) to see how [confirmed changes survive diagnostics](../../internal/compare/report_test.go).
4. Read [`Report.Text`](../../internal/report/text.go), then return to [`writeDiff`](../../internal/cli/diff.go). If snapshot verification fails, the CLI withholds the report. [`TestAlternateIndexRevalidationScope`](../../internal/cli/git_test.go) shows which index changes matter.

For [`vee show`](../../internal/cli/show.go), start at `runShow`.
[`report.ReadJSON`](../../internal/report/read.go) validates a saved report.
Replay joins the diagram at `report.Report` and renders text without Git,
project settings or snapshot revalidation.

## Understand package boundaries

Consider this illustrative edit to a dependency in `package.json`.

```diff
- "example-linter": "^1.0.0"
+ "example-linter": "^2.0.0"
```

- [diff](../specs/internal/diff/README.md) matches the declaration and keeps both values.
- [compare](../specs/internal/compare/README.md) assigns `unknown`. The [npm rules](../specs/package-json.md) order exact numeric versions. Both values here are ranges.
- [report](../specs/internal/report/README.md) displays the confirmed edit. An unknown direction alone leaves the comparison complete.

For this example, inspect the same staged edit with `vee diff --staged --json`.

| What looks wrong? | Where to look |
| --- | --- |
| The report pairs the wrong declarations | [`compareEntries` in diff](../../internal/diff/changes.go) |
| The values match the edit, but `versionChange` differs from `unknown` | [`classifyVersionChange` in compare](../../internal/compare/report.go) |
| `versionChange` is `unknown`, but the text shows an upgrade arrow instead of `?` | [`versionPair` in report](../../internal/report/text.go) |

Before adding an import, check the [package boundaries](architecture.md#package-boundaries)
and [dependency tests](../../internal/dependencies_test.go).
Both direct and indirect imports count.

- `staged` reads Git snapshots and revalidates the staged snapshot before output.
- `diff` cannot depend on `staged` or `report`. You can pass sample file contents directly to the matching code.
- `compare` cannot depend on `staged`. It builds a report from `diff.Result`, so you can test classification without creating a Git repository.
- `report` validates saved reports and renders output without Git.

See [ADR 0015](adr/0015-go-package-layout.md) for the layout and
[ADR 0026](adr/0026-manager-factory.md) for why `diff` uses `manager`
to reach workflow and Dockerfile checks.

## Preserve existing behavior

Ask two questions separately. Did vee confirm any changes?
Could it compare everything in scope?

| Confirmed changes | Complete | Incomplete |
| --- | --- | --- |
| None | No changes found in scope | Gaps may hide changes |
| Some | Report the changes | Report the changes and explain the gaps |

For example, if one manifest fails to parse while another has a confirmed edit,
silently skipping the failure makes the result look complete.
Check [diagnostics](../specs/staged-diff.md#diagnostics) and
[exit status](../specs/staged-diff.md#output-and-exit-status) as well as the reported rows.

- **Git changes** — Keep [snapshot reads](../specs/git-snapshot.md) local. Leave the index and worktree untouched. Check that unstaged edits stay out of staged results.
- **Output changes** — Check stable ordering and escaping of repository input against the [report contract](../specs/internal/report/README.md).
- **JSON changes** — Check the [schema version](../specs/staged-diff.md#json-output), writer and reader together. Try [saved reports](../specs/show.md) from supported versions outside a Git repository.

## Choose relevant tests and specifications

Find the [package specification](../specs/internal/README.md) that mirrors the source directory.
For behavior across packages, follow its links to the [product specifications](../specs/README.md).
Start with a nearby `_test.go` file that can reproduce the problem.
Run just the relevant package from the repository root.

| Change | Example test | Run without Git |
| --- | --- | --- |
| Declaration matching | [`TestCompareLocalDeclarations`](../../internal/diff/changes_test.go) | `go test ./internal/diff` |
| Version classification | [`TestClassifyVersionChange`](../../internal/compare/version_test.go) | `go test ./internal/compare` |
| Text and JSON output | [`TestIncompleteReportOutput`](../../internal/report/report_test.go) | `go test ./internal/report` |

For Git integration, the [staged](../../internal/cli/index_test.go) and
[revision](../../internal/cli/revision_diff_test.go) tests create temporary repositories.
[`TestShowWithoutGit`](../../internal/cli/show_test.go) checks replay with Git unavailable.

After changing imports, run `go test -count=1 -v ./internal`.
The [dependency tests](../../internal/dependencies_test.go) call `go list` to inspect other packages.
`-count=1` makes them check the current imports even when Go has a cached result.

See the [testing guide](testing.md) for broader checks.
If the expected behavior is still open, [start a Discussion](discussions.md).
For agreed behavior changes, follow the [TDD workflow](tdd.md).
Before opening a PR, run the [full checks for your change](../../CONTRIBUTING.md#prepare-and-verify-a-change)
and use the [PR template](../../.github/pull_request_template.md).
