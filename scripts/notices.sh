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
      cat "$file"
    done
    [ -n "$found" ] || { echo "$module $version has no license file: look at it before it goes into a release" >&2; exit 1; }
  done
} >web/dist/licenses.txt
gzip -9nf web/dist/licenses.txt
