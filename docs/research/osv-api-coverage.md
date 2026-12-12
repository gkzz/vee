# OSV API lookup coverage

Defer adoption for the [online review](../adr/0007-online-review-flow.md). Both queries returned all pages under the OSV API contract. The observations leave internal lookup completion, upstream ingestion completeness and a shared dataset revision unverified. Under the [evidence contract](../specs/evidence.md#vulnerability-observations-and-comparisons), the comparison remains Unknown.

## Shared fixtures for #29, #30 and #31

Use the exact Go module `github.com/gogo/protobuf` from [the scanner experiment](osv-scanner-v2.7.1-profile.md). On 2026-12-12 UTC the [Go module index](https://vuln.go.dev/index/modules.json) listed only [GO-2021-0053](https://vuln.go.dev/ID/GO-2021-0053.json) for this path. Its range ends at 1.3.2. This independent check bounds the negative control to that index and date. OSV and the Go index can share source records.

| ID | Side and version | Expected from the Go index | Live OSV batch observation |
| --- | --- | --- | --- |
| P1 | Before v1.3.1 | GO-2021-0053 applies | Slot 0 returned GHSA-c3h9-896r-86jm and GO-2021-0053. Both identify CVE-2021-3121. |
| P2 | After v1.3.2 | No matching Go index record | Slot 1 returned an empty object. |

Both slots reached a terminal page. Keep the P1 IDs. P2 agrees with the control, but the empty object alone cannot prove a complete internal lookup. Do not infer a removal across unverified revisions.

## Live observation and reproduction

On 2026-12-12 UTC, two anonymous HTTPS POST requests from the development workspace returned the same ordered results. Each request covered both targets in one page. The second request took 0.459 seconds end to end and returned HTTP 200. This single timing includes connection setup. Only the summary survives from these first two requests.

A fresh batch at 2026-12-12 14:27:43 UTC returned the same results in 0.446 seconds (HTTP 200). The [observation directory](../../experiments/osv-api/observations/2026-12-12/) contains the request, raw batch and advisory responses, and the matching Go index entry. The [metadata](../../experiments/osv-api/observations/2026-12-12/metadata.json) records local UTC start times and curl timings in request order. The local clock moved backwards during collection. Use the recorded durations for latency. The capture preserves the responses but supplies no database revision.

Run these commands to repeat the checks against current data.

```sh
curl -sS --max-time 15 -w ' %{http_code} %{time_total}' -H 'Content-Type: application/json' -d '{"queries":[{"package":{"ecosystem":"Go","name":"github.com/gogo/protobuf"},"version":"v1.3.1"},{"package":{"ecosystem":"Go","name":"github.com/gogo/protobuf"},"version":"v1.3.2"}]}' https://api.osv.dev/v1/querybatch
curl -fsS https://vuln.go.dev/index/modules.json | python3 -c 'import sys,json;print([m for m in json.load(sys.stdin) if m["path"]=="github.com/gogo/protobuf"])'
curl -fsS https://vuln.go.dev/ID/GO-2021-0053.json
curl -fsS https://api.osv.dev/v1/vulns/GO-2021-0053
curl -fsS https://api.osv.dev/v1/vulns/GHSA-c3h9-896r-86jm
```

Check the `aliases` arrays in the two OSV detail responses. The [GO record](../../experiments/osv-api/observations/2026-12-12/osv-go.json) lists GHSA-c3h9-896r-86jm. The [GHSA record](../../experiments/osv-api/observations/2026-12-12/osv-ghsa.json) lists GO-2021-0053. Both list CVE-2021-3121. The batch returned only IDs and modification times for these findings.

OSV received two public advisory IDs in the detail requests. The batch sent the ecosystem, public module path and versions. The two Go database GET requests used an index path and a public advisory ID. No local database setup or refresh was necessary.

## API guarantees and evidence limits

The [batch contract](https://google.github.io/osv.dev/post-v1-querybatch/) guarantees that response slots follow input order. A result without `next_page_token` ends that query. OSV has returned all results for it. Send each continuation token with its original query and map the smaller batch back to its original slots.

| Question | Evidence for P1 and P2 |
| --- | --- |
| Did the client receive every page? | Yes. Neither slot included a continuation token. |
| Did every internal lookup complete? | Unverified. The response exposes no independent status for internal matching. |
| How current and complete was the dataset? | Unknown for this batch. P1 timestamps describe changes to individual records. P2 had no timestamp. |
| Can vee compare the two sides? | Unknown. A single batch supplies no evidence that both queries used the same read-only revision. |

The [OSV FAQ](https://google.github.io/osv.dev/faq/) sets a freshness target of at most 15 minutes of lag for data sources 99.5% of the time. It also describes how data quality problems can prevent imports. The target cannot establish the lag or missing records for an individual response. The GHSA and GO modification dates (2026-09-10 and 2026-02-04) identify neither ingestion times nor a dataset revision.

OSV targets 99.9% API availability over seven days and querybatch latency of 500 ms at P50 and six seconds at P95. The live timings cannot establish these percentiles. The FAQ reports no current API rate limit. The 429 case below is synthetic. The live requests exercised no pagination or failure paths.

## Simulated controls

Run `python3 experiments/osv-api/probe.py` from the repository root. Repeat with `python3 -O experiments/osv-api/probe.py` to check optimized mode. The [probe](../../experiments/osv-api/probe.py) intercepts every request in memory. Terminal means the response has no remaining page token. The probe models positional slots and continuation failures only. It stops after three requests. Null vulnerability lists, missing IDs, malformed tokens, timeouts and connection errors remain untested.

| ID | Simulated input | Expected and observed result | Requests |
| --- | --- | --- | --- |
| pages | P1 returns synthetic A and a token. P2 ends empty. | Only P1 continues and returns B. Both slots terminate. | 2 |
| second_only | Only P2 returns A and a token. | P2 keeps A and B. P1 stays empty. | 2 |
| distinct_tokens | Both slots return distinct tokens. | Each query uses its own token. Only P1 returns B. | 2 |
| second_outlasts_first | P1 ends on page two. P2 continues. | P1 keeps B. P2 keeps A and B in its original slot. | 3 |
| page_limit | P2 still has a token after three requests. | P2 stays incomplete with A and B. P1 stays terminal with B. | 3 |
| omitted | One slot for two queries | Both incomplete because the missing position is unknown. | 1 |
| partial | Empty result list on continuation | P1 incomplete with A retained. P2 stays terminal. | 2 |
| initial_failure | The first batch returns 503. | Both public queries report HTTP 503 with no findings. | 1 |
| 503 | Continuation fails | P1 incomplete with A retained. P2 stays terminal. | 2 |
| 429 | Continuation hits a rate limit | Same outcome as 503. No retry. | 2 |
| private | Include synthetic example.org/private/key v1.0.0 in every case | Excluded before dispatch. Zero private queries. | 0 extra |

All ten tests passed in both modes on 2026-12-12. The private control uses a fixed prefix in the probe. Production GOPRIVATE matching and transport isolation remain unverified. A provider that silently substitutes an empty slot for a failed lookup would defeat positional checks. Resolving that gap requires upstream completion guarantees and evidence of a consistent data revision or a separately reviewed comparison rule.
