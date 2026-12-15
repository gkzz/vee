# Original staged review goals

This page records the original goals for `vee review --staged`. See the [product vision](product-vision.md) for the current direction and the [review specifications](specs/README.md) for supported behavior.

vee makes the staged dependency review a single step in the developer's normal Git workflow. Developers can see which declarations changed and which advisories apply to the reviewed versions. The report explains relevant upstream changes and helps them decide what to verify next.

The report answers three questions.

1. **What changed?** Show dependency versions, declaration scope, and upstream release history.
2. **Does it affect me?** Show version-scoped advisory observations and declared Go requirements. Include provenance so developers can check their relevance.
3. **What should I verify?** Turn evidence and gaps into a short checklist linked to the underlying observations.

Pre-commit is the primary MVP use case. The command applies a fixed default policy to the staged review. Required checks fail closed and supporting evidence is best effort. Developers can inspect the evidence and the reasons for the policy result even when the hook stops the commit. Keep results useful offline. Use the same normalized evidence for terminal and JSON consumers. LLM inference and numerical risk scores play no role in producing the review.

See [current scope](specs/README.md) and [non-goals](non-goals.md).
