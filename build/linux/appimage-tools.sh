#!/usr/bin/env bash
# Downloads the tools that build the AppImage, in fixed versions, into the given
# folder. Wails would take the latest linuxdeploy without looking at it, and
# linuxdeploy the latest runtime, which becomes a part of the AppImage. The
# release workflow signs the result, so nobody else may decide what is in it.
#
# For a new version, change the tags and the checksums. GitHub shows them next to
# the files of a release.
set -euo pipefail

dir=${1:?usage: build/linux/appimage-tools.sh FOLDER}
arch=${2:-$(uname -m)}
linuxdeploy=1-alpha-20251107-1
runtime=20251108

case $arch in
  x86_64)
    linuxdeploy_sum=c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d
    runtime_sum=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d
    ;;
  aarch64)
    linuxdeploy_sum=620095110d693282b8ebeb244a95b5e911cf8f65f76c88b4b47d16ae6346fcff
    runtime_sum=00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444
    ;;
  *)
    echo "no AppImage tools for $arch" >&2
    exit 1
    ;;
esac

has_sum() { [[ -f $1 && $(sha256sum "$1" | cut -d' ' -f1) == "$2" ]]; }

# fetch URL FILE CHECKSUM: the file only appears under its name if it is right.
fetch() {
  if has_sum "$2" "$3"; then
    return
  fi
  rm -f "$2"
  curl --fail --silent --show-error --location --proto '=https' --output "$2.new" "$1"
  if ! has_sum "$2.new" "$3"; then
    rm -f "$2.new"
    echo "wrong checksum: $1" >&2
    exit 1
  fi
  mv "$2.new" "$2"
}

mkdir -p "$dir"
# Wails looks for this name and does not download anything if it is there.
fetch "https://github.com/linuxdeploy/linuxdeploy/releases/download/$linuxdeploy/linuxdeploy-$arch.AppImage" \
  "$dir/linuxdeploy-$arch.AppImage" "$linuxdeploy_sum"
fetch "https://github.com/AppImage/type2-runtime/releases/download/$runtime/runtime-$arch" \
  "$dir/runtime" "$runtime_sum"
