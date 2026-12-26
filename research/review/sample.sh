#!/usr/bin/env bash
# Replay the fixed dotfiles sample. Emit one JSON object per PR and profile.
set -euo pipefail
: "${REPO:?set REPO to the local dotfiles checkout}"
export GIT_NO_LAZY_FETCH=1 GIT_ALLOW_PROTOCOL='' GIT_OPTIONAL_LOCKS=0
export GIT_NO_REPLACE_OBJECTS=1 GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
repo=$(cd "$REPO" && pwd -P)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
# The merge on main preserves both build inputs from the original run.
revision=22895d070888fbb0bf48e9abe5a009c9931b0061
git -C ../.. archive "$revision" -- go.mod go.sum cmd internal research/review |
  tar -xf - -C "$scratch"
(
  cd "$scratch"
  export GOWORK=off
  go build -mod=readonly -buildvcs=false -o vee ./cmd/vee
  go build -mod=readonly -buildvcs=false -o review ./research/review
)
cd "$repo"
tip=e06017cecd1bcbd39df41e4499423a7fc5d638b7
git log --first-parent --author='renovate\[bot\]' -12 --reverse --format='%H %s' "$tip" > "$scratch/list"
test "$(wc -l < "$scratch/list")" -eq 12
while read -r head subject; do
  [[ "$subject" =~ \(\#([0-9]+)\)$ ]] || exit 1
  pr=${BASH_REMATCH[1]}
  base=$(git rev-parse "$head^1")
  git diff --no-ext-diff --no-renames --name-only -z "$base" "$head" -- > "$scratch/files"
  for profile in default min-version lock-expanded expanded; do
    flags=()
    scope='Go, npm and mise declarations'
    if [[ "$profile" == min-version ]]; then
      flags=(--mise-min-version)
      scope+=", mise minimum"
    elif [[ "$profile" == lock-expanded ]]; then
      flags=(--mise-lock-expanded)
      scope+=", expanded mise locks"
    elif [[ "$profile" == expanded ]]; then
      flags=(--mise-min-version --mise-lock-expanded)
      scope+=', mise minimum and expanded mise locks'
    fi
    status=0
    "$scratch/vee" diff "$base...$head" "${flags[@]}" --json > "$scratch/report" || status=$?
    if [[ ! -s "$scratch/report" ]]; then
      jq -nc --arg pr "$pr" --arg head "$head" --arg profile "$profile" \
        '{pr:$pr,head:$head,profile:$profile,error:"no report"}'
      continue
    fi
    jq -e --argjson status "$status" 'if .complete then $status == 0 else $status == 1 end' "$scratch/report" >/dev/null
    jq --arg scope "$scope" --rawfile paths "$scratch/files" \
      '{scope:$scope,changedFiles:($paths|split("\u0000")|map(select(length>0))),report:.}' \
      "$scratch/report" > "$scratch/input"
    for view in B C; do
      VIEW=$view "$scratch/review" < "$scratch/input" > "$scratch/$view"
    done
    jq -c --arg pr "$pr" --arg head "$head" --arg profile "$profile" \
      --rawfile B "$scratch/B" --rawfile C "$scratch/C" \
      '{pr:$pr,head:$head,profile:$profile,input:.,B:$B,C:$C}' "$scratch/input"
  done
done < "$scratch/list"
