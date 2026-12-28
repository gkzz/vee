# Discussion guide

Start a [GitHub Discussion](https://github.com/gkzz/vee/discussions) to investigate a question or agree on a change. Follow the [writing guide](writing.md).

## Choose a category

Choose the category by topic. Use the title prefix to show the stage of the discussion. Keep the category when you record the outcome.

| Category | Use it to | Example |
| --- | --- | --- |
| [Specs](https://github.com/gkzz/vee/discussions/categories/specs) | Define observable behavior and acceptance criteria. | [CLI conventions](https://github.com/gkzz/vee/discussions/129) |
| [Architecture](https://github.com/gkzz/vee/discussions/categories/architecture) | Compare design alternatives and decide where responsibilities belong. | [CLI dispatch and help](https://github.com/gkzz/vee/discussions/128) |
| [General](https://github.com/gkzz/vee/discussions/categories/general) | Gather evidence or discuss a broad question. | [Manifest support research](https://github.com/gkzz/vee/discussions/110) |
| [Ideas](https://github.com/gkzz/vee/discussions/categories/ideas) | Explore a possible improvement before defining its behavior. | [Optional CLI settings](https://github.com/gkzz/vee/discussions/124) |

The **Design** section groups Specs and Architecture. If a change needs separate decisions about behavior and implementation, link the two discussions.

## Choose a title

Name the question or proposed change using `<prefix> <title>`, for example `Research: How should vee compare lockfiles?`. Use the first two prefixes for new topics. The others describe outcomes.

| Prefix | When to use it |
| --- | --- |
| `Research:` | You need evidence or feedback before choosing an approach. |
| `Proposal:` | You have a specific change or set of options for review. |
| `Accepted architecture:` | Contributors agreed on a design and its boundaries. |
| `Approved spec:` | Contributors agreed on observable behavior and acceptance criteria. |
| `Deferred:` | The decision can wait. Explain what would prompt another review. |
| `Rejected:` | Contributors decided against the proposal. Explain why. |
| `Archived:` | The topic is obsolete, superseded or a duplicate. Link to the current discussion if one exists. |

When renaming a discussion, keep its existing prefix unless the stage or outcome changes. Check the prefix before publishing. After saving, read the title again on GitHub and verify that both the prefix and wording match what you intended.

Explain the problem, constraints and evidence. Compare relevant alternatives and their trade-offs. State what needs a decision and how to check the result. Keep draft specifications and ADRs in the discussion.

## Record the outcome

1. Review the final comment or post one if none exists. Make sure it covers the outcome, rationale and scope. Link to any acceptance criteria in the original proposal that still apply. Send open questions to a separate discussion when they need a decision of their own.
2. If research ends without a design decision, keep the `Research:` prefix and summarize the findings in the final comment. Otherwise, replace the title prefix and summarize the outcome in the title.
3. Close the discussion once the outcome is clear.

For accepted architecture or approved specifications, follow the applicable steps below.

- Record significant architectural decisions in [ADRs](adr/README.md) with **Accepted** status. Record agreed behavior and acceptance criteria in [specifications](../specs/README.md) with **Approved** status. Link each record to its originating discussion.
- If the decision requires implementation, track the work in a separate [issue](https://github.com/gkzz/vee/issues) linked to the discussion. Follow the [contribution workflow](../../CONTRIBUTING.md#documentation-lifecycle) and report implementation and verification separately.

For example, [the decision in #128](https://github.com/gkzz/vee/discussions/128#discussioncomment-20560202) keeps the current root help output and uses the proposal's compatibility checks as acceptance criteria. It leaves future CLI conventions to [#129](https://github.com/gkzz/vee/discussions/129) and implementation to a separate issue.
