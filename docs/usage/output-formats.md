# Output formats

See [exit codes and Action statuses](exit-codes.md) to decide which results you can use.

## Read a text report

These are display examples. Angle brackets mark variable values. Use [JSON fields](../specs/staged-diff.md#reading-a-report) for automation.

| Message or marker | Meaning | Next action |
| --- | --- | --- |
| `No dependency changes.` | No confirmed changes in a complete comparison. Even a range without matching files can produce this line. | Check enabled inputs before concluding a dependency stayed the same. |
| `+` or `-` | A declaration appeared or disappeared. | Check the file and declaration type. |
| `↑` or `↓` | Upgrade or downgrade. Both can return 0. | Review direction and compatibility. |
| `= … (version unchanged)` or `= … (equal precedence)` | The declaration type changed or different version strings have equal precedence. | Compare the original declarations. |
| `? … (version ordering unknown)` | The values differ but vee cannot order them. | Inspect the literal values. |
| `1 changed requirement` or `<n> changed requirements` | A complete report counts changed declarations. | Check for a separate tool count. |
| `1 tool update` or `<n> tool updates` | A request and its lock update count once per group. | Inspect requested and locked values together. |
| `Mise lock data unavailable.` or `Mise lock data unavailable for <path>.` | Both snapshots lack lock data for the pair. | Review declarations. This notice alone does not make the report incomplete. |
| `Incomplete mise comparison for <path>` | A pair has no confirmed grouped update and coverage is incomplete. | Inspect [lock diagnostics](diagnostic-codes.md#known-diagnostic-codes). |

A complete report can have `"changes":[]` and still contain grouped updates. Check `miseLock.updates` or each `misePairs[].updates` where present. An empty file is never a valid report. A valid comparison always produces output, even when zero changes were found.

Text diagnostics show paths and messages. For stable codes read `diagnostics[].code` in [saved JSON](commands.md#replay-a-report). A historical report may omit a setting. For example, an empty v1 report cannot tell you whether the `--mise-min-version` check ran.

## GitHub Actions log and summary

The Action log includes the Git range, changed-file statistics, comparison command and status, and the replay text. The Go runner prints these lines when both commands run. Angle brackets mark variable values.

```text
vee diff <options> --json exited with <status>
...
vee show exited with <status>
```

The Bash fallback also prints `Git changes for <base>...<head>`. If the JSON file is empty, it writes `No JSON report to display.` to stderr and skips replay. Both paths keep the comparison and replay statuses separate.

The Go runner and Bash fallback bracket untrusted command output with a random Actions command guard. The markers have this exact form:

```text
::stop-commands::<random-token>
::<random-token>::
```

The token changes on each run. These lines disable and then resume interpretation of workflow commands while report text is printed. These markers are normal.

The built-in job summary starts with this heading.

```text
### Dependency review · vee-diff
```

Look for these notices in the summary source. GitHub renders the Markdown formatting.

| Exact text | Meaning |
| --- | --- |
| `No report to display. Check the vee-diff log for errors.` | No preview bytes were available. Check the Action log for setup or comparison errors. |
| `**Unverified replay.** The saved report is missing or invalid. Check the vee-diff log for diagnostics.` | The report could not be validated for summary context. |
| `**Comparison or replay needs attention.** Check the vee-diff log for diagnostics.` | The command failed or the report is incomplete. Inspect the log for details. |
| `**Comparison incomplete. No changes confirmed.** Check the vee-diff log for diagnostics before drawing conclusions.` | No change was confirmed and coverage is incomplete. |
| `**No changes detected in the enabled checks.**` | The complete report has no top-level changes or grouped lock updates. Check the stated scope before concluding an update is missing. |
| `Preview only. See the vee-diff log for the full report.` | The summary preview reached its size limit. |
| `Comparison skipped. Check the vee-diff setup log.` | Setup prevented both commands from starting. |

`Summary unavailable.` is written to stderr if the summary writer or destination fails. Summary failure does not change `diff-status` or `show-status`. A summary is supplementary context. Use the Action log and command outputs to investigate.
