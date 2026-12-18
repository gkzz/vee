# Testing strategy

Keep tests independent of network services. Use temporary Git repositories and local fixtures to verify snapshot behavior and output deterministically.

## Verification levels

| Level | Evidence |
| --- | --- |
| Unit | Dependency classification, manifest matching and diagnostic behavior for explicit inputs |
| Git integration | Real Git behavior with temporary repositories and indexes |
| CLI integration | Arguments, text and JSON output, diagnostics and exit status |

## Cases to cover

| Area | Representative cases |
| --- | --- |
| Git snapshots | Ignore unstaged edits, honor alternate indexes, handle intent-to-add, detect snapshot changes, use the merge base, and avoid fetching missing objects. Assert that comparison leaves the worktree and index unchanged. |
| Dependency changes | Additions, removals, upgrades, downgrades and existing version-order classifications. |
| Manifest correspondence | Moves, duplicate module identities, ambiguous diagnostics, symlinks and obscured paths. Keep confirmed changes from unrelated manifests when correspondence elsewhere is ambiguous. Fail on malformed changed manifests. |
| Output | Stable JSON fields, ordering, diagnostic codes, null semantics, empty arrays and exit statuses. |

Run the full suite and static checks using the [development workflow](development.md). Use `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off` to verify offline operation when dependencies are cached.
