#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: bash utils/release/publish-release.sh <check|publish|-h|--help>
  Run in GitHub Actions with the PR event and HEAD's first parent.
  check      Validate the merged release PR and notes.
  publish    Repeat all checks, verify RUNNER_TEMP/dist, tag and publish via gh.
  See docs/development/release.md for release requirements and recovery.
USAGE
}

check_version_diff() {
  local base=$1 sha=$2 changed
  changed=$(git diff --no-renames --name-status "$base" "$sha" --)
  [[ $changed == $'M\tVERSION' && -f VERSION && ! -L VERSION ]] || {
    echo 'Release must modify only VERSION' >&2
    exit 1
  }
}

check_candidate() {
  local version=$1 sha=$2 previous major minor patch
  previous=$(git show "$sha^1:VERSION")
  local semver='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
  [[ $previous =~ $semver && $version =~ $semver ]] || { echo 'Invalid VERSION' >&2; exit 1; }
  IFS=. read -r major minor patch <<< "$previous"
  [[ $version == "$major.$minor.$((patch+1))" ||
     $version == "$major.$((minor+1)).0" ||
     $version == "$((major+1)).0.0" ]] || { echo 'Invalid VERSION increment' >&2; exit 1; }

  [[ $GITHUB_REPOSITORY == gkzz/vee ]]
  jq -e --arg sha "$sha" --arg version "$version" --arg repo "$GITHUB_REPOSITORY" '
    .pull_request | .base.ref == "main"
    and .head.repo.full_name == $repo and .head.ref == ("release/" + $version)
    and .merged == true and .merge_commit_sha == $sha
    and .title == ("v" + $version)
    and ([.labels[].name] | (index("Type: Release") != null) and (index("release: exclude") == null))
  ' "$GITHUB_EVENT_PATH" > /dev/null
}

verify_archives() {
  local file
  local -a all
  shopt -s dotglob nullglob
  all=(*)
  [[ ${#all[@]} == 7 ]]
  for file in "$@" checksums.txt; do
    [[ -f $file && ! -L $file && -s $file ]]
  done
  sha256sum "$@" | diff -u checksums.txt -
}

# A rerun can retain the old event even after a rollback and a new PR for the same tag.
check_latest_version() {
  local api=$1 sha=$2 latest
  latest=$(gh api "$api/commits?sha=main&path=VERSION&per_page=1" --jq '.[0].sha')
  [[ $latest == "$sha" ]] || { echo "A newer VERSION change supersedes $sha" >&2; exit 1; }
}

publish_release() {
  local sha=$1 tag=$2 notes=$3 api=repos/$GITHUB_REPOSITORY existing ref target
  local -a files
  cd "$RUNNER_TEMP/dist"
  files=(vee_"${sha}"_{linux,darwin}_{amd64,arm64}.tar.gz vee_"${sha}"_windows_{amd64,arm64}.zip)
  verify_archives "${files[@]}"

  existing=$(gh api "$api/releases?per_page=100" --paginate --jq ".[] | select(.tag_name == \"$tag\") | .html_url")
  [[ -z $existing ]] || { echo "Inspect existing release or draft: $existing" >&2; exit 1; }
  ref=$(gh api "$api/git/matching-refs/tags/$tag" --jq ".[] | select(.ref == \"refs/tags/$tag\") | .ref")
  if [[ -z $ref ]]; then
    check_latest_version "$api" "$sha"
    gh api "$api/git/refs" --silent -f ref="refs/tags/$tag" -f sha="$sha"
  fi
  target=$(gh api "$api/git/ref/tags/$tag" --jq '.object | select(.type == "commit") | .sha')
  [[ $target == "$sha" ]] || { echo "Wrong commit for $tag" >&2; exit 1; }
  check_latest_version "$api" "$sha"
  gh release create "$tag" --repo "$GITHUB_REPOSITORY" --verify-tag --title "$tag" \
    --notes-file - "${files[@]}" checksums.txt <<< "$notes"
}

main() {
  [[ $# == 1 ]] || { usage >&2; return 2; }
  case $1 in
    -h|--help) usage; return 0 ;;
    check|publish) ;;
    *) usage >&2; return 2 ;;
  esac

  local sha base version tag notes
  sha=$(git rev-parse HEAD)
  base=$(git rev-parse --verify HEAD^1)
  check_version_diff "$base" "$sha"
  version=$(cat VERSION)
  tag=v$version
  check_candidate "$version" "$sha"
  notes=$(jq -er --arg marker "<!-- vee-base: $base -->" '
    .pull_request.body | split("\n")
    | select((.[0] | rtrimstr("\r")) == $marker)
    | .[1:] | join("\n") | select(test("\\S"))
  ' "$GITHUB_EVENT_PATH") || { echo "Review release notes against $base" >&2; exit 1; }
  if [[ $1 == publish ]]; then publish_release "$sha" "$tag" "$notes"; fi
}

main "$@"
