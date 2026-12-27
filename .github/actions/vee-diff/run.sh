#!/usr/bin/env bash
set -euo pipefail

# The repository workflow builds both executables from its trusted base.
if [[ -n ${VEE_ACTION_RUNNER:-} ]]; then
  [[ $VEE_ACTION_RUNNER == /* && -f $VEE_ACTION_RUNNER && -x $VEE_ACTION_RUNNER ]] || exit 1
  exec "$VEE_ACTION_RUNNER"
fi
if [[ -n $VEE_PATH ]]; then
  exec bash "$(dirname "${BASH_SOURCE[0]}")/prebuilt.sh"
fi

# Bootstrap from the action checkout without changing the repository under review.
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
  printf 'diff-status=skipped\nshow-status=skipped\n' >> "$GITHUB_OUTPUT"
}
trap 'bootstrap_failed; rm -rf -- "$scratch"' EXIT
build_runner > "$scratch/build.log" 2>&1
trap 'rm -rf -- "$scratch"' EXIT
"$scratch/runner"
