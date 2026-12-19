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

## npm comparison trials

For [Discussion #117](https://github.com/gkzz/vee/discussions/117), a local Linux amd64 build used Go 1.26.0 and Git 2.56.1. Temporary repositories replayed the relevant files from dotfiles PRs. Staged and revision comparisons produced matching text and JSON reports. Each exited 0 with a complete comparison.

| PR | Base and head | Result |
| --- | --- | --- |
| [dotfiles #100](https://github.com/gkzz/dotfiles/pull/100/files) | `79466bb` to `fba0591` | One textlint upgrade from 15.8.0 to 16.1.4 |
| [dotfiles #103](https://github.com/gkzz/dotfiles/pull/103/files) | `a33602f` to `d0b9eb7` | One textlint-rule-preset-ja-technical-writing upgrade from 12.0.2 to 12.1.0 |
| [dotfiles #104](https://github.com/gkzz/dotfiles/pull/104/files) | `79466bb` to `dcdbff6` | No declaration changes. The pnpm override did not change `package.json`. |

A separate clone of vee at `29b7911` simulated the textlint update from [Dashboard #8](https://github.com/gkzz/vee/issues/8). Both modes reported the same upgrade in `devDependencies`. A live Renovate PR review remains open.
