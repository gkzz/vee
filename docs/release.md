# Release vee

**Publication remains on hold.** [#114](https://github.com/gkzz/vee/issues/114) keeps vee on v0.0.x. Record explicit maintainer approval for the candidate in [#85](https://github.com/gkzz/vee/issues/85) before enabling publication. The v0.1.0 roadmap heading sets a planning goal.

A release PR keeps the version change, edited notes, CI results and merge decision together. As in [Secretlint #1868](https://github.com/secretlint/secretlint/pull/1868), merging the reviewed PR authorizes tagging and publication once the hold clears. The runner's GitHub CLI can create the branch, commit and PR without adding a PR action. The workflow refuses to update an existing branch.

## Configure GitHub

- Enable **Allow GitHub Actions to create and approve pull requests** under Actions → General. Keep the default token read-only. The preparation job needs contents and pull request writes. Only the publication job needs tag and release writes after merge. Check rules for `release/*` branches and `v*` tags. Restrict merges and workflow changes to trusted maintainers.
- Create `Type: Release`. Keep the [existing category labels and activation time](testing.md#pr-labeler). Preparation sets the release label directly. The branch classifier leaves `release/` alone.
- Leave the repository variable `RELEASE_APPROVED_TAG` unset until approval. Only a matching tag enables publication. Limit variable administration to trusted maintainers.

## Prepare and review

1. Run [Create release PR](../.github/workflows/create-release-pr.yml) on main. Choose patch, minor or major. [VERSION](../VERSION) contains X.Y.Z without a prefix. Increment the chosen component and reset lower components to zero. The initial 0.0.0 represents no release. Choose patch for v0.0.1 unless maintainers revise the version plan. The workflow assigns the requester and links the PR in the job summary.
2. Open the PR. A writer must [approve the pending workflow runs](https://docs.github.com/en/actions/concepts/security/github_token#when-github_token-triggers-workflow-runs) that the token triggers. Check that `lint` and `test (ubuntu-latest)` pass on the current branch and review the [archive smoke test](testing.md#archive-smoke-test). Use a human squash merge under the signed commit ruleset.
3. Inspect the VERSION-only change and edit the PR body. GitHub generates notes through the selected main SHA from the previous version tag. For the first release use [ADR 0018's archive boundary](adr/0018-release-labels.md#first-release-boundary). Stop if the expected boundary is missing. Compare the [categories](../.github/release.yml) and PR numbers with [#115](https://github.com/gkzz/vee/issues/115). Include the migration from #108. Remove reverted work, duplicates, release PRs and anything with `release: exclude`. Add limitations and missing changes.
4. If main advances, update the branch, inspect the new commits, revise the body and repeat checks and review. Record the candidate SHA, clean installation, quickstart and hook checks, test, vet, build, [platform evidence](https://github.com/gkzz/vee/issues/116), trial results and outstanding blockers in #85. Revisit approval after any change.
5. After explicit approval, set `RELEASE_APPROVED_TAG` to the exact title, for example `v0.0.1`. Verify the label and branch (`release/0.0.1`) and merge. A missing or mismatched variable skips publication even though merging advances VERSION. Do not merge during the hold.

[Release](../.github/workflows/release.yml) checks out the event's merge SHA. It builds and checks six archives once. The publication job downloads that run's artifact by ID and checks filenames and SHA-256 again. It resolves the tag to the merge SHA immediately before publishing with the merge event's PR body. Avoid concurrent tag or release edits because these requests are separate. A final job comments with the URL. Clear the variable, verify installation from the published version and link the result in #85.

## Recovery

- Review an open release PR instead of starting another. Closing without merging publishes nothing. For interrupted preparation, inspect the branch and PR before reopening or manually retiring an unused branch. A failed notes request creates no branch.
- If a build fails, rerun after diagnosing the cause. If tagging fails, check permissions and rules. Retry the failed jobs for the original event. A matching tag allows a retry. Stop and investigate a different SHA. Never move the tag.
- If publication fails after tagging, inspect Releases first. Retry with the same tag only if no release or draft exists. A maintainer must inspect and resolve any partial draft manually. The workflow stops on an existing draft or publication and never replaces assets.
- If only the comment fails, check for an existing comment and rerun only the failed job or post the URL manually. Avoid rerunning the publication job. If the approval gate skipped a merged PR, review the original event and get approval before rerunning it.
