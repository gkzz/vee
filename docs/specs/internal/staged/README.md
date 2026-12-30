# Staged package

[Project settings](../../project-settings.md) — Read the selected baseline blob only when `--config` or `--config-path` is present. [Mise lock comparison](../../mise-lock.md) — Capture and revalidate only the lock paths selected by the caller. Use the same directory selection from the comparison plan when checking for missing directories during revalidation.

`staged` reads HEAD, the selected Git index or resolved committed snapshots, then passes captured manifests to [`diff`](../diff/README.md). Staged comparisons revalidate the snapshot before output. With `--config`, use the optional root `.veerc.json`. With `--config-path`, require the selected regular Git blob. Read it from HEAD for staged comparisons or the merge base for revisions and apply the same options to both sides. Reject paths that are absolute, non-canonical, or traverse outside the repository. Git reads do not fetch missing objects or change the index and worktree.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Revision comparison](../../revision-diff.md) | [Committed trees](../../../../internal/staged/revisions.go) | [Revision comparison](../../../../internal/cli/revision_diff_test.go), [history cases](../../../../internal/cli/revision_history_test.go) |
| [Index selection and snapshot revalidation](../../git-snapshot.md) | [Git reads](../../../../internal/staged/git.go), [capture and revalidation](../../../../internal/staged/changes.go) | [Git integration cases](../../../../internal/cli/git_test.go) |
| [Staged resource limits](../../git-snapshot.md#staged-resource-limits) | [Git limits](../../../../internal/staged/limits.go) | [Boundary tests](../../../../internal/staged/limits_test.go) |
| [npm declarations](../../package-json.md) | [Implementation](../../../../internal/staged/git.go) | [CLI integration](../../../../internal/cli/package_json_test.go) |
| [mise declarations](../../mise.md) | [Git reads](../../../../internal/staged/git.go) | [Mise CLI tests](../../../../internal/cli/mise_test.go) |
