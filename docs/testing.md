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

Run provider checks explicitly with authorized local prerequisites. Record the executable or image identity, detector version and runtime profile. Also record the DB revision and fixture assumptions. Adapter tests with fake runners establish behavior at the adapter boundary. Use small independent positive and negative controls and known failure fixtures. Verify real scope and runtime isolation with the chosen provider. Keep upstream matching tests outside vee. See the [scanner adoption gate](https://github.com/gkzz/vee/discussions/73).

## Cases to cover

| Area | Representative cases |
| --- | --- |
| [Git snapshots](specs/git-snapshot.md) | Divergent HEAD, index, and working tree, staged manifest deletion, unborn HEAD, alternate index, subdirectory invocation, and a snapshot change during review. Assert unchanged index and worktree, including when capture fails. |
| [Go declaration changes](specs/git-snapshot.md#staged-review-acceptance-criteria) | Use fixed fixtures for version changes, replacements, workspace applicability, and manifest moves. |
| [Evidence and comparison](specs/evidence.md) | Cover Newly reported, No longer reported, Still reported, and Unknown, alias overlap and ambiguity, missing proof of expected scope, and incompatible DB revisions. Preserve valid observations after partial failures. |
| Scanner adapter | Use fixed JSON and fake processes for missing DB, partial and malformed output, timeout, cancellation, output limits, and cleanup. Assert exact arguments and which calls were skipped. Test resource limits and cleanup on the supported provider profile. |
| [Network boundary](specs/network-policy.md) | Use intercepted transports to assert zero network requests in default offline mode and no online fallback for vulnerability checks. Use recorded subprocess calls to verify that rejected execution starts no provider. Opt-in release lookups with `--allow-network` are outside this offline test scope. See the linked network policy for authorization and request limits. Exercise actual isolation separately on the supported runtime. |
| [Policy and CLI](specs/cli.md) | Cover required checks with an empty execution plan, no relevant changes, incomplete checks, simultaneous stop reasons, stdout and stderr, stable JSON and status, and recovery guidance. Assert that an empty plan starts no scanner. |
| Pre-commit | Use real temporary Git commits with controlled dependency outcomes to check status propagation and deletion-only reviews after a Secretlint skip. Record any providers replaced by doubles. |

For cancellation and race fixtures, coordinate progress with explicit signals and bound waits. Assert that the expected operation stopped and that no unexpected side effect occurred. Record the scope of absence claims, such as the intercepted transport or verified runtime profile.

## Pre-commit verification

### Developer-controlled hook

This illustrative POSIX hook runs the [staged review](specs/cli.md#pre-commit-integration) once and propagates its exit status. Keep the executable hook and vee binary in trusted locations outside the checkout. Substitute your own binary path and exact public coordinates. If you already run other checks, place this step after them. A skip in an earlier step must still reach vee.

```sh
#!/bin/sh
set -- review --staged
if [ "${VEE_APPROVE_LIB_UPDATE:-}" = yes ]; then
  set -- "$@" --allow-osv \
    --allow-osv-target example.org/lib@v1.1.0 \
    --allow-osv-target example.org/lib@v1.2.0
fi
exec "$HOME/.local/bin/vee" "$@"
```

The example defaults to local evidence. The hook reads `VEE_APPROVE_LIB_UPDATE` from the developer's environment. Only set it for one commit after verifying both coordinates and consenting to disclosure to `api.osv.dev`. For example, use `VEE_APPROVE_LIB_UPDATE=yes git commit` with this hook configured. Never source the flag or allowed targets from repository files. Keep `GOPRIVATE` in the process environment.

The hook cannot prompt for missing approvals. Review the reported coordinates before retrying. A GUI may hide hook output or omit shell environment variables. Check the report in a terminal if Git only reports failure. A local hook can be bypassed. vee installs no hooks.

### Reproduce the commit checks

```sh
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test -count=1 -v ./internal/cli -run '^TestPreCommitReview$'
```

The [integration test](../internal/cli/pre_commit_test.go) uses temporary repositories and sets `core.hooksPath` for each commit attempt. The hook runs the CLI through the Go test executable with a fake OSV client. The fixture models a Secretlint skip and makes no live provider requests. It exercises the CLI entry point inside the test binary. It does not run the installed binary or Secretlint.

The following results used Git 2.56.1 and Go 1.27.4. The fixture explicitly enables online mode and varies approvals for `example.org/lib`. Git reports its own failure status when the hook rejects a commit.

| Commit attempt | Observed report | vee exit | Git exit | Versions sent to the fake client |
| --- | --- | --- | --- | --- |
| Approve only the original version | BLOCK with the missing `--allow-osv-target example.org/lib@v1.2.0` argument | 3 | 1 | v1.1.0 |
| Retry the same staged update with both versions approved | ALLOW | 0 | 0 | v1.1.0 and v1.2.0 |
| Introduce OSV-NEW | BLOCK with the advisory ID | 4 | 1 | v1.1.0 and v1.2.0 |
| Stage only a README | ALLOW | 0 | 0 | None |
| Delete go.mod after the earlier check skips | ALLOW | 0 | 0 | v1.1.0 |

Both blocked attempts preserved HEAD, the staged tree and unstaged edits to the manifest and an unrelated tracked file. Successful commits recorded exactly the staged tree. The test skips when inherited Git variables redirect repository storage or the index.

### Installed CLI and Secretlint

The [x/mod trial](research/installed-review.md) records real Git commit attempts with Secretlint and an installed vee binary. It separates the hook exit status from Git’s result.

## Live OSV review

Run the [CLI integration test](../internal/cli/online_osv_live_test.go) from the repository root with cached Go dependencies. This command authorizes HTTPS requests to `api.osv.dev` for the public fixtures below and their advisory details.

```sh
VEE_LIVE_OSV=1 GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go test -count=1 -v -run '^TestLiveOSVReview$' ./internal/cli
```

The test builds vee and stages changes in temporary Git repositories. It checks the [online review](specs/online-osv.md) JSON and process exit status. Ordinary runs skip this test. Keep the opt-in variable scoped to the command.

- Updating `github.com/gogo/protobuf` from v1.3.1 to v1.3.2 resolves GO-2021-0053 (exit 0). Reversing the change introduces it (exit 4).
- Updating `github.com/golang-jwt/jwt/v4` from v4.5.0 to v4.5.1 groups the IDs for CVE-2024-51744 as one resolved identity while other findings persist (exit 0).
- Withholding target approval or marking the protobuf path private through `GOPRIVATE` leaves both sides unchecked (exit 3). The [fake client tests](../internal/cli/cli_test.go) check that the client receives no queries in these cases.

The test skips cases that need a public module if the inherited `GOPRIVATE` matches its path. The private exclusion case still runs.

These fixtures describe observations from a single run. OSV records can change. If a check fails, inspect coverage and current advisory records before changing expectations. The test makes no assumption about the total number of advisories.

## Measuring approval time for dependency updates

Use one record per [Phase 6 review](roadmap.md#phase-6--developer-experience-proposed). Choose a real Go dependency update in vee or another Go project. [Build vee](../README.md#use), then stage the update in a disposable clone of the project.

### Run the review

1. Export `GOPRIVATE` in your shell if you use private modules. Run `/tmp/vee review --staged --allow-osv --format json` without target approvals.
2. Start the approval timer when you see the recovery guidance. Check that each coordinate is public and that you consent to sending it to `api.osv.dev`. Follow the [authorization rules](specs/online-osv.md#plan-and-authorize).
3. Repeat the command with one `--allow-osv-target MODULE@VERSION` per approved coordinate. Stop the timer when you launch this first approved attempt. If you withhold approval or see no guidance, record why and mark approval time as `not measured`.
4. Measure CLI wall time separately from launch to exit for every attempt. Compare each JSON report's `head` and `index` with the initial values. If either changes, start a new record. Flag missing reports and snapshot errors before comparing results.
5. Before each retry, confirm every exact module and version you approve for this run. Review any new targets before adding them.
6. Count each edit that fixes a missing or incorrect flag or coordinate after drafting the approved command as one correction. Count each run after the first approved attempt as one retry. Record the cause of each.

### Record the evidence

Keep the full command, exit status and a separate JSON report for each attempt in a private directory outside the clone. Save sanitized JSON copies with the trial notes. Remove credentials, private identifiers and sensitive paths from reports and commands before sharing. Use consistent placeholders and check that the JSON still parses.

Record measured [OSV requests](specs/online-osv.md) only when you have a request trace. Label counts inferred from reports as estimates. For example, two completed queries in one initial batch with one page each and no advisory IDs imply one request. Mark unknown counts as `not measured`.

Before each build or test, verify that the working tree matches the staged update you reviewed, including `go.mod`, `go.sum` and relevant source files. Check for unstaged edits and untracked inputs. Record any differences and exclude results from mismatched inputs when evaluating the reviewed update.

Record the outcome of each suggested check. Record project builds and tests against the proposed update separately from the CLI decision. Mark skipped checks as `not run` and explain any gaps. Only record success for checks that ran and passed.

```text
Project, dependency update and vee revision
Trial date and time (UTC)
Go version, Git version and operating system
Approval time (seconds)
Corrections and causes
Retries and causes

Per attempt (initial, first approved, each retry)
  Approved public coordinates
  Full review command and sanitized JSON location
  Snapshot match (head and index)
  CLI wall time (ms)
  Decision, exit status and blocking reasons
  Suggested checks
  Measured OSV requests and measurement method
  Estimated OSV requests (initial batch / continuations / details)

Follow-up
  Each suggested check, source or command and outcome
  Working tree match and any differences before each build or test
  Project build command and result
  Project test command and result
  Missing measurements, skipped checks and reasons
```
