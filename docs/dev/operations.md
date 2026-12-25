# Running it

The audit, connections, backups, the database and what a release is made of.

## Operations

- The audit is local, allowlisted and capped at a million events of what was done. Refusals, which anyone can cause, are counted by the hour and have a cap of their own, so they cannot push those out. Sign-ins, sign-outs and launches, which any account can repeat at will, are counted by the hour too, one event for each person and kind. Past the cap the oldest events of whoever has the most go (`DropAuditEvents`), so no account pushes out another's. It holds no secrets, and every destroy keeps who, why and what was observed.
- `/api/live` and `/api/ready` are public and say nothing more; details need an Admin.
- **A connection on which nothing moves is closed** (`internal/server/steady.go`), so nobody holds many of them for nothing: 10 seconds for a request's header, a minute without a byte of a body or without the client taking any of an answer, 3 minutes between two requests, which is longer than Traefik and Caddy keep a quiet one. The minute begins again with each piece, so a large upload or download may take long, and while neither side has anything to move there is no limit: event streams, the console and a long call of an agent stay open. Whoever sends a byte a minute still holds a connection.
- **Guildhall reads its HTTPS certificate and key again every 10 seconds** (`internal/certs`), so both ports show a renewed pair to each new connection without a restart, and an open one goes on with what it began with. It reads the files rather than waiting for a file event, as Kubernetes renews a mounted Secret by swapping a link above them. A pair is taken whole or not at all: files that do not match or are cut off, and a certificate that expired or is not valid yet, are refused, the last good one stays, and Health and the log say why. At the start there is no last good one, so files that cannot be used end the program; a certificate outside its dates is served then, and Health reports it as down until it is valid or replaced.
- An older release never starts on a newer schema.
- A backup is one file with the database and Guildhall's own files (the key files too), made while Guildhall runs. It is a logical copy, table by table and the same for both engines, so it also moves an installation between them; it needs no `pg_dump` in the image. One of an older schema is restored as that and then brought to the newest. A restore changes all or nothing: it checks the whole file first, loads the rows, and moves the files to their places last, before the commit (when the answer to that is lost, it looks whether the rows are there, and puts the files back only when they are not), goes only into an installation without accounts, and never merges.

## The database

One schema in plain SQL (`internal/db/schema`) and one set of sqlc queries serve both engines. A later version adds a numbered file; a database newer than the program, or with tables that are not ours, is refused untouched.

