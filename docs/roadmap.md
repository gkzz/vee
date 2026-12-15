# Roadmap

## Product direction

The [product vision](product-vision.md) follows a maintainer from finding an update to understanding its impact. Today, [vee review --staged](../README.md#use) compares Go declarations in HEAD and the index.

## Planned milestones

These proposals describe priorities. The examples in the product vision illustrate the intended experience. Release versions and CLI contracts remain open.

1. **Local comparison.** Start with staged Go declarations. Show additions, removals, upgrades and downgrades in the terminal and JSON. Extend the same view to local branches. Keep this step independent of GitHub and OSV.
2. **Update discovery.** Use Renovate Dashboard entries, PR metadata and checks to help maintainers choose a PR. Compare its local commits with the same tools used for local changes. Try this on a Go project first.
3. **Indirect changes.** Start with pnpm lockfile version changes in dotfiles. On a real update, check whether the diff reveals an indirect downgrade like the one in the [PR example](product-vision.md#choose-a-pull-request). Use that experience to decide whether tracing dependency paths or explaining overrides merits the added maintenance.
4. **Try the workflow on real projects.** Record what maintainers still need after reading the diff. Use the [questions below](#learning-from-real-updates) to guide each trial.
5. **Fill recurring gaps.** Consider `vee show`, release notes or direct OSV queries only when repeated trials show how they would help a maintainer choose an update.

## Learning from real updates

For each update, record the answers to these questions.

- What did you look up after reading the diff? Why did you switch to `gh` or a browser?
- Did the existing CI checks answer your question? If you queried OSV separately, what did you learn?
- Did that information change which version you chose?

GitHub discovery can proceed independently of advisory lookups. Defer decisions about how to collect, compare and display advisories until the trials show a need for them.

## Implementation milestones

The phases below record the staged review work, including experiments and earlier proposals. They preserve the evidence behind the current workflow. The planned milestones above guide new work.

### Phase 0 — Staged review foundation

Implemented for supported Go declarations.

- Compare HEAD and the Git index without writing to either.
- Detect Go dependency declaration changes and match unique manifest moves by module declaration ([#10](https://github.com/gkzz/vee/issues/10)).
- Import local vulnerability evidence and apply policy to advisory changes.
- Produce deterministic terminal and JSON reports from prepared evidence offline.

### Phase 1 — Go version requirements

Implemented for supported changed declarations with local metadata.

- Compare the upstream Go requirements of the old and new dependency versions.
- Compare the target Go version with the owning staged project's go directive.
- Show unavailable metadata and preserve independent vulnerability and Go results.
- Collect exact-version Go manifests for explicitly authorized public modules with a [separate acquisition command](specs/go-requirements.md#acquisition-and-acceptance).
- Verify acquisition and offline review with [published Go module versions](specs/go-requirements.md#verify-acquisition).

Configurable policy for Go versions is part of [Phase 5](#phase-5--upgrade-review-policy).

### Phase 2 — Release metadata

Complete for supported staged Go declarations. Reviews include version changes, pre-releases, pseudo-versions, Proxy version creation timestamps and module retractions. Each acquisition command records provenance and review reports missing evidence. The checks are advisory.

- [Version metadata verification](specs/version-metadata.md#verification)
- [Retraction verification](specs/retraction.md#verification), including a Go toolchain comparison and a staged vee dependency update

### Phase 3 — Release notes

#### Phase 3a — GitHub client foundation

The internal client checks repository identifiers and looks up metadata for explicitly authorized public repositories.

- Support direct HTTPS and optional authentication through a trusted GitHub CLI executable.
- Verify the [internal client contract](specs/network-policy.md#github-repository-lookup) with local tests and an opt-in public API check.

#### Phase 3b — Release notes acquisition and review

Implemented and verified for supported same-module stable upgrades.

- Collect notes for `Before < version <= After` from explicitly mapped public repositories.
- Save bounded anonymous GitHub observations and review them offline.
- Report partial listings, absent matching Releases, missing bodies, unmapped repositories, and unsupported changes distinctly.
- Check the [release notes contract](specs/release-notes.md) and package tests for verification details.

### Phase 4 — Local vulnerability evidence experiments

These phases record the earlier offline plan. [ADR 0007](adr/0007-online-review-flow.md) limits the supported design to online review.

- Phase 4a verifies an established detector against the [scanner adoption gate](https://github.com/gkzz/vee/discussions/73). The [OSV-Scanner v2.7.1 experiment](research/osv-scanner-v2.7.1-profile.md) reproduced gaps in proving completed lookups. The [Grype v0.122.1 experiment](research/grype-provider-profile.md) found that a Go lookup can exit successfully after a DB record error. Phase 4a remains open. Revisit the provider completion and error contract before starting Phase 4b.
- Phase 4b builds a reproducible evidence producer after a provider passes the gate. Preserve exact-target coverage, provenance, and dataset freshness.
- Phase 4c verifies evidence import and staged review with a built vee binary under network isolation. Verify that fresh evidence can change a decision with the same binary and policy.

### Phase 5 — Upgrade review policy

- The [online review](specs/online-osv.md) uses the OSV client with invocation authorization, private module filtering, and advisory comparison.
- All five [CLI integration cases](testing.md#live-osv-review) passed on 2026-12-13, both before (`f505a8d`) and after (`5037043`) adding the Git environment checks. Three cases queried OSV for public protobuf and JWT versions. Two checked authorization and private module exclusions locally.

#### Staged review results

The [staged review milestone](https://github.com/gkzz/vee/issues/38) covers the steps a developer can take before committing.

- [Recovery guidance](https://github.com/gkzz/vee/pull/45) explains how to clear a block. The [review checklist](https://github.com/gkzz/vee/pull/47) links suggested checks to each declaration’s evidence, even when the review allows the change. [Failed OSV detail lookups](https://github.com/gkzz/vee/pull/48) identify the advisory and the cause.
- In the [real-project trials](https://github.com/gkzz/vee/issues/40#issuecomment-7668482275), approving the target resolved the GitHub CLI block. All 22 changed OpenTelemetry Go manifests contained local `replace` directives, so vee blocked the review before sending any HTTP requests. Only a modified control showed a reduction from 44 queries to two.
- In the [pre-commit test](testing.md#pre-commit-verification), Git rejected commits with missing approval or a new advisory. Both attempts preserved HEAD, staged content and unstaged edits. Approving both versions let the same staged update commit. The test used a fake OSV client.

#### Limits and next steps

- A [noninteractive hook](testing.md#developer-controlled-hook) cannot prompt for approval. A GUI may hide the report or omit environment variables. Review the coordinates in a terminal before retrying.
- Find a multi-module update that qualifies without fixture changes. The [query counts](https://github.com/gkzz/vee/pull/46) do not establish a speedup. Defer cross-review caching and automatic batch splitting until measurements justify them.
- Defer grouping repeated recovery messages until each declaration’s evidence and outcome remain visible.
- Define configurable policies for independent review checks.

### Phase 6 — Developer experience (proposed)

#### First review of vee's own dependencies

On 2026-12-14 we built vee at `3ce9674` and staged the [Dependency Dashboard proposal](https://github.com/gkzz/vee/issues/8) in a temporary clone. Only the root `go.mod` changed. The proposed update moved `golang.org/x/mod` from `v0.43.0` to `v0.44.0`.

We ran `vee review --staged --allow-osv --format json` twice against the same index. On retry we added the two [target approvals](specs/online-osv.md#plan-and-authorize) from the recovery guidance.

| Approved targets | Decision | Exit | Wall time | OSV requests |
| --- | --- | --- | --- | --- |
| None | BLOCK (`target_not_authorized` for both versions) | 3 | 42 ms | 0 |
| Both versions | ALLOW (`no_new_advisory`) | 0 | 490 ms | 1 batch |

Request counts follow from the reported targets and pages under the [OSV protocol](specs/online-osv.md). Both queries completed in one page each, with no advisory IDs to look up. We measured one invocation per case. Times exclude the developer's time to review the targets.

Both reports suggested one check covering missing Go requirements, retraction evidence, version metadata and release notes. We did not build or test vee against the proposed version.

The recovery guidance provided both exact flags. We added both flags to the retry command.

#### Comparing three reviews

The [two saml-learning trials](research/saml-dogfooding.md) replayed real updates using the [measurement procedure](testing.md#measuring-approval-time-for-dependency-updates). All three reviews blocked without target approval and allowed the change after approval.

| Trial | Targets | CLI time before / after approval | Estimated OSV requests after approval | Suggested checks after approval | Project build / tests |
| --- | --- | --- | --- | --- | --- |
| 1. vee | 2 | 42 / 490 ms | 1 | 1 | Neither run |
| 2. saml-learning, one update | 2 | 27 / 592 ms | 1 | 1 | Passed / passed |
| 3. saml-learning, three updates | 6 | 28 / 1270 ms | 4 | 5 | Passed / two failures |

Trial 3 required six target flags. Its report also included three advisory detail lookups. One run per case cannot isolate the cost of more targets. The two test failures show why an allowed review still needs project checks.

**Recommendation.** Keep explicit approval per coordinate. Before approving both lists, the developer asked whether OSV would receive the project name. Explain [what vee sends to OSV](specs/online-osv.md#collect-observations) alongside the approval instructions.

The initial query sends the Go ecosystem and approved dependency names and versions to `api.osv.dev`. To fetch more pages, vee repeats the relevant queries with pagination tokens. To check whether different IDs refer to the same advisory, vee may send advisory IDs in detail requests.

Vee does not send source code or use the project’s own `module` declaration as a query target. The combination of dependencies and other request information could still help identify the project.

In trials 2 and 3, an agent assembled the commands without corrections or retries. Human approval time remains unknown. Observe a developer entering and checking the flags before choosing a copyable command or an interactive prompt. These trials do not establish a need for either feature or a performance change.

## Engineering backlog

These items concern the existing review workflow. They do not gate local comparison.

- Bound Git output, manifest size, and command duration.
- Improve supported declaration contexts and regression coverage.
- Consider a combined evidence acquisition command after trying the separate commands with release notes.
- Distinguish equal SemVer precedence from identical version strings.
- Simplify trusted `gh` PATH discovery. Review any change to the trust boundary separately.

Address review correctness and safety issues across milestones.

## Non-goals

- Implementing an independent vulnerability matching engine.
- Automatically updating project dependencies.
- Guaranteeing backward compatibility or upgrade safety.
- Reconstructing the complete resolved dependency graph.
- Supporting other ecosystems before validating the Go workflow.

## Design principles

For the existing `review` command, preserve these principles.

- Review actual staged changes.
- Keep evidence evaluation separate from the blocking decision.
- Preserve evidence provenance and coverage.
- Distinguish unknown information from successful checks.
- Keep individual review checks independent.
- Preserve policy behavior until an explicit policy change.
