# Git snapshots

The staged comparison reads Git objects and the selected index. The revision comparison reads committed trees using resolved object IDs. Both comparisons operate on local Git data and make no network requests or repository changes.

## Staged snapshot

Compare HEAD with the selected Git index. A relative `GIT_INDEX_FILE` is anchored at the worktree root, including when invoked from a subdirectory. An absolute path is used as supplied. Ignore unstaged edits. Intent-to-add entries do not establish staged content. Do not inspect `go.sum` or `go.work.sum` as manifests.

Capture changed and unchanged `go.mod`, `go.work`, [`package.json`](package-json.md) and [mise manifest](mise.md) paths, plus index or tree entries at ancestor paths that could obscure a manifest. Read regular manifest contents by Git object ID. With either settings option, settings reads use the selected baseline and stay within the limits defined in [project settings](project-settings.md). Keep symlinks and gitlinks visible as non-regular entries and do not follow them. When [mise lock grouping](mise-lock.md) is enabled, capture and revalidate each in-scope lockfile. For [explicit directories](mise-lock.md#explicit-directories), check tracked path prefixes before filtering the inventory. Revalidate missing selections even when no manifest changed. With [project settings](project-settings.md) enabled, read the selected settings blob from HEAD before filtering paths. Its bytes count toward the existing staged manifest budget. Unrelated staged paths are outside the snapshot.

Disable lazy Git fetches, optional index locks, hooks, replacement objects and inherited tracing for Git commands. Capture HEAD and relevant index entries before analysis, then capture them again before producing output. Revalidation covers manifest additions, deletions, mode changes and intent-to-add transitions. Unstaged edits do not affect it.

A changed snapshot reports `snapshot_changed_during_review` and exits 1. A failed or inconsistent second capture reports `snapshot_revalidation_failed` and exits 1. Findings refer to the initial snapshot. Changes reverted before revalidation or made afterward may not be detected.

## Staged resource limits

**Approved** in [Discussion #112](https://github.com/gkzz/vee/discussions/112) for `vee diff --staged` only.

Repository discovery, capture, comparison and final revalidation share a 10-second deadline. An earlier caller deadline wins. Check cancellation between operations and before releasing the report. The deadline cannot interrupt CPU-bound parsing or a blocked terminal write.

| Input | Inclusive limit |
| --- | --- |
| Git stdout | 64 MiB across all commands, including both captures and fallback attempts |
| Manifest blobs | 1 MiB per read and 8 MiB combined, including move detection. These bytes also count toward Git stdout. |
| Git stderr | 64 KiB per command |

On the first excess byte, cancel the command and discard its output. Bound the wait for inherited pipes and reap Git. On Linux and macOS, stop helpers in Git’s process group on cancellation, overflow or a pipe timeout. Timeout, cancellation and overflow must bypass unborn-HEAD recovery. Leave stdout empty in both formats, exit 1 and identify the phase, operation and applicable limit on stderr. Keep `snapshot_revalidation_failed` for revalidation failures. Never compare truncated input.

## Manifest correspondence

For [package.json](package-json.md) and [mise](mise.md), match files by path before [matching declarations](staged-diff.md#how-vee-matches-declarations). A file move removes the old entries and adds the new ones. The following module identity rules apply only to Go.

Pair unchanged paths first when their module declarations agree. Pair an unmatched old and new path by exact module declaration only when that declaration occurs once in each snapshot and both paths are unmatched. This handles moves with or without dependency edits. Git rename heuristics and cross-module-path identity are outside scope.

For unpaired paths, captured inventories must establish absence before classifying an addition or removal. A symlink, gitlink or tracked ancestor entry can prevent proof of absence. If changed manifests share a module identity but cannot be paired uniquely, report an ambiguous correspondence and omit transitions for affected paths. Keep confirmed changes at unrelated paths. A pure move with unchanged dependency versions contributes no dependency changes.

Duplicate module identities remain ambiguous. A changed module identity at the same path is diagnostic. A malformed unrelated manifest does not invalidate otherwise valid comparisons when its module identity can still be established or the comparison needs no move matching.

The comparison does not change the worktree or Git index. See [staged diff](staged-diff.md) and [revision diff](revision-diff.md) for output and exit behavior.
