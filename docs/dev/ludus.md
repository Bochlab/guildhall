# What Ludus does

What Ludus and its VMs do that its own documentation does not say. Add what you learn. How Guildhall uses it is in [Ranges and Ludus](ranges.md).

Seen on 2.3.11, mostly on the Community tier, and in its source at that tag. Guildhall needs nothing of a paid tier: quotas, Range WireGuard servers and auto-shutdown are Enterprise.

## Acting for a person

- The API is REST on port 8080 with `X-API-KEY`. An admin key with `?userID=` acts as that user, and with `?rangeID=` too Ludus checks that user's own access and answers 403 otherwise. An admin key with only `?rangeID=` reaches any Range.
- `POST /ranges/create` ignores `?userID=`: the owner is the `userID` list in the body. A non-admin key can create a Range owned by anyone or nobody, and then cannot read or remove it.
- `POST /user` takes 10 to 13 seconds.
- **`GET /user/apikey` makes a new key** and the old one stops at once, so it is not a read.
- A call without a key answers 401 in JSON, by which a Ludus server is told from another one before any key is sent. The ROOT key gets 403 from `GET /api/v2/` but 200 with `isAdmin` from `GET /user`, so `isAdmin` alone does not show that a key is usable.
- Only an admin sees who holds a Range (`GET /ranges/{rangeID}/users`, `null` for nobody).
- The API serves the Proxmox node's certificate, which the server's own CA issued.

## Users and Ranges

- Every user needs an email of its own, and gets a default Range, which stays when the user is deleted.
- The email is set when a user is made (`POST /user`) and no admin key can change it afterwards. A user's own record is at `/api/collections/users/records`, and answers `validation_values_mismatch` to another email.
- **Single sign-on at Ludus** goes by email the first time, then by the provider's number for the person. Tried with Keycloak: a user with that email signs in, a stranger and an email the provider has not verified get 403, and another identity with an email that signed in before gets 400. It works on Community through the API; the page with the button is part of Pro and Enterprise.
- A Ludus web login lasts 7 days. A new API key or a person disabled at the provider does not end it; deleting the Ludus user does.
- Range N is `10.N.0.0/16`. N is the lowest free number, used again after a delete. A number that is taken answers 409.
- `POST /range/deploy` answers 400 for a template that is not built. A router with one Linux VM takes about 4 minutes, one with a Windows Server 6 to 9, and a domain controller about 18.
- `DELETE /range` goes on after the client left: read `GET /range` until it answers 404. A forced one sometimes answers 500 "pool is not empty" and works some seconds later.
- **A delete does not stop a running deploy.** Sent as a deploy began, it answered 200, and the deploy then made a router VM that belonged to no Range or pool. `POST /range/abort` first sets the state `ABORTED`, then ends the deploy's processes, within 15 seconds, and leaves the VMs made so far for the delete. With no process to end it answers 500 "no ansible process found".
- `GET /range/logs?cursor=N` gives the lines after N. **The log prints every VM's `role_vars`**, seeded flags and the grader's credentials among them. The cursor counts lines, and the last line may come half written. A log is 75 to 500 KB, and names each part as `PLAY [Configure primary DC] ***`, in the same order on every Range.
- `ram_gb` has to be a whole number, though the schema allows a fraction.
- `ludus range rm` destroys the VMs. `ludus range rm-range` deletes the Range and its Proxmox pool.
- A Range number above 154 gives the router an address that does not exist, and the deploy hangs for 15 minutes.
- Windows hostnames are compared by their first 15 characters, after `{{ range_id }}` was filled in.
- Several deploys started at the same moment can fail at the router clone: two of them pick the same free VM number, and Proxmox refuses the second with "unable to create VM 126: config file already exists". One of five failed so on a real server when a Simulation prepared five Ranges at once, and all five deployed the next time. Deploying that seat again is the repair.
- After a snapshot rollback every VM is stopped, but Ludus says it is on: `PUT /range/poweron` with `{"machines": ["all"]}`. Its `poweredOn` is late after every power change. Two reads of one Range at the same moment can find a VM off that is on, so Guildhall reads a Range one at a time.
- A snapshot of a whole Range without RAM takes 4 to 9 seconds and some megabytes. After a rollback and a start, SSH answers in about 30 seconds and WinRM in a minute, on Windows 11 sometimes after 5.
- Port 8081 serves only users and the creation and deletion of Ranges. Everything else is on 8080.

