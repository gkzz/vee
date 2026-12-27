#!/usr/bin/env bash
set -euo pipefail

write_skipped() {
  if [[ ${JOB_SUMMARY:-} == true && -n ${GITHUB_STEP_SUMMARY:-} ]]; then
    printf '\n### Dependency review · vee-diff\n\nComparison skipped. Check the vee-diff setup log.\n' \
      2>/dev/null >> "$GITHUB_STEP_SUMMARY" || echo 'Summary unavailable.' >&2
  fi
  printf 'diff-status=skipped\nshow-status=skipped\n' >> "$GITHUB_OUTPUT"
}

run_runner() {
  local runner=$1 status=0
  if [[ $runner != /* || ! -f $runner || ! -s $runner || ! -x $runner ]]; then
    write_skipped
    return 1
  fi
  # The internal runner only returns 0 or 1. Bash reserves 126/127 for launch failures here.
  "$runner" || status=$?
  if [[ $status == 126 || $status == 127 ]]; then
    write_skipped
  fi
  return "$status"
}

if [[ ${JOB_SUMMARY-false} != true && ${JOB_SUMMARY-false} != false ]]; then
  echo "Expected true or false for job-summary." >&2
  write_skipped
  exit 1
fi

# The repository workflow builds both executables from its trusted base.
if [[ -n ${VEE_ACTION_RUNNER:-} ]]; then
  run_runner "$VEE_ACTION_RUNNER"
  exit 0
fi
if [[ -n $VEE_PATH ]]; then
  # Share write_skipped until the fallback installs its replay trap.
  source "$(dirname "${BASH_SOURCE[0]}")/prebuilt.sh"
  exit 0
fi

# Bootstrap from the action checkout without changing the repository under review.
trap write_skipped EXIT
scratch=$(mktemp -d "${RUNNER_TEMP:?}/vee-diff.XXXXXXXX")
export GOWORK=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly
build_runner() {
  local root="${GITHUB_ACTION_PATH:?}/../../.."
  GOOS=$(go env -C "$root" GOHOSTOS)
  GOARCH=$(go env -C "$root" GOHOSTARCH)
  export GOOS GOARCH
  local package
  package=$(go list -C "$root" -buildvcs=false -f '{{.Module.Path}} {{.ImportPath}} {{.Name}}' ./cmd/vee)
  if [[ $package != 'github.com/gkzz/vee github.com/gkzz/vee/cmd/vee main' ]]; then
    echo "Refusing to build unexpected vee source: $package" >&2
    return 1
  fi
  go build -C "$root" -buildvcs=false -o "$scratch/runner" ./internal/adapter/github/cmd/runner
}

# Build errors may contain workflow commands. Only print them inside a log guard.
bootstrap_failed() {
  local token
  token=$(cat /proc/sys/kernel/random/uuid)
  printf '::stop-commands::%s\n' "$token"
  cat "$scratch/build.log"
  printf '\n::%s::\n' "$token"
  write_skipped
}
trap 'bootstrap_failed; rm -rf -- "$scratch"' EXIT
build_runner > "$scratch/build.log" 2>&1
trap 'rm -rf -- "$scratch"' EXIT
run_runner "$scratch/runner"
