# Troubleshooting

## Quick diagnosis

Start here if a command fails or the result surprises you.

```mermaid
flowchart TD
    start{"Did vee diff start?"} -->|No| setup["Check conditions and setup"]
    start -->|Yes| report{"Usable text or valid JSON?"}
    report -->|No| err["Check error messages and output"]
    report -->|Yes| complete{"Comparison complete?"}
    complete -->|No| gaps["Check incomplete results below"]
    complete -->|Yes| replay{"Replay succeeded or not requested?"}
    replay -->|No| reader["Inspect replay failure"]
    replay -->|Yes| summary{"Summary present or not requested?"}
    summary -->|No| writer["Inspect summary writer"]
    summary -->|Yes| results["Check expected results below"]
```

Save the [CLI exit status](outputs.md#exit-codes) or [Action statuses](github-actions.md#interpret-command-statuses). Even with an incomplete comparison, check [replay](#report-replay-failures) and [summary failures](#missing-job-summaries) separately.

## Find your symptom

| Symptom | First check | Next action |
| --- | --- | --- |
| `No dependency changes.` | Did you expect changes? | Stop if the result matches expectations. Otherwise [check scope](#unexpected-results). |
| Empty `changes` array | Are there [grouped updates](outputs.md#json-output)? | Review those groups. With no groups, check [completeness](outputs.md#quick-reference) before concluding there were no changes. |
| Missing dependency | Did the comparison cover it? | [Verify the range and settings](#unexpected-results). |
| Command failed without a report or code | What does stderr say? | [Look up the error](diagnostics.md#errors-without-diagnostic-codes). |
| Empty JSON file | Did Git, parsing or writing fail? | Inspect [stderr](diagnostics.md#errors-without-diagnostic-codes) and discard partial files. |
| `Comparison incomplete` | Which paths have diagnostics? | [Separate confirmed changes from gaps](#incomplete-comparisons). |
| No code in text output | Do you have the JSON? | [Find the diagnostic code](diagnostics.md#how-to-identify-diagnostics). |
| Missing lockfile change | Was the pair selected? | [Check both lockfiles](#lockfile-comparison). |
| Missing Action outputs | Did the job or step run? | [Check filters and setup](#github-actions-failures). |
| Both commands `skipped` | Did setup reject inputs or fail to build? | [Check SHAs and executables](#github-actions-failures). |
| Step succeeded despite an error | Did the workflow allow failure? | Compare the outcome and [command statuses](github-actions.md#interpret-command-statuses). |
| Missing job summary | Was a summary requested? | [Verify the writer and destination](#missing-job-summaries). |
| Works locally but fails in CI | Compare builds, history and flags. | [Reproduce the CI range](#reproduce-a-pull-request-comparison). |
| Replay differs or fails | Is the reader compatible? | [Validate the original file](#report-replay-failures). |

## Incomplete comparisons

Use this flow for `Comparison incomplete` or a report with `"complete":false`.

```mermaid
flowchart TD
    rows{"Confirmed changes?"} -->|Yes| keep["Review changes without totals"]
    rows -->|No| gap["Do not assume nothing changed"]
    keep --> path["Identify affected paths and tools"]
    gap --> path
    path --> code{"Known diagnostic code?"}
    code -->|No| local["Reproduce locally and check builds"]
    code -->|Yes| fix{"Correctable cause?"}
    fix -->|Yes| retry["Correct input and rerun"]
    fix -->|No| manual["Review uncovered dependencies manually"]
```

Read [diagnostic causes and scope](diagnostics.md#diagnostic-codes) for every affected path. Keep confirmed rows even in the same file. For [unknown codes](diagnostics.md#unknown-diagnostics), check which vee version saved the report and which version read it. If you only have text, [recreate the JSON](#reproduce-a-comparison-locally).

## Unexpected results

Use this flow to check a complete comparison against the changes you expected.

```mermaid
flowchart TD
    match{"Result as expected?"} -->|Yes| any{"Any changes or groups?"}
    any -->|No| done["No action required"]
    any -->|Yes| review["Review confirmed changes"]
    match -->|No| range{"Correct commits or staged files?"}
    range -->|No| adjust["Correct the inputs and rerun"]
    range -->|Yes| supported{"Dependency supported?"}
    supported -->|No| manual["Review manually"]
    supported -->|Yes| enabled{"Check enabled?"}
    enabled -->|No| enable["Enable check and rerun"]
    enabled -->|Yes| group{"Included in a grouped update?"}
    group -->|Yes| review
    group -->|No| local["Reproduce locally"]
    local --> bug{"Mismatch persists?"}
    bug -->|Yes| issue["Report a reproducible issue"]
    bug -->|No| compare["Compare builds and inputs"]
```

1. Run `git diff --cached --name-status` for staged changes or `git diff --name-status "$BASE_SHA...$HEAD_SHA"` for the [PR commit IDs](#reproduce-a-pull-request-comparison). Confirm the expected file appears.
2. Match the path and declaration against [dependency coverage](dependency-coverage.md). For example, a change to `peerDependencies` alone needs manual review.
3. Check [settings from the starting commit](../specs/project-settings.md#precedence-and-examples) when using `--config`. A proposed settings change does not enable a check in the current review.
4. Look for [grouped updates](outputs.md#json-output) before reporting a missing dependency.

## Resolve common failures

### Invalid arguments

Compare the command with `vee diff --help` or `vee show --help`. Choose one target and at most one lock mode. Pair each `--mise-lock-dir` with a relative directory and enable `--mise-lock-expanded`. See [options](commands.md#options).

### Lockfile comparison

Check the lock mode and each [selected directory](../specs/mise-lock.md#explicit-directories). If a directory is absent from both snapshots, check the spelling and repository-relative path. Inspect the config and lockfile at both Git snapshots.

| Lockfile availability | Interpretation |
| --- | --- |
| Both sides | Check whether the pair and entries match. |
| Neither side | Lock data is unavailable. Review declared requests. |
| One side | Comparison is incomplete. Inspect the missing side before relying on the update. |

For `miseLockIncomplete`, check `lockfile_version` and the tool options. Look for exactly one entry whose `specifiers` include the requested version. Check that the tool provider (`backend`) matches on both sides. Missing or duplicate matches can leave a gap. Expanded comparisons can also encounter an orphan lockfile or competing configs. Follow the [matching rules](../specs/mise-lock.md#scope-and-matching) and verify the grouped update after correcting the pair.

### Unsupported declarations

Inspect both snapshots, including unchanged entries. Check that `min_version` is a string and inspect the named task's tool requests. Review unsupported values manually if changing them would alter their meaning.

In a disposable repository, assume the following illustrative `mise.toml` is committed in HEAD and nothing else is staged.

```toml
[tools]
python = ["3.12", "3.13"]

[tasks.build.tools]
node = "22"
```

Change only the Node.js request for the build task.

```diff
 [tasks.build.tools]
-node = "22"
+node = "24"
```

```bash
git add mise.toml
vee diff --staged --mise-task-tools --json
```

Expect exit 1, `"complete":false` and `unsupportedMiseDeclaration`. The Python array excludes all top-level rows, including any `min_version`. The [independent task change](../specs/mise-task-tools.md#partial-comparisons) from 22 to 24 survives with unknown ordering. Compare the [example JSON](outputs.md#incomplete-reports).

If the array is intentional, review top-level requests manually. Only switch to a [supported form](../specs/mise.md#tool-tables) if it preserves the intended request.

### Invalid manifests and settings

Read the path in stderr. For a repository with a commit, compare `git show HEAD:package.json` with `git show :package.json` for a staged edit. Before the first commit, inspect only `git show :package.json`. Check syntax and UTF-8 on both sides, including Go and TOML files. Correct malformed input and stage the fix.

If the baseline exists, inspect `.veerc.json` at HEAD or the merge base when using `--config`. Follow [settings validation](../specs/project-settings.md#check-a-proposed-settings-file) before using the corrected baseline.

### Git and snapshot failures

Find the common starting commit with `git merge-base --all main feature`. Replace the example branches with your own or run `git merge-base --all "$BASE_SHA" "$HEAD_SHA"` with the [full PR commit IDs](#reproduce-a-pull-request-comparison). Expect one commit ID. If history is missing, fetch the commits or deepen a shallow clone (one with limited history). For two or more bases, select endpoints with a unique base.

For staged comparisons, inspect entries and conflicts with `git ls-files --stage`. Compare them with `git ls-tree -r HEAD` only if a commit exists. Before the first commit, the baseline is empty. Use `git diff --cached --name-status` and skip commands that read HEAD.

Check file modes and parent paths for symlinks, gitlinks or files that block a directory. For Go moves or module renames, compare the `module` directives across both snapshots. Review requirements manually when [module identities](../specs/git-snapshot.md#manifest-correspondence) change or match several candidates.

Finish pending index writes and retry. Check [snapshot limits](../specs/git-snapshot.md#staged-resource-limits) for read or revalidation failures.

### Report replay failures

When `vee diff` and `vee show` both exit with `1`, look for `Comparison incomplete` and path diagnostics. A `Cannot read report:` error means replay failed. Check [reader limits](../specs/show.md#input), file access and compatibility. Retry `vee show report.json` with the same vee build that saved the file. [JSON v6](../specs/report-scope-v6.md) remains a future migration tracked in [#317](https://github.com/gkzz/vee/issues/317).

For write errors, check permissions, free space and closed pipes. Regenerate truncated files before using any rows.

### GitHub Actions failures

Check event filters, job and step conditions, the step ID and access to `GITHUB_OUTPUT`. If both commands were skipped, inspect [SHA inputs and lock modes](github-actions.md#inputs), checkout depth and temporary directory permissions. Verify the Go toolchain for source builds or the trusted absolute executable paths for prebuilt tools.

### Missing job summaries

Check [summary settings](github-actions.md#results-and-job-summaries), the writer's executable permissions and whether `GITHUB_STEP_SUMMARY` is writable. Rerun and look for the dependency review heading. Use the full replay log if the preview is missing or truncated. A writer failure alone leaves comparison completeness unchanged.

## Reproduce a comparison locally

Use the same repository and trusted CLI build. Keep the original target and flags, including `--config`, `--mise-task-tools`, `--mise-min-version`, lock mode and every selected lock directory. Changing the [snapshots or checks](comparison-rules.md#what-vee-compares) can change the result.

In Bash, choose one argument list below, then run [the report example](#inspect-the-saved-report) in the same shell. Leave `--json` out of the list because the example adds it once.

### Reproduce a staged comparison

Staged mode compares HEAD with the selected index. Preserve both, including any `GIT_INDEX_FILE`. Unstaged edits do not count. A commit range cannot reproduce the index. With `--config`, vee reads settings from HEAD or uses no settings before the first commit.

```bash
args=(--staged)
```

For example, use `args=(--staged --config --mise-task-tools)` if those were your original flags.

### Reproduce a pull request comparison

In Bash, set `BASE_SHA` and `HEAD_SHA` to the original full commit IDs. Check that both commits and enough history to find the same [unique merge base](#git-and-snapshot-failures) are available locally. The range compares that base with the head commit. A CLI run with `--config` reads settings from the merge base.

The vee-diff Action does not load `.veerc.json`. Prefix each enabled [mise switch](github-actions.md#selecting-mise-checks) with `--` and pass each line of `mise-lock-dirs` as a separate `--mise-lock-dir DIR`. The two flags below come from [vee's Renovate workflow](../../.github/workflows/test.yml). Replace or omit them to match your run, then [save and replay the report](#inspect-the-saved-report).

```bash
args=("${BASE_SHA:?}...${HEAD_SHA:?}" --mise-min-version --mise-lock)
```

### Inspect the saved report

Use the same CLI build and include `--json` only once. The subshell saves stdout alone, attempts replay even after an incomplete comparison and removes its temporary file on exit. Read the printed statuses separately. The shell's final status does not represent `vee diff`.

```bash
(
  report=$(mktemp /tmp/vee-report.XXXXXXXX) || exit 1
  trap 'rm -f "$report"' EXIT

  diff_status=0
  vee diff "${args[@]}" --json >"$report" || diff_status=$?
  printf 'diff-status=%s\n' "$diff_status"

  if [ -s "$report" ]; then
    show_status=0
    vee show "$report" || show_status=$?
    printf 'show-status=%s\n' "$show_status"
  else
    printf '%s\n' 'No report was written. Inspect stderr.'
  fi
)
```

To inspect codes before cleanup, insert `jq '.diagnostics[]? | {packageFile, code, message}' "$report"` after the `show-status` line. Redact private names, versions and paths before sharing results.

## Verify the fix

Repeat the command with the intended options. If you corrected the inputs, record the new snapshots.

| What changed | What to verify |
| --- | --- |
| Arguments, range or manifest | The command accepts the target. Check the [changed files](#unexpected-results) and expected declarations. |
| Complete comparison | Expect exit 0 and the expected rows and groups. For JSON, validate with `vee show` and check `"complete":true`. |
| Intentional coverage gap | Check the remaining diagnostics and confirmed changes. Review uncovered inputs manually. A valid incomplete report still returns 1 on replay. |
| Replay | `vee show` displays the saved result without read or write errors. |
| Job summary | The requested [summary](github-actions.md#log-and-summary-messages) appears in the job with the expected review content. |

## Report an issue

Known limitations still need a user decision, such as correcting unsupported input or widening the selected scope. Check the documented coverage and run the same snapshots and flags again before filing an issue.

Suspect a bug if a supported change is missing from a complete report. Also check whether a lock-only update is absent from grouped updates and changes. Report incomplete coverage that hides confirmed changes or appears complete.

Report different results for identical snapshots and options. Also report reproducible panics, failure to replay a valid in-limit report with its writer's reader, or a summary failure that changes command statuses.

For dogfooding observations, use the [#202 guide](https://github.com/gkzz/vee/issues/202#issuecomment-8112695945). Use a new bug issue for a reproducible product defect, after checking [existing issues](https://github.com/gkzz/vee/issues) and the [contribution guidance](../../CONTRIBUTING.md#report-an-issue).

Include the OS, runner or local environment, vee build and Action revision. Give the command, flags, Action inputs, relevant Git revisions, exit code, both Action statuses and diagnostic codes. Describe the expected and actual behavior with minimal steps and sanitized log excerpts. Use synthetic or sanitized manifests. Remove secrets, credentials, environment variables, private repository URLs, absolute local paths, private dependency names, full unredacted configuration, JSON reports and sensitive CI log sections.
