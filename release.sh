#!/usr/bin/env bash
# Creates a release on GitHub: checks the state, runs the CI, pushes the tag,
# waits for the release workflow and publishes its draft. Asks before it pushes
# the tag and before it publishes. Without a version, it proposes the next one.
#
# If the workflow fails, for example because GitHub had no macOS runner, restart
# the failed jobs and call this with the same version. It then goes on from there.
set -euo pipefail
cd "$(dirname "$0")"

die() { echo "error: $*" >&2; exit 1; }

confirm() {
  local answer
  read -r -p "$1 [y/N] " answer || true
  [[ $answer == [yY] ]]
}

# Prints the version after $1 for the commits in the range $2. Before 1.0.0, a
# breaking change raises the minor version.
next_version() {
  local major minor patch messages
  IFS=. read -r major minor patch <<<"$1"
  messages=$(git log --format=%B "$2")
  if grep -qE '^([a-z]+(\([^)]*\))?!:|BREAKING[ -]CHANGE:)' <<<"$messages" && ((major > 0)); then
    echo "$((major + 1)).0.0"
  elif grep -qE '^(feat(\([^)]*\))?!?:|[a-z]+(\([^)]*\))?!:|BREAKING[ -]CHANGE:)' <<<"$messages"; then
    echo "$major.$((minor + 1)).0"
  else
    echo "$major.$minor.$((patch + 1))"
  fi
}

# Prints the id of the latest run of a workflow. The other arguments select it.
run_id() {
  local workflow=$1
  shift
  gh run list --workflow "$workflow" --limit 1 --json databaseId --jq '.[].databaseId' "$@"
}

# Prints the id of a run that was just started, which takes some seconds to show
# up. Takes the same arguments as run_id.
new_run_id() {
  local id
  for _ in {1..12}; do
    id=$(run_id "$@")
    [[ -z $id ]] || break
    sleep 5
  done
  echo "$id"
}

# Waits for a run and ends the script if it fails.
wait_for() {
  gh run watch "$1" --compact --interval 15 --exit-status ||
    die "the run was not successful. See: gh run view $1 --log-failed
To restart its failed jobs: gh run rerun $1 --failed"
}

for tool in git gh go; do
  command -v "$tool" >/dev/null || die "$tool is not installed"
done
gh auth status >/dev/null || die "gh is not signed in, call: gh auth login"

version=${1:-}
version=${version#v}
[[ -z $version || $version =~ ^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$ ]] || die "not a version like 1.2.3: $version"

git fetch --quiet --tags origin main
if [[ -n $version && -n $(git ls-remote --tags origin "refs/tags/v$version") ]]; then
  tag=v$version
  echo "The tag $tag is on GitHub already, going on from there."
else
  [[ $(git branch --show-current) == main ]] || die "not on the branch main"
  [[ -z $(git status --porcelain) ]] || die "there are changes that are not committed, see: git status"
  commit=$(git rev-parse HEAD)
  [[ $commit == $(git rev-parse origin/main) ]] || die "main differs from GitHub, push or pull first"

  previous=$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || true)
  range=${previous:+$previous..}HEAD
  [[ -n $(git log --format=%h "$range") ]] || die "there are no commits since $previous"
  latest=${previous#v}
  version=${version:-$(next_version "${latest:-0.0.0}" "$range")}
  [[ $(printf '%s\n' "${latest:-0.0.0}" "$version" | sort -V | tail -1) != "${latest:-0.0.0}" ]] ||
    die "$version is not newer than $latest"
  tag=v$version

  echo "Waiting for the CI of $(git log -1 --format='%h %s')"
  ci=$(run_id ci.yml --commit "$commit")
  if [[ -z $ci ]]; then
    gh workflow run ci.yml --ref main
    ci=$(new_run_id ci.yml --commit "$commit")
  fi
  [[ -n $ci ]] || die "the CI has not started, call this again"
  wait_for "$ci"

  printf '\nRelease notes of %s, changes since %s:\n\n' "$version" "${previous:-the beginning}"
  git log --format=%s "$range" | go run ./internal/cmd/releasenotes
  echo
  confirm "Tag $(git rev-parse --short HEAD) as $tag and push the tag?" || die "stopped, nothing has changed"
  git tag "$tag" "$commit"
  git push origin "refs/tags/$tag" || { git tag -d "$tag"; die "the tag was not pushed"; }
fi

echo "Waiting for the release workflow"
run=$(new_run_id release.yml --event push --branch "$tag")
[[ -n $run ]] || die "the workflow has not started, call this again with $version"
wait_for "$run"

gh release view "$tag"
if [[ $(gh release view "$tag" --json isDraft --jq .isDraft) != true ]]; then
  echo "$tag is published already."
elif confirm "Publish $tag? Installed apps then offer it as an update."; then
  gh release edit "$tag" --draft=false
else
  echo "The draft stays on GitHub. To publish it, call: ./release.sh $version"
fi
