#!/usr/bin/env bash
set -euo pipefail
export GITHUB_WORKSPACE GITHUB_ACTION_PATH RUNNER_TEMP GITHUB_STEP_SUMMARY BASE HEAD_SHA SHOW_COUNTS
GITHUB_WORKSPACE=$(git rev-parse --show-toplevel)
GITHUB_ACTION_PATH="$GITHUB_WORKSPACE/.github/actions/vee-pnpm-experimental"
RUNNER_TEMP=$(mktemp -d)
trap 'rm -rf "$RUNNER_TEMP"' EXIT
GITHUB_STEP_SUMMARY="$RUNNER_TEMP/summary"
BASE=$(git rev-parse HEAD)
HEAD_SHA=$BASE
SHOW_COUNTS=false
pnpm() { command pnpm "$@" --offline; }
export -f pnpm
bash "$GITHUB_ACTION_PATH/run.sh"
grep -Fx 'Root pnpm lockfile unchanged.' "$GITHUB_STEP_SUMMARY"
