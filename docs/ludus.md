# Connect Ludus

Guildhall makes Ranges on one Ludus server (2.3.11 or later, any tier), through its API and as an admin user of its own. Nothing of Guildhall is installed there by hand.

From the machine Guildhall runs on, these must reach the Ludus server:

- **TCP 8080**, its API
- **UDP 51820**, the WireGuard tunnel into Ranges, which Guildhall opens itself

## Make an admin user for Guildhall

On the Ludus server, as a Ludus admin:

```bash
ludus users add --name guildhall --userid guildhall --email guildhall@example.com --admin
```

**You are no Ludus admin?** Ask one to run this and to give you the key and the certificate's fingerprint from the next section. Say what it is for: a machine account of Guildhall, with admin rights, that no person signs in with. Your own Ludus account stays as it is.

Press Enter when it asks for a password: Ludus makes a random one, and Guildhall needs none. It prints the user's API key. The ROOT key does not work, as Ludus takes it for user actions only.

**This user is Guildhall's alone.** The tunnel uses its WireGuard config. Never load that config anywhere else, and never give the key to a second Guildhall: two clients with one identity cut each other off.

There is nothing to grant. Guildhall gives this user access to each Range before its first deploy, and makes a Ludus user without admin rights for each person who launches one.

## Enter the URL and the key

The setup page asks for them after the first Admin is made. Later they are on the Admin page **Ludus**.

1. Enter the URL, such as `https://ludus.example.internal:8080`, and the key.
2. Guildhall shows the server's certificate before it sends the key. Run this on the Ludus server itself and compare all 32 pairs:

   ```bash
   openssl s_client -connect 127.0.0.1:8080 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256
   ```

3. Confirm it. Guildhall checks the version and the key and opens the tunnel. If something is wrong, the page says what and how to fix it.

From then on Guildhall talks to that certificate only. When it changes, Guildhall stops calling Ludus until an Admin compares the new one the same way. Expect that after a reinstall or a renewal. One that a public CA vouches for may be renewed freely.

You may skip this step. Guildhall then runs without Ludus, says what is missing, and launches no Range.

**From the environment instead.** `LUDUS_URL`, `LUDUS_API_KEY` and `LUDUS_WIREGUARD_ENDPOINT` win over the page, which then says so. An Admin still confirms the fingerprint, unless `LUDUS_TLS_FINGERPRINT` or `LUDUS_CA_FILE` names the certificate.

## Find templates, roles and collections

Open **Admin > Range Library**. Search **Images and templates** by name or filter by state, such as **Built** or **Not built**. Choose a row to read its details beside the list. Choose **Use in a Range** to start a draft with that template on its first VM. Check the guest settings in the Forge and run a Test run before publishing. Creating the draft starts no machines. **Jobs** shows what runs now, then what needs a look, then what is done, by day.

For **commando-vm-template**, check that the VM's **System** is **Windows**. An older draft may have Linux selected. That makes Ludus wait for SSH even after Windows starts. Change the selection, save the draft and start a new Test run.

In **Ansible**, check the global version and the designs that use it. A personal copy takes precedence for its owner. **Made outside Guildhall** in its details means Guildhall has no installation record for the item. A matching name in a Source does not identify the installed files. **All dependency versions** opens the original review and recovery list.

If a refresh fails, check the time of the last successful read. Open **Check Ludus**, verify access and retry before making changes.

## Add a VM template

If you want to try a practice lab with the included templates, choose **Check starter builds** beside an unbuilt template. The Forge lists the missing images and offers **Build now** for the ones Ludus can build. For a recipe managed outside Guildhall, open its name to see what its owner needs to do.

To bring your own template, start in **Admin > Range Library > Images and templates**.

1. Choose **Add template**. Select one Packer `.pkr.hcl` file or a ZIP, tar or tar.gz archive with one template and its supporting text files. Keep the upload and its contents under 50 MB. Leave out credentials, links and disk images.
2. Choose **Review template** and expand each file. Check the VM name, downloads, scripts and installer settings. A build can run code on the Ludus host. Choose **Approve template** only if you trust the files. Approval saves the version in Guildhall.
3. Choose **Install on Ludus** and confirm the build. It can take time and use considerable storage. Open **Jobs** to follow progress. If the image stays unbuilt, check the build on Ludus before trying again.
4. Once the image is **Built**, choose **Use in a Range**. To use it in an existing draft, open **Forge > Ranges** and change the VM's template.

If the name is already taken, inspect the existing entry. Guildhall will not overwrite another owner's template on upload.

## Add a Galaxy release

An Admin can install a role or collection before creating a Course or Range.

1. Open **Admin > Range Library > Ansible > Add role or collection**. Choose the kind and enter the full Galaxy name and an exact version, such as `1.2.3`.
2. Choose **Review release**. Follow the link to read the files. Check the dependencies and affected designs. This code can run with access to host credentials. Guildhall only adds a new global copy and refuses releases that would fetch extra dependencies.
3. Choose **Approve and install**. Guildhall checks the release again, then shows the global version Ludus reports. If the review expires or anything changes, review it again. If installation fails, refresh Ansible before retrying. A copy may already exist. Check **Records > Audit** for the outcome.
4. Choose **Use in a Range**. Open or create a Range design in the Forge, choose a VM and find **Add configuration**. Add a role to configure that VM or a collection to supply plugins and roles for the whole design. Save the project and follow the usual Test run and review steps.

