# Exit codes and comparison results

Check the command status first, then the contents of any report. A successful replay cannot establish that the original command exited successfully. For a missing update, [check scope](dependency-coverage.md#troubleshoot-an-empty-report). For a failure, [find your symptom](troubleshooting.md#find-your-symptom).

## CLI output

| Command and condition | stdout | stderr | Exit |
| --- | --- | --- | ---: |
| Help at any level | Usage once | Empty | 0 |
| `diff` or `show`, complete text | Changes and totals, or `No dependency changes.` | Empty | 0 |
| `diff --json`, complete | One report with `"complete":true` and `"diagnostics":[]` | Empty | 0 |
| `diff` or `show`, incomplete text | `Comparison incomplete` and any confirmed rows, without totals | One `<path>: <message>` line per diagnostic | 1 |
| `diff --json`, incomplete | One report with `"complete":false` and diagnostics | Empty | 1 |
| `diff` failed before output | Empty | Error details | 1 |
| `show` rejected the file | Empty | `Cannot read report: <error>` | 1 |
| Invalid arguments | Empty | Explanation and usage | 2 |

A write failure can leave partial output and return 1 even for help or usage. A closed pipe can stop the process on Unix. Check the destination before using the output.

See [text, JSON and summary examples](output-formats.md).

## Action outputs

When output recording succeeds, the Action writes these lines to `$GITHUB_OUTPUT`.

```text
diff-status=<status>
show-status=<status>
```

These values describe the two commands. A skipped job or step may leave both outputs unset. A blank or missing value gives no command status. The literal `skipped` is an Action value, never a CLI exit code.

| diff-status | show-status | What can I use? | Next action |
| --- | --- | --- | --- |
| `0` | `0` | Complete results for enabled checks. | Review changes and gaps in scope. |
| `1` | `1` | A valid incomplete replay can contain confirmed rows. Replay itself may also have failed. | Check for `Comparison incomplete`, diagnostics and read or write errors before using any rows. |
| `1` | `skipped` | No replay. The comparison may have failed before writing JSON. | Start with stderr and report availability. |
| `0` | `1` | The comparison succeeded but replay failed. | Check reader compatibility and output errors. |
| `2` | `skipped` | No usable result from invalid arguments. | Check the [flags and paths](commands.md#options). |
| `skipped` | `skipped` | No command results. | Inspect [setup and launch](github-actions.md#failures-and-skipped-commands). |
| `0` | `skipped` | Comparison reported success, but replay never started. | Check for an empty file or an executable launch problem. |

A command failure fails the Action. A step with `continue-on-error` can have a successful conclusion despite a failed outcome. Check both outputs. Another step can fail the job or workflow independently.

Read any other numeric pair as the independent outcomes of the two commands. Do not infer whether a report is valid from exit codes alone. Check JSON `complete` and `diagnostics` when a report exists.

The Go runner maps a failure to start a child process to `skipped`. It reports signal termination as 128 plus the signal number. In the Bash fallback, shell launch codes 126 and 127 can appear as numeric statuses. A running program can also return those codes, so read the surrounding log. If the Action cannot write outputs, inspect the setup log directly.

## Trust the result

| Evidence | What it establishes |
| --- | --- |
| Complete report, status `0` | The enabled checks compared their in-scope inputs and found the displayed result. It makes no claim about disabled or unsupported inputs. |
| Incomplete report, status `1` | Listed changes are confirmed, but some paths could not be compared. Do not use a total or assume no other changes exist. |
| Failed diff with no report | No comparison result is available. Empty stdout or JSON cannot be treated as zero changes. |
| `skipped` output | That command did not start. If only replay was skipped, check the original comparison separately. |
| Failed summary write | The summary is unavailable. Check command outputs separately. |

For implementation contracts, see [comparison output and exit status](../specs/staged-diff.md#output-and-exit-status), [`vee show`](../specs/show.md#output-and-acceptance-checks), [Action execution](../specs/internal/actionrun/README.md), and [GitHub adapter output](../specs/internal/adapter/github/README.md).
