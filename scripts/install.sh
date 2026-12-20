#!/bin/sh
# Installs or updates Local Sites from a terminal:
#   curl -fsSL https://github.com/yash-144/localsites-downloads/releases/latest/download/install.sh | sh
set -eu

# Where releases are published. LOCAL_SITES_FROM can point at another place to test.
from=${LOCAL_SITES_FROM:-https://github.com/yash-144/localsites-downloads/releases/latest/download}

main() {
  [ "$(uname -s)" = Darwin ] || fail "This installer is for Mac. Windows isn't supported yet."
  [ "$(sw_vers -productVersion | cut -d. -f1)" -ge 13 ] || fail "Local Sites needs macOS 13 or later."

  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  echo "Downloading Local Sites"
  curl -fsSL "$from/LocalSites-mac.zip" -o "$work/LocalSites-mac.zip" || fail "The download didn't finish. Check your connection, then try again."
  curl -fsSL "$from/SHA256SUMS" -o "$work/SHA256SUMS" || fail "The download didn't finish. Check your connection, then try again."
  (cd "$work" && grep ' LocalSites-mac.zip$' SHA256SUMS | shasum -a 256 -c - >/dev/null 2>&1) || fail "The download is damaged, so nothing was installed. Try again."
  ditto -x -k "$work/LocalSites-mac.zip" "$work/new"
  codesign --verify --deep --strict "$work/new/Local Sites.app" 2>/dev/null || fail "The download is damaged, so nothing was installed. Try again."

  applications=${LOCAL_SITES_APPLICATIONS:-/Applications}
  app="$applications/Local Sites.app"
  if [ ! -w "$applications" ]; then
    applications="$HOME/Applications"
    app="$applications/Local Sites.app"
    mkdir -p "$applications"
  fi
  # Keep the old copy until the new one is in place.
  [ ! -e "$app" ] || mv "$app" "$work/old.app"
  if ! ditto "$work/new/Local Sites.app" "$app"; then
    rm -rf "$app"
    [ ! -e "$work/old.app" ] || mv "$work/old.app" "$app"
    fail "Local Sites couldn't be copied to $applications."
  fi
  echo "Installed in $applications"
  echo
  echo "To open projects at names like my-app.start, run:"
  echo "  \"$app/Contents/Resources/localsites\" setup"
  echo
  echo "Or open Local Sites and set up addresses there."
}

fail() {
  echo "$1" >&2
  exit 1
}

# Run only once the whole script has arrived.
main "$@"
