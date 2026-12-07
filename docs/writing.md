# Writing guide

Use plain English, specific verbs, short sentences, and descriptive headings. Keep existing heading anchors stable. Use consistent terms from the [domain model](domain-model.md). Put product rules in the [authoritative specifications](specs/README.md) and link to the relevant section from guides and examples.

## Claims and evidence

| Label | Use |
| --- | --- |
| Proposed | A design or contract planned for implementation |
| Implemented | Behavior present at an identified entry point |
| Verified | Behavior exercised under recorded conditions with an observed result |
| Upstream documented | A claim supported by the upstream documentation or published contract |
| Observed upstream | A result reproduced with a recorded upstream version and setup |
| Illustrative | An example of expected input or output, with synthetic data where applicable |

Distinguish observations from inferred review items. Keep coverage, comparisons and policy decisions distinct. Attribute findings to their scope and source. State the verified runtime profile and conditions for isolation claims.

Use evidence-specific wording.

- “No matching advisory was found within the checked scope.”
- “The advisory is no longer applicable within the reviewed scope.”
- “All required declared targets were checked.”
- “The scanner runs with the verified network isolation profile.”
- “The declared Go version requirement is unchanged.”

An allowed review covers the stated policy and inputs. Declaration analysis covers declared targets, while selected dependency graphs require separate evidence. Advisory applicability and vulnerable-code reachability also require distinct evidence.

## Review checklist

- Check relative links from the containing file and verify heading targets.
- Check terminology and technical claims against the relevant contract, implementation, or recorded observation.
- Run command examples when available and appropriate. Label planned commands and synthetic output clearly.
- Check diagram labels and relationships against the text. Preview Markdown and Mermaid when a suitable renderer is available.
- Run the checks in the [development guide](development.md) and report anything that remains unverified.
