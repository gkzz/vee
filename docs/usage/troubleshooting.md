# Troubleshooting

## vee-diff

Read the first failed step or the CLI's stderr. Keep the original exit status. If a report exists, check its validity and completeness before using the result. A failed step can still contain useful changes.

```mermaid
flowchart TD
    start{"Did vee diff start?"}
    start -->|No| setup["Check job conditions, inputs and setup"]
    start -->|Yes| report{"Valid report available?"}
    report -->|No| failed["Look up the exit status and stderr"]
    report -->|Yes| complete{"Complete comparison?"}
    complete -->|No| rows{"Any confirmed changes?"}
    rows -->|Yes| keep["Review confirmed changes without totals"]
    rows -->|No| gap["Do not assume nothing changed"]
    keep --> known{"Recognize the diagnostic?"}
    gap --> known
    known -->|Yes| fix{"Can you correct the cause?"}
    known -->|No| reproduce["Reproduce locally and report persistent discrepancies"]
    fix -->|Yes| retry["Correct the cause and rerun"]
    fix -->|No| manual["Review uncovered dependencies manually"]
    complete -->|Yes| displayed{"Replay and summary OK if requested?"}
    displayed -->|No| output["Check reader, output and summary writer"]
    displayed -->|Yes| changes{"Any changes including lock groups?"}
    changes -->|No| wanted{"Were changes expected?"}
    wanted -->|No| done["No action required"]
    wanted -->|Yes| scope{"Correct Git range?"}
    changes -->|Yes| expected{"Expected updates present?"}
    expected -->|Yes| review["Review the changes"]
    expected -->|No| scope
    scope -->|No| adjust["Correct the range and rerun"]
    scope -->|Yes| supported{"Missing change supported?"}
    supported -->|Yes| enabled{"Check enabled?"}
    enabled -->|Yes| reproduce
    enabled -->|No| enable["Enable the check and rerun"]
    supported -->|No| manual
    setup --> retry
    failed --> retry
```

### Find your symptom

