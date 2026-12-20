# Writing guide

For discussions, issues, pull requests and documentation, lead with the question, result or change. Keep the context readers need to understand why it matters, which constraints apply and what trade-offs you considered.

- Use bullets for independent points, tables to compare options and Mermaid diagrams to show flows or relationships.
- Choose the simplest format that makes the point clear. Avoid decorative formatting and repeating the same point.
- Link to the [discussion decision](discussions.md#record-the-outcome) or other source when readers need more detail.

## Language and structure

Use plain English, specific verbs, short sentences, and descriptive headings. Keep existing heading anchors stable. Use consistent terms from the [domain model](domain-model.md). Put product rules in the [authoritative specifications](specs/README.md) and link to the relevant section from guides and examples.

## Claims and evidence

| Label | Use |
| --- | --- |
| Proposed | A design or contract under discussion |
| Approved | A specification agreed in its originating GitHub Discussion |
| Accepted | An architectural decision approved and recorded in an ADR |
| Implemented | Behavior present at an identified entry point |
| Verified | Behavior exercised under recorded conditions with an observed result |
| Upstream documented | A claim supported by the upstream documentation or published contract |
| Observed upstream | A result reproduced with a recorded upstream version and setup |
| Illustrative | An example of expected input or output, with synthetic data where applicable |

Use **Approved** for agreement on the specification's intended behavior. Approval does not claim that behavior is implemented or verified. Use **Accepted** for an architectural decision recorded in an ADR. Distinguish both from implementation and verification evidence.

Distinguish confirmed changes from gaps in coverage. State the conditions for offline checks. A complete declaration comparison tells readers which requirements changed. It cannot establish which versions a build selects or whether an upgrade is safe.

## Review checklist

- Check relative links from the containing file and verify heading targets.
- Check terminology and technical claims against the relevant contract, implementation, or recorded observation.
- Run command examples when available and appropriate. Label planned commands and synthetic output clearly.
- Check diagram labels and relationships against the text. Preview Markdown and Mermaid when a suitable renderer is available.
- Run the checks in the [development guide](development.md) and report anything that remains unverified.
