#!/usr/bin/env bash
set -euo pipefail

# Setup errors can quote module names or paths. Only the Go summary is public.
exec >/dev/null 2>&1
[[ $BASE =~ ^[0-9a-f]{40}$ && $HEAD_SHA =~ ^[0-9a-f]{40}$ ]]
[[ $SHOW_COUNTS == true || $SHOW_COUNTS == false ]]
work=$(mktemp -d "${RUNNER_TEMP:?}/vee-pnpm.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
cd "${GITHUB_ACTION_PATH:?}/../../../research/pnpm/summary"
export GOWORK=off GOTOOLCHAIN=local
go build -mod=readonly -buildvcs=false -o "$work/compare" .
REPO="${GITHUB_WORKSPACE:?}" "$work/compare" "$@" >> "${GITHUB_STEP_SUMMARY:?}"
