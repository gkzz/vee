# CLI conventions

Status — **Approved** in [Discussion #129](https://github.com/gkzz/vee/discussions/129).

These rules apply to the root and each command level. [Discussion #128](https://github.com/gkzz/vee/discussions/128) leaves parser selection to each command.

## Arguments and help

- Only `diff` accepts `--config` or `--config-path PATH` to read [project settings](project-settings.md). Reject duplicates and combinations of the two options.
- Allow options before and after positional arguments. In a repository with a commit, `vee diff HEAD...HEAD --json` and `vee diff --json HEAD...HEAD` must produce the same JSON report.
- The [approved directory selection](mise-lock.md#explicit-directories) allows repeated `--mise-lock-dir` arguments with `--mise-lock-expanded`. Each occurrence takes one directory.
- Reject repeated options unless the command documents support for repetition. Boolean options take no explicit value. Accept `--json` and reject `-json`, `--json=true`, `--json=false` and duplicate `--json` flags.
- Accept `-h` or `--help` as the only argument at the requested level. Root help lists available commands. Each command, including a nested command, provides its own help.
- Treat `vee --help extra`, `vee diff --help extra` and `vee diff --unknown --help` as usage errors. Handle help and invalid arguments before accessing Git.

## Output and exit status

Check both streams and the exit code for each invocation.

`vee diff --dry-run` lists candidate paths and checks for the same Git snapshots, settings and overrides as normal comparison. It stops before parsing declarations or matching moves. It supports text output only.


If a selected mise lock directory is absent from both snapshots, print the other planned checks on stdout, identify the missing directory on stderr and exit 1. Suppress `No checks planned` in this case. Limit the combined plan and missing directory messages to 8 MiB. On overflow, discard the plan and exit 1 with an error on stderr. Revalidate staged snapshots before publishing a plan.

`vee config show` requires the same local file as `vee config validate`. It lists enabled checks, extra lockfile directories and custom manager names and types without running Git or printing patterns.

[`vee config preview`](project-settings.md#check-a-proposed-settings-file) lists built-in checks and previews custom manager matches in tracked working tree files using local settings. Advisory overlaps and file-level gaps appear on stdout and do not change its successful exit status.

| Case | stdout | stderr | Exit |
| --- | --- | --- | --- |
| Success | Result | Empty | 0 |
| Help | Help once | Empty | 0 |
| Incomplete comparison | Report with confirmed changes | Text diagnostics or empty for JSON | 1 |
| Execution failure before output | Empty | Error | 1 |
| Invalid arguments | Empty | Explanation and usage once | 2 |

An output write failure returns 1, even when printing help or usage. Partial output may remain. See the [shared report contract](staged-diff.md#output-and-exit-status) for incomplete reports, JSON diagnostics and closed pipes.
