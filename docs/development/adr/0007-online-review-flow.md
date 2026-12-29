# ADR 0007. Define the online review flow

Status — Superseded by [ADR 0010](0010-deterministic-dependency-diffs.md). Originally accepted on 2026-12-13.

## Context

vee reviews staged Go dependency changes to help a developer decide whether to proceed with an upgrade. The current [offline review](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/offline-vuln.md) reads prepared evidence files. The design moves evidence collection into the review invocation. Developers grant permission for external requests for the dependencies under review.

## Decision

Support one online review workflow that collects evidence during the invocation. Offline review is outside the supported scope because vee cannot yet establish the freshness and completeness of advisory data offline. Keep the existing offline implementation and tests.

The [source comparison](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/research/go-vulnerability-sources.md) found that neither candidate meets all current evidence requirements. [ADR 0008](0008-osv-query-results.md) adopts OSV for online vulnerability lookups and defines when targets from one initial batch can be compared. OSV exposes no shared database revision.

Evidence evaluation records findings, coverage, and provenance. Blocking policy decides whether the staged changes can proceed. A failed or incomplete required vulnerability lookup, incomparable observations, or conflicting advisory identity produces UNKNOWN and blocks the review.

Accept an empty result only when the validated [provider contract](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/evidence.md#vulnerability-observations-and-comparisons) establishes that the provider completed the lookup for the exact module and version. An empty response or a successful exit alone cannot establish coverage.

Supporting checks, such as Go requirements, version metadata, retraction, and release notes, report gaps as advisory information.

## Implementation evidence

The staged CLI implements the online review path and related reporting behavior. [PR #45](https://github.com/gkzz/vee/pull/45) added recovery guidance for blocked online reviews. [PR #46](https://github.com/gkzz/vee/pull/46) deduplicated eligible module and version coordinates within one initial OSV batch. [PR #47](https://github.com/gkzz/vee/pull/47) added evidence-linked suggested checks to online and retained offline reports. [PR #48](https://github.com/gkzz/vee/pull/48) reports the advisory ID and classified cause when an identity detail lookup fails. Their contracts and coverage are linked from the [CLI](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/cli.md), [online OSV](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/online-osv.md), and [offline review](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/offline-vuln.md) specifications.

Without `--allow-osv`, the CLI keeps the local review path and reads locally supplied evidence files. With `--allow-osv`, it collects vulnerability observations from OSV. Supporting checks still read separately prepared evidence files. The retained local path and its tests do not establish a supported offline vulnerability-provider profile. See the [pre-commit integration](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/cli.md#pre-commit-integration) for how the hook invokes review.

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

For release notes, use only trusted repository mappings that the caller supplies. The caller must separately approve each destination and module coordinate under the [network policy](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/network-policy.md). Mappings cannot grant network access. Repository files and staged changes cannot grant access or override the caller's choice of destination.

Independent collectors may run concurrently within a shared deadline and concurrency limit. Wait for the required results before deciding.

A timeout or provider error that leaves a required lookup incomplete returns exit status `3`. Fatal capture and output errors return exit status `1`.

The report keeps available findings and failure reasons, including when a blocker takes precedence over a confirmed new finding.

<a id="next-pr-compare-vulnerability-data-sources"></a>

## Vulnerability source comparison

The [live API study](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/research/osv-api-coverage.md) and [prepared archive study](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/research/prepared-go-advisories.md) used the same Go module versions. The API exposed page boundaries for each query. The scanner could silently miss findings when records were missing or unreadable, even when both lookups used the same archive.

The comparison covers lookup failures, advisory freshness, reproducibility, operating costs and data exposure. Neither study established complete upstream ingestion. The online profile accepts this uncertainty and requires the caller to approve disclosure of public module coordinates.
