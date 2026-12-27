# GitHub Actions adapter

The [GitHub adapter](../../../../../internal/adapter/github) formats job summaries for [#268](https://github.com/gkzz/vee/issues/268). It reads local results without Git or network access.

- Show the dependency replay as literal text. Preserve confirmed changes when comparison or replay fails. Point to the log for diagnostics, missing reports and truncated previews.
- Accept only the public output of the [pnpm experiment](../../../pnpm-roots.md). Keep the PR comparison separate from regression tests. Discard output on execution failure and suggest checking the Git diff.
- Append to the step summary. Leave CLI output, action statuses and the full log intact.

See the [adapter tests](../../../../../internal/adapter/github/summary_test.go).

## Action execution

The [runner](../../../../../internal/adapter/github/cmd/runner) resolves explicit or pull request inputs, validates the executable and options, and calls [the review package](../../actionrun/README.md). It suspends workflow commands around untrusted output, restores them on exit and reports the raw comparison and replay statuses. A failed summary must preserve both statuses.

The [action tests](../../../../../internal/adapter/github/diff_action_test.go) cover source builds and supplied binaries. A caller with only a trusted vee binary can still run the action without Go. See [ADR 0016](../../../../adr/0016-vee-diff-action.md).
