# The database

By default all records are in one SQLite file, `guildhall.db` in Guildhall's data folder. Keep that folder on a local disk, not a network file system. Copy it only with `guildhall backup`: a plain copy made while Guildhall runs can miss the newest changes.

One Guildhall at a time uses a database, on either engine. A second one waits, says so in its log, and starts when the first has stopped.

## Postgres

Guildhall uses a Postgres (tested with 18) when `DATABASE_URL` names one. It needs a database of its own, empty at the first start, and a user that owns it.

- **Beside Guildhall on Docker**: [two lines in `.env`](install-docker.md#postgres).
- **On Kubernetes**: [CloudNativePG](install-kubernetes.md#postgres-with-cloudnativepg), or a Secret with the URL of any other.
- **Elsewhere**: set the URL, with TLS:

  ```bash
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

**To move between SQLite and Postgres**, back up, and restore into an empty installation on the other engine.

**To look at a backup while the original runs**, set `GUILDHALL_FENCED=true` in the copy's settings before its first start. It then calls no Ludus and runs no job.

## Go back to an older release

Guildhall brings its database up to date at the first start of a new release, and an older release never runs on a newer database. So back up before each upgrade. To go back, install the old release with an empty database and restore that backup.
