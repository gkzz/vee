# CLI commands

[Install vee](getting-started.md#install), then run `vee --help`. No vee environment variable is required.

| I want to… | Run | Result |
| --- | --- | --- |
| Review staged changes before committing | `vee diff --staged` | Changes staged with `git add` |
| Review a pull request from `feature` into `main` | `vee diff main...feature` | Changes since the branches diverged |
| Save the branch comparison | `vee diff main...feature --json > report.json` | JSON in `report.json` |
| Display a saved report offline | `vee show report.json` | Text from the saved JSON |

Choose a new filename when saving a report. The shell overwrites an existing file even if the comparison fails.

## Compare dependencies

Run the command in your repository. Choose one comparison mode. Replace `[options]` with any flags you need, or omit it. Place flags before or after `--staged` or the branch range.

```text
vee diff --staged [options]
vee diff A...B [options]
```

- `--staged` compares the current commit (`HEAD`) with the content staged with `git add` (the selected Git index). It ignores unstaged edits and starts from an empty state before the first commit. See [staged inputs](../specs/staged-diff.md).
- In `A...B`, put the branch you want to review last, as in `main...feature`. Replace `main` and `feature` with your own branch names and keep the three dots. Both commits and enough history to find their [unique merge base](comparison-rules.md#what-vee-compares) must be available locally.

For either revision, use `HEAD`, a local branch, a remote-tracking branch stored locally (such as `origin/main`) or a full commit ID. Tags, short IDs and revision expressions such as `HEAD~1` are unsupported. See [revision selection](../specs/revision-diff.md).

### Options

The defaults below assume no project settings. See [dependency coverage](dependency-coverage.md) for file patterns, limitations and the resulting JSON version.

| Flag | Type | Required | Default | Effect |
| --- | --- | --- | --- | --- |
| `--staged` | Switch | Unless using a range | Off | Compare staged changes. |
| `--json` | Switch | No | Text | Write a JSON report to stdout. |
| `--config` | Switch | No | Off | Read [settings from the starting commit](../specs/project-settings.md) for both snapshots. |
| `--mise-min-version` | Switch | No | Off | Include the minimum required mise version. |
| `--mise-task-tools` | Switch | No | Off | Compare tool requests in tasks. |
| `--mise-lock` | Switch | No | Off | Check the fixed config and lock pair. |
| `--mise-lock-expanded` | Switch | No | Off | Include the root pair alongside the fixed pair. |
| `--mise-lock-dir DIR` | Directory | No | None | Add a repository-relative subdirectory to expanded mode. |

Choose at most one lock mode. Use `--mise-lock-dir` only with explicit `--mise-lock-expanded`. Only the directory flag can repeat. A switch takes no value. For example, `--json=true` is invalid.

With `--config`, vee reads `.veerc.json` from `HEAD` for staged changes or from the merge base for a branch review. Before the first commit, no settings apply. Explicit flags override the corresponding settings. Edits to the file under review do not affect this comparison. See [settings examples](dependency-coverage.md#project-settings-examples).

## Replay a report

```text
vee show <path|->
```

Use `vee show report.json` for a saved file or `vee show - < report.json` for standard input. Provide exactly one argument. Replay needs no checkout, original command or settings. It validates the [saved report](../specs/show.md) before displaying the recorded changes.

To try both commands in Bash without overwriting an existing report, run this in a repository with a commit.

```bash
(
  report=$(mktemp) || exit 1
  trap 'rm -f "$report"' EXIT
  vee diff HEAD...HEAD --json >"$report" && vee show "$report"
)
```

For other ranges, [capture the original status](troubleshooting.md#reproduce-a-comparison-locally) so you can replay incomplete reports too.

## Help

Use `-h` or `--help` alone at the desired level. Run `vee --help`, `vee diff --help` or `vee show --help` to print usage without Git access. Combining help with other arguments is a usage error.

See [command outputs](outputs.md) for text markers, JSON examples and exit codes.
