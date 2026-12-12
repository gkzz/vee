# Roadmap

## Product direction

vee is a local CLI for reviewing staged Go dependency changes before committing them. It helps developers make decisions about the updates they have selected, whether they made the changes manually or started from an automated update.

vee complements dependency update tools and vulnerability scanners. It reviews vulnerability changes, Go version requirements, release metadata, and module retractions using local evidence.

## Implementation milestones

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

Configurable policy for Go versions is part of [Phase 5](#phase-5--upgrade-review-usability).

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

### Phase 4 — Vulnerability evidence integration

- Phase 4a verified the [OSV-Scanner v2.7.1 profile](research/osv-scanner-v2.7.1-profile.md) and [Grype v0.122.1 profile](research/grype-provider-profile.md). Both were deferred because their tested profiles cannot reliably distinguish a completed no-finding lookup from an internal failure. Provider adoption remains open.
- Phase 4b builds a reproducible evidence producer after a provider passes the [scanner adoption gate](specs/evidence.md#scanner-adoption-gate). Preserve exact-target coverage, provenance, and dataset freshness.
- Phase 4c verifies evidence import and staged review with a built vee binary under network isolation. Verify that fresh evidence can change a decision with the same binary and policy.
- Keep 4b and 4c on hold until a provider profile establishes per-target completion and propagates relevant database errors.

### Phase 5 — Upgrade review usability

#### Phase 5a — Vulnerability coverage policy

Implemented. Separate evidence evaluation from the blocking decision. Keep the default required policy fail closed. An explicitly selected advisory policy reports eligible vulnerability coverage gaps as warnings while preserving UNKNOWN results. See [ADR 0006](adr/0006-separate-review-policy.md) and the [review policy contract](specs/cli.md#default-policy-and-exit-status).

#### Phase 5b — Combined evidence acquisition

Combine the existing Go requirements, version metadata, retraction, and release notes acquisition commands. Add vulnerability evidence only after Phase 4 provider adoption.

#### Phase 5c — Pre-commit integration

Document and verify a caller-managed hook that runs the staged review and propagates its status.

#### Phase 5d — Dogfooding

Use vee against real Go dependency updates and refine its review output from observed use.

Policies for Go requirements, version metadata, retractions, and release notes remain future work. Those checks keep their current advisory behavior.

## Engineering backlog

- Bound Git output, manifest size, and command duration.
- Improve supported declaration contexts and regression coverage.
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

- Review actual staged changes.
- Keep evidence acquisition separate from offline review.
- Preserve evidence provenance and coverage.
- Distinguish unknown information from successful checks.
- Keep individual review checks independent.
- Preserve policy behavior until an explicit policy change.
