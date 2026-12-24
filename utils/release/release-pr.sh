#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: bash utils/release/release-pr.sh [-h|--help]
  Set SEMVER to patch, minor or major. Requires authenticated gh access.
  Creates a release branch and opens a PR against gkzz/vee main.
  Example: make release-pr SEMVER=patch
USAGE
}

fail() { echo "$*" >&2; exit 1; }

next_version() {
  local version=$1 major minor patch new
  [[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || fail 'Invalid VERSION'
  IFS=. read -r major minor patch <<< "$version"
  case $SEMVER in
    patch) new=$major.$minor.$((patch+1)) ;;
    minor) new=$major.$((minor+1)).0 ;;
    major) new=$((major+1)).0.0 ;;
  esac
  printf '%s\n' "$new"
}

check_availability() {
  local api=$1 tag=$2 open ref existing
  gh api "$api/labels/Type%3A%20Release" --silent
  open=$(gh api "$api/pulls?state=open&per_page=100" --paginate --jq \
    '.[] | select(.head.repo.full_name == "gkzz/vee" and (.head.ref | startswith("release/"))) | .number')
  [[ -z $open ]] || fail "Review the open release PR first: $open"
  ref=$(gh api "$api/git/matching-refs/tags/$tag" --jq ".[] | select(.ref == \"refs/tags/$tag\") | .ref")
  [[ -z $ref ]] || fail "Tag already exists: $tag"
  # A draft can reserve the version before its Git tag exists.
  existing=$(gh api "$api/releases?per_page=100" --paginate --jq ".[] | select(.tag_name == \"$tag\") | .html_url")
  [[ -z $existing ]] || fail "Inspect existing release or draft: $existing"
}

generate_notes() {
  local repo=$1 version=$2 tag=$3 sha=$4 previous draft notes
  previous=archive/review-engine-v1
  if [[ $version != 0.0.0 ]]; then
    previous=v$version
    draft=$(gh release view "$previous" --repo "$repo" --json isDraft --jq .isDraft) || return 1
    [[ $draft == false ]] || fail "Finish publishing $previous first"
  fi
  notes=$(gh api "repos/$repo/releases/generate-notes" -f tag_name="$tag" -f target_commitish="$sha" \
    -f previous_tag_name="$previous" --jq .body) || return 1
  [[ $notes =~ [^[:space:]] ]] || fail 'Empty release notes'
  printf '<!-- vee-base: %s -->\n%s\n' "$sha" "$notes"
}

main() {
  if [[ $# == 1 && ( $1 == -h || $1 == --help ) ]]; then usage; return 0; fi
  [[ $# == 0 ]] || { usage >&2; return 2; }
  case ${SEMVER:-} in
    patch|minor|major) ;;
    *) usage >&2; return 2 ;;
  esac

  local repo=gkzz/vee sha blob blob_sha version new tag branch notes content
  local api=repos/$repo
  [[ $(gh repo view --json nameWithOwner --jq .nameWithOwner) == "$repo" ]] || fail "Expected $repo"
  sha=$(gh api "$api/commits/main" --jq .sha)
  blob=$(gh api "$api/contents/VERSION?ref=$sha")
  blob_sha=$(jq -er .sha <<< "$blob")
  version=$(jq -er '.content | gsub("\\s"; "") | @base64d' <<< "$blob")
  new=$(next_version "$version")
  tag=v$new
  branch=release/$new
  check_availability "$api" "$tag"
  notes=$(generate_notes "$repo" "$version" "$tag" "$sha")

  # Create only. Never reuse a branch left by an interrupted run.
  content=$(printf '%s\n' "$new" | base64)
  gh api "$api/git/refs" --silent -f ref="refs/heads/$branch" -f sha="$sha"
  gh api "$api/contents/VERSION" --silent -X PUT -f branch="$branch" -f sha="$blob_sha" \
    -f message="chore(release): $tag" -f content="$content"
  gh pr create --repo "$repo" --base main --head "$branch" --title "$tag" --body "$notes" \
    --label 'Type: Release' --assignee @me
}

main "$@"
