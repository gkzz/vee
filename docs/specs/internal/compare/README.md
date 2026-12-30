# Compare package

[Opt-in mise lock comparison](../../mise-lock.md) — Keep grouped tool updates separate from regular declaration changes.

[`Build`](../../../../internal/compare/report.go) takes the [declaration comparison](../diff/README.md) and constructs a [report](../report/README.md). It classifies declaration changes and version ordering, sorts the changes and diagnostics, and marks the comparison incomplete when there are comparison issues. Confirmed changes remain in the report.

The [staged comparison](../../staged-diff.md) and [revision comparison](../../revision-diff.md) share these rules. The [report construction test](../../../../internal/compare/report_test.go) checks that an incomplete comparison retains confirmed changes. The [version tests](../../../../internal/compare/version_test.go) cover ordering for npm and mise. The [CLI tests](../../../../internal/cli/report_transition_test.go) cover changes across declaration types.

The internal [`BuildV6`](../../../../internal/compare/v6.go) uses the same classifications and effective options. It records enabled checks even when no declarations changed. A configuration failure that blocks lock comparison also needs a separate lock diagnostic. See the [scope and lock tests](../../../../internal/compare/v6_test.go).
