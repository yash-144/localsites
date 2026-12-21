#!/bin/sh
# Builds dist/LocalSitesSetup.exe from a Mac, for both Intel and ARM PCs.
# The installer isn't signed, so Windows warns before opening it.
set -eu

cd "$(dirname "$0")/.."
command -v go >/dev/null || { echo "Install Go first: https://go.dev/dl" >&2; exit 1; }
command -v makensis >/dev/null || { echo "Install NSIS first: brew install makensis" >&2; exit 1; }
npm ci --prefix cmd/desktop/frontend
npm run build --prefix cmd/desktop/frontend

version=$(cat VERSION)
# Windows wants four plain numbers: 0.1.0-beta.3 becomes 0.1.0.3.
numbers=$(echo "$version" | sed -E 's/-[a-z]+//; s/^([0-9]+\.[0-9]+\.[0-9]+)$/\1.0/')
parts=$(mktemp -d)
trap 'rm -rf "$parts" cmd/desktop/rsrc_windows_*.syso' EXIT
sed -e "s/0\.0\.0\.0/$numbers/g" -e "s/@VERSION@/$version/" packaging/windows/winres.json > "$parts/winres.json"
sips -z 256 256 packaging/mac/icon.png --out "$parts/icon.png" >/dev/null
sips -s format ico "$parts/icon.png" --out "$parts/icon.ico" >/dev/null
# Windows bitmaps for installers have to be plain 24-bit ones.
python3 packaging/windows/bitmap.py packaging/windows/side.png "$parts/side.bmp"
go run github.com/tc-hib/go-winres@v0.3.3 make --in "$parts/winres.json" --out cmd/desktop/rsrc --arch amd64,arm64

export GOOS=windows CGO_ENABLED=0
for arch in amd64 arm64; do
  mkdir "$parts/$arch"
  GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.appVersion=$version" -o "$parts/$arch/localsites.exe" ./cmd/localsites
  GOARCH=$arch go build -trimpath -ldflags "-s -w -H windowsgui -X main.appVersion=$version" -tags desktop,production -o "$parts/$arch/Local Sites.exe" ./cmd/desktop
done
sh scripts/collect-licenses.sh "$parts/Licenses" "amd64 arm64" ./cmd/localsites ./cmd/desktop

mkdir -p dist
# makensis crashes on a Mac when no language is set.
LC_ALL=en_US.UTF-8 makensis -V2 "-DVERSION=$version" "-DNUMBERS=$numbers" "-DPARTS=$parts" "-DOUT=$PWD/dist/LocalSitesSetup.exe" packaging/windows/installer.nsi
# Cover the Mac files too when they're there, so one list describes the release.
(cd dist && shasum -a 256 $(ls LocalSites.dmg LocalSites-mac.zip LocalSitesSetup.exe 2>/dev/null) > SHA256SUMS)
echo "Ready in dist: LocalSitesSetup.exe $version"
