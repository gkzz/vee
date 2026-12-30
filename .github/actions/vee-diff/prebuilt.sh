#!/usr/bin/env bash
set -euo pipefail
# Sourced by run.sh. Compatibility path for callers with only a trusted vee binary and no Go toolchain.

diff_status=skipped
show_status=skipped
write_outputs() {
  printf 'diff-status=%s\nshow-status=%s\n' "$diff_status" "$show_status" >> "$GITHUB_OUTPUT"
}
trap write_skipped EXIT

if [[ -z $BASE_SHA && -z $HEAD_SHA && ${GITHUB_EVENT_NAME:-} == pull_request ]]; then
  BASE_SHA=${PR_BASE_SHA:-}
  HEAD_SHA=${PR_HEAD_SHA:-}
fi
if [[ -z $BASE_SHA || -z $HEAD_SHA ]]; then
  echo "Supply both commit SHAs or omit both on a pull_request event." >&2
  exit 1
fi
if [[ $VEE_PATH != /* || ! -f $VEE_PATH || ! -x $VEE_PATH ]]; then
  echo "Expected an absolute path to a vee executable file." >&2
  exit 1
fi
for sha in "$BASE_SHA" "$HEAD_SHA"; do
  [[ $sha =~ ^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$ ]] || { echo "Invalid commit SHA." >&2; exit 1; }
done
task_tools=${MISE_TASK_TOOLS-false}
expanded=${MISE_LOCK_EXPANDED-false}
dirs=${MISE_LOCK_DIRS-}
for option in "$task_tools" "$MISE_MIN_VERSION" "$MISE_LOCK" "$expanded"; do
  [[ $option == true || $option == false ]] || { echo "Expected true or false." >&2; exit 1; }
done
if [[ $expanded == true && $MISE_LOCK == true || $expanded == false && -n $dirs ]]; then
  echo "Invalid mise lock selection." >&2
  exit 1
fi
flags=()
config_path=${CONFIG_PATH-}
if [[ -n $config_path ]]; then
  flags+=(--config-path "$config_path")
fi
if [[ $task_tools == true ]]; then flags+=(--mise-task-tools); fi
if [[ $MISE_MIN_VERSION == true ]]; then flags+=(--mise-min-version); fi
if [[ $MISE_LOCK == true ]]; then flags+=(--mise-lock); fi

if [[ $expanded == true ]]; then flags+=(--mise-lock-expanded); fi
while true; do
  if IFS= read -r dir; then
    dir=${dir%$'\r'}
  elif [[ -z $dir ]]; then
    break
  fi
  if [[ -z $dir ]]; then
    echo "Empty mise lock directory." >&2
    exit 1
  fi
  flags+=(--mise-lock-dir "$dir")
done < <(printf '%s' "$dirs")

# Filenames and report values are untrusted. Resume commands on a fresh line.
token=$(cat /proc/sys/kernel/random/uuid)
scratch=$(mktemp -d "$RUNNER_TEMP/vee-diff.XXXXXXXX")
report="$scratch/report.json"
replay="$scratch/replay.txt"
run_writer() {
  local writer=$VEE_GITHUB_SUMMARY
  [[ $writer == /* && -f $writer && -x $writer ]] || return 1
  VEE_REVIEW_REPORT="$report" VEE_REVIEW_LOG="$scratch/context" "$writer" diff "$1" < "$replay"
}

finish() {
  local status=$? context_ready=false
  if [[ -n ${VEE_GITHUB_SUMMARY:-} && -n ${GITHUB_STEP_SUMMARY:-} ]]; then
    if run_writer "$((status != 0))" >/dev/null 2>&1; then
      if [[ -f $scratch/context ]] && cat "$scratch/context" 2>/dev/null; then
        context_ready=true
      fi
    else
      echo 'Summary unavailable.' >&2
    fi
  elif [[ ${JOB_SUMMARY:-} == true && -n ${GITHUB_STEP_SUMMARY:-} ]]; then
    echo 'Summary unavailable.' >&2
  fi
  if [[ $context_ready == false ]]; then
    echo 'Review context unavailable. Check the command flags, replay and diagnostics.'
  fi
  printf '\n::%s::\n' "$token"
  rm -rf -- "$scratch"
  write_outputs
}
trap finish EXIT
: > "$replay"
printf '::stop-commands::%s\n' "$token"

range="$BASE_SHA...$HEAD_SHA"
echo "Git changes for $range"
git diff --stat "$range" --

diff_status=0
"$VEE_PATH" diff "$range" "${flags[@]}" --json > "$report" || diff_status=$?
printf 'vee diff'
if (( ${#flags[@]} )); then printf ' %q' "${flags[@]}"; fi
printf ' --json exited with %s\n' "$diff_status"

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
