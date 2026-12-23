#!/usr/bin/env bash
# Runs Guildhall in an unprivileged Debian 13 container on this Proxmox VE host. As root on the host, with the release's
# archive beside it:
#   bash proxmox.sh guildhall_linux_amd64.tar.gz              makes the container
#   bash proxmox.sh guildhall_linux_amd64.tar.gz 105          upgrades Guildhall in container 105
# Settings, from the environment, with what they are otherwise:
#   URL       the address people will open: https://<the container's address>:8080
#   STORAGE   where its disk goes: the first storage for containers
#   NET       its network: name=eth0,bridge=vmbr0,ip=dhcp   (or ...,ip=192.0.2.10/24,gw=192.0.2.1)
set -euo pipefail

fail() { echo "proxmox.sh: $*" >&2; exit 1; }
if [ "$(id -u)" != 0 ] || ! command -v pct >/dev/null; then fail "run it as root on a Proxmox VE host"; fi
archive=${1:-} id=${2:-}
[ -f "$archive" ] || fail "name the release's archive, such as guildhall_linux_amd64.tar.gz"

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

pct push "$id" "$archive" /root/guildhall.tar.gz
# shellcheck disable=SC2016 # for the shell inside
pct exec "$id" -- sh -ec '
  rm -rf /root/guildhall
  mkdir /root/guildhall
  tar xzf /root/guildhall.tar.gz -C /root/guildhall --strip-components=1 --no-same-owner
  /root/guildhall/install.sh "$@"
  rm -r /root/guildhall /root/guildhall.tar.gz' sh ${URL:+"$URL"}
echo "It is in container $id. For its commands: pct exec $id -- /usr/local/bin/guildhall setup-token"
