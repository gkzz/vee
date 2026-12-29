# CLI commands

After you [install vee](getting-started.md#install), run comparisons in your repository. Replace `main` and `feature` with your branch names.

**Choose a new filename for each report.** The shell can overwrite an existing file even if the comparison fails.

| I want to… | Run | Result |
| --- | --- | --- |
| Review staged changes | `vee diff --staged` | Changes staged with `git add` |
| Review a pull request | `vee diff main...feature` | Changes on `feature` since it diverged from `main` |
| Save a JSON report | `vee diff main...feature --json > report.json` | JSON in `report.json` |
| Show a saved report | `vee show report.json` | Text from the saved JSON |

## Compare dependencies

Choose `--staged` or a range. Place any [options](#options) before or after it.

```text
vee diff --staged [options]
vee diff A...B [options]
```

In `A...B`, put the branch under review last and keep all three dots, as in `main...feature`. You need both commits and enough local history to [find where the branches diverged](comparison-rules.md#choose-what-to-compare).

For either side, use `HEAD`, a local branch, a remote-tracking branch stored locally (such as `origin/main`) or a full commit ID. Tags, short IDs and revision expressions such as `HEAD~1` are unsupported. See [revision selection](../specs/revision-diff.md).

### Options

The defaults below assume no project settings. See [dependency coverage](dependency-coverage.md) for file patterns, limitations and the resulting JSON version.

| Flag | Type | Required | Default | Effect |
| --- | --- | --- | --- | --- |
| `--staged` | Switch | Unless using a range | Off | Compare staged changes. |
| `--json` | Switch | No | Text | Write a JSON report to stdout. |
| `--config` | Switch | No | Off | Apply [project settings](../specs/project-settings.md) to both sides. |
| `--mise-min-version` | Switch | No | Off | Include the minimum required mise version. |
| `--mise-task-tools` | Switch | No | Off | Compare tool requests in tasks. |
| `--mise-lock` | Switch | No | Off | Check the fixed config and lock pair. |
| `--mise-lock-expanded` | Switch | No | Off | Include the root pair alongside the fixed pair. |
| `--mise-lock-dir DIR` | Directory | No | None | Add a repository-relative subdirectory to expanded mode. |

Choose at most one lock mode. Use `--mise-lock-dir` only with explicit `--mise-lock-expanded`. Only the directory flag can repeat. A switch takes no value. For example, `--json=true` is invalid.

Explicit flags override [settings](dependency-coverage.md#project-settings-examples). See [where vee reads `.veerc.json`](comparison-rules.md#choose-what-to-compare).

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

Run `vee --help`, `vee diff --help` or `vee show --help` without Git access. You can use `-h` instead of `--help`. Do not add other arguments.

See [command outputs](outputs.md) for text markers, JSON examples and exit codes.
