#!/usr/bin/env bash
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
bash sample.sh > "$tmp/first"
jq -es '
  group_by(.profile) as $groups |
  ($groups | map(.[0].profile)) == ["default", "expanded", "lock-expanded", "min-version"] and
  all($groups[]; length == 12 and (map(.head) | unique | length) == 12) and
  ($groups | map(map([.pr, .head])) | unique | length) == 1 and
  all(.[]; if .error then .C == null else (.C | type) == "string" end) and
  (def level: (.C // "Unavailable" | split(" ")[0]);
   ({error:"no report"} | level) == "Unavailable" and
   (reduce .[] as $row ({}; .[$row.profile][$row | level] += 1)) == {
     "default":       {Confirmation:4, Attention:8},
     "min-version":   {Confirmation:1, Summary:3, Attention:8},
     "lock-expanded": {Confirmation:1, Attention:11},
     "expanded":      {Confirmation:1, Attention:11}
   })
' "$tmp/first" >/dev/null
bash sample.sh > "$tmp/second"
cmp "$tmp/first" "$tmp/second"
