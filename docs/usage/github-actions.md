# GitHub Actions

For the status of custom manager reports across CLI releases and Action revisions, see the [custom report compatibility table](custom-report-compatibility.md).

Use [vee-diff](../../.github/actions/vee-diff/action.yml) to review dependency changes in the pull request job log.

## Review dependency changes in a pull request

Save this workflow as `.github/workflows/vee.yml`. Pin both actions to reviewed commits. The runner needs Go 1.26 or later on `PATH` to build vee. The action compares the pull request head with the merge base of the two branches.

```yaml
name: Dependency review

on:
  pull_request:

permissions:
  contents: read

jobs:
  vee:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: gkzz/vee/.github/actions/vee-diff@adcd3fe92ffe9b9a121b9e4d2c364086459f1e86
```

Checkout needs only `contents: read`. `fetch-depth: 0` fetches full history. `persist-credentials: false` disables credential persistence. vee uses the base and head commits from the pull request event to [compare changes since the branches diverged](comparison-rules.md#choose-what-to-compare). It does not fetch missing history.

If the log says `Comparison incomplete`, review the reported changes and check the paths listed in the log. If no report appears, check the [command statuses](#interpret-command-statuses) and logs. If both commands were skipped, check the setup logs.

For optional checks, see [mise inputs](#selecting-mise-checks). See [all inputs and defaults](#usage) to customize the step.

To use project settings, set `config-path` to a repository-relative file. The Action passes it to `vee diff` as one literal argument. Omit it to skip settings lookup. A check input set to `'false'` leaves project settings unchanged.

```yaml
with:
  config-path: .veerc.json
```

The file path selects settings and does not limit the review to that directory. The CLI reads the file from the comparison baseline. Workflow and Dockerfile checks require JSON v6 support. Before the public JSON v6 cutover, requests for those checks fail explicitly.

## Scenarios

- [Compare two commits](#comparison-range)
- [Use a prebuilt vee executable](#choosing-the-vee-executable)
- [Check mise task tools and lockfiles in a monorepo](#selecting-mise-checks)

### Comparison range

On `pull_request`, omit both SHA inputs to use the event commits. To override them or run on another event, supply both. For example, on a push to an existing branch with both commits available locally, use this step.

```yaml
- uses: gkzz/vee/.github/actions/vee-diff@adcd3fe92ffe9b9a121b9e4d2c364086459f1e86
  with:
    base-sha: ${{ github.event.before }}
    head-sha: ${{ github.sha }}
```

See [revision comparison](../specs/revision-diff.md) for the three-dot range rules.

### Choosing the vee executable

Omit `vee-path` to build vee from the action source. An external action uses its pinned revision. A local action uses the checkout containing the action. Never load a local action from an untrusted PR checkout, even with a trusted binary.

Put a compatible Go toolchain on `PATH` (Go 1.26 or later for the example). The build disables automatic toolchain selection, ignores Go workspaces and overrides `GOFLAGS`. It uses configured proxies and caches. A cold cache can require module downloads.

To skip the build, set `vee-path` to the absolute path of a trusted executable. This uses Bash unless you also supply a compatible [Go runner](../../internal/adapter/github/cmd/runner) through `VEE_ACTION_RUNNER`. Review all executables and match their versions to the action. vee reads configuration as data and never runs mise tasks.

### Selecting mise checks

This example compares task tools and adds two directories to the expanded lockfile checks.

```yaml
- uses: gkzz/vee/.github/actions/vee-diff@adcd3fe92ffe9b9a121b9e4d2c364086459f1e86
  with:
    mise-task-tools: 'true'
    mise-lock-expanded: 'true'
    mise-lock-dirs: |
      apps/web
      apps/api
```

Use `mise-min-version: 'true'` for `min_version`. For the fixed pair alone, replace expanded mode with `mise-lock: 'true'` and remove the directory list. Expanded mode accepts one directory per line, preserves spaces and rejects blank lines. Omit the list to check only the fixed and root pairs. Use a CLI that supports [JSON v5](../specs/mise-task-tools.md#json-v5) for task comparison and replay.

## Usage

Add this step after checkout on a Linux runner. The example shows all inputs with their default values. For a pull request, you can omit the entire `with` block. See the [complete workflow](#review-dependency-changes-in-a-pull-request).

```yaml
- uses: gkzz/vee/.github/actions/vee-diff@adcd3fe92ffe9b9a121b9e4d2c364086459f1e86
  with:
    # Full base commit SHA. Set both SHAs or omit both.
    # Defaults to the pull request's base SHA.
    base-sha: ''

    # Full head commit SHA. Defaults to the pull request's head SHA.
    head-sha: ''

    # Optional project settings file, relative to the repository root.
    # Omit to skip settings lookup.
    config-path: ''

    # Absolute path to a trusted vee executable.
    # By default, the action builds vee from its source.
    vee-path: ''

    # Compare the minimum required mise version.
    mise-min-version: 'false'

    # Compare tool versions declared in mise tasks.
    mise-task-tools: 'false'

    # Compare the configuration and lockfile in .config/mise/.
    # Mutually exclusive with mise-lock-expanded.
    mise-lock: 'false'

    # Compare mise configuration and lockfile pairs in .config/mise/
    # and the repository root. Mutually exclusive with mise-lock.
    mise-lock-expanded: 'false'

    # Add repository-relative directories, one per line.
    # Requires mise-lock-expanded to be enabled.
    mise-lock-dirs: ''

    # Preview the report in the job summary.
    # With vee-path alone, supply a writer through VEE_GITHUB_SUMMARY.
    job-summary: 'false'
```

Use `config-path` to share [checks](dependency-coverage.md) with the CLI. The selected file must exist at the merge base.

## Recommended permissions

Checkout needs read access to the repository contents.

```yaml
permissions:
  contents: read
```

## Outputs

Give the step an `id` such as `review`. Read `steps.review.outputs.diff-status` and `steps.review.outputs.show-status` in a later step that runs even on failure. The Action keeps the JSON report temporarily. It does not upload a report artifact.

When output recording succeeds, the Action writes these lines to `$GITHUB_OUTPUT`.

```text
diff-status=<status>
show-status=<status>
```

These values describe the two commands. A skipped job or step may leave both outputs unset. A blank or missing value gives no command status. The literal `skipped` is an Action value, never a CLI exit code.

## Interpret command statuses

Use the [CLI exit codes](outputs.md#exit-codes) for each command.

| diff-status | show-status | Interpretation | Next action |
| --- | --- | --- | --- |
| `0` | `0` | Complete results for enabled checks. | Review changes and gaps in scope. |
| `1` | `1` | A valid incomplete replay can contain confirmed rows. Replay itself may also have failed. | Look for `Comparison incomplete` and diagnostics. Rule out [replay errors](troubleshooting.md#report-replay-failures). |
| `1` | `skipped` | No replay. The comparison may have failed before writing JSON. | Start with stderr and report availability. |
| `0` | `1` | The comparison succeeded but replay failed. | Check reader compatibility and output errors. |
| `2` | `skipped` | No usable result from invalid arguments. | Check the [flags and paths](commands.md#options). |
| `skipped` | `skipped` | No command results. | Inspect [setup and launch](troubleshooting.md#github-actions-failures). |
| `0` | `skipped` | Comparison reported success, but replay never started. | Check for an empty file or an executable launch problem. |

## Execution and failure behavior

A command failure fails the Action. A step with `continue-on-error` can have a successful conclusion despite a failed outcome. Check both outputs. Another step can fail the job or workflow independently.

Read any other numeric pair as the independent outcomes of the two commands. Do not infer whether a report is valid from exit codes alone. Check JSON `complete` and `diagnostics` when a report exists.

The Go runner maps a failure to start a child process to `skipped`. It reports signal termination as 128 plus the signal number. In the Bash fallback, shell launch codes 126 and 127 can appear as numeric statuses. A running program can also return those codes, so read the surrounding log. If the Action cannot write outputs, inspect the setup log directly.

## Results and job summaries

The examples pin `adcd3fe`. At that revision, enable the job summary to see the scope and troubleshooting hint for an empty comparison. The log includes the command flags and replay without that extra guidance.

With a revision that includes [#303](https://github.com/gkzz/vee/pull/303), the Go runner also prints this guidance in the log even when summaries are off. For incomplete comparisons, check the diagnostics alongside any confirmed updates. The log keeps the full replay even when the summary truncates it.

Job summaries are off by default. With a source build or the Go runner, set `job-summary: 'true'` under `with`. The formatter shows a literal preview of the replay, explains the scope of empty results and points to logs for diagnostics or truncated output.

With a prebuilt CLI alone, supply the absolute path of a trusted [writer](../../internal/adapter/github/cmd/summary) in `VEE_GITHUB_SUMMARY` to enable summaries. This variable opts in even without `job-summary` and takes precedence over the built-in formatter. An invalid path never falls back to another writer.

For Bash log guidance, use an action and writer that both include #303. The writer supplies plain text through a temporary file named by `VEE_REVIEW_LOG`. Without a compatible writer and a summary destination, use the command flags, replay and diagnostics to check the comparison scope.

The summary can contain dependency names, versions and repository paths from the report. GitHub job summaries are visible to people who can view the workflow run. Consider the repository's access policy before enabling them. The writer treats replay as literal text, but that does not restrict who can read the summary.

### Log and summary messages

The Action log includes the Git range, changed-file statistics, comparison command and status, and the replay text. The Go runner prints these lines when both commands run. Angle brackets mark variable values.

```text
vee diff <options> --json exited with <status>
...
vee show exited with <status>
```

The Bash fallback also prints `Git changes for <base>...<head>`. If the JSON file is empty, it writes `No JSON report to display.` to stderr and skips replay. Both paths keep the comparison and replay statuses separate.

The Go runner and Bash fallback bracket untrusted command output with a random Actions command guard. The markers have this exact form:

```text
::stop-commands::<random-token>
::<random-token>::
```

The token changes on each run. These lines disable and then resume interpretation of workflow commands while report text is printed. These markers are normal.

The built-in job summary starts with this heading.

```text
### Dependency review · vee-diff
```

Look for these notices in the summary source. GitHub renders the Markdown formatting.

| Exact text | Meaning |
| --- | --- |
| `No report to display. Check the vee-diff log for errors.` | No preview bytes were available. Check the Action log for setup or comparison errors. |
| `**Unverified replay.** The saved report is missing or invalid. Check the vee-diff log for diagnostics.` | The report could not be validated for summary context. |
| `**Comparison or replay needs attention.** Check the vee-diff log for diagnostics.` | The command failed or the report is incomplete. Inspect the log for details. |
| `**Comparison incomplete. No changes confirmed.** Check the vee-diff log for diagnostics before drawing conclusions.` | No change was confirmed and coverage is incomplete. |
| `**No changes detected in the enabled checks.**` | The complete report has no top-level changes or grouped lock updates. Check the stated scope before concluding an update is missing. |
| `Preview only. See the vee-diff log for the full report.` | The summary preview reached its size limit. |
| `Comparison skipped. Check the vee-diff setup log.` | Setup prevented both commands from starting. |

`Summary unavailable.` is written to stderr if the summary writer or destination fails. Summary failure does not change `diff-status` or `show-status`. A summary is supplementary context. Use the Action log and command outputs to investigate.

## Failures and skipped commands

Start with [troubleshooting](troubleshooting.md#github-actions-failures) and the [diagnostic index](diagnostics.md). A failure before comparison differs from a command that rejects an argument.

- Enabling both fixed and expanded lock modes fails Action validation. Both outputs are `skipped`.
- With `mise-lock-expanded: 'true'`, an absolute path such as `/tmp/app` in `mise-lock-dirs` reaches the CLI. It returns `diff-status: 2` and replay is `skipped`.

See [missing summaries](troubleshooting.md#missing-job-summaries), [Action execution](../specs/internal/actionrun/README.md) and [GitHub adapter guarantees](../specs/internal/adapter/github/README.md). For local and hosted checks, see [Composite Action verification](../development/testing.md#composite-action-verification).
