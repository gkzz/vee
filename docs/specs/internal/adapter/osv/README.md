# OSV API client

The client implements observation collection for the [online OSV review](../../../online-osv.md#collect-observations). Callers must have approval for access to OSV, the exact public Go module versions they supply, and advisory detail requests. They exclude private modules, including all `GOPRIVATE` matches, and bind each batch to its staged snapshot.

| Operation | Contract |
| --- | --- |
| QueryBatch | Send up to 1,000 ordered queries in one initial request. Empty input sends no requests. If the input exceeds the limit or any coordinate is invalid, reject the whole input before sending requests. An oversized input records `ErrBatchLimit` on each lookup. |
| Batch response | Require HTTP 200 and an unambiguous result array of the submitted length. Associate results by position. An invalid slot affects only its own target. Accept an empty object as a valid terminal slot. |
| Continuation | Resend only pending queries in input order, with their original coordinates and individual tokens. A valid page without a token ends the lookup. An empty or repeated token leaves the affected lookup incomplete. Keep the IDs in response order, including duplicates, from every valid page. |
| Batch observation | Return one lookup per input with its original target, IDs, valid page count, and completion or failure. Include UTC start and finish times for the batch operation. The endpoint and API version are fixed. The server build and database revision are unknown. |
| GetAdvisory | Fetch the requested ID from `GET /v1/vulns/{id}`. The ID must fit in one URL path segment without escaping. Require a matching ID and validate the optional alias array. Return identity evidence for the caller to compare. |

Requests use anonymous HTTPS to `api.osv.dev` and reject redirects. Each request has a 10-second timeout and a 4 MiB response limit. A batch has a 30-second deadline and a 10-request limit, including the initial request. The caller's context may impose a shorter deadline. The client reports bounded errors without including response bodies or coordinates.

The [OSV Go bindings](https://pkg.go.dev/osv.dev/bindings/go@v0.0.0-20261113060233-e15de6dfb89d/osvdev#MaxQueriesPerQueryBatchRequest) document the upstream request limit. Cancellation preserves completed lookups and IDs from validated pages. Pending lookups record a context error if cancellation prevents the next request or interrupts it.

See the [batch implementation](../../../../../internal/adapter/osv/batch.go), [response validation](../../../../../internal/adapter/osv/response.go), and [HTTP transport](../../../../../internal/adapter/osv/http.go). The [adapter tests](../../../../../internal/adapter/osv/client_test.go) use a recording transport to verify the wire format, continuation, partial results, and advisory details.

The [product specification](../../../online-osv.md) defines staged authorization, correspondence, alias comparison, reporting, and policy.
