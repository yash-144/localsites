#!/bin/sh
# Install or update the Mac app. LOCAL_SITES_FROM and LOCAL_SITES_APPLICATIONS
# let tests use a local release and a private Applications folder.
set -eu

from=${LOCAL_SITES_FROM:-https://github.com/yash-144/localsites/releases/latest/download}
applications=${LOCAL_SITES_APPLICATIONS:-/Applications}

fail() {
  printf 'Local Sites: %s\n' "$1" >&2
  exit 1
}

cleanup() {
  # Both moves stay on the destination volume. Never discard the previous
  # version if the second move failed or the installer was interrupted.
  if [ -d "$work/previous.app" ] && [ ! -e "$app" ]; then
    mv "$work/previous.app" "$app" || {
      printf 'Recover your previous app from %s/previous.app\n' "$work" >&2
      return
    }
  fi
  rm -rf "$work"
}

fetch() {
  file=$1
  if [ -t 2 ] && [ "$file" = LocalSites-mac.zip ]; then
    # curl writes progress to stderr. stdin is the piped installer itself.
    set -- --progress-bar
  else
    set -- --silent
  fi
  if ! curl --fail --show-error --location --connect-timeout 15 --speed-limit 1 --speed-time 30 --retry 2 "$@" \
    "$from/$file" --output "$work/$file" || [ ! -s "$work/$file" ]; then
    fail "Couldn’t download $file. Check your connection and try again."
  fi
}

main() {
  [ "$(uname -s)" = Darwin ] || fail "This installer needs a Mac. Get the Windows app at https://localsites.yashgoel.tech/#download"
  [ "$(sw_vers -productVersion | cut -d. -f1)" -ge 13 ] || fail "Local Sites needs macOS 13 or later."

  if [ -z "${LOCAL_SITES_APPLICATIONS:-}" ] && [ ! -w "$applications" ]; then
    applications="$HOME/Applications"
    printf 'Installing for your account in %s\n' "$applications"
  fi
  mkdir -p "$applications" || fail "Couldn’t create $applications. Check your folder permissions."
  app="$applications/Local Sites.app"
  action=Installing
  if [ -e "$app" ] || [ -L "$app" ]; then
    [ ! -L "$app" ] && [ -f "$app/Contents/MacOS/Local Sites" ] ||
      fail "An unexpected file is in the way at $app. Move it and try again."
    action=Updating
  fi
  work=$(mktemp -d "$applications/.localsites.XXXXXXXX") || fail "Can’t write to $applications. Check permissions and free space."
  trap cleanup EXIT
  trap 'exit 1' HUP INT TERM

  echo "1/4  Downloading Local Sites for Mac"
  fetch LocalSites-mac.zip
  echo "2/4  Checking the download"
  fetch SHA256SUMS
  expected=$(awk '$2 == "LocalSites-mac.zip" { print $1 }' "$work/SHA256SUMS")
  actual=$(shasum -a 256 "$work/LocalSites-mac.zip") || fail "Couldn’t read the downloaded file."
  [ "$expected" = "${actual%% *}" ] || fail "The checksum didn’t match. Nothing was installed. Download the release again."

  echo "3/4  Unpacking and verifying the app"
  ditto -x -k "$work/LocalSites-mac.zip" "$work/new" || fail "Couldn’t unpack the app. Check free space and try again."
  new="$work/new/Local Sites.app"
  codesign --verify --deep --strict "$new" 2>/dev/null || fail "App verification failed. Nothing was installed. Download the release again."

  echo "4/4  $action Local Sites in $applications"
  if [ "$action" = Updating ]; then
    mv "$app" "$work/previous.app" || fail "Couldn’t move the previous app. Quit Local Sites and try again."
  fi
  mv "$new" "$app" || fail "Couldn’t install Local Sites in $applications."
  printf '\nLocal Sites is ready in %s.\n' "$applications"
  if [ "$action" = Updating ]; then
    echo "Quit and reopen Local Sites to use the update."
  else
    echo "Open Local Sites and choose Set up addresses, or skip it and import a project."
  fi
  printf 'For the command line, run "%s/Contents/Resources/localsites" --help\n' "$app"
}

# Run only once the whole script has arrived.
main "$@"
