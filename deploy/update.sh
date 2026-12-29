#!/usr/bin/env bash
# Guildhall LXC update
# Only installed in a dedicated guest. The verified package supplies the install logic.
apply_package() {
  local cmd=/usr/local/bin/guildhall target=/usr/local/sbin/update
  local stamp=/usr/local/libexec/guildhall-install.sha256 version backup space
  if [[ -e $target || -L $target ]]; then
    [[ -f $target && ! -L $target ]] || fail "unexpected file at $target"
    grep -q '^# Guildhall LXC update' "$target" || fail "another program owns $target"
  elif command -v update >/dev/null; then
    fail "there is already an update command in this guest"
  fi
  [[ -x ./install.sh && -f ./guildhall.service ]] || fail "incomplete package"
  version=$(./guildhall version)
  [[ -n $version ]] || fail "could not read the new version"

  [[ -z ${EXPECTED_VERSION:-} || $version == "$EXPECTED_VERSION" ]] || fail "unexpected release version"

  if [[ -x $cmd ]]; then
    [[ -f /etc/guildhall/guildhall.env ]] || fail "missing settings"
    if [[ -f $stamp ]] && sha256sum --check --status "$stamp" &&
       cmp -s ./guildhall /usr/local/libexec/guildhall && cmp -s ./guildhall.service /etc/systemd/system/guildhall.service &&
       cmp -s ./update.sh "$target" && "$cmd" healthcheck >/dev/null 2>&1; then
      echo "Guildhall $version is already running."
      return
    fi
    # Keep a failed or partial backup in the temporary directory, never beside completed backups.
    mkdir backup
    echo "Backing up Guildhall before installing $version"
    "$cmd" backup >backup/data.tar.gz
    tar -czf backup/settings.tar.gz -C /etc guildhall
    tar -tzf backup/data.tar.gz >/dev/null
    backup=/root/guildhall-backup.${work##*.}
    mv -T backup "$backup"
    echo "Backup complete in $backup. Keep both files private."
    space=$(df -B1 --output=avail /usr/local/libexec | tail -1)
    (( space > $(stat -c %s ./guildhall) )) || fail "insufficient space for the new program"
    rm -f "$stamp"
    ./install.sh
  else
    [[ ! -e $target && ! -e /etc/guildhall/guildhall.env ]] || fail "incomplete installation"
    [[ -z ${URL:-} || $URL == https://?* ]] || fail "the address must start with https://"
    ./install.sh ${URL:+"$URL"}
  fi
  install -m 0755 ./update.sh "$target.new"
  mv -f "$target.new" "$target"
  sha256sum ./install.sh >"$stamp"
}

# When loaded from the incoming archive, only supply apply_package.
[[ ${#BASH_SOURCE[@]} == 1 ]] || return 0
set -euo pipefail
umask 077
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
fail() { echo "Guildhall update: $*" >&2; exit 1; }
[[ $EUID == 0 ]] || fail "run inside the Guildhall container as root"
[[ $# -le 1 ]] || fail "usage: update [folder with the archive and checksums.txt]"
exec 9>/run/guildhall-update.lock
flock -n 9 || fail "another install or update is running"

cd "${1:-/root/guildhall-update}" || fail "stage the archive and checksums.txt first"
file=guildhall_linux_amd64.tar.gz
# What a killed run left: the unpacked program, and perhaps part of a backup. The lock says no other run needs it.
rm -rf -- /root/.guildhall.[a-zA-Z0-9][a-zA-Z0-9][a-zA-Z0-9][a-zA-Z0-9][a-zA-Z0-9][a-zA-Z0-9][a-zA-Z0-9][a-zA-Z0-9]
work=$(mktemp -d /root/.guildhall.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
cp "$file" "$work/"
sum=$(awk -v f="$file" '$2 == f {print $1}' checksums.txt)
[[ $sum =~ ^[0-9a-f]{64}$ ]] || fail "need exactly one checksum for $file"
cd "$work"
echo "$sum  $file" | sha256sum --check --strict -
tar --no-same-owner --strip-components=1 -xzf "$file"
unset -f apply_package
# shellcheck disable=SC1091
source ./update.sh
apply_package
