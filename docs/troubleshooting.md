# Troubleshooting

Open **Admin > Health**. Each service that is not `ok` lists the next step. For Ludus operations, see [What Ludus does](dev/ludus.md).

## Check availability

If the page will not open, try these addresses on your Guildhall host. Neither requires a login.

| Address | A successful response means |
| --- | --- |
| `/api/live` | Guildhall is running. |
| `/api/ready` | Guildhall can also reach its database. |

Look up the error code in the log for your installation.

| Installation | Command |
| --- | --- |
| Docker | `docker compose logs guildhall` |
| Linux | `journalctl -u guildhall` |
| Kubernetes | `kubectl -n guildhall logs deploy/guildhall` |

### "Something went wrong in Guildhall", with a code

- **Cause**: a fault of Guildhall's own, or of its database. The person cannot do anything about it, so they read a code only.
- **Fix**: look for the code in the log, such as `journalctl -u guildhall | grep K7QX2M5P`. The line gives a failure category in `err`. Correlate it with the request ID and the time of the operation. Keep the original line private.

## Share a support summary

Start with the version, installation method, database engine, approximate time, operation, status, generated request ID or short error code, and whether retrying helped. Reproduce with fictional data. Type the summary into a new document and review it before sharing. For example, “Opening Classes on SQLite returned 500 at 14:05 UTC, code K7QX2M5P. The next request succeeded.”

> **Keep private data out of support requests.** Logs and audit views can identify people. Record exports contain private learning data. Keep them with authorized administrators.

- Never attach a backup, setup link, browser trace, HAR, console recording, Range log, proxy log, settings or headers.
- Remove addresses, names, paths, query values, tokens, invitations, credentials, submissions, grades and feedback from excerpts.
- Check screenshots for open tabs and notifications.

