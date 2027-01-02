#!/usr/bin/env bash
set -euo pipefail

expected=0
show=0
warnings=0
case "$CASE" in
  partial|total) expected=1; show=1; warnings=1
    grep -Fxq 'tools: custom manager "runtime<check>": possible match loss' "$FIXTURE/log" ;;
  independent) expected=1; show=1
    grep -Fxq 'tools: custom manager "partial": empty or unmatched version capture' "$FIXTURE/log" ;;
  overflow) expected=1; show=1
    grep -Fxq 'tools: custom manager "runtime<check>": match limit exceeded' "$FIXTURE/log" ;;
  unsupported) expected=1; show=skipped
    grep -Fq 'customType must be "regex"' "$FIXTURE/log"
    grep -Fq 'No report to display' "$FIXTURE/preview" ;;
  references-incomplete) expected=1; show=1
    grep -Fq '.github/workflows/ci.yml:' "$FIXTURE/log" ;;
  mixed|custom|empty|overlap|deleted|references|references-unavailable) ;;
  *) exit 1 ;;
esac
test "$DIFF_STATUS" = "$expected"
test "$SHOW_STATUS" = "$show"
if [[ $expected == 1 ]]; then
  test "$OUTCOME" = failure
else
  test "$OUTCOME" = success
fi

for file in "$FIXTURE/log" "$FIXTURE/preview"; do
  if grep -Eq 'PRIVATE_|Unverified replay' "$file"; then exit 1; fi
  test "$(grep -Fc 'warning: possible match loss' "$file")" = "$warnings"
  if [[ $expected == 1 ]]; then
    if grep -Eq 'changed requirement|custom manager result|tool update|No dependency changes' "$file"; then exit 1; fi
    if [[ $show == skipped ]]; then
      if grep -Eq 'Enabled checks:|custom manager "' "$file"; then exit 1; fi
      continue
    fi
    grep -Fq 'Comparison incomplete' "$file"
  fi
  if grep -Fq 'context unavailable' "$file"; then exit 1; fi
  case "$CASE" in
    references*)
      grep -Fq 'job "lint" action "org/check"  v1 → v2' "$file"
      grep -Fq 'stage "build" image "node"  node:20 → node:22' "$file"
      if [[ $CASE == references-unavailable ]]; then
        grep -Fq "Mise lock data unavailable." "$file"
        grep -Fq "2 changed requirements" "$file"
        if grep -Fq "tool update" "$file"; then exit 1; fi
        continue
      fi
      grep -Fq '22.14.0 → 22.15.0' "$file"
      if [[ $expected == 0 ]]; then grep -Fq '1 tool update, 2 changed requirements' "$file"; fi
      continue ;;
    empty|overflow)
      grep -Fq 'custom.regex' "$file"
      if grep -Fq '(regex)' "$file"; then exit 1; fi
      if [[ $CASE == empty ]]; then grep -Fq 'No dependency changes.' "$file"; fi
      continue ;;
    mixed|overlap)
      names=('runtime<check>' mirror)
      grep -Fq '2 custom manager results' "$file"
      if [[ $CASE == mixed ]]; then
        test "$(sed 's/^ *//' "$file" | grep -Fxc '↑ dependencies:example  1.0.0 → 2.0.0')" = 1
      fi ;;
    *)
      names=('runtime<check>')
      if [[ $expected == 0 ]]; then grep -Fq '1 custom manager result' "$file"; fi ;;
  esac
  before='"1" × 1'
  after='"2" × 1'
  if [[ $CASE == partial ]]; then before='"1" × 2'; fi
  if [[ $CASE == deleted || $CASE == total ]]; then after=none; fi
  test "$(grep -Fc '(regex)' "$file")" = "${#names[@]}"
  for name in "${names[@]}"; do
    header="custom manager \"$name\" (regex)"
    test "$(grep -Fc "$header" "$file")" = 1
    block=$(grep -F -B1 -A"$((2 + warnings))" "$header" "$file" | sed 's/^ *//')
    want=$(printf 'tools\n%s\nbefore: %s\nafter: %s' "$header" "$before" "$after")
    if [[ $warnings == 1 ]]; then want+=$'\nwarning: possible match loss'; fi
    test "$block" = "$want"
  done
  grep -Eq '^    +custom manager "runtime<check>"' "$FIXTURE/preview"
done
