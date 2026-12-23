#!/usr/bin/env bash
set -euo pipefail

if [[ $VEE_PATH != /* || ! -f $VEE_PATH || ! -x $VEE_PATH ]]; then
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
report=$(mktemp "$RUNNER_TEMP/vee-report.XXXXXXXX")
diff_status=skipped
show_status=skipped
finish() {
  printf '\n::%s::\n' "$token"
  rm -f -- "$report"
  printf 'diff-status=%s\nshow-status=%s\n' "$diff_status" "$show_status" >> "$GITHUB_OUTPUT"
}
trap finish EXIT
printf '::stop-commands::%s\n' "$token"

range="$BASE_SHA...$HEAD_SHA"
echo "Git changes for $range"
git diff --stat "$range" --
diff_status=0
"$VEE_PATH" diff "$range" "${flags[@]}" --json > "$report" || diff_status=$?
echo "vee diff ${flags[*]} --json exited with $diff_status"

# An incomplete comparison can still contain confirmed changes.
if [[ ! -s $report ]]; then
  echo "No JSON report to display." >&2
  exit 1
fi
show_status=0
"$VEE_PATH" show "$report" || show_status=$?
printf '\nvee show exited with %s\n' "$show_status"
exit "$((diff_status || show_status))"
