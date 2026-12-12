#!/usr/bin/env bash
set -eu

if (( $# < 4 )); then
    printf 'Usage: bash %s GRYPE DB_CACHE OUTPUT_DIR PURL [GRYPE_SCAN_FLAG...]\n' "$0" >&2
    exit 2
fi

scanner=$(realpath -- "$1")
database=$(realpath -- "$2")
output=$3
purl=$4
shift 4
mkdir -- "$output"

# The output files have separate 2 MiB limits. A limit or timeout exit is a failed scan.
ulimit -f 2048
status=0
/usr/bin/time -f 'wall_seconds=%e' -o "$output/resources.txt" \
    /usr/bin/timeout --kill-after=2s 30s \
    /usr/bin/unshare -Urn -- /usr/bin/bwrap \
    --unshare-pid --die-with-parent --clearenv \
    --ro-bind "$scanner" /scanner --ro-bind "$database" /db \
    --proc /proc --dev /dev --dir /empty --remount-ro / --chdir /empty \
    --setenv HOME /empty --setenv XDG_CONFIG_HOME /empty \
    --setenv GRYPE_DB_CACHE_DIR /db --setenv GRYPE_DB_AUTO_UPDATE false \
    --setenv GRYPE_CHECK_FOR_APP_UPDATE false \
    --setenv GRYPE_DB_VALIDATE_BY_HASH_ON_START true --setenv GRYPE_DB_VALIDATE_AGE false \
    --setenv GRYPE_MATCH_GOLANG_USING_CPES false \
    --setenv GRYPE_MATCH_GOLANG_ALWAYS_USE_CPE_FOR_STDLIB false \
    -- /scanner -o json "$@" -- "$purl" \
    >"$output/stdout.json" 2>"$output/stderr.txt" || status=$?
printf '%s\n' "$status" >"$output/status.txt"
exit "$status"
