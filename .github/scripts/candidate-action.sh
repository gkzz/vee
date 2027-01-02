#!/usr/bin/env bash
# Create an isolated comparison for the candidate CLI and composite Action.
set -euo pipefail
dir=$(mktemp -d "$RUNNER_TEMP/custom-action.XXXXXXXX")
go test -c -o "$dir/cli.test" ./internal/cli
go test -c -o "$dir/runner.test" ./internal/adapter/github/cmd/runner
cd "$dir"
cat >vee <<'CLI'
#!/usr/bin/env bash
exec "$(dirname "$0")/cli.test" -test.run '^TestV6ActionCommand$' -- vee-v6 "$@"
CLI
cat >runner <<'RUNNER'
#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")/project"
dest=$GITHUB_STEP_SUMMARY
export GITHUB_STEP_SUMMARY=$PWD/../preview
status=0
../runner.test -test.run '^TestCandidateRunner$' -- candidate-runner >../log 2>&1 || status=$?
cat ../log
cat ../preview >>"$dest"
exit "$status"
RUNNER
chmod +x runner vee
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
git init -q -b main project
cd project
git config user.name 'Fixture'
git config user.email 'fixture@example.invalid'

references() {
  mkdir -p .github/workflows
  printf 'jobs:\n  lint:\n    steps:\n      - uses: org/check@%s\n' "$1" >.github/workflows/ci.yml
  printf 'FROM node:%s AS build\n' "$2" >Dockerfile
  printf 'lockfile_version=4\n[[tools.node]]\nbackend="core:node"\nversion="%s"\nspecifiers=["22"]\n' "$3" >mise.lock
}

if [[ $CASE == references* ]]; then
  echo '{"managers":{"github-actions":{"step":{"enabled":true}},"dockerfile":{"baseImage":{"enabled":true}}}}' >.veerc.json
  printf '[tools]\nnode = "22"\n' >mise.toml
  references v1 20 22.14.0
else
  manager='{"name":"runtime<check>","filePattern":"^tools$","matchPattern":"PRIVATE_PATTERN=(?P<version>[0-9]+)"}'
  case "$CASE" in
    mixed|overlap) manager+=",${manager/runtime<check>/mirror}" ;;
    independent) manager+=',{"name":"partial","filePattern":"^tools$","matchPattern":"PRIVATE_PATTERN=(?P<version>[0-9]*)"}' ;;
    unsupported) manager=${manager/\"name\"/\"customType\":\"unsupported\",\"name\"} ;;
  esac
  printf '{"customManagers":[%s]}\n' "$manager" >.veerc.json
  echo 'PRIVATE_SOURCE_LINE PRIVATE_PATTERN=1' >tools
  if [[ $CASE == partial ]]; then echo PRIVATE_PATTERN=1 >>tools; fi
  if [[ $CASE == mixed ]]; then echo '{"dependencies":{"example":"1.0.0"}}' >package.json; fi
fi
git add .
git commit -qm before
case "$CASE" in
  references*) references v2 22 22.15.0
    if [[ $CASE == references-incomplete ]]; then
      echo '      - uses: ${{ inputs.PRIVATE_VALUE }}' >>.github/workflows/ci.yml
    fi ;;
  empty) echo changed >>tools ;;
  deleted) git rm -q tools ;;
  total) echo PRIVATE_SOURCE_LINE >tools ;;
  overflow) awk 'BEGIN {for(i=0;i<10001;i++) print "PRIVATE_PATTERN=2"}' >tools ;;
  *) echo 'PRIVATE_SOURCE_LINE PRIVATE_PATTERN=2' >tools
    if [[ $CASE == mixed ]]; then echo '{"dependencies":{"example":"2.0.0"}}' >package.json; fi
    if [[ $CASE == independent ]]; then echo PRIVATE_PATTERN=PRIVATE_VALUE >>tools; fi ;;
esac
git commit -qam after
{
 echo "dir=$dir"
 echo "base=$(git rev-parse HEAD^)"
 echo "head=$(git rev-parse HEAD)"
} >> "$GITHUB_OUTPUT"