| Symptom | First check | Next action |
| --- | --- | --- |
| No Action outputs | Did the job or step run? | Check event filters and conditions. A skipped job has no command results. |
| Both statuses say `skipped` | Did setup reject inputs or fail to build? | Check [SHA inputs and executable paths](github-actions.md#failures-and-skipped-commands). |
| Empty JSON file | Did Git, parsing or writing fail? | Inspect stderr and [failures without codes](diagnostic-codes.md#known-failures-without-a-diagnostic-code). Discard partial files. |
| No changes or missing dependency | Did you expect an update? Are there grouped lock updates? | Stop if the report is complete and you expected no changes, including lock updates. Otherwise [check coverage](dependency-coverage.md#troubleshoot-an-empty-report) and the merge base. |
| `Comparison incomplete` | Which paths have diagnostics? | [Look up each code](diagnostic-codes.md#known-diagnostic-codes). Review confirmed changes separately. |
| Step succeeded despite an error | Was the error handled or only the summary affected? | Inspect `continue-on-error`, the step outcome and [both command statuses](exit-codes.md). |
| Missing summary | Is `job-summary` enabled? Is a writer available? | Check the [destination and writer](github-actions.md#results-and-job-summaries). Read the full log. |
| Works locally but fails in CI | Compare versions, history depth, flags and settings. | [Reproduce the CI range](#reproduce-a-comparison-locally). The Action does not load `.veerc.json`. |
| Replay differs or fails | Is this the original JSON file? Is the reader compatible? | Use the writer's build. Check [input limits and validation](../specs/show.md#input). Compare the full log with the preview. |

### Check the result

1. Find `diff-status` and `show-status` in the Action outputs or record the [CLI exit status](exit-codes.md). A failed replay cannot tell you whether the original comparison completed.
2. If JSON is available, check it with `vee show`. For an incomplete report, keep confirmed rows and avoid estimating the total. Review excluded or unresolved dependencies by hand.
3. For an unexpected complete result, compare the actual endpoints, enabled checks and [settings baseline](../specs/project-settings.md#precedence-and-examples). A newly edited settings file may not be the baseline.

### Investigate common failures

#### Lockfile comparison

Check the selected lock mode and directory first. Inspect the config and lockfile at both Git snapshots.

| Lockfile availability | Interpretation |
| --- | --- |
| Both sides | Check whether the pair and entries match. |
| Neither side | Lock data is unavailable. Review declared requests. |
| One side | Comparison is incomplete. Inspect the missing side before relying on the update. |

For `miseLockIncomplete`, check `lockfile_version` and the tool's backend, options and matching specifiers. Missing or duplicate matches can leave a gap. Expanded comparisons can also encounter an orphan lockfile or competing configs. Follow the [matching rules](../specs/mise-lock.md#scope-and-matching) and verify the grouped update after correcting the pair.

#### Unsupported declaration or invalid manifest

Inspect the full before and after manifests. Suppose `mise.toml` contains an unsupported Python array and a separate task request.

```toml
[tools]
python = ["3.12", "3.13"]

[tasks.build.tools]
node = "22"
```

Change only the task's Node request to `"24"` and stage the file. Run `vee diff --staged --mise-task-tools --json`. Expect exit 1, `complete: false` and `unsupportedMiseDeclaration`. The [independent task update](../specs/mise-task-tools.md#partial-comparisons) from 22 to 24 remains confirmed.

Review the top-level tools manually if the array is intentional. Otherwise use a [supported declaration](../specs/mise.md#tool-tables) where it represents the same request. A malformed `package.json`, `go.mod`, TOML file or invalid encoding can stop comparison before any report exists.

#### Git and snapshot errors

For revision comparisons, confirm both full commit IDs exist locally and share enough history for one merge base. For staged comparisons, wait for index writes to finish before retrying. Check [snapshot limits](../specs/git-snapshot.md#staged-resource-limits) if an object read or revalidation fails.

#### Action setup and replay

Check the required SHA inputs, lock options, temporary directory permissions and runner launch. Verify the Go toolchain for source builds or the absolute `vee-path` for a prebuilt CLI. For replay, check for an empty, truncated, oversized or incompatible report. [JSON v6](../specs/report-scope-v6.md) remains a future migration tracked in [#317](https://github.com/gkzz/vee/issues/317).

### Reproduce a comparison locally

Use Bash, Git, `jq` and the same trusted vee build as CI. In the checkout, set `BASE_SHA` and `HEAD_SHA` to the PR's full base and head commit IDs. Include enough local history to resolve their merge base.

The example uses `--mise-lock` and `--mise-min-version` from [vee's Renovate workflow](../../.github/workflows/test.yml). Replace the flags with the ones recorded in your log. It prints the original statuses and removes its temporary file on exit.

```bash
(
  set -u
  report=$(mktemp) || exit 1
  trap 'rm -f "$report"' EXIT

  if vee diff "$BASE_SHA...$HEAD_SHA" --mise-min-version --mise-lock --json >"$report"; then
    diff_status=0
  else
    diff_status=$?
  fi
  printf 'diff-status=%s\n' "$diff_status"

  if [ -s "$report" ]; then
    jq '.diagnostics[]? | {packageFile, code, message}' "$report" || true
    if vee show "$report"; then
      show_status=0
    else
      show_status=$?
    fi
    printf 'show-status=%s\n' "$show_status"
  else
    printf '%s\n' 'No report was written. Inspect stderr and the diff status.'
  fi
)
```

`jq` is a convenience for inspecting fields, not a substitute for `vee show` validation. The Action's report is temporary, so recreate it locally when you need its codes. Reports and replay output can contain private dependency names, versions and paths. Redact them before sharing.

For example, `diff-status=0` and `show-status=0` mean comparison and replay succeeded. With `diff-status=1` and `show-status=1`, look for `Comparison incomplete` and confirmed rows. Check stderr for replay failures before relying on the output. See [other status combinations](exit-codes.md#action-outputs).

### Verify the fix

1. Repeat the same command with the intended options. If a fix changed the input, select the corrected snapshots and record the new range.
2. Expect `diff-status=0`, `show-status=0` and no diagnostics for a complete replay. The example prints statuses separately. Its final shell status does not represent the comparison.
3. Check that the expected rows or lock groups appear exactly once. If coverage remains incomplete, inspect the remaining diagnostics. A successful rerun alone cannot establish that a PR is safe to merge.

### When to report a bug

Known limitations still need a user decision, such as correcting unsupported input or widening the selected scope. Check the documented coverage and run the same snapshots and flags again before filing an issue.

Suspect a bug if a supported change is missing from a complete report. Also check whether a lock-only update is absent from grouped updates and changes. Report incomplete coverage that hides confirmed changes or appears complete.

Report different results for identical snapshots and options. Also report reproducible panics, failure to replay a valid in-limit report with its writer's reader, or a summary failure that changes command statuses.

For dogfooding observations, use the [#202 guide](https://github.com/gkzz/vee/issues/202#issuecomment-8112695945). Use a new bug issue for a reproducible product defect, after checking [existing issues](https://github.com/gkzz/vee/issues) and the [contribution guidance](../../CONTRIBUTING.md#report-an-issue).

Include the OS, runner or local environment, vee build and Action revision. Give the command, flags, Action inputs, relevant Git revisions, exit code, both Action statuses and diagnostic codes. Describe the expected and actual behavior with minimal steps and sanitized log excerpts. Use synthetic or sanitized manifests. Remove secrets, credentials, environment variables, private repository URLs, absolute local paths, private dependency names, full unredacted configuration, JSON reports and sensitive CI log sections.
