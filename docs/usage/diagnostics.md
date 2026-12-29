# Diagnostics

## How to identify diagnostics

Find `diagnostics[].code` and `packageFile` in the JSON from `vee diff --json`. Text output and replay show paths and messages. To recover codes after an Action run, [reproduce the comparison](troubleshooting.md#reproduce-a-comparison-locally).

## Diagnostic codes

Each diagnostic marks a gap. Keep independently confirmed changes, including those from other files.

| Code | Cause | Affected scope | Resolution |
| --- | --- | --- | --- |
| `ambiguousManifestMove` | Several paths could match a moved Go manifest. | The candidate files cannot be paired reliably. | Compare module names in added and removed files. [Match moves manually](../specs/git-snapshot.md#manifest-correspondence). |
| `nonRegularManifest` | A manifest is a symlink, gitlink or other nonregular entry. | All declarations at that path, including task tools, are excluded. | Inspect the [Git entries](troubleshooting.md#git-and-snapshot-failures) on both sides. |
| `manifestAbsenceUnverified` | A parent path blocks lookup. | All rows at that path are excluded. The addition or removal is unconfirmed. | Check whether a file or symlink replaced a directory. |
| `moduleIdentityChanged` | The Go module name changed at the same path. | The module requirements cannot be paired. | Compare both `module` directives and [review the migration](../specs/staged-diff.md#how-vee-matches-declarations). |
| `unsupportedMiseDeclaration` | Unsupported top-level tool declaration. | Excludes all top-level rows in the file, including `min_version`. With `--mise-task-tools`, [independent task changes](../specs/mise-task-tools.md#partial-comparisons) remain visible. | [Inspect both tool tables](troubleshooting.md#unsupported-declarations). |
| `unsupportedMiseMinVersion` | Non-string `min_version` with the check enabled. | Excludes only the minimum version. | Check both [minimum values](../specs/mise.md#minimum-required-mise-version). |
| `miseTaskToolsUnsupported` | Unsupported task request or container. | Excludes that request or all tools in the affected container. Independent requests remain comparable. | Check the [task and tool](../specs/mise-task-tools.md#partial-comparisons) in both snapshots. |
| `miseLockIncomplete` | Missing or ambiguous match, incompatible backend or unsupported lock data. | The affected tool or pair has a gap. Keep confirmed groups. | [Check pair matching](troubleshooting.md#lockfile-comparison). |
| `miseLockDirectoryMissing` | A selected directory is absent on both sides. | No pair in that directory. Other selections still apply. | Verify each [directory argument](../specs/mise-lock.md#explicit-directories). |

## Errors without diagnostic codes

Search stderr or the step log for these fragments. [Exit codes](outputs.md#exit-codes) describe processes. Git errors, snapshot identifiers and Action notices can appear without a JSON report.

| Message or symptom | Cause | Resolution |
| --- | --- | --- |
| `Error: invalid diff option`, `expected a repository-relative mise subdirectory` or `expected one report path` | Invalid arguments. | [Check syntax](troubleshooting.md#invalid-arguments). |
| `Cannot compare staged dependency declarations` or `Cannot compare committed dependency declarations` | Comparison stopped before output. | Read the following detail for a Git, input or resource error. |
| `invalid package.json at` or `invalid UTF-8` | Manifest syntax or encoding problem. | [Inspect both versions](troubleshooting.md#invalid-manifests-and-settings). |
| `invalid .veerc.json` or `.veerc.json must be a regular file` | Invalid baseline configuration. | [Check the baseline](troubleshooting.md#invalid-manifests-and-settings). |
| `cannot resolve`, `cannot find a merge base` or `multiple merge bases` | Missing or ambiguous history. | [Check commits and ancestry](troubleshooting.md#git-and-snapshot-failures). |
| `snapshot_changed_during_review` | HEAD or the index changed during review. | Wait for Git writes to finish and retry. |
| `snapshot_revalidation_failed` | Git could not verify the staged snapshot. | Check [Git errors and limits](troubleshooting.md#git-and-snapshot-failures). |
| `Cannot read report:` or `input exceeds the 32 MiB limit` | Unreadable, invalid, incompatible or oversized report. | [Check replay input](troubleshooting.md#report-replay-failures). |
| Truncated output or `no space left on device` | The destination rejected a write. | [Check output and retry](troubleshooting.md#report-replay-failures). |
| `Supply both commit SHAs` or both outputs `skipped` | Action setup or launch failed. | [Check the Action](troubleshooting.md#github-actions-failures). |
| `No JSON report to display.` or `Summary unavailable.` | Empty input to replay or a summary failure. | [Check the log](github-actions.md#log-and-summary-messages). |

## Unknown diagnostics

Treat an unfamiliar code as a coverage gap. Record the installed CLI revision, the writer and reader builds, and the Action pin if applicable. Check `schemaVersion`, `complete` and the affected path against the [report contract](../specs/staged-diff.md#diagnostics). Use build records to identify binaries. The schema version alone cannot identify a build.

If the writer's reader also rejects the report, [reproduce and report the discrepancy](troubleshooting.md#report-an-issue).
