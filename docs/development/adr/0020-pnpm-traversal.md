# Share pnpm research traversal in Go

**Accepted** in [Discussion #248](https://github.com/gkzz/vee/discussions/248#discussioncomment-20772692).

The experimental Action and local trials follow the same snapshot references.
Maintaining independent walkers risks different answers for cycles, peer contexts
and ambiguous edges. The [baseline](../../../research/pnpm/testdata/traversal/README.md)
also records a deliberate difference. A removed path makes public coverage
partial, while a private report can identify the path.

Use one Go parser and bounded traversal inside research/pnpm. Keep history and
matched graph comparisons in Go where possible. Build the private entry point
separately so the Action only renders coverage and optional counts. Private
reports include paths, diagnostics and the [research dependency digest](https://github.com/gkzz/vee/pull/246).
This requires a Go build for local trials.

Moving everything to Go would require reproducing npm range and JSON5 semantics.
Keep node-semver and json5 for those tasks. Use the JavaScript walker as a
test reference until parity checks and repository replays are complete.

This decision leaves multi-package inputs, files with more than one YAML document and
[product adoption](https://github.com/gkzz/vee/issues/244) for separate decisions.
