# Local comparison and update discovery inventory

The first example in [PR #87](https://github.com/gkzz/vee/pull/87) asks whether a staged Go upgrade also lowers another dependency. vee already reads the old and new declarations from Git. Answering that question requires no Dashboard, registry credentials, advisory database or freshness policy.

This inventory records a source inspection of [vee at 713fb1c](https://github.com/gkzz/vee/tree/713fb1cfd49413a48e60a0cd16c9301ffd35e5a9) and [renodash at 7146b1f](https://github.com/gkzz/renodash/tree/7146b1fc3d2b698532980db8c8ec9275eee08769). The command examples in PR #87 describe future work. The [migration notes](../migration.md) cover the earlier staged review design.

## What can a local comparison use today?

| Question | Existing code | Limit |
| --- | --- | --- |
| Which versions changed? | [ReadChanges](../../internal/staged/changes.go) captures HEAD and the index. Each requirement change includes the manifest path, module, old version and new version. | The reader selects its own snapshots. It has no arguments for two arbitrary commits. |
| Did a manifest move? | [Manifest matching](../../internal/staged/manifests.go) uses module identity. The result distinguishes moves from conflicts. | Reading only the requirement rows can hide conflicts and unsupported inputs. An empty list alone cannot establish that nothing changed. |
| Which direction did the version move? | [classifyVersionChange](../../internal/review/version_metadata.go) handles additions, removals and Go semantic version ordering. | The classifier assumes valid inputs and labels equal precedence as unchanged. Different strings can have equal precedence or no reliable ordering. |
| Does the project pass review? | [Run](../../internal/review/review.go) builds a policy report around staged changes and evidence. | The [review exit status](../specs/cli.md#default-policy-and-exit-status) answers a separate question from which declarations changed. |

The staged example can start with `staged.ReadChanges`. The [review flow](../../internal/review/review.go) uses `prepareChanges` to flag unsupported module and version pairs before classification. A local diff can show both strings even when it cannot determine their order. A declaration alone cannot establish which version a build selects.

Before returning the report, `vee review` calls `RevalidationIssue` to check HEAD and relevant index entries against the captured snapshot. A standalone diff could reuse that check. How to report a changed snapshot remains open.

The [version tests](../../internal/review/version_metadata_test.go) and [manifest tests](../../internal/staged/manifests_test.go) provide examples for checking the existing behavior. Neither suite demonstrates a standalone diff command.

## What would a pull request add?

| Step | Evidence in renodash | Gap for vee |
| --- | --- | --- |
| Locate the Dashboard | The [issue client](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/github/issue.go) reads a numbered issue. | Starting with a repository alone leaves the issue number unknown. |
| Find PR links | The [parser tests](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/dashboard/parser_test.go) cover open PR controls and unknown controls. | A checkbox need not represent an open PR. Parsing the issue does not confirm current PR state. |
| Inspect checks | The [GraphQL client](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/github/pr.go) reads PR state, matches check results to the PR head, and rejects head changes across pages, repeated cursors and malformed check data. | A failed check identifies what to investigate. It cannot establish which dependency caused the failure. |
| Compare revisions | [Resolve](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/updatetarget/resolve.go) expects a repository, PR number, full base and head commit IDs and file snapshots. | The query can return a base branch name but omits the base commit ID. A branch can move between requests. |

The two GitHub clients also serve different purposes. vee's [repository lookup](../../internal/github/repository.go) checks public visibility and assumes the caller has permission for the request. That check grants no permission to read issues or PRs.

The main open question for PR comparison is which two commits to inspect. A comparison against the tip of the base branch can include changes made there since the branches diverged. A comparison from their merge base isolates changes on the PR side. Both require local Git objects that a checkout may lack.
