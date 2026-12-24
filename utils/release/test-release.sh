#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: bash utils/release/test-release.sh [-h|--help]
       make test-release

Run the offline release preparation and publication tests.
The tests use a temporary Git repository and a fake GitHub CLI.
USAGE
}

reject() {
  local line=${BASH_LINENO[0]}
  : > writes
  if bash "$@" >log 2>&1; then
    echo "Expected refusal at line $line: $1" >&2
    exit 1
  fi
  test ! -s writes
}

create_fake_gh() {
  cat > gh <<'MOCK'
#!/usr/bin/env bash
set -eu
case "$1 $2" in
  'repo view') echo gkzz/vee ;;
  'api repos/gkzz/vee/commits/main') echo "$SHA" ;;
  'api repos/gkzz/vee/commits?sha=main&path=VERSION&per_page=1')
    if [[ -s $RUNNER_TEMP/writes ]]; then echo "${AFTER_TAG_SHA:-$SHA}"
    else echo "${LATEST_VERSION_SHA:-$SHA}"; fi ;;
  'api repos/gkzz/vee/labels/'*) exit "${LABEL_ERROR:-0}" ;;
  'release view') echo "${DRAFT:-false}" ;;
  'api repos/gkzz/vee/pulls?'*) echo "${OPEN_PR:-}" ;;
  'api repos/gkzz/vee/releases?'*) echo "${EXISTING:-}" ;;
  'api repos/gkzz/vee/git/matching-refs/'*) echo "${REF:-}" ;;
  'api repos/gkzz/vee/releases/generate-notes') echo "${NOTES-Notes}" ;;
  'api repos/gkzz/vee/git/ref/tags/v0.0.1') echo "${TARGET:-$SHA}" ;;
  'release create') cat > "$RUNNER_TEMP/notes"; echo "$*" >> "$RUNNER_TEMP/writes"; exit "${PUBLISH_ERROR:-0}" ;;
  'api repos/gkzz/vee/git/refs'|'api repos/gkzz/vee/contents/VERSION'|'pr create') echo "$*" >> "$RUNNER_TEMP/writes" ;;
  *) echo "Unexpected gh command: $*" >&2; exit 2 ;;
esac
MOCK
  chmod +x gh
  [[ $(command -v gh) == "$PWD/gh" ]]
  : > writes
}

test_script_arguments() {
  local script option status
  for script in "$@"; do
    : > writes
    for option in -h --help; do
      bash "$script" "$option" >log
      grep -q "^Usage:" log
    done
    test ! -s writes
    status=0
    bash "$script" invalid >log 2>error || status=$?
    [[ $status == 2 && ! -s log && ! -s writes ]]
    grep -q "^Usage:" error
  done
}

