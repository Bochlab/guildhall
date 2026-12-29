# Guildhall on Proxmox VE

Before installation or an update, [verify the release files and image](../SECURITY.md#check-what-you-downloaded). For a verified installation, go directly to [Install from files](#install-from-files) and use the verified copies instead of downloading them again. The quick-install wizard is outside the signed release files. Keep the existing installation if verification fails.

One command makes an unprivileged Debian 13 container with [Guildhall for Linux](install-linux.md) in it. To launch Ranges, [make a Ludus admin user](ludus.md).

Use another Proxmox host than the Ludus server's: Ludus manages its own.

## Quick install

In Proxmox, open **Node > Shell** and run this as root:

```sh
bash -c "$(curl -fsSL https://raw.githubusercontent.com/Bochlab/guildhall/v0.2.0/deploy/proxmox/launch.sh)"
```

It runs [Guildhall's own scripts](../deploy/proxmox) in the wizard of [Community Scripts](https://community-scripts.org), so the wizard shows an **Unofficial Source** notice. Check that it names `Bochlab/guildhall`, then choose **Continue**. The first time, the wizard also asks to send Community Scripts data about the installation. **No** works just as well. Whatever you answer, it asks their website for notices about the script, here and at each update.

- **Default Install** takes one core, 1 GB of memory, a 4 GB disk and an address from DHCP on `vmbr0`. With several storage pools, it asks for one.
- **Advanced Install** lets you choose these, such as a fixed address or a VLAN.

The download is compared with the release's checksum list, which finds a damaged file. To check who made it, [check the signature](../SECURITY.md#check-what-you-downloaded) and [install from files](#install-from-files).

### Finish setup

1. The wizard ends with Guildhall’s address and a command to show the setup token. Run the command on the Proxmox host.
2. Open the address. The browser warns once, as Guildhall made its own certificate. Enter the token, choose the first Admin’s email and password, and choose self-publishing or required peer review.
3. Enter [the Ludus URL and key](ludus.md) or choose **Skip for now**. On **Your first Courses**, select the Courses to publish or press **Go to Guildhall** and return later to [Forge > Library > Ready-made](authoring.md#ready-made-courses). **File permissions** needs no Ludus.

The address is in Guildhall's settings, so give the container a fixed one in your router. To use a name, change `GUILDHALL_URL` in `/etc/guildhall/guildhall.env`, [put in a certificate for it](install-linux.md#install), and run `systemctl restart guildhall`.

### Update

As root in the container's console:

```sh
update
```

It takes the newest full release. Before it changes anything, it saves the data and the settings in `/root/guildhall-backup.*`. Both files hold secrets, so move them to protected storage. If the new version fails, follow [the recovery guide](database.md#go-back-to-an-older-release).

## Install from files

Use this without internet access on the container, or for a build of your own. A script makes the same container from files that you check first. Its containers are updated from files too.

You need three files of a release: `proxmox.sh`, `guildhall_linux_amd64.tar.gz`, and `checksums.txt` to check them with.

Fetch them from the release. The checksum list checks the transfer. It must come from a trusted source too, so [check the signature](../SECURITY.md#check-what-you-downloaded) of the files.

```bash
base=https://github.com/Bochlab/guildhall/releases/latest/download
for f in proxmox.sh guildhall_linux_amd64.tar.gz checksums.txt; do curl -fsSLO $base/$f; done
```

For a build of your own, `scripts/package.sh` in a checkout makes the same three files.

Then, as root on the Proxmox host, in the folder with the three files:

```bash
sha256sum -c --ignore-missing checksums.txt   # it must say OK twice: the script runs as root
bash proxmox.sh guildhall_linux_amd64.tar.gz
```

It prints the container's number and address. With `105` as the number, show the setup token:

```bash
pct exec 105 -- /usr/local/bin/guildhall setup-token
```

Open the address, enter the token, choose the first Admin's email and password, and choose self-publishing or required peer review. Enter [the Ludus URL and key](ludus.md) or skip that step for now. Choose from [the Courses that come with Guildhall](authoring.md#ready-made-courses) and press **Publish selected**. Confirm to make them available to everyone who signs in. **File permissions** needs no Ludus. Press **Go to Guildhall** to finish or skip this step. If that password is ever lost, [`reset-link`](troubleshooting.md#someone-forgot-their-password) makes a link for a new one.

The address comes from DHCP and is in Guildhall's settings, so give the container a fixed one. Set what you need in front of `bash`:

- `NET=name=eth0,bridge=vmbr0,ip=192.0.2.10/24,gw=192.0.2.1` for a fixed address, another bridge, or a VLAN (`,tag=20`)
- `URL=https://guildhall.example.com:8080` for a name
- `STORAGE=local-zfs` for where the disk goes

The script downloads the Debian 13 template from Proxmox if the host has none. If it stops before Guildhall is ready, also by Ctrl-C, it names the container it made and the command that deletes it. Delete it and start again: only a container with Guildhall in it can be upgraded.

## Back up, upgrade from files, remove

Back up the container with Proxmox, or Guildhall alone as [on Linux](install-linux.md#back-up-restore-upgrade-remove), inside `pct enter 105`. A container that Proxmox restores keeps the address in its settings, so give it the old one's IP address and never run both.

To upgrade from the host, use the same three files from the new build, check them as above and name the running container. This also installs the guest command on a container that lacks it. Replace `105` with the ID of your dedicated Guildhall container. Omitting the ID creates a new container.

```bash
bash proxmox.sh guildhall_linux_amd64.tar.gz 105
```

For repeatable tests, stage the exact build in the guest and run **update** there. On the Proxmox host, from the folder with the verified files, run

```bash
pct exec 105 -- install -d -m 0700 /root/guildhall-update
pct push 105 guildhall_linux_amd64.tar.gz /root/guildhall-update/guildhall_linux_amd64.tar.gz
pct push 105 checksums.txt /root/guildhall-update/checksums.txt
pct exec 105 -- /usr/local/sbin/update
pct exec 105 -- /usr/local/bin/guildhall version
pct exec 105 -- /usr/local/bin/guildhall healthcheck
```

Inside the guest as root, `update` reads the same folder. You can give it another trusted folder as its only argument. It installs the staged version, even an older one. Check your target before updating. An unchanged, healthy build skips the restart. Nothing is fetched from GitHub. Keep the staged files private and replace both together for each build.

Before a change, the updater saves a Guildhall backup and a copy of `/etc/guildhall` together under `/root/guildhall-backup.*`. The two archives contain secrets. Move them to protected storage, check free disk space before updating again and follow [the recovery guide](database.md#go-back-to-an-older-release) if the new version fails. No second instance should connect to the same Ludus account.

`pct destroy 105 --force --purge` deletes the container with its data.

### Recovery

A failed first install leaves its container for you to look at. Read the service log, correct the problem and create a fresh one. Check the ID and the contents before removing anything. Keep a guest with existing data for recovery.

For a rollback, stop Guildhall and protect the current state. Follow [the Linux restore procedure](install-linux.md#back-up-restore-upgrade-remove) with the previous binary and an empty database. Restore the matching settings archive as root with `tar -xzf settings.tar.gz -C /etc` before restoring `data.tar.gz`. Keep the original instance stopped until only one copy has access to Ludus.
