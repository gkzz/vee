# OSV-Scanner v2.7.1 provider verification

## Decision

Adoption remains on hold for OSV-Scanner v2.7.1 with custom lockfile input and the offline Go archive. The scanner reported the requested coordinates and the public positive controls. An unreadable advisory in an otherwise valid archive still produced the expected package row, no finding, and exit 0. The JSON also included rows for packages the scanner had filtered out. This profile cannot establish completed lookups from the available output and DB identity. [ADR 0005](../adr/0005-delegate-vulnerability-detection.md) remains proposed.

The experiment follows the [adoption gate](../specs/evidence.md#scanner-adoption-gate), the [existing import contract](../specs/offline-vuln.md#evidence-format), and the [v2.5.1 investigation](osv-scanner-contract.md). See the [replay instructions](../../experiments/osv-scanner/README.md#replay-the-v271-profile).

## Verified conditions

| Item | Observed value |
| --- | --- |
| vee base | `96f6d823cd001267a02f6e81bf8bede8f44020a6` |
| Scanner | Official `osv-scanner_linux_amd64`, version `2.7.1`, commit `02f96a40691c2d155fdda799af436e111231e365` |
| Scanner SHA-256 | `fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8`, compared with the published release checksums |
| Matcher | Binary reports OSV-SCALIBR `0.5.3`. Scanner source pins `c80efcc25cd9`. |
| Runtime | Linux x86_64 on WSL2 kernel 6.18.58.1, util-linux unshare 2.37.2, Bubblewrap 0.6.1 |
| DB origin | [OSV Go export](https://osv-vulnerabilities.storage.googleapis.com/Go/all.zip), 13,356,624 bytes |
| DB object generation | `1797029316438620`. A request for the [pinned generation](https://osv-vulnerabilities.storage.googleapis.com/Go/all.zip?generation=1797029316438620) returned HTTP 200 and the same generation and ETag. |
| DB object Last-Modified | `2026-12-11T22:48:36Z`. This is the storage object's timestamp. The export supplies no separately verified time for the advisory data it aggregates. |
| Local DB acquisition | Download finished at `2026-12-12T02:52:54Z`. |
| DB SHA-256 | `0eb4fdaa70505f5175d5ad945a04bf4e5fe827fb249e33ecf12acf15d477f924`, the same before and after every official DB run |

The checksum comparison used the release's published checksum file. The experiment did not verify a SLSA attestation. [Release assets](https://github.com/google/osv-scanner/releases/tag/v2.7.1) and [pinned scanner dependency](https://github.com/google/osv-scanner/blob/v2.7.1/go.mod).

The scanner ran with a clean environment, a separate network and PID namespace, a read-only root, and explicit read-only mounts for the binary, input file, and DB archive. The sandbox had no worktree, host home, Go toolchain, module cache, or credentials. A control in a new namespace using the same `unshare -Urn` settings listed only loopback and no routes, and a TCP connection to the reserved test address `192.0.2.1` returned `ENETUNREACH`. This verifies the Linux experiment boundary. It does not establish a supported production runtime.

## Public controls

The fixture creates a temporary Git repository with all three old versions in HEAD, all three new versions in the index, and a separate unstaged manifest with `golang.org/x/mod v0.99.0`. It checks the two Git blobs against the generated target manifests. The exact scan inventory comes from those fixture coordinates. The scanner receives only the generated lockfile.

The fixed archive's advisory records independently supplied the expected version boundaries and alias links for the first two pairs. The replay checks their observed counts per Go coordinate with the pinned scanner and DB. Each distinct reported advisory ID counts once, including IDs with shared aliases. Duplicate IDs within a coordinate fail verification. An empty result describes the scanner output for that coordinate. Lookup completion requires independent evidence.

| Module | Before and After | Expected control | Observed records |
| --- | --- | --- | --- |
| `github.com/gogo/protobuf` | `v1.3.1 → v1.3.2` | `GO-2021-0053`, `GHSA-c3h9-896r-86jm`, and alias `CVE-2021-3121` on Before only | 2 → 0 |
| `golang.org/x/crypto` | `v0.30.0 → v0.31.0` | `GO-2024-3321`, `GHSA-v778-237x-gjrc`, and alias `CVE-2024-45337` on Before only | 38 → 36 |
| `golang.org/x/mod` | `v0.42.0 → v0.43.0` | Exact coordinate control, with no advisory outcome assumed | 0 → 0 |

Both snapshots exited 1. A separate scan of only `gogo/protobuf v1.3.2` exited 0 and returned the matching row with no advisory. A single custom lockfile containing both versions of every module returned all six expected rows. The unstaged version was absent. Generated `go.mod` and CycloneDX JSON gave the same Before coordinates and advisory records. The `go.mod` report omitted the leading `v` from versions. The remaining probes used the custom format, which preserved the input versions and represented both sides without a Go manifest or SBOM model. See the [protobuf advisory](https://osv.dev/vulnerability/GHSA-c3h9-896r-86jm) and [x/crypto advisory](https://pkg.go.dev/vuln/GO-2024-3321).

## Adoption gates

| Gate | Outcome | Evidence |
| --- | --- | --- |
| G1 Exact Go coordinates | PASS for the exercised tuples | Three input formats reconciled. Custom input also preserved a `/v2` path and a pseudo-version and returned their expected synthetic findings. |
| G2 Positive observations | PASS | Public GO and GHSA IDs and CVE aliases matched the fixed archive. The synthetic withdrawn advisory was absent and independent positives survived an unscannable row. |
| G3 Negative observations | FAIL | The pseudo-version control reported `VEE-FIXTURE-05` with the good archive, exit 1. The CRC-valid archive with one truncated JSON member returned the identical target with no advisory and exit 0, without a member error. Both archives had known and stable digests. |
| G4 Incomplete coverage | FAIL | Custom input returned a versionless row and CycloneDX returned a CPE-only row after diagnostics explicitly reported a filtered package. A missing DB and an invalid ZIP returned exact Go rows even though lookup failed. Reconciliation detects missing or unscannable rows, but a syntactically complete row carries no per-target completion status. |
| G5 Immutable comparison | PASS for the experiment | The same Go DB revision was mounted read-only for both sides. DB and input digests before and after were equal. |
| G6 Offline execution | PASS for the experiment | Official DB and custom input ran under the verified namespace boundary with only the prepared files. A missing DB returned a local error. No production runtime profile was selected. |
| G7 JSON and exit contract | PASS for the exercised cases | Status 0 for the isolated no-finding control, 1 for findings, 127 for malformed input or damaged/missing DB, and 128 for empty inventory. The DB errors also emitted JSON and retained a row, so parse success did not override execution failure. |
| G8 Execution and cleanup | Verified experimental limits | The harness capped stdout and stderr separately at 64 bytes in the overflow controls and stopped a run on timeout. Interrupting an active scan returned 130 and removed the observed scanner and launcher processes. Default limits are 1 MiB input, 2 MiB stdout, 256 KiB stderr and 30 seconds wall time. CPU and memory envelopes and production lifecycle handling were not measured. |

The experiment checked ZIP CRCs and decoded all 10,228 JSON records in the official archive, collecting distinct nonempty IDs. The same check rejected the truncated fixture even though its ZIP CRCs were valid. Generic JSON decoding does not establish acceptance by the provider's `protojson` decoder or establish per-target lookup completion. The [pinned DB loader](https://github.com/google/osv-scalibr/blob/c80efcc25cd9/enricher/vulnmatch/osvlocal/zip.go#L182-L204) returns from individual member errors without surfacing them. The [scanner source](https://github.com/google/osv-scanner/blob/v2.7.1/pkg/osvscanner/osvscanner.go#L144-L152) also restores unscannable rows for all-package reporting.

A failure on one side leaves the other side's separately captured positives available. The real DB-error and unscannable input cases exercised that distinction at the harness boundary. The local decoder tests inject omitted, unexpected and duplicate rows and malformed or truncated JSON. An interrupted or truncated JSON document cannot establish completion.

## Evidence mapping and Phase 4b

| Schema 1 field | Proposed mapping and current limit |
| --- | --- |
| `source`, `provider_version` | `osv-scanner` and verified `2.7.1` tied to the profile details and pinned executable |
| `dataset` | SHA-256 of the exact Go archive. Keep its origin and GCS generation with the acquisition record. |
| `dataset_updated_at` | A trusted update time for the defined dataset revision. The experiment recorded object Last-Modified separately. Whether it supplies the freshness claim for this provider requires a contract decision. |
| `generated_at` | Producer observation time, independent of archive acquisition and archive update |
| `targets[].module`, `version` | Exact expected Go coordinate reconciled with provider input and output. An omitted row leaves coverage unknown. |
| `targets[].findings` | Original IDs and explicit aliases from a validated lookup. URL is optional. Do not infer an alias or URL from a group or an arbitrary reference. An empty array asserts a completed lookup. |
| Incomplete observations | Keep validated positives, execution outcome and reasons in the capture. Schema 1 has no partial marker for an individual target, so do not include an incomplete target merely to import its positives. |

The current CLI requires both timestamps within 30 days for import and required lookup. No scanner-derived schema 1 snapshot was imported because the profile did not pass G3 and G4. The [implemented freshness contract](../specs/offline-vuln.md) and the [proposed treatment of old or undated evidence](../specs/evidence.md#vulnerability-observations-and-comparisons) differ here.

Start Phase 4b only after a profile can establish lookup completion for each required Go tuple and reject invalid DB records. For OSV-Scanner, pursue a structured completion and DB error contract from upstream, or test a different profile that supplies those signals. Keep matching with the provider and rerun these controls before adding production acquisition. Import and decision changes with a built vee binary under network isolation remain Phase 4c.
