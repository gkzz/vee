# ADR 0002. Reuse targeted tool capabilities

Status — Proposed, 2026-12-07.

Use Git plumbing and x/mod for the core. Evaluate OSV-Scanner through a digest-pinned official image in local Docker. Use v2.5.1 as the initial baseline. Adoption requires the [per-target evidence contract](../specs/evidence.md#scanner-adoption-gate) and verified local runtime controls. The evidence contract requires justified negative evidence. Use GitHub Releases as an optional source and develop the comparator and reporting in vee. Bomly CLI can supply wider graph coverage later if it provides comparable coverage data. A library dependency requires a supported API. See [tool research](../existing-tools.md).

Run the adoption spike early with standalone fixtures before building the review CLI. If the candidate cannot prove per-target checking, try other scan modes or versions first. Then evaluate other offline tools. Treat unproven coverage as incomplete. Any online advisory provider requires a separate network-policy decision. See [scanner adoption gate](../specs/evidence.md#scanner-adoption-gate).
