# GitHub Actions

Use the `vee-diff` composite action to compare the checked-out repository and replay its saved report. The action runs on Linux. Its source, inputs and outputs are defined in [action.yml](../.github/actions/vee-diff/action.yml).

## Minimal workflow

Pin both actions to reviewed commits. The workflow needs only `contents: read`. The action compares the pull request head with the merge base of the two branches.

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

Checkout supplies local Git objects. Fetch both commits and enough history to find a unique merge base. The example fetches full history and disables credential persistence. The action neither checks out nor fetches commits.

## Comparison range

On `pull_request`, omit both SHA inputs to use the event commits. To override them or run on another event, supply both. For example, on a push to an existing branch with both commits available locally, use this step.

```yaml
      - uses: gkzz/vee/.github/actions/vee-diff@adcd3fe92ffe9b9a121b9e4d2c364086459f1e86
        with:
          base-sha: ${{ github.event.before }}
          head-sha: ${{ github.sha }}
```

See [revision comparison](specs/revision-diff.md) for the three-dot range rules.

## Choosing the vee executable

Omit `vee-path` to build vee from the action source. An external action uses its pinned revision. A local action uses the checkout containing the action. Never load a local action from an untrusted PR checkout, even with a trusted binary.

Put a compatible Go toolchain on `PATH` (Go 1.26 or later for the example). The build disables automatic toolchain selection, ignores Go workspaces and overrides `GOFLAGS`. It uses configured proxies and caches. A cold cache can require module downloads.

To skip the build, set `vee-path` to the absolute path of a trusted executable. This uses Bash unless you also supply a compatible [Go runner](../internal/adapter/github/cmd/runner) through `VEE_ACTION_RUNNER`. Review all executables and match their versions to the action. vee reads configuration as data and never runs mise tasks.

## Selecting mise checks

The action uses explicit inputs and does not load `.veerc.json`. Choose [checks](dependency-coverage.md) under `with`. All are off by default. This example adds task tools and two directories to expanded lock checks.

```yaml
        with:
          mise-task-tools: 'true'
          mise-lock-expanded: 'true'
          mise-lock-dirs: |
            apps/web
            apps/api
```

Use `mise-min-version: 'true'` for `min_version`. For the fixed pair alone, replace expanded mode with `mise-lock: 'true'` and remove the directory list. Expanded mode accepts one directory per line, preserves spaces and rejects blank lines. Omit the list to check only the fixed and root pairs. Use a CLI that supports [JSON v5](specs/mise-task-tools.md#json-v5) for task comparison and replay.

## Results and job summaries

The step log includes the Git range and file statistics, comparison options, command statuses, diagnostics and text replay. The action saves JSON temporarily for replay. It exposes only two outputs.

| Output | Meaning |
| --- | --- |
| `diff-status` | The raw exit code from `vee diff`, or `skipped` when validation or setup prevented it from starting. |
| `show-status` | The raw exit code from `vee show`, or `skipped` when replay did not start. |

The action fails if either command fails. An incomplete comparison can display confirmed changes and still exit 1. Do not infer report validity or completeness from the two exit codes alone. A missing report cannot be interpreted as an empty comparison.

Both workflow examples pin `adcd3fe`. At that revision, enable the job summary to see the scope and troubleshooting hint for an empty comparison. The log includes the command flags and replay without that extra guidance.

With a revision that includes [#303](https://github.com/gkzz/vee/pull/303), the Go runner also prints this guidance in the log even when summaries are off. For incomplete comparisons, check the diagnostics alongside any confirmed updates. The log keeps the full replay even when the summary truncates it.

Job summaries are off by default. With a source build or the Go runner, set `job-summary: 'true'` under `with`. The formatter shows a literal preview of the replay, explains the scope of empty results and points to logs for diagnostics or truncated output.

With a prebuilt CLI alone, supply the absolute path of a trusted [writer](../internal/adapter/github/cmd/summary) in `VEE_GITHUB_SUMMARY` to enable summaries. This variable opts in even without `job-summary` and takes precedence over the built-in formatter. An invalid path never falls back to another writer.

For Bash log guidance, use an action and writer that both include #303. The writer supplies plain text through a temporary file named by `VEE_REVIEW_LOG`. Without a compatible writer and a summary destination, use the command flags, replay and diagnostics to check the comparison scope.

The summary can contain dependency names, versions and repository paths from the report. GitHub job summaries are visible to people who can view the workflow run. Consider the repository's access policy before enabling them. The writer treats replay as literal text, but that does not restrict who can read the summary.

## Failures and skipped commands

For a diagnostic index, status combinations and local reproduction steps, see [Troubleshoot vee-diff](troubleshooting.md#vee-diff) and [known diagnostic codes](troubleshooting.md#known-diagnostic-codes).

If the action rejects the inputs or setup fails before comparison, both outputs are `skipped`. For example, the action rejects requests that enable both fixed and expanded lock modes.

The CLI validates directory paths. With `mise-lock-expanded: 'true'`, an absolute path such as `/tmp/app` in `mise-lock-dirs` produces `diff-status: 2` and `show-status: skipped`. The action fails because `vee diff` rejected the path and wrote no report.

A complete comparison with zero changes still produces a report. The action also replays incomplete reports and preserves confirmed changes.

The Go runner uses `skipped` when the operating system cannot start vee. The Bash path preserves shell launch codes such as 126 and 127. A running CLI can return those same codes, so callers should treat outputs as statuses rather than proof of whether process creation succeeded.

When summaries are enabled, some setup failures append a fixed notice. A writer failure prints `Summary unavailable.` without changing the diff or show status. Detailed orchestration guarantees and failure propagation are in the [action execution contract](specs/internal/actionrun/README.md) and [GitHub adapter contract](specs/internal/adapter/github/README.md).

See [Composite Action verification](testing.md#composite-action-verification) for local and hosted checks.
