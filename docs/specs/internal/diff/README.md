# Diff package

`diff` compares local Go declarations for [staged](../../staged-diff.md) and [committed](../../revision-diff.md) changes. [ADR 0009](../../../adr/0009-package-boundaries.md) describes the package boundary.

[Staged](../staged/README.md) supplies two file inventories, changed paths and a function that reads content by ID. The comparison pairs manifests, reports changes to `require` directives with the owning project's Go version and records diagnostics by path. It needs no Git commands, external services or update discovery code of its own.

Both inventories and the changed paths use repository-relative Git paths with `/` separators. Before reading content, `Compare` rejects paths containing a NUL byte or an empty, `.` or `..` component. It preserves non-UTF-8 path bytes.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Comparison diagnostics](../../staged-diff.md#diagnostics) | [Identify each cause per path](../../../../internal/diff/changes.go) | [Multiple diagnostics](../../../../internal/cli/diff_test.go) |
| [Declaration comparison limits](../../staged-diff.md#acceptance-criteria) | [Manifest comparison](../../../../internal/diff/changes.go) | [Local comparison](../../../../internal/diff/changes_test.go), [staged diff](../../../../internal/cli/diff_test.go) |
| [Pair manifests and report ambiguous moves](../../git-snapshot.md#staged-review-acceptance-criteria) | [Manifest identity and pairing](../../../../internal/diff/manifests.go), [declaration comparison](../../../../internal/diff/changes.go) | [Manifest identity](../../../../internal/diff/manifests_test.go), [moves](../../../../internal/cli/manifest_test.go), [move policy](../../../../internal/cli/manifest_move_policy_test.go), [diagnostics](../../../../internal/cli/manifest_diagnostics_test.go) |
| [Read the owning project's staged `go` directive for comparison](../../go-requirements.md#review-and-acceptance) | [Read and compare manifests](../../../../internal/diff/changes.go) | [Go directives by owning manifest](../../../../internal/cli/go_requirements_test.go) |
| [Revision comparison](../../revision-diff.md) | [Compare declarations](../../../../internal/diff/changes.go) | [Offline garage-ui test](../../../../internal/cli/garage_ui_test.go) with [32 changes from the trial](../../../research/dependency-workflow.md#mixed-changes-in-garage-ui) |
