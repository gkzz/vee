# Prepared Go advisory dataset

Defer adoption of OSV-Scanner v2.7.1 with the OSV Go export for [online reviews](../adr/0007-online-review-flow.md). Both sides used the same read-only archive. Yet removing or breaking two records made a known vulnerable version return exit 0 with no findings. Under the [evidence contract](../specs/evidence.md#vulnerability-observations-and-comparisons), keep the observed IDs and leave the comparison Unknown.

## Why this pair

For #30 under #28, we could reuse [the #23 binary, archive and isolated runner](osv-scanner-v2.7.1-profile.md) and test the exact [#29 fixtures](osv-api-coverage.md#shared-fixtures-for-29-30-and-31). This isolates the effect of changing records while holding the matcher and targets fixed.

- [#3](osv-scanner-contract.md) identified silent loss in v2.5.1. We reproduced that failure in v2.7.1 using public records. The filtered package issue from #23 remains a separate reason to distrust package rows. We did not repeat that control.
- [#4](osv-scalibr-matcher.md) found limits to schema validation and range handling at another SCALIBR revision. We tested record loss here. We did not transfer its range results to this build.
- [#24](grype-provider-profile.md) found an apparently clean result after a decoding error in Grype. We used that failure mode as a control and kept one matcher for this study.

## Results

Each invocation requested one exact version of `github.com/gogo/protobuf`. The Go index on 2026-12-12 predicted GO-2021-0053 for P1 (Before v1.3.1) and no match for P2 (After v1.3.2). The GO record and GHSA-c3h9-896r-86jm identify CVE-2021-3121. Expect both IDs with intact records. A missing or unreadable record should prevent a claim of complete coverage.

Each cell gives the exit code and findings. Every JSON response contained the requested package row. A dash means no IDs. The [16 observations](../../experiments/osv-scanner/prepared-observations.json) include coordinates, UTC times, durations and SHA-256 digests for stdout and each available archive.

| Archive | P1 | P2 | Coverage assessment |
| --- | --- | --- | --- |
| official | 1, GO and GHSA | 0, — | Both match expectations. Internal completion remains unverified. |
| missing, no ZIP | 127, — | 127, — | Both failed. Standard error reported a missing offline database. |
| omit, remove both records | 0, — | 0, — | P1 missed both IDs. Neither target has reliable coverage. |
| partial, replace GO JSON with `{` | 1, GHSA | 0, — | P1 retains GHSA but loses GO. P2 coverage remains unknown. |
| broken, replace both JSON bodies with `{` | 0, — | 0, — | P1 looks clean. Neither target has reliable coverage. |
| stale, keep only records modified before 2026 UTC | 0, — | 0, — | Both lack current coverage. P1 missed both IDs. |
| old, set file modification time to 2020-01-01 UTC | 1, GO and GHSA | 0, — | Same bytes and results as official. Completion remains unverified. |
| repacked, rewrite the ZIP with unchanged records | 1, GO and GHSA | 0, — | Same findings. Neither target has an authenticated archive from the scanner alone. |

P2 stdout was byte-identical across all eight cases. P1 stdout was identical for missing, omit, broken and stale. Only the missing archive returned a failure code in this group. The broken archive passed ZIP CRC checks and the scanner reported loading it without a record error.

The local equivalents of an omitted, failed and partial lookup are a missing record, an unavailable database and one unreadable alias record. Unlike an omitted API slot, a missing record leaves the package row intact. The two invocations isolate failures across targets. There is no continuation request or rate limit during local matching.

## Revision, freshness and costs

On 2026-12-13 UTC from 01:23:40 to 01:23:43, two HTTPS GETs returned HTTP 200. The [Linux release](https://github.com/google/osv-scanner/releases/tag/v2.7.1) took 1.866 s for 58,187,936 bytes. The [Go export](https://osv-vulnerabilities.storage.googleapis.com/Go/all.zip) took 1.193 s for 13,356,624 bytes. The binary matched the #23 SHA-256 pin. It reports OSV-SCALIBR 0.5.3. The scanner source pins SCALIBR at `c80efcc25cd9`.

The export contained 10,228 entries. Generation `1797029316438620` had Last-Modified `2026-12-11T22:48:36Z`. The runner mounted the same file read-only for both official lookups. SHA-256 before and after each matched `0eb4fdaa70505f5175d5ad945a04bf4e5fe827fb249e33ecf12acf15d477f924`. A trusted pin detects the altered copies. A digest computed from an unknown file alone cannot authenticate its origin. We did not verify a signed export or upstream ingestion.

The storage time dates the object. The file time can change independently. The stale control retained 1,984 entries by filtering the current export on the date in `modified`. It simulates missing updates. It cannot reconstruct a historical release. For #31, distinguish identical input bytes from evidence that all relevant records arrived and the matcher processed them.

The official P1 and P2 runs took 730 and 668 ms on Linux x86_64 WSL2 6.18.58.1 with Python 3.15.2 and Bubblewrap 0.6.1. Each timing includes process startup, isolation and database loading. These single sequential samples exclude downloads and archive preparation.

## Replay

Use the [#23 host prerequisites](../../experiments/osv-scanner/README.md#replay-the-v271-profile) and a fresh scratch directory. From the repository root, fetch the pinned generation for replay. Availability of old generations can change.

```sh
set -eu
scratch=$(mktemp -d)
db="$scratch/official/osv-scalibr/Go"
mkdir -p "$db"
curl -fsSL --max-time 90 -o "$scratch/scanner" https://github.com/google/osv-scanner/releases/download/v2.7.1/osv-scanner_linux_amd64
curl -fsSL --max-time 90 -D "$scratch/headers" -o "$db/all.zip" 'https://osv-vulnerabilities.storage.googleapis.com/Go/all.zip?generation=1797029316438620'
chmod u+x "$scratch/scanner"
python3 -B experiments/osv-scanner/prepared.py "$scratch"
cat "$scratch/replay/observations.json"
```

The [replay script](../../experiments/osv-scanner/prepared.py) checks the export pin. The [probe](../../experiments/osv-scanner/probe.py) checks the scanner pin before launch and after exit. Inspect each run's `stdout`, `stderr` and `run.json` under `replay/`. Exit codes in the table belong to the scanner. Before writing `observations.json`, the script checks that each case and side appears once with the expected exit code and advisory IDs. A mismatch stops publication and leaves the individual runs available for inspection. The [unit tests](../../experiments/osv-scanner/test_prepared.py) also check the saved observations without running the scanner.

For a refresh, fetch the unversioned export into a new directory. Record headers, acquisition time, size and digest. Verify the new generation and review the pin and fixture expectations before replay. Budget one full export download per refresh and keep the selected copy fixed throughout a review.

Only setup used public release and export URLs. Neither request included module coordinates. The runner used a new network namespace and offline mode with resolution disabled. Only the two public fixtures entered the scanner. Keep private paths out of inputs and logs. This experiment did not exercise private module filtering or certify production isolation.
