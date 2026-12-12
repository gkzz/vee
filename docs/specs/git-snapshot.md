# Git snapshot

[Git capture](../../internal/staged/git.go) · [Manifest comparison and revalidation](../../internal/staged/changes.go) · [CLI integration tests](../../internal/cli/git_test.go)

## Implemented contract

Review reads HEAD and the selected Git index for the worktree. A relative `GIT_INDEX_FILE` is anchored to the worktree root, including when vee is invoked from a subdirectory. An absolute path is used as supplied. The [offline review contract](offline-vuln.md#git-index-selection) defines this behavior.

The snapshot retains changed and unchanged `go.mod` and `go.work` paths, plus index or tree entries at their ancestor paths that could obscure a manifest. It does not inspect `go.sum` or `go.work.sum` contents as part of manifest analysis. Ordinary files at ancestor paths are retained when needed to establish manifest absence. The reader gets regular manifest contents by Git object ID and compares staged declarations with HEAD. Unstaged edits do not affect the review. Intent-to-add entries do not establish staged content. Symlinks and gitlinks at a manifest path or an ancestor remain visible as non-regular entries, so the review can report unsupported or ambiguous scope without following them. Unrelated staged paths are outside the snapshot.

The reader disables lazy Git fetches, optional index locks, hooks, replacement objects, and inherited tracing for its Git commands. It captures HEAD and the relevant index entries before analysis, then compares a second capture after evaluation and before producing the final report.

## Snapshot revalidation

Revalidation checks HEAD and the relevant index inventory, including manifest additions, deletions, mode changes, and transitions from intent-to-add to staged content. It uses the same worktree and selected index as the initial capture. Unstaged edits leave the snapshot unchanged. Among staged files, only manifests and entries at their ancestor paths affect this check.

A changed snapshot returns `snapshot_changed_during_review` with status `1`. A failed or inconsistent second capture returns `snapshot_revalidation_failed` with status `1`. Findings remain attributed to the initial snapshot. The decision applies to the snapshot observed at revalidation. Changes reverted before the second capture or made afterward may escape detection.

## Manifest correspondence

Pair unchanged paths first when their module declarations agree. Pair an unmatched old and new path by exact module declaration only when that declaration occurs once per snapshot and both paths are unmatched. Record both paths and the pairing basis. This supports pure moves and moves with dependency edits. Git rename heuristics and cross-module-path identity are outside the implemented scope.

For unpaired paths, the captured inventories must establish absence before a path is treated as an addition or removal. A symlink, gitlink, or tracked ancestor entry can prevent that proof. When unmatched changed manifests share a module identity but cannot be paired uniquely or their absence cannot be established, the review reports an ambiguous move. Eligible observations remain visible, while transition classification is suspended and the required review blocks. A move with unchanged dependency versions needs no dependency comparison.

### Staged review acceptance criteria

The implemented move and review behavior is covered by the [staged package specification](internal/staged/README.md), [CLI contract](offline-vuln.md), and [Go requirements contract](go-requirements.md).

- Stage an unrelated regular file, symlink, or gitlink after the first capture and verify that the index fingerprint and decision stay the same. Verify that editing a staged `go.mod`, adding a `go.work`, or staging a symlink or gitlink that obscures a manifest after capture blocks with `snapshot_changed_during_review` and status 1.
- Pair moves only between regular changed paths whose absence on the opposite side is visible. Check identity uniqueness across regular manifests in both snapshots, including unchanged paths. A module declaration change at the same path remains unsupported.
- Review independent additions and removals separately. A unique move reports its old path, new path, module declaration, and pairing basis. JSON lists these moves in `manifest_moves` with `before_path`, `after_path`, `module`, and `basis`. A pure move produces no dependency checks. A move in a workspace is unsupported because the move can change workspace applicability. A move with a version edit compares both versions and uses the destination manifest's staged `go` directive.
- Ambiguous correspondence blocks with status 3. Keep eligible vulnerability observations for affected paths without classifying advisory transitions. Checks at unrelated paths keep their own results. A symlink or gitlink at or above a manifest path cannot establish absence. A tracked regular file at a parent path in the opposite snapshot also blocks correspondence. For unchanged manifests, count module declarations independently of dependency directives. An identity that cannot be established blocks candidate moves without suppressing unrelated checks. Unreadable Git blobs and invalid changed manifests are execution errors.
- Report ambiguous move candidates even when they have no dependencies. Text and JSON identify the module, candidate paths, and causes. JSON includes a `manifest_conflicts` entry with `before_paths`, `after_paths`, and `causes`. Each cause lists relevant paths by snapshot. Reasons include `duplicate_module_identity`, `unknown_module_identity`, and `manifest_absence_unverified`. The last reason lists files or directories that obscure candidate paths. The review reason is `unsupported_manifest_correspondence`.
- For affected requirements eligible for vulnerability checks, show evidence issues in text and in the optional JSON field `evidence_reason`. Use existing availability or freshness reasons, or `observation_missing` when fresh evidence has no exact observation. Omit this field when fresh evidence covers all declared versions. Keep available findings from fresh evidence and leave the comparison Unknown with exit status 3.
- Read captured Git blobs and preserve the index and worktree when correspondence blocks.

### Staged review verification

With Git 2.56.1 and Go 1.27.4, the independent addition and removal regression reproduced a status 3 block before the implementation. The full Go test suite passed afterward with Go 1.26.0 and Go 1.27.4. Temporary-repository tests also passed for a pure move, a move with a dependency upgrade, a duplicate declaration at an unchanged path, and staged symlinks at and above a candidate path. The tests confirm that a pure move needs no evidence, the move uses the destination's staged Go directive, unrelated checks keep their results, and the Git index and unstaged manifest remain unchanged. The tests use local fixture evidence.

Follow-up CLI regressions reproduced missing baseline observations for symlinks and an execution error from an unchanged manifest with an invalid dependency directive. After the fix, eligible observations remain visible when a symlink blocks a move. An invalid dependency declaration in an unchanged manifest leaves a readable module identity usable. An ambiguous identity blocks candidate moves while the review still reports findings at unrelated paths.

A regular file at an ancestor path initially let both file-to-directory and directory-to-file moves return status 0. The regression tests now verify status 3 and identify the blocking file in its snapshot. An intent-to-add ancestor and unrelated staged files leave the review and index fingerprint unchanged.

The [revalidation scope test](../../internal/cli/git_test.go) stages each change after the first capture in a temporary repository. With Git 2.56.1 and Go 1.26.0, the three unrelated paths leave the report allowed with the same index identity. The four relevant changes block with status 1 and preserve the original reported dependency changes. The ancestor cases stage the manifest deletion before capture, so the later addition of the blocker is the only index change.

## Deferred design

The following items describe the broader MVP proposal and are not current implementation guarantees:

- Capture `go.sum` and `go.work.sum` alongside `go.mod` and `go.work`.
- Resolve workspace membership and replacements independently on each side, then compare affected targets across manifests.
- Record a canonical inventory with digest algorithm, modes, object IDs, and full reporting provenance. The current report exposes HEAD and a SHA-256 identity for its relevant index entries.
- Generate bounded provider inputs in a private directory outside the worktree if a future provider requires files.

An earlier proposal in this document said to anchor a relative `GIT_INDEX_FILE` to the invocation directory. That proposal is superseded. The implemented behavior and current contract anchor it to the worktree root.

## Isolated feasibility check

On 2026-12-07, a feasibility check used Git 2.56.1 in a temporary repository with global and system config disabled. Reading by captured blob ID returned the staged `go.mod` version despite a later working-tree edit. A read-only cached diff distinguished intent-to-add from a deliberately staged empty file. It used `--ita-invisible-in-index`, `--no-ext-diff`, and `--no-textconv`. The Git index digest matched before and after these reads. This established a candidate mechanism for intent-to-add detection. Production behavior was subsequently implemented and is described in the contract above. Automated tests cover alternate-index selection and detect an index change during review. The historical feasibility check did not cover unborn HEAD or split indexes.
