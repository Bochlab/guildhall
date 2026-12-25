# The Proxmox VE wizard

[One command](../../docs/install-proxmox.md#quick-install) makes a container with Guildhall in it. It uses the wizard of [Community Scripts](https://github.com/community-scripts/core), but these scripts are Guildhall's own and not in their catalog.

| File | What it does |
| --- | --- |
| [launch.sh](launch.sh) | The command. It names these scripts and the wizard's revision they were tested with |
| [ct/guildhall.sh](ct/guildhall.sh) | The container's size, and `update` inside it |
| [install/guildhall-install.sh](install/guildhall-install.sh) | Downloads the release, compares its checksum and runs its `install.sh` |
| [json/guildhall.json](json/guildhall.json) | What a catalog would show |

They follow the Community Scripts templates, whose [licence](LICENSE) holds for them. `../proxmox.sh` is the other way: it installs files that you bring, needs no network in the container, and stands on its own.

## After a change

`scripts/test.sh lint` and `scripts/test.sh go ./deploy` check the scripts without a Proxmox host. Then try them on a real one, before the branch is merged. Serve this folder from your machine, and as root on the host run:

```sh
export COMMUNITY_SCRIPTS_URL=http://192.0.2.10:8099 var_hostname=guildhall-test
bash -c "$(curl -fsSL $COMMUNITY_SCRIPTS_URL/launch.sh)"
```

`var_appversion=v1.2.3` installs that release instead of the newest one; set it for unattended installs.

Walk through Default Install and Advanced Install. In the container, sign in, then run `echo 0.0.1 >/root/.guildhall` and `GH_INCLUDE_PRERELEASE=1 update`: it must install the release again and keep the account. Restart the container, look again, and delete it with `pct destroy`.

A container's `update` always reads these scripts from the address that made it. So keep `ct/guildhall.sh` working with containers made before.
