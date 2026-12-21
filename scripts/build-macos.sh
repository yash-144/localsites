#!/bin/sh
# Builds bin/Local Sites.app for this Mac's chip. With --release it builds for
# both Apple silicon and Intel, and makes the files people download.
set -eu

cd "$(dirname "$0")/.."
command -v go >/dev/null || { echo "Install Go first: https://go.dev/dl" >&2; exit 1; }
command -v npm >/dev/null || { echo "Install Node.js first: https://nodejs.org" >&2; exit 1; }

release=
[ "${1:-}" = --release ] && release=yes
archs=$(go env GOHOSTARCH)
[ -n "$release" ] && archs="arm64 amd64"

npm ci --prefix cmd/desktop/frontend
npm run build --prefix cmd/desktop/frontend

parts=$(mktemp -d)
trap 'rm -rf "$parts"' EXIT
version=$(cat VERSION)
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1
build() { # name, package, linker flags, extra go flags
  name=$1 package=$2 linker=$3
  shift 3
  for arch in $archs; do
    clang_arch=$arch
    [ "$arch" = amd64 ] && clang_arch=x86_64
    GOOS=darwin GOARCH=$arch CC="clang -arch $clang_arch" go build -trimpath -ldflags "-s -w $linker" "$@" -o "$parts/$name-$arch" "$package"
  done
  # shellcheck disable=SC2046
  lipo -create $(for arch in $archs; do echo "$parts/$name-$arch"; done) -output "$parts/$name"
}
build localsites ./cmd/localsites "-X main.appVersion=$version"
build localsites-router ./cmd/localsites-router ''
CGO_LDFLAGS="-framework UniformTypeIdentifiers" build desktop ./cmd/desktop "-X main.appVersion=$version" -tags desktop,production

iconset="$parts/icon.iconset"
mkdir "$iconset"
for size in 16 32 128 256 512; do
  sips -z $size $size packaging/mac/icon.png --out "$iconset/icon_${size}x$size.png" >/dev/null
  sips -z $((size * 2)) $((size * 2)) packaging/mac/icon.png --out "$iconset/icon_${size}x$size@2x.png" >/dev/null
done

app="bin/Local Sites.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
iconutil -c icns "$iconset" -o "$app/Contents/Resources/icon.icns"
cp "$parts/desktop" "$app/Contents/MacOS/Local Sites"
cp "$parts/localsites" "$parts/localsites-router" "$app/Contents/Resources/"
GOOS=darwin sh scripts/collect-licenses.sh "$app/Contents/Resources/Licenses" "$archs" \
  ./cmd/localsites ./cmd/localsites-router ./cmd/desktop
# Delete first: writing into a program that's running would crash it.
rm -f bin/localsites bin/localsites-router
cp "$parts/localsites" "$parts/localsites-router" bin/
cp cmd/desktop/Info.plist "$app/Contents/Info.plist"
# macOS wants plain numbers here: 0.1.0-beta.3 becomes 0.1.0, build 0.1.0.3.
plutil -replace CFBundleShortVersionString -string "${version%%-*}" "$app/Contents/Info.plist"
plutil -replace CFBundleVersion -string "$(echo "$version" | sed -E 's/-[a-z]+//')" "$app/Contents/Info.plist"
# "-" signs without a certificate. Apple silicon needs at least that to run an app.
for item in "$app/Contents/Resources/localsites" "$app/Contents/Resources/localsites-router" "$app"; do
  codesign --force --sign "${SIGN_AS:--}" "$item"
done
[ -n "$release" ] || exit 0

rm -rf dist
mkdir -p dist "$parts/disk"
ditto "$app" "$parts/disk/Local Sites.app"
ln -s /Applications "$parts/disk/Applications"
tiffutil -cathidpicheck packaging/mac/background.png packaging/mac/background@2x.png -out "$parts/disk/.background.tiff" 2>/dev/null
cp packaging/mac/disk-layout "$parts/disk/.DS_Store"
hdiutil create -quiet -volname "Local Sites" -srcfolder "$parts/disk" -fs HFS+ -format UDZO dist/LocalSites.dmg
ditto -c -k --keepParent "$app" dist/LocalSites-mac.zip
# Even if "latest" changes between requests, a published installer must
# fetch the archive and checksums from the same release as the script.
sed "s|releases/latest/download|releases/download/v$version|" scripts/install.sh > dist/install.sh
(cd dist && shasum -a 256 LocalSites.dmg LocalSites-mac.zip > SHA256SUMS)
echo "Ready in dist: LocalSites.dmg, LocalSites-mac.zip, install.sh, SHA256SUMS"