## Every call saves the whole user

Before it does anything else, each call reads the record of the user it is for (the `userID` in the query, else the key's own), sets when they were last active, and saves the **whole** record, the list of their Ranges included (`updateLastActiveTimeAndLog`, 2.3.11). Two calls at once can undo each other:

- **A Range deleted between the read and the save is written back.** From then on Ludus answers 500 "Error saving user: ranges: Failed to find all relation records" to everything that user asks, and only a repair on the server ends it. An admin whose key all calls use is then locked out as a whole.
- **Access given between the two is lost**, without an error: the grader does not reach that Range.

`POST /ranges/assign` and `DELETE /ranges/revoke` save the user once more when their playbook fails, as they read them at the start.

So Guildhall lets whatever changes the Ranges of a user run alone, beside no call that saves the same user ([record.go](../../internal/ludus/record.go)): a create, an assign, a revoke and a delete. To keep that to a second or two, a Range ends in three steps: `DELETE /range/{rangeID}/vms` removes the VMs, for minutes and beside everything else, then the grader's access is taken away, which without a router runs no playbook, and then `DELETE /range` has nothing left to do but the record. The owner's own record and the admin key's are both affected. Another program with the same key is outside all this: give Guildhall a Ludus user of its own. The fake Ludus saves users the same way once a test calls `SlowSaves`. How to repair a record is in [Troubleshooting](../troubleshooting.md#ludus-answers-every-call-with-error-saving-user).

## The WireGuard tunnel

- The server is `198.51.100.1` on UDP 51820, and a user is `198.51.100.<userNumber>`. **The Range router's firewall is the only gate**, and only a grant (`POST /ranges/assign/{userID}/{rangeID}`) opens it, for an admin too. A grant before the first deploy is applied by the deploy, and every later deploy applies it again. A repeated grant or revoke answers 409.
- `GET /user/wireguard` lists only the networks the user reaches at that moment. That is a route list on the client's side, so a tunnel that sets its own needs no new config. Its endpoint is the server's own address, which can be wrong behind NAT.
- A range config can let a Range open connections to WireGuard clients, so Guildhall's side has to drop them.
- **One identity serves one process.** Two of them on one key cut each other off every 15 seconds or so. Do not use the WireGuard config of Guildhall's Ludus user on a laptop.
- A dial that times out can mean no grant, a blocked port or a dead tunnel. The last handshake tells them apart: none ever, UDP or the address is wrong; older than 180 seconds, the tunnel is down; fresh, look at the grant or the VM. A fresh one is no proof, as an idle device makes one only every two minutes.
- WireGuard waits 15 seconds before a new handshake, so a dial needs more than that to outlive a restart of the server.
- A redeploy of a running Range ends its open connections.

## The console

- `GET /vm/console/ticket?VMID=<proxmoxID>` works as the user named, and answers 404 for a VM outside their Ranges. The ticket is good for one WebSocket (`/vm/console/view?ticket=`, raw VNC), the one path that needs no API key.
- There is no clipboard: Proxmox can offer one, but Ludus does not turn it on. So Guildhall opens the Workstation by [remote desktop](ranges.md#access-to-a-range), and this screen only while that does not answer.

## Template reviews

The Admin upload accepts a Packer file or an archive through the existing bounded archive reader. The Forge checks the Packer name and paths. Review shows the files from the same archive format used for installation. A single-use approval binds the Admin, upload bytes, Ludus server, address and certificate for 15 minutes. Recheck access, name availability, storage and trust before saving the approved dependency. The separate install confirmation uses the existing dependency checks, upload without force and build path. The audit records the approved digest. Never log the files or review token.

Ludus 2.3.11 combines visible Packer recipes with Proxmox QEMU templates by name. A VM template may have no readable recipe. Keep the Source's reported state separate from what the service identity sees. Source links prefill a review, and never authorize an install. A catalog sync could change the content behind a name.

## Sources, roles and collections

Standalone Galaxy installation uses the Community API in Ludus 2.3.11. The Admin reviews an exact release. A single-use confirmation lasts 15 minutes and belongs to that Admin. Under the same name claim as publication and repair, Guildhall checks the package, server, affected designs and Admin access again. Existing copies and additional downloads block the change. Ludus has no switch here to suppress dependency installation.

For roles, Guildhall resolves the Galaxy repository and prepares a deterministic tar from its GitHub tag. The upload includes a matching `meta/version.yml` for Ludus to record. For collections, Guildhall checks the Galaxy artifact digest and asks Ludus to download the exact version through `POST /ansible/collection`. Neither installation uses force. Only a matching global receipt from `GET /ansible` completes the install. It cannot verify installed bytes. Audit records the digest and outcome. A Galaxy dependency's archive holds its reviewed digest so repairs and Test run restores can reject changed packages.

The Range Library reads the Community routes `GET /templates`, `GET /templates/status` and `GET /ansible` once per refresh. A failed read leaves the previous snapshot visible with its timestamp and disables changes. A global receipt describes the shared version. The service account's personal copy can differ, and says nothing about other users' copies. A template name alone cannot identify the recipe behind a manually created VM. A build gives no evidence of a successful Test run.

The library reads a separate index of Source offers so that polling builds never fetches all the catalogs. The Sources tab itself reads `GET /sources` and requests `GET /sources/{id}/catalog` only after selection. The admin identity sees Sources from other owners. Keep both requests behind the Admin permission. Validate Source IDs on list and lookup. Filter address-like values even in descriptions and version fields. Repository addresses, raw sync errors and Git collection URLs can contain secrets. A catalog reports installation state from Ludus. It cannot confer Guildhall approval. Forge linked repositories remain a separate authoring workflow.

The repository root provides a native Source for the [directory course drafts](../../courses/README.md). Register a clean archive with the Source picker before testing installation.

- A source holds `source.yml`, `blueprints/<id>/`, `ansible/` and `templates/`. Ludus ignores files it does not know.
- A Git source takes a tag on the first add, not a commit, and moving it to another tag fails. An upload (`POST /sources`, up to 50 MB) needs no Git host.
- `PUT /ansible/role/fromtar` names the role after the **file**, not the folder in it, and answers 500 without `meta/main.yml`.
- **Without `force` an existing role is kept, and the answer is still a success.**
- **A user's own role or collection runs before the global one of the same name.** Every user holds a copy of some stock ones, `ansible.windows` and `community.general` among them.
- The listed version is read from the package's own manifest. It does not check the files.

## Revoke and assign leave a root-owned socket

After a revoke, an assign or a group grant can fail with 500 or an `errors` list, and the log ends with "Cannot write to ControlPath". The revoke ran as root and left a socket in `/opt/ludus/users/<admin user>/.ansible/cp` that the next call cannot use. Give the folder back with `chown -R <admin user>:ludus`, power the Range's router off and on, which brings its firewall back, and assign again. A revoke or an assign needs the router on, else it answers 409. A Range without a router VM needs none.

## Templates

- `PUT /templates` with `force=false` refuses a name it has, with 400 or 500, and answers only once it added the template. A source install reports success for one it did not add.
- Deleting a template answers 409 while a Range is a linked clone of it.
- A template that is built is never built again: `force` replaces only its files. Remove it first.
- After `ludus templates abort`, the build's VM may stay, and `.stop-template-build` in the user's folder ends the next build at once. Remove both.
- When a template's ISO is gone (404), point `iso_url` in its `.pkr.hcl` to the archive of its distribution.
- Debian templates sign in as `debian`, Windows ones as `localuser`. Debian 12 has no `ca-certificates` or `curl`, and Debian 13 no `/etc/systemd/journald.conf.d`.

## Installing Ludus on a Debian cloud image

- It stops at "Disable no subscription warning", as `grub-pc` does not know its disk. Set `grub-pc/install_devices` with `debconf-set-selections`, run `dpkg --configure -a`, and start the installer again.
- Builds find no `vmbr1000` or never get SSH, as the network service is off: `mkdir -p /run/network && ifreload -a && systemctl enable networking && systemctl restart dnsmasq`.

## Windows and Linux VMs from outside

- WinRM answers on 5986 only, with a certificate of its own and NTLM. The first call takes about 3 seconds, the next under 1. PowerShell's exit code is 0 or 1, whatever the command returned.
- A command over WinRM ends at 8,191 characters, about 3 KB of script.
- In PowerShell, `"$var: text"` reads as a drive. Write `"${var}: text"`.
- `ausearch` without a terminal reads its input, not the logs: use `--input-logs`, and `TZ=UTC LC_ALL=C` for `-ts`.
- A role that downloads inside the VM fails in testing mode. Download on the Ludus host with `delegate_to: localhost` and a checksum, and copy it.

## Logs on a VM

- Windows logs logons (4624) and script blocks (4104) by itself, but no process starts, and has no Sysmon. Debian 13 keeps its journal and has no auditd.
- Windows 11 22H2 from the Ludus template cannot log 4688: each one becomes 1108. Sysmon 1 works.
- **Windows clocks are wrong after a clone boots**, for 25 minutes or more, so the window is counted in `EventRecordID`, which goes up only, and back with a rollback. Clearing a log does not restart it.
- Rendering Windows events is slow, so filter by event ID.
- `ausearch` exits 1 for no match and for an error.
- The grader's own commands land in the logs it reads, so it is left out by account, SID and name. 4688 names a new process's account only by name, and OpenSSH 10's `sshd-session` logs without a login UID.
- auditd's own limit of 40 MB rotates within a busy hour, so the role sets 8 files of 64 MB.

What an interruption leaves behind. None of it appears by itself after a boot or a rollback:

| Action | Trace |
|---|---|
| Stop the Sysmon service | refused by Windows |
| `sysmon -c`; `sysmon -u` | Sysmon 16; System 7036 "stopped", and the channel is gone |
| Clear Security; clear another log | Security 1102; System 104 |
| `auditpol` | Security 4719, which a domain policy that sets audit policy writes too |
| `systemctl stop auditd`; `kill -9` | `DAEMON_END` and a journal line; a journal line only |
| `auditctl -D`; `auditctl -e 0` | `CONFIG_CHANGE op=remove_rule`; `op=set audit_enabled=0` |
| Vacuum the journal, truncate `audit.log` | the oldest entry is newer than the window |

## A new Sysmon pin

`https://download.sysinternals.com/files/Sysmon.zip` always serves the newest version. For a new pin, download it into an empty folder and check that each `.exe` is signed by `CN=Microsoft Windows Publisher` with a valid timestamp, on Windows or with `osslsigncode verify` and Microsoft's roots of 2010 and 2011. See that it still takes the config's `schemaversion`. Then set `guildhall_grader_sysmon_sha256` in `internal/grader/guildhall_grader/defaults/main.yml`.

The Sysmon config is [olafhartong/sysmon-modular](https://github.com/olafhartong/sysmon-modular) at `a45dedb` (MIT) with a rule of Guildhall's for files a person creates, and the audit rules come from [Neo23x0/auditd](https://github.com/Neo23x0/auditd) at `6111069` (Apache-2.0).
