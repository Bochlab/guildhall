# Development

For people who work on Guildhall itself. The rules and the commands are in [CONTRIBUTING.md](../CONTRIBUTING.md), and how it is built is in [Architecture](architecture.md). This page has what costs time once: add to it what you learn about the tools, the tests and Ludus, and to [Troubleshooting](troubleshooting.md) what people who run Guildhall need.

## On a Mac

Every suite runs there, with Go, Node, and Docker through Colima (`brew install colima docker docker-buildx docker-compose`). Docker finds Buildx and Compose in `~/.docker/cli-plugins`; without Buildx no image builds.

- Colima shares only the folders under `mounts` in its `colima.yaml`: the checkout, its worktrees and `/var/folders` have to be there. A change needs a restart of Colima, which stops every container in it.
- Docker's `--network host` is the network of its VM, so the ADL server runs in a container there (`test/adl/server.sh`).
- The disk takes `A.md` and `a.md` for one file, and Apple's `xmllint` refuses very long decimals. The two checks that need otherwise are skipped there, so they need a run on Linux.

## The site

`node site/build.mjs` makes the site from the README, `docs/` and `site/`, into `dist/site`. `npm --prefix web run site` builds it and checks it.

## Traps in the tests

- **`scripts/test.sh` says "the counts differ"**: a test left a Docker object behind, or another project started one meanwhile. The list names it. Label what is ours `guildhall.test=$GUILDHALL_TEST_RUN`.
- **Browser flows fail with "Unknown system error -122"**: the checkout is on a `/tmp` with a quota, and traces filled it. Use a folder on a disk.
- **axe says nothing about contrast on a gradient**: it cannot measure there and files the text under `incomplete`. `checkAxe` in `web/e2e/check.ts` paints flat colors for it, and `web/src/look.test.ts` holds the contrast on the gradients.
- **"Route is already handled!"**: a handler that calls `route.fetch()` was removed while it ran. End with `page.unrouteAll({ behavior: "wait" })`.
- **A fake TLS server shows httptest's certificate**: `StartTLS` adds its own when `Certificates` is empty. Wrap the listener as `internal/ludus/fakeludus` does.
- **A wait for animations never ends**: a paused one never finishes, so keep the wait bounded.
- **Headless Chrome never returns** from a page with an open stream when it runs with `--virtual-time-budget`, and hung copies fill the memory. Use `timeout`.
- **The live suite says "the Ludus user guildhallp1 exists"**: another Guildhall uses that Ludus. Use one that no other does.

## The conformance suites

`scripts/test.sh adl-all` runs three suites against Guildhall on SQLite, and `adl-postgres` on Postgres. `test/adl/` has their images, adapters and pins.

