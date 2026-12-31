# The database

By default all records are in one SQLite file, `guildhall.db` in Guildhall's data folder. Keep that folder on a local disk, not a network file system. Copy it only with `guildhall backup`: a plain copy made while Guildhall runs can miss the newest changes.

One Guildhall at a time uses a database, on either engine. A second one waits, says so in its log, and starts when the first has stopped.

## Postgres

Guildhall uses a Postgres (tested with 18) when `DATABASE_URL` names one. It needs a database of its own, empty at the first start, and a user that owns it.

- **Beside Guildhall on Docker**: [two lines in `.env`](install-docker.md#postgres).
- **On Kubernetes**: [CloudNativePG](install-kubernetes.md#postgres-with-cloudnativepg), or a Secret with the URL of any other.
- **Elsewhere**: set the URL, with TLS:

  ```env
  DATABASE_URL=postgres://user:password@db.example.com:5432/guildhall?sslmode=verify-full&sslrootcert=/certs/db-ca.pem
  ```

  Write special characters of the password as `%XX`. The CA file is read again for each new connection, so a renewed one needs no restart.

Connect to the server itself, not through a pooler such as PgBouncer: Guildhall holds a lock for as long as its connection lives.

## Back up

The command is on each install page: [Docker](install-docker.md#back-up-restore-upgrade-remove), [Kubernetes](install-kubernetes.md#back-up-restore-upgrade-remove), [Linux](install-linux.md#back-up-restore-upgrade-remove), [Proxmox VE](install-proxmox.md#back-up-upgrade-from-files-remove). It works while Guildhall runs, and when it does not end with "Backup complete", the file is no backup.

The file holds the database and Guildhall's key files, so every login, all content with its answers, the Ludus key and the credentials of linked repositories. Keep it as safe as the server. It does not hold your settings and certificates: copy those too.

## Restore

A restore goes only into an installation without accounts, of the same release or a newer one, while Guildhall is stopped. It checks the whole file first. If it fails, everything is as it was, or it says what it could not put back and where that is.

- **The installation the backup came from must stay stopped.** Two copies would use one WireGuard identity and act on the same Ranges.
- Every login, API key and open publisher launch ends, so everyone signs in again and makes new keys.
- Whatever was done after the backup is undone. Check in People and Settings that a person disabled, an invite withdrawn, a password changed or reset, or a record reader removed since then is so again.

An open Simulation comes back as it was, with its people, submissions and Ranges, and nothing starts again by itself: a Range that is ready stays ready. What was still on its way goes on.

- A Range that was made after the backup for a launch the backup holds is found again by its ID and its marker, so no second one is made.
- A Range that the backup does not hold at all, or whose person got their first Range after the backup, stays in Ludus, where Guildhall cannot remove it. Compare the Ranges in Ludus with Active in Teach and with Ranges in the Forge, and delete by hand what nobody has.
- Submissions, feedback and people added after the backup are lost. Deploying or ending again what the backup shows as done is refused.

**To move between SQLite and Postgres**, back up, and restore into an empty installation on the other engine.

**To look at a backup while the original runs**, set `GUILDHALL_FENCED=true` in the copy's settings before its first start. It then calls no Ludus and runs no job.

## Go back to an older release

Guildhall brings its database up to date at the first start of a new release, and an older release never runs on a newer database. So back up before each upgrade. To go back, install the old release with an empty database and restore that backup.

### Move or rehearse recovery on another machine

1. Record the exact running release and verify its installation files. Keep the last known good backup and its matching settings untouched. Protect both as credentials. Transfer the backup separately from the settings, environment file, database access details, TLS keys, certificate chain and trusted CA files. Check transfer hashes through a trusted channel.
2. Start with an empty database and a fresh data directory. Isolate the destination from users, outbound integrations and Ludus. Keep it fenced during inspection. Never point it at the original database or share a writable volume. Stop Guildhall before restoring. A failed or interrupted restore needs a clean destination and the intact backup.
3. Restore on the matching release first. Review hostnames for both origins, certificates, proxy trust, sign-in callbacks and database TLS. Check learner notebooks and reports, former members, reviewer drafts, released marks and completion receipts. Restart and repeat the checks. Use test accounts for the rehearsal.
4. Before reopening, reconcile changes made since the backup against an independent record. Reapply erasures, disabled accounts, removed memberships, withdrawn invitations and record-reader revocations. Confirm old sessions and API keys fail. Revoke or rotate external credentials separately. Reissue only the access still approved. Keep the copy closed if you cannot account for later changes.
5. Stop the original before enabling jobs or routing traffic to the replacement. Keep one active installation per service identity. If the upgrade fails, restore the pre-upgrade backup and settings with the matching older program in fresh storage. Reconcile changes again before switching traffic back.