test_release_preparation() (
  local prepare=$1
  local -x SEMVER=patch
  mkdir caller
  cd caller
  git init -q
  git config user.name tester
  git config user.email tester@example.org
  git config gpg.format ssh
  git config user.signingkey "$PWD/key"
  git config gpg.ssh.allowedSignersFile "$PWD/allowed"
  git init -q --bare ../remote
  git config "url.$RUNNER_TEMP/remote.insteadOf" https://github.com/gkzz/vee.git
  echo 0.0.0 > VERSION
  echo original > README.md
  git add VERSION README.md
  git commit -qm base
  SHA=$(git rev-parse HEAD)
  git push -q ../remote HEAD:main
  echo local > README.md
  echo 9.9.9 > VERSION
  git commit -qm local README.md VERSION
  local head branch version commit
  head=$(git rev-parse HEAD)
  branch=$(git branch --show-current)
  echo staged > VERSION
  git add VERSION
  echo dirty > VERSION
  ln -s ../writes writes

  TMPDIR="$PWD/VERSION" reject "$prepare"
  grep -Fq "Cannot prepare VERSION commit" log
  if grep -Fq "Signing failed" log; then exit 1; fi
  test -z "$(git --git-dir=../remote branch --list 'release/*')"

  # The configured key does not exist yet.
  reject "$prepare"
  grep -Fq "retry make release-pr SEMVER=patch" log
  test -z "$(git --git-dir=../remote branch --list 'release/*')"
  ssh-keygen -q -t ed25519 -N '' -f key
  echo "tester@example.org $(cat key.pub)" > allowed

  SEMVER=invalid reject "$prepare"
  REF=refs/tags/v0.0.1 reject "$prepare"
  NOTES='' reject "$prepare"
  LABEL_ERROR=1 reject "$prepare"
  OPEN_PR=123 reject "$prepare"
  EXISTING=draft reject "$prepare"
  EXISTING=published reject "$prepare"

  git replace "$SHA" "$head"
  # Fixed timestamps and Ed25519 signing reproduce the same commit on retry.
  export GIT_AUTHOR_DATE='2025-01-01T00:00:00Z' GIT_COMMITTER_DATE='2025-01-01T00:00:00Z'
  bash "$prepare"
  commit=$(git --git-dir=../remote rev-parse release/0.0.1)
  [[ $(git --git-dir=../remote show "$commit:README.md") == original ]] ||
    { echo 'Release inherited the replacement README' >&2; exit 1; }
  [[ $(git rev-parse "refs/replace/$SHA") == "$head" ]]
  grep -q 'pr create .*--title v0.0.1' writes
  grep -Fq -- "--label Type: Release --assignee @me" writes
  grep -Fq "<!-- vee-base: $SHA -->" writes

  reject "$prepare"
  grep -Fxq 'Branch already exists: release/0.0.1' log
  grep -Fq '[up to date]' log
  [[ $(git --git-dir=../remote rev-parse release/0.0.1) == "$commit" ]]

  # A different signed commit must not replace the first one.
  GIT_COMMITTER_DATE='2025-01-02T00:00:00Z' reject "$prepare"
  grep -Fxq 'Branch already exists: release/0.0.1' log
  grep -Fq '[rejected] (stale info)' log
  [[ $(git --git-dir=../remote rev-parse release/0.0.1) == "$commit" ]]
  local first=$SHA
  git clone -q -b main ../remote ../upstream
  for version in 01.2.3 1.2.3; do
    echo "$version" > ../upstream/VERSION
    git -C ../upstream -c user.name=tester -c user.email=tester@example.org commit -qm fixture VERSION
    git -C ../upstream push -q origin main
    SHA=$(git -C ../upstream rev-parse HEAD)
    if [[ $version == 01.2.3 ]]; then reject "$prepare"; fi
  done
  DRAFT=true reject "$prepare"
  git --git-dir=../remote update-ref refs/heads/release/1.3.0 "$SHA"
  SEMVER=minor reject "$prepare"
  grep -Fxq 'Branch already exists: release/1.3.0' log
  [[ $(git --git-dir=../remote rev-parse release/1.3.0) == "$SHA" ]]
  git --git-dir=../remote update-ref -d refs/heads/release/1.3.0

  local hook=../remote/hooks/pre-receive
  printf '%s\n' '#!/bin/sh' 'echo "blocked by policy" >&2' 'exit 1' > "$hook"
  chmod +x "$hook"
  SEMVER=minor reject "$prepare"
  grep -Fq 'blocked by policy' log
  grep -Fq '[remote rejected]' log
  if grep -Fq 'Branch already exists' log; then exit 1; fi
  test -z "$(git --git-dir=../remote branch --list release/1.3.0)"
  rm "$hook"

  SEMVER=minor bash "$prepare"
  grep -q "pr create .*--title v1.3.0" writes
  SEMVER=major bash "$prepare"
  grep -q "pr create .*--title v2.0.0" writes
  for version in 1.3.0 2.0.0 0.0.1; do
    if [[ $version == 0.0.1 ]]; then SHA=$first; fi
    commit=$(git --git-dir=../remote rev-parse "release/$version")
    git --git-dir=../remote -c gpg.ssh.allowedSignersFile="$PWD/allowed" verify-commit "$commit"
    [[ $(git --git-dir=../remote rev-parse "$commit^") == "$SHA" ]]
    [[ $(git --git-dir=../remote diff --name-only "$SHA" "$commit") == VERSION ]]
    [[ $(git --git-dir=../remote show "$commit:VERSION") == "$version" ]]
  done
  [[ $(git rev-parse HEAD) == "$head" && $(git branch --show-current) == "$branch" ]]
  [[ $(git show :VERSION) == staged && $(cat VERSION) == dirty ]]
  [[ $(git show :README.md) == local && $(cat README.md) == local ]]
)

create_publish_fixture() {
  local publish_source=$1
  local base f

  unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GITHUB_REPOSITORY=gkzz/vee
  git init -q
  git config user.name tester
  git config user.email tester@example.org
  echo 0.0.0 > VERSION
  mkdir -p utils/release
  cp "$publish_source" utils/release/publish-release.sh
  git add VERSION utils/release/publish-release.sh
  git commit -qm base
  base=$(git rev-parse HEAD)
  echo 0.0.1 > VERSION
  git commit -qm bump VERSION
  SHA=$(git rev-parse HEAD)
  git show HEAD^1:utils/release/publish-release.sh > trusted.sh
  jq -n --arg sha "$SHA" --arg base "$base" \
    '{pull_request:{number:42,merged:true,merge_commit_sha:$sha,base:{ref:"main"},
    head:{repo:{full_name:"gkzz/vee"},ref:"release/0.0.1"},title:"v0.0.1",body:"<!-- vee-base: \($base) -->\r\nNotes",
    labels:[{name:"Type: Release"}]}}' > event
  mkdir dist
  (cd dist; for f in vee_"$SHA"_{linux,darwin}_{amd64,arm64}.tar.gz vee_"$SHA"_windows_{amd64,arm64}.zip; do
    echo archive > "$f"; sha256sum "$f" >> checksums.txt
  done)
}

