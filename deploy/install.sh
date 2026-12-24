#!/bin/sh
# Installs Guildhall on a Linux machine with systemd, or upgrades it, from the unpacked release archive this file is in:
#   ./install.sh [https://guildhall.example.com:8080]
# The address is the one people will open; without it, it is this machine's first IPv4 address. It counts only at the first
# install: after that it is in /etc/guildhall/guildhall.env.
#   ./install.sh remove
# removes the program and keeps the settings and the data. It needs no network.
set -eu
etc=/etc/guildhall data=/var/lib/guildhall program=/usr/local/libexec/guildhall command=/usr/local/bin/guildhall
unit=/etc/systemd/system/guildhall.service

fail() { echo "install.sh: $*" >&2; exit 1; }
[ "$(id -u)" = 0 ] || fail "run it as root"
[ -d /run/systemd/system ] || fail "this machine does not run systemd"

if [ "${1:-}" = remove ]; then
  systemctl disable --now guildhall.service || true
  rm -f "$program" "$command" "$unit"
  systemctl daemon-reload
  echo "Guildhall is removed. Its settings and data are still here. To delete them for good:"
  echo "  rm -r $etc $data && userdel guildhall"
  exit
fi

cd "$(dirname "$0")"
version=$(./guildhall version) || fail "the program beside this file does not run here: is the archive for this processor ($(uname -m))?"

id guildhall >/dev/null 2>&1 || useradd --system --user-group --home-dir "$data" --no-create-home --shell /usr/sbin/nologin guildhall
install -d -m 0750 -g guildhall "$etc"

if [ ! -e "$etc/guildhall.env" ]; then
  url=${1:-}
  if [ -z "$url" ]; then
    ip=$(hostname -I | tr ' ' '\n' | grep -m1 -F .) || fail "this machine has no IPv4 address: name the address people will open, such as https://guildhall.example.com:8080"
    url=https://$ip:8080
  fi
  case $url in https://?*) ;; *) fail "the address must start with https://, not $url" ;; esac
  (umask 077 && cat >"$etc/guildhall.env") <<EOF
# Guildhall's settings. After a change: systemctl restart guildhall
# Every setting is in https://github.com/Bochlab/guildhall/blob/main/.env.example
GUILDHALL_URL=$url
GUILDHALL_TLS_CERT=$etc/cert.pem
GUILDHALL_TLS_KEY=$etc/key.pem
EOF
fi

# A certificate of its own, unless there is one or a proxy does HTTPS.
url=$(sed -n 's/^GUILDHALL_URL=//p' "$etc/guildhall.env")
if [ ! -e "$etc/cert.pem" ] && grep -qx "GUILDHALL_TLS_CERT=$etc/cert.pem" "$etc/guildhall.env"; then
  command -v openssl >/dev/null || fail "openssl is missing. Install it, or put a certificate into $etc/cert.pem and its key into $etc/key.pem"
  host=${url#https://} host=${host%%/*}
  case $host in
  \[*) host=${host#[} host=${host%%]*} name=IP ;;
  *) host=${host%:*}; case $host in *[!0-9.]*) name=DNS ;; *) name=IP ;; esac ;;
  esac
  (umask 077 && openssl req -x509 -newkey rsa:2048 -nodes -days 825 -subj /CN=Guildhall \
    -addext "subjectAltName=$name:$host" -keyout "$etc/key.pem" -out "$etc/cert.pem" 2>/dev/null) ||
    fail "openssl made no certificate for $host"
  chgrp guildhall "$etc/key.pem"
  chmod 0640 "$etc/key.pem"
  chmod 0644 "$etc/cert.pem"
fi

install -d /usr/local/libexec /usr/local/bin
# One command to a line: after a failed first half of "a && b" the script would go on.
install -m 0755 guildhall "$program.new"
mv -f "$program.new" "$program"
install -m 0644 guildhall.service "$unit"
cat >"$command.new" <<EOF
#!/bin/sh
# Runs Guildhall's commands, as root. Those about this installation run as its user and with its service's settings and no
# others: the program reads them as systemd does, from a file that only root may open.
case \${1:---help} in
setup-token | reset-link | backup | restore | healthcheck)
  umask 077
  cd /
  exec env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin GUILDHALL_DATA_DIR=$data GUILDHALL_SETTINGS_FD=3 \\
    runuser -u guildhall -- $program "\$@" 3<$etc/guildhall.env ;;
*) exec $program "\${@:---help}" ;;
esac
EOF
chmod 0755 "$command.new"
mv -f "$command.new" "$command"

systemctl daemon-reload
systemctl enable --quiet guildhall.service
systemctl restart guildhall.service
for _ in $(seq 75); do
  if "$command" healthcheck >/dev/null 2>&1; then
    echo "Guildhall $version runs at $url"
    if "$command" setup-token >/dev/null 2>&1; then
      echo "Open that page to make the first Admin. It asks for the token that this prints, as root: $command setup-token"
    fi
    exit
  fi
  sleep 2
done
journalctl -u guildhall.service -n 20 --no-pager >&2 || true
fail "Guildhall $version did not become ready; its log is above"
