# Staged Go version metadata

Review reports the version change and target metadata for supported Go dependency changes in the index. The advisory check leaves vulnerability results, Go checks, policy decisions and exit status independent.

## Classification

Compare exact versions for the same module path using Go SemVer ordering. Report upgrade, downgrade or equal precedence. Report the first changed component as major, minor or patch. If the numeric components match and the prerelease suffix changes, report pre-release as the changed component, or pseudo-version when either endpoint is a pseudo-version. Distinguish promotion to release and a move from release to pre-release. Build metadata does not affect precedence.

Report the target as a release, pre-release or pseudo-version. Pseudo-versions have a separate kind and use SemVer precedence for comparisons. Also identify major version zero. Classification describes the declarations and carries no compatibility guarantee. Report additions and removals separately. A version suffix change in a module path appears as separate declarations. Unsupported declaration contexts have an explicit reason.

## Acquisition

Run `vee evidence version --staged --allow-module MODULE --out FILE`. Collect target versions for additions and version changes. Removals need no metadata request. Use the same staged scope, exact allowlist, `GOPRIVATE` exclusions, deduplication, transport limits, Git protections, atomic write and exit status as [Go requirements acquisition](go-requirements.md#acquisition-and-acceptance).

Fetch the exact-version `.info` endpoint on `https://proxy.golang.org`. Require a JSON object with the exact requested `Version`. Reject repeated top-level `Version` or `Time` keys. Ignore other fields and their contents. Missing `Time` is an observation without a timestamp. A malformed `Time` or a timestamp after the acquisition clock is diagnosed on standard error and makes acquisition incomplete. Keep provenance for the verified version in either case. Invalid JSON or a mismatched version produces no record for that request.

`Time` is the version creation time according to the [Go Module Proxy protocol](https://go.dev/ref/mod#goproxy-protocol). It differs from publication time on a release service. The proxy can change its observation, and the Go checksum database provides no authentication for `.info`.

## Local input and evaluation time

Use `vee review --staged --version-evidence FILE` to load local version metadata. Schema 1 contains a `modules` array of unique canonical module and version coordinates. Each record has `module`, `version`, `source` and `acquired_at`. In acquisition output, `acquired_at` records the batch start time passed to the command, not the time the individual response completed. A valid proxy timestamp is written in `version_created_at`. If the proxy timestamp was malformed, the record carries `timestamp_issue` with value `version_created_at_invalid`. A record without either field has no observed creation time. Timestamp fields must contain valid RFC 3339 text after JSON string decoding. The reader validates timezone offsets before computing age or writing a report. An invalid timestamp in a prepared file produces a version evidence diagnostic in both output formats. The source is the exact request URL for acquired evidence. Acquisition timestamps must be nonzero and no later than the review time.

The CLI captures the current UTC time once at invocation and passes it into review. JSON keeps this clock in the top-level `evaluated_at`. At a fixed clock the same snapshot and evidence yield the same report. `version_age` is the number of whole 24-hour periods from creation to evaluation and can be zero. Omit age and give a reason for missing, malformed or future timestamps. A creation timestamp later than acquisition remains suspect even when the review runs later. Version observations have no vulnerability database age limit.

Terminal and schema 1 JSON show the classification, target kind, and available creation time, age and provenance. JSON includes `version_metadata` per change and `version_evidence_error` when the supplied file is unreadable or invalid. Evidence can be omitted and classification still works. Review uses local files and Git data without downloads or writes.

The `version_metadata` object has `change` and `reason` codes. It includes `direction` for paired versions, `target_kind` when there is a supported target, and `target_v0: true` for a target whose major version is zero. A pre-release promotion or demotion at the same numeric version has a `transition` code. Matched observations include `source`, `acquired_at`, and `version_created_at` when available. The `version_age` integer is present only when the creation time can be evaluated.

## Acceptance

- Check major, minor and patch movement, both directions, prerelease transitions, pseudo-versions, major version zero, additions and removals.
- Exercise exact requests, response validation and timestamp handling using local published module fixtures and a controlled transport.
- Exercise authorization, network limits, output protection and offline review through the shared acquisition and review paths.
- Verify terminal and JSON at a fixed evaluation time, including missing evidence and valid observations alongside independent policy results.

## Verification

See the package specifications for [acquisition](internal/cli/README.md), [evidence handling](internal/evidence/README.md), and [review evaluation](internal/review/README.md).

The initial CLI tests failed because acquisition returned usage status 2 and the review omitted classification. After implementation, both tests passed. The full suite and `go vet ./...` passed in a separate network namespace with Go 1.26.0 and 1.27.5. Dependency and toolchain downloads were disabled.

| Behavior | Implementation | Coverage |
| --- | --- | --- |
| SemVer ordering, target kinds and whole days | [Version review](../../internal/review/version_metadata.go) | [Classification and clock tests](../../internal/review/version_metadata_test.go) |
| Exact version and local file validation | [Version evidence](../../internal/evidence/version_metadata.go) | [Response and local input tests](../../internal/evidence/version_metadata_test.go) |
| Authorization, network limits and safe publication | [Shared acquisition](../../internal/cli/acquisition.go) | [Version acquisition cases](../../internal/cli/version_metadata_test.go) and [Go acquisition regressions](../../internal/cli/go_acquisition_test.go) |
| Offline review with independent policy results | [CLI and review](../../internal/cli/cli.go) | [Acquisition and review integration](../../internal/cli/version_metadata_test.go) |

The integration test stages `golang.org/x/mod` from v0.17.0 to v0.43.0 and supplies the [cached v0.43.0 .info fixture](../../internal/cli/testdata/version-metadata/v0.43.0.info) through a controlled HTTP transport. It checks the exact request, provenance, both output formats, fixed-time repeatability, advancing age and preserved review statuses. It also checks that worktree and index bytes remain unchanged. This increment uses the local fixture for Proxy verification.

Regression tests reproduced a JSON output failure from an invalid timezone offset and lost observations from a numeric overflow during Proxy JSON validation. After the fix, terminal and JSON kept the same policy status for invalid local evidence. Proxy cases kept provenance for an invalid timestamp and accepted an unused numeric field.

Regression tests with case-variant keys inside an unused field or a malformed `Time` first reproduced lost observations. Both cases keep provenance after the fix. The parser still rejects repeated top-level `Version` and `Time` fields.
