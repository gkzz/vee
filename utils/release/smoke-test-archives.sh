#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: bash utils/release/smoke-test-archives.sh [-h|--help]
  Build six archives from HEAD and smoke-test the Linux amd64 binary.
  Set VEE_RELEASE_DIR to a new directory path to export archives and checksums.
  Example: make smoke-test-archives
USAGE
}

check_target() {
  local binary=$1 expected=$2 actual
  if ! actual=$(go version -m -json "$binary" | jq -er '
    .Settings | from_entries | [(.GOOS // "missing"), (.GOARCH // "missing")] | join("/")
  '); then
    echo "Cannot read Go build information from $binary (expected $expected)" >&2
    return 1
  fi
  if [[ $actual != "$expected" ]]; then
    echo "Wrong target for $binary: expected $expected, got $actual" >&2
    return 1
  fi
  echo "Verified $binary: $actual"
}

smoke_test() {
  local work=$1
  (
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
}

verify_archives() {
  local work=$1 archive target dest bin
  (
    cd "$work/archives"
    shopt -s dotglob nullglob
    for archive in *; do
      if [[ -z ${targets[$archive]:-} ]]; then
        echo "Unexpected archive: $archive" >&2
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
        unzip -q "$archive" vee.exe LICENSE -d "$dest"
        bin=vee.exe
      else
        tar -tzf "$archive"
        tar -xzf "$archive" -C "$dest" vee LICENSE
        bin=vee
      fi
      cmp "$work/source/LICENSE" "$dest/LICENSE"
      check_target "$dest/$bin" "${target%_*}/${target#*_}"
    done
  )
}

build_archives() {
  local commit=$1 work=$2 target archive bin
  local source=$work/source
  local -a archives=()
  local -A targets=()

  mkdir "$work/archives" "$source"
  git archive --format=tar "$commit" | tar -xf - -C "$source"
  cp "$source/README.md" "$source/LICENSE" "$work/"
  chmod 0644 "$work/README.md" "$work/LICENSE"
  touch -d "@$SOURCE_DATE_EPOCH" "$work/README.md" "$work/LICENSE"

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
    GOOS="${target%_*}" GOARCH="${target#*_}" go build -C "$source" \
      -buildvcs=false -mod=readonly -trimpath -o "$work/$bin" ./cmd/vee
    chmod 0755 "$work/$bin"
    if [[ $archive == *.zip ]]; then
      touch -d "@$SOURCE_DATE_EPOCH" "$work/$bin"
      (cd "$work" && zip -Xq "archives/$archive" "$bin" README.md LICENSE)
    else
      tar --format=ustar --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner \
        -cf - -C "$work" "$bin" README.md LICENSE | gzip -n > "$work/archives/$archive"
    fi
  done

  verify_archives "$work"
}

main() (
  if [[ $# == 1 && ($1 == -h || $1 == --help) ]]; then
    usage
    return 0
  fi
  if [[ $# != 0 ]]; then
    usage >&2
    return 2
  fi

  local commit SOURCE_DATE_EPOCH work_dir
  commit=$(git rev-parse --verify HEAD)
  SOURCE_DATE_EPOCH=$(git show -s --format=%ct "$commit")
  export SOURCE_DATE_EPOCH TZ=UTC
  printf 'Revision: %s\nRunner: %s\n' "$commit" "$(uname -sm)"
  go version
  export CGO_ENABLED=0 GOPROXY=off GOTOOLCHAIN=local GOWORK=off
  work_dir=$(mktemp -d)
  trap 'rm -rf -- "$work_dir"' EXIT

  build_archives "$commit" "$work_dir"
  smoke_test "$work_dir"

  # Export only the archives that passed the checks, without rebuilding them.
  if [[ -n ${VEE_RELEASE_DIR:-} ]]; then
    mkdir -- "$VEE_RELEASE_DIR"
    cp "$work_dir/archives/"* "$work_dir/checksums.txt" "$VEE_RELEASE_DIR/"
  fi
)

main "$@"
