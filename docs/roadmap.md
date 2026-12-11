# Roadmap

## Product direction

vee is a local CLI for reviewing staged Go dependency changes before committing them. It helps developers make decisions about the updates they have selected, whether they made the changes manually or started from an automated update.

vee complements dependency update tools and vulnerability scanners. It reviews vulnerability changes and Go version requirements using local evidence. Version metadata review is in Phase 2.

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

Configurable policy for Go versions is part of [Phase 5](#phase-5--upgrade-review-policy).

### Phase 2 — Release metadata

The version metadata increment reports version changes, pre-releases, pseudo-versions and Go Module Proxy version creation timestamps. It uses separate explicit acquisition and offline review commands. The check is advisory and preserves independent policy results. See the [version metadata contract](specs/version-metadata.md).

Offline verification covers acquisition and review with a cached public module fixture. See the [verification record](specs/version-metadata.md#verification).

- Add module retraction review with its own freshness model.
- Preserve provenance and show missing metadata across release checks.

### Phase 3 — Release notes

- Collect release notes for the reviewed version range.
- Support explicitly mapped upstream repositories.
- Report partial or unavailable release information.

### Phase 4 — Vulnerability evidence integration

- Adopt an established detector under a [verified provider profile](specs/evidence.md#scanner-adoption-gate).
- Build a reproducible evidence producer with real upstream inputs.
- Preserve exact-target coverage, provenance, and dataset freshness.
- Verify import and staged review with a built vee binary under network isolation.
- Verify that fresh evidence can change a review decision with the same binary and policy.

### Phase 5 — Upgrade review policy

- Define configurable policies for independent review checks.
- Improve recovery guidance and test pre-commit integration.
- Test the workflow in real Go projects.

## Engineering backlog

- Bound Git output, manifest size, and command duration.
- Improve supported declaration contexts and regression coverage.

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
