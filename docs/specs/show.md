# Display a saved JSON report

**Approved** · [Discussion #135](https://github.com/gkzz/vee/discussions/135#discussioncomment-20561830)

## Read a saved report

Save a comparison as JSON. Later, display it offline from a file or standard input without a checkout. Both forms use only the saved report, as required by [ADR 0014](../development/adr/0014-report-consumers.md).

```sh
vee diff origin/main...HEAD --json > report.json
vee show report.json
vee show - < report.json
```

In CI, capture the [original exit status](staged-diff.md#output-and-exit-status) of `vee diff` before replay. A failed comparison may leave the file empty. Replay cannot recover the original status.

## Input

- Require one path or an explicit `-` for standard input. Missing arguments must never cause a read. Follow the [CLI conventions](cli.md) for help and usage errors.
- Enforce a 32 MiB limit (33,554,432 bytes) while reading either source, including whitespace. Accept a valid report at the limit. Reject one byte more and include the limit in the error.
- The initial limit covers the [17.10 MiB test report](https://github.com/gkzz/vee/discussions/135). Larger valid reports can exceed it. Revisit it using real CI reports.

## Validation

Check the entire [JSON v1 report](staged-diff.md#json-v1), [grouped JSON v2 report](mise-lock.md#saved-reports-and-acceptance-checks), [JSON v3 report](mise-lock.md#json-v3), [JSON v4 report](mise-lock.md#explicit-directories) or [JSON v5 report](#json-v5-replay) before writing to stdout.

- Require one UTF-8 JSON object with `schemaVersion` 1, 2, 3, 4 or 5. Allow trailing whitespace. Reject duplicate keys at any depth, missing required fields, wrong types and extra data.
- Reject unpaired UTF-16 surrogate escapes before decoding. Preserve valid pairs and literal backslashes.
- Check managers, declaration types, change labels and required nulls. Accept [mise minimum requirements](mise.md#minimum-required-mise-version) alongside existing v1 reports. Keep empty version strings. Require `complete` to be true exactly when the diagnostics array is empty.
- Ignore unknown fields and accept new diagnostic codes. In v3 and v4, reject the legacy `miseLock` field alongside `misePairs`. Preserve order and recorded classifications. Never interpret diagnostic messages or repeat the comparison.
- Escape control characters in displayed data. Never open paths inside the report, access Git or the network, or write to `GITHUB_STEP_SUMMARY`.

## Explicit directory replay

[Discussion #275](https://github.com/gkzz/vee/discussions/275#discussioncomment-20795648) approved a new report version for [selected mise directories](mise-lock.md#explicit-directories). For v4, check the recorded scope before output. Reject missing, duplicate, unordered or unsafe directories and pairs outside the recorded scope. Reject a missing directory if a pair, change or diagnostic proves that a file existed beneath it. Unknown codes and unverified absence do not prove existence. Replay selected directories even when no pair changed. Preserve diagnostics and confirmed changes without consulting Git or project settings. Keep the validation rules for versions 1 through 3 unchanged.

## JSON v5 replay

Accept version 5 for [task comparison](mise-task-tools.md). Keep versions 1 through 4 unchanged. Apply the same input limits, JSON integrity checks and output rules. Check the entire [v5 payload](mise-task-tools.md#json-v5), including scope, task identities and [diagnostics](mise-task-tools.md#diagnostic-consistency), before rendering.

Show enabled checks even for empty results. Preserve task identities, grouped updates and confirmed changes. On incomplete input, replay diagnostics in order and omit the total. For invalid reports, identify the failed check on stderr and leave stdout empty. Both cases exit 1. Match direct output from file and stdin without Git or network access.

## Output and acceptance checks

Compare both input methods with the original text output for every supported manager and declaration type. Include empty results. Test outside a repository with Git unavailable.

| Case | stdout | stderr | Exit |
| --- | --- | --- | ---: |
| Complete | Default diff text | Empty | 0 |
| Incomplete | Incomplete label and confirmed changes | Diagnostics in report order | 1 |
| Read or validation failure, including malformed input near EOF | Empty | Error | 1 |
| Invalid arguments | Empty | Error and usage once | 2 |
| Help | Help once | Empty | 0 |

A write error returned to `vee show` results in exit code 1 and can leave partial output. On Unix, if stdout or stderr is a closed pipe, `SIGPIPE` can end the process before it returns an exit code.

CI must preserve the original comparison status. Check `complete` in a valid report to identify incomplete comparisons.
