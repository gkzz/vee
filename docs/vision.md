# Product vision

vee makes the staged dependency review a single step in the developer's normal Git workflow. A developer should be able to see which declarations changed, understand which advisories and upstream changes apply to the reviewed versions, and decide what to verify next.

The report answers three questions.

1. **What changed?** Show dependency versions, declaration scope, and upstream release history.
2. **Does it affect me?** Show version-scoped advisory observations and declared Go requirements, with enough provenance to check their relevance to this project.
3. **What should I verify?** Turn evidence and gaps into a short checklist linked to the underlying observations.

The developer owns the decision. Results should remain useful during an offline review, and the same normalized evidence should support both terminal and JSON consumers. LLM inference and numerical risk scores play no role in producing the review.

See [MVP](specs/mvp.md) and [non-goals](non-goals.md).
