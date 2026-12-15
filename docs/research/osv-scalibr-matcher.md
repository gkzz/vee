# OSV-SCALIBR offline matching investigation

## Decision

**Reject candidate A at the investigated pin for the MVP.** The gate failures below apply to the structural-only configuration. A profile with semantic preflight remains unverified and would require further validation and ongoing maintenance. A strict archive reader can detect unreadable or undecodable records. The public matcher still discards information needed to distinguish an unsupported range from a checked negative. It also ignores the effect of a valid `limit` event. A wrapper would have to own a Go-specific semantic acceptance contract and establish that every relevant record fits it. Archive validation and a narrow set of positive controls cannot establish that contract.

The original OSV-Scanner CLI fails G3 and G4. A constrained CLI with prevalidated data still needs independent per-target completion evidence. Trivy remains inconclusive after a targeted Go lookup review. Keep the provider decision open, preserve the default fail-closed policy, and proceed with the independent Go project bootstrap.

## Baseline and versions

PR #3 merged into `main` at `530f79db6bab818d32b3acba8180c059873035fd`, the base of `spike/osv-scalibr-matcher`. The final PR head was `0de282d4bdc93054176e4c9320b3be5a806e6ab3`. The original report and experiment tree match that head. See [PR #3](https://github.com/gkzz/vee/pull/3), the [scanner report](osv-scanner-contract.md), and its [fixtures](../../experiments/osv-scanner/README.md).

- OSV-SCALIBR `v0.5.3-0.20260814002154-23fa66ca68dd`, commit `23fa66ca68dd17bfdbe0b8b3536d1887a3a940da`. Its module declares Go 1.26.3 and OSV schema Go bindings `v0.0.0-20260424063704-83285ce2a866`. OSV-Scanner v2.5.1 pins the same SCALIBR revision and newer bindings `v0.0.0-20260730052020-9509daabeece`. A future standalone experiment must record its own resolved versions. [SCALIBR module][scalibr-mod], [Scanner module][scanner-mod]
- OSV-Scanner v2.5.1, commit `c84fa4568f2526d0333e9a914ea8a0a5f74ad68b`, and Trivy v0.76.2 use the same pins from PR #3. OSV schema 1.9.3 is the published format reference used for expectations. The bindings above are separately versioned. [OSV schema][schema]

## Public matcher contract

The pinned function accepts `allVulns []*osvpb.Vulnerability` and `pkg *extractor.Package`, and returns `[]*osvpb.Vulnerability`. It has no error or context argument. It walks the supplied slice, skips withdrawn records, and returns original advisory pointers with repeated matching IDs suppressed. Aliases remain advisory metadata. The matcher does not merge aliased IDs or detect ambiguous advisory identity. [Pinned API][zip], [ID comparison][identity]

For an ordinary Go module, the proposed input is a non-nil package with a full, case-preserved module path in `Name`, an exact version in `Version`, and `PURLType: purl.TypeGolang`. Leave source and metadata overrides unset. Ecosystem derives from PURL type. The normalizer reconstructs names from PURL metadata and can append a Go major suffix from its subpath. Avoid applying the same suffix twice and verify the resulting identity. The special name `go` maps to `stdlib`. Check that Go paths and versions are consistent before invoking the matcher, including `/v2` and higher suffixes, legacy `+incompatible` forms, and pseudo-versions. The matcher compares the normalized name exactly. It compares explicit versions literally and routes Go ranges through the semver parser. The semver dispatch alone gives no guarantee for every Go version shape. [Package fields][pkg], [normalization][normalize], [matching][match], [version dispatch][semantic]

For well-formed ECOSYSTEM and SEMVER intervals, the source includes `introduced` and excludes `fixed`. It handles `last_affected` inclusively. The matcher sorts event slices in place. Treat decoded advisories as mutable and keep concurrent calls from sharing those slices. The source handles GIT/version-list lookup for a distinct source-coordinate path. For ordinary Go package ranges it returns false when it encounters an unsupported type, including before a later supported interval. An empty event list also returns false. It recognizes `limit` when sorting events but has no branch that applies the limit during evaluation. The matcher ignores comparison errors and calls panic-capable parsers. A matching Go record with a blank target version can be reported as affected or enter the parser, depending on its ranges. A panic boundary can report process failure, while a normally returned empty slice carries no reason. [Range evaluation][match], [panic behavior][semantic]

