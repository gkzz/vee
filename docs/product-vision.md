# Product vision

## Compare dependency declarations

A developer reviewing a dependency update should be able to tell what the project requested, what a supported lockfile recorded and where the evidence is incomplete.

vee uses local Git snapshots so reviewers can inspect a change before committing it or review the same commits in CI. A saved report lets another reviewer examine the result without the checkout.

See [usage examples](usage.md), [product boundaries](non-goals.md) and [the decision to focus on local comparison](adr/0010-deterministic-dependency-diffs.md).