[Check both proxy hosts](proxy.md#keep-diagnostics-private) and restrict the original evidence to the incident team. Set a local expiry, rotate logs and remove copies from tickets and shared storage when no longer needed. If a secret may have escaped, revoke it and [report privately](../SECURITY.md). Keep real logs out of public issues.

## Setup and sign-in

### The setup page says "no setup token is waiting"

- **Cause**: the token is only in the one-use file `setup-token` in Guildhall's data, never in the log, and that file is gone.
- **Fix**: run `guildhall setup-token` as your install page shows. It prints the token, or makes a new one. If someone else saw the token, add `--rotate`. If Guildhall does not start and says its data folder is not writable, give the folder to its user, 65532 in the container.
- **Check**: once the first Admin exists, the command says that setup is done.

### Someone forgot their password

- **Fix**: an Admin opens the person in People, presses **Make reset link**, and hands them the link. Guildhall sends no email.
If no other Admin can help, run **one** command on the host while Guildhall is running. Replace `admin@example.com` with the Admin’s email. The link appears only in the terminal.

**Docker**

```bash
docker compose exec guildhall /guildhall reset-link admin@example.com
```

**Kubernetes**

```bash
kubectl -n guildhall exec deploy/guildhall -- /guildhall reset-link admin@example.com
```

**Linux**

```bash
sudo /usr/local/bin/guildhall reset-link admin@example.com
```

**Proxmox VE** (replace `105` with your container number)

```bash
pct exec 105 -- /usr/local/bin/guildhall reset-link admin@example.com
```

- **What it does**: it works once, for an hour, and until a newer one is made. It sets a new password, signs them in and ends their other logins. Roles, Classes, records, API keys and a single sign-on link stay. If someone else may have had the account, end its API keys too: Disable and Enable the person.
- **It is refused** for someone disabled or being deleted, for an account of another LMS, and on People for someone who signs in with single sign-on alone. Once Guildhall uses another provider or none, it works for them too: it is how they get back in. Who never used their invite gets a new invite.
- **Check**: the audit has `person.reset_link` and, once it was used, `person.reset_password`.

### Single sign-on answers "not linked to your single sign-on"

- **Cause**: the email belongs to an account here, but not to this identity of the provider. Guildhall never links by email alone.
- **Fix**: ask the provider whether the address still belongs to that person. If so, press **Allow SSO link** for them in People, or invite the address again when the row says Invited. If the address now belongs to someone else, leave it closed.
- **Check**: after the next sign-in the row says "SSO linked".

### An invite link answers that it does not work

- **Cause**: it was used, it ran out (14 days, or up to 30 when whoever made it chose so), or whoever made it was disabled, deleted or is no longer an Instructor or Admin: their open invites wait until someone else invites the person again.
- **Fix**: invite the address again.

### A browser opens another service on the same host name over HTTPS only

- **Cause**: with an `https://` address Guildhall tells browsers to use nothing but HTTPS for its host name for a month, and that holds for every port of the name.
- **Fix**: give the other service a name of its own, or HTTPS.

### Sign-in answers "sign-in is busy"

- **Cause**: Guildhall checks four passwords at a time, and a whole class signed in at once. One client may take only half of the places in line, so a class behind one address meets this sooner.
- **Fix**: try again after some seconds. If it happens at each start of a class, look at the machine's processor.

### One person's failed logins lock out others

- **Cause**: ten failures lock an email and address for 15 minutes, and behind a proxy that Guildhall does not trust everybody has the proxy's address.
- **Fix**: set `GUILDHALL_TRUSTED_PROXIES` to [the proxy's address](proxy.md) and restart Guildhall.

### A person cannot sign in from a new place

- **Cause**: somebody tries passwords for their email from many addresses. Fifty failures lock an email for 15 minutes, but not where the person signed in during the last 30 days.
- **Fix**: they sign in from a place they used lately, or with single sign-on. The Audit page shows the refused logins.

### Health says "renewal refused", or browsers still get the old certificate

- **Cause**: the files at `GUILDHALL_TLS_CERT` and `GUILDHALL_TLS_KEY` are not a whole pair that is valid now, or Guildhall's user cannot read them, as when an ACME client writes the key for root alone. Guildhall goes on with the last good pair. When the row is OK with the old date, the new files never reached Guildhall: a container that mounts one file, or a Kubernetes Secret with `subPath`, keeps the old one.
- **Fix**: the row HTTPS certificate says what is wrong. Put the certificate with its chain and its key there, readable by Guildhall's user (65532 in the container, the group `guildhall` on Linux). Write the whole chain to a temporary file and rename it into place. A write that stops between two certificates looks like a complete shorter chain. Mount the folder or the whole Secret, not single files. No restart is needed.
- **Check**: within a minute the row is OK and has the new date. Kubernetes itself may take a minute or two more to bring a changed Secret into the pod.

## The database

### `/api/ready` answers 503 while `/api/live` answers

- **Cause**: the database did not answer within 2 seconds. The log says why.
- **Fix**: look at the disk's space and health for SQLite, and at the server's log and `DATABASE_URL` for Postgres. When Guildhall loses the connection it writes on, it ends, and starts again until Postgres answers.

### Guildhall waits: "another Guildhall runs on this database"

- **Cause**: one Guildhall at a time uses a database. After a machine was lost, Postgres holds the lock for up to half a minute more.
- **Fix**: stop the other one. On Postgres this shows where it runs:

  ```sql
  SELECT a.client_addr, a.backend_start FROM pg_locks l JOIN pg_stat_activity a USING (pid)
  WHERE l.locktype = 'advisory' AND l.classid = 7483;
  ```

- **Check**: the log goes on with `Guildhall listening`.

### "the database was changed by a newer Guildhall", or "holds other tables"

- **Cause**: an older release was started on a newer database, or `DATABASE_URL` names the database of another program. Nothing was changed.
- **Fix**: start the newer release, or [go back with a backup](database.md#go-back-to-an-older-release). Give Guildhall an empty database of its own.

### "the database is busy: another write has held it for over 10 seconds"

- **Cause**: writes take milliseconds and go one at a time. One that holds up the others means a disk that does not finish, a network file system under the SQLite file, or a transaction someone opened by hand.
- **Fix**: check the disk, keep the data on a local one, and end that transaction.

### A restore refuses, or says that it is not known whether it worked

- **Cause**: a restore goes only into an installation without accounts, while Guildhall is stopped, from a whole file. When the database went away at the last step, the message says where the files that were here before are kept (`.restore-*/N.was`).
- **Fix**: do what the message says. When it is not known, run the same restore again: "this installation has accounts" means that the first one was complete.

## The connection to Ludus

### "The Ludus certificate changed", or "Confirm the Ludus certificate"

- **Cause**: the server shows a certificate no Admin confirmed: it was renewed, Ludus was reinstalled, or something is in between. Look at the URL first. Compose takes `LUDUS_URL` and `LUDUS_API_KEY` from your shell before `.env`, so a start from a shell set up for the `ludus` CLI may have moved Guildhall to that server. Then run `unset LUDUS_URL LUDUS_API_KEY` and start it again, and do not trust the certificate.
- **Fix**: [compare the fingerprint](ludus.md#enter-the-url-and-the-key) on the Ludus server itself. Trust it only if all 32 pairs match.
- **Check**: every row of the Admin page Ludus is green.

### Guildhall does not take the URL or the key, or cannot read the stored key

- **Cause**: the message names it. "Not the Ludus API" is mostly the Proxmox port, 8006, in place of 8080. The ROOT key does not work. The stored key cannot be read after the data folder was replaced, or `GUILDHALL_SECRET_KEY` or `LUDUS_URL` changed.
- **Fix**: enter the URL and the key again on the Admin page Ludus. For "another Ludus server", see [Move to another server](ludus.md#move-to-another-server).

### Ludus answers every call with "Error saving user"

Health shows **stale record** at Ludus, and the rest of the answer is "Failed to find all relation records with the provided ids". Nothing launches, and nothing is graded or removed.

- **Cause**: Ludus 2.3.11 keeps the Ranges of a user in the user's record and saves all of that record with every call. When a call overlaps the removal of one of those Ranges, the removed one is written back, and from then on Ludus refuses everything that user asks. Guildhall keeps its own calls apart, so the other call came from elsewhere: the `ludus` CLI, the Ludus web page or a script with the key of the same user. Give Guildhall an admin key of a [Ludus user of its own](ludus.md#make-an-admin-user-for-guildhall).
- **Fix**: take the missing Range out of the record, on the Ludus host as root. This uses [Ludus's own database API](https://docs.ludus.cloud/docs/administration/pocketbase) and prints no key. Without a user ID it only lists who is affected:

  ```sh
  cat > /root/ludus-stale.py <<'EOF'
  import json, ssl, sys, urllib.request
  context = ssl._create_unverified_context()  # this host's own certificate
  token = ""

  def call(path, data=None, method=None):
      body = None if data is None else json.dumps(data).encode()
      headers = {"Content-Type": "application/json", "Authorization": token}
      request = urllib.request.Request("https://127.0.0.1:8080/api/collections/" + path, body, headers, method=method)
      return json.load(urllib.request.urlopen(request, context=context, timeout=20))

  def records(name):
      page, all = 1, []
      while True:
          got = call(f"{name}/records?perPage=500&page={page}")
          all += got["items"]
          if page >= got["totalPages"]:
              return all
          page += 1

  key = open("/opt/ludus/install/root-api-key").read().strip()
  token = call("_superusers/auth-with-password", {"identity": "root@ludus.internal", "password": key})["token"]
  there = {r["id"] for r in records("ranges")}
  for user in records("users"):
      gone = [r for r in user.get("ranges") or [] if r not in there]
      if gone:
          print(user["userID"], "names", len(gone), "Range(s) that are gone")
      if gone and user["userID"] in sys.argv[1:]:
          call("users/records/" + user["id"], {"ranges-": gone}, "PATCH")
          print("  taken out")
  EOF
  python3 /root/ludus-stale.py             # who is affected
  python3 /root/ludus-stale.py <user ID>   # repair that one
  ```

- **Check**: the script lists nobody, and Ludus is green in Health within a minute. What waited goes on by itself.

### "Tunnel into Ranges" is down, or a Submit waits

- **Cause**: launches still work, but Guildhall cannot reach the VMs to grade. The console shows the plain screen of the VM, without a shared clipboard. The row says which:

  | Row | Meaning |
  |---|---|
  | not set up | Ludus did not give Guildhall the WireGuard config |
  | never connected | UDP 51820 is blocked, or the address in the config cannot be reached from here |
  | down | it answered before, but not for 3 minutes |
  | no answer | the server just restarted, or a second program uses the same identity |
  | Range not reached | the tunnel works, and one VM did not answer |

- **Fix**: let UDP through to the address the row names, or [set another](ludus.md#if-the-tunnel-does-not-come-up). Use the WireGuard config of Guildhall's Ludus user nowhere else. Guildhall connects again and grades what waits by itself.

### Checks cannot reach a VM while the tunnel is up

- **Cause**: someone revoked Guildhall's access to the Range in Ludus.
- **Fix**: nothing. Guildhall asks for it again and grades again. When Ludus refuses that with 409, power the Range's router on. For 500 with "Cannot write to ControlPath", see [What Ludus does](dev/ludus.md#revoke-and-assign-leave-a-root-owned-socket).

## Launching and destroying Ranges

### A learner's Range failed

- **Cause**: the Range's page says it. In **Teach**, open the Assignment or the Class, then the Range beside the person's name: it shows the step it failed at, what the deploy log says of why, since when, and the log itself. The learner reads the step alone, as the log can hold flags and logins. An Instructor opens those of the Classes and Assignments they made, an Admin all.
- **Fix**: destroy it there, and the learner launches again. No Submit is used. When it fails again, look for its cause in the rest of this section.

### Find out why Ludus could not build a Range

Ludus builds the VMs, so its log has the reason. Guildhall shows that log on the Range's page to an Admin and to its Instructor. On the Ludus host, as an admin:

```sh
ludus range list all               # the Range's ID
ludus range errors -r <Range ID>   # only the errors of the last deploy
ludus range logs -r <Range ID>     # all of it, with -f to follow a running one
```

Then, in this order:

1. Look for the error in this section, and in [Ludus's own troubleshooting](https://docs.ludus.cloud/docs/category/-troubleshooting), such as [templates](https://docs.ludus.cloud/docs/troubleshooting/templates), [Ansible](https://docs.ludus.cloud/docs/troubleshooting/ansible), [the network](https://docs.ludus.cloud/docs/troubleshooting/network) and [Proxmox](https://docs.ludus.cloud/docs/troubleshooting/proxmox).
2. Launch it again once. Some failures are only a VM that was slow to restart. If it fails at the same task again, it is not that.
3. If only Windows VMs fail, [compare their clock](#a-domain-member-fails-at-update-group-policy-on-clock-skew) and [rebuild their templates](#rebuild-a-template).
4. If VMs time out at a different task each time, look at the host with `ludus diagnostics`: too little free memory or storage, or a slow disk. A Ludus that is itself a VM is slower still.
5. If a role fails, deploy the same range config without it. That tells whether the role or Ludus is the cause.

### Rebuild a template

- **When**: after the clocks change, for Windows. Also when a template is old, or every VM made from it fails and those of other templates do not.
- **First**: destroy every Range that has a VM of it, also those made outside Guildhall. They are linked to it.
- **Fix**: on the Ludus host, one at a time. A Windows template takes ten minutes to an hour.

```sh
ludus templates list
ludus templates rm -n <template>
ludus templates build -n <template>
ludus templates logs -f
```

- **Check**: `ludus templates list` shows it as built. For one that Guildhall installed, `rm` also removed its files, so choose **Install again** on **Roles and templates** instead of `build`.

### A deploy fails at "Add network interface to router"

- **Cause**: Ludus 2.3.11 brings up the network of each new Range by itself, and two at once can lose a lock on the host. Guildhall makes one at a time, but knows nothing of Ranges made with the CLI meanwhile.
- **Fix**: destroy the failed Range and launch it again.

### A deploy fails with "the role '...' does not exist on the Ludus server"

- **Cause**: a role whose `meta/main.yml` has `author` or `namespace` and `role_name` is installed as `<author>.<role_name>`, not by its folder's name.
- **Fix**: use that name in the range config, such as `acme.my_role`. Check says which.

### Installing a template says "Install is blocked"

- **Cause**: Ludus deploys Ranges as linked clones of a template, so a template cannot be replaced while a Range made from it exists.
- **Fix**: destroy those Ranges, also ones made outside Guildhall, and install again. The old template stays until then.

### Installing an older version says that it is history

- **Cause**: every Range shares one copy of a role or template, so Guildhall never puts an older one over a newer.
- **Fix**: change the content in its project, a comment is enough, and publish that. For a Galaxy role or collection, pin a version that was not installed here before. After a template replacement that failed, use **Restore on Ludus**.

### A Simulation ended but machines remain

End closes Guildhall access immediately. The provider may still be removing machines or an automatic retry may be waiting. External connections can remain usable until removal.

1. Open the run in **Teach > Simulations**. Check the participant and the next retry time. Leave an active job to finish.
2. If automatic removal stopped, have an Admin open **Cleanup job** for that participant and check **Range audit**. Restore the Ludus connection, then choose **Return to cleanup job** and **Retry removal**.
3. Confirm the roster shows **Removed** or **Confirmed absent**. If the identity changed, Guildhall leaves the other Range alone. Verify the inventory with the Admin before counting the capacity as free.

### A domain member fails at "Update group policy" on clock skew

- **Cause**: daylight saving time. Proxmox gives Windows VMs a clock in the host's local time, and a template built in the other half of the year reads it an hour off. A Windows 11 member then differs from its domain controller for about an hour.
- **Fix**: [rebuild the Windows templates](#rebuild-a-template) after each change of the clocks. Until then, launch the failed Range again an hour later.
- **Check**: `[DateTime]::UtcNow` on a new VM matches `date -u` on the host.

### Windows VMs fail to install Chocolatey packages: 502

- **Cause**: the error says "contains a proxy with different nuget version". The package cache on the Ludus host joins repositories of NuGet versions 2 and 3, and refuses every request.
- **Fix**: on the Ludus host, set `nugetProxy.nugetVersion` of the repository `chocolatey-proxy` to `V2` in Nexus.
- **Check**: [ask the cache for a package](windows-checks.md#what-the-vms-download). It answers 200.

### A deploy fails at the Sysmon download: checksum mismatch

- **Cause**: Microsoft's address always serves the newest Sysmon, and Guildhall takes only the version it was tested with.
- **Fix**: upgrade Guildhall to a release that knows the new one. A Ludus host that downloaded the older one before keeps it and is not affected. For a new pin, see [What Ludus does](dev/ludus.md#a-new-sysmon-pin).

### A launch is refused: "Your own Ludus user holds ansible.windows ..."

- **Cause**: Guildhall grades Windows with the version Ludus installs, and this person's Ludus user has another, which someone with their key put there.
- **Fix**: [put Ludus's version back](windows-checks.md#each-persons-ansiblewindows). If the Range failed as it left the Launch Queue, destroy it first.

### Opening a Range answers "no longer reaches this Range"

- **Cause**: before each way in, Guildhall asks Ludus whether the owner still reaches the Range. Someone revoked that, or replaced or removed the Range or its Workstation in Ludus.
- **Fix**: give the access back with `ludus range assign` while the router is on, or destroy the Range in Guildhall. A console already open stays open until it is closed.

### A VM stays off, or does not come back, after a restart

- **"bridge 'vmbr100N' does not exist"** after the Ludus host restarted: an old `/etc/network/interfaces.new` replaced the host's network file and with it the networks of all Ranges. Destroy the Ranges and launch them again, or put their `LUDUS MANAGED INTERFACE` blocks back and run `ifreload -a`. Before the first restart of a new Ludus host, see that this file is not there.
- **Power on does nothing** just after the host restarted: Ludus answers before it knows its VMs. Try again some minutes later.
- **Windows shows "Choose your keyboard layout"** after several power cycles: it started its recovery. Power it off and on once more.

### A Range seems stuck after Guildhall was killed

- **Cause**: Ludus may still work on a call whose answer was lost. Guildhall sends a create again after 5 minutes without the Range, and a delete after 10 minutes with it.
- **Fix**: wait. When a template shows as unsure, confirm the copy Ludus has, or install it again, on **Roles and templates**.

### A Range is gone, or stays in Destroying

- **Cause**: the audit says who or what destroyed it, and how far that came.
- **Fix**: read [what happened to a Range](records.md#what-happened-to-a-range).

## Submits and grading

### "The VM ... is not answering yet"

- **Cause**: after a deploy or a Reset a Windows VM, a domain controller above all, can take minutes to answer. No Submit was used.
- **Fix**: wait a minute and Submit again. If it never answers, Reset the Range, or destroy and launch it.

### Submit cannot confirm the workstation’s domain connection

A Range Unit with `require_domain` needs a working Windows member connection. After Reset, the desktop and local policy history can be available before the member can reach its domain. Guildhall keeps earlier results and takes no Attempt.

Leave the learner’s files in place. Confirm the assigned member and its controller have finished starting. On the member only, have an authorized instructor verify the expected domain and run [Test-ComputerSecureChannel](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.management/test-computersecurechannel?view=powershell-5.1) without repair. If it returns True, retry Submit and confirm a single new Attempt in Teach. If it does not, pause the exercise and arrange a verified spare. A failed read alone cannot identify the cause.

### Submit is greyed out, or answers 409

- **Cause**: the page is older than the launch: the person opened the unit in another tab, got another release, or began another Exam sitting. Or the Range was replaced in Ludus or made for another version of the unit. No Submit was used.
- **Fix**: reload the page. When the message names the Range, destroy it and launch again.

### "Guildhall cannot take this Range for the Exam"

No Submit was used, and the person is told to keep the Range and ask staff. The log's line `unit.submit_refused` has the reason: the Range came from another Range design or other Checks, or the person's Ludus user is not Guildhall's alone.

Before you tell them to destroy it and launch again, see that a launch would work: the Exam is not retired, its Range design has a published release that can run its Checks, and the person's Ludus user is one [an Exam accepts](windows-checks.md#who-sits-an-exam), for Windows with [the right ansible.windows](windows-checks.md#each-persons-ansiblewindows).

### A Check on Windows events does not match what the person did

- **The command line has more in it.** Windows logs the whole path in quotes, `"C:\Windows\system32\whoami.exe" /all`. Leave room for that: `CommandLine: .*whoami(\.exe)?"? /all`.
- **No 4688 events on Windows 11.** The `win11-22h2-x64-enterprise-template` cannot write them. Use Sysmon event 1.
- **Times are hours off.** Windows VMs start with a wrong clock. Guildhall counts log records, not times, so this harms no grade.

### Health says that grading failed, or that work waits

- **Cause**: a grade failed each time it was tried over three weeks, or jobs of one kind wait for something, such as Ludus.
- **Fix**: mend what the log names under `a job failed`, then press **Grade again** on Health.

## Courses and packages

### "This activity is no longer open here"

- **Cause**: the person opened something else in the same Course, also in another tab, or may no longer take it.
- **Fix**: open it again from the Course. What was saved comes back.

### A publisher's package does not open

| What it says | Cause and fix |
|---|---|
| Publisher hosting is "blocked" | the Admin page Ludus gives the reason: `GUILDHALL_DELIVERY_URL` is not a plain address, is Guildhall's own, or is http beside https, or the port is taken |
| the browser cannot keep a package apart | use a current Chrome, Edge or Firefox, or give packages [a host name of their own](packages.md#what-a-host-name-of-its-own-changes) |
| the browser cannot connect | port 8444 is not published, or a firewall or proxy holds it back |
| "Not found." | the proxy passes another `Host` |
| "This launch is closed" | a link opens once and only for the login that launched it: launch it again |

For anything else, the log has `publisher delivery refused` with the reason.

### A publisher's package opens but does not work

- **Cause**: a package may talk only to the publisher site, and send only what cmi5 allows for its own unit. One that loads files from elsewhere, or sends records to another store, is blocked by the browser.
- **Fix**: the log's `publisher xAPI refused` names the rule. Put outside files into the ZIP, or ask the publisher.

### Check refuses a cmi5.zip: "has a percent-escape or a fragment"

- **Fix**: in `cmi5.xml`, write the path as the file is named, `<url>quiz two/index.html</url>`, without `%20` or `#...`, and zip it again.

### A Campaign does not open its next Course, or has nobody in it

- **Check:** In **Teach > Classes > Progress**, confirm the learner is on the roster, the Campaign is open and the learner has finished every required Unit in the preceding Course. Portfolio grades and optional practice do not open steps.
- **Fix:** If a Course is retired or became an Exam, publish an eligible release or choose **Use again** to build a Campaign from available Courses. Before removing the old Campaign, check its [portfolio record consequences](records.md#learning-records).

### A learner cannot resubmit a Campaign portfolio

- **Cause:** A released grade locks the portfolio, including a grade with pending scores. The Campaign’s Opens and Closes dates also control submission.
- **Fix:** If the learner should revise, open their review in Teach and choose **Return to draft**. Check the Campaign window before asking them to resubmit.
- **Check:** The learner can choose **Submit portfolio** again while the window is open. Their latest separately shared note is still visible under **Campaign assessment**.

### Another LMS's launch is refused, or its result does not arrive

| Message | Fix |
|---|---|
| "an LMS that may not launch here" | the launch's addresses are not below those of its entry on **Other LMSs**: compare host, port and path |
| "Your LMS did not answer Guildhall" | say in the entry that it is on a private address, or give it a certificate of a public CA |
| "asks for a pass mark" | set the pass mark in the LMS back to that of the package |
| "launched another unit" | export the package here again and import it there, also after `GUILDHALL_URL` changed |
| "Not taken" | the LMS ended the session: the person opens the unit there again, and Guildhall sends what is missing |

## The Forge

### A release does not go live, or a repository does not pull

- **Approved, with a problem shown**: Ludus refused an install, and the old release is still live. Guildhall tries again each minute. Mend what it says, often a template that a Range still uses.
- **"its approval no longer counts"**: the approver lost their role. Someone else approves.
- **A Test run waits for an Admin**: it brings new code for the Ludus host. An Admin reads it and lets it in on the release's page, for 7 days.
- **"Ludus holds an unpublished version"**: a Test run has its own version of a role there. The published one goes back about a minute after its deploy.
- **"host key"**: the Git server shows another SSH key than the one confirmed. Compare it with the one its host publishes.
- **An address is refused**: Guildhall opens a private address only when an Admin allows it for that repository.
- **"needs Git protocol version 2"**: let the SSH server accept it (`AcceptEnv GIT_PROTOCOL`), or use HTTPS.
- **A link, submodule or Git LFS file is refused**: put the files themselves into the project.

### "the Forge is full"

- **Cause**: all revisions and releases together would take more than the limit in **Settings**, 3 GB at first. Often an agent saved a large file many times. **Health** names the project that takes most.
- **Fix**: open that project, **Revisions**, and press **Clear old revisions**, or delete a project nobody needs. If the volume has room, an Admin raises **Forge storage**. Learning and grading go on meanwhile.

### A Preview has ended

- **Cause**: the draft changed, or the Preview was unused for 30 minutes, is older than 4 hours, or Guildhall restarted. Previews share 128 MB, so several of large Courses end the oldest.
- **Fix**: start a new one from the project.

### An agent does not reach Guildhall

- **Cause**: 401 is a key that ended, was revoked, or did not come: Claude Code and Codex read it from `GUILDHALL_API_KEY` in the shell that started them. 403 is a key whose person is no Author any more. A certificate error means that the agent does not trust Guildhall's.
- **Fix**: start the agent with [its line](ai-agents.md#connect-an-agent). For a new key, run the line that asks for it again, and for Antigravity `agy mcp remove guildhall` first. An agent you gave the address and the key yourself takes the new key in its own MCP settings.
