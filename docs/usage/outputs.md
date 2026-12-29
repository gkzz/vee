# Command outputs

## Quick reference

Read the command status alongside the report. Count both ordinary changes and grouped tool updates.

| Result | Exit code | Report | Interpretation |
| --- | --- | --- | --- |
| Complete with changes | 0 | Complete | Review the confirmed changes. |
| Complete without changes | 0 | Complete, no rows or groups | No changes within the enabled checks. |
| Incomplete with changes | 1 | Confirmed rows or groups and diagnostics | Review those changes without totals. |
| Incomplete without confirmed changes | 1 | Diagnostics, no confirmed rows or groups | Other changes may exist. |
| Comparison failed before output | 1 | None | Inspect stderr. An empty file gives no result. |
| Invalid arguments | 2 | None | Check usage. |
| Invalid replay input | 1 | No replay | Check the original file and reader. |
| Output write failure | 1 | Possibly truncated | Discard partial output. |

## Exit codes

| Command | Condition | stdout | stderr | Exit code |
| --- | --- | --- | --- | ---: |
| Any | Help alone | Usage once | Empty | 0 |
| `diff` or `show` | Complete text | Changes and totals, or `No dependency changes.` | Empty | 0 |
| `diff --json` | Complete | One report with `"complete":true` and `"diagnostics":[]` | Empty | 0 |
| `diff` or `show` | Incomplete text | `Comparison incomplete` and any confirmed rows, without totals | One `<path>: <message>` line per diagnostic | 1 |
| `diff --json` | Incomplete | One report with `"complete":false` and diagnostics | Empty | 1 |
| `diff` | Failed before output | Empty | Error details | 1 |
| `show` | Rejected the file | Empty | `Cannot read report: <error>` | 1 |
| Any | Missing command, unknown command or invalid arguments | Empty | Explanation and usage | 2 |
| Any | Write failure | Possibly partial | Error if writable | 1 |

## Standard output and standard error

Redirect stdout alone to save JSON. Keep stderr separate for Git errors and other failures. A write failure can leave partial output and return 1 even for help or usage. A closed pipe can stop the process on Unix. Check the destination before using the output.

## Text output

These are display examples. Angle brackets mark variable values. Use [JSON fields](../specs/staged-diff.md#reading-a-report) for automation.

| Message or marker | Meaning | Next action |
| --- | --- | --- |
| `No dependency changes.` | No confirmed changes in a complete comparison. Even a range without matching files can produce this line. | Check enabled inputs before concluding a dependency stayed the same. |
| `Comparison incomplete` | Some inputs could not be compared. | Keep confirmed changes and inspect stderr. |
| `Mise checks: task tools enabled, min_version <bool>, lock <mode>` | Task checks are on. | Check the scope. |
| `Selected mise lock directories: <paths>` | The report includes directory selections. | Check the quoted paths. |
| `+` or `-` | A declaration appeared or disappeared. | Check the file and declaration type. |
| `↑` or `↓` | Upgrade or downgrade. Both can return 0. | Review direction and compatibility. |
| `= <row> (version unchanged)` or `= <row> (equal precedence)` | The declaration type changed or different version strings have equal precedence. | Compare the original declarations. |
| `? <row> (version ordering unknown)` | The values differ but vee cannot order them. | Inspect the literal values. |
| `1 changed requirement` or `<n> changed requirements` | Count of ordinary changes in a complete report. | Check the separate tool count. |
| `1 tool update` or `<n> tool updates` | Each grouped update counts once. | Review requested and locked values together. |
| `Mise lock data unavailable.` or `Mise lock data unavailable for <path>.` | Both snapshots lack lock data for the pair. | Review declarations. This notice alone does not make a report incomplete. |
| `Incomplete mise comparison for <path>.` or `Incomplete mise comparison for <path> (<configs>).` | An incomplete pair has no confirmed grouped updates. | Check [lock diagnostics](diagnostics.md#diagnostic-codes). |

## JSON output

These illustrative reports use synthetic inputs. Check `complete`, then inspect `changes` and any `miseLock.updates` or `misePairs[].updates`. Grouped updates appear separately to avoid double counting.

### Complete reports

The [getting started example](getting-started.md#run-your-first-comparison) records one npm upgrade.

```json
{
  "schemaVersion": 1,
  "complete": true,
  "changes": [
    {
      "manager": "npm",
      "packageFile": "package.json",
      "depName": "example",
      "before": {
        "depType": "dependencies",
        "value": "1.0.0"
      },
      "after": {
        "depType": "dependencies",
        "value": "2.0.0"
      },
      "changeType": "modified",
      "versionChange": "upgrade"
    }
  ],
  "diagnostics": []
}
```

### Empty reports

Here the enabled checks found no changes. An empty file cannot represent this result. Even a complete report says nothing about unsupported or disabled checks.

```json
{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}
```

### Incomplete reports

The task change is confirmed. The diagnostic identifies a gap in top-level tools. With no rows or groups, the same gap would still prevent a conclusion of no changes.

```json
{
  "scope": {
    "miseTaskTools": true,
    "miseMinVersion": false,
    "miseLock": "off"
  },
  "schemaVersion": 5,
  "complete": false,
  "changes": [
    {
      "task": "build",
      "manager": "mise",
      "packageFile": "mise.toml",
      "depName": "node",
      "before": {
        "depType": "taskTools",
        "value": "22"
      },
      "after": {
        "depType": "taskTools",
        "value": "24"
      },
      "changeType": "modified",
      "versionChange": "unknown"
    }
  ],
  "diagnostics": [
    {
      "packageFile": "mise.toml",
      "code": "unsupportedMiseDeclaration",
      "message": "Cannot compare tools.python because its value is an array or an unsupported table."
    }
  ]
}
```

## Replay output

`vee show report.json` validates a saved report and prints text. It cannot recover the original exit status or missing settings. For example, an empty v1 report cannot tell you whether `--mise-min-version` ran.

## Related documentation

- [Report fields and compatibility](../specs/staged-diff.md#json-output) and [replay validation](../specs/show.md#validation)
- [Diagnostic causes](diagnostics.md) and [recovery by symptom](troubleshooting.md#find-your-symptom)
- [Action statuses](github-actions.md#interpret-command-statuses) and [summary messages](github-actions.md#log-and-summary-messages)
