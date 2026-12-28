# ADR 0008. Trust OSV query results for online reviews

Status — Superseded by [ADR 0010](0010-deterministic-dependency-diffs.md). Originally accepted on 2026-12-13.

## Context

In the [source comparison](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/research/go-vulnerability-sources.md), OSV-Scanner found both expected IDs in the official archive. It silently missed both when we removed or corrupted the records in disposable copies. The trusted digest detects those changes. It cannot establish whether upstream sources supplied every relevant record. The OSV API offers ordered query results and explicit page boundaries without a local refresh process. Its responses expose no common database revision.

## Decision

The [online lookup specification](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/online-osv.md) gives the acceptance cases for this decision.

Use OSV v1 querybatch for the [online review](0007-online-review-flow.md). Delegate advisory ingestion, database maintenance and exact-version matching to OSV. Accept the [batch contract](https://google.github.io/osv.dev/post-v1-querybatch/) as the boundary for lookup completion. vee checks evidence it can observe.

The [network policy](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/network-policy.md#online-osv-requests) permits explicitly authorized HTTPS requests to `api.osv.dev` for online vulnerability lookups. The caller must approve the destination and public module coordinates at invocation. This authorization covers batch queries and any necessary advisory IDs for identity checks. Repository files cannot grant permission.

1. Bind exact targets to the staged review. Exclude private modules, including all `GOPRIVATE` matches, and unauthorized targets before dispatch. Mark excluded required targets incomplete.
2. Send both present and eligible sides of each Before and After pair in the same initial batch. A side proven absent needs no query. Require HTTP 200, valid structured results and one ordered slot per input. Continue each token with its original query until terminal. Preserve the mapping when the batch shrinks.
3. Keep validated findings even after a failure. Mark affected targets incomplete on missing or ambiguous slots, invalid data, transport errors, throttling or unfinished pagination. Never treat these gaps as empty results.
4. Record the endpoint, API version, observation times, target mapping, page completion and returned IDs. Record unavailable server build and database revision as unknown. For a completed empty target, report “OSV reported no known vulnerabilities for this module version at lookup time.”

After checking authorization independently for each declaration side, include each distinct eligible module and version coordinate once in the initial `/v1/querybatch` request, preserving first-seen order. This reduces repeated queries within one HTTP request. Link each eligible side to its query position while keeping its own coverage, findings, and comparison result. Do not combine observations from different reviews or batches. See the [online OSV contract](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/online-osv.md#collect-observations) and [PR #46](https://github.com/gkzz/vee/pull/46).

Cache advisory detail results by ID for one review, including both successful responses and failures. Reuse those results across declarations that request the same ID. Keep successful identity evidence and report the requested ID and classified cause of a failed detail lookup. The comparison remains Unknown when required identity evidence is unavailable. A failed optional lookup does not discard a comparison already established by enough successful evidence. See [advisory detail failures](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/online-osv.md#advisory-detail-failures) and [PR #48](https://github.com/gkzz/vee/pull/48).

## Alternatives considered

[ADR 0005](https://github.com/gkzz/vee/discussions/69) proposes delegating vulnerability detection. [ADR 0007](0007-online-review-flow.md) defines the online workflow. This ADR considers which interface vee should use to delegate detection.

### External scanner binary

vee could invoke OSV-Scanner or Grype as a subprocess. The scanner handles matching and may manage its own database. vee would need to manage binary distribution, version compatibility and process isolation. It would also have to interpret each scanner's output and exit codes to explain whether it checked each target. The [scanner experiment](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/research/prepared-go-advisories.md) shows how a package row and exit code 0 can hide a record failure.

### Remote vulnerability API (selected)

OSV handles matching, advisory ingestion and database maintenance. Its ordered responses let vee trace each finding to a requested module version and identify which lookups remain incomplete after a page fails. This avoids distributing scanner binaries or refreshing a local dataset. Reviews depend on service availability and trust OSV's data quality. The API exposes no immutable revision shared by both sides.

### Advisory database access

vee could query a remote database or load a prepared dataset. A versioned snapshot can make a comparison reproducible. Unless the service provides matching, vee would need to integrate a separate matcher and maintain compatibility with the advisory schema. It would also need to assess integrity, completeness and freshness. Prepared datasets add refresh and validation steps.

The experiment paired a prepared archive with a scanner binary. We did not test a direct connection to a remote database.

### Selection rationale

vee identifies review targets, evaluates evidence, compares observations and applies policy. We chose the OSV API because it keeps matching and database operations with the provider while letting vee explain which targets it checked and where collection failed.

Low maintenance cost, clear responsibilities, explicit failure handling and explainable evidence matter more than lookup speed. Advisory freshness also matters. Delegating updates to OSV avoids a local refresh schedule, but leaves ingestion completeness and per-query freshness unverified. We accept limited reproducibility for online reviews. Revisit this choice if reviews need an exact replay against a fixed revision. Offline review is outside the supported scope.

## Comparison and limits

For this online profile only, allow a pair from the same review and initial batch with both lookups complete. Keep the [existing correspondence and identity checks](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/evidence.md#vulnerability-observations-and-comparisons). Do not combine cached results from different requests or reviews. If a required pair cannot be compared, keep Unknown and block under ADR 0007.

Match identical source IDs first. When different IDs require an identity check, fetch their records from `GET /v1/vulns/{id}` and check explicit aliases. For example, [the API study](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/research/osv-api-coverage.md#live-observation-and-reproduction) links GO-2021-0053 and GHSA-c3h9-896r-86jm to the same vulnerability. Preserve both IDs. If required details are unavailable, conflicting or inconclusive, mark the comparison Unknown and block. Advisory details cannot change the applicability reported by the batch.

The online OSV profile requires neither a pinned provider build nor an immutable database revision. A batch narrows the observation window. OSV may still update between queries or pages. Report which IDs OSV returned on each side. An ID seen only Before does not prove the upgrade fixed the vulnerability. Silent omissions and ingestion lag remain accepted risks. Revisit this choice if evidence shows that OSV serves incomplete queries as terminal results.

The existing offline implementation and tests remain available as development artifacts. A provider result alone cannot decide whether the entire staged review passes.
