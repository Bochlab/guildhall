#!/usr/bin/env bash
# Runs Guildhall in an unprivileged Debian 13 container on this Proxmox VE host. As root on the host, with the release's
# archive and checksums.txt beside it:
#   bash proxmox.sh guildhall_linux_amd64.tar.gz              makes the container
#   bash proxmox.sh guildhall_linux_amd64.tar.gz 105          upgrades Guildhall in container 105
# Settings, from the environment, with what they are otherwise:
#   URL       the address people will open: https://<the container's address>:8080
#   STORAGE   where its disk goes: the first storage for containers
#   NET       its network: name=eth0,bridge=vmbr0,ip=dhcp   (or ...,ip=192.0.2.10/24,gw=192.0.2.1)
set -euo pipefail

fail() { echo "proxmox.sh: $*" >&2; exit 1; }
if [ "$(id -u)" != 0 ] || ! command -v pct >/dev/null; then fail "run it as root on a Proxmox VE host"; fi
[[ $# == 1 || ( $# == 2 && $2 =~ ^[1-9][0-9]{2,8}$ ) ]] || fail "usage: bash proxmox.sh guildhall_linux_amd64.tar.gz [container ID]"
archive=$1 id=${2:-}
[[ ${archive##*/} == guildhall_linux_amd64.tar.gz && -f $archive ]] || fail "name the amd64 release archive"
dir=$(dirname -- "$archive")
sum=$(awk '$2 == "guildhall_linux_amd64.tar.gz" {print $1}' "$dir/checksums.txt")
[[ $sum =~ ^[0-9a-f]{64}$ ]] || fail "need exactly one checksum for the archive"
(cd "$dir" && echo "$sum  guildhall_linux_amd64.tar.gz" | sha256sum --check --strict -)

storage() { pvesm status --enabled 1 --content "$1" | awk 'NR > 1 && $3 == "active" {print $1; exit}'; }

if [ -z "$id" ]; then
  disk=${STORAGE:-$(storage rootdir)} templates=$(storage vztmpl)
  [ -n "$disk" ] && [ -n "$templates" ] || fail "no storage here takes containers and one their templates"
  template=$(pveam list "$templates" | awk '/debian-13-standard/ {print $1}' | tail -1)
  if [ -z "$template" ]; then
    pveam update >/dev/null
    name=$(pveam available --section system | awk '/debian-13-standard/ {print $2}' | tail -1)
    [ -n "$name" ] || fail "Proxmox offers no Debian 13 template"
    pveam download "$templates" "$name"
    template=$templates:vztmpl/$name
  fi
  id=$(pvesh get /cluster/nextid)
  # Nesting lets systemd inside give the service a view of its own of the file system. The container stays unprivileged.
  pct create "$id" "$template" --hostname guildhall --unprivileged 1 --features nesting=1 --cores 1 --memory 1024 \
    --rootfs "$disk:4" --net0 "${NET:-name=eth0,bridge=vmbr0,ip=dhcp}" --onboot 1
  trap 'echo "Container $id is still there to look at. To delete it: pct destroy $id --force --purge" >&2' ERR
  pct start "$id"
  for _ in {1..60}; do
    [ -z "$(pct exec "$id" -- hostname -I 2>/dev/null | tr -d '[:space:]')" ] || break
    sleep 1
  done
elif ! pct exec "$id" -- test -x /usr/local/libexec/guildhall 2>/dev/null; then
  fail "container $id is not running, or has no Guildhall to upgrade"
fi

# Stage in a new directory. Only the guest extracts the package, after rechecking the bytes that arrived.
stage=$(pct exec "$id" -- mktemp -d /root/.guildhall-stage.XXXXXXXX)
[[ $stage =~ ^/root/\.guildhall-stage\.[a-zA-Z0-9]{8}$ ]] || fail "cannot stage the archive"
trap 'pct exec "$id" -- rm -rf -- "$stage"' EXIT
pct push "$id" "$archive" "$stage/guildhall_linux_amd64.tar.gz"
# shellcheck disable=SC2016 # for the shell inside
pct exec "$id" -- bash -euc '
  cd "$1"
  echo "$2  guildhall_linux_amd64.tar.gz" >checksums.txt
  sha256sum --check --strict checksums.txt
  tar -xOzf guildhall_linux_amd64.tar.gz --wildcards "*/update.sh" >update.sh
  URL=$3 bash ./update.sh "$1"' bash "$stage" "$sum" "${URL:-}"
echo "Guildhall is in container $id. For first setup: pct exec $id -- /usr/local/bin/guildhall setup-token"
