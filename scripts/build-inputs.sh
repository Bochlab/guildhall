#!/usr/bin/env bash
# Stable, reviewable inputs without a registry lookup or a live Ludus.
set -euo pipefail
cd "$(dirname "$0")/.."
export LC_ALL=C
images=$(grep -hEo '[a-z0-9./_-]+:[a-zA-Z0-9_.-]+@sha256:[a-f0-9]{64}' \
  Dockerfile test/adl/*.Dockerfile scripts/test.sh test/adl/launch.sh deploy/release_test.go scripts/scan-bases.sh | sort -u)
for source in Dockerfile test/adl/*.Dockerfile; do
  awk '/^FROM / && !/FROM scratch/ && !/@sha256:/ {print "unlocked base in " FILENAME > "/dev/stderr";exit 1}' "$source"
done
echo "$images"
grep -Eo 'adlnet/[^ ]+ [a-f0-9]{40}' scripts/test.sh | sort
# Updating a Galaxy version requires a new independent review of its source.
while read -r name version; do
  case "$name:$version" in
    badsectorlabs.ludus_adcs:1.7.0) revision=ef50194b49c8825bff6883480e638a85c78975b0 ;;
    badsectorlabs.ludus_mssql:1.2.3) revision=cfc94955ab6b48d4c89776b3398519c3213b6cf4 ;;
    badsectorlabs.ludus_windows_utils:1.2.0) revision=37bd0ea6b492d2976da293cc3ca56bdd01403cb2 ;;
    *) echo "Review upstream for $name $version" >&2; exit 1 ;;
  esac
  echo "$name $version $revision"
done < <(awk '/- name:/ {name=$3} /version:/ {print name,$2}' courses/goad-requirements.yml blueprints/*/requirements.yml | sort -u)
