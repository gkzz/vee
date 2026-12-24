#!/usr/bin/env bash
set -euo pipefail

commit=$(git rev-parse --verify HEAD)
SOURCE_DATE_EPOCH=$(git show -s --format=%ct "$commit")
export SOURCE_DATE_EPOCH TZ=UTC
printf 'Revision: %s\nRunner: %s\n' "$commit" "$(uname -sm)"
go version
export CGO_ENABLED=0 GOPROXY=off GOTOOLCHAIN=local GOWORK=off
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

check_target() {
  local binary=$1 expected=$2 actual
  if ! actual=$(go version -m -json "$binary" | jq -er '
    .Settings | from_entries | [(.GOOS // "missing"), (.GOARCH // "missing")] | join("/")
  '); then
    echo "Cannot read Go build information from $binary (expected $expected)" >&2
    exit 1
  fi
  if [[ $actual != "$expected" ]]; then
    echo "Wrong target for $binary: expected $expected, got $actual" >&2
    exit 1
  fi
  echo "Verified $binary: $actual"
}

smoke_test() (
  cd "$work"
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
  ../linux_amd64/vee diff --staged --json > ../report.json
  jq -es '
    length == 1 and (.[0] |
      .schemaVersion == 1 and .complete == true and .diagnostics == [] and
      (.changes | length) == 1 and
      (.changes[0] | .manager == "gomod" and .packageFile == "go.mod" and
       .depName == "example.org/lib" and .changeType == "modified" and
       .versionChange == "upgrade" and .before.value == "v1.0.0" and .after.value == "v1.1.0"))
  ' ../report.json
)

mkdir "$work/archives" "$work/source"
git archive --format=tar "$commit" | tar -xf - -C "$work/source"
cp "$work/source/README.md" "$work/"
chmod 0644 "$work/README.md"
touch -d "@$SOURCE_DATE_EPOCH" "$work/README.md"
archives=()
declare -A targets
for target in {linux,darwin,windows}_{amd64,arm64}; do
  archive="vee_${commit}_${target}.tar.gz"
  bin=vee
  if [[ $target == windows_* ]]; then
    archive="vee_${commit}_${target}.zip"
    bin=vee.exe
  fi
  archives+=("$archive")
  targets[$archive]=$target
  echo "Building $archive"
  # The Git archive contains no repository metadata for Go's VCS stamping.
  GOOS="${target%_*}" GOARCH="${target#*_}" go build -C "$work/source" \
    -buildvcs=false -mod=readonly -trimpath -o "$work/$bin" ./cmd/vee
  chmod 0755 "$work/$bin"
  if [[ $archive == *.zip ]]; then
    touch -d "@$SOURCE_DATE_EPOCH" "$work/$bin"
    (cd "$work" && zip -Xq "archives/$archive" "$bin" README.md)
  else
    tar --format=ustar --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner \
      -cf - -C "$work" "$bin" README.md | gzip -n > "$work/archives/$archive"
  fi
done

(
  cd "$work/archives"
  shopt -s dotglob nullglob
  for file in *; do
    if [[ -z ${targets[$file]:-} ]]; then
      echo "Unexpected archive: $file" >&2
      exit 1
    fi
  done
  for archive in "${archives[@]}"; do
    [[ -f $archive && ! -L $archive ]] || { echo "Missing regular archive: $archive" >&2; exit 1; }
    [[ -s $archive ]] || { echo "Empty archive: $archive" >&2; exit 1; }
  done
  sha256sum "${archives[@]}" > ../checksums.txt
  sha256sum --check ../checksums.txt

  for archive in "${archives[@]}"; do
    target=${targets[$archive]}
    dest="../$target"
    mkdir "$dest"
    if [[ $archive == *.zip ]]; then
      unzip -tq "$archive"
      unzip -q "$archive" vee.exe -d "$dest"
      bin=vee.exe
    else
      tar -tzf "$archive"
      tar -xzf "$archive" -C "$dest" vee
      bin=vee
    fi
    check_target "$dest/$bin" "${target%_*}/${target#*_}"
  done
)
smoke_test

# Export only the archives that passed the checks, without rebuilding them.
if [[ -n ${VEE_RELEASE_DIR:-} ]]; then
  mkdir -- "$VEE_RELEASE_DIR"
  cp "$work/archives/"* "$work/checksums.txt" "$VEE_RELEASE_DIR/"
fi