- **modernc.org/sqlite**, because it is pure Go: the image stays static, without cgo. Postgres goes through the same `database/sql`, so nothing above `internal/db` knows the engine. What an engine lacks (lists, JSON fields, a person's day, case folding, sorting for people) is done in Go rather than twice in SQL.
- **One write transaction at a time on both engines.** What it has read stays true until it commits, which replaces every row lock and advisory lock. A write waits 10 seconds for its turn, then fails with a clear error. So hashing, Ludus, files and rendering stay out of write transactions; a test build fails one over 3 seconds, and over any limit set in `GUILDHALL_TEST_SLOW_WRITE`. Reads use connections of their own and never wait for a write.
- **One server per database**, held by a file lock, or on Postgres by a session lock on the one connection that writes. On the strength of it, claims and the jobs under way are kept in memory, so a crash leaves nothing to expire. A second server waits. When Postgres ends that connection (a restart, a failover), no other may take its place: the server writes nothing more, a request under way included, and ends within seconds. So a write is never cut short when its request goes away, as that would end the connection; Postgres itself ends a statement after 30 seconds, or 10 behind another program's lock, and the connection stays. A schema step and a restore have an hour, and 10 minutes for a lock. A Ludus call under way at that moment is what it is after a crash: its mark was written first, and the next server finds out what Ludus did.
- **Lost access ends what it opened** in the transaction that takes it away. `internal/db` sees to that itself: it knows the statements that can end access, checks every open launch before the commit, and refuses such a statement outside a transaction.
- **What Go stamps, Go's clock judges**: a query is given the time, and never compares with `now()`, as Postgres may run on another host.
- **Frozen content is kept by code, not by a trigger**: `TestNothingChangesFrozenContent` lists the tables and columns nothing may change (revisions, releases and their files, packages, Range designs, role archives) and fails when a statement that does appears.
- **Jobs** are rows, written in the transaction that makes the work needed and deleted when done. Each kind has a limit of its own, so jobs that hang hold up only their kind. A failure is tried again after 1, 16, 81 seconds and so on, 25 times over three weeks. A restart tries every waiting one at once, and that try is one more: it uses up none of the 25. Neither does a run cut off by its kind's time limit, which runs again soon. Giving a job up and saying so, such as marking its Range failed, is one transaction, so no Range is left moving with nothing to end it. An Attempt whose grading was given up shows as failed in Service health, where an Admin has it graded again.
- **Tests**: the Go server tests, both ADL suites and the launch by an independent LMS run on both engines. Only the server tests use the Postgres test URL, so CI runs the other Go packages once. The browser flows run on SQLite only: they test pages, which do not know the engine.
- SQLite runs in WAL mode with full syncs, so a grade that was answered survives a power cut.

## Packaging

- One Dockerfile makes the program for the image and for the archives, so every install runs the same build. Go cross-compiles for arm64, so nothing is emulated and no release tool is needed.
- The image is the program on distroless static (49 MB, 13 MB to download), by digest, with a read-only root, no capability and one volume. The program is its own health check.
- Every install is **one replica that stops before the next one starts** (`Recreate` in the chart): the jobs and claims are in memory and there is one WireGuard identity.
- The chart always has a volume, with Postgres too, as Guildhall's keys are there. An uninstall keeps it.
- Guildhall reads the Postgres CA file again for each new connection, because CloudNativePG renews its CA within 90 days and Kubernetes changes the mounted file under a running pod.
- The Linux service may use netlink (`AF_NETLINK`), as wireguard-go watches the routes; it has no other privilege. `guildhall backup` and the other commands there run by `runuser`, not `systemd-run`: SELinux keeps systemd from a file in root's home that the output goes to. So the program reads the service's settings itself, by systemd's rules (`cmd/guildhall/settings.go`): 3,000 random files gave the same as systemd 257. The wrapper opens the file as root and hands it down open, so its rights and SELinux label stay as they are. The Proxmox helper uses the same Linux installer in a dedicated container.
- Guildhall's own memory at rest was 27 to 36 MiB one minute after a start and 19 to 32 MiB after ten, on every way to install it, with Ludus connected. A login after a quiet start added about 20 MiB, still there three minutes later; the password's hash works in 19 MiB.

## Make a release

CI makes the files of a release on every pull request that changes more than text (`scripts/test.sh package`), so a tag finds nothing new. For a version such as v0.2.0:

1. In one pull request, name the version in `compose.yaml`, `charts/guildhall/Chart.yaml`, the guides and `releaseTarget` in `deploy/compose_test.go`, and write the notes, `docs/releases/v0.2.0.md`: what is new, what it needs, its known limits.
2. Merge it and push the tag on what the merge made. `.github/workflows/release.yml` refuses a tag that is not on `main`, whose files CI did not pass, or which name another version, and a full release without notes. It does not matter how the pull request was merged: the check compares files, not commits. The files gather in a draft, which a repeated run may replace; once the release is published a run refuses the tag, so no version ever changes. In the repository's settings, a rule for the tags `v*` keeps them from being moved or deleted.
3. A new package on GitHub starts private. Make it public in its settings once and run the job again.
4. Install it by each of the four guides, from the published files and without a checkout.
5. Look at the site. The release workflow moves the image's `latest` tag and publishes the site once the release is out, in a job of its own, so **Re-run failed jobs** repeats only that. A version with a hyphen, such as v0.2.0-rc.1, is a prerelease: it moves neither, and needs no notes.

For **v0.1.0** the pull request also takes out what says there is no release: the warning and **State of the project** in `README.md`, the notice in `site/layout.html`, **Supported versions** in `SECURITY.md`, the note in `docs/api.md`, the development builds in the install guides, and `AGENTS.md`, which also says there are no migrations. The repository's description changes on GitHub.

The release workflow signs where each file and the image come from with GitHub's own action (`actions/attest`), as a checksum beside a file says nothing about who made both. That is the one action beyond the checkout it uses.

## LXC updates

The host selects the guest and checks the archive against the adjacent checksum list before creating or touching a container. Only the guest unpacks it. The guest checks the transferred bytes and runs the same updater that a local operator runs as `update`. The updater takes a lock, checks a private copy, backs up the database and settings, and lets the Linux installer restart and check readiness. It never chooses a release over the network. The operator supplies a trusted build and its checksum list together.

A repeated healthy build skips the restart only when the program, service, installer and updater match. The saved installer digest covers the command wrapper that the installer generates. An update that was killed leaves its private folder, which holds the unpacked program and perhaps part of a backup; the next one deletes it. A failed upgrade leaves the backup in place for deliberate recovery. Automatically restoring a database could erase new work.