Upstream unit tests include ECOSYSTEM and SEMVER ranges, unsorted events, explicit versions, and Go stdlib name mapping. ZIP tests exercise cache and archive loading. These tests were read as source. Their execution and coverage of the complete vee contract remain unverified. [Matcher tests][match-tests], [ZIP tests][zip-tests]

## Strict archive loading

There are two different artifacts. OSV.dev publishes the Go ecosystem export consumed by SCALIBR as `Go/all.zip`. The Go project publishes `vulndb.zip` with indexes and advisory records. Keep their provenance and coverage scope distinct. For the latter, identify the documented indexes and ID records before decoding entries. For the former, establish the export's member layout and whether an independently trusted inventory is available. The synthetic fixtures model the ecosystem export only. [SCALIBR cache and export][cache], [Go database format][go-db]

A practical structural boundary would:

1. Bind source, retrieval time, scope and SHA-256 to the same immutable bytes used for both sides. Reject missing or changed data. Define freshness separately.
2. List the central directory entries and check member layout, names, types and uniqueness. Read each expected member through EOF with CRC and length checks. Reject truncated records and archives. Avoid extraction to filesystem paths from the archive.
3. Decode every expected advisory with the pinned bindings. Enforce schema requirements that protobuf decoding alone does not prove, including required identity and event shape. Reconcile index IDs and record IDs when an authoritative index exists. Reject duplicate IDs and record conflicting aliases separately from duplicate identity.
4. Apply explicit caps on archive bytes, member count, per-member and total expanded bytes, object counts and output. Check cancellation between bounded reads and decodes. Abort coverage on any failure and keep only independently attributable observations.
5. Establish semantic support for all potentially relevant active records before issuing a negative observation. This requires supported package and range types, valid version tokens and coherent event sequences, plus assurance that the matcher implements each allowed event. A validator could reject `limit` or GIT for a deliberately narrower profile. The acceptable coverage and rejection rate of that profile on a pinned public archive are unknown.

The structural checks would address the silent member losses in SCALIBR's ZIP reader. A checksum verifies the input revision. An index can verify consistency within a supplied dataset. Upstream completeness, decoder compatibility, and matching semantics each require separate evidence. A negative observation would need exact target identity, validated dataset scope and revision, semantic support and explicit target completion within the deadline. The pinned matcher supplies findings only. [ZIP reader][zip], [Evidence contract](../specs/evidence.md)

## Experiment matrix

Expectations below come from the OSV format and the vee coverage contract. Fixture paths in the table are relative to `example.invalid/`. Abbreviated advisory IDs refer to `VEE-FIXTURE-*`. Use the existing archive generator. Rows marked **source** describe pinned control flow. Rows marked **fixture** describe observed input preparation and independent structural checks. Every matcher, scanner and strict-loader execution is **NOT RUN**, with exit status unavailable. No new loader or harness was built after the source counterexamples. Public dependencies were inspected as source and were not downloaded into a Go build cache.

