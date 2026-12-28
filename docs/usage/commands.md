# CLI commands

[Install vee](getting-started.md#install), then run `vee --help`. The public commands are `diff` and `show`. No vee environment variable is required. Git uses the current repository and selected index for staged comparisons.

| Command | Purpose | Input | Output | Example |
| --- | --- | --- | --- | --- |
| `vee diff` | Compare declarations | Git snapshots | Text or JSON | `vee diff --staged` |
| `vee show` | Replay a saved comparison offline | One JSON file or standard input | Text | `vee show report.json` |

## Compare dependencies

```text
vee diff --staged [options]
vee diff A...B [options]
```

Choose one target. Options can precede or follow it.

- **Before committing**, use `vee diff --staged`. It compares HEAD with the index and ignores unstaged edits. With no initial commit, the baseline is empty. See [staged inputs](../specs/staged-diff.md).
- **For a pull request**, use `vee diff origin/main...HEAD` if that is your base branch. The baseline is the unique merge base. The target is HEAD. Both commits and enough history must be available locally.
- **To check the CLI**, run `vee diff HEAD...HEAD` in a repository with a commit. Expect `No dependency changes.` and exit 0. No files differ between the snapshots.

Use HEAD, branch names, remote-tracking branches or full commit IDs. Tags, short IDs and revision expressions such as `HEAD~1` are unsupported. See [revision selection](../specs/revision-diff.md).

### Options

The defaults below assume no project settings. See [dependency coverage](dependency-coverage.md) for file patterns, limitations and the resulting JSON version.

| Flag | Type | Required | Default | Effect |
| --- | --- | --- | --- | --- |
| `--staged` | Switch | Unless using a range | Off | Compare the index. |
| `--json` | Switch | No | Text | Write a JSON report to stdout. |
| `--config` | Switch | No | Off | Read [baseline settings](../specs/project-settings.md) for both snapshots. |
| `--mise-min-version` | Switch | No | Off | Include the minimum required mise version. |
| `--mise-task-tools` | Switch | No | Off | Compare tool requests in tasks. |
| `--mise-lock` | Switch | No | Off | Check the fixed config and lock pair. |
| `--mise-lock-expanded` | Switch | No | Off | Include the root pair alongside the fixed pair. |
| `--mise-lock-dir DIR` | Directory | No | None | Add a repository-relative subdirectory to expanded mode. |

Choose at most one lock mode. Use `--mise-lock-dir` only with explicit `--mise-lock-expanded`. Only the directory flag can repeat. A switch takes no value. For example, `--json=true` is invalid.

With `--config`, vee reads `.veerc.json` from HEAD or the merge base. Explicit flags override the corresponding settings. A proposed change to the file does not change that baseline. See [settings examples](dependency-coverage.md#project-settings-examples).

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

Expect `No dependency changes.` and exit 0. For a real comparison, [save the original status and inspect incomplete reports](troubleshooting.md#reproduce-a-comparison-locally). A successful replay cannot recover the original process status.

## Help and results

Use `-h` or `--help` alone at the desired level. Run `vee --help`, `vee diff --help` or `vee show --help` to print usage without Git access. Combining help with other arguments is a usage error.

See [outputs and exit codes](exit-codes.md) before automating a review. A downgrade can return 0. A valid incomplete report returns 1. Invalid arguments normally return 2.
