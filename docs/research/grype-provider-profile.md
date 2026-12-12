# Grype v0.122.1 provider profile

## Decision

**Defer adoption.** A direct Go PURL reaches the Go module matcher and can produce the expected advisory. The same target can also return exit `0` and empty `matches` after a DB record decoding failure. The CLI JSON cannot distinguish that run from a completed lookup with no finding. This fails G3 and G4 under the [scanner adoption gate](../specs/evidence.md#scanner-adoption-gate).

This Phase 4a experiment uses the [PR #23 approach](https://github.com/gkzz/vee/pull/23) of pairing an independent public advisory with a fixed official DB and an isolated failure control. The baseline was merge commit `d96ec944c79892994e1e1e17cedd72131df2ccc9`, which includes the experiment changes through `5fe84d32f6e742f95822ea3dc7630619fd98c636`. See the [replay instructions](../../experiments/grype/README.md).

## Pinned inputs

| Item | Value |
| --- | --- |
| Scanner | Grype `v0.122.1` for Linux amd64, latest stable release on 2026-12-12. Commit `8f3ddeddc4a4ed6314248aaf0a7c510f98db8882`. |
| Scanner archive SHA-256 | `f1ba7e2917ee1395618de20a98da0aa7c0fb1788927797651047c50502a37538`, equal to the GitHub release asset digest. |
| Scanner binary SHA-256 | `322a7839c1c9f6c1b6ac0aa6b61a7d94139b7f24780b82a05b63caab56d4286b` |
| DB archive | `vulnerability-db_v6.1.10_2026-12-12T00:24:11Z_1797056579.tar.zst`, listed by Anchore's schema 6 endpoint and downloaded on 2026-12-12 at 11:22:55 UTC. |
| DB archive SHA-256 | `2d4bbda8d937495a62940a73ccc7a7f960424fa2067ca081289f533424c5fddf`, equal to the published checksum. |
| Installed DB | Schema `v6.1.10`, built `2026-12-12T06:22:59Z`. SHA-256 `f9f41363307bbe3f978e39268ecb97742e3da886d789d739bacf770ac41be1aa`. Grype import digest `xxh64:61db46fe8ac51dfd`. |
| Sizes | Archive 218,712,010 bytes (209 MiB). Installed SQLite file 3,792,715,776 bytes (3.53 GiB). |

The JSON descriptor gives per-provider `captured` timestamps, including `2026-12-12T00:24:39Z` for GitHub and `2026-12-12T00:24:14Z` for the Go vulnerability DB. These record source captures. A global upstream advisory update time was unavailable. The build time describes DB assembly. Grype's startup age check was disabled for fixed-date replays. vee's [import and lookup freshness requirements](../specs/offline-vuln.md#evidence-format) still apply.

See the [stable release](https://github.com/anchore/grype/releases/tag/v0.122.1), [DB listing endpoint](https://grype.anchore.io/databases/v6/latest.json), [pinned DB archive](https://grype.anchore.io/databases/v6/vulnerability-db_v6.1.10_2026-12-12T00:24:11Z_1797056579.tar.zst), and [DB architecture](https://oss.anchore.com/docs/architecture/grype-db/).

## Candidate input and settings

Use one literal `pkg:golang/<module>@<version>` per process. Use Go module coordinates chosen from the captured declarations. The experiment mounted only the scanner and the DB cache read-only, used an empty read-only working directory and home, and cleared the inherited environment. This excludes repository and user `.grype.yaml`, environment configuration, credentials, and the worktree. The launcher disables DB and application update checks and enables the Grype startup hash check. The runs used neither advisory severity thresholds nor user ignore rules or VEX. The observed configuration included built-in Linux header ignore rules for RPM and DEB. Both general Go CPE matching and the special standard library CPE path were off.

The `matches` array contains reported findings. `ignoredMatches` can expose filtered records. The matching pipeline also has a separate path for hard-coded rules and DB exclusions. Empty `ignoredMatches` gives no guarantee of a successful lookup. Both public controls omitted `ignoredMatches` in this experiment. See [scan targets](https://oss.anchore.com/docs/guides/vulnerability/scan-targets/), [architecture](https://oss.anchore.com/docs/architecture/grype/), [configuration](https://oss.anchore.com/docs/reference/grype/configuration/), [CLI](https://oss.anchore.com/docs/reference/grype/cli/), and [result filters](https://oss.anchore.com/docs/guides/vulnerability/filter-results/).

## Public controls and advisory identity

[GHSA-c3h9-896r-86jm](https://github.com/advisories/GHSA-c3h9-896r-86jm) and [GO-2021-0053](https://pkg.go.dev/vuln/GO-2021-0053) describe affected versions of `github.com/gogo/protobuf` before `v1.3.2`. The experiment expected the advisory on `v1.3.1` and expected it to be absent at `v1.3.2`.

With the official DB, `v1.3.1` returned one match with original ID `GHSA-c3h9-896r-86jm`, namespace `github:language:go`, and `CVE-2021-3121` in `relatedVulnerabilities`. The artifact and `searchedBy` fields both held the expected exact coordinates. The details reported `exact-direct-match` and `go-module-matcher`. The GO ID did not appear in this match. `v1.3.2` had an empty result. Both runs exited `0`. Enabling `--by-cve` promoted `CVE-2021-3121` to the primary ID and moved the GHSA into `relatedVulnerabilities`. Keep normalization disabled for any future profile that needs the original ID. `relatedVulnerabilities` alone does not establish general explicit alias semantics. Cross-advisory duplicate handling and identity mapping remain unverified.

## Coordinate probes

These exploratory runs reused the official DB. The scanner returned exit `0` for each listed result. The supported Go versions for a future profile still need a contract.

| Input | Observed result |
| --- | --- |
| `github.com/gogo/protobuf@1.3.1` | Matched the GHSA. The artifact kept `1.3.1` without a leading `v`. Send canonical Go versions. |
| `github.com/golang-jwt/jwt/v4@v4.5.0` | Two matches reported the exact path, including the major suffix. |
| `github.com/gogo/protobuf@v1.2.2-0.20190723190241-65acae22fc9d` | Matched the GHSA and reported the exact pseudo-version. |
| `github.com/golang-jwt/jwt@v3.2.0%2Bincompatible` | Matched with artifact version `v3.2.0+incompatible`. |
| `github.com/Azure/azure-sdk-for-go@v32.0.0%2Bincompatible` | Source echoed the input. There were no matching artifacts to establish how the path was queried. Leave uppercase paths outside the verified scope. |
| `github.com/gogo/protobuf@invalid` | Empty findings. Reject invalid Go versions before a production scan. |
| `pkg:vee-unsupported/github.com/gogo/protobuf@v1.3.1` | Empty findings. Reject non-Go inputs before a production scan. |
| `github.com/gogo/protobuf` without a version | Reported the GHSA with an empty artifact version. Require exact versions before a production scan. |

## Lookup failure

The [SQL fixture](../../experiments/grype/unreadable-advisory.sql) points the affected-package row for `GHSA-c3h9-896r-86jm` at a malformed JSON blob. The fixture copied the official DB and left its schema and other rows intact. Grype imported the fixture with integrity metadata for the changed bytes. The installed fixture DB had SHA-256 `d46f5d3092ed97cf1e72ba7af28b5294c402761293b3da904c4c20c139fb98be` and Grype digest `xxh64:6631fe827ecd6315`. This fixture tests how the scanner handles a damaged internal record. It makes no claim about the contents of the published archive.

Scanning the original positive target `v1.3.1` with the fixture returned exit `0`, the original PURL as `source.target`, `descriptor.db.status.valid: true`, and `matches: []`. The JSON omitted `ignoredMatches`. The default run emitted no stderr. With `-vv`, Grype reported `unable to unmarshal affected package blob value: unexpected end of JSON input` and still emitted the successful empty result. The checksum verified the installed file's identity. Lookup failed while decoding a relevant record in that file.

The pinned [Go matcher](https://github.com/anchore/grype/blob/v0.122.1/grype/matcher/golang/matcher.go) uses the [ecosystem lookup](https://github.com/anchore/grype/blob/v0.122.1/grype/matcher/internal/language.go). The lookup returns a DB error to [the Go matching path](https://github.com/anchore/grype/blob/v0.122.1/grype/matcher/internal/common.go#L16-L34), which logs the error at debug level and returns a nil error. Both PURL and SBOM inputs can reach this path for a Go module. Switching input formats gives no evident fix. A production profile needs a structured success or failure signal. Parsing a debug message would cover only the tested error path.

A valid DB with deliberately mismatched import metadata was rejected with a checksum error and exit `1`. A missing DB returned exit `1` and no JSON. A zero-byte DB file and a SQLite DB with schema model `7` also failed DB loading. The host-specific behavior for a valid DB with permission denied remains unestablished.

## Adoption gate

The table applies to this bounded experiment. Reproduce the controls with the [commands and fixture](../../experiments/grype/README.md).

| Gate | Result | Method, expectation, and observation |
| --- | --- | --- |
| G1 Exact Go coordinates | PASS | In the positive JSON match, verify that the artifact and Go matcher search both carry `github.com/gogo/protobuf@v1.3.1`. Confirmed for this ordinary module path and version. Broader coverage requires positive controls for each supported form. |
| G2 Positive observations | PASS | Compare the official DB result with the independent public advisory. The GHSA and related CVE were present for the affected version. General identity and alias mapping remains open. |
| G3 Negative observations | FAIL | Require the fixed-version result to be distinguishable from a failed lookup. It had no advisory, and the known affected version also produced success and empty findings after the internal decode error. |
| G4 Incomplete coverage | FAIL | Expect a DB record failure to invalidate coverage. The fault fixture gave valid DB status and a source row with no structured error. The versionless PURL also returned a finding for an empty version, so the caller would need to reject incomplete input before invoking a scanner. |
| G5 Immutable comparison | PASS | Mount the same official DB read-only for both versions. Binary, import metadata, and DB SHA-256 values were identical before and after the public controls. |
| G6 Offline execution | PASS | Scan in a new user and network namespace with a read-only filesystem view. The namespace probe found only loopback, no IPv4 route, and `ENETUNREACH`. The positive and negative controls ran from local files. Production runtime adoption remains open. |
| G7 JSON and exit contract | FAIL | Expect a structured result that identifies failures. Ordinary success used exit `0` whether findings existed or not. Missing DB used exit `1`. The relevant internal decode failure still produced valid JSON and exit `0`. |
| G8 Bounded execution and cleanup | NOT RUN | The launcher sets a 30-second timeout and a 2 MiB file limit per stream. Timeout exit `124` occurred during concurrent DB work. Output overflow, cancellation and child cleanup, malformed JSON acceptance, and retention of independent results were deferred. |

## Cost and follow-up

The initial isolated positive and negative scans took 2.28 s and 1.86 s, with a repeated positive at 3.93 s. Their JSON was about 9.3 kB and 5.6 kB respectively, with empty stderr. Each process opened and rehashed the DB. Under concurrent multi-gigabyte DB import and hashing, several launches hit the 30-second timeout. A separate direct scan inside a network namespace measured 77,160 KiB peak RSS and 120.59 s wall time under concurrent DB work. These are observations on one host. Production resource limits and batching performance remain open.

Under the [Evidence contract](../specs/evidence.md#vulnerability-observations-and-comparisons), preserve validated positive findings when provenance and scope are known, and leave a failed lookup incomplete. The [imported format](../specs/offline-vuln.md#evidence-format) uses a present empty observation to assert a completed scope. Importing an empty result from this profile could allow an unsafe comparison. An affected coordinate must remain absent from a schema 1 snapshot until the producer can establish completion. Required lookups then stay Unknown under the current review policy.

Before Phase 4b, pursue an upstream result contract that propagates Go lookup errors and identifies completed target scope. Re-run the known DB failure with that profile, then finish identity, coordinate, and lifecycle verification. A bounded upstream-supported profile or an external report with verifiable scope and execution provenance are alternatives. Any change to the Evidence contract requires an explicit ADR. Phase 4b and the Phase 4c end-to-end review stay pending.
