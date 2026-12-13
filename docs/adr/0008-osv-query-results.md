# ADR 0008. Trust OSV query results for online reviews

Status — Proposed, 2026-12-13.

## Context

In the [source comparison](../research/go-vulnerability-sources.md), OSV-Scanner found both expected IDs in the official archive. It silently missed both when we removed or corrupted the records in disposable copies. The trusted digest detects those changes. It cannot establish whether upstream sources supplied every relevant record. The OSV API offers ordered query results and explicit page boundaries without a local refresh process. Its responses expose no common database revision.

## Proposal

Prefer OSV v1 querybatch for the [online review](0007-online-review-flow.md). Trust OSV to ingest advisories and match exact versions. Accept the [batch contract](https://google.github.io/osv.dev/post-v1-querybatch/) as the boundary for lookup completion. vee checks evidence it can observe.

The [network policy](../specs/network-policy.md) requires a local detector. For online vulnerability lookups only, allow explicitly authorized HTTPS requests to `api.osv.dev`. The caller must approve the destination and public module coordinates at invocation. This authorization covers batch queries and any necessary advisory IDs for identity checks. Repository files cannot grant permission.

1. Bind exact targets to the staged review. Exclude private modules, including all `GOPRIVATE` matches, and unauthorized targets before dispatch. Mark excluded required targets incomplete.
2. Send each Before and After pair in the same initial batch. Require HTTP 200, valid structured results and one ordered slot per input. Continue each token with its original query until terminal. Preserve the mapping when the batch shrinks.
3. Keep validated findings even after a failure. Mark affected targets incomplete on missing or ambiguous slots, invalid data, transport errors, throttling or unfinished pagination. Never treat these gaps as empty results.
4. Record the endpoint, API version, observation times, target mapping, page completion and returned IDs. Record unavailable server build and database revision as unknown. For a completed empty target, report “OSV reported no known vulnerabilities for this module version at lookup time.”

## Comparison and limits

For this online profile only, allow a pair from the same review and initial batch with both lookups complete. Keep the [existing correspondence and identity checks](../specs/evidence.md#vulnerability-observations-and-comparisons). Do not combine cached results from different requests or reviews. If a required pair cannot be compared, keep Unknown and block under ADR 0007.

Match identical source IDs first. When different IDs require an identity check, fetch their records from `GET /v1/vulns/{id}` and check explicit aliases. For example, [the API study](../research/osv-api-coverage.md#live-observation-and-reproduction) links GO-2021-0053 and GHSA-c3h9-896r-86jm to the same vulnerability. Preserve both IDs. If required details are unavailable, conflicting or inconclusive, mark the comparison Unknown and block. Advisory details cannot change the applicability reported by the batch.

This replaces the pinned provider build and shared read-only revision prerequisites for that profile. A batch narrows the observation window. OSV may still update between queries or pages. Report which IDs OSV returned on each side. An ID seen only Before does not prove the upgrade fixed the vulnerability. Silent omissions and ingestion lag remain accepted risks. Revisit this choice if evidence shows that OSV serves incomplete queries as terminal results.

The proposal leaves the existing offline workflow and scanner exit handling unchanged. A provider result alone cannot decide whether the entire staged review passes.
