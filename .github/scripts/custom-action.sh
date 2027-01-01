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
cat >.veerc.json <<'JSON'
{"customManagers":[{"name":"runtime<check>","filePattern":"^tools$","matchPattern":"PRIVATE_PATTERN=(?P<version>[0-9]+)"},{"name":"mirror","filePattern":"^tools$","matchPattern":"PRIVATE_PATTERN=(?P<version>[0-9]+)"}]}
JSON
printf 'PRIVATE_SOURCE_LINE PRIVATE_PATTERN=1\n' >tools
printf '{"dependencies":{"example":"1.0.0"}}\n' >package.json
git add .
git commit -qm before
printf 'PRIVATE_SOURCE_LINE PRIVATE_PATTERN=2\n' >tools
printf '{"dependencies":{"example":"2.0.0"}}\n' >package.json
git commit -qam after
{
 echo "dir=$dir"
 echo "base=$(git rev-parse HEAD^)"
 echo "head=$(git rev-parse HEAD)"
} >> "$GITHUB_OUTPUT"
