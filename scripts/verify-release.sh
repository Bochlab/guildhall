#!/usr/bin/env bash
# Run from a trusted checkout against a fresh directory of release files.
set -euo pipefail
[[ $# == 4 ]] || { echo 'usage: verify-release.sh DIRECTORY TAG COMMIT IMAGE_DIGEST' >&2; exit 2; }
tag=$2 commit=$3 digest=$4
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?$ && $commit =~ ^[a-f0-9]{40}$ && $digest =~ ^sha256:[a-f0-9]{64}$ ]] ||
  { echo 'Expected a version tag, full commit and sha256 image digest' >&2; exit 2; }
cd -- "$1"
verify() {
  gh attestation verify "$1" --repo Bochlab/guildhall \
    --cert-identity "https://github.com/Bochlab/guildhall/.github/workflows/release.yml@refs/tags/$tag" \
    --source-ref "refs/tags/$tag" --source-digest "$commit"
}
verify checksums.txt
for file in guildhall_linux_{amd64,arm64}.tar.gz compose.yaml env.example proxmox.sh starter.tar.gz "guildhall-${tag#v}.tgz"; do
  [[ -f "$file" && ! -L "$file" ]] || { echo "Missing $file" >&2; exit 1; }
  grep -qF "  $file" checksums.txt || exit 1
done
sha256sum --strict --check checksums.txt
for file in *; do
  [[ $file == checksums.txt ]] && continue
  [[ -f "$file" && ! -L "$file" ]]
  awk -v name="$file" '$2 == name {n++} END {exit n != 1}' checksums.txt
  verify "$file"
done
verify "oci://ghcr.io/bochlab/guildhall@$digest"
echo "Verified $tag at $commit with image ghcr.io/bochlab/guildhall@$digest"
