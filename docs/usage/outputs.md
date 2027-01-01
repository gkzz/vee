# Command outputs

For the status of custom manager reports across CLI releases and Action revisions, see the [custom report compatibility table](custom-report-compatibility.md).

## Quick reference

A complete comparison returns `0` even when vee finds changes. Count grouped tool updates as well as individual changes.

| Result | Exit code | Report | Interpretation |
| --- | --- | --- | --- |
| `diff --dry-run` completed | 0 | Paths and checks or `No checks planned` | No dependency comparison ran. |
| `diff --dry-run` missing directory | 1 | Other planned checks, if any | A selected mise directory is absent from both snapshots. |
| `diff --dry-run` output exceeds 8 MiB | 1 | None | Narrow the comparison scope. |
| Local settings valid | 0 | None | The settings passed validation. |
| Local settings unreadable or invalid | 1 | None | Check [settings errors](diagnostics.md#errors-without-diagnostic-codes). |
| Effective settings shown | 0 | Enabled checks, lock directories and custom managers | The local settings passed validation and were resolved with defaults. |
| Complete with changes | 0 | Complete | Review the confirmed changes. |
| Complete without changes | 0 | Complete, no rows or groups | No changes within the enabled checks. |
| Incomplete with changes | 1 | Confirmed rows or groups and diagnostics | Review those changes without totals. |
| Incomplete without confirmed changes | 1 | Diagnostics, no confirmed rows or groups | Other changes may exist. |
| Comparison failed before output | 1 | None | Inspect stderr. An empty file gives no result. |
| Invalid arguments | 2 | None | Check usage. |
| Invalid saved report | 1 | No results | Check the file and the version of vee used to show it. |
| Output write failure | 1 | Possibly truncated | Discard partial output. |

## Exit codes

| Command | Condition | stdout | stderr | Exit code |
| --- | --- | --- | --- | ---: |
| Any | Help alone | Usage once | Empty | 0 |
| `config validate` | Valid settings | `Valid .veerc.json` | Empty | 0 |
| `config validate` | Missing, unreadable or invalid settings | Empty | `Error: .veerc.json: <detail>` | 1 |
| `config show` | Valid settings | Built-in checks, selected lock directories and custom managers, or `No custom managers configured` | Empty | 0 |
| `config show` | Missing, unreadable or invalid settings | Empty | `Error: .veerc.json: <detail>` | 1 |
| `config show` | Invalid arguments | Empty | Explanation and usage | 2 |
| `config preview` | [Preview completed](commands.md#preview-custom-managers), including file-level gaps or possible overlaps | Enabled built-in checks, custom manager results and any warnings | Empty | 0 |
| `config preview` | Missing, unreadable or invalid settings, or repository discovery failure | Empty | `Error: config preview: <detail>` | 1 |
| `config preview` | Invalid arguments | Empty | Explanation and usage | 2 |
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

| Message or marker | Meaning | See also |
| --- | --- | --- |
| `No dependency changes.` | No changes within the enabled checks. For example, changing only a mise lockfile produces this result by default. | [Choose a lockfile check](dependency-coverage.md#coverage-limits) |
| `Comparison incomplete` | Some inputs could not be compared. Review any confirmed changes and check the paths on stderr. | [Incomplete comparisons](troubleshooting.md#incomplete-comparisons) |
| `Mise checks: task tools enabled, min_version <bool>, lock <mode>` | Task checks are on. |  |
| `Selected mise lock directories: <paths>` | The report includes directory selections. |  |
| `+` or `-` | A declaration appeared or disappeared. |  |
| `↑` or `↓` | Upgrade or downgrade. Both can return 0. |  |
| `= <row> (version unchanged)` or `= <row> (equal precedence)` | The declaration type changed or different version strings have equal precedence. |  |
| `? <row> (version ordering unknown)` | The values differ but vee cannot order them. | [Version ordering](comparison-rules.md#matching-and-version-ordering) |
| `1 changed requirement` or `<n> changed requirements` | Count of ordinary changes in a complete report. |  |
| `1 tool update` or `<n> tool updates` | Each grouped update counts once. | [Grouped updates](#json-output) |
| `Mise lock data unavailable.` or `Mise lock data unavailable for <path>.` | Both snapshots lack lock data for the pair. This alone does not make the report incomplete. | [Lockfile comparison](troubleshooting.md#lockfile-comparison) |
| `Incomplete mise comparison for <path>.` or `Incomplete mise comparison for <path> (<configs>).` | An incomplete pair has no confirmed grouped updates. | [Lock diagnostics](diagnostics.md#diagnostic-codes) |

## JSON output

These illustrative reports use synthetic inputs. Check `complete`, then inspect `changes` and any `miseLock.updates` or `misePairs[].updates`. Grouped updates can appear even when `changes` is empty.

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
