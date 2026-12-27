#!/usr/bin/env bash
set -euo pipefail
export GITHUB_WORKSPACE GITHUB_ACTION_PATH RUNNER_TEMP GITHUB_STEP_SUMMARY BASE HEAD_SHA SHOW_COUNTS
GITHUB_ACTION_PATH="$(git rev-parse --show-toplevel)/.github/actions/vee-pnpm-experimental"
RUNNER_TEMP=$(mktemp -d)
trap 'rm -rf "$RUNNER_TEMP"' EXIT
GITHUB_STEP_SUMMARY="$RUNNER_TEMP/summary"
GITHUB_WORKSPACE="$RUNNER_TEMP/repo"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
git init -q "$GITHUB_WORKSPACE"
cd "$GITHUB_WORKSPACE"
commit_lock() {
  git add pnpm-lock.yaml
  git -c user.name=Test -c user.email=test@example.org commit -qm fixture
  git rev-parse HEAD
}
echo '{}' > package.json
git add package.json
printf 'lockfileVersion: "9.0"\nimporters: {.: {}}\n' > pnpm-lock.yaml
BASE=$(commit_lock)
HEAD_SHA=$BASE
SHOW_COUNTS=false
export GOPROXY=off

# Both successful builds and build failures must keep setup logs private.
go() { echo 'private module' >&2; command go "$@"; }
export -f go
bash "$GITHUB_ACTION_PATH/run.sh" > "$RUNNER_TEMP/log" 2>&1
test ! -s "$RUNNER_TEMP/log"
diff -u <(echo 'Selected pnpm inputs unchanged. Graph coverage complete.') "$GITHUB_STEP_SUMMARY"

# An unchanged root must not hide a new nested pair or expose its name.
mkdir tests
cp package.json pnpm-lock.yaml tests/
git add tests/
HEAD_SHA=$(commit_lock)
: > "$GITHUB_STEP_SUMMARY"
status=0
bash "$GITHUB_ACTION_PATH/run.sh" > "$RUNNER_TEMP/log" 2>&1 || status=$?
test "$status" = 2
test ! -s "$RUNNER_TEMP/log"
test "$(cat "$GITHUB_STEP_SUMMARY")" = "Selected pnpm inputs changed. Graph coverage unavailable."
: > "$GITHUB_STEP_SUMMARY"
bash "$GITHUB_ACTION_PATH/run.sh" --action > "$RUNNER_TEMP/log" 2>&1
test ! -s "$RUNNER_TEMP/log"
test "$(cat "$GITHUB_STEP_SUMMARY")" = "Selected pnpm inputs changed. Graph coverage unavailable."

cat > pnpm-lock.yaml <<'EOF'
lockfileVersion: "9.0"
importers:
  .:
    dependencies:
      left: {specifier: '*', version: 1.0.0}
      right: {specifier: '*', version: 1.0.0}
snapshots:
  left@1.0.0:
    dependencies: {shared: 2.0.0}
  right@1.0.0:
    dependencies: {shared: 2.0.0}
  shared@2.0.0: {}
EOF
BASE=$(commit_lock)
sed "s/2[.]0[.]0/1.0.0-01/g" pnpm-lock.yaml > updated.yaml
mv updated.yaml pnpm-lock.yaml
: > "$GITHUB_STEP_SUMMARY"
HEAD_SHA=$(commit_lock)
SHOW_COUNTS=false
bash "$GITHUB_ACTION_PATH/run.sh" > "$RUNNER_TEMP/log" 2>&1
test ! -s "$RUNNER_TEMP/log"
blind="Selected pnpm inputs changed. Graph coverage complete."
test "$(cat "$GITHUB_STEP_SUMMARY")" = "$blind"
: > "$GITHUB_STEP_SUMMARY"
SHOW_COUNTS=true
bash "$GITHUB_ACTION_PATH/run.sh" > "$RUNNER_TEMP/log" 2>&1
test ! -s "$RUNNER_TEMP/log"
counts="Version changes on matched paths: 0 direct, 1 transitive, transitive downgrades: 0, unknown transitive direction: 1"
test "$(cat "$GITHUB_STEP_SUMMARY")" = "$blind"$'\n\n'"$counts"

SHOW_COUNTS=false
echo '::warning::private-package: [' > pnpm-lock.yaml
HEAD_SHA=$(commit_lock)
: > "$GITHUB_STEP_SUMMARY"
if bash "$GITHUB_ACTION_PATH/run.sh" > "$RUNNER_TEMP/log" 2>&1; then exit 1; fi
test ! -s "$RUNNER_TEMP/log"
test "$(cat "$GITHUB_STEP_SUMMARY")" = "Selected pnpm inputs changed. Graph coverage unavailable."

git rm -q pnpm-lock.yaml
git -c user.name=Test -c user.email=test@example.org commit -qm missing
HEAD_SHA=$(git rev-parse HEAD)
: > "$GITHUB_STEP_SUMMARY"
status=0
bash "$GITHUB_ACTION_PATH/run.sh" > "$RUNNER_TEMP/log" 2>&1 || status=$?
test "$status" = 2
test ! -s "$RUNNER_TEMP/log"
test "$(cat "$GITHUB_STEP_SUMMARY")" = "Selected pnpm inputs changed. Graph coverage unavailable."

go() { echo 'private module' >&2; return 1; }
export -f go
if bash "$GITHUB_ACTION_PATH/run.sh" > "$RUNNER_TEMP/log" 2>&1; then exit 1; fi
test ! -s "$RUNNER_TEMP/log"
if grep -qF 'private' "$GITHUB_STEP_SUMMARY"; then exit 1; fi

# A build error with the same exit code is still a failure.
go() { echo 'private module' >&2; return 2; }
export -f go
: > "$GITHUB_STEP_SUMMARY"
if bash "$GITHUB_ACTION_PATH/run.sh" --action > "$RUNNER_TEMP/log" 2>&1; then exit 1; fi
test ! -s "$RUNNER_TEMP/log"
test ! -s "$GITHUB_STEP_SUMMARY"
