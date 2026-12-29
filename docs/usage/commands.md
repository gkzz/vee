# CLI commands

[Install vee](getting-started.md#install), then run `vee --help`. No vee environment variable is required.

| To do this | Run | Result |
| --- | --- | --- |
| Review changes staged with `git add` | `vee diff --staged` | Text for review before committing |
| Review commits on a branch named `feature` relative to `main` | `vee diff main...feature` | Changes since the branches diverged |
| Get a report for scripts | `vee diff --staged --json` | JSON on standard output |
| Display a saved report offline | `vee show report.json` | Text from the saved JSON |

## Compare dependencies

Run the command in your repository. Choose one comparison mode. Replace `[options]` with any flags you need, or omit it. Flags can precede or follow the comparison target.

```text
vee diff --staged [options]
vee diff A...B [options]
```

- `--staged` compares the current commit (`HEAD`) with the content staged with `git add` (the selected Git index). It ignores unstaged edits and starts from an empty state before the first commit.
- In `A...B`, vee uses `A` and `B` to find their [common starting commit](comparison-rules.md#what-vee-compares), then compares it with `B`. In `main...feature`, `main` replaces `A` and `feature` replaces `B`. Use your own branch names. Both commits and enough history to find a unique merge base must be available locally.
- To check the CLI in a repository with a commit, run `vee diff HEAD...HEAD`. Both sides refer to the same commit.

For either revision, use `HEAD`, a local branch, a remote-tracking branch stored locally (such as `origin/main`) or a full commit ID. Tags, short IDs and revision expressions such as `HEAD~1` are unsupported. See [revision selection](../specs/revision-diff.md).

### Options

The defaults below assume no project settings. See [dependency coverage](dependency-coverage.md) for file patterns, limitations and the resulting JSON version.

| Flag | Type | Required | Default | Effect |
| --- | --- | --- | --- | --- |
| `--staged` | Switch | Unless using a range | Off | Compare the index. |
| `--json` | Switch | No | Text | Write a JSON report to stdout. |
| `--config` | Switch | No | Off | Apply [settings from the starting commit](../specs/project-settings.md) for both snapshots. |
| `--mise-min-version` | Switch | No | Off | Include the minimum required mise version. |
| `--mise-task-tools` | Switch | No | Off | Compare tool requests in tasks. |
| `--mise-lock` | Switch | No | Off | Check the [fixed pair](dependency-coverage.md) in `.config/mise/`. |
| `--mise-lock-expanded` | Switch | No | Off | Also check the pair at the repository root. |
| `--mise-lock-dir DIR` | Directory | No | None | Replace `DIR` with a path from the repository root, such as `apps/web`. |

Choose at most one lock mode. Use `--mise-lock-dir` only with explicit `--mise-lock-expanded`. Only the directory flag can repeat. A switch takes no value. For example, `--json=true` is invalid.

With `--config`, vee reads `.veerc.json` from `HEAD` for staged changes or the merge base for committed changes. Before the first commit, no settings apply. Explicit flags override the corresponding settings. A proposed change to the file does not change that baseline. See [settings examples](dependency-coverage.md#project-settings-examples).

## Replay a report

Use `vee show report.json` to display a saved report. Replace `report.json` with the path to your file. In `vee show - < report.json`, the dash tells vee to read standard input.

```text
vee show <path|->
```

Give exactly one argument. Replay validates the [saved report](../specs/show.md) and displays it without a checkout, the original command or project settings.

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
