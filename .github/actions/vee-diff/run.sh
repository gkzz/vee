#!/usr/bin/env bash
set -euo pipefail

if [[ -z $BASE_SHA && -z $HEAD_SHA && ${GITHUB_EVENT_NAME:-} == pull_request ]]; then
  BASE_SHA=${PR_BASE_SHA:-}
  HEAD_SHA=${PR_HEAD_SHA:-}
fi
if [[ -z $BASE_SHA || -z $HEAD_SHA ]]; then
  echo "Supply both commit SHAs or omit both on a pull_request event." >&2
  exit 1
fi
if [[ -n $VEE_PATH && ( $VEE_PATH != /* || ! -f $VEE_PATH || ! -x $VEE_PATH ) ]]; then
  echo "Expected an absolute path to a vee executable file." >&2
  exit 1
fi
for sha in "$BASE_SHA" "$HEAD_SHA"; do
  [[ $sha =~ ^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$ ]] || { echo "Invalid commit SHA." >&2; exit 1; }
done
for option in "$MISE_MIN_VERSION" "$MISE_LOCK"; do
  [[ $option == true || $option == false ]] || { echo "Expected true or false." >&2; exit 1; }
done
flags=()
if [[ $MISE_MIN_VERSION == true ]]; then flags+=(--mise-min-version); fi
if [[ $MISE_LOCK == true ]]; then flags+=(--mise-lock); fi

# Filenames and report values are untrusted. Resume commands on a fresh line.
token=$(cat /proc/sys/kernel/random/uuid)
scratch=$(mktemp -d "$RUNNER_TEMP/vee-diff.XXXXXXXX")
report="$scratch/report.json"
replay="$scratch/replay.txt"
diff_status=skipped
show_status=skipped
finish() {
  local status=$?
  if [[ -n ${VEE_GITHUB_SUMMARY:-} && -n ${GITHUB_STEP_SUMMARY:-} ]]; then
    "$VEE_GITHUB_SUMMARY" diff "$status" < "$replay" || echo 'Summary unavailable.' >&2
  fi
  printf '\n::%s::\n' "$token"
  rm -rf -- "$scratch"
  printf 'diff-status=%s\nshow-status=%s\n' "$diff_status" "$show_status" >> "$GITHUB_OUTPUT"
}
trap finish EXIT
: > "$replay"
printf '::stop-commands::%s\n' "$token"

range="$BASE_SHA...$HEAD_SHA"
echo "Git changes for $range"
git diff --stat "$range" --
if [[ -z $VEE_PATH ]]; then
  VEE_PATH="$scratch/vee"
  (
    # Build the action checkout, independently of the repository under review.
    cd "${GITHUB_ACTION_PATH:?}/../../.."
    export GOWORK=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly
    GOOS=$(go env GOHOSTOS)
    GOARCH=$(go env GOHOSTARCH)
    export GOOS GOARCH
    if [[ ! -f go.mod || ! -d cmd/vee ]]; then
      echo "Missing go.mod or cmd/vee in the action source." >&2
      exit 1
    fi
    package=$(go list -buildvcs=false -f '{{.Module.Path}} {{.ImportPath}} {{.Name}}' ./cmd/vee)
    if [[ $package != 'github.com/gkzz/vee github.com/gkzz/vee/cmd/vee main' ]]; then
      echo "Refusing to build unexpected vee source: $package" >&2
      exit 1
    fi
    go build -buildvcs=false -o "$VEE_PATH" ./cmd/vee
  )
fi

diff_status=0
"$VEE_PATH" diff "$range" "${flags[@]}" --json > "$report" || diff_status=$?
echo "vee diff ${flags[*]} --json exited with $diff_status"

# An incomplete comparison can still contain confirmed changes.
if [[ ! -s $report ]]; then
  echo "No JSON report to display." >&2
  exit 1
fi
show_status=0
"$VEE_PATH" show "$report" > "$replay" || show_status=$?
cat "$replay"
printf '\nvee show exited with %s\n' "$show_status"
exit "$((diff_status || show_status))"