test_merge_event() {
  local publish=$1 base=$2 change
  reject "$publish" unknown
  bash "$publish" check
  test ! -s writes
  LATEST_VERSION_SHA="$base" reject "$publish" publish
  for change in '.merged=false' '.merge_commit_sha="wrong"' '.base.ref="other"' \
    '.head.repo.full_name="fork/vee"' '.head.ref="feature/test"' '.labels=[]' \
    '.head.ref="release/0.0.2"' '.title="v0.0.2"' '.body="Notes"' \
    '.body |= sub("[0-9a-f]{40}"; "0000000000000000000000000000000000000000")' '.body |= split("\n")[0]'; do
    jq ".pull_request |= ($change)" event > invalid
    GITHUB_EVENT_PATH="$PWD/invalid" reject "$publish" check
  done
}

test_version_steps() {
  local publish=$1 base version
  echo 1.2.3 > VERSION
  git commit -qm baseline VERSION
  base=$(git rev-parse HEAD)
  for version in 1.2.4 1.3.0 2.0.0 1.2.2 1.2.5 1.3.1 2.1.0 01.2.4 1.2.x; do
    echo "$version" > VERSION
    git commit -qm candidate VERSION
    jq --arg sha "$(git rev-parse HEAD)" --arg v "$version" --arg base "$base" '
      .pull_request |= (.merge_commit_sha=$sha | .title=("v"+$v) | .head.ref=("release/"+$v)
        | .body=("<!-- vee-base: "+$base+" -->\nNotes"))' event > candidate
    case $version in
      1.2.4|1.3.0|2.0.0) GITHUB_EVENT_PATH="$PWD/candidate" bash "$publish" check ;;
      *) GITHUB_EVENT_PATH="$PWD/candidate" reject "$publish" check ;;
    esac
    git switch -q --detach "$base"
  done
}

test_publish_archives() {
  local publish=$1
  touch dist/extra
  reject "$publish" publish
  mv dist/extra utils/release/publish-release.sh
  mv dist/checksums.txt manifest
  reject "$publish" publish
  mv manifest dist/checksums.txt
  jq '.pull_request.labels += [{"name":"release: exclude"}]' event > excluded
  GITHUB_EVENT_PATH="$PWD/excluded" reject "$publish" publish
  REF=refs/tags/v0.0.1 TARGET=other reject "$publish" publish
  EXISTING=draft reject "$publish" publish
  EXISTING=published reject "$publish" publish
  mv dist/vee_"$SHA"_linux_amd64.tar.gz missing
  reject "$publish" publish
  mv missing dist/vee_"$SHA"_linux_amd64.tar.gz
}

test_publish_mixed_archive() {
  local publish=$1
  echo changed >> dist/vee_"$SHA"_linux_amd64.tar.gz
  reject "$publish" publish
  git add utils/release/publish-release.sh
  git commit --amend -qm mixed
  git show HEAD^1:utils/release/publish-release.sh > trusted.sh
  jq --arg sha "$(git rev-parse HEAD)" '.pull_request.merge_commit_sha=$sha' event > mixed
  GITHUB_EVENT_PATH="$PWD/mixed" reject "$publish" check
}

test_publish_retry() {
  local publish=$1 base=$2
  if AFTER_TAG_SHA="$base" bash "$publish" publish 2>log; then exit 1; fi
  grep -q "supersedes $SHA" log
  [[ $(wc -l < writes) == 1 ]]
  grep -q "ref=refs/tags/v0.0.1" writes
  : > writes
  if PUBLISH_ERROR=1 bash "$publish" publish; then exit 1; fi
  grep -q 'ref=refs/tags/v0.0.1' writes
  grep -q 'release create v0.0.1' writes
  : > writes
  REF=refs/tags/v0.0.1 TARGET="$SHA" bash "$publish" publish
  [[ $(wc -l < writes) == 1 ]]
  grep -q 'release create v0.0.1 .*--verify-tag' writes
  [[ $(cat notes) == Notes ]]
}

main() (
  if [[ $# == 1 && ( $1 == -h || $1 == --help ) ]]; then usage; return 0; fi
  [[ $# == 0 ]] || { usage >&2; return 2; }

  local scripts=$PWD/utils/release base
  local -x RUNNER_TEMP SHA
  RUNNER_TEMP=$(mktemp -d)
  trap 'rm -rf -- "$RUNNER_TEMP"' EXIT
  cd "$RUNNER_TEMP"
  export PATH="$PWD:$PATH" GITHUB_EVENT_PATH="$PWD/event"
  create_fake_gh
  test_script_arguments "$scripts"/{release-pr,publish-release,smoke-test-archives,test-release}.sh
  unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_ALLOW_PROTOCOL=file
  test_release_preparation "$scripts/release-pr.sh"
  create_publish_fixture "$scripts/publish-release.sh"
  local publish=$PWD/trusted.sh
  base=$(git rev-parse HEAD^1)
  test_merge_event "$publish" "$base"
  test_publish_retry "$publish" "$base"
  test_publish_archives "$publish"
  test_publish_mixed_archive "$publish"
  test_version_steps "$publish"
)

main "$@"
