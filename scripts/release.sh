#!/bin/sh
# Tests, builds and publishes the version in VERSION. The code stays private:
# only the finished install files go to the public downloads repository.
set -eu

cd "$(dirname "$0")/.."
repo=yash-144/localsites-downloads
version=$(cat VERSION)
tag="v$version"
# The website and installer use these names, so they never change.
files="LocalSites.dmg LocalSitesSetup.exe install.sh LocalSites-mac.zip SHA256SUMS"

fail() { echo "$1" >&2; exit 1; }
gh auth status >/dev/null 2>&1 || fail "Sign in to GitHub first: gh auth login"
! gh release view "$tag" -R "$repo" >/dev/null 2>&1 || fail "$version is already published. Change VERSION first."
[ -z "$(git status --porcelain)" ] || echo "Note: this release includes changes that aren't committed." >&2

# The tests need the page that goes inside the app.
npm ci --prefix cmd/desktop/frontend
npm run build --prefix cmd/desktop/frontend
go test ./internal/...
GOOS=windows CGO_ENABLED=0 go vet -tags desktop,production ./internal/... ./cmd/localsites ./cmd/desktop

sh scripts/build-macos.sh --release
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
# GitHub uploads everything before the release goes live, so a download is never
# missing. It must not be a pre-release, even for a beta: GitHub leaves those out
# of the "latest" address that the website uses.
# shellcheck disable=SC2086
gh release create "$tag" -R "$repo" --latest --title "Local Sites $version" \
  --notes "Download for Mac: LocalSites.dmg. Download for Windows: LocalSitesSetup.exe. See the [website](https://localsites.yashgoel.tech) for help installing." $files

# Download it the way the website does.
check=$(mktemp -d)
trap 'rm -rf "$check"' EXIT
for file in $files; do
  curl -fsSL --retry 5 --retry-all-errors --retry-delay 3 "https://github.com/$repo/releases/latest/download/$file" -o "$check/$file"
done
cmp SHA256SUMS "$check/SHA256SUMS" && cmp install.sh "$check/install.sh"
(cd "$check" && shasum -a 256 -c SHA256SUMS)
echo "Published $version: https://github.com/$repo/releases/latest"
