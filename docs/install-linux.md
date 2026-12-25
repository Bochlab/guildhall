# Guildhall on Linux

One program and a systemd service, for a machine with systemd on amd64 or arm64. Before it, [make a Ludus admin user](ludus.md).

## Install

You need two files of a release: `guildhall_linux_amd64.tar.gz` (or `arm64`), and `checksums.txt` to check it with.

**After the first public release**, fetch both files from a release you trust.

```bash
base=https://github.com/Bochlab/guildhall/releases/latest/download
curl -fsSLO $base/guildhall_linux_amd64.tar.gz && curl -fsSLO $base/checksums.txt
```

**For a development build**, use a machine with Docker and Helm. Each build needs a new output folder. Use the files from that folder together.

```bash
git clone https://github.com/Bochlab/guildhall && cd guildhall
version="v0.0.0-dev.g$(git rev-parse --short HEAD)"
mkdir -p dist
scripts/package.sh "$version" "dist/$version"
```

To know that a release file comes from this repository, [check its signature](../SECURITY.md#check-what-you-downloaded) too.

Then, in the folder with both files on the machine that is to run Guildhall:

```bash
sha256sum -c --ignore-missing checksums.txt   # it must say OK: install.sh runs as root
tar xzf guildhall_linux_amd64.tar.gz && cd guildhall-*-linux-amd64
sudo ./install.sh https://guildhall.example.com:8080
sudo /usr/local/bin/guildhall setup-token
```

The address is the one people will open; without it, it is this machine's first IPv4 address. `install.sh` itself needs no network, so you can carry the archive to a machine without one.

Open the address, enter the token, choose the first Admin's email and password, and say whether you work alone or as a team. Enter [the Ludus URL and key](ludus.md) or skip that step for now. The last page offers [the Courses that come with Guildhall](authoring.md#ready-made-courses): **Publish** makes those that are ready available to everyone, and **File permissions** needs no Ludus. If that password is ever lost, [`reset-link`](troubleshooting.md#someone-forgot-their-password) makes a link for a new one.

| What | Where |
|---|---|
| Settings, all of them in [`.env.example`](../.env.example) | `/etc/guildhall/guildhall.env`; then `systemctl restart guildhall` |
| Certificate: `install.sh` makes one, which browsers warn about once | replace `cert.pem` and `key.pem` in `/etc/guildhall` (readable by the group `guildhall`). Guildhall uses the new pair within a minute |
| Data: the SQLite file and Guildhall's keys | `/var/lib/guildhall` |
| Log | `journalctl -u guildhall` |

Behind a proxy, leave `GUILDHALL_TLS_CERT` and `GUILDHALL_TLS_KEY` empty and set [`GUILDHALL_TRUSTED_PROXIES`](proxy.md). Open TCP 8080 and 8444 in the machine's firewall, behind a proxy [for the proxy alone](proxy.md#without-docker).

The service runs as the user `guildhall` without any privilege, also with SELinux enforcing, sees the file system read-only, and writes to its data folder alone.

## Back up, restore, upgrade, remove

As root, with `/usr/local/bin` in the `PATH`:

```bash
(umask 077 && guildhall backup > guildhall-backup.tar.gz)
```

Copy `/etc/guildhall` too. To restore, install on a machine without Guildhall, and then:

```bash
systemctl stop guildhall && rm -r /var/lib/guildhall/*
guildhall restore < guildhall-backup.tar.gz && systemctl start guildhall
```

What a backup holds, what a restore undoes and how to go back to an older release is in [The database](database.md).

To upgrade, back up, check and unpack the new archive as above, and run its `./install.sh` without an address.

To go back after a failed upgrade, run `systemctl stop guildhall && rm -r /var/lib/guildhall/*` and the old archive's `./install.sh`, then restore that backup as above. An older release [never runs on a newer database](database.md#go-back-to-an-older-release), so with Postgres give it an empty one too.

`./install.sh remove` removes the program and keeps the settings and the data. It prints the command that deletes those.
