#!/usr/bin/env bash
# Updates the Go modules and the npm packages, then builds and tests. Commits
# nothing. Wails only moves to stable versions of v3, everywhere at once: the Go
# module, the npm package, the CLI, the workflows and the documentation.
#
# Neither Go nor npm moves to a new major version here. The packages that have
# one are listed at the end.
set -euo pipefail
cd "$(dirname "$0")"

die() { echo "error: $*" >&2; exit 1; }

# Prints the stable versions of Wails v3 that exist as Go module, the latest last.
wails_modules() {
  go list -m -versions github.com/wailsapp/wails/v3 | tr ' ' '\n' | sed -nE 's/^v(3\.[0-9]+\.[0-9]+)$/\1/p'
}

# Prints all versions of the npm package of Wails.
wails_runtimes() {
  npm view @wailsio/runtime versions --json --prefix frontend | tr -d '[]", '
}

for tool in go npm node perl golangci-lint; do
  command -v "$tool" >/dev/null || die "$tool is not installed"
done

current=$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)
current=${current#v}
runtimes=$(wails_runtimes)
wails=$(wails_modules | grep -Fx "$runtimes" | tail -1) || die "found no stable version of Wails"
echo "Wails: $current -> $wails"

echo "Updating the Go modules"
modules=()
while read -r module; do
  modules+=("$module@latest")
done < <(go list -m -f '{{if not (or .Main .Indirect)}}{{.Path}}{{end}}' all | grep -v '^github.com/wailsapp/wails/v3$' | grep .)
go get "github.com/wailsapp/wails/v3@v$wails" "${modules[@]}"
go mod tidy

echo "Updating the npm packages"
(
  cd frontend
  packages=()
  while read -r package; do
    packages+=("$package")
  done < <(node -p 'const p = require("./package.json"); Object.keys({ ...p.dependencies, ...p.devDependencies }).filter((n) => n !== "@wailsio/runtime").join("\n")')
  # The minimum age is in .npmrc. Wails has none, as it has to fit the Go module.
  # Without --save: npm never ends if package.json needs a version that is too
  # young, and --save writes the installed one there, whatever its age.
  npm update "${packages[@]}"
  npm install --save-exact --min-release-age=0 "@wailsio/runtime@$wails"
)

# Also if go.mod has that version already, because an earlier call may have failed.
WAILS=$wails perl -pi -e 's/(cmd\/wails3\@v)[\d.]*\d/$1$ENV{WAILS}/' .github/workflows/*.yml README.md
WAILS=$wails perl -pi -e 's/(Wails \*\*v|Check the v)3[\d.]*\d/$1$ENV{WAILS}/' CLAUDE.md
if [[ $(wails3 version 2>/dev/null) != "v$wails" ]]; then
  go install "github.com/wailsapp/wails/v3/cmd/wails3@v$wails"
fi

echo "Building and testing"
wails3 build
wails3 task test

echo
git --no-pager diff --stat
echo
echo "npm packages with a newer version, which is a new major version or less than 7 days old:"
(cd frontend && npm outdated) || true # ends with an error if there are any
if [[ $wails != "$current" ]]; then
  echo
  echo "These places describe Wails $current. Check whether they still apply:"
  git grep -nF "$current" -- '*.go' '*.md' || true
fi
