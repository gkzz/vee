# CLI commands

After you [install vee](getting-started.md#install), run comparisons in your repository. Replace `main` and `feature` with your branch names.

**Choose a new filename for each report.** The shell can overwrite an existing file even if the comparison fails.

| I want to… | Run | Result |
| --- | --- | --- |
| Check local settings | `vee config validate` | [Validation result](#check-local-settings) for `.veerc.json` |
| Review staged changes | `vee diff --staged` | Changes staged with `git add` |
| Review a pull request | `vee diff main...feature` | Changes on `feature` since it diverged from `main` |
| Save a JSON report | `vee diff main...feature --json > report.json` | JSON in `report.json` |
| Show a saved report | `vee show report.json` | Text from the saved JSON |

## Check local settings

Run `vee config validate` in the directory containing `.veerc.json`. It reads the file on disk, including unstaged edits. It requires a regular file of at most 1 MiB. It does not use Git or scan dependency files.

A successful check prints `Valid .veerc.json`. On failure, see [exit codes](outputs.md#exit-codes) and [settings errors](diagnostics.md#errors-without-diagnostic-codes).

The command checks [custom manager configurations](../specs/custom-managers.md#configuration). It cannot tell you which files match. `vee diff` still uses [baseline settings](../specs/project-settings.md#input-and-selection) and rejects nonempty `customManagers` until extraction is available.

## Compare dependencies

Choose `--staged` or a range. Place any [options](#options) before or after it.

```text
vee diff --staged [options]
vee diff A...B [options]
```

In `A...B`, put the branch under review last and keep all three dots, as in `main...feature`. You need both commits and enough local history to [find where the branches diverged](comparison-rules.md#choose-what-to-compare).

For either side, use `HEAD`, a local branch, a remote-tracking branch stored locally (such as `origin/main`) or a full commit ID. Tags, short IDs and revision expressions such as `HEAD~1` are unsupported. See [revision selection](../specs/revision-diff.md).

### Options

Start with `--staged` or a branch range. Use `--json > report.json` to save the result. No settings file is required.

To repeat a branch review, use the same commit IDs, checks and directories. Changing the checks can also change the [JSON version](dependency-coverage.md) a script must handle.

| Flag | Type | Required | Default | Effect |
| --- | --- | --- | --- | --- |
| `--staged` | Switch | Unless using a range | Off | Compare staged changes. |
| `--json` | Switch | No | Text | Write a JSON report to stdout. |
| `--config` | Switch | No | Off | Apply [project settings](../specs/project-settings.md) to both sides. |
| `--config-path PATH` | File | No | None | Require settings at a repository-relative path. Omit `--config`. |
| `--github-actions` | Switch | No | Off | Compare workflow step references in text output. |
| `--dockerfile` | Switch | No | Off | Compare Dockerfile base images in text output. |
| `--mise-min-version` | Switch | No | Off | Include the minimum required mise version. |
| `--mise-task-tools` | Switch | No | Off | Compare tool requests in tasks. |
| `--mise-lock` | Switch | No | Off | Check the mise configuration and lockfile in `.config/mise/`. |
| `--mise-lock-expanded` | Switch | No | Off | Check both `.config/mise/` and the repository root. |
| `--mise-lock-dir DIR` | Directory | No | None | Also check a directory such as `apps/web` relative to the repository root. |

Choose at most one lock mode. Use `--mise-lock-dir` only with explicit `--mise-lock-expanded`. Only the directory flag can repeat. A switch takes no value. For example, `--json=true` is invalid.

The table shows defaults without project settings. Explicit flags override the corresponding [project settings](dependency-coverage.md#project-settings-examples). See [where vee reads `.veerc.json`](comparison-rules.md#choose-what-to-compare).

### Review a GitHub Actions update offline

With both commits in your local vee clone, replay [vee #285](https://github.com/gkzz/vee/pull/285) against its parent.

```sh
vee diff f4b84cc506acfb6e86c165b246b51e956e8e6e37...304758b55cb729713e30c46d3e498f47740c4c98 --github-actions
```

The update changed `actions/github-script` from `v8.0.0` to `v9.0.0` in the `label` job. The command exits with status 0. The check reads workflow steps, so `.github/workflows/actions.lock` adds no row.

```text
Enabled checks: gomod.requirements, npm.dependencies, mise.tools, github-actions.step

.github/workflows/label-pr.yml
  ? job "label" action "actions/github-script"  v8.0.0 → v9.0.0 (version ordering unknown)

1 changed requirement
```

The comparison reads local Git snapshots. It does not run the workflow or contact GitHub.

<a name="replay-a-report"></a>

## Show a saved report

```text
vee show <path|->
```

Pass one file path (`vee show report.json`) or `-` for standard input (`vee show - < report.json`). vee validates the [saved report](../specs/show.md) and shows the results offline without a checkout.

To try both commands in Bash without overwriting an existing report, run this in a repository with a commit.

```bash
(
  report=$(mktemp) || exit 1
  trap 'rm -f "$report"' EXIT
  vee diff HEAD...HEAD --json >"$report" && vee show "$report"
)
```

In scripts, [save the exit code](troubleshooting.md#reproduce-a-comparison-locally) of `vee diff`. `vee show` cannot recover it or any settings missing from the report.

## Help

Run `vee --help`, `vee config --help`, `vee config validate --help`, `vee diff --help` or `vee show --help` without Git access. You can use `-h` instead of `--help`. Do not add other arguments.

See [command outputs](outputs.md) for text markers, JSON examples and exit codes.
