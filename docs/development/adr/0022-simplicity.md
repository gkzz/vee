# Design vee for simplicity

**Accepted** in [Discussion #328](https://github.com/gkzz/vee/discussions/328).

## Decision

Ask what a user has to learn before a feature helps them. Keep everyday reviews possible with the [README commands](../../../README.md#quickstart) and no configuration. Give CI users a [complete workflow](../../usage/github-actions.md#review-dependency-changes-in-a-pull-request) they can copy. Explain changes and gaps in coverage in the output so readers can act without looking up codes.

## Trade-offs

Explaining every option up front helps readers compare modes but makes the first review harder. Start with the task. For example, show how to review a branch and keep the precise [merge base rules](../../usage/comparison-rules.md#choose-what-to-compare) available for reproducing the result.

Before adding an option or another explanation, weigh the steps it saves against what users must learn and maintainers must support. Preserve correctness, reproducibility and visibility into incomplete checks. Review removals and breaking changes separately.
