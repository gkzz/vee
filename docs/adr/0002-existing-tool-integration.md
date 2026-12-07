# ADR 0002. Reuse targeted tool capabilities

Status — Proposed, 2026-12-07.

Use Git plumbing and x/mod for the core. Require direct OSV-Scanner execution through a digest-pinned official image in local Docker for the MVP. Use v2.5.1 as the initial validation baseline and verify explicit inventory, pinned data and a version-specific result contract. Use GitHub Releases as an optional source and develop the comparator and reporting in vee. Bomly CLI can supply wider graph coverage later if it provides comparable coverage data. A library dependency requires a supported API. See [tool research](../existing-tools.md).
