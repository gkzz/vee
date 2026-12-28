# Diagnostic codes and failures

## Known diagnostic codes

Look up `diagnostics[].code` in the JSON from `vee diff --json`. A valid incomplete report has `complete: false`. Both `diff` and `show` return 1 for it. Keep confirmed changes and review the gaps before drawing conclusions.

The Action log and `vee show` display paths and messages. To get codes, [reproduce the comparison](troubleshooting.md#reproduce-a-comparison-locally). The Action's temporary report may be gone when the job ends.

| Code | Meaning and impact | First check | Recovery |
| --- | --- | --- | --- |
| `ambiguousManifestMove` | Several paths could match a moved Go manifest. The affected paths have no reliable comparison. | Compare module names in added and removed `go.mod` files. | Separate moves if possible or [match the files manually](../specs/git-snapshot.md#manifest-correspondence). |
| `nonRegularManifest` | A manifest is not a regular file. vee cannot compare its contents. | Inspect the Git entry on each side for a symlink or gitlink. | Use a [regular file](../specs/git-snapshot.md#staged-snapshot) or review the target separately. |
| `manifestAbsenceUnverified` | A blocked parent path prevents confirming an addition or removal. | Check whether an ancestor changed from a directory to a file or symlink. | Inspect both trees and restore the intended [directory structure](../specs/git-snapshot.md#manifest-correspondence). |
| `moduleIdentityChanged` | The module at one path changed identity. Its requirements cannot be paired. | Compare the `module` directives. | Correct an accidental rename or [review the migration](../specs/staged-diff.md#how-vee-matches-declarations) by hand. |
| `unsupportedMiseDeclaration` | An unsupported top-level tool excludes all top-level rows in the file, including `min_version`. With `--mise-task-tools`, [independent task changes](../specs/mise-task-tools.md#partial-comparisons) remain visible. | Inspect every `[tools]` entry on both sides. | Use a supported [tool table](../specs/mise.md#tool-tables) if equivalent. Otherwise review the file manually. |
| `unsupportedMiseMinVersion` | A non-string `min_version` excludes only that row. Other comparable tools remain visible. | With `--mise-min-version`, check both values. | Use a [string minimum](../specs/mise.md#minimum-required-mise-version) and retry. |
| `miseLockIncomplete` | A pair or tool cannot be matched reliably. Other groups may still be usable. | Check both lockfiles, formats, backends, options and matching entries. | [Resolve the pairing problem](troubleshooting.md#lockfile-comparison) and check the grouped updates. |
| `miseLockDirectoryMissing` | A selected directory is absent from both snapshots. | Check the spelling and range for each `--mise-lock-dir`. | Select the intended [repository-relative directory](../specs/mise-lock.md#explicit-directories). |
| `miseTaskToolsUnsupported` | An unsupported request or container excludes the affected task tools. Independent tasks and top-level changes remain comparable. | Check the affected task and its tool values on each side. | Correct unsupported declarations or [review affected tasks manually](../specs/mise-task-tools.md#partial-comparisons). |

The [report contract](../specs/staged-diff.md#diagnostics) and individual feature specifications define these codes. Handle unfamiliar codes as gaps in coverage. Check the writer revision and affected file. Do not parse human-readable messages in scripts.

## Known failures without a diagnostic code

CLI exit codes describe command outcomes. Git errors, snapshot identifiers and Action notices can appear without a JSON diagnostic. These message fragments are search hints. Use the [status tables](exit-codes.md) to judge the result.

| Message or symptom | Cause and impact | First check and recovery |
| --- | --- | --- |
| `Error: invalid diff option` or `expected a repository-relative mise subdirectory` | Invalid arguments, usually exit 2. | Read [command help](commands.md#options). Use a relative path with expanded mode. |
| `Cannot compare staged dependency declarations` or `Cannot compare committed dependency declarations` | Git, parsing, settings or resource failure before output. | Read the rest of stderr. Inspect [both manifests](troubleshooting.md#unsupported-declaration-or-invalid-manifest), encoding and [baseline settings](../specs/project-settings.md). |
| `cannot resolve`, `cannot find a merge base` or `multiple merge bases` | Missing or ambiguous history. | Verify both commits locally. Deepen a shallow clone or choose [endpoints with one merge base](../specs/revision-diff.md). |
| `snapshot_changed_during_review` | HEAD or the relevant index changed. Staged results were discarded. | Wait for other Git operations to finish and repeat the staged comparison. |
| `snapshot_revalidation_failed` | The staged snapshot could not be verified. | Check Git errors and [resource limits](../specs/git-snapshot.md#staged-resource-limits), then retry. |
| `Cannot read report:` or `input exceeds the 32 MiB limit` | Invalid, incompatible, unreadable or oversized saved report. | Check file access, JSON integrity and the [reader contract](../specs/show.md#validation). Retry with the writer's build. |
| Output write error | A command can leave partial output. | Check permissions, free space and closed pipes. Discard partial files and rerun. |
| `Supply both commit SHAs` or both outputs `skipped` | Action setup prevented comparison. | Check the [event, SHA inputs, checkout and executables](github-actions.md#failures-and-skipped-commands). |
| `No JSON report to display.` | No usable comparison output reached replay. | Inspect the original command status and stderr before retrying. |
| `Summary unavailable.` | The preview failed. Command statuses stay unchanged. | Read the replay log and check the [writer and destination](github-actions.md#results-and-job-summaries). |

After correcting the cause, [verify the fix](troubleshooting.md#verify-the-fix). Report a reproducible mismatch with documented behavior.
