# Audit and records

Both are kept in Guildhall's database and in its backups, and an Admin reads them.

## The audit

It keeps what people did to the installation: sign-ins and refusals, invites, reset links, roles, approvals, Assignments, settings, the Ludus connection, Range destroys, exports, and reads of the audit itself. It holds no passwords, tokens, answers or launch links.

Read it in **Admin > Records > Audit**, newest first.

![The audit searched for priya: a chart of the events over time, filters with their counts, and the events](assets/records.webp)

- **Search** for words in who did it, what happened, what it was done to and why: `sam certified`, `refused settings`. All of them have to be there, in any order. A name counts although the audit keeps only a number, and is the name of today.
- **A typing mistake is fine.** A word that is nowhere in the audit is taken for the closest names and words, and the page says which. Words under four letters and numbers have to be right.
- **The chart** counts the events over time. Drag across it to narrow the time. With the keyboard, move with the arrows, choose with Shift and press Enter.
- **Result, Kind and Who** say how many events each would leave, and choose one.
- **Choose an event** to read it as it is kept, with everything else the same request did.

The address of the page holds the search, so you can keep or share it with another Admin. Searching a full audit of a million events takes about a second, and a little longer with a typing mistake.

A script or a browser you are signed in with reads the same at `<GUILDHALL_URL>/api/audit`, with these filters:

| Filter | Example |
|---|---|
| `q`, the words of a search | `q=sam+certified` |
| `action`, whole, or with a dot at the end for all that begin with it | `action=catalog.` |
| `principal`, who did it, also with an API key; `operator` is a command on the host | `principal=sam@example.com` |
| `target` | `target=range:40` |
| `outcome`: `ok`, `denied`, `failed` | `outcome=denied` |
| `correlation`, the `X-Request-Id` of an answer | `correlation=<id>` |
| `since`, `until` | `since=2026-12-18T00:00:00Z` |
| `limit`, up to 500, and `before` for the next page | `before=<next of the last answer>` |

`<GUILDHALL_URL>/api/audit/overview` takes the same filters and [counts what they find](api.md#count-what-the-audit-holds).

### How long events stay in the audit

- **Activity**. Guildhall keeps 1,000,000 events (about 200 MB). The `oldest` field gives the first timestamp. At capacity, Guildhall drops the oldest events from the busiest account first.
- **Refusals**. The latest 100,000 refusals are stored separately so they cannot displace activity.
- **Repeated events**. Within an hour, the same refusal for one person appears once. Check `times` for the count and `last` for the latest occurrence. Sign-ins, sign-outs, Course launches and audit reads are grouped separately in the same way.

For every Course launch, check the learning records. The audit names only the first in a group.

> **Audit integrity.** Anyone with write access to the database can change the audit.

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

**Learn > Profile** shows your Level and XP. All Instructors and Admins can see those values in the people directory, including Instructors who do not teach your Classes. Other learners cannot read the directory. Directory access does not open another person’s Portfolio, notebook or Campaign submission. Staff use separate permissions for teaching and assessment.

In Learn, **Portfolio > Results** reads your own history in pages. A retained receipt or Attempt does not reopen a Course or grant a Range. Withdrawn content can appear as an unavailable release. A Simulation date is its scheduled start, even after replacement or cleanup. An ungraded run has no recorded score.

Filter by activity or earned milestones and open a record for evidence. A counted pass can differ from the latest Attempt. Technical failures and returned Attempts are labeled separately. A released Campaign submission grade is visible while you still belong to the Campaign. Returning it to draft removes it from Results. Older grades may lack a release date.

They stay until an Admin erases the person. **Delete** does not take a person with any history, and People says what they hold. Disable them: they can no longer sign in, and their records stay.

Campaign portfolios and grades are stored with their Campaign. Removing the Campaign deletes its rubric and portfolios. Learners keep their Course records and Campaign completion receipts. The audit records rubric attachment and staff marking actions under `campaign.`, without portfolio text, marks or feedback.

### Export

**Admin > Records > Exports** makes an export, lists those kept and downloads each as a file with one JSON record to a line. An export is a snapshot. Guildhall serves it for 24 hours, then deletes it from the database within 10 minutes, so a later backup does not hold it.

A script can do the same as an Admin:

- `POST /api/records/exports` with `{"kind": "results", "filters": {}}` answers its `id` and `total`.
- `GET /api/records/exports` lists those kept.
- `GET /api/records/exports/<id>?after=0&limit=500` reads a page. `next` is the `after` of the next one, and `complete` is true on the last.
- `GET /api/records/exports/<id>/file` downloads it whole.

| Kind | What it holds | Filters |
|---|---|---|
| `results` | Attempts, signed Exams, Course standings and Campaign completion receipts, with people by ID only | `person`, `course`, `version`, `since`, `until` |
| `statements` | every xAPI statement of one person, as stored | `person` (required), `version`, `since`, `until` |

`results` omits portfolio submissions and grades. Staff read them in [Campaign assessment](authoring.md#assess-a-campaign-portfolio).

`GET /api/records/actors` gives the email and xAPI actor for each ID. Treat it and a `statements` export as personal data, and share `results` without them.

### Other systems

In Settings an Admin can give another system a read-only key to the records, over xAPI at `<GUILDHALL_URL>/xapi`, or have each new statement copied to another record store.

### Erase a person

In **Admin > People** open the person, **Disable** them, then **Erase with records**. The window says what goes and what stays, and asks for their email. Guildhall refuses while they have a Range or a Submit is being graded, and says which. It cannot be undone.

It deletes their Ludus user first, so while Ludus does not answer they stay there as **Erasing**, unable to sign in. A Ludus user an Admin linked is unlinked and stays in Ludus.

| Goes | Stays |
|---|---|
| the account, its logins and API keys | what they made that others use, as by an "erased person": Forge saves, releases, approvals, Assignments, sign-offs |
| their Attempts, Exam results, Course registrations, statements, Campaign receipts, portfolios and grades, and reports on units | the audit of what they did, as by an "erased person"; what was done to them, by their ID |
| their places in Classes, Assignments and Scoreboards | that they were erased, when and by whom, with their ID |
| every export kept, as any may hold them | |

Class results, Scoreboards and counts are then of the people who are left. An Admin manages the Assignments they made, and approves a release they helped to make: with a new account they would look like anyone else.

Guildhall cannot reach these, so handle each yourself:

- **The free space of a Postgres** can hold deleted rows until its own cleanup (`VACUUM`) uses it again. In SQLite they are overwritten at once.
- **Backups made earlier** hold the person, and restoring one brings them back. Delete those backups or let them expire. After a restore, erase the person again.
- **Text people wrote**, such as a name in a Course page, a note on an Exam or a commit message, stays as it is.
- **Git repositories** keep their commits. A pull reads the name of a commit's author again.
- **Another record store** keeps the statements it was sent or read. **An LMS** that launched them keeps its own results.
- **Files someone downloaded**, and Guildhall's own log, which names people by email.
- Ranges they held in Ludus that Guildhall did not make.
