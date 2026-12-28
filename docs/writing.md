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

## Documentation ownership

Keep each subject in its authoritative document. Other pages should link to that document instead of copying its rules.

| Document | Owns |
| --- | --- |
| [README](../README.md) | First comparison and project positioning |
| [Documentation index](README.md) | Routes readers to existing documentation |
| [Dependency coverage](dependency-coverage.md) | Available inputs and checks |
| [Specifications](specs/README.md) | Behavior, validation and compatibility |
| [GitHub Actions guide](github-actions.md) | Action usage |
| [Troubleshooting](vee-diff-troubleshooting.md) | Failure investigation, diagnostic lookup and recovery |
| [Testing guide](testing.md) | Verification methods and results |
| [ADRs](adr/README.md) | Accepted architectural decisions |
| [Roadmap](roadmap.md) | Priorities, decision criteria, evidence and open questions |
| [Development guide](development.md) | Development workflow |
| [Release guide](release.md) | Release procedures |
| [Internal package specifications](specs/internal/README.md) | Package responsibilities and guarantees |

Update the README only when the introduction or first comparison changes. Keep full feature lists in one place. Separate usage from verification and distinguish current behavior from historical decisions and observations. A new route belongs in the documentation index only when it helps readers find an existing subject.

## Examples and sample data

- Mark synthetic input and output as illustrative. Use fictional names and versions to avoid tracking real dependency updates. Keep real identifiers for working integrations and ecosystem-specific behavior.
- Keep examples minimal and reproducible. Include only the files, options and output needed to explain the point.
- Check every example against the implementation and authoritative specification. Run commands when practical and record the conditions when results depend on a tool or environment.
- Verify features against the pinned revision. Update the pin only when the example needs a newer feature. Prefer reviewed commits that remain available after merge.
- Keep executable examples in reusable files when practical. Link to the [settings examples](dependency-coverage.md#project-settings-examples) and load those files in regression tests. Avoid copying JSON into Markdown or test code.
- Keep examples independent of the repository’s own dogfooding settings. When supported settings change, update examples and tests together and check observable CLI behavior.
- Preserve real evidence with its source, commit SHA, tool version and options when those details affect reproduction. Do not replace an observation with a synthetic example.
- Identify observed upstream or integration-specific behavior as an observation. Keep it distinct from the product contract and from locally verified behavior.

## Review checklist

- Check relative links from the containing file and verify heading targets.
- Check terminology and technical claims against the relevant contract, implementation, or recorded observation.
- Run command examples when available and appropriate. Follow the sample data policy above and label planned commands and synthetic output clearly.
- Check diagram labels and relationships against the text. Preview Markdown and Mermaid when a suitable renderer is available.
- Run the checks in the [development guide](development.md) and report anything that remains unverified.
