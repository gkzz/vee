# CLI commands

After you [install vee](getting-started.md#install), run comparisons in your repository. Replace `main` and `feature` with your branch names.

**Choose a new filename for each report.** The shell can overwrite an existing file even if the comparison fails.

| I want to… | Run | Result |
| --- | --- | --- |
| Check local settings | `vee config validate` | [Validation result](#check-local-settings) for `.veerc.json` |
| Show effective local settings | `vee config show` | [Enabled checks and custom managers](#show-effective-settings) |
| Preview custom managers | `vee config preview` | [Matches and possible overlaps](#preview-custom-managers) from local settings |
| Inspect the comparison plan | `vee diff --staged --dry-run` | [Paths and checks](#inspect-the-comparison-plan) |
| Review staged changes | `vee diff --staged` | Changes staged with `git add` |
| Review a pull request | `vee diff main...feature` | Changes on `feature` since it diverged from `main` |
| Save a JSON report | `vee diff main...feature --json > report.json` | JSON in `report.json` |
| Show a saved report | `vee show report.json` | Text from the saved JSON |

## Check local settings

Run `vee config validate` in the directory containing `.veerc.json`. It reads the file on disk, including unstaged edits. It requires a regular file of at most 1 MiB. It does not use Git or scan dependency files.

A successful check prints `Valid .veerc.json`. On failure, see [exit codes](outputs.md#exit-codes) and [settings errors](diagnostics.md#errors-without-diagnostic-codes).

The command checks [custom manager configurations](../specs/custom-managers.md#configuration). Set `"customType": "regex"` or omit the field to use the default. Use [`vee config preview`](#preview-custom-managers) to inspect matches in tracked working tree files. `vee diff` reads [baseline settings](../specs/project-settings.md#input-and-selection) and uses custom managers to extract versions in staged and revision comparisons with text output.

## Inspect the comparison plan

Run `vee diff --staged --dry-run` or `vee diff main...feature --dry-run` to see which files and checks vee selects. Add the same flags you use for comparison. With `--config`, vee reads settings from HEAD for staged changes or the merge base for revisions. Local edits and settings in the target snapshot cannot change the plan.

For example, if a custom manager and the Dockerfile check select the same file, the plan can include both lines.

```text
"Dockerfile": custom "runtime"
"Dockerfile": dockerfile.base-image
```

Each line pairs a path with a check. Lockfile checks list planned inputs even when a file is missing. An empty plan prints `No checks planned`. The command stops before parsing dependency declarations, matching moves or extracting versions. Run the comparison to see findings and coverage gaps. You cannot combine `--dry-run` with `--json`.

A selected mise lock directory may be missing from both snapshots. In that case, vee lists the other checks, reports `miseLockDirectoryMissing` on stderr and exits with status 1.

If the plan and these messages exceed 8 MiB, vee discards the plan, reports the limit on stderr and exits with status 1.

## Show effective settings

Run `vee config show` in the directory containing `.veerc.json` to list enabled built-in checks, selected mise lock directories and configured custom managers. It reads the local file, including unstaged edits, and applies the same defaults and validation as `vee config validate`. It requires a regular file of at most 1 MiB. It does not use Git or scan dependency files.

The command takes no arguments. Use `vee config show --help` for usage. To read a saved report, use `vee show`. Invalid or unreadable settings and output errors return 1. Invalid arguments return 2. See [exit codes](outputs.md#exit-codes).

Custom manager names are listed alphabetically with their type. The output does not include file or match patterns.

This example includes two extra lockfile directories and a custom manager.

```text
Built-in checks: gomod.requirements, npm.dependencies, mise.tools, mise.lockfile
mise.lock directory: "apps"
mise.lock directory: "services"
Custom manager: "node" (regex)
```

When there are no custom managers, the last line is `No custom managers configured`.

## Preview custom managers

Run `vee config preview` at the repository root to try local settings against tracked files, including unstaged edits. The preview lists enabled built-in checks and runs only the custom managers. It skips deleted files. If a selected path includes a symlink, preview reports incomplete coverage without reading the target. It skips files larger than 1 MiB. If preview cannot inspect a file, it reports the gap and continues with other files.

Preview exits with 0 after displaying results, even with warnings or file-level gaps. Invalid settings, repository access failures and output errors return 1. Invalid arguments return 2.

The output shows paths, manager names, version counts and unmatched rules. When two managers capture the same byte range, the preview warns about possible overlap and keeps both counts. Repeated versions at different positions do not trigger this warning by themselves.

For example, commit an empty custom manager list as the baseline:

```json
{
  "customManagers": []
}
```

Then add a proposed manager to the local `.veerc.json` while leaving it unstaged:

```json
{
  "customManagers": [
    {
      "name": "tool-version",
      "filePattern": "^tools\\.txt$",
      "matchPattern": "version: (?P<version>[0-9]+\\.[0-9]+)"
    }
  ]
}
```

With a tracked `tools.txt` containing two lines of `version: 1.2`, run `vee config preview`. The output includes the following lines.

```text
Built-in checks: gomod.requirements, npm.dependencies, mise.tools
"tool-version" "tools.txt": "1.2" × 2
```

The preview leaves the index and local settings unchanged. Running `vee diff --staged --config` still uses the empty baseline list.

## Compare custom manager results

Custom manager results require text output. When `customManagers` is nonempty, `--json` fails even if the comparison has no changes:

```text
custom managers require text output. Run without --json.
```

For a version count change, text output identifies the manager and shows each side:

```text
custom manager "mise-cli" (regex)
  before: "1" × 2
  after: "2" × 2
```

Diagnostics for a custom manager show the affected path followed by `custom manager "NAME"`. Custom manager JSON v6 report and replay support is tracked by [#366](https://github.com/gkzz/vee/issues/366).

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

Both offline examples below ignore `.veerc.json`. Adding `--config` or `--config-path PATH` can change the enabled checks and the expected output.

### Review a GitHub Actions update offline

With both commits in your local vee clone, replay [vee #285](https://github.com/gkzz/vee/pull/285) against its parent.

The `label` job in `.github/workflows/label-pr.yml` changed one step.

```diff
-      - uses: actions/github-script@v8.0.0
+      - uses: actions/github-script@v9.0.0
```

```sh
vee diff f4b84cc506acfb6e86c165b246b51e956e8e6e37...304758b55cb729713e30c46d3e498f47740c4c98 --github-actions
```

The command exits with status 0. The check reads workflow steps, so `.github/workflows/actions.lock` adds no row.

```text
Enabled checks: gomod.requirements, npm.dependencies, mise.tools, github-actions.step

.github/workflows/label-pr.yml
  ? job "label" action "actions/github-script"  v8.0.0 → v9.0.0 (version ordering unknown)

1 changed requirement
```

The comparison reads local Git snapshots. It does not run the workflow or contact GitHub.

### Review a Dockerfile and mise together

In a local [dotfiles](https://github.com/gkzz/dotfiles) clone with both commits, replay [dotfiles #166](https://github.com/gkzz/dotfiles/pull/166). The image in `.config/textlint/Dockerfile` and the Node request in `mise.toml` changed independently.

```diff
-FROM node:24.22.3-bookworm-slim@sha256:873f586f3794f52281bd039bf02c048a0be08fde619338f9941bad1eb6b34530
+FROM node:24.23.0-bookworm-slim@sha256:f3690d9da7fcdea20facb2f14f08cbd0f6e442164d8b4bae44f11e850597b48f
```

```diff
-node = "24.22.3"
+node = "24.24.0"
```

```sh
range=c581b0904c26ce214f739da469d21afd871b2170...f89e4d0ef17187c78e5792083f1e455872c6f09b
vee diff "$range" --dockerfile
```

The tag and digest belong to one base image, so they count once. The mise request adds a separate change. The command exits with status 0.

```text
Enabled checks: gomod.requirements, npm.dependencies, mise.tools, dockerfile.base-image

.config/textlint/Dockerfile
  ? image "node"  node:24.22.3-bookworm-slim@sha256:873f586f3794f52281bd039bf02c048a0be08fde619338f9941bad1eb6b34530 → node:24.23.0-bookworm-slim@sha256:f3690d9da7fcdea20facb2f14f08cbd0f6e442164d8b4bae44f11e850597b48f (version ordering unknown)

mise.toml
  ↑ tools:node  24.22.3 → 24.24.0

2 changed requirements
```

To check the root lockfile too, run this in the same shell.

```sh
vee diff "$range" --dockerfile --mise-lock-expanded
```

The command exits with status 1. The root lockfile fails the check. The command writes this diagnostic to stderr.

```text
mise.lock: invalid or unsupported mise lockfile
```

Standard output includes `Comparison incomplete` and both confirmed changes. The last line replaces the total.

```text
Incomplete mise comparison for mise.lock (mise.toml).
```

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

Run `vee --help`, `vee config --help`, `vee config validate --help`, `vee config show --help`, `vee config preview --help`, `vee diff --help` or `vee show --help` without Git access. You can use `-h` instead of `--help`. Do not add other arguments.

See [command outputs](outputs.md) for text markers, JSON examples and exit codes.
