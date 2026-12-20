#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
npm ci --prefix cmd/desktop/frontend
npm run build --prefix cmd/desktop/frontend

bundle="bin/Local Sites.app/Contents"
mkdir -p "$bundle/MacOS" "$bundle/Resources"
go build -o bin/localsites ./cmd/localsites
cp bin/localsites "$bundle/Resources/localsites"
export CGO_LDFLAGS="${CGO_LDFLAGS:+$CGO_LDFLAGS }-framework UniformTypeIdentifiers"
go build -tags desktop,production -o "$bundle/MacOS/Local Sites" ./cmd/desktop
cp cmd/desktop/Info.plist "$bundle/Info.plist"
codesign --force --sign - "bin/Local Sites.app"
