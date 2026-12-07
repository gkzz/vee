# Implementation plan

1. **Review the foundation.** Review the proposed ADRs. Choose the initial Git and Go baselines, and decide the license before distribution. Use the prospective module path `github.com/gkzz/vee`.
2. **Validate the scanner candidate early.** Start the [adoption spike](specs/evidence.md#scanner-adoption-gate) with standalone fixtures before building the review CLI. It can run alongside the initial Git work. Verify the local Docker profile and use a pinned image and offline DB. Check per-target negative evidence and version-specific output and exit status. Verify cancellation and cleanup. Use the findings to settle provider feasibility and document manual preparation.
3. **Capture Git snapshots.** Verify read-only HEAD and index capture. Cover unborn HEAD, staged deletion and intent-to-add. Also test alternate indexes, worktree divergence and symlinks. Confirm bounds, capture consistency and revalidation.
4. **Compare Go declarations.** Use x/mod for declarations, version comparison and directives. Test supported workspace membership and replacement precedence, manifest correspondence and ambiguous moves.
5. **Build the local review CLI.** Emit deterministic text and JSON. Include scope, required checks and coverage. Report the policy result and map it to an exit status. A provider-free build can show the diff while reporting unperformed required checks as incomplete.
6. **Implement vulnerability evidence.** Add the verified adapter and before and after observations. Handle advisory identity and aliases. Report transitions, partial results and DB metadata. Test the default policy with both completed and incomplete required comparisons.
7. **Implement supporting evidence.** Start with vetted local release and Go metadata. Add bounded optional release fetch and caching. Retain provenance, coverage and a checklist. Changelog collection remains deferred.
8. **Validate pre-commit acceptance.** Use end-to-end fixtures to verify policy, output and latency. Check local isolation and unchanged Git state. Document installation and hook usage when verified.

Reachability, API surfaces and project-specific effects are later work. Transitive graph analysis, additional ecosystems and integrations are also deferred.
