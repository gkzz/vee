# Diagnostics

## How to identify diagnostics

A diagnostic code identifies why vee could not compare part of the input. An [exit code](outputs.md#exit-codes) tells you how the command finished. [Action statuses](github-actions.md#interpret-command-statuses) track comparison and replay separately.

Find `diagnostics[].code` and `packageFile` in the JSON from `vee diff --json`. Text output and replay show paths and messages. To recover codes after an Action run, [reproduce the comparison](troubleshooting.md#reproduce-a-pull-request-comparison).

## Diagnostic codes

Each [diagnostic](../specs/staged-diff.md#diagnostics) marks a gap. Keep independently confirmed changes, including those from other files.

| Code | Cause | Affected scope | Resolution |
| --- | --- | --- | --- |
| `ambiguousManifestMove` | Several `go.mod` files could match the same module after a move. | The candidate files cannot be paired reliably. | [Match module names manually](troubleshooting.md#git-and-snapshot-failures). |
| `nonRegularManifest` | Git records a dependency file as a symbolic link, a submodule reference (gitlink) or another nonregular entry. | All declarations at that path, including task tools, are excluded. | Inspect the [Git entries](troubleshooting.md#git-and-snapshot-failures) on both sides. |
| `manifestAbsenceUnverified` | A parent path blocks access to the directory, so vee cannot confirm the file is absent. | All rows at that path are excluded. The addition or removal is unconfirmed. | Check [parent paths](troubleshooting.md#git-and-snapshot-failures) for files or symlinks. |
| `moduleIdentityChanged` | The [Go module name](../specs/git-snapshot.md#manifest-correspondence) changed at the same path. | The module requirements cannot be paired. | [Compare both module directives](troubleshooting.md#git-and-snapshot-failures). |
| `unsupportedMiseDeclaration` | A top-level tool uses an array or an [unsupported table](../specs/mise.md#tool-tables). | Excludes all top-level rows in the file, including `min_version`. With `--mise-task-tools`, [independent task changes](../specs/mise-task-tools.md#partial-comparisons) remain visible. | [Inspect both tool tables](troubleshooting.md#unsupported-declarations). |
| `unsupportedMiseMinVersion` | Non-string [`min_version`](../specs/mise.md#minimum-required-mise-version) with the check enabled. | Excludes only the minimum version. | [Check both values](troubleshooting.md#unsupported-declarations). |
| `miseTaskToolsUnsupported` | A task tool request or the structure that holds it has an unsupported format. | Excludes that request or all tools in the affected structure. [Independent requests](../specs/mise-task-tools.md#partial-comparisons) remain comparable. | [Inspect the affected task](troubleshooting.md#unsupported-declarations). |
| `miseLockIncomplete` | Missing or ambiguous [match](../specs/mise-lock.md#scope-and-matching), incompatible backend or unsupported lock data. | The affected tool or pair has a gap. Keep confirmed groups. | [Check pair matching](troubleshooting.md#lockfile-comparison). |
| `miseLockDirectoryMissing` | A [selected directory](../specs/mise-lock.md#explicit-directories) is absent on both sides. | No pair in that directory. Other selections still apply. | [Verify each directory](troubleshooting.md#lockfile-comparison). |

## Errors without diagnostic codes

A Git or input error can stop the command before vee produces a report. Search standard error (`stderr`) for the message. For Action setup and summary errors, search the step log.

| Message or symptom | Cause | Resolution |
| --- | --- | --- |
| `Error: invalid diff option`, `expected a repository-relative mise subdirectory` or `expected one report path` | Invalid arguments. | [Check syntax](troubleshooting.md#invalid-arguments). |
| `Cannot compare staged dependency declarations` or `Cannot compare committed dependency declarations` | Comparison stopped before output. | Match the next detail to a row below. |
| `invalid package.json at` or `invalid UTF-8` | Manifest syntax or encoding problem. | [Inspect both versions](troubleshooting.md#invalid-manifests-and-settings). |
| `invalid .veerc.json` or `.veerc.json must be a regular file` | Invalid baseline configuration. | [Check the baseline](troubleshooting.md#invalid-manifests-and-settings). |
| `cannot resolve`, `cannot find a merge base` or `multiple merge bases` | Missing or ambiguous history. | [Check commits and ancestry](troubleshooting.md#git-and-snapshot-failures). |
| `snapshot_changed_during_review` | HEAD or the index changed during review. | Wait for Git writes to finish and retry. |
| `snapshot_revalidation_failed` | Git could not verify the staged snapshot. | Check [Git errors and limits](troubleshooting.md#git-and-snapshot-failures). |
| `Cannot read report:` or `input exceeds the 32 MiB limit` | Unreadable, invalid, incompatible or oversized report. | [Check replay input](troubleshooting.md#report-replay-failures). |
| Truncated output or `no space left on device` | The destination rejected a write. | [Check output and retry](troubleshooting.md#report-replay-failures). |
| `Supply both commit SHAs` or both outputs `skipped` | Action setup or launch failed. | [Check the Action](troubleshooting.md#github-actions-failures). |
| `No JSON report to display.` | The Action had no report to replay. | [Check the comparison status](github-actions.md#interpret-command-statuses) and stderr. |
| `Summary unavailable.` | The Action writer or destination failed. | [Check the summary destination](troubleshooting.md#missing-job-summaries). |

## Unknown diagnostics

Treat an unfamiliar code as a coverage gap. Record the installed CLI revision, the writer and reader builds, and the Action pin if applicable. Check `schemaVersion`, `complete` and the affected path against the [report contract](../specs/staged-diff.md#diagnostics). Use build records to identify binaries. The schema version alone cannot identify a build.

If the writer's reader also rejects the report, [reproduce and report the discrepancy](troubleshooting.md#report-an-issue).
