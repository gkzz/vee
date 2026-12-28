# Troubleshoot vee-diff

Use this guide to identify whether a dependency review completed, where to find diagnostic details and what to check next. Detailed behavior remains defined by the linked specifications.

## Start here

Start with the failed Actions step or the local command's stdout, stderr and exit status. In Actions, inspect `diff-status` and `show-status` in the step outputs. `skipped` means that command did not start. A skipped GitHub Actions job is a separate workflow result and does not create these outputs.

| Observation | First check |
| --- | --- |
| Setup failed and both outputs are `skipped` | Action inputs, required commit SHAs, runner build and setup log in the [Action guide](github-actions.md#failures-and-skipped-commands) |
| `diff-status` is numeric | Read the comparison output and stderr. If JSON is available, inspect `complete` and `diagnostics`. |
| `show-status` is nonzero | Check whether `vee diff` wrote a nonempty report, then check reader compatibility and output errors. |
| Job Summary says it is unavailable | Check the summary writer and destination. The comparison and replay statuses are reported separately. |
| Comparison is complete but an expected update is missing | Check enabled scope and file coverage in [dependency coverage](dependency-coverage.md#troubleshoot-an-empty-report). |

## Understand comparison results

| Result | Meaning and next step |
| --- | --- |
| Complete with changes | Changes were found within the enabled checks. This does not assess whether an update is safe. |
| Complete with zero changes | No changes were found within those checks. This says nothing about files or dependency types outside their scope. Check [why an update can show zero changes](dependency-coverage.md#why-an-update-can-show-zero-changes). |
| Incomplete | Some paths could not be compared. Confirmed changes remain useful, but the report does not provide a complete total. Inspect every diagnostic and resolve the input or coverage issue. |
| Failed comparison | The comparison could not produce a valid report, for example because Git, parsing, encoding or resource checks failed. Use stderr and the command exit status. |
| Skipped comparison | The command did not start. Check action validation and setup. |
| Failed replay | A report was available but `vee show` could not validate or write it. Check the report and reader version. |
| Failed summary generation | The summary writer or destination failed. This does not by itself mean diff or replay failed. |

Changes outside enabled checks can yield a successful empty result. A downgrade is a reported direction, not an error. In JSON, grouped lock updates can exist while `changes` is empty. An empty file from a failed `vee diff --json` is not a valid empty report.

## Interpret exit statuses

The [diff exit contract](specs/staged-diff.md#output-and-exit-status) and [`vee show` contract](specs/show.md#output-and-acceptance-checks) are authoritative.

| CLI status | `vee diff` | `vee show` |
| --- | --- | --- |
| 0 | A complete comparison succeeded, including zero changes or unknown version ordering. | The saved report was accepted and displayed. |
| 1 | Incomplete comparison, or an execution failure such as Git, parsing, encoding, resource or output error. Check whether stdout contains a valid incomplete report. | An incomplete report was displayed, or replay failed because the report was invalid/unsupported or input/output failed. |
| 2 | Invalid command arguments. | Invalid command arguments. |

`diagnostics[].code` identifies a reported comparison limitation, not an exit status. `complete` applies only when a report exists. Do not infer report validity from an exit code alone.

### Composite Action outputs

`diff-status` and `show-status` are raw command statuses, or `skipped` if a command did not start. The Action itself fails when a command fails. Workflow jobs can also fail for unrelated steps, and `continue-on-error` can change the job result while leaving the Action outputs intact.

| diff-status | show-status | Start with |
| --- | --- | --- |
| `0` | `0` | Both commands succeeded. Check report scope if the result was unexpected. |
| `1` | `1` | An incomplete comparison may have produced a report that `vee show` displayed with status 1, or replay may have failed. Inspect the diff output and report. This is not automatically a bug. |
| `1` | `skipped` | Comparison failed before replay, or no report was available. Check stderr and report creation. |
| `0` | `1` | Replay or its output failed. Check the saved report and reader. |
| `2` | `skipped` | `vee diff` rejected arguments and produced no report. Check flags and directory inputs. |
| `skipped` | `skipped` | Action validation, setup, build or runner launch failed. Check the setup log and inputs. |
| `0` | `skipped` | Replay did not start or its report was unavailable. Check the action log and temporary report handling. |

Other numeric combinations should be read as the two independent command outcomes. `skipped` is an Action output, not a CLI code. The Go runner maps a process launch failure to `skipped`; the Bash path can expose shell codes 126 or 127. Those numbers can also come from a running program, so inspect the surrounding log. A signal may appear as 128 plus its signal number. Summary writer failure prints a notice and preserves both command outputs. See the [Action execution contract](specs/internal/actionrun/README.md) and [GitHub adapter contract](specs/internal/adapter/github/README.md).

## Find a diagnostic code

Stable JSON diagnostic codes are defined in the [report specification](specs/staged-diff.md#diagnostics) and relevant feature specifications. They can be added in future versions. Do not parse message text or treat every stderr, Git, setup or summary error as a JSON diagnostic.

| Diagnostic code | What to check and suggested action | Reference |
| --- | --- | --- |
| `ambiguousManifestMove` | Check moved `go.mod` files. Make source and destination correspondence unambiguous, or review the affected paths manually. | [Manifest correspondence](specs/git-snapshot.md#manifest-correspondence) |
| `nonRegularManifest` | Check whether a recognized manifest path is a symlink, directory or other nonregular entry. Replace it with a regular file if it should be compared. | [Snapshot rules](specs/git-snapshot.md#staged-snapshot) |
| `manifestAbsenceUnverified` | Check ancestor paths that block verifying a manifest's absence, such as a file where a directory is expected. | [Snapshot rules](specs/git-snapshot.md#manifest-correspondence) |
| `moduleIdentityChanged` | Check the `module` path in the before and after `go.mod`. Keep module identity stable or review the path change as a migration. | [Go module matching](specs/staged-diff.md#how-vee-matches-declarations) |
| `unsupportedMiseDeclaration` | Inspect the whole affected mise file on both sides for tool arrays or unsupported tables. vee omits top-level tool rows from that file, including otherwise supported edits. Task-tool rows use separate partial-comparison rules. | [Tool tables](specs/mise.md#tool-tables) |
| `unsupportedMiseMinVersion` | With `--mise-min-version` enabled, check `min_version` on both sides and use a string value. | [Minimum version](specs/mise.md#minimum-required-mise-version) |
| `miseLockIncomplete` | Check both lock snapshots, lock format and the configuration-to-lock pairing. Correct missing or ambiguous lock data, then rerun the same scope. | [Lock comparison](specs/mise-lock.md#scope-and-matching) |
| `miseLockDirectoryMissing` | Check the selected directory spelling and whether it exists in the compared snapshots. Remove a typo or add the intended directory. | [Selected directories](specs/mise-lock.md#explicit-directories) |
| `miseTaskToolsUnsupported` | Inspect task tool declarations in the affected mise file on both sides. Resolve unsupported declarations before relying on task rows. | [Task tools](specs/mise-task-tools.md#partial-comparisons) |

Codes identify known comparison diagnostics. Git errors, malformed JSON, invalid arguments, snapshot revalidation errors, action setup failures and summary writer errors can appear elsewhere without a diagnostic code.

Current `vee show` text and the Action log show diagnostic paths and messages, but not `diagnostics[].code`. The Action keeps its JSON report temporarily and does not promise an artifact for later download. To inspect codes, rerun the same comparison locally with `--json` and query the report as shown below. The `jq` output helps find codes; `vee show` remains the report validator.

## Investigate common failures

### Lockfile comparison

| Availability | Interpretation |
| --- | --- |
| Lockfile on both sides | Compare when a supported matching configuration and lock entry can be identified. |
| Lockfile on neither side | Lock data is unavailable. Check whether the lock check was enabled and whether its files are in scope. |
| Lockfile on one side | Comparison is incomplete because one snapshot cannot be paired. |

For an incomplete lock comparison, inspect `mise.lock` format/version, configured backend, required `lockfile_version`, matching entries, duplicate or ambiguous configuration ownership, unsupported options, and expanded-scope orphan locks. Details are in [mise lock comparison](specs/mise-lock.md#scope-and-matching). Do not assume an error from staged-only snapshot capture applies to a Renovate revision comparison.

### Unsupported declaration or invalid manifest

An unchanged unsupported declaration can make a changed file incomplete. For example, a Node version edit can be affected by an unsupported Python array elsewhere in the same mise file. Inspect the full before and after file, not only Renovate's changed lines.

Malformed `package.json`, `go.mod` or TOML, invalid encoding, or an invalid settings value can stop parsing before a report is written. This differs from a parseable file whose correspondence or a subset of its contents cannot be compared. Follow [mise parsing guidance](specs/mise.md#output-and-errors), [settings validation](specs/project-settings.md#validation-resources-and-status), and stderr.

### Git and snapshot errors

For revision comparisons, verify both commit objects are present, the requested base/head are correct and history is deep enough. Shallow history or ambiguous merge-base resolution can prevent a comparison. A Git object read failure, a changing staged snapshot or resource limit can also stop it. The [snapshot contract](specs/git-snapshot.md#staged-snapshot) distinguishes staged capture and revalidation rules from revision comparisons.

### Action setup and replay

Check required SHA inputs, valid input combinations, `vee-path`, Go availability for source builds, temporary-directory creation and runner launch. For replay, check whether the JSON is empty, malformed, too large, written by an incompatible version, or rejected by validation. Current `vee show` supports report schemas 1–5. JSON v6 is a future migration tracked in [#317](https://github.com/gkzz/vee/issues/317), not a currently supported replay format. Output write errors can leave partial text.

### Unexpected successful result

Check the selected repository range, enabled flags, lock mode and selected directories. Settings are read from the documented baseline side, so a setting introduced only by the new revision may not enable the comparison. Confirm that the changed file and field are supported by the chosen checks. Start with [dependency coverage](dependency-coverage.md#why-an-update-can-show-zero-changes) and [settings precedence](specs/project-settings.md#precedence-and-examples).

## Reproduce a comparison locally

Use the PR's base and head commit IDs, full Git history and the same options as the Action. Confirm the vee binary or Action revision too. This Bash example captures the original exit status, tries replay for any nonempty report and removes temporary files on exit. Replace its flags with the checks that ran.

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

## When to report a bug

Known limitations still need a user decision, such as correcting unsupported input or widening the selected scope. Check the documented coverage and run the same snapshots and flags again before filing an issue.

Suspect a bug if a supported change is missing from a complete report. Also check whether a lock-only update is absent from grouped updates and changes. Report incomplete coverage that hides confirmed changes or appears complete.

Report different results for identical snapshots and options. Also report reproducible panics, failure to replay a valid in-limit report with its writer's reader, or a summary failure that changes command statuses.

For dogfooding observations, use the [#202 guide](https://github.com/gkzz/vee/issues/202#issuecomment-8112695945). Use a new bug issue for a reproducible product defect, after checking [existing issues](https://github.com/gkzz/vee/issues) and the [contribution guidance](../CONTRIBUTING.md#report-an-issue).

Include vee and Action revisions, comparison mode, enabled flags/inputs, relevant Git revisions, both Action statuses, diagnostic codes, expected and actual behavior, and minimal reproduction steps. Use synthetic or sanitized manifests. Remove secrets, credentials, environment variables, private repository URLs, absolute local paths, private dependency names, full unredacted configuration, JSON reports and sensitive CI log sections.
