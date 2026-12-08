#!/usr/bin/env bash
set -euo pipefail

: "${MISE_VERSION:?MISE_VERSION must be set to the CI pin}"
if [[ ! "$MISE_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  printf 'Expected a three-part MISE_VERSION, got %s\n' "$MISE_VERSION" >&2
  exit 1
fi

case "$(uname -s):$(uname -m)" in
  Linux:x86_64) platform=linux-x64; digest="$MISE_SHA256_LINUX_X64" ;;
  Linux:aarch64) platform=linux-arm64; digest="$MISE_SHA256_LINUX_ARM64" ;;
  Darwin:x86_64) platform=macos-x64; digest="$MISE_SHA256_MACOS_X64" ;;
  Darwin:arm64) platform=macos-arm64; digest="$MISE_SHA256_MACOS_ARM64" ;;
  *) echo "Unsupported mise platform: $(uname -sm)" >&2; exit 1 ;;
esac

bin_dir="$RUNNER_TEMP/vee-mise"
mkdir -p "$bin_dir"
archive="$bin_dir/mise.tar.xz"
curl --fail --silent --show-error --location --retry 3 \
  --output "$archive" \
  "https://github.com/jdx/mise/releases/download/v${MISE_VERSION}/mise-v${MISE_VERSION}-${platform}.tar.xz"
printf '%s  %s\n' "$digest" "$archive" | shasum -a 256 -c -
tar -xOf "$archive" mise/bin/mise > "$bin_dir/mise"
chmod 755 "$bin_dir/mise"
"$bin_dir/mise" --version
