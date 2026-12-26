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

## Browse Sources

Once connected, an Admin can open **Admin > Ludus > Sources**, also linked from **Forge > Ranges > Browse Ludus Sources**. Select a Source to see its blueprints, templates, roles and collections, their dependencies and any installation status Ludus reports.

Register and install Source assets in Ludus. Guildhall’s catalog is read-only. To publish a Guildhall-managed Range design, use **Forge > Ranges > Bring in files** with the [design project, roles and templates](authoring.md#the-files) it needs. Review the exact dependencies and approve the design in Forge before assigning it or publishing a Course that uses it.

## If the tunnel does not come up

The Admin page Ludus says so. Either UDP 51820 is blocked on the way, or the address Ludus puts into WireGuard configs cannot be reached from here, as when Ludus is behind NAT or a VPN. For the second, set the address that works from here as **WireGuard address** on that page.

## Keep Ranges off your own networks

Every Range is a `10.N.0.0/16`. If your LAN, Docker or Kubernetes use addresses in `10.0.0.0/8`, list those networks in `GUILDHALL_RESERVED_NETWORKS`: Guildhall then gives no Range a number that overlaps one.

## Replace the key

`ludus users apikey --user guildhall` on the Ludus server makes a new key and ends the old one at once. Enter the new one on the Admin page Ludus. Guildhall needs no restart.

The key is stored encrypted and never shown or logged. What it is encrypted with is `secret.key` in Guildhall's data, or `GUILDHALL_SECRET_KEY` when you set that. So a copy of the database alone does not give the key away. Anyone with the data folder too, or a whole backup, or root on the machine, has it, and is then an admin of your Ludus server. The logins of Guildhall's grader on the VMs come from the same key: when it changes, Ranges launched before can no longer be graded and need a new launch.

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
