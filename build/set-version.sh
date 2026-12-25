#!/usr/bin/env bash
# Writes a version into every file that needs one. The repository always has
# 0.0.0, the release workflow calls this with the version of the tag.
set -euo pipefail

version=${1:?usage: build/set-version.sh 1.2.3}
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "not a version like 1.2.3: $version" >&2
  exit 1
fi

cd "$(dirname "$0")"
printf '%s' "$version" >version.txt
files=(
  config.yml
  darwin/Info.plist
  windows/info.json
  windows/nsis/wails_tools.nsh
  windows/wails.exe.manifest
)
VERSION=$version perl -pi -e 's/(["\x27>])0\.0\.0(["\x27<])/$1$ENV{VERSION}$2/g' "${files[@]}"
for file in "${files[@]}"; do
  grep -qF "$version" "$file" || { echo "no version in $file" >&2; exit 1; }
done