The version is a receipt. Ludus does not report a checksum for the installed files. Check for personal copies before relying on a global version.

## Browse Sources

Once connected, an Admin can open **Admin > Range Library > Sources**, also linked from **Forge > Ranges > Browse Ludus Sources**. Select a Source to see its blueprints, templates, roles and collections, their dependencies and any installation status Ludus reports.

![Ludus Sources and the dependencies of a selected blueprint](assets/sources.webp)

*Check which dependencies Ludus already has before choosing a design.*

A Source can record an install that Guildhall cannot see, or miss a copy installed elsewhere. Start with the status beside each requirement. Open its name for details. Expand **Source history** for the catalog’s own record. Check the owner, server and scope if they disagree. A Source record alone cannot tell you whether the image is built. Where available, **Review on Galaxy** fills in the release for you to check. **Upload template files** lets you review a copy you obtained from the author. Neither action changes the Source.

Guildhall’s catalog is read-only. Choose where you want to use the [optional GOAD library](../courses/README.md).

- **Teach in Guildhall.** In **Forge → Courses → Bring in files → Link a Git repository**, enter `https://github.com/Bochlab/guildhall` and the full commit ID you reviewed. A revision with the library brings in 20 Courses and seven Range designs as drafts. Review dependencies and approve the designs before publishing Courses that use them. Use **Pull** to refresh a linked branch.
- **Use the seven designs directly in Ludus.** Choose a reviewed release tag containing [source.yml](../source.yml). In an interactive terminal, replace `TAG` below with that tag. Review the designs and dependencies in the picker before installing. The [Ludus CLI](https://docs.ludus.cloud/docs/using-ludus/sources/) can select everything when run without a terminal.

```sh
ludus source add https://github.com/Bochlab/guildhall --ref TAG
```

Working offline or with an untagged checkout? [Build the two archives](../courses/README.md#prepare-the-designs) and use the one for your destination. Installing assets in Ludus leaves Course publication and Range approval in Guildhall unchanged.

## If the tunnel does not come up

The Admin page Ludus says so. Either UDP 51820 is blocked on the way, or the address Ludus puts into WireGuard configs cannot be reached from here, as when Ludus is behind NAT or a VPN. For the second, set the address that works from here as **WireGuard address** on that page.

## Keep Ranges off your own networks

Every Range is a `10.N.0.0/16`. If your LAN, Docker or Kubernetes use addresses in `10.0.0.0/8`, list those networks in `GUILDHALL_RESERVED_NETWORKS`: Guildhall then gives no Range a number that overlaps one.

## Replace the key

> **Before rotating the key.** The old key stops working immediately. The grader also uses it for VM logins. Existing Ranges need a new launch before they can be graded again.

On the Ludus server, run:

```bash
ludus users apikey --user guildhall
```

Enter the new key in **Admin > Ludus**. Guildhall needs no restart.

Guildhall encrypts the key and never displays or logs it. The encryption key lives in `secret.key` in the data folder, or in `GUILDHALL_SECRET_KEY` if configured.

A database copy alone does not reveal the key. Protect the data folder, full backups and root access as carefully as Ludus admin access.

## Keys for staff

An Admin can show the key of their own Ludus user on their Profile, to work with the `ludus` CLI or the Ludus MCP server. Instructors can only when an Admin turns on **Instructors may have a Ludus key** in Settings. A key works in Ludus itself, past Guildhall's limits, and an account that asked for one can no longer sit an Exam with a Range Unit.

When someone is disabled, loses the role, or the setting is turned off, Guildhall has Ludus make another key within minutes, which nobody sees, so the shown one ends. It cannot take back a WireGuard config someone downloaded: that reaches their Ranges until you delete their Ludus user on People. The key of a Ludus user you linked is not Guildhall's to end.

Staff who work in Ludus often can [sign in to it](single-sign-on.md#ludus-for-staff) with the provider they use for Guildhall.

## Move to another server

Destroy Guildhall's Ranges first: another server is refused while there are any, as Guildhall would lose track of them. The same server under another name or address is recognised.

On the new server, people get new Ludus users at their next launch, and the roles and templates are installed again.

## A lost or reinstalled Ludus server

If the old server is gone for good, there is nothing left to destroy the Ranges on. A Ludus reinstalled at the same address counts as gone too: it has none of the Ranges.

1. On the Admin page Ludus press **Replace the key or server**, or **Connect this server** when Guildhall already found another one at the address. Enter the new server's URL and key.
2. Guildhall says how many Ranges, and Submits waiting for a grade, are on the old server. If a Ludus server still answers at the old address, go back and destroy the Ranges there. Given up, they keep running, and Guildhall can no longer remove them.
3. Type `the old server is gone` and confirm.

Guildhall forgets those Ranges without asking any Ludus and gives waiting Exam Submits back. The [audit](records.md#the-audit) keeps one `ludus.old_server_gone`, and one `range.server_gone` for each Range.
