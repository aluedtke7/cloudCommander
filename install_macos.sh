#!/usr/bin/env bash
# Builds the app for this Mac and installs it in /Applications, where it replaces
# an installed version. The build has the version 0.0.0, so it never looks for
# updates. Settings are kept.
set -euo pipefail
cd "$(dirname "$0")"

die() { echo "error: $*" >&2; exit 1; }

app=cloudCommander.app
target=/Applications/$app

[[ $(uname) == Darwin ]] || die "this script only works on macOS"
for tool in go npm wails3; do
  command -v "$tool" >/dev/null || die "$tool is not installed"
done

echo "Building $app"
wails3 package

if pgrep -f "^$target/Contents/MacOS/" >/dev/null; then
  die "cloudCommander is running. Quit it and call this again"
fi

echo "Installing $target"
# Copied next to the target first, so that a failed copy leaves the installed
# version as it is.
staging=$(mktemp -d /Applications/.cloudCommander.XXXXXX)
cleanup() {
  if [[ -e $staging/previous.app && ! -e $target ]]; then
    mv "$staging/previous.app" "$target" || die "the previous version is in $staging"
  fi
  rm -rf "$staging"
}
trap cleanup EXIT
ditto "bin/$app" "$staging/$app"
if [[ -e $target ]]; then
  mv "$target" "$staging/previous.app"
fi
mv "$staging/$app" "$target"

echo "Installed $target"
