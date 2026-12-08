# Implementation plan

1. **Bootstrap Go.** Choose the Go and Git baselines. Use the prospective module path `github.com/gkzz/vee`. Add a minimal CLI, build and test targets, linting and CI. Keep the existing documentation checks. Decide the license before distribution.
2. **Capture Git snapshots.** Verify read-only HEAD and index capture, including unborn HEAD, staged deletion and unstaged divergence. Check bounds, consistency and revalidation.
3. **Compare Go declarations.** Use x/mod for parsing and version comparison. Test workspace membership, replacement precedence and correspondence. Derive required checks independently of provider availability.
4. **Integrate one detector.** Verify one supported workflow with targeted fixtures. Use the [adoption criteria](specs/evidence.md#scanner-adoption-gate). Preserve structured observations, actual scope, provenance and limitations.
5. **Collect supporting evidence.** Reuse detector advisory details. Add local and optional mapped release evidence and cached Go requirements.
6. **Enforce the staged review.** Compare evidence, generate the checklist, apply policy and produce deterministic terminal and JSON output. Verify real pre-commit behavior and unchanged Git state.

The first three steps can proceed before provider selection. A provider-free build must report unavailable required evidence as incomplete and block the affected review. Reachability, full graph reconstruction, other ecosystems and integrations are deferred.

## Next offline review milestone

Build and verify a reproducible producer with real upstream inputs. Verify exact-version observations against an adopted detector and use Go module release data for published candidates. Record the provider version, immutable dataset revision and upstream update time. Import the snapshot, then run the staged review with a built vee binary under network isolation. Refresh the upstream inputs and verify that the decision changes with the same vee binary and policy.

The producer and isolated integration check remain planned. Git output, manifest size and command duration limits are also pending.
