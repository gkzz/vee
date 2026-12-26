#!/usr/bin/env bash
set -euo pipefail
[[ $BASE =~ ^[0-9a-f]{40}$ && $HEAD_SHA =~ ^[0-9a-f]{40}$ ]]
[[ $SHOW_COUNTS == true || $SHOW_COUNTS == false ]]

# Only use the action revision for the analyzer and its frozen dependencies.
source_root=$(cd "$GITHUB_ACTION_PATH/../../.." && pwd -P)
work=$(mktemp -d "$RUNNER_TEMP/vee-pnpm.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/research/pnpm"
cp "$source_root"/{package.json,pnpm-lock.yaml} "$work/"
cp "$source_root"/research/pnpm/{Makefile,diff.mjs,summary.mjs} "$work/research/pnpm/"
cd "$work"
pnpm install --frozen-lockfile --ignore-scripts --prod=false
make -s -C research/pnpm setup
REPO="$GITHUB_WORKSPACE" make -s -C research/pnpm summary >> "$GITHUB_STEP_SUMMARY"
