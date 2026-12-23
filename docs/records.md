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

It keeps the newest 1,000,000 events of what was done, about 200 MB, and `oldest` says how far back that goes. Refusals are kept apart, the newest 100,000, so however many there are they push out nothing that was done. The same refusal of the same person within an hour is one event: `times` says how often it came and `last` when. It is a record for operators, not proof: whoever has the database can change it.

### What happened to a Range

`/api/audit?target=range:40` tells the story of one Range. It begins with `range.destroy`, with who and a reason: `owner`, `admin`, `lifetime` (its Range Lifetime ended), `ludus_user_removed` or `person_deleted`. What Guildhall did next has the same correlation:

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

An export is fixed when it starts, and expires after 24 hours. As an Admin:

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

1. Disable them in People, and destroy their Ranges.
2. Stop Guildhall, and delete their row of the table `people` in the database. On SQLite, run `PRAGMA foreign_keys = ON` first. Their registrations, statements and receipts go with it.
3. Delete every export taken, the audit lines that name them, and every backup that holds them.
