# Testing strategy

Keep ordinary tests independent of Docker and installed detector binaries. They also run without live DBs, external network access or GitHub credentials. Use synthetic or sanitized fixtures, deterministic clocks, and bounded synchronization. Use small test doubles behind interfaces owned by consumers. Prefer table-driven Go tests for related inputs and expected outcomes.

## Verification levels

| Level | Evidence |
| --- | --- |
| Unit | Domain behavior for explicit inputs and expected outputs |
| Adapter | Arguments, fixture decoding, stdout, stderr, exit status, and cancellation through controlled process or transport doubles |
| Git integration | Real Git behavior in temporary repositories and indexes |
| CLI integration | Staged review command, text and JSON reports, diagnostics, recovery guidance, and exit status |
| Provider integration | Observed behavior of the pinned detector, supported runtime profile, and immutable offline DB |
| End-to-end | A real Git commit attempt invokes the hook and is allowed or stopped as expected |

Run provider checks explicitly with authorized local prerequisites. Record the executable or image identity, detector version and runtime profile. Also record the DB revision and fixture assumptions. Adapter tests with fake runners establish behavior at the adapter boundary. Use small independent positive and negative controls and known failure fixtures. Verify real scope and runtime isolation with the chosen provider. Keep upstream matching tests outside vee. See the [scanner adoption gate](specs/evidence.md#scanner-adoption-gate).

## Cases to cover

| Area | Representative cases |
| --- | --- |
| [Git snapshots](specs/git-snapshot.md) | Divergent HEAD, index, and working tree, staged manifest deletion, unborn HEAD, alternate index, subdirectory invocation, and a snapshot change during review. Assert unchanged index and worktree, including when capture fails. |
| [Go declaration changes](specs/mvp.md#acceptance-and-test-plan) | Use fixed fixtures for version changes, replacements, workspace applicability, and manifest moves. |
| [Evidence and comparison](specs/evidence.md) | Cover Newly reported, No longer reported, Still reported, and Unknown, alias overlap and ambiguity, missing proof of expected scope, and incompatible DB revisions. Preserve valid observations after partial failures. |
| Scanner adapter | Use fixed JSON and fake processes for missing DB, partial and malformed output, timeout, cancellation, output limits, and cleanup. Assert exact arguments and which calls were skipped. Test resource limits and cleanup on the supported provider profile. |
| [Network boundary](specs/network-policy.md) | Use intercepted transports to assert zero network requests in default offline mode and no online fallback for vulnerability checks. Use recorded subprocess calls to verify that rejected execution starts no provider. Opt-in release lookups with `--allow-network` are outside this offline test scope. See the linked network policy for authorization and request limits. Exercise actual isolation separately on the supported runtime. |
| [Policy and CLI](specs/cli.md) | Cover required checks with an empty execution plan, no relevant changes, incomplete checks, simultaneous stop reasons, stdout and stderr, stable JSON and status, and recovery guidance. Assert that an empty plan starts no scanner. |
| Pre-commit | Use real temporary Git commits with controlled dependency outcomes to check status propagation and deletion-only reviews after a Secretlint skip. Record any providers replaced by doubles. |

For cancellation and race fixtures, coordinate progress with explicit signals and bound waits. Assert that the expected operation stopped and that no unexpected side effect occurred. Record the scope of absence claims, such as the intercepted transport or verified runtime profile.
