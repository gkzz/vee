# Implementation plan

1. **Review the foundation.** Resolve the proposed ADRs and choose the first supported Git baseline. Decide the vee license before distribution and confirm the initial Go toolchain. Use the prospective module path `github.com/gkzz/vee`.
2. **Build a complete local reporting slice.** Capture HEAD and the index, parse manifest directives, produce deterministic text and JSON, and show missing coverage. Test unborn HEAD, alternate index, worktree divergence, and symlinks early.
3. **Pin and prove the OSV evidence contract.** Run both snapshots through the digest-pinned official OSV-Scanner image in Docker with one fixed DB. Verify per-target coverage, output and exit behavior, missing Docker/image/DB, cancellation, and zero egress or implicit pulls. Gate MVP release on demonstrating packages were checked for any negative claim. Document manual image and DB preparation. Exercise alias, partial and mismatched-DB cases.
4. **Complete release and compatibility evidence.** Start with vetted local records, module metadata and an explicit upstream map. Add a narrow opted-in GitHub release fetch, cache and bounded pagination. Verify the same end-to-end fixture shows changed dependencies, advisory transitions and Go requirements.
5. **Validate the pre-commit workflow.** Measure local latency, check that another staged action sees identical Git state, and verify exit precedence with simultaneous introduced findings and incomplete planned checks. Exercise missing evidence, no planned scans and out-of-scope local replacements.

Later phases cover reachability (govulncheck), API surfaces (apidiff), project-specific effects and transitive graph analysis. Candidate inspection can follow once comparison is proven. Integrations and additional ecosystems follow observed usage.

Technical validation remains for the supported Git minimum, intent-to-add handling, index concurrency, and the pinned scanner’s authoritative inventory, output contract and per-target coverage. The file format for user-owned upstream mappings can follow the first adapter. DB age remains informational in the MVP.
