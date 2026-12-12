# Replay the Grype v0.122.1 experiment

See the [provider profile and gate results](../../docs/research/grype-provider-profile.md). Use a fresh scratch directory on Linux x86-64 with Bash, GNU coreutils and time, SQLite, jq, `/usr/bin/unshare`, and `/usr/bin/bwrap`. Allow unprivileged user, network, mount, and PID namespaces. Reserve at least 12 GiB for the installed DB and the fault fixture. Run preparation in a trusted directory with a clean environment. The two downloads use public endpoints.

From the repository root, verify the archives before using them.

```bash
scratch=$(mktemp -d)
curl -fL https://github.com/anchore/grype/releases/download/v0.122.1/grype_0.122.1_linux_amd64.tar.gz \
  -o "$scratch/grype.tar.gz"
curl -fL https://grype.anchore.io/databases/v6/vulnerability-db_v6.1.10_2026-12-12T00:24:11Z_1797056579.tar.zst \
  -o "$scratch/db.tar.zst"
(
  cd "$scratch" && sha256sum -c <<'SUMS' && tar -xzf grype.tar.gz grype
f1ba7e2917ee1395618de20a98da0aa7c0fb1788927797651047c50502a37538  grype.tar.gz
2d4bbda8d937495a62940a73ccc7a7f960424fa2067ca081289f533424c5fddf  db.tar.zst
SUMS
) || exit 1
mkdir "$scratch/empty" "$scratch/home" "$scratch/fixture"
prepare() (
  cd "$scratch/empty" || exit 1
  /usr/bin/unshare -Urn -- /usr/bin/env -i HOME="$scratch/home" XDG_CONFIG_HOME="$scratch/home" \
    GRYPE_DB_CACHE_DIR="$1" GRYPE_DB_AUTO_UPDATE=false GRYPE_CHECK_FOR_APP_UPDATE=false \
    "$scratch/grype" db import "$2"
)
prepare "$scratch/db" "$scratch/db.tar.zst"
sha256sum "$scratch/grype" "$scratch/db/6/"{import.json,vulnerability.db} > "$scratch/initial.sha256"
cat "$scratch/initial.sha256"
```

Compare the binary and installed DB digests with the [observed digests](../../docs/research/grype-provider-profile.md#pinned-inputs). Grype hydrates the SQLite archive during import. The report records the hydrated bytes used in this experiment. If a replay yields different hydrated bytes, record their digest and use that revision consistently.

Run the positive and negative controls in the same isolated profile. `scan.sh` records the actual exit code, stdout, stderr, and wall time in a new output directory. Wait for each scan to finish. Concurrent hashing and database copies can increase wall time. The script disables Grype's DB age validation so the date-pinned DB remains replayable. It still enables startup hash validation.

```bash
scan() {
  bash experiments/grype/scan.sh "$scratch/grype" "$scratch/$1" "$scratch/$2" "${@:3}"
}
before='pkg:golang/github.com/gogo/protobuf@v1.3.1'
after='pkg:golang/github.com/gogo/protobuf@v1.3.2'
scan db before "$before"
scan db after "$after"
sha256sum -c "$scratch/initial.sha256"
jq '.matches[] | {id: .vulnerability.id, artifact, matchDetails, relatedVulnerabilities}' \
  "$scratch/before/stdout.json"
jq '{source, matches, db: .descriptor.db.status} + (if has("ignoredMatches") then {ignoredMatches} else {} end)' "$scratch/after/stdout.json"
```

## Replay a lookup failure

The SQL fixture changes one affected-package record for the exact positive control in a disposable copy. The archive and official installed DB stay intact. Import the copy through Grype to generate its own integrity metadata, then compare the default and verbose runs. Expect both to exit `0` with empty findings. Only the verbose run should report the record decoding failure. To verify the distinction from an integrity failure, rerun with the original DB and mismatched import metadata.

```bash
cp --reflink=auto "$scratch/db/6/vulnerability.db" "$scratch/fixture/vulnerability.db"
sqlite3 "$scratch/fixture/vulnerability.db" < experiments/grype/unreadable-advisory.sql
prepare "$scratch/fault-db" "$scratch/fixture/vulnerability.db"
sha256sum "$scratch/fault-db/6/"{import.json,vulnerability.db} > "$scratch/fault.sha256"
scan fault-db fault "$before"
scan fault-db fault-debug "$before" -vv
sha256sum -c "$scratch/fault.sha256"
jq '{source, matches, db: .descriptor.db.status} + (if has("ignoredMatches") then {ignoredMatches} else {} end)' "$scratch/fault/stdout.json"
cat "$scratch/fault/status.txt" "$scratch/fault/stderr.txt" "$scratch/fault-debug/stderr.txt"

mkdir -p "$scratch/bad-hash/6" "$scratch/missing"
ln "$scratch/db/6/vulnerability.db" "$scratch/bad-hash/6/vulnerability.db"
jq '.digest = "xxh64:0000000000000000"' "$scratch/db/6/import.json" > "$scratch/bad-hash/6/import.json"
scan bad-hash mismatch "$before"
scan missing missing-db "$before"
```

For a non-SQLite file, populate a new cache directory with a `6/vulnerability.db` text file. For an incompatible schema, create a SQLite file at that path with `db_metadata(build_timestamp datetime, model integer, revision integer, addition integer)` and one row with model `7`, revision `1`, and addition `10`. Both should return a DB load error.

To check the network namespace independently, run the following from a host shell. Expect a different namespace ID, only `lo`, an empty IPv4 route table, and `ENETUNREACH` from `connect_ex`. An outer sandbox can also deny socket creation.

```bash
readlink /proc/self/ns/net
/usr/bin/unshare -Urn -- /usr/bin/python3 - <<'PY'
import errno
import os
import socket

print(os.readlink('/proc/self/ns/net'))
print(open('/proc/net/dev').read())
print(open('/proc/net/route').read())
with socket.socket() as conn:
    conn.settimeout(1)
    result = conn.connect_ex(('192.0.2.1', 443))
    print(errno.errorcode.get(result, result))
    assert result == errno.ENETUNREACH
PY
```
