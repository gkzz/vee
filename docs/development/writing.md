# Writing guide

For discussions, issues, pull requests and documentation, lead with the question, result or change. Keep the context readers need to understand why it matters, which constraints apply and what trade-offs you considered.

- Start usage instructions with the task and a concrete example. Explain placeholders and unfamiliar terms on first use. Keep commands, flags and output values exact.
- Use bullets for independent points, tables to compare options and Mermaid diagrams to show flows or relationships.
- Choose the simplest format that makes the point clear. Avoid decorative formatting and repeating the same point.
- Link to the [discussion decision](discussions.md#record-the-outcome) or other source when readers need more detail.

## Language and structure

Use plain English, specific verbs, short sentences, and descriptive headings. Keep existing heading anchors stable. Use consistent terms from the [domain model](../usage/comparison-rules.md). Put product rules in the [authoritative specifications](../specs/README.md) and link to the relevant section from guides and examples.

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

Give each usage page one primary user question. Keep one authoritative location per topic and link to details elsewhere. Describe observable behavior consistently with the public specifications. Keep diagnostic codes searchable as literal code spans. Distinguish human-readable messages from versioned machine interfaces.

| Document | Owns |
| --- | --- |
| [README](../../README.md) | Project positioning and a short usage example |
| [Documentation index](../README.md) | Routes by task |
| [Specifications](../specs/README.md) | Behavior, validation and compatibility |
| [Testing guide](testing.md) | Verification methods and results |
| [ADRs](adr/README.md) | Accepted architectural decisions |
| [Roadmap](roadmap.md) | Priorities, decision criteria, evidence and open questions |
| [Development guide](README.md) | Development workflow |
| [Release guide](release.md) | Release procedures |
| [Internal package specifications](../specs/internal/README.md) | Package responsibilities and guarantees |

Update the README only when the introduction or first comparison changes. Keep full feature lists in one place. Separate usage from verification and distinguish current behavior from historical decisions and observations. A new route belongs in the documentation index only when it helps readers find an existing subject.

## Update documentation with behavior

Start with the relevant specification. Keep validation details there. Update the affected user pages in the same change. Link from other pages instead of maintaining parallel lists.

| Change | User documentation to update | Verification |
| --- | --- | --- |
| Installation or first comparison | [Getting started](../usage/getting-started.md) | Run the sample inside and outside a repository. Check index isolation. |
| Command, argument or flag | [Commands](../usage/commands.md) | Compare CLI help, defaults and argument tests. |
| Exit code or CLI message | [Outputs](../usage/outputs.md) | Capture status, stdout and stderr for success and failure. |
| JSON example or format | [Outputs](../usage/outputs.md#json-output) and [report contract](../specs/staged-diff.md#json-output) | Replay old and new fixtures, including empty and incomplete reports. |
| Diagnostic code, cause or impact | [Diagnostics](../usage/diagnostics.md) | Match every producer to the table. Test JSON, replay and unaffected rows. |
| Investigation or recovery | [Troubleshooting](../usage/troubleshooting.md) | Reproduce the symptom and verify the fix. |
| Action input, output, log or summary | [GitHub Actions](../usage/github-actions.md) | Check metadata and test the Go runner and Bash fallback. |
| Supported file, declaration or check | [Dependency coverage](../usage/dependency-coverage.md) | Test enabled and disabled checks and load the settings examples. |
| Matching, ordering or completeness | [Comparison rules](../usage/comparison-rules.md) and [relevant contracts](../specs/README.md) | Verify staged and revision comparisons. |

Keep approved plans out of current usage tables until users can exercise them. Check links from the index and contributor instructions after moving pages.

## Examples and sample data

- Mark synthetic input and output as illustrative. Use fictional names and versions to avoid tracking real dependency updates. Keep real identifiers for working integrations and ecosystem-specific behavior.
- Keep examples minimal and reproducible. Include only the files, options and output needed to explain the point.
- Check every example against the implementation and authoritative specification. Run commands when practical and record the conditions when results depend on a tool or environment.
- Verify features against the pinned revision. Update the pin only when the example needs a newer feature. Prefer reviewed commits that remain available after merge.
- Keep executable examples in reusable files when practical. Link to the [settings examples](../usage/dependency-coverage.md#project-settings-examples) and load those files in regression tests. Avoid copying JSON into Markdown or test code.
- Keep examples independent of the repository’s own dogfooding settings. When supported settings change, update examples and tests together and check observable CLI behavior.
- Preserve real evidence with its source, commit SHA, tool version and options when those details affect reproduction. Do not replace an observation with a synthetic example.
- Identify observed upstream or integration-specific behavior as an observation. Keep it distinct from the product contract and from locally verified behavior.

## Review checklist

- Check relative links from the containing file and verify heading targets.
- Check terminology and technical claims against the relevant contract, implementation, or recorded observation.
- Run command examples when available and appropriate. Follow the sample data policy above and label planned commands and synthetic output clearly.
- Check diagram labels and relationships against the text. Preview Markdown and Mermaid when a suitable renderer is available.
- Run the checks in the [development guide](README.md) and report anything that remains unverified.
