# Staged package

`staged` reads HEAD and the selected Git index and returns changed Go declarations, manifest correspondence, and information for revalidating the snapshot. Its acquisition destination check protects Git inputs and the worktree before [`cli`](../cli/README.md) writes evidence.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Revision comparison](../../revision-diff.md) | [Compare revisions](../../../../internal/staged/revisions.go) | [Revision diff](../../../../internal/cli/revision_diff_test.go), [history failures](../../../../internal/cli/revision_history_test.go) |
| [Comparison diagnostics](../../staged-diff.md#diagnostics) | [Identify each cause per path](../../../../internal/staged/changes.go) | [Multiple diagnostics](../../../../internal/cli/diff_test.go) |
| [Declaration comparison limits](../../staged-diff.md#acceptance-criteria) | [Manifest comparison](../../../../internal/staged/changes.go) | [Staged diff](../../../../internal/cli/diff_test.go) |
| [Git index selection](../../offline-vuln.md#git-index-selection) and [snapshot revalidation](../../git-snapshot.md#snapshot-revalidation) | [Git reads and snapshot capture](../../../../internal/staged/git.go), [change extraction and revalidation](../../../../internal/staged/changes.go) | [Alternate index and revalidation](../../../../internal/cli/git_test.go), [staged scope](../../../../internal/cli/cli_test.go) |
| [Pair manifests and report ambiguous moves](../../git-snapshot.md#staged-review-acceptance-criteria) | [Manifest identity and pairing](../../../../internal/staged/manifests.go), [declaration comparison](../../../../internal/staged/changes.go) | [Manifest identity](../../../../internal/staged/manifests_test.go), [moves](../../../../internal/cli/manifest_test.go), [move policy](../../../../internal/cli/manifest_move_policy_test.go), [diagnostics](../../../../internal/cli/manifest_diagnostics_test.go) |
| [Read the owning project's staged `go` directive for comparison](../../go-requirements.md#review-and-acceptance) | [Read and compare manifests](../../../../internal/staged/changes.go) | [Go directives by owning manifest](../../../../internal/cli/go_requirements_test.go) |
| [Protect acquisition destinations](../../go-requirements.md#acquisition-and-acceptance) | [Destination check](../../../../internal/staged/output.go) | [Output protection](../../../../internal/cli/go_acquisition_test.go) |
