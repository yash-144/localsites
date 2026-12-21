#!/bin/sh
# Tests, builds and publishes the version in VERSION to the source repository.
set -eu

cd "$(dirname "$0")/.."
repo=yash-144/localsites
version=$(cat VERSION)
tag="v$version"
# The website and installer use these names, so they never change.
files="LocalSites.dmg LocalSitesSetup.exe install.sh LocalSites-mac.zip SHA256SUMS"

fail() { echo "$1" >&2; exit 1; }
case "${1:-}" in
  '') publish=yes ;;
  --build-only) publish=no ;;
  *) fail "Usage: sh scripts/release.sh [--build-only]" ;;
esac
if [ "$publish" = yes ]; then
  gh auth status >/dev/null 2>&1 || fail "Sign in to GitHub first: gh auth login"
  [ -z "$(git status --porcelain --untracked-files=no)" ] || fail "Commit the release changes first."
  commit=$(git rev-parse HEAD)
  remote=$(git ls-remote --exit-code "https://github.com/$repo.git" refs/heads/main)
  [ "${remote%%[[:space:]]*}" = "$commit" ] || fail "Push the release commit to $repo main first."
  if gh release view "$tag" -R "$repo" >/dev/null 2>&1; then
    fail "$version is already published. Change VERSION first."
  fi
fi

go test ./internal/... ./cmd/localsites
sh scripts/build-macos.sh --release
GOOS=windows CGO_ENABLED=0 go vet -tags desktop,production ./internal/... ./cmd/localsites ./cmd/desktop
sh scripts/build-windows.sh
sh scripts/test-install.sh

# These files are public, so make sure nothing personal was built into them.
email=$(git config user.email || true)
for file in "bin/Local Sites.app/Contents/MacOS/Local Sites" bin/localsites bin/localsites-router; do
  if LC_ALL=C grep -aqF "$HOME/" "$file" || { [ -n "$email" ] && LC_ALL=C grep -aqF "$email" "$file"; }; then
    fail "Stopped: $file contains a path or email address from this computer."
  fi
done

cd dist
shasum -a 256 -c SHA256SUMS
[ "$publish" = yes ] || exit 0
# GitHub uploads everything before the release goes live, so a download is never
# missing. It must not be a pre-release, even for a beta: GitHub leaves those out
# of the "latest" address that update checks use.
# shellcheck disable=SC2086
gh release create "$tag" -R "$repo" --target "$commit" --latest --title "Local Sites $version" \
  --notes "Download LocalSites.dmg for Mac or LocalSitesSetup.exe for Windows. Both installers include the [localsites command](https://github.com/$repo/blob/$tag/README.md#command-line). See the [website](https://localsites.yashgoel.tech) for installation help." $files

# Verify the exact release linked by the website.
check=$(mktemp -d)
trap 'rm -rf "$check"' EXIT
for file in $files; do
  curl -fsSL --retry 5 --retry-all-errors --retry-delay 3 "https://github.com/$repo/releases/download/$tag/$file" -o "$check/$file"
done
cmp SHA256SUMS "$check/SHA256SUMS"
cmp install.sh "$check/install.sh"
(cd "$check" && shasum -a 256 -c SHA256SUMS)
echo "Published $version: https://github.com/$repo/releases/latest"
