# Extract pnpm graph traversal within the research module

**Accepted** in [Discussion #310](https://github.com/gkzz/vee/discussions/310#discussioncomment-20832891). [Issue #314](https://github.com/gkzz/vee/issues/314) tracks implementation and verification.

[ADR 0020](0020-pnpm-traversal.md) established a shared walker. The public Action and private trials interpret the same traversal differently. A removed path can make public coverage partial while the private report identifies the path.

## Decision

Extract `research/pnpm/summary/internal/graph` within the existing Go module. Accept snapshot bytes and explicit traversal options. Parse lockfiles, check their structure, match references, bound traversal and return structured results for the two callers.

Keep Git snapshots, history, environment access, process execution, coverage decisions and rendering in the callers. Keep npm range handling and JSON5 parsing in JavaScript.

Separate walkers could disagree about cycles and ambiguous matches. Keeping the walker in the command package avoids a package API but makes it harder to test traversal independently. A research package lets both callers share tests without adding a product dependency.

## Compatibility and verification

Keep the parser upgrade separate. After [#307](https://github.com/gkzz/vee/pull/307), capture each consumer’s baseline. Run the same [offline fixtures](../../../research/pnpm/testdata/traversal/README.md) before and after extraction. Compare each output with its own baseline.

- Preserve entry points, build tags, traversal limits, cycle handling and unsupported input behavior. Distinguish invalid input from a valid empty graph.
- Keep private paths, diagnostics and hidden counts out of public summaries.
- Verify both build modes, historical replay tooling and source lists. Run `make -s -C research/pnpm test summary-test` with cached dependencies.

Keep the product module, CLI, JSON schemas, dependency selection, `research/review` and [pilot #228](https://github.com/gkzz/vee/issues/228) unchanged. Product adoption requires a separate decision informed by [#222](https://github.com/gkzz/vee/issues/222) and [#244](https://github.com/gkzz/vee/issues/244).
