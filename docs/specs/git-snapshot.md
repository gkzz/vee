# Git snapshots

The staged comparison reads Git objects and the selected index. The revision comparison reads committed trees using resolved object IDs. Both comparisons operate on local Git data and make no network requests or repository changes.

## Staged snapshot

Compare HEAD with the selected Git index. A relative `GIT_INDEX_FILE` is anchored at the worktree root, including when invoked from a subdirectory. An absolute path is used as supplied. Ignore unstaged edits. Intent-to-add entries do not establish staged content. Do not inspect `go.sum` or `go.work.sum` as manifests.

Capture changed and unchanged `go.mod` and `go.work` paths and index or tree entries at ancestor paths that could obscure a manifest. Read regular manifest contents by Git object ID. Keep symlinks and gitlinks visible as non-regular entries and do not follow them. Unrelated staged paths are outside the snapshot.

Disable lazy Git fetches, optional index locks, hooks, replacement objects and inherited tracing for Git commands. Capture HEAD and relevant index entries before analysis, then capture them again before producing output. Revalidation covers manifest additions, deletions, mode changes and intent-to-add transitions. Unstaged edits do not affect it.

A changed snapshot reports `snapshot_changed_during_review` and exits 1. A failed or inconsistent second capture reports `snapshot_revalidation_failed` and exits 1. Findings refer to the initial snapshot. Changes reverted before revalidation or made afterward may not be detected.

## Manifest correspondence

Pair unchanged paths first when their module declarations agree. Pair an unmatched old and new path by exact module declaration only when that declaration occurs once in each snapshot and both paths are unmatched. This handles moves with or without dependency edits. Git rename heuristics and cross-module-path identity are outside scope.

For unpaired paths, captured inventories must establish absence before classifying an addition or removal. A symlink, gitlink or tracked ancestor entry can prevent proof of absence. If changed manifests share a module identity but cannot be paired uniquely, report an ambiguous correspondence and omit transitions for affected paths. Keep confirmed changes at unrelated paths. A pure move with unchanged dependency versions contributes no dependency changes.

Duplicate module identities remain ambiguous. A changed module identity at the same path is diagnostic. A malformed unrelated manifest does not invalidate otherwise valid comparisons when its module identity can still be established or the comparison needs no move matching.

The comparison does not change the worktree or Git index. See [staged diff](staged-diff.md) and [revision diff](revision-diff.md) for output and exit behavior.
