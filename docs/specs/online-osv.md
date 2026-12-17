# Online OSV lookups for staged Go changes

Status — Design accepted. The staged review CLI supports explicit OSV lookups and advisory comparison.

[ADR 0007](../adr/0007-online-review-flow.md) limits the supported design to online review. The [offline implementation](offline-vuln.md) and its tests are retained.

[ADR 0007](../adr/0007-online-review-flow.md) defines the review flow. [ADR 0008](../adr/0008-osv-query-results.md) delegates ingestion, matching and database maintenance to OSV. The [online evidence contract](evidence.md#online-osv-profile) uses one initial batch as the comparison boundary in place of a pinned build and shared database revision.

## Plan and authorize

Start with the required sides from one staged snapshot. Keep each declaration and its Before or After role when mapping queries to exact Go module paths and versions. A proven absence needs no query. An unresolved side remains incomplete.

Require the caller to approve HTTPS access to `api.osv.dev` and each public module and version for this invocation. This includes advisory IDs needed to compare authorized results. Repository files cannot grant access. Exclude private modules, including all `GOPRIVATE` matches, even with caller approval. Never redirect requests to another host.

Use `vee review --staged --allow-osv` to approve the OSV destination. Repeat `--allow-osv-target MODULE@VERSION` for the exact public coordinates approved for this run. Read `GOPRIVATE` from the process environment. The OSV mode rejects `--evidence` and accepts the existing supporting evidence flags. A review without `--allow-osv` uses the local review path.

Record excluded required sides as NotChecked with a reason. Check each side's version and permission separately. Query eligible sides even when the other side has an unsupported version or lacks approval. With no eligible targets, send no requests.

## Collect observations

See the [OSV API client contract](internal/adapter/osv/README.md) for the request and response handling used by the adapter.

After checking each side independently, include each distinct eligible Go module path and version once in the initial batch. Keep the order in which eligible coordinates first appear. An excluded side cannot reuse an observation from another declaration.

Send both eligible sides of each pair together in the initial `POST /v1/querybatch`. Record the snapshot, endpoint, API version, observation times, ordered targets, page status and original advisory IDs. Reject an initial batch with more than 1,000 distinct eligible coordinates before network access. Send each initial batch as a single request. Report the server build and database revision as unknown.

Require HTTP 200 and a valid result array with one slot per submitted query. Map slots by position within that request. Reject ambiguous mappings for the entire response. When the mapping is intact, isolate invalid slots and keep valid siblings.

Each slot must be a JSON object. If present, `vulns` must be an array of objects with nonempty string IDs, and `next_page_token` must be a nonempty string. A valid slot with no `next_page_token` ends the lookup.

Follow each continuation token with its original query. Carry the target mapping forward as the pending set shrinks. Bound request time, page count and response size. A repeated token for the same query, exhausted limit, malformed page or request failure leaves affected lookups incomplete. Preserve validated IDs from earlier pages and record the failure reason.

Only a valid terminal page after all preceding pages establishes completion. If the completed lookup yielded no IDs, report “OSV reported no known vulnerabilities for this module version at lookup time.” This statement carries no guarantee of ingestion completeness or freshness.

Share a 30-second collection deadline across batch and advisory detail requests. Reports preserve the order of queried coordinates and link each queried declaration side to its zero-based position in the initial batch. Each side that shares a position keeps its own coverage and findings, including partial results and failure reasons. Compare each declaration independently. Unqueried sides show their absence or the reason they were skipped.

## Compare and decide

Require established correspondence and complete results from the same review and initial batch for two present sides. Apply the [comparison rules](evidence.md#vulnerability-observations-and-comparisons) for a proven addition or deletion. Never fill a gap with cached observations from another batch.

Match identical IDs first. When different IDs need reconciliation, request their records from `GET /v1/vulns/{id}` and check explicit aliases. Request details for IDs already matched by equality only if a remaining difference could depend on their aliases. Preserve the batch findings on both sides. Detail records supply identity evidence only. Apply these rules to unmatched IDs.

- An explicit alias match means the same advisory is still reported.
- When both detail records are valid and consistent but show no alias match, compare the IDs as distinct advisories within OSV. The underlying vulnerabilities could still be related.
- Missing, conflicting or inconclusive identity evidence leaves the required comparison Unknown.

Compare sets of advisory identities. Count duplicates once and keep the original IDs for reporting. Any identity found only in After counts as newly reported, even if others persist or disappear.

Permuting the IDs returned by OSV must preserve the comparison outcome. A conflict in an alias group that has no initially unmatched ID does not make another group's comparison unknown.

The JSON report records the ID, explicit aliases and observation time of each successful advisory detail lookup in `online_osv.identity_evidence`. Each change references the records its comparison consulted in `osv_identity_ids`, including records reused from the same review. The Before and After finding lists preserve the original batch observations.

### Advisory detail failures

Each change lists failed detail lookups in consultation order in `osv_detail_failures`. Omit the array when empty. Each entry contains the requested advisory `id` and a classified `reason`. Show both under the declaration in terminal output. Reuse a failed lookup across declarations and report it on each comparison that consulted it.

Use the same failure codes as batch lookups, including `osv_http_404`, `osv_http_429`, `osv_timeout`, `osv_canceled` and `osv_invalid_response`. Use `osv_invalid_id` when the client rejects an advisory ID before sending a request. Use `osv_request_failed` for unclassified errors. Exclude raw bodies and transport error text. A canceled detail lookup can appear in a completed report. Canceling the CLI invocation still exits with status 130.

Report coverage separately from comparison and policy. Under ADR 0007, fatal errors take precedence over incomplete evidence, which takes precedence over newly reported findings.

## Acceptance cases

Use a recording fake transport. Assert request destinations, bodies, counts and ordering as well as the report. Assume all other checks pass unless stated.

| Input or simulated response | Expected observation and review outcome |
| --- | --- |
| No required targets | No requests. Allow, exit 0. |
| All required targets private or unauthorized | No requests. Record exclusions and block, exit 3. |
| Only After is authorized and public, Before is private | Send only After. Keep its findings. Comparison Unknown, exit 3. |
| Before is authorized and After has an unsupported version | Send only Before. Keep its findings. Comparison Unknown, exit 3. |
| Before ends empty, After returns an ID on its second page | Continue only After in slot zero. Newly reported, exit 4. |
| 501 manifests with the same upgrade | Send two queries and link every declaration to the same two positions. |
| 1,000 distinct eligible coordinates plus repeated declarations | Send one initial request with 1,000 queries. |
| More than 1,000 distinct eligible coordinates | Send no requests. Record the batch limit as incomplete, exit 3. |
| Both sides end empty | Two complete lookups. Allow, exit 0. |
| One slot for two inputs | Assign neither result. Both incomplete, exit 3. |
| Before ends empty, After yields an ID then HTTP 429 or a repeated token | Keep Before complete and the After ID. After incomplete, exit 3. |
| Two complete results from separate initial batches | Keep observations. Comparison Unknown, exit 3. |
| Before has A and B, After has B and C, all distinct | A is no longer reported, B persists and C is new. Block, exit 4. |
| Before has A, After has A twice | Still reported once. Allow, exit 0. |
| Before has A, After has B, valid details show no alias match | A is no longer reported and B is newly reported. Block, exit 4. |
| Different IDs with confirmed aliases | Preserve both IDs. Still reported, exit 0. |
| Before has A and B. After has A and C. B and C share an alias. | Skip details for A. Report both identities as still reported, exit 0. |
| Required alias request fails | Preserve batch findings, complete coverage and successful details. Report the ID and cause alongside `advisory_identity_unavailable`. Comparison Unknown, exit 3. |
| A shared ID lookup fails but another alias resolves the difference | Report the failed lookup and keep the confirmed match. Allow, exit 0. |
| Proven addition with a finding and a separate required lookup failure | Query only the present side of the addition. Report the new finding and block, exit 3. |

### JSON slot validation

Assume HTTP 200, a correctly sized result array and a complete empty Before lookup. For each invalid After slot, keep Before complete and block the review.

| After slot | Expected result |
| --- | --- |
| `{}` | Complete and empty, exit 0. |
| `{"vulns":[]}` | Complete and empty, exit 0. |
| `null` | Incomplete, exit 3. |
| `{"vulns":"invalid"}` | Incomplete, exit 3. |
| `{"vulns":[{"id":""}]}` | Incomplete, exit 3. |
| `{"next_page_token":123}` | Incomplete, exit 3. |
| `{"next_page_token":""}` | Incomplete, exit 3. |

## Run the Go example

Run the [review example](../../experiments/osv-api/review_test.go) from the repository root.

```sh
go test -v -count=1 -run TestReviewDemo ./experiments/osv-api
```

The example uses an in-memory batch simulation for one preauthorized upgrade and synthetic advisory IDs. Edit the sequence of requests and responses in the table to try another scenario. Either side or both sides can continue to a second page. Each case checks the ordered queries and tokens for every request. It also prints and checks the decision label and proposed review exit code.

The example assumes established correspondence and uses IDs that need no further alias resolution. It skips Git capture, authorization, HTTP, JSON decoding and alias resolution.
