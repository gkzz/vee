# Read-only Git snapshot proposal

The current CLI resolves relative `GIT_INDEX_FILE` paths from the worktree root, including when invoked from a subdirectory. See [Git index selection](offline-vuln.md#git-index-selection).

[Git capture](../../internal/staged/git.go) · [Manifest comparison and revalidation](../../internal/staged/changes.go) · [Index tests](../../internal/cli/git_test.go)

## Proposed snapshot capture

Resolve the worktree root from the invocation directory and run all snapshot Git reads from that root. Require a worktree and preserve Git’s effective index selection before changing directories. In particular, anchor a relative `GIT_INDEX_FILE` to the original invocation directory. Use repository-relative paths throughout. This keeps manifests across the repository in scope when vee runs from a subdirectory.

Resolve HEAD to its exact commit and tree once. A verified unborn branch uses an empty baseline. Broken or unavailable objects are errors. List tree entries with `git ls-tree -r -z` and capture the active index using `git ls-files --stage -z`. Honor the index selected by Git for a partial commit or linked worktree. Read regular manifest blobs by validated object ID with `git cat-file`. Use one captured index inventory. Record the digest algorithm and list relevant paths with their modes and IDs in canonical order. Missing captured objects stop core analysis.

Capture go.mod, neighboring go.sum, go.work and go.work.sum from both sides, including nested modules. Work from the union of paths so deletions remain visible. Keep both paths for reporting and correlate manifest moves for advisory comparison as described below. Reject unmerged relevant stages and skip intent-to-add entries with a verified Git mechanism. Test that mechanism against a genuinely staged empty manifest. The report identifies the inventory it actually reviewed.

Keep symlinks and gitlinks outside manifest resolution. Record relevant non-regular paths in the captured inventory. A manifest obscured by a symlink or gitlink cannot establish absence. Where the affected scope can be identified, report unresolved requirements. Fail core analysis if the scope cannot be bounded. Avoid following local replacements in the first slice. Never use unstaged equivalents or materialize a full tree. If the provider needs files, create minimal regular input in a private directory outside the worktree. Bound the contents and clean up on cancellation.

Prefer object reads over `checkout-index`, which materializes paths and may apply checkout behavior. A temporary index with `read-tree` adds copying and linked-worktree concerns. Avoid `write-tree` on the active index because it can update the index and object store. `git archive` covers tree refs, can honor export attributes, and does not capture the staged index directly. Use local trusted Git with lazy fetch disabled and avoid hooks, filters, external diff, pager and inherited tracing. Test that the chosen environment and Git versions uphold those limits.

See [git hooks](https://git-scm.com/docs/githooks), [git diff](https://git-scm.com/docs/git-diff), and [git ls-files](https://git-scm.com/docs/git-ls-files). See also [git cat-file](https://git-scm.com/docs/git-cat-file), [git checkout-index](https://git-scm.com/docs/git-checkout-index) and the [reference hook and history](https://github.com/gkzz/dotfiles/commits/main/git/hooks/pre-commit). See [migration notes](../migration.md) for hook findings.

## Snapshot revalidation

After evaluating policy, revalidate HEAD and the relevant index inventory before emitting the final report. Do this even when the review finds no relevant changes. Reuse the resolved worktree root and effective index, including any alternate index. Apply the same bounds and canonical inventory rules as initial capture. Compare the captured HEAD commit and tree or verified unborn state. Re-enumerate all relevant index entries. Check for new manifests and deletions as well as mode, stage and intent-to-add changes. Unrelated staged files and unstaged edits are outside this check. Reuse the safe read-only Git path and avoid holding an index lock while collecting evidence.

A mismatch blocks with `snapshot_changed_during_review` and status `1`. An unreadable or inconsistent revalidation blocks with `snapshot_revalidation_failed` and status `1`. Keep findings and coverage attributed to the original snapshot and keep any earlier stop reasons. The final decision applies to the snapshot observed at revalidation. Changes reverted before the check or made after it may escape detection.

## Manifest correspondence

Pair unchanged paths first when their module declarations agree. Pair an unmatched old path and new path by exact module declaration. Do this only when the declaration appears once per snapshot and both paths are unmatched. Record both paths and the pairing basis. This handles pure moves and moves with dependency edits using the same rule. Blob equality alone cannot disambiguate duplicate manifests. Git rename heuristics and cross-module-path identity are outside the MVP.

For unpaired paths, check whether the same module declaration occurs on the other side. If same-path matches leave no candidate, check the captured inventory for absence in the unpaired scope. Treat it as an addition or removal only when the inventory proves absence. If unmatched paths on both sides share a declaration but fail the uniqueness rule, report ambiguous correspondence. Suspend transition classification for their requirements. Run eligible checks and report their observations, but the required comparison remains Unknown and blocks. A move with unchanged resolved targets requires no scan. Resolve workspace membership and replacements independently on each side. Then check whether the targets changed.

## Isolated feasibility check

On 2026-12-07, the feasibility check used Git 2.56.1 in a temporary repository with global and system config disabled. Reading by captured blob ID returned the staged go.mod version despite a later working-tree edit. A read-only cached diff distinguished intent-to-add from a deliberately staged empty file. It used `--ita-invisible-in-index`, `--no-ext-diff` and `--no-textconv`. The Git index digest matched before and after these reads. This establishes a candidate for the intent-to-add check. The production design must apply any later read to the same captured index. Verify compatibility and races with alternate indexes, unborn HEAD and split indexes.
