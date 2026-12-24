#!/usr/bin/env bash
# Guildhall LXC update. Installed only in a dedicated Guildhall guest.
set -euo pipefail
umask 077
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
fail() { echo "Guildhall update: $*" >&2; exit 1; }
[[ $EUID == 0 ]] || fail "run inside the Guildhall container as root"
[[ $# -le 1 ]] || fail "usage: update [folder with the archive and checksums.txt]"
exec 9>/run/guildhall-update.lock
flock -n 9 || fail "another install or update is running"

cmd=/usr/local/bin/guildhall
target=/usr/local/sbin/update
if [[ -e $target || -L $target ]]; then
  [[ -f $target && ! -L $target ]] || fail "unexpected file at $target"
  grep -qxF '# Guildhall LXC update. Installed only in a dedicated Guildhall guest.' "$target" ||
    fail "another program owns $target"
elif command -v update >/dev/null; then
  fail "there is already an update command in this guest"
fi

cd "${1:-/root/guildhall-update}" || fail "stage the archive and checksums.txt first"
file=guildhall_linux_amd64.tar.gz
# Copy to a private directory before checking so a concurrent upload cannot change the verified bytes.
work=$(mktemp -d /root/.guildhall.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
cp "$file" "$work/"
sum=$(awk -v f="$file" '$2 == f {print $1}' checksums.txt)
[[ $sum =~ ^[0-9a-f]{64}$ ]] || fail "need exactly one checksum for $file"
cd "$work"
echo "$sum  $file" | sha256sum --check --strict -
tar --no-same-owner --strip-components=1 -xzf "$file"
[[ -x ./install.sh && -f ./guildhall.service && -f ./update.sh ]] || fail "incomplete package"
version=$(./guildhall version)
[[ -n $version ]] || fail "could not read the new version"

if [[ -x $cmd ]]; then
  [[ -f /etc/guildhall/guildhall.env ]] || fail "missing settings"
  previous=$("$cmd" version)
  if [[ -f /usr/local/libexec/guildhall-install.sha256 ]] &&
     sha256sum --check --status /usr/local/libexec/guildhall-install.sha256 &&
     cmp -s ./guildhall /usr/local/libexec/guildhall && cmp -s ./guildhall.service /etc/systemd/system/guildhall.service &&
     cmp -s ./update.sh "$target" && "$cmd" healthcheck >/dev/null 2>&1; then
    echo "Guildhall $version is already running."
    exit
  fi
  backup=$(mktemp -d /root/guildhall-backup.XXXXXXXX)
  echo "Backing up Guildhall $previous in $backup before installing $version"
  "$cmd" backup >"$backup/data.tar.gz"
  tar -czf "$backup/settings.tar.gz" -C /etc guildhall
  tar -tzf "$backup/data.tar.gz" >/dev/null
  echo "Backup complete. Keep both files private."
  ./install.sh
else
  [[ ! -e $target && ! -e /etc/guildhall/guildhall.env ]] || fail "incomplete installation"
  [[ -z ${URL:-} || $URL == https://?* ]] || fail "the address must start with https://"
  ./install.sh ${URL:+"$URL"}
fi
install -m 0755 ./update.sh "$target.new"
mv -f "$target.new" "$target"
sha256sum ./install.sh >/usr/local/libexec/guildhall-install.sha256
