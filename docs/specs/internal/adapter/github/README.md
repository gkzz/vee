# GitHub Actions summaries

The [GitHub adapter](../../../../../internal/adapter/github) formats job summaries for [#268](https://github.com/gkzz/vee/issues/268). It reads local results without Git or network access.

- Show the dependency replay as literal text. Preserve confirmed changes when comparison or replay fails. Point to the log for diagnostics, missing reports and truncated previews.
- Accept only the public output of the [pnpm experiment](../../../pnpm-roots.md). Keep the PR comparison separate from regression tests. Discard output on execution failure and suggest checking the Git diff.
- Append to the step summary. Leave CLI output, action statuses and the full log intact.

See the [adapter tests](../../../../../internal/adapter/github/summary_test.go).
