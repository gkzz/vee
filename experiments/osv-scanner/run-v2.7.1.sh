#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 || $1 != /* ]]; then
    echo "Usage: bash run-v2.7.1.sh /absolute/path/to/prepared-scratch" >&2
    exit 2
fi
scratch=$1
scanner="$scratch/osv-scanner_linux_amd64"
cd "$(dirname "$0")"

sha256sum --check <<EOF
fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8  $scanner
0eb4fdaa70505f5175d5ad945a04bf4e5fe827fb249e33ecf12acf15d477f924  $scratch/official/osv-scalibr/Go/all.zip
EOF

python3 -B prepare.py "$scratch/inputs"
python3 -B fixtures/create_db.py "$scratch/valid"
python3 -B fixtures/create_db.py "$scratch/bad-member" --corrupt-member
mkdir "$scratch/missing" "$scratch/results"
mkdir -p "$scratch/bad-zip/osv-scalibr/Go"
printf 'invalid ZIP\n' > "$scratch/bad-zip/osv-scalibr/Go/all.zip"

probe() {
    local db=$1 input=$2 run=$3
    shift 3
    local expected="$scratch/inputs/$(dirname "$input")/expected.json"
    if [[ -f $expected ]]; then
        set -- --expected "$expected" "$@"
    fi
    python3 -B probe.py "$scanner" "$scratch/$db" "$scratch/inputs/$input" "$scratch/results/$run" "$@"
}

probe official before/targets.json before
probe official after/targets.json after
probe official fixed/targets.json fixed
probe official before/go.mod before-gomod --format gomod
probe official before/inventory.cdx.json before-cdx --format cyclonedx
probe official both/targets.json both
probe valid synthetic/targets.json synthetic
probe valid pseudo/targets.json pseudo-ok
probe bad-member pseudo/targets.json pseudo-bad-member
probe missing pseudo/targets.json missing-db
probe bad-zip pseudo/targets.json bad-zip
probe valid empty.json empty
probe valid malformed.json malformed
probe valid unscannable/targets.json unscannable
probe valid unscannable/inventory.cdx.json unscannable-cdx --format cyclonedx
probe official before/targets.json stdout-limit --stdout-limit 64
probe official before/targets.json stderr-limit --stderr-limit 64
probe official before/targets.json timeout --timeout 0.02

python3 -B check_results.py "$scratch/results"
