#!/bin/sh
set -eu

destination=$1
architectures=$2
shift 2

copy_notices() (
  source_dir=$1
  license_dir=$2
  mkdir -p "$license_dir"
  found=
  for notice in "$source_dir"/LICENSE* "$source_dir"/LICENCE* "$source_dir"/COPYING* "$source_dir"/NOTICE* "$source_dir"/PATENTS*; do
    [ -f "$notice" ] || continue
    cp "$notice" "$license_dir/"
    found=yes
  done
  if [ -z "$found" ]; then
    echo "No license notices found in $source_dir" >&2
    exit 1
  fi
)

mkdir -p "$destination"
cp LICENSE "$destination/Local Sites.txt"
cp internal/localsites/launchui/mona-sans-LICENSE.txt "$destination/Mona Sans.txt"

goroot=$(go env GOROOT)
copy_notices "$goroot" "$destination/Go"
for package in "$goroot"/src/vendor/golang.org/x/*; do
  [ -f "$package/LICENSE" ] || continue
  copy_notices "$package" "$destination/Go/vendor/golang.org/x/${package##*/}"
done

modules=$(
  for arch in $architectures; do
    GOARCH="$arch" go list -deps -tags desktop,production \
      -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' "$@" || exit
  done
)
printf '%s\n' "$modules" | sort -u | while IFS= read -r module; do
  [ -n "$module" ] || continue
  copy_notices "${module#* }" "$destination/Go modules/${module%% *}"
done

frontend=$(cd cmd/desktop/frontend && pwd -P)
npm_packages=$(npm ls --prefix "$frontend" --omit=dev --all --parseable)
printf '%s\n' "$npm_packages" | while IFS= read -r package; do
  case "$package" in
    "$frontend"/node_modules/*)
      copy_notices "$package" "$destination/npm/${package#"$frontend/node_modules/"}"
      ;;
  esac
done
