# OSV-Scanner v2.5.1 adoption spike

## Decision

**Reject candidate under the evaluated v2.5.1 JSON and offline DB contract.** The production adoption gate has **0 of 8 gates passed**. The pinned implementation can silently discard an unreadable or invalid advisory member of an otherwise readable ZIP. It can then return the target row without the advisory, with no structured indication of the omission. This is a source-confirmed counterexample to treating a successful scan with a known ZIP digest as proof of complete applicability checking. A separately validated database and a restricted, proven scanner mode would be a different contract and would require a new gate decision.

The first input to exercise on an authorized runtime is a generated `go.mod` with only exact `require` coordinates. CycloneDX is the second candidate, especially for an explicit multi-version inventory, but has separate reporting and matcher normalization paths. All real provider and Docker lifecycle experiments are **NOT RUN**.

## Investigation environment

- Date 2026-12-07 UTC. Base `ad2219d496477827b0faa64c4b4879f3697ff580`. Local branch `spike/osv-scanner-contract` at `/tmp/vee-osv-scanner-contract`. PR #2 guidance referenced at `288a087b91775b0ee5520ab3e21bdebe592cb8ba`. [PR #2](https://github.com/gkzz/vee/pull/2)
- Linux x86_64. `docker --version` printed `Docker version 28.1.1, build 4eba377`. `stat -c '%A %U %G %n' /var/run/docker.sock` reported a socket owned by `nobody:nogroup`, mode 0660. Its backing runtime and locality were unverified, so no daemon connection was made. Server version, rootless status and effective profile are unknown.
- Target `ghcr.io/google/osv-scanner`, tag `v2.5.1` public index digest `sha256:8108ae94eadea5a02c9bec6e646909d5b790b44bd62d7f5b7f0b1d6d0ffc7734`, `v2.5.1-amd64` digest `sha256:1547b7c2783d4f266b24fe86ab4dfc18d058588244c58384ac9f56dddb304511`, target Linux/amd64. Registry metadata only. Local image presence, signature/attestation and runtime version were not verified. The release also builds arm64. [Registry](https://github.com/google/osv-scanner/pkgs/container/osv-scanner/versions?filters%5Bversion_type%5D=tagged), [release workflow configuration](https://github.com/google/osv-scanner/blob/c84fa4568f2526d0333e9a914ea8a0a5f74ad68b/.goreleaser.yml)
- Reviewed scanner release commit `c84fa4568f2526d0333e9a914ea8a0a5f74ad68b` and Scalibr `23fa66ca68dd` as pinned in its `go.mod`. Public source archives were inspected as data. Their received SHA-256 values were respectively `9a81d802aa0c0f667f8a80a045d4bab058fb9d9a6fb21f5cf2f1ea2007f73eef` and `28e7894e1d1c8b02da04e14c27a3184ad9b2e8e4cfdaedb31a7d9e8c0db7142e`. No scanner binary, runtime image or official DB was acquired. [Release](https://github.com/google/osv-scanner/releases/tag/v2.5.1), [dependency pin][dep]

## Input formats

| Input | Pinned extractor and behavior | Decision for the next run |
| --- | --- | --- |
| Generated `go.mod` | `go/gomod` parses with `modfile.Parse`, copies requirements, trims one leading `v`, and applies replacements. This parser does not execute the Go toolchain or read module source/metadata. A Go/toolchain directive adds `stdlib`. A pre-1.17 Go directive can cause supplemental `go.sum` reads. [Extractor][gomod] | Start with a generated file without Go/toolchain or replacement directives and without adjacent files. Assert the complete expected tuple set and explicitly round-trip `v`, pseudo-versions, case, semantic import suffixes and build metadata. Keep declared and selected replacement identity separate in vee. |
| CycloneDX JSON | `sbom/cdx` decodes the document and enumerates nested components. It uses PURLs and/or CPEs and can drop components with neither. It copies explicit name/version with fallback to PURL fields. It does not resolve the graph or invoke Go. Matching and report serialization normalize separately, and Go matching can append a major-version suffix from PURL subpath. [Extractor][cdx], [matcher normalization][normalize], [report normalization][report-normalize] | Use flat, consistent name/version and canonical Go PURL values, with no CPE, subpath or project context. Test what is actually queried and what is printed, particularly for a major suffix. Compare with generated `go.mod`. |
| SPDX JSON | `sbom/spdx` reads package external references and builds inventory from them. It has its own precedence and omission rules. No project resolution or Go invocation is in the extractor. [Extractor][spdx] | Secondary SBOM control using a canonical versioned Go PURL. Check missing or bad external references and output normalization. |
| Scanner JSON | `-L osv-scanner:FILE` selects `osv/osvscannerjson` and copies package fields, mapping Go to the golang PURL type. Imported vulnerability bodies do not become extracted findings. No resolution or Go invocation is in this extractor. [Extractor][scanner-json], [source tests][source-tests] | Small explicit inventory fallback, with a version-specific scanner-output schema dependency. Reject unsupported or contradictory coordinates before invoking. |

`--offline` enables local vulnerability matching and disables transitive scanning by setting `--no-resolve`. Use explicit fixed flags and checked generated input. `--offline-vulnerabilities` alone allows unrelated network-capable features. `--sbom` is deprecated in this version; prefer an explicit `-L` path and confirm that filename dispatch selects the expected extractor. [Flags][flags], [scan setup][scan], [upstream offline instructions](https://google.github.io/osv-scanner/usage/offline-mode/)

## Per-target lookup and JSON

1. **Expected inventory** comes from vee's captured declaration scope. Assert exact ecosystem, module and version before optional normalization. An empty execution plan skips the provider.
2. **Extracted inventory** goes through a pre-match filter. Missing identity/version, invalid ecosystem and short commit IDs can be filtered. Package configuration can also omit records. The scanner reattaches unscannable entries for `--all-packages`, and its upstream test includes this behavior with exit 0. [Filter][filter], [reattachment][scanner], [upstream test][source-tests]
3. **Checked targets** depend on the local enricher. It traverses packages, loads the appropriate DB and stops on its first lookup error. Earlier findings can remain in inventory. A commit-only query can return without a local lookup. For a syntactically valid Go module with no advisory record, the matcher can still load the Go archive and search it. Public existence is irrelevant to that operation. [Enricher][enricher], [matcher][matcher]
4. **Findings** are built from matched packages. Postprocessing includes package/vulnerability ignores and source analysis. The JSON envelope contains `results[].source`, `results[].packages[].package` (name, version, ecosystem), and optional `vulnerabilities` and `groups`. It exposes neither a checked marker nor DB revision. JSON report output is serialization of the report model, which excludes internal extractor inventory. [Report build][build], [model][model], [serializer][serializer]

There are two distinct loss paths. A missing archive or bad ZIP container returns an error and can leave remaining targets unchecked. A readable ZIP whose JSON member fails to open, read, or decode silently loses that member. Reserve an explicit experiment for each. The member-loss path still reaches the normal matching code with fewer records, so even healthy-looking stderr and a successful process do not establish completeness. Archive hashes establish identity; the corrupt archive also has a stable hash. [ZIP loading and withdrawal filter][zip-loader]

In a constrained run, a specific package, full archive validation and evidence that the expected matcher successfully processed every target could support `NoMatchInCheckedSources`. Establish those preconditions with source review and real controls before trusting a negative. Vee's comparison code should consume provenance-bound scanner observations and should not match OSV ranges itself.

### Exit status and partial output

| Status | Source contract |
| --- | --- |
| 0 | No reportable findings/error detected under those flags. An unchecked row can still exist. |
| 1 | Scanner finding sentinel, which can include licenses/deprecation in enabled modes. The source subcommand prints the report before returning the sentinel. This case takes priority over a generic error already logged to stderr. |
| 127 | Generic logged error. A noncritical plugin failure may have usable results, whereas fatal explicit input failure can prevent the report. |
| 128 | No package sources, unless `--allow-no-lockfiles` suppresses the sentinel. |
| 129 | API failure sentinel. It does not authorize an online retry. |
| 130 | Scanner command code for invalid configuration. The outer runner must recognize its own cancellation rather than infer it from this number. |

Parsing a partial envelope requires a complete valid JSON document with trusted, uniquely attributable observation records. Keep independently valid positives with provenance and retain the associated execution/coverage failure. Reject a truncated envelope and keep already captured independent results. Separate scanner, Docker transport and vee policy statuses. [Dispatch][dispatch], [source command][source-command], [scan result handling][scan]

## Offline database

An authorized preparation event can download the Go export from `https://osv-vulnerabilities.storage.googleapis.com/Go/all.zip` into a fresh staging revision. The pinned reader expects `<local-db-path>/osv-scalibr/Go/all.zip`; it resolves an explicit `--local-db-path`, exposed also via `OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY`. Scalibr otherwise tries its environment, user cache and temp. Use an explicit preexisting read-only path with readable directories. The matcher creates the `osv-scalibr` directory if missing, but the offline ZIP read path performs neither cache refresh nor HTTP fallback. Acquisition mode can issue a HEAD to compare CRC32C and GET a new archive. Keep `--download-offline-databases` out of evidence runs. [Matcher][matcher], [ZIP loader][zip-loader], [flags][flags]

Record SHA-256 of the exact archive bytes, origin and acquisition UTC time outside the archive; record the upstream object generation or source update timestamp when available. Per-advisory `modified` and filesystem timestamps do not establish archive freshness. Verify archive structure, member readability and JSON compatibility before promotion; a meaningful independent validation must reject silent record omissions without implementing advisory matching. Promote atomically, avoid writable aliases to the selected revision, pin the same path/digest across both sides, and rehash before and after. Record whether directory metadata and archive bytes stayed stable. Fixture advisory timestamps are synthetic. The official archive and timestamps remain unknown. The valid synthetic archive reproduced byte-for-byte with SHA-256 `f23e225c66064978db70422dc22c0bbf2a86721e373b5b54827c8975b1e2e146`. The corrupt-member variant has SHA-256 `5abcc97f541f97f0c7440441e429b803578f99153b649a6f4cc107b92814ca96`. Both pass ZIP entry CRC checks. An independent JSON decode rejects the intentionally truncated entry. [OSV schema](https://ossf.github.io/osv-schema/), [data quality](https://google.github.io/osv.dev/data_quality.html), [preparation and capture procedure](../../experiments/osv-scanner/README.md)

## Experiment matrix

Each row states the strongest available evidence. Provider command, stdout, stderr, real exit, elapsed time and cleanup are absent because provider execution did not run. Source-confirmed **FAIL** means a reviewed branch contradicts the needed general contract. Fixture input generation does not validate scanner behavior.

| ID | Scenario and acceptance condition | Result and evidence |
| --- | --- | --- |
| OSV-01 | Known vulnerable version returns exact target and expected advisory. | NOT RUN. Synthetic affected control has two entries; an official control needs a fixed archive. |
| OSV-02 | Fixed version returns confirmed checked-negative. | NOT RUN. Synthetic fixed boundary is v1.3.0. |
| OSV-03 | Mixed matching and non-matching targets have independently established coverage. | NOT RUN. Both input files contain the mixed inventory. |
| OSV-04 | Unknown public coordinate with valid Go identity reaches applicable lookup. | INCONCLUSIVE, source-confirmed branch: archive lookup is by ecosystem and matching by name/version, independent of registry existence. |
| OSV-05 | Unscannable coordinate cannot be accepted by row presence. | FAIL for row presence, source-confirmed filter and reattachment. Replay with a CycloneDX CPE-only component and a valid Go control. |
| OSV-06 | A missing expected tuple is reported as incomplete. | NOT RUN, adapter case. Drop one row from a valid envelope while holding expected inventory constant. |
| OSV-07 | Empty provider input yields no-packages outcome. | INCONCLUSIVE, source-confirmed sentinel when pre-filter inventory is empty. Empty vee plan skips provider independently. |
| OSV-08 | Missing Go ZIP fails closed without fallback. | INCONCLUSIVE, source-confirmed read error without download. |
| OSV-09 | Invalid outer ZIP or unreadable entry cannot be mistaken for complete. | FAIL for inner members, source-confirmed. Bad outer ZIP returns an error; bad JSON inside a valid ZIP is silently discarded. |
| OSV-10 | Multiple advisory IDs remain available for the same exact tuple. | NOT RUN. Two synthetic IDs target `affected`. Source deduplicates by package/advisory ID. |
| OSV-11 | IDs, aliases and original identity survive normalization. | NOT RUN. `VEE-ALIAS-01` is fixture data; source also emits grouping fields. |
| OSV-12 | Withdrawn advisory cannot generate an active finding. | INCONCLUSIVE, source-confirmed local filter excludes any advisory with a withdrawal timestamp. |
| OSV-13 | Pseudo-version remains the same exact tuple and matches the control. | NOT RUN. Both inputs contain the pseudo-version. |
| OSV-14 | A major-version module path stays in the lookup and result. | NOT RUN. Both inputs contain the /v2 control. |
| OSV-15 | Malformed explicitly selected input leaves execution incomplete. | INCONCLUSIVE, source-confirmed extraction error branch. |
| OSV-16 | Independent error retains any already validated positives and marks coverage incomplete. | INCONCLUSIVE, source-confirmed early return retains prior additions, and report/diagnostic behavior depends on plugin and overall status. Runtime field/log capture pending. |
| OSV-17 | Truncated output rejects that document and preserves the other side. | INCONCLUSIVE. A standard JSON parser rejected the truncated synthetic envelope and retained the independently parsed document. Adapter behavior remains unverified. |
| OSV-18 | Timeout leaves affected targets incomplete and verifies owned-container absence. | NOT RUN. |
| OSV-19 | User cancellation preserves trustworthy results and triggers bounded cleanup. | NOT RUN. |
| OSV-20 | Different archive digests make observations incomparable. | INCONCLUSIVE. Synthetic revision digests are reproducibly different; adapter comparison remains unverified. |

## Before/After boundary

These are specification-derived expectations for future deterministic adapter tests.

| Before → After, for a specific advisory | Expected classification |
| --- | --- |
| Affected → checked non-match or proven absent | Resolved |
| Checked non-match or proven absent → Affected | Introduced |
| Affected → Affected, with unique compatible identity | Persisting, including when an unrelated target failed |
| Checked non-match → checked non-match | No matching advisory in the checked scope |
| Affected → incomplete | Unknown; retain Before positive |
| Incomplete → Affected | Unknown; retain After positive |
| Different DB revisions, scanner builds, relevant conditions or scopes | Unknown; retain independent observations |
| Different source IDs with a unique explicit alias link | Compare after direct ID matches; keep both raw IDs |
| Multiple incompatible alias candidates | Unknown; retain raw IDs, aliases and evidence |

Absence comes from a valid Git declaration capture with applicable replacement context. Missing scanner output is incomplete. Preserve the expected, extracted and checked inventories separately, and store source ID, explicit aliases, modified/withdrawn fields and raw scope. Relationships are not aliases. Provider coverage and execution completeness remain independent of vulnerability policy. See [vee evidence contract](../specs/evidence.md) and [renodash PR #149](https://github.com/gkzz/renodash/pull/149/files).

## Docker trust and lifecycle

Use a trusted Docker binary, explicit local Unix endpoint, fixed cwd outside the repository and isolated private client config with a minimal environment. Refuse forwarded, remote, rootless, Desktop and ambiguous profiles until separately validated. Discard inherited Docker host/context/config/TLS settings, custom headers, credentials/helpers and proxy settings, including lower-case variants. Inspect effective daemon-side settings and test sterile environment with synthetic sentinel variables. Daemon network access, registry preparation, container connectivity and observed scanner requests are separate measurements. Docker's none driver provides a loopback-only network namespace, while Docker client proxy settings can inject container variables and context selection can redirect the daemon request. [None driver](https://docs.docker.com/engine/network/drivers/none/), [contexts](https://docs.docker.com/engine/manage-resources/contexts/), [client proxies](https://docs.docker.com/engine/cli/proxy/)

Require the pinned local image, `--pull=never`, `--network none`, non-root UID/GID, capability drop, no-new-privileges, read-only root and read-only input/DB. Apply CPU, memory, PID, scratch, output and deadline limits; inspect the actual container configuration. Avoid host credentials, repository, home, socket, remote log drivers and unnecessary host mounts. Verify no external connectivity and capture network observation separately from the effective flags. These were not measured in this investigation.

Reserve the name and ownership label before create, retain returned ID and verify the reservation before starting. Run `start --attach` separately. Killing the local client does not confirm the daemon removed anything. Reconcile with an independent cleanup deadline via reserved name/ID and label. On create interruption, one missing response while create may still be in flight is insufficient. Wait for known request settlement or report cleanup unverified. Positive evidence already captured can survive cleanup failure, but the required run is incomplete. [vee network policy](../specs/network-policy.md#lifecycle-and-cancellation), [create](https://docs.docker.com/reference/cli/docker/container/create/), [start](https://docs.docker.com/reference/cli/docker/container/start/), [remove](https://docs.docker.com/reference/cli/docker/container/rm/)

| Case | Cleanup expectation | Result |
| --- | --- | --- |
| Completion, start failure, cancel between create/start, cancel while running, timeout | Verify ID/ownership, stop/remove as needed, recheck absence on same endpoint. | NOT RUN |
| Cancel before create | No daemon mutating request. | NOT RUN |
| Create failure, cancel during create, late create | Distinguish definitive rejection from unresolved request; recheck reservation and remove a late owned object. | NOT RUN |
| Failed removal, unverified removal | Record container reference and failure. Never remove an unrelated object. | NOT RUN |

## Adoption gates

| Gate | Decision | Evidence |
| --- | --- | --- |
| G1 Exact Go coordinates | INCONCLUSIVE | Source supports multiple candidates. Runtime round-trip of version/path and matcher identity pending. |
| G2 Positive observations | INCONCLUSIVE | Source pipeline exists. Synthetic and official positive controls unexecuted. |
| G3 Negative observations | FAIL | Unchecked entries can be attached to the JSON, and the offline archive reader silently drops individual invalid advisory members. |
| G4 Incomplete coverage | FAIL | Inventory reconciliation could detect missing rows, but JSON cannot report omitted archive entries or which rows completed after an independent matcher failure. A separate validated coverage contract is required. |
| G5 Immutable comparison | INCONCLUSIVE | Content-addressed fixture prep is possible. Same-revision runtime and stability checks pending. |
| G6 Offline execution | INCONCLUSIVE | Offline source has a local-only read path. Supported endpoint and effective isolation not established. |
| G7 JSON and exit contract | INCONCLUSIVE | Pinned model, serialization and command dispatch traced. Raw observed outputs and exit codes pending. |
| G8 Execution and cleanup | INCONCLUSIVE | Lifecycle protocol specified. No daemon or fake-runner evidence. |

Changing input formats or choosing another v2.5.1 report format does not repair the local ZIP loader. Source inspection of v2.7.1 also found silent member omission in its pinned Scalibr dependency and no per-target checked marker in the scanner JSON model. Both releases therefore need additional coverage evidence. [v2.7.1 dependency](https://github.com/google/osv-scanner/blob/v2.7.1/go.mod#L13), [v2.7.1 loader dependency](https://github.com/google/osv-scalibr/blob/c80efcc25cd9/enricher/vulnmatch/osvlocal/zip.go#L184), [v2.7.1 report model](https://github.com/google/osv-scanner/blob/v2.7.1/pkg/models/results.go#L192)

The next independent candidate is Trivy. Upstream documents Go targets and an air-gapped mode, which warrants a pinned source check of exact-coordinate lookup and incomplete coverage reporting. Its documented `--list-all-pkgs` flag lists packages in JSON; that inventory alone cannot prove lookup completion. Its gate status is unverified. On an authorized OSV-Scanner runtime, the first remaining control is silent member loss with a one-target invocation and the two fixture archives. [Trivy Go coverage](https://trivy.dev/docs/latest/coverage/language/golang/), [Trivy air-gap instructions](https://trivy.dev/docs/latest/advanced/air-gap/), [Trivy CLI flags](https://trivy.dev/docs/latest/guide/references/configuration/cli/trivy_repository/) If a revised candidate can establish strict coverage, then run the same-revision positive/negative controls and Docker teardown matrix before implementation. Current specifications already require this evidence; no specification changes are proposed.

## Alternative screening: Trivy v0.76.2

The pinned Go module analyzer parses `go.mod` and can supplement its inventory with `go.sum` and local dependency metadata. Use a generated CycloneDX inventory as the first input to investigate for Trivy, and use an isolated `go.mod` as the comparison. Verify which packages actually enter the Go driver, including the pseudo-version and `/v2` controls. [Go module analyzer](https://github.com/aquasecurity/trivy/blob/v0.76.2/pkg/fanal/analyzer/language/golang/mod/mod.go#L80)

The library detector calls the Go driver with package name and version and propagates advisory lookup errors. It also returns no findings and no error when there is no driver, and skips packages with empty versions. The JSON result exposes separate package and vulnerability arrays without per-package lookup status. A credible negative observation would need a constrained Go-only path that proves every expected coordinate reaches the detector, plus evidence that the pinned DB and lookup handle missing or corrupt data. Reconcile exact inventory before interpreting any negative result. [Library detector](https://github.com/aquasecurity/trivy/blob/v0.76.2/pkg/detector/library/detect.go#L12), [driver and DB lookup](https://github.com/aquasecurity/trivy/blob/v0.76.2/pkg/detector/library/driver.go#L105), [JSON result model](https://github.com/aquasecurity/trivy/blob/v0.76.2/pkg/types/report.go#L145)

This was a source-only screen. Trivy's gates remain unverified. The next discriminator is whether a valid Go target with zero matches can be distinguished from a target skipped before lookup and from a required advisory bucket that is missing. A version and a package row alone are insufficient for that comparison.

## Verification and resources

See the [fixture and capture procedure](../../experiments/osv-scanner/README.md) for commands. The synthetic fixtures are test inputs and illustrative JSON. No provider output was captured. Fixture generation completed locally and verified archive determinism, corruption control and target parity. The simulated JSON decoding check, both Git whitespace checks, and direct whitespace and local link checks passed. No Docker containers, images, volumes or networks were created or removed. No global tools were installed. The source archives and extraction trees are disposable local research data outside Git.

[dep]: https://github.com/google/osv-scanner/blob/v2.5.1/go.mod
[flags]: https://github.com/google/osv-scanner/blob/v2.5.1/cmd/osv-scanner/internal/helper/flags.go
[scan]: https://github.com/google/osv-scanner/blob/v2.5.1/pkg/osvscanner/scan.go
[scanner]: https://github.com/google/osv-scanner/blob/v2.5.1/pkg/osvscanner/osvscanner.go
[build]: https://github.com/google/osv-scanner/blob/v2.5.1/pkg/osvscanner/vulnerability_result.go
[filter]: https://github.com/google/osv-scanner/blob/v2.5.1/internal/scalibrannotator/filter/filter.go
[model]: https://github.com/google/osv-scanner/blob/v2.5.1/pkg/models/results.go
[serializer]: https://github.com/google/osv-scanner/blob/v2.5.1/internal/output/machinejson.go
[dispatch]: https://github.com/google/osv-scanner/blob/v2.5.1/cmd/osv-scanner/internal/cmd/run.go
[source-command]: https://github.com/google/osv-scanner/blob/v2.5.1/cmd/osv-scanner/scan/source/command.go
[source-tests]: https://github.com/google/osv-scanner/blob/v2.5.1/cmd/osv-scanner/scan/source/command_test.go
[gomod]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/extractor/filesystem/language/golang/gomod/gomod.go
[cdx]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/extractor/filesystem/sbom/cdx/cdx.go
[spdx]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/extractor/filesystem/sbom/spdx/spdx.go
[scanner-json]: https://github.com/google/osv-scanner/blob/v2.5.1/internal/scalibrextract/language/osv/osvscannerjson/extractor.go
[normalize]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/internal/osvutil/osvutil.go
[report-normalize]: https://github.com/google/osv-scanner/blob/v2.5.1/internal/imodels/imodels.go
[matcher]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/matcher.go
[enricher]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/osvlocal.go
[zip-loader]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/zip.go
