# ADR 0007. Define the online review flow

Status — Proposed, 2026-12-12.

## Context

vee reviews staged Go dependency changes to help a developer decide whether to proceed with an upgrade. The current [offline review](../specs/offline-vuln.md) reads prepared evidence files. The proposed workflow moves evidence collection into the review invocation. Developers grant permission for external requests for the dependencies under review.

## Proposal

This proposal limits support to one online review workflow that collects evidence during the invocation. It excludes offline review for now because vee cannot yet guarantee the freshness and completeness of advisory data offline. The existing offline review implementation can remain in place.

Within the online workflow, the vulnerability provider can query a live service or check exact targets against a prepared dataset. Select the provider approach after the [comparison below](#next-pr-compare-vulnerability-data-sources).

Evidence evaluation records findings, coverage, and provenance. Blocking policy decides whether the staged changes can proceed. A failed or incomplete required vulnerability lookup, incomparable observations, or conflicting advisory identity produces UNKNOWN and blocks the review.

Accept an empty result only when the validated [provider contract](../specs/evidence.md#vulnerability-observations-and-comparisons) establishes that the provider completed the lookup for the exact module and version. An empty response or a successful exit alone cannot establish coverage.

Supporting checks, such as Go requirements, version metadata, retraction, and release notes, report gaps as advisory information.

## Review flow

```mermaid
flowchart TD
    start["Start staged review"] --> snapshot["Capture Git HEAD and index"]
    snapshot --> plan["Plan exact changed dependency targets"]
    plan --> targets{"Any targets to check?"}
    targets -->|Yes| authorize["Check destination and module authorization<br/>Exclude private data"]
    authorize -->|Authorized targets only| collect["Collect required vulnerability observations<br/>Collect supporting evidence"]
    authorize -->|Excluded required targets| evaluate
    collect --> evaluate["Evaluate coverage, identity, and comparability<br/>Record findings and incomplete reasons"]
    evaluate --> policy["Apply blocking policy"]
    targets -->|No| policy
    policy --> revalidate["Revalidate the Git snapshot"]
    revalidate --> fatal{"Fatal execution or revalidation error?"}
    fatal -->|Yes| error["Review failed · exit 1"]
    fatal -->|No| incomplete{"Any required check or scope incomplete?"}
    incomplete -->|Yes| blockIncomplete["BLOCK · exit 3"]
    incomplete -->|No| introduced{"Any newly reported vulnerability?"}
    introduced -->|Yes| blockFinding["BLOCK · exit 4"]
    introduced -->|No| allow["ALLOW · exit 0"]
```

With no targets to check, skip external requests. Planning still records unsupported scope as a blocker. A required target with no permitted lookup remains incomplete. Keep data for private modules local. This includes modules matched by `GOPRIVATE`.

For release notes, use only trusted repository mappings that the caller supplies. The caller must separately approve each destination and module coordinate under the [network policy](../specs/network-policy.md). Mappings cannot grant network access. Repository files and staged changes cannot grant access or override the caller's choice of destination.

Independent collectors may run concurrently within a shared deadline and concurrency limit. Wait for the required results before deciding.

A timeout or provider error that leaves a required lookup incomplete returns exit status `3`. Fatal capture and output errors return exit status `1`.

The report keeps available findings and failure reasons, including when a blocker takes precedence over a confirmed new finding.

## Next PR: Compare vulnerability data sources

Run the same exact Go module and version fixtures against a live lookup and against a prepared dataset with an established matcher. Include a known finding, a successful empty result, a failing or partial lookup, and a Before/After pair. Record the provider, version or dataset identity, commands, and observed results for each path. Use the existing [provider investigation](0005-delegate-vulnerability-detection.md#adoption-status) to select practical candidates.

| Decision criterion | Evidence to collect |
| --- | --- |
| Coverage and failures | Show how the provider establishes completion for each target and distinguishes a successful empty result from an error or partial response. |
| Advisory data freshness and completeness | Show how each provider establishes the freshness and completeness of its advisory data. Record how it handles stale data or data it cannot verify. |
| Comparison and provenance | Record what each path can establish about Before and After using a common data revision or a documented substitute. Record any limits on reproducing the outcome. |
| Operational cost | Record setup and maintenance steps, including data refresh or request limits. Measure review latency with comparable fixtures and state the conditions. |
| Data exposure | Record which module and version data leaves the machine, who receives it, and how private coordinates are excluded. |

Recommend a candidate only after showing that it supports complete lookups, comparable results, and the required trust boundary. Include the evidence for advisory data freshness and completeness in the recommendation. Report remaining gaps if neither candidate meets those conditions.
