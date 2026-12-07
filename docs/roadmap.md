# Implementation plan

1. **Review the foundation.** Review the proposed ADRs. Choose the initial Git and Go baselines, and decide the license before distribution. Use the prospective module path `github.com/gkzz/vee`.
2. **Validate the scanner candidate early.** Start the [adoption spike](specs/evidence.md#scanner-adoption-gate) with standalone fixtures before building the review CLI, alongside the initial Git work if useful. Verify the local Docker profile, pinned image and offline DB, per-target negative evidence, version-specific output and exit status, and cancellation and cleanup. Use the findings to settle provider feasibility and document manual preparation.
3. **Capture Git snapshots.** Verify read-only HEAD and index capture, including unborn HEAD, staged deletion, intent-to-add, alternate index, worktree divergence and symlinks. Confirm bounds, capture consistency and revalidation.
4. **Compare Go declarations.** Use x/mod for declarations, version comparison and directives. Test supported workspace membership and replacement precedence, manifest correspondence and ambiguous moves.
5. **Build the local review CLI.** Emit deterministic text and JSON with scope, required checks, coverage, policy result and exit status. A provider-free build can show the diff while reporting unperformed required checks as incomplete.
6. **Implement vulnerability evidence.** Add the verified adapter, before and after observations, advisory identity and aliases, transitions, partial results and DB metadata. Test the default policy with both completed and incomplete required comparisons.
7. **Implement supporting evidence.** Start with vetted local release and Go metadata, then bounded optional release fetch and caching. Retain provenance, coverage and a checklist. Changelog collection remains deferred.
8. **Validate pre-commit acceptance.** Use end-to-end fixtures to verify policy, output, latency, local isolation, and unchanged Git state. Document installation and hook usage when verified.

Reachability, API surfaces, project-specific effects, transitive graph analysis, additional ecosystems and integrations are later work.