| ID | Fixture and independent expectation | Evidence and limitation |
| --- | --- | --- |
| M01 | `affected@v1.2.0`, record 01 affects it | Source. Valid interval follows the inclusive/exclusive comparison path. Runtime positive unverified. |
| M02 | `fixed@v1.4.0`, record 03 does not affect it | Source. Beyond the fixed boundary takes the negative path. Completion unverified. |
| M03 | `affected@v0.9.0`, below introduction | Source. Below introduction takes the negative path. Runtime unverified. |
| M04 | `absent@v1.2.0`, no matching advisory | Source. Nonmatching names are skipped. The nil result alone carries no coverage. |
| M05 | `affected@v1.2.0`, both 01 and 02 | Source. Distinct matching IDs are appended. Runtime unverified. |
| M06 | Record 01 retains `VEE-ALIAS-01` | Source. Returns original advisory pointer. Alias correlation is external. |
| M07 | Record 06 is withdrawn and excluded | Source. Outer loop skips records with a withdrawal timestamp. |
| M08 | `pseudo@v0.0.0-20260101000000-0123456789ab`, record 05 applies at introduction | Source. Go uses semver dispatch. Exact pseudo-version representation and ordering unverified. |
| M09 | `major/v2@v2.0.0` matches 04 while the unsuffixed path does not | Source. Full normalized name equality applies. Constructor round-trip unverified. |
| M10 | `fixed@v1.3.0` is outside record 03 | Source. Fixed comparison excludes equality. Runtime unverified. |
| M11 | `--corrupt-member` archive, malformed JSON in 05 must fail coverage | Fixture. ZIP CRC passes while JSON parsing fails for 05. Source. Upstream loader silently skips it. |
| M12 | Proposed variation of 05 with a non-timestamp string for `modified` must fail decoding | Source. The ZIP loader suppresses protobuf JSON errors. The proposed record and binding-specific result remain unexecuted. |
| M13 | Proposed Go SEMVER record with `introduced: 1.0.0` and `limit: 1.3.0`. At `v1.4.0` the range alone is insufficient for a positive. A relevant unsupported range must leave coverage incomplete. | Source. The limit does not close the active interval. An unsupported range can end traversal without a reason. No runtime reproduction. |
| M14 | Truncated central directory must fail. A well-formed but incomplete archive needs trusted revision or inventory evidence. | Fixture. Python `zipfile.is_zipfile` returned `False` after the last 22 bytes were removed. Source. SCALIBR propagates ZIP open errors. The well-formed archive with omitted records was not tested. |
| M15 | Two records with ID 01 and differing advisory fields must fail identity validation | Source. The matcher keeps the first matching record for an ID. Duplicate archive variant unexecuted. |
| M16 | Empty version, path-major mismatch or unsupported ecosystem must leave coverage incomplete | Source. Validation is external. Missing or mismatched inputs can cause a skip, affected result or panic, depending on the path. |
| M17 | Cancel after input load and during matching. Require bounded termination and cleanup. | Source. Public function has no context. A canceled waiter cannot stop its execution. Process teardown unverified. |
| M18 | Exceed compressed, expanded or event budgets. Require a typed failure and no negative completion. | Source. Function has no budgets. Actual RSS, CPU and enforcement unmeasured. |

## Execution models and dependencies

| Model | Isolation, cancellation and maintenance |
| --- | --- |
| In-process matcher | Small call surface. Shares memory, privileges and process lifetime with vee. Cooperative ZIP cancellation would not stop a running matcher call. A goroutine deadline only bounds the wait. |
| Native helper process | Can expose versioned per-target results and be terminated, waited on and cleaned up. Needs independently verified network denial, resource controls and process-group cleanup. A deadline cannot establish semantic completion. |
| Containerized helper | Candidate profile if a future matcher can prove coverage. Requires a trusted local daemon, pinned helper image, no networking or pulls, read-only mounts, bounded output and teardown verification. vee would own helper builds, patching and licensing. |
| Existing external scanner | Fits the proposed Docker boundary. Preserves upstream binary ownership. Still requires the exact evidence and lifecycle contract for that scanner and DB pair. |

The matcher body performs no I/O. Importing `osvlocal` also brings in code that can fetch archives over HTTP, and package normalization imports shared metadata and ecosystem parsers. Direct match invocation bypasses DB acquisition and enricher initialization. The actual linked dependency closure, package initializers, and network behavior were unverified. The module manifest includes dependencies for broader scanning functionality and cannot be used as a binary dependency count. A future executable check would record `go list -deps`, resolved modules and licenses, inspect init paths and observe network behavior under isolation. [Cache and HTTP path][cache], [ZIP fetch][zip], [normalization][normalize], [module manifest][scalibr-mod]

