#!/usr/bin/env bash
set -euo pipefail

commit=$(git rev-parse --verify HEAD)
printf 'Revision: %s\nRunner: %s\n' "$commit" "$(uname -sm)"
go version
export CGO_ENABLED=0 GOPROXY=off GOTOOLCHAIN=local GOWORK=off
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

smoke_test() (
  cd "$work"
  mkdir smoke
  tar -xzf "vee_${commit}_linux_amd64.tar.gz" -C smoke
  # Keep the fixture independent of the caller's index, signing and hooks.
  unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
  git init -q fixture
  cd fixture
  printf 'module example.org/app\n\ngo 1.26\n\nrequire example.org/lib v1.0.0\n' > go.mod
  git add go.mod
  git -c user.name=vee -c user.email=vee@example.org commit -qm baseline
  sed -i 's/v1.0.0/v1.1.0/' go.mod
  git add go.mod
  ../smoke/vee diff --staged --json > ../report.json
  jq -es '
    length == 1 and (.[0] |
      .schemaVersion == 1 and .complete == true and .diagnostics == [] and
      (.changes | length) == 1 and
      (.changes[0] | .manager == "gomod" and .packageFile == "go.mod" and
       .depName == "example.org/lib" and .changeType == "modified" and
       .versionChange == "upgrade" and .before.value == "v1.0.0" and .after.value == "v1.1.0"))
  ' ../report.json
)

cp README.md "$work/"
for os in linux darwin windows; do
  for arch in amd64 arm64; do
    name="vee_${commit}_${os}_${arch}"
    echo "Building $name"
    bin=vee
    if [[ $os == windows ]]; then bin=vee.exe; fi
    GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -o "$work/$bin" ./cmd/vee
    if [[ $os == windows ]]; then
      (cd "$work" && zip -q "$name.zip" "$bin" README.md && unzip -tq "$name.zip")
    else
      tar -C "$work" -czf "$work/$name.tar.gz" "$bin" README.md
      tar -tzf "$work/$name.tar.gz"
    fi
  done
done
(cd "$work" && sha256sum ./*.tar.gz ./*.zip > checksums.txt && sha256sum --check checksums.txt)
smoke_test
