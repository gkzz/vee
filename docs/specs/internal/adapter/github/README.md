# GitHub Actions adapter

The [GitHub adapter](../../../../../internal/adapter/github) formats job summaries for [#268](https://github.com/gkzz/vee/issues/268). It reads local results without Git or network access. For workflow setup, inputs, permissions and caller-visible outputs, see the [GitHub Actions guide](../../../../usage/github-actions.md).

- Show the dependency replay as literal text. Preserve confirmed changes when comparison or replay fails. Point to the log for diagnostics, missing reports and truncated previews.
- Accept only the public output of the [pnpm experiment](../../../pnpm-roots.md). Keep the PR comparison separate from regression tests. Discard output on execution failure and suggest checking the Git diff.
- Append to the step summary. Leave CLI output, action statuses and the full log intact.
- Preserve the replay formatter’s match loss warning beside its finding exactly once. Never insert diagnostic messages from the saved report into the replay.

See the [adapter tests](../../../../../internal/adapter/github/summary_test.go).

<a name="action-execution"></a>

## Action execution contract

The [runner](../../../../../internal/adapter/github/cmd/runner) resolves explicit or pull request inputs, validates the executable and options, and calls [the review package](../../actionrun/README.md). It suspends workflow commands around untrusted output, restores them on exit and reports the raw comparison and replay statuses. A failed summary must preserve both statuses.

Both paths enable [task comparison](../../../mise-task-tools.md) only with `mise-task-tools: 'true'`. The default is `false`. Pass `--mise-task-tools` when enabled. Use the saved v5 scope for summary checks, including empty reports. The saved-report reader accepts versions 1–5. Tests can use the v6 reader to check job-summary formatting before [the migration checks](../../../report-scope-v6.md#migration-checks) pass. This leaves `vee show` and the report writer on v1–v5.

Both paths accept either `mise-lock` or `mise-lock-expanded`. Only expanded mode accepts `mise-lock-dirs`. Pass each line as a separate `--mise-lock-dir` argument in input order. Quote or escape directory arguments in the comparison log so spaces and control characters cannot obscure their boundaries. Accept LF or CRLF and an optional final newline. Reject blank lines. Preserve a final bare carriage return for the CLI to reject. The CLI validates and normalizes the paths.

Both execution paths pass the optional `config-path` input to `vee diff --config-path` as one literal argument. An empty input skips project settings. The CLI validates the repository-relative path and reads its baseline snapshot. Per-check Action inputs only add their flags when set to `true`. A value of `false` leaves project settings unchanged.

For empty comparisons, use the recorded scope in both the log and job summary. When the report lacks scope, an explicit `mise-min-version: 'true'` still confirms the check ran. With `config-path` and a false input, omit the check status because the settings may have enabled it.

If either path rejects the commit IDs, vee executable or mise flags, the action fails before running vee. It reports `skipped` for both `diff-status` and `show-status`.

The action rejects a missing or empty internal runner. If the runner cannot start or temporary directory creation fails, the action fails and reports `skipped` for both commands.

After validation, the Go runner reports `skipped` if the operating system cannot start vee. The Bash fallback preserves the shell status for a failed launch, such as 126 or 127. A running CLI can return those same codes, so callers cannot infer a launch failure from the number alone.

The [action tests](../../../../../internal/adapter/github/diff_action_test.go) cover source builds and supplied binaries. The [GitHub Actions guide](../../../../usage/github-actions.md#choosing-the-vee-executable) describes these caller choices. See [ADR 0016](../../../../development/adr/0016-vee-diff-action.md).

## External job summaries

The public input and trust considerations for job summaries are documented in the [GitHub Actions guide](../../../../usage/github-actions.md#results-and-job-summaries). Internally, the Go runner includes the writer in its own build. Without a requested input or a supplied writer, keep the comparison in the log only.

An absolute path to a trusted executable file in `VEE_GITHUB_SUMMARY` takes precedence and opts in even without the input. The Bash path with only `vee-path` requires this writer and never invokes Go. See the [caller-facing summary instructions](../../../../usage/github-actions.md#results-and-job-summaries).

Reject relative paths, bare commands and paths other than executable regular files. A bad writer produces the same warning as a failed writer. Never search PATH or switch to the built-in formatter after explicit selection.

Append to existing content. Suppress writer stdout, stderr and shell notices when a signal stops the writer. If a requested writer fails or the Bash path lacks one, print only `Summary unavailable.` for that failure. Skip writing outside Actions when `GITHUB_STEP_SUMMARY` is absent. Preserve the comparison outcome and both output statuses.

Pass replay text on stdin, the temporary JSON path in `VEE_REVIEW_REPORT` and the `min_version` setting in `MISE_MIN_VERSION`. The Go runner limits stdin to 128 KiB plus one byte. Append Markdown to `GITHUB_STEP_SUMMARY`. Keep diagnostics in the log.

Pass `diff 0` for success and `diff 1` for any failure, including a failed Git range check. Keep the original action exit code. When `job-summary` is true, append one fixed notice if input validation, temporary directory creation, runner build or launch fails. Do not invoke a writer for this notice. Never include setup logs in the notice.

## Empty reviews

For [#299](https://github.com/gkzz/vee/issues/299), use the same scope and diagnostic guidance in the guarded action log and the job summary. The log uses plain text and preserves the full replay, including selected directories and totals, exactly once. The Go runner adds context even when summaries are off. The Bash path can receive public context from a compatible summary writer. Without that context, point to the command flags and replay without inferring a result. Keep writer stdout and stderr private.

For [#202](https://github.com/gkzz/vee/issues/202#issuecomment-8112695945), explain the scope of a zero-change result in the job summary. Preserve the literal replay and the original command statuses.

- Use the validated saved report. Count both regular changes and grouped mise updates in every schema with lock checks. Missing output or invalid data cannot establish zero changes.
- For v6 replay context, use the validated explicit enabled checks and count each update in `groups` once. Never infer task checks from the presence of `scope`. Keep workflow-step and Dockerfile base-image checks in the enabled-check list and preserve their report rows in the literal replay.
- Read the report once per formatter process. Use the same checked result for the log and summary. An external writer reads the file independently.
- If the saved report is missing or invalid, label any replay as unverified before the preview. Point readers to the log for diagnostics even when both commands succeed.
- For a complete comparison, limit the finding to enabled checks. Explain which package.json sections and mise locks are in scope. Keep unavailable lock data visible.
- Show whether the action enabled `--mise-min-version`. Omit this detail if the setting is missing or invalid. The schema version cannot establish this setting.
- For an incomplete comparison with no confirmed changes, direct reviewers to diagnostics. Never imply a total, an unsupported change or merge safety.

## pnpm research regression summary

For [#243](https://github.com/gkzz/vee/issues/243), report the four offline checks separately from the live Renovate comparison. Show each step outcome and name the failed step to inspect. Report success only when all four checks pass. Distinguish skipped, cancelled and unknown outcomes. If no checks ran, direct reviewers to setup.

Use fixed labels and status text. Never copy logs, dependency names, counts or arbitrary input into this summary. Writing the summary must preserve the job result.

If mise or the Go writer fails, Bash appends a fixed message directing reviewers to the setup and test logs. If the summary file is also unavailable, keep the warning in the job log.

## Candidate verification

The [composite Action smoke test](../../../../../.github/workflows/test.yml) uses [isolated commits and test binaries](../../../../../.github/scripts/candidate-action.sh) to verify the [custom replay contract](../../../show.md#custom-manager-replay). Require the built-in finding and both overlapping custom results in the log and job summary. Render the manager name as literal text. Exclude the pattern and source line from both outputs.

Run the Test workflow manually to include empty and incomplete reports, match loss, file deletion, rejected settings and workflow and Dockerfile changes. The [verification script](../../../../../.github/scripts/check-candidate.sh) checks both Action outputs, the log and the job summary.

The candidate runner selects the v6 reader in a test executable. The distributed runner keeps its public reader until the coordinated cutover.