Without indexing, matching walks the supplied advisories for each target. It also sorts applicable event lists and linearly checks IDs already returned. Retaining a decoded archive adds memory cost relative to the compressed input. CPU and RSS limits need an external enforcement boundary and measured budgets on a representative pinned dataset. No stable coverage or error guarantee was identified for the exported pre-v1 API. SCALIBR, OSV-Scanner and Trivy use Apache-2.0 at their project roots. A shipped helper would also need review of the resolved transitive licenses, notice requirements and feed terms. [SCALIBR license](https://github.com/google/osv-scalibr/blob/23fa66ca68dd/LICENSE), [Scanner license](https://github.com/google/osv-scanner/blob/v2.5.1/LICENSE), [Trivy license](https://github.com/aquasecurity/trivy/blob/v0.76.2/LICENSE)

## Candidate comparison and gates

**A. OSV-SCALIBR plus a strict loader.** Reject the pinned combination. It avoids the CLI's extracted-inventory ambiguity and provides direct positives for recognized records. A small byte and schema validator leaves semantic omissions and unsupported inputs indistinguishable from negatives. A broader validator would duplicate the matcher support contract and require ongoing validation against the feed. Runtime isolation would also require a separate execution model.

**B. OSV-Scanner v2.5.1 with constrained Go input and strict preflight.** Reject as a current adoption path. An immutable archive preflight can address unreadable members if the scanner consumes the same bytes and decoder semantics. A synthetic one-target `go.mod` can reduce extraction ambiguity, but does not make a reported target an explicit completed lookup. The pinned CLI also shares the range interpreter from A. [PR #3 findings](osv-scanner-contract.md)

**C. Trivy v0.76.2.** Inconclusive. The Go detector propagates lookup errors, but can return empty success when no driver exists and skips empty versions. The result has package and finding arrays with no per-target completion status. To close that gap, a constrained path must prove each exact target reaches the Go driver and that the expected DB bucket is present. This would carry a different database lifecycle and full scanner footprint. Offline mode, runtime limits, and cleanup were not exercised. [Trivy detector](https://github.com/aquasecurity/trivy/blob/v0.76.2/pkg/detector/library/detect.go), [driver](https://github.com/aquasecurity/trivy/blob/v0.76.2/pkg/detector/library/driver.go), [report model](https://github.com/aquasecurity/trivy/blob/v0.76.2/pkg/types/report.go)

The SCALIBR column covers the pinned matcher with ZIP and schema validation only. A narrower profile that rejects unsupported matching semantics before invocation is **INCONCLUSIVE** for G2–G4. Its coverage and rejection rate on a representative pinned archive remain unknown. A versioned helper result contract is **INCONCLUSIVE** for G7 pending implementation and verification. The MVP decision reflects the added validation and maintenance required to establish those contracts.

| Gate | Original OSV-Scanner CLI | SCALIBR with structural validation only |
| --- | --- | --- |
| G1 Exact target representation | INCONCLUSIVE. Candidate inputs identified, runtime reconciliation pending. | INCONCLUSIVE. Explicit fields identified, Go coordinate round-trip pending. |
| G2 Reliable positives | INCONCLUSIVE. Result pipeline traced, real controls pending. | FAIL. A valid limit can reach matching and is ignored during range evaluation. |
| G3 Reliable per-target negatives | FAIL. Inventory and empty findings cannot prove completed lookup. | FAIL. Unsupported ranges and absent findings can produce the same slice. |
| G4 Incomplete coverage detection | FAIL. ZIP member loss and per-target omissions can be silent. | FAIL. Strict loading can detect byte and schema omissions, but the proposed matcher still cannot report semantic omissions. |
| G5 Immutable DB comparability | INCONCLUSIVE. Fixture preparation demonstrates digest potential, real same-revision execution pending. | INCONCLUSIVE. Proposed immutable input, no loader or comparison exercised. |
| G6 Verified offline execution | INCONCLUSIVE. Local DB path traced, Docker isolation unverified. | INCONCLUSIVE. In-memory call path traced, binary initialization and isolation unverified. |
| G7 Stable provider result and error contract | INCONCLUSIVE. Pinned JSON and exit handling traced, actual outputs pending. | FAIL when the API is the result boundary. The findings slice carries no status or error, and panic paths exist. |
| G8 Bounded execution, cancellation and cleanup | INCONCLUSIVE. Lifecycle profile pending verification. | FAIL in process. No cancellation or resource budget. Helper enforcement remains INCONCLUSIVE. |

## Specification and upstream follow-up

Use the proposed [evidence contract](https://github.com/gkzz/vee/discussions/73) and [local Docker boundary](https://github.com/gkzz/vee/discussions/72) as the adoption criteria. If a future helper earns consideration, propose a versioned result with per-target completion, typed failure and immutable DB identity for G7. For G6 require evidence of the actual helper runtime's network denial, read-only data inputs and absence of implicit preparation. For G8 require demonstrated termination, output and memory bounds, and cleanup on failure. These would be explicit proposed adaptations of the gate evidence, subject to a separate review.

Upstream SCALIBR PR #2429 covers unknown-ecosystem panic handling. The Scanner release notes refer to #2544 for aggregating ecosystem DB-load errors. Neither establishes a per-member failure contract at this pin. The limited upstream search found no direct match for pinned member-level omission. [Ecosystem fix](https://github.com/google/osv-scalibr/pull/2429), [Scanner release notes](https://github.com/google/osv-scanner/releases)

A source-based issue draft would ask for a member-level decode failure to reach the offline caller. Use the existing synthetic archive with and without `--corrupt-member`. The changed record is the sole advisory for `example.invalid/pseudo`. Expected behavior is an explicit failure or partial DB state naming the bad member. Source indicates the failed decode returns from the member handler and the outer loader completes successfully. Confirm against the supported upstream version with a public synthetic fixture before filing. No upstream publication was made.

## Verification

- `gh pr view 3 -R gkzz/vee --json state,mergeCommit,headRefOid,baseRefName,url` returned MERGED. `git ls-remote --heads origin main spike/osv-scalibr-matcher` returned the base SHA for `main` only. `git merge-base main HEAD` returned the same SHA.
- `git diff --exit-code 0de282d 530f79d -- docs/research/osv-scanner-contract.md experiments/osv-scanner` exited 0 with no differences.
- `go version` reported Go 1.27.4. `docker --version` reported 28.1.1. `stat -c '%F %A %U %G' /var/run/docker.sock` identified a socket owned by `nobody:nogroup`. No daemon connection was made because the endpoint's locality and trust remain unverified.
- In a Python 3 temporary directory, ran `python3 experiments/osv-scanner/fixtures/create_db.py "$fixture_root/valid"`, repeated it with `"$fixture_root/repeat"`, and ran it with `"$fixture_root/malformed" --corrupt-member`. All three commands exited 0. An independent Python standard-library check exited 0. It compared the valid ZIP bytes, read all six members, verified their CRCs and checked advisory IDs. It confirmed that the corrupt fixture differs only in the malformed member. It also confirmed that `zipfile.is_zipfile` returned `False` for the M14 copy truncated by 22 bytes. It confirmed the temporary directory was removed.
- `git diff --check` and `git diff --cached --check` exited 0. A direct Python check of both edited files passed for trailing whitespace, relative links and reference definitions. The direct check includes the untracked report.
- Provider tests, measured resource limits and Docker isolation were not run. Secretlint was unavailable. No build or experiment module was created.


### Reproduce the M14 truncation check

Run from the repository root. The command generates the synthetic archive in a temporary directory and checks whether Python recognizes the truncated file as a ZIP archive.

```sh
python3 - <<'PYTHON'
import subprocess
import tempfile
import zipfile
from pathlib import Path

with tempfile.TemporaryDirectory() as directory:
    root = Path(directory)
    destination = root / "valid"
    subprocess.run(
        ["python3", "experiments/osv-scanner/fixtures/create_db.py", str(destination)],
        check=True,
    )
    valid = destination / "osv-scalibr" / "Go" / "all.zip"
    assert zipfile.is_zipfile(valid)
    truncated = root / "truncated.zip"
    truncated.write_bytes(valid.read_bytes()[:-22])
    is_zip = zipfile.is_zipfile(truncated)
    print(f"is_zipfile(truncated.zip) = {is_zip}")
    assert not is_zip

assert not root.exists()
PYTHON
```

The command exited 0 and printed `is_zipfile(truncated.zip) = False`. This check covers the truncated fixture. A well-formed archive with missing records remains untested.

[zip]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/zip.go
[cache]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/matcher.go
[pkg]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/extractor/extractor.go
[normalize]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/internal/osvutil/osvutil.go
[match]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/internal/vulns/vulnerability.go
[identity]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/internal/vulns/vulnerabilities.go
[match-tests]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/internal/vulns/vulnerability_test.go
[zip-tests]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/enricher/vulnmatch/osvlocal/zip_test.go
[semantic]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/semantic/parse.go
[scalibr-mod]: https://github.com/google/osv-scalibr/blob/23fa66ca68dd/go.mod
[scanner-mod]: https://github.com/google/osv-scanner/blob/v2.5.1/go.mod
[go-db]: https://go.dev/doc/security/vuln/database
[schema]: https://ossf.github.io/osv-schema/
