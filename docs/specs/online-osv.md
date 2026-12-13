# Online OSV lookups for staged Go changes

Status — Proposed. The [offline review](offline-vuln.md) remains unchanged.

[ADR 0007](../adr/0007-online-review-flow.md) defines the proposed review flow. [ADR 0008](../adr/0008-osv-query-results.md) explains why this profile would trust OSV for ingestion and matching. Only this profile would permit remote vulnerability queries and substitute a single initial batch for the pinned build and shared revision required by the [evidence contract](evidence.md#vulnerability-observations-and-comparisons).

## Plan and authorize

Start with the required sides from one staged snapshot. Keep each declaration and its Before or After role when mapping queries to exact Go module paths and versions. A proven absence needs no query. An unresolved side remains incomplete.

Require the caller to approve HTTPS access to `api.osv.dev` and each public module and version for this invocation. This includes advisory IDs needed to compare authorized results. Repository files cannot grant access. Exclude private modules, including all `GOPRIVATE` matches, even with caller approval. Never redirect requests to another host.

Record excluded required sides as NotChecked with a reason. Query eligible sides even when their counterpart is excluded. With no eligible targets, send no requests.

## Collect observations

Send both eligible sides of each pair together in the initial `POST /v1/querybatch`. Record the snapshot, endpoint, API version, observation times, ordered targets, page status and original advisory IDs. Report the server build and database revision as unknown.

Require HTTP 200 and a valid result array with one slot per submitted query. Map slots by position within that request. Reject ambiguous mappings for the entire response. When the mapping is intact, isolate invalid slots and keep valid siblings.

Follow each continuation token with its original query. Carry the target mapping forward as the pending set shrinks. Bound request time, page count and response size. A repeated token for the same query, exhausted limit, malformed page or request failure leaves affected lookups incomplete. Preserve validated IDs from earlier pages and record the failure reason.

Only a valid terminal page after all preceding pages establishes completion. If the entire lookup yielded no IDs, report “OSV reported no known vulnerabilities for this module version at lookup time.” This statement carries no guarantee of ingestion completeness or freshness.

## Compare and decide

Require established correspondence and complete results from the same review and initial batch for two present sides. Apply the [comparison rules](evidence.md#vulnerability-observations-and-comparisons) for a proven addition or deletion. Never fill a gap with cached observations from another batch.

Match identical IDs first. When different IDs need reconciliation, request their records from `GET /v1/vulns/{id}` and check explicit aliases. Preserve the batch findings on both sides. Detail records supply identity evidence only. Missing, conflicting or inconclusive identity evidence leaves the required comparison Unknown.

Report coverage separately from comparison and policy. Under ADR 0007, fatal errors take precedence over incomplete evidence, which takes precedence over newly reported findings.

## Acceptance cases

Use a recording fake transport. Assert request destinations, bodies, counts and ordering as well as the report. Assume all other checks pass unless stated.

| Input or simulated response | Expected observation and review outcome |
| --- | --- |
| No required targets | No requests. Allow, exit 0. |
| All required targets private or unauthorized | No requests. Record exclusions and block, exit 3. |
| Only After is authorized and public, Before is private | Send only After. Keep its findings. Comparison Unknown, exit 3. |
| Before ends empty, After returns an ID on its second page | Continue only After in slot zero. Newly reported, exit 4. |
| Both sides end empty | Two complete lookups. Allow, exit 0. |
| One slot for two inputs | Assign neither result. Both incomplete, exit 3. |
| Before ends empty, After yields an ID then HTTP 429 or a repeated token | Keep Before complete and the After ID. After incomplete, exit 3. |
| Two complete results from separate initial batches | Keep observations. Comparison Unknown, exit 3. |
| Different IDs with confirmed aliases | Preserve both IDs. Still reported, exit 0. |
| Required alias request fails | Keep both lookups complete. Comparison Unknown, exit 3. |
| Proven addition with a finding and a separate required lookup failure | Query only the present side of the addition. Report the new finding and block, exit 3. |

## Run the Go example

Run the [review example](../../experiments/osv-api/review_test.go) from the repository root.

```sh
go test -v -count=1 -run TestReviewDemo ./experiments/osv-api
```

The example uses an in-memory batch simulation for one preauthorized upgrade and a single synthetic advisory. Edit the sequence of requests and responses in the table to try another scenario. Either side or both sides can continue to a second page. Each case checks the ordered queries and tokens for every request. It also prints and checks the decision label and proposed review exit code.

The example assumes established correspondence and a single advisory identity. It skips Git capture, authorization, HTTP and alias resolution.
