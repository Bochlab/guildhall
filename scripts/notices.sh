#!/bin/sh
# Adds the licenses of Go and of every module in the program to the web app's notices, web/dist/licenses.txt, once the
# web app is built. The program serves them packed, as it does every text file.
set -eu
cd "$(dirname "$0")/.."
export LC_ALL=C CGO_ENABLED=0 GOOS=linux

modules=$(for arch in amd64 arm64; do
  GOARCH=$arch go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/guildhall || exit 1
done)
{
  cat web/public/licenses.txt
  root=$(go env GOROOT)
  printf '\n\nGo, its runtime and standard library (%s)\n\n' "$(go env GOVERSION)"
  cat "$root/LICENSE" "$root/PATENTS"
  printf '%s\n' "$modules" | sort -u | while read -r module version dir; do
    found=
    for file in "$dir"/LICENSE* "$dir"/NOTICE* "$dir"/PATENTS* "$dir"/*/LICENSE; do
      [ -f "$file" ] && [ "${file##*/}" != LICENSE-LOGO ] || continue
      found=1
      printf '\n\n%s %s (%s)\n\n' "$module" "$version" "${file#"$dir"/}"
      # This license asks a program to say where the source of the part is. A file on others' parts names it further down.
      if head -n 5 "$file" | grep -q 'Mozilla Public License'; then
        case $module@$version in
        github.com/*@v*-* | github.com/*+incompatible) from= ;;
        github.com/*) from=https://${module%/v[0-9]}/tree/$version ;;
        *) from= ;;
        esac
        [ -n "$from" ] || { echo "$module $version is under the Mozilla Public License: say here where its source is" >&2; exit 1; }
        printf 'It is used unchanged, under the Mozilla Public License 2.0. Its source is at %s\n\n' "$from"
      fi
      cat "$file"
    done
    [ -n "$found" ] || { echo "$module $version has no license file: look at it before it goes into a release" >&2; exit 1; }
  done
} >web/dist/licenses.txt
gzip -9nf web/dist/licenses.txt
