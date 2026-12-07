# Reproduce the offline scanner contract experiments

See the [research report](../../docs/research/osv-scanner-contract.md) for the investigated results and gate decisions. The provider commands below are a manual protocol for an authorized Linux Docker Engine host. Fixture preparation uses only Python's standard library.

## Prepare synthetic inputs

From this directory, use a new scratch directory outside the repository.

```sh
scratch=$(mktemp -d)
mkdir "$scratch/input"
cp fixtures/go.mod fixtures/inventory.cdx.json "$scratch/input/"
python3 fixtures/create_db.py "$scratch/valid"
python3 fixtures/create_db.py "$scratch/bad-member" --corrupt-member
mkdir -p "$scratch/missing/osv-scalibr" "$scratch/bad-zip/osv-scalibr/Go"
printf 'invalid ZIP\n' > "$scratch/bad-zip/osv-scalibr/Go/all.zip"
sha256sum "$scratch/"*/osv-scalibr/Go/all.zip
```

For a non-root daemon-container UID to read the mounted inputs, arrange file and directory permissions on the dedicated fixture paths. Keep the scratch parent accessible only to the operator. Use read-only mounts and record both archive and input digests before and after each scan. Two separate runs of the fixture generator with the same inputs should yield identical bytes.

The expected matches below come from the fixture advisory definitions. They are hypotheses for provider execution.

| Go target | Expected active IDs from valid fixture |
| --- | --- |
| example.invalid/affected v1.2.0 | VEE-FIXTURE-01, VEE-FIXTURE-02 |
| example.invalid/fixed v1.3.0 | None; this is the exclusive fixed boundary of VEE-FIXTURE-03 |
| example.invalid/major/v2 v2.1.0 | VEE-FIXTURE-04 |
| example.invalid/pseudo v0.0.0-20260101000000-0123456789ab | VEE-FIXTURE-05 |
| example.invalid/unknown v1.0.0 | None; no advisory entry names this package |

VEE-FIXTURE-01 has alias VEE-ALIAS-01. VEE-FIXTURE-06 is a withdrawn affected-module control. The `bad-member` variant truncates the JSON content of VEE-FIXTURE-05 but writes it into a valid ZIP. For the clearest G3 reproduction, use only the pseudo-version target and compare reports against the two archives. The archives have incompatible revision identities, so interpret the result as a loader control and avoid making a Before/After vulnerability transition claim.

## Prepare authorized official assets

