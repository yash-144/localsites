#!/bin/sh
# Exercise the actual Mac installer without opening an app or changing system settings.
set -eu
cd "$(dirname "$0")/.."
release=${1:-"$PWD/dist"}
[ -f "$release/LocalSites-mac.zip" ] && [ -f "$release/SHA256SUMS" ] || {
  echo "Build the Mac release first with sh scripts/build-macos.sh --release." >&2
  exit 1
}

temp=$(mktemp -d)
trap 'rm -rf "$temp"' EXIT
export HOME="$temp" LOCAL_SITES_APPLICATIONS="$temp/Test Applications"
export LOCAL_SITES_FROM="file://$temp/release"
mkdir "$temp/release" "$temp/bin"
cp "$release/LocalSites-mac.zip" "$release/SHA256SUMS" "$temp/release/"
app="$LOCAL_SITES_APPLICATIONS/Local Sites.app"

echo "Test only. Using a temporary folder and a local copy of the Mac download."
cat scripts/install.sh | sh
codesign --verify --deep --strict "$app"
cmp LICENSE "$app/Contents/Resources/Licenses/Local Sites.txt"
cmp internal/localsites/launchui/mona-sans-LICENSE.txt "$app/Contents/Resources/Licenses/Mona Sans.txt"
test "$("$app/Contents/Resources/localsites" version)" = "$(cat VERSION)"
"$app/Contents/Resources/localsites" --help > "$temp/cli-help"
grep -Fq 'edit NAME' "$temp/cli-help"

# Simulate a failed final move on update and confirm recovery.
touch "$app/previous"
cat > "$temp/bin/mv" <<'MOVE'
#!/bin/sh
case "$1" in */new/Local\ Sites.app) exit 1 ;; esac
exec /bin/mv "$@"
MOVE
chmod +x "$temp/bin/mv"
failure() {
  if PATH="$temp/bin:$PATH" sh scripts/install.sh > "$temp/log" 2>&1; then
    echo "Expected failure: $1" >&2
    exit 1
  fi
  grep -Fq "$1" "$temp/log" || { cat "$temp/log" >&2; exit 1; }
  test -f "$app/previous"
}
failure "Couldn’t install"
mv "$temp/bin/mv" "$temp/bin/failed-move"
mv "$temp/release/SHA256SUMS" "$temp/valid"
failure "Couldn’t download SHA256SUMS"
printf '0000  LocalSites-mac.zip\n' > "$temp/release/SHA256SUMS"
failure "checksum didn’t match"
mv "$temp/valid" "$temp/release/SHA256SUMS"
cat > "$temp/bin/codesign" <<'VERIFY'
#!/bin/sh
exit 1
VERIFY
chmod +x "$temp/bin/codesign"
failure "App verification failed"
sh scripts/install.sh > "$temp/log" 2>&1
grep -Fq 'Updating Local Sites' "$temp/log"
if grep -q '###' "$temp/log"; then exit 1; fi
test ! -e "$app/previous"
codesign --verify --deep --strict "$app"
echo "Passed fresh install, failed update recovery, checksum and signature failures, and quiet update."
echo "Removing the test copy. Your installed app is unchanged."