| Suite | Pin | Result |
|---|---|---|
| ADL's cmi5 LMS Test Suite, `lts/` in [adlnet/CATAPULT](https://github.com/adlnet/CATAPULT) | `806c0ba` | 87 of 87 |
| [ADL's LRS conformance suite](https://github.com/adlnet/lrs-conformance-test-suite), for xAPI 1.0.3 | `5bc232d` | 1365 of 1365 |
| A Range Unit launched by CATAPULT's player, an LMS of its own, with SQL LRS as its record store | the same, `lrsql:v0.9.13` | passes |

- **`TestADLServer`** (build tag `adl`) is the server the first two use. Its extra listener imports, approves, launches, waives and abandons.
- **The LRS suite needs a credential that writes and reads everything, and Guildhall gives nobody one.** The test build adds it, held to one registration. Validation, storage and queries are the same as everywhere, but cmi5's rules on what an activity may say are skipped. So an installed Guildhall is not a general LRS: outside systems only read, and an activity may do only what cmi5 lets it do in its own session. No statement is ever voided there.
- `test/adl/lrs.failing` lists the cases that may fail, which is none. The run fails when the failing cases differ from it either way. `WHY=1` prints each reason.
- The cmi5 suite skips tests for what an adapter says it does not have (`hasWaive`, `hasAbandon`), so a green run counts only when all 87 ran.
- Its Chromium 92 needs `--no-sandbox`, `--disable-gpu` and no `devtools`, and its webpack needs `NODE_OPTIONS=--openssl-legacy-provider`.
- A failed navigation puts the launch URL, with its one-use fetch link, into the log. `test/adl` filters it.

## What publishers' packages do

- cmi5.js sends each statement with `PUT statements?statementId=`, and some packages flush an empty list, which needs 200 `[]`.
- They send allowed statements on parts of the activity (`<activityId>/slide/1`), video statements without the cmi5 category, and bookmarks as state documents with `If-Match`.
- They may close without `terminated`, so read the standing when `completed` or `passed` arrives.
- A client that adds `/statements` to an endpoint ending in `/` asks for `xapi//statements`. Give an endpoint without the slash.
- An AU's `url` and its `entitlementKey` can have whitespace around them: trim both, and keep `launchParameters` as written.
- ZIPs made as a stream have 0 for the size and CRC in a local header, with the values in a data descriptor.
- A cookie with `SameSite=Strict` set on the redirect that answers a handoff from another site is not sent on the redirected request in Chromium. `Lax` is.

## What Ludus 2.3.11 does

Seen on 2.3.11, mostly on the Community tier, and in its source at that tag. Guildhall needs nothing of a paid tier: quotas, Range WireGuard servers and auto-shutdown are Enterprise.

### Acting for a person

- The API is REST on port 8080 with `X-API-KEY`. An admin key with `?userID=` acts as that user, and with `?rangeID=` too Ludus checks that user's own access and answers 403 otherwise. An admin key with only `?rangeID=` reaches any Range.
- `POST /ranges/create` ignores `?userID=`: the owner is the `userID` list in the body. A non-admin key can create a Range owned by anyone or nobody, and then cannot read or remove it.
- `POST /user` takes 10 to 13 seconds.
- **`GET /user/apikey` makes a new key** and the old one stops at once, so it is not a read.
- A call without a key answers 401 in JSON, by which a Ludus server is told from another one before any key is sent. The ROOT key gets 403 from `GET /api/v2/` but 200 with `isAdmin` from `GET /user`, so `isAdmin` alone does not show that a key is usable.
- Only an admin sees who holds a Range (`GET /ranges/{rangeID}/users`, `null` for nobody).
- The API serves the Proxmox node's certificate, which the server's own CA issued.

### Users and Ranges

- Every user needs an email of its own, and gets a default Range, which stays when the user is deleted.
- Range N is `10.N.0.0/16`. N is the lowest free number, used again after a delete. A number that is taken answers 409.
- `POST /range/deploy` answers 400 for a template that is not built. A router with one Linux VM takes about 4 minutes, one with a Windows Server 6 to 9, and a domain controller about 18.
- `DELETE /range` goes on after the client left: read `GET /range` until it answers 404. A forced one sometimes answers 500 "pool is not empty" and works some seconds later.
- `GET /range/logs?cursor=N` gives the lines after N. **The log prints every VM's `role_vars`**, seeded flags and the grader's credentials among them.
- `ram_gb` has to be a whole number, though the schema allows a fraction.
- `ludus range rm` destroys the VMs. `ludus range rm-range` deletes the Range and its Proxmox pool.
- A Range number above 154 gives the router an address that does not exist, and the deploy hangs for 15 minutes.
- Windows hostnames are compared by their first 15 characters, after `{{ range_id }}` was filled in.
- Several deploys started at the same moment can fail at the router clone. Start them one after another.
- After a snapshot rollback every VM is stopped, but Ludus says it is on: `PUT /range/poweron` with `{"machines": ["all"]}`. Its `poweredOn` is late after every power change.
- A snapshot of a whole Range without RAM takes 4 to 9 seconds and some megabytes. After a rollback and a start, SSH answers in about 30 seconds and WinRM in a minute, on Windows 11 sometimes after 5.
- Port 8081 serves only users and the creation and deletion of Ranges. Everything else is on 8080.

### The WireGuard tunnel

- The server is `198.51.100.1` on UDP 51820, and a user is `198.51.100.<userNumber>`. **The Range router's firewall is the only gate**, and only a grant (`POST /ranges/assign/{userID}/{rangeID}`) opens it, for an admin too. A grant before the first deploy is applied by the deploy, and every later deploy applies it again. A repeated grant or revoke answers 409.
- `GET /user/wireguard` lists only the networks the user reaches at that moment. That is a route list on the client's side, so a tunnel that sets its own needs no new config. Its endpoint is the server's own address, which can be wrong behind NAT.
- A range config can let a Range open connections to WireGuard clients, so Guildhall's side has to drop them.
- **One identity serves one process.** Two of them on one key cut each other off every 15 seconds or so. Do not use the WireGuard config of Guildhall's Ludus user on a laptop.
- A dial that times out can mean no grant, a blocked port or a dead tunnel. The last handshake tells them apart: none ever, UDP or the address is wrong; older than 180 seconds, the tunnel is down; fresh, look at the grant or the VM. A fresh one is no proof, as an idle device makes one only every two minutes.
- WireGuard waits 15 seconds before a new handshake, so a dial needs more than that to outlive a restart of the server.
- A redeploy of a running Range ends its open connections.

### The console

- `GET /vm/console/ticket?VMID=<proxmoxID>` works as the user named, and answers 404 for a VM outside their Ranges. The ticket is good for one WebSocket (`/vm/console/view?ticket=`, raw VNC), the one path that needs no API key.
- There is no clipboard: Proxmox can offer one, but Ludus does not turn it on.

### Sources, roles and collections

- A source holds `source.yml`, `blueprints/<id>/`, `ansible/` and `templates/`. Ludus ignores files it does not know.
- A Git source takes a tag on the first add, not a commit, and moving it to another tag fails. An upload (`POST /sources`, up to 50 MB) needs no Git host.
- `PUT /ansible/role/fromtar` names the role after the **file**, not the folder in it, and answers 500 without `meta/main.yml`.
- **Without `force` an existing role is kept, and the answer is still a success.**
- **A user's own role or collection runs before the global one of the same name.** Every user holds a copy of some stock ones, `ansible.windows` and `community.general` among them.
- The listed version is read from the package's own manifest. It does not check the files.

### Revoke and assign leave a root-owned socket

After a revoke, an assign or a group grant can fail with 500 or an `errors` list, and the log ends with "Cannot write to ControlPath". The revoke ran as root and left a socket in `/opt/ludus/users/<admin user>/.ansible/cp` that the next call cannot use. Give the folder back with `chown -R <admin user>:ludus`, power the Range's router off and on, which brings its firewall back, and assign again. A revoke or an assign needs the router on, else it answers 409.

### Templates

- `PUT /templates` with `force=false` refuses a name it has, with 400 or 500, and answers only once it added the template. A source install reports success for one it did not add.
- Deleting a template answers 409 while a Range is a linked clone of it.
- A template that is built is never built again: `force` replaces only its files. Remove it first.
- After `ludus templates abort`, the build's VM may stay, and `.stop-template-build` in the user's folder ends the next build at once. Remove both.
- When a template's ISO is gone (404), point `iso_url` in its `.pkr.hcl` to the archive of its distribution.
- Debian templates sign in as `debian`, Windows ones as `localuser`. Debian 12 has no `ca-certificates` or `curl`, and Debian 13 no `/etc/systemd/journald.conf.d`.

### Installing Ludus on a Debian cloud image

- It stops at "Disable no subscription warning", as `grub-pc` does not know its disk. Set `grub-pc/install_devices` with `debconf-set-selections`, run `dpkg --configure -a`, and start the installer again.
- Builds find no `vmbr1000` or never get SSH, as the network service is off: `mkdir -p /run/network && ifreload -a && systemctl enable networking && systemctl restart dnsmasq`.

### Windows and Linux VMs from outside

- WinRM answers on 5986 only, with a certificate of its own and NTLM. The first call takes about 3 seconds, the next under 1. PowerShell's exit code is 0 or 1, whatever the command returned.
- A command over WinRM ends at 8,191 characters, about 3 KB of script.
- In PowerShell, `"$var: text"` reads as a drive. Write `"${var}: text"`.
- `ausearch` without a terminal reads its input, not the logs: use `--input-logs`, and `TZ=UTC LC_ALL=C` for `-ts`.
- A role that downloads inside the VM fails in testing mode. Download on the Ludus host with `delegate_to: localhost` and a checksum, and copy it.

### Logs on a VM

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

### A new Sysmon pin

`https://download.sysinternals.com/files/Sysmon.zip` always serves the newest version. For a new pin, download it into an empty folder and check that each `.exe` is signed by `CN=Microsoft Windows Publisher` with a valid timestamp, on Windows or with `osslsigncode verify` and Microsoft's roots of 2010 and 2011. See that it still takes the config's `schemaversion`. Then set `guildhall_grader_sysmon_sha256` in `ansible/roles/guildhall_grader/defaults/main.yml`.

The Sysmon config is [olafhartong/sysmon-modular](https://github.com/olafhartong/sysmon-modular) at `a45dedb` (MIT) with a rule of Guildhall's for files a person creates, and the audit rules come from [Neo23x0/auditd](https://github.com/Neo23x0/auditd) at `6111069` (Apache-2.0).