Get the official v2.5.1 image in a dedicated preparation session from the upstream GHCR release repository. Compare the release/platform/digest against the [published registry metadata](https://github.com/google/osv-scanner/pkgs/container/osv-scanner/versions?filters%5Bversion_type%5D=tagged). Use that pinned digest during acquisition, keep upstream provenance attestations or signatures if available, and record the actual verification method. Inspect the local image identifier, platform, version and entrypoint on the approved endpoint before running the experiment. Preparation involves network access and is separate from scanning.

Download the Go archive through the [upstream manual download path](https://google.github.io/osv-scanner/usage/offline-mode/#manual-database-download) into a new controlled directory as `osv-scalibr/Go/all.zip`. Record its URL, retrieval time, available object generation and hash metadata, exact SHA-256, and verification result. The hash identifies bytes, and ZIP CRC checks only detect certain transport or storage failures. Check each expected member according to the pinned schema/reader contract before treating the snapshot as eligible for negative evidence. Atomically promote the reviewed revision and preserve it for retries. Select a known affected and fixed version from an advisory independently of the scanner report. Use only public fixture coordinates.

## Run the authorized local Docker experiment

First confirm the operator-selected Unix socket terminates at a supported local Linux Docker Engine and record daemon/client version, host profile and platform. An existing socket pathname is insufficient. Supply the trusted Docker binary as `docker_bin` and full local Unix URL as `endpoint`. Create an empty private client config and use the same sanitized wrapper for every daemon call.

```sh
mkdir -m 700 "$scratch/client"
cd "$scratch"
vee_docker() {
  env -i PATH=/usr/bin:/bin LANG=C "$docker_bin" \
    --config "$scratch/client" --host "$endpoint" "$@"
}
image=ghcr.io/google/osv-scanner@sha256:1547b7c2783d4f266b24fe86ab4dfc18d058588244c58384ac9f56dddb304511
vee_docker version
vee_docker image inspect "$image"
```

Use fresh high-entropy values for `name` and `owner` for each attempt. Reserve them in the experiment record before create. Use `db="$scratch/valid"` initially and select either `go.mod` or `inventory.cdx.json` as `input`. Keep both input and database mounts restricted to the prepared fixture.

```sh
vee_docker container create --name "$name" --label "dev.vee.spike.owner=$owner" \
  --platform linux/amd64 --pull=never --network none \
  --read-only --user 65532:65532 --cap-drop ALL --security-opt no-new-privileges \
  --cpus 1 --memory 512m --pids-limit 64 \
  --tmpfs /tmp:rw,nosuid,nodev,noexec,size=16m --log-driver none \
  --mount "type=bind,source=$scratch/input/$input,target=/input/$input,readonly" \
  --mount "type=bind,source=$db,target=/db,readonly" \
  "$image" scan source --offline --no-resolve --all-packages \
  --format json --local-db-path /db --lockfile "/input/$input"
```

Capture create stdout/stderr/status separately. Record the returned ID, and inspect the ID, ownership label, effective settings, environment, bind mounts, image and platform before starting. Use an external supervisor for `vee_docker container start --attach "$id"` with a hard wall deadline, separate bounded stdout/stderr streams and an explicit overflow state. Capture attached output, Docker client status, and the container's recorded process exit, since CLI/attach failure can obscure the scanner status. The example flags are proposed and have not been validated. Suggested initial experiment budgets are 30 seconds for execution, 2 MiB stdout, 256 KiB stderr and 15 seconds for an independent cleanup attempt. Apply a bound to create and inspect too. Run network instrumentation and an independent none-network connectivity control on the same validated profile before claiming G6. For sentinel tests, place invalid Docker and proxy settings in the inherited environment, and check that the sanitized wrapper and inspected container exclude them without contacting their destinations.

On every path, the supervisor must reconcile ownership by reserved name/label and the ID when available. Run `container rm -f "$id"` only for an established owned container and verify its absence on the same endpoint. Track unresolved create separately and allow for late appearance within the cleanup budget. An unresolved request or ambiguous absence means cleanup remains unverified. Record the reference for follow-up. Use controlled fake-daemon scheduling for otherwise unsafe create races, remove failures and transient inspect failures. Never use an unrelated container as a negative control for real removal.

## Record each run

Record the experiment ID, expected result, input SHA, and exact expected tuples. Include the exact create, start, inspect and cleanup arguments and the sanitized environment. Record the image, platform, DB SHA and acquisition metadata. Capture elapsed time, exit statuses, stdout and stderr, including empty streams. Record extraction, checking, findings and failure diagnostics per target, along with the cleanup outcome. Keep small, sanitized representative outputs verbatim. Keep complete bounded captures outside Git for larger output and record their SHA and regeneration steps.

For manifest failure controls replace the input with a deliberately malformed file or an empty inventory. For partial capture, exercise a Go control plus a separately missing compatible ecosystem archive, and verify which side/target produced a complete positive before deriving coverage. To simulate adapter failures use a separately marked synthetic or truncated copy. A scanner result with an unseen tuple never proves that a dependency was absent from Git's declaration scope.

### Simulated JSON decoding control

This fixture is synthetic. Its minimal positive intentionally omits some advisory fields and groups. Its empty package row cannot certify a negative. The control exercises JSON syntax only and does not run a vee adapter.

```sh
python3 - <<'PY'
import json
from pathlib import Path

envelope = Path('fixtures/simulated-output.json').read_bytes().rstrip()
retained = json.loads(envelope)
try:
    json.loads(envelope[:-1])
except json.JSONDecodeError:
    pass
else:
    raise AssertionError('truncated envelope unexpectedly parsed')
assert retained['results'][0]['packages'][0]['vulnerabilities'][0]['id'] == 'VEE-FIXTURE-01'
PY
```
