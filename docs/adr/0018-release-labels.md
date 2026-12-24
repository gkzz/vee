# ADR 0018. Separate automatic labeling, PR classification and release inclusion

Status — **Accepted**. See [Discussion #195](https://github.com/gkzz/vee/discussions/195#discussioncomment-20667125).

## Context

A branch prefix can suggest a category. It cannot tell us whether a change survived a refactor or revert. For example, [#108](https://github.com/gkzz/vee/pull/108) retired work that earlier PRs introduced. A mixed PR can also deserve a release note without fitting a single category.

## Decision

Make three decisions independently.

1. **Eligibility.** Record the UTC activation time in [#115](https://github.com/gkzz/vee/issues/115). Only same-repository PRs created at or after that instant qualify for automatic labeling. Reopening or updating an older PR leaves it outside automation. Review history and the gap before activation manually.
2. **Classification.** Use branch rules alone. Prefer specific dependency prefixes over general maintenance prefixes. Add at most one missing category. Preserve all existing labels. An existing `Type: …` label stops automatic classification. Flag PRs with two or more categories for review. Leave unmatched, ambiguous, mixed and sensitive changes, including security fixes, breaking changes and removals, to maintainers.
3. **Release inclusion.** A maintainer can include a PR without a category. A category alone never guarantees inclusion. The `release: exclude` label blocks both automatic classification and release inclusion, even alongside a category. Review later reverts and discarded work before preparing the preview.

Removing a category alone allows the next eligible run to restore it. Defer title matching and a persistent classification opt-out until real cases justify them.

## First release boundary

Use [`archive/review-engine-v1`](https://github.com/gkzz/vee/tree/05e33daf21ec39822a5c29083a8fb98aac8a483b) as the exclusive lower bound for the [manual review in #115](https://github.com/gkzz/vee/issues/115). The tag marks the final snapshot of the old review engine at `05e33daf21ec39822a5c29083a8fb98aac8a483b`. Skip that commit and its ancestors when assigning historical release labels and generating the changelog.

Start with [#108](https://github.com/gkzz/vee/pull/108), the next commit. Include the removal as a breaking change to explain the migration to deterministic diffs. This Git boundary does not set the activation time for automatic labeling.

## Workflow boundaries

Use an unprivileged PR trigger with `permissions: {}`. Give the separate `workflow_run` job only `contents: read` and `pull-requests: write`. Load rules from the trusted default-branch workflow revision. Never execute PR code or consume PR artifacts or caches.

Check the trigger identity, workflow path, event and successful conclusion. Require exactly one associated PR. Fetch it again and check that the PR remains open and that its repository, head SHA and branch match the run. Skip stale or ambiguous runs.

Recheck the PR and labels immediately before writing. Add only the missing label and verify the result afterward. A maintainer can still edit labels between the read and write. Report conflicts without deleting labels.

## Consequences

The second workflow adds validation work but keeps write access separate from PR execution. [Issue #115](https://github.com/gkzz/vee/issues/115) tracks implementation and verification. Test the exact activation boundary, concurrent edits, exclusions, stale runs and repeated runs. Compare the first preview by PR number with the manual review, including reverted changes.

This decision leaves the [release hold](https://github.com/gkzz/vee/issues/114) in place. Automatic labeling never authorizes publication.

## Release approval

Under the [release workflow](../release.md#approve-and-publish), a maintainer approves tagging and publication by merging the reviewed release PR. Protect main and restrict merge rights accordingly. The merge event captures the notes and labels for publication. The exclusion label still takes precedence. Resolve any hold before merging.
