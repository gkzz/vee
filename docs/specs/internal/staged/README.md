# Staged package

`staged` captures HEAD and the selected Git index or resolves two committed snapshots. It passes local inputs to [diff](../diff/README.md) and revalidates staged snapshots before reporting. Its acquisition destination check protects Git inputs and the worktree before [cli](../cli/README.md) writes evidence.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Revision comparison](../../revision-diff.md) | [Compare revisions](../../../../internal/staged/revisions.go) | [Revision diff](../../../../internal/cli/revision_diff_test.go), [history failures](../../../../internal/cli/revision_history_test.go) |
| [Git index selection](../../offline-vuln.md#git-index-selection) and [snapshot revalidation](../../git-snapshot.md#snapshot-revalidation) | [Git reads and snapshot capture](../../../../internal/staged/git.go), [change extraction and revalidation](../../../../internal/staged/changes.go) | [Alternate index and revalidation](../../../../internal/cli/git_test.go), [staged scope](../../../../internal/cli/cli_test.go) |
| [Protect acquisition destinations](../../go-requirements.md#acquisition-and-acceptance) | [Destination check](../../../../internal/staged/output.go) | [Output protection](../../../../internal/cli/go_acquisition_test.go) |
