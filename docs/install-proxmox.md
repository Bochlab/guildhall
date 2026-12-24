# Guildhall on Proxmox VE

A script makes one unprivileged Debian 13 container with one core, 1 GB of memory and a 4 GB disk, and installs [Guildhall for Linux](install-linux.md) in it. Before it, [make a Ludus admin user](ludus.md).

Use another Proxmox host than the Ludus server's: Ludus manages its own.

## Install

You need three files of a release: `proxmox.sh`, `guildhall_linux_amd64.tar.gz`, and `checksums.txt` to check them with.

**Fetch them:**

```bash
base=https://github.com/Bochlab/guildhall/releases/latest/download
for f in proxmox.sh guildhall_linux_amd64.tar.gz checksums.txt; do curl -fsSLO $base/$f; done
```

**Or make them yourself**, until v0.1.0 is out or with a change of your own, on any machine with Docker and Helm. They land in `dist`:

```bash
git clone https://github.com/Bochlab/guildhall && cd guildhall
scripts/package.sh v0.1.0 dist
```

Then, as root on the Proxmox host, in the folder with the three files:

```bash
sha256sum -c --ignore-missing checksums.txt   # it must say OK twice: the script runs as root
bash proxmox.sh guildhall_linux_amd64.tar.gz
```

It prints the container's number and address. With `105` as the number, show the setup token:

```bash
pct exec 105 -- /usr/local/bin/guildhall setup-token
```

Open the address, enter the token, and choose the first Admin's email and password. Enter [the Ludus URL and key](ludus.md) or skip that step for now. In the empty Forge, choose **Add starter content** and preview **File permissions** without Ludus, or [import your own content](authoring.md#the-files). If that password is ever lost, [`reset-link`](troubleshooting.md#someone-forgot-their-password) makes a link for a new one.

The address comes from DHCP and is in Guildhall's settings, so give the container a fixed one. Set what you need in front of `bash`:

- `NET=name=eth0,bridge=vmbr0,ip=192.0.2.10/24,gw=192.0.2.1` for a fixed address, another bridge, or a VLAN (`,tag=20`)
- `URL=https://guildhall.example.com:8080` for a name
- `STORAGE=local-zfs` for where the disk goes

The script downloads the Debian 13 template from Proxmox if the host has none.

## Back up, upgrade, remove

Back up the container with Proxmox, or Guildhall alone as [on Linux](install-linux.md#back-up-restore-upgrade-remove), inside `pct enter 105`.

To upgrade, get the new release's three files, check them as above, and name the container:

```bash
bash proxmox.sh guildhall_linux_amd64.tar.gz 105
```

`pct destroy 105 --force --purge` deletes the container with its data.
