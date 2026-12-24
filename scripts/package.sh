#!/usr/bin/env bash
# Makes the files of a release: scripts/package.sh v1.2.3 <new folder>
# The archives hold the program that is in the image, built by the same Dockerfile. It needs Docker and Helm.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?name the version, such as v1.2.3} out=${2:?name a new folder for the files}
mkdir "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

docker buildx build --platform linux/amd64,linux/arm64 --target files --build-arg "VERSION=$version" -o "type=local,dest=$work" .
for arch in amd64 arm64; do
  dir=guildhall-$version-linux-$arch
  mkdir "$work/$dir"
  install -m 0755 "$work/linux_$arch/guildhall" deploy/install.sh deploy/update.sh "$work/$dir"
  install -m 0644 deploy/guildhall.service LICENSE NOTICE "$work/$dir"
  gunzip -c "$work/linux_$arch/licenses.txt.gz" >"$work/$dir/THIRD_PARTY_NOTICES.txt"
  chmod 0644 "$work/$dir/THIRD_PARTY_NOTICES.txt"
  tar czf "$out/guildhall_linux_$arch.tar.gz" -C "$work" --owner=0 --group=0 "$dir"
done
helm package charts/guildhall --version "${version#v}" --app-version "$version" --destination "$out"
cp compose.yaml deploy/proxmox.sh "$out"
cp .env.example "$out/env.example" # GitHub drops a leading dot from an asset name
tar czf "$out/starter.tar.gz" -C starter --owner=0 --group=0 . # the starter content, to upload in the Forge
cd "$out" && sha256sum -- * >checksums.txt
