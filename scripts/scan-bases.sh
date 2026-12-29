#!/usr/bin/env bash
# Run through scripts/test.sh run. Only a private cache is mounted. No Docker socket, source or registry credentials.
set -euo pipefail
scanner=aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36
cache=$(mktemp -d)
for platform in linux/amd64 linux/arm64; do
  while read -r image; do
    echo "$platform $image"
    docker run --rm --label "guildhall.test=${GUILDHALL_TEST_RUN:?}" --user "$(id -u):$(id -g)" \
      -v "$cache:/cache" "$scanner" image --cache-dir /cache --platform "$platform" --image-src remote \
      --scanners vuln --no-progress --severity HIGH,CRITICAL "$image"
  done < <(awk '/^FROM / && !/FROM scratch/ {print ($2 ~ /^--platform/ ? $3 : $2)}' Dockerfile)
done
