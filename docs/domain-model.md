# Domain model

<a id="domain-model-proposal"></a>

A review asks what changed, what the evidence establishes and whether policy allows the commit.

## What changed?

A [snapshot](specs/git-snapshot.md) supplies the baseline from HEAD and the staged state from the Git index. A **declaration change** belongs to a manifest and a module path. The same module upgrade in two manifests produces two changes, even when both use the same observations.

An added dependency has no previous declaration. If vee cannot read or parse a required manifest, it stops the review.

## What does the evidence establish?

| Concept | Question | Example |
| --- | --- | --- |
| Evidence | What did a source report? | OSV returned an advisory for the staged version. |
| Coverage | Which required lookups completed? | The staged lookup succeeded but the baseline lookup failed. |
| Comparison | What can we infer from both sides? | The advisory appears in the staged result. Whether it is new remains unknown. |

A completed lookup with no matches differs from a missing observation. See the [evidence rules](specs/evidence.md#vulnerability-observations-and-comparisons) and [OSV comparison rules](specs/online-osv.md#compare-and-decide).

## What blocks a review?

**Policy** turns scope, coverage and comparison results into a decision. A **blocking reason** explains why policy prevented approval. In the example above, incomplete coverage blocks the review. A [suggested check](specs/cli.md#review-checklist) gives the developer a question to investigate and can appear even after approval.

For example, one change may introduce an advisory while another lacks required evidence. The CLI returns `3` and records both reasons in [`blocking_reasons`](specs/cli.md#recovery-guidance). Each change-specific reason points to its declaration through `change_index`. A review-wide reason applies to the whole review.

Check the [process exit status](specs/cli.md#default-policy-and-exit-status) first. A snapshot failure can override the policy status. The [configurable policy proposal](https://github.com/gkzz/vee/discussions/75) describes possible future controls.
