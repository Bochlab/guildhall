# Guildhall on Linux

Before installation or an update, [verify the release files and image](../SECURITY.md#check-what-you-downloaded). Use the verified copies in place of the download commands below. Keep the existing installation if verification fails.

One program and a systemd service, for a machine with systemd on amd64 or arm64. You can [connect Ludus](ludus.md) during setup or later.

## Install

You need two files of a release: `guildhall_linux_amd64.tar.gz` (or `arm64`), and `checksums.txt` to check it with.

```bash
base=https://github.com/Bochlab/guildhall/releases/latest/download
curl -fsSLO $base/guildhall_linux_amd64.tar.gz && curl -fsSLO $base/checksums.txt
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

## Finish setup

1. **Admin**. Open Guildhall and enter the setup token. Choose your email, password and publishing policy (self-publishing or required peer review).
2. **Ludus**. Enter the [Ludus URL and key](ludus.md) or choose **Skip for now**.
3. **Courses**. Select [starter Courses](authoring.md#ready-made-courses) and press **Publish selected**. Confirm to share them with everyone who signs in. **File permissions** works without Ludus.
4. Press **Go to Guildhall** to finish. You can skip publishing and come back later in **Forge > Courses > Ready-made**.

Lost the Admin password? [Make a reset link](troubleshooting.md#someone-forgot-their-password).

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
