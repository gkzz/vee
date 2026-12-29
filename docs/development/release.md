# Release vee

A maintainer approves tagging and publication by merging the release PR into main. Resolve any release hold and review the [installation checklist in #85](https://github.com/gkzz/vee/issues/85) before merging.

## Before making changes

For a readiness check, stop after the following steps. A request to open a release PR authorizes the branch, VERSION commit and PR only. Leave merging, tagging and publication to the maintainer and GitHub Actions.

Install Make, Bash, Git and jq. The offline tests also require OpenSSH with SSH signing support. Sign in to GitHub CLI with write access to gkzz/vee. Check that the repository has the `Type: Release` label. Leave the Actions setting for creating and approving PRs disabled.

1. Run `make test-release` offline on Linux with Git and GNU coreutils. Check the GitHub account and repository with `gh auth status` and `gh repo view --json nameWithOwner`.
2. Check [VERSION on main](https://github.com/gkzz/vee/blob/main/VERSION) and the intended increment. Look for an open release PR, an existing branch or tag, and any unfinished draft. Resolve conflicts before continuing.
3. Report the proposed version and any blockers. Never print credentials.

## Open a release PR locally

Configure Git with your author identity, a verified GitHub email address and a signing key registered with GitHub. Check that your signer can prompt for a passphrase locally. Git needs HTTPS push access to gkzz/vee. Keep signing credentials on your machine.

Run `make release-pr SEMVER=patch` from the repository root. Choose `patch`, `minor` or `major`. Starting from `0.0.0`, a patch produces `v0.0.1`.

The [local script](../../utils/release/release-pr.sh) reads [VERSION](../../VERSION) from a snapshot of remote main. It generates notes from the previous tag or [the archive boundary](adr/0018-release-labels.md#first-release-boundary) for the first release. It uses a temporary Git index to sign a commit that changes only VERSION on that snapshot. It pushes the commit to a new branch such as `release/0.0.1` and opens a PR under your GitHub account. Your branch, index and working files stay untouched.

If signing fails or you cancel it, the script stops before pushing or opening a PR. Check the signer and rerun the same command. On the first push, open the PR’s **Commits** tab and confirm that the VERSION commit shows **Verified** before merging.

Before creating the branch, the script checks the release label and stops if the proposed tag already has a release or draft. After the first release, it also checks that the current version has a published release.

If preparation stops after creating the branch, inspect it before opening the PR manually or retiring the unused branch. The command never overwrites a branch.

## Review the PR

1. Review the VERSION-only diff and edit the PR body. Keep the hidden `<!-- vee-base: SHA -->` line at the top. It records the main commit used to generate the notes. Check [#115](https://github.com/gkzz/vee/issues/115) for exclusions and the migration from #108.
2. Wait for ordinary CI, including the [archive smoke test](testing.md#archive-smoke-test). Report the PR URL, version and check results. Stop here for a PR-only request.
3. If main advances, review intervening commits, refresh the notes and marker, update the branch and repeat CI and review.

## Approve and publish

Protect main with required CI and human review. Restrict merges and bypass rights to maintainers who can approve releases. Review the final title, body and labels immediately before squash merging. A body edit can change the notes without changing the commit.

The [release workflow](../../.github/workflows/release.yml) runs on PR closure against main. Only a merged same-repository PR from `release/` with `Type: Release` and without `release: exclude` qualifies. Keep the latter label off any PR you intend to publish.

Both jobs check the merge SHA and compare it with its first parent. Only VERSION may change. It must advance by one patch, minor or major step, resetting lower components to zero. Use three decimal components without leading zeros. For version X.Y.Z, use branch `release/X.Y.Z` and title and tag `vX.Y.Z`. The marker must match the first parent. Actions strips it and uses the remaining nonempty notes from the merge event. Later PR edits have no effect.

The read-only job builds and tests six archives. The publication job alone needs `contents: write`. Allow Actions to create release tags and releases. It downloads the artifact by ID and verifies the files and checksums without rebuilding. It checks the latest VERSION commit on main before tagging and again before publication. Pause other VERSION merges until publication finishes because these operations are separate. Verify the tag SHA and all seven assets afterward.

## Recover from a failed run

Pause further releases. Inspect the original event, merge SHA, latest VERSION change, tag, drafts and published releases. Never move a tag. Resolve any draft manually. If a release exists, verify it before taking further action.

For a transient failure, use **Re-run all jobs** on the original eligible run once you confirm that no draft or release exists. A retry can reuse a lightweight tag pointing to the same merge commit. Stop if the tag points elsewhere or another VERSION change supersedes the merge. A manual Test run cannot publish.

If the merge event was ineligible or invalid, editing the PR cannot repair it. Confirm that no tag, draft, release or active run exists. Restore only the previous VERSION through a reviewed PR outside `release/`. Inspect and retire the old branch, then prepare a fresh release PR and repeat review.
