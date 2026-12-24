# Staged package

`staged` reads HEAD, the selected Git index or resolved committed snapshots, then passes captured manifests to [`diff`](../diff/README.md). Staged comparisons revalidate the snapshot before output. Git reads do not fetch missing objects or change the index and worktree.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Revision comparison](../../revision-diff.md) | [Committed trees](../../../../internal/staged/revisions.go) | [Revision comparison](../../../../internal/cli/revision_diff_test.go), [history cases](../../../../internal/cli/revision_history_test.go) |
| [Index selection and snapshot revalidation](../../git-snapshot.md) | [Git reads](../../../../internal/staged/git.go), [capture and revalidation](../../../../internal/staged/changes.go) | [Git integration cases](../../../../internal/cli/git_test.go) |
| [Project settings](../../project-settings.md) | [Baseline settings](../../../../internal/staged/settings.go) | [Settings selection](../../../../internal/cli/settings_test.go) |
| [Mise lock scope and snapshot revalidation](../../mise-lock.md), [Git snapshots](../../git-snapshot.md) | [Selected lock paths](../../../../internal/staged/git.go), [capture and revalidation](../../../../internal/staged/changes.go), [lock comparison](../../../../internal/diff/mise_lock.go) | [CLI lock cases](../../../../internal/cli/mise_lock_test.go), [comparison cases](../../../../internal/diff/mise_lock_test.go) |
| [Staged resource limits](../../git-snapshot.md#staged-resource-limits) | [Git limits](../../../../internal/staged/limits.go) | [Boundary tests](../../../../internal/staged/limits_test.go) |
| [npm declarations](../../package-json.md) | [Implementation](../../../../internal/staged/git.go) | [CLI integration](../../../../internal/cli/package_json_test.go) |
| [mise declarations](../../mise.md) | [Git reads](../../../../internal/staged/git.go) | [Mise CLI tests](../../../../internal/cli/mise_test.go) |
