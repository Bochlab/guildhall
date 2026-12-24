# Audit and records

Both are kept in Guildhall's database and in its backups, and an Admin reads them.

## The audit

It keeps what people did to the installation: sign-ins and refusals, invites, reset links, roles, approvals, Assignments, settings, the Ludus connection, Range destroys, exports, and reads of the audit itself. It holds no passwords, tokens, answers or launch links.

Read it in the browser you are signed in with, at `<GUILDHALL_URL>/api/audit`, newest first. Filters:

| Filter | Example |
|---|---|
| `action`, whole or up to a dot | `action=catalog.` |
| `principal`, who did it, also with an API key; `operator` is a command on the host | `principal=sam@example.com` |
| `target` | `target=range:40` |
| `outcome`: `ok`, `denied`, `failed` | `outcome=denied` |
| `correlation`, the `X-Request-Id` of an answer | `correlation=<id>` |
| `since`, `until` | `since=2026-12-18T00:00:00Z` |
| `limit`, up to 500, and `before` for the next page | `before=<next of the last answer>` |

It keeps 1,000,000 events of what was done, about 200 MB, and `oldest` is the time of the first. Past that number the oldest events of whoever has the most go, so what one account does in a loop pushes out only its own. Refusals are kept apart, the newest 100,000, so however many there are they push out nothing that was done. The same refusal of the same person within an hour is one event: `times` says how often it came and `last` when. So are a person's sign-ins, sign-outs and Course launches, each kind by itself: the event names the first launch, and the learning records have them all. It is a record for operators, not proof: whoever has the database can change it.

### What happened to a Range

`/api/audit?target=range:40` tells the story of one Range. It begins with `range.destroy`, with who and a reason: `owner`, `instructor`, `admin`, `lifetime` (its Range Lifetime ended), `ludus_user_removed` or `person_deleted`. A Range that still waited in the Launch Queue has `owner_left_queue`, `instructor_left_queue` or `admin_left_queue` instead. What Guildhall did next has the same correlation:

| Event | Meaning |
|---|---|
| `range.destroy_retry` | someone pressed Destroy again |
| `range.destroy_sent`, `range.destroy_unanswered` | Ludus answered the delete, or did not in time |
| `range.destroy_retrying` | a step failed, and Guildhall tries again later |
| `range.destroy_gave_up` | it stopped trying: look at the Range in Ludus, then press Destroy again |

One event ends it:

| Event | Meaning |
|---|---|
| `range.destroyed` | Ludus confirmed that the Range is gone |
| `range.found_absent` | Ludus has no such Range, and Guildhall knows of no delete it sent |
| `range.not_ours` | another Range has the ID, and was left alone |
| `range.destroy_cancelled` | the Range never reached Ludus |
| `range.server_gone` | an Admin [gave up the Ludus server](ludus.md#a-lost-or-reinstalled-ludus-server) it was on |

## Learning records

They stay until someone erases them. A person with any history cannot be deleted, and People says what they hold. Disable them: they can no longer sign in, and their records stay.

### Export

An export captures a snapshot. After 24 hours the API stops serving it. Guildhall deletes expired snapshots when it saves another export. Until then, the data remains in the database and can enter backups.

An Admin can use these endpoints.

- `POST /api/records/exports` with `{"kind": "results", "filters": {}}` answers its `id` and `total`.
- `GET /api/records/exports/<id>?after=0&limit=500` reads a page. `next` is the `after` of the next one, and `complete` is true on the last.

| Kind | What it holds | Filters |
|---|---|---|
| `results` | every Attempt, signed Exam, Course standing and completed Campaign, with people by ID only | `person`, `course`, `version`, `since`, `until` |
| `statements` | every xAPI statement of one person, as stored | `person` (required), `version`, `since`, `until` |

`GET /api/records/actors` gives the email and xAPI actor for each ID. Treat it and a `statements` export as personal data, and share `results` without them.

### Other systems

In Settings an Admin can give another system a read-only key to the records, over xAPI at `<GUILDHALL_URL>/xapi`, or have each new statement copied to another record store.

### Erase a person

Guildhall has no complete erasure command. Disable the account in People to stop sign-in. Finish outstanding work and destroy the person's Guildhall Ranges before removing the account.

Deleting a row from `people` alone leaves identifying data behind. Before using Guildhall with real learners, plan how you will find and handle each of these records.

- Forge revisions, Git author and committer details, submissions, approvals and Exam sign-offs can hold names or email addresses independently of the account.
- Audit events, stored export snapshots, downloaded files and backups can identify people. Restoring a backup can bring those records back.
- Other systems can hold copies. Check record readers, destination record stores and any LMS that launched the learner's work. Removing a reader ends future access and leaves earlier copies with that system.
