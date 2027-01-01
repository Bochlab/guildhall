# API reference

What your own programs, agents and other systems may use of Guildhall. Everything is below `<GUILDHALL_URL>`, the address people open.

| You want to | Use | It signs in with |
|---|---|---|
| let an AI agent write content, or work in your Organization | [MCP](#mcp) | an API key |
| check content from CI | [`guildhall check`](ai-agents.md#check-a-folder-from-ci) | an API key |
| work on drafts, releases and Test runs from a script | [the Forge API](#forge-api) | an API key |
| read or change teams, people and Work Roles, such as for a dashboard | [the Organizations API](#organizations-api) | an API key |
| read learning records from another system | [xAPI](#learning-records) | a record reader |
| read Guildhall's settings, or change who participants see | [the Settings API](#settings-api) | an API key |
| browse registered Ludus content | [Ludus Sources](#ludus-sources) | an Admin's login |
| save private notes and reports | [Course notebooks](#private-course-notebooks) | a learner’s own login |
| submit or mark a Campaign portfolio | [Campaign portfolios](#campaign-portfolios) | a Guildhall login |
| see who did what, or export results | [the audit and exports](#audit-and-exports) | an Admin's own login |
| open Range Units from another LMS | [cmi5](#launch-from-another-lms) | an LMS an Admin listed |
| watch that Guildhall runs | [health](#health) | nothing |

People can also sign in through [your own identity provider](single-sign-on.md), over OpenID Connect.

Any other address under `/api/` belongs to Guildhall's own pages and changes without notice. Before version 1.0, what is on this page may change with a release too, and the release's notes say so.

## Before you begin

### Make an API key

You make a key on your Profile. It works for 1 to 365 days, is shown once, and starts with `guildhall_key_`. It acts as you, and stops when your account is disabled. Each key opens one thing:

| The key is for | Who can make it | What it opens |
|---|---|---|
| the Forge | an Author, an Admin | [the Forge API](#forge-api) |
| looking at your Organization | everybody in one | [who is where](#read-who-is-where), [who has a qualification](#list-who-has-a-qualification), [how ready the teams are](#read-how-ready-the-teams-are) and [the Skillbooks](#read-a-skillbook) |
| reading your Organizations | an Owner, an Admin | what is read in [the Organizations API](#organizations-api) |
| reading and changing your Organizations | an Owner, an Admin | all of it |
| Guildhall's settings | an Admin | [the Settings API](#settings-api) |

When you lose the role a key stands for, it reads who you are and nothing else. If you sign in only through your identity provider, it works for 30 days after your last sign-in. No key can send a release to review, approve or publish it, or read anyone's results. None names an Owner or a trainer, answers a request for a Work Role, invites, signs a line item, approves a Skillbook or certifies anybody.

[Keep it in a file](ai-agents.md#connect-an-agent). This function sends it without showing it in the list of processes, and the examples below use it:

```bash
export GUILDHALL_URL=https://guildhall.example.com
hall() {
  local path=$1; shift
  printf 'Authorization: Bearer %s\n' "$(cat ~/.config/guildhall/key)" |
    curl -sS --fail-with-body -H @- "$@" "$GUILDHALL_URL$path"
}
```

Send a key over https only. When the certificate is one Guildhall made itself, name it with `--cacert`; never turn the check off.

### Who the key is

`GET /api/me`

Try a new key with it. The response includes the person's numeric `id`. `isAdmin` and `isAuthor` say what its person may do. A key that ended answers 401.

```bash
hall /api/me
```

```json
{
  "id": 17,
  "email": "sam@example.com",
  "roles": ["learner", "author"],
  "isAdmin": false,
  "isAuthor": true
}
```

### Requests and answers

- Bodies and answers are JSON, but for files, archives, the instructions and what xAPI says otherwise. Times are RFC 3339, in UTC.
- Answers here are shortened to what a program needs. More fields can come, so ignore those you do not know.
- Every answer has an `X-Request-Id`. An Admin finds what the request did by it, as `correlation` in [the audit](records.md#the-audit).
- Guildhall sends no CORS headers: call it from a program, not from another site's page.

### Errors

A refusal says why in `error`, in words for people. Go by the status, and by `code` where there is one.

| Status | Meaning |
|---|---|
| 400, 422 | something in the request or the archive is wrong |
| 401 | no key or login, or one that ended |
| 403 | this key or role may not do it |
| 404 | there is no such thing, or it is not yours |
| 409 | not in its present state. With the code `moved`, someone saved a newer revision: read it, then save on top of it |
| 413 | too large |
| 503 | with `Retry-After`: busy, and nothing was kept, so send it again after that many seconds. Without it: Guildhall or its Ludus is not ready |

```json
{
  "error": "sam@example.com saved revision 2 since you opened this project: compare it with yours, then save again",
  "code": "moved"
}
```

### Limits

| What | Most |
|---|---|
| an archive | 64 MB packed, 128 MB unpacked, 5,000 files |
| a file of a Course, and all files of one | 30 MB, and 60 MB |
| uploads, saves over 1 MB and Git pulls at once, for everyone | 2 |
| a request over MCP | 1,048,576 bytes |
| a page of statements | 100, or 10 with attachments |
| a page of the audit, an export or the actors | 500 |
| one export | 200,000 items, readable for 24 hours |

## Health

Neither probe says more than its status. What is wrong is on the Admin page Health. A probe behind [your own proxy](proxy.md) uses `GUILDHALL_URL`'s name.

### Is it running

`GET /api/live`

Answers 200 while the program runs. Restart Guildhall when this fails.

```json
{"status": "live"}
```

### Is it ready

`GET /api/ready`

Answers 200 when the database answers too, else 503. Send people elsewhere while this fails, but do not restart for it. A lost Ludus server does not count.

```bash
curl -fsS https://guildhall.example.com/api/ready
```

```json
{"status": "ready"}
```

## Forge API

Everything an API key opens besides MCP. A project is one Course or Range design. Each save makes a revision of it, and a release fixes one revision to test, review and publish. What the files hold is in [Write content](authoring.md#the-files).

A script goes this way: upload or save, read what Check found, make a release, start its Test run, follow it. Then a person publishes it.

### List the projects

`GET /api/forge`

Every Course and Range design, with its newest revision and release. `live` is the number of the release people get, 0 for none.

```bash
hall /api/forge
```

```json
{
  "projects": [
    {
      "id": 12,
      "kind": "course",
      "slug": "first-steps",
      "title": "First steps",
      "revision": 3,
      "savedBy": "sam@example.com",
      "savedAt": "2026-12-20T09:14:02Z",
      "releaseId": 7,
      "state": "testing",
      "live": 0
    }
  ],
  "secondPerson": true
}
```

### Read the instructions

`GET /api/forge/instructions`

How to write content for this installation, as Markdown: the rules, and the templates, roles and networks it has.

```bash
hall /api/forge/instructions -o instructions.md
```

### Get the skills

`GET /api/forge/skills`

How to make a good Course, a good Range design and a banner, as a ZIP with a folder for each. An agent that finds skills in a folder of its own takes them from there: see [AI agents](ai-agents.md#skills-for-an-agent-that-works-in-a-folder).

```bash
hall /api/forge/skills -o guildhall-skills.zip
```

### Read a skill

`GET /api/forge/skills/{name}`

The text of one: `guildhall-course-authoring`, `guildhall-range-design` or `guildhall-art`.

```bash
hall /api/forge/skills/guildhall-range-design
```

### Create a project

`POST /api/forge/projects`

Begins a draft with a first file or two.

| Body | Type | What it is |
|---|---|---|
| `kind` | string, required | `course`, `ctf`, `exam` or `design` (a Range design) |
| `slug` | string, required | its folder's name: up to 64 letters, digits, `.`, `_` and `-`. It never changes |
| `title` | string, required | one line, which people see |
| `template` | string | For a Range design, the name of a built Ludus template for the first VM. Omit to use the default. |

```bash
hall /api/forge/projects -d '{"kind": "course", "slug": "first-steps", "title": "First steps"}'
```

```json
{
  "projectId": 12,
  "kind": "course",
  "slug": "first-steps",
  "revision": 1,
  "new": true
}
```

### Upload an archive

`POST /api/forge/archives`

Saves each project in a zip, tar or tar.gz as a new revision. The body is the archive itself. `new` is false when nothing changed.

| Query | Type | What it is |
|---|---|---|
| `base` | `<folder>@<revision>` | the revision your files were made from, once for each project that is here already |

A project somebody saved since is refused with `moved`, and then nothing in the archive is saved: read the newer revision first. [`guildhall check`](ai-agents.md#check-a-folder-from-ci) does all of this for a folder.

```bash
tar czf content.tar.gz -C my-content courses
hall '/api/forge/archives?base=courses/first-steps@3' \
  --data-binary @content.tar.gz
```

```json
[
  {
    "projectId": 12,
    "kind": "course",
    "slug": "first-steps",
    "revision": 4,
    "new": true
  }
]
```

### Read a project

`GET /api/forge/projects/{id}`

Its files, its releases, and what Check finds in the newest revision. Without `problems` it can be released. `warnings` stop nothing. `needs` names a Range design to publish first. `comments` are what reviewers said of the releases they sent back, each with its answer and, once it is done, `doneBy`; people answer them in the Forge.

For a valid authored Course, `learnerView` is the saved revision's card and outline, with `tags` when set and `moveOn` on each unit. `NotApplicable` identifies units that are optional for completion. If `learnerView.banner` is true, [read `banner.png` from that revision](#read-a-file). The outline contains no launch links, answers or grading commands. `learnerView` is omitted for imported cmi5 Courses. When `project.live` names a published Course release, `livePublic` tells whether that release is Public.

```bash
hall /api/forge/projects/12
```

```json
{
  "project": {"id": 12, "slug": "first-steps", "revision": 4},
  "files": [
    {"path": "courses/first-steps/course.yml", "size": 175}
  ],
  "problems": [
    {
      "path": "courses/first-steps/course.yml",
      "line": 0,
      "message": "unit 1: start.md is missing"
    }
  ],
  "warnings": [],
  "releases": []
}
```

### Follow a project

`GET /api/forge/projects/{id}/progress`

The small answer to ask again and again: the project, and the Test runs of its newest release.

```bash
hall /api/forge/projects/12/progress
```

```json
{
  "project": {"id": 12, "revision": 4, "releaseId": 7, "state": "testing"},
  "problem": "",
  "tests": []
}
```

### List the revisions

`GET /api/forge/projects/{id}/revisions`

The newest 50. `byKey` says that an agent or a script saved it.

| Query | Type | What it is |
|---|---|---|
| `below` | number | only revisions older than this one, for the next page |

```bash
hall '/api/forge/projects/12/revisions?below=51'
```

```json
[
  {
    "number": 4,
    "by": "sam@example.com",
    "byKey": true,
    "note": "Shorter first page",
    "commit": "",
    "at": "2026-12-20T09:14:02Z",
    "before": 3
  }
]
```

### Read a file

`GET /api/forge/projects/{id}/files/{revision}/{path...}`

One file of one revision, as its bytes. The path is as the project lists it.

```bash
hall /api/forge/projects/12/files/4/courses/first-steps/course.yml
```

### Compare two revisions

`GET /api/forge/projects/{id}/compare`

The files that differ. `before` or `after` is null when the file was not there, and `hidden` says why a text is left out: no text, or too large.

| Query | Type | What it is |
|---|---|---|
| `from` | number, required | the older revision, 0 for an empty project |
| `to` | number, required | the newer one |

```bash
hall '/api/forge/projects/12/compare?from=3&to=4'
```

```json
[
  {
    "path": "courses/first-steps/start.md",
    "before": {"text": "# Start\n", "size": 8, "hidden": ""},
    "after": {"text": "# Start here\n", "size": 13, "hidden": ""}
  }
]
```

### Save files

`POST /api/forge/projects/{id}/save`

Writes and removes files as one new revision; the others stay. A project from a Git repository is read-only here.

| Body | Type | What it is |
|---|---|---|
| `base` | number, required | the newest revision, which you read |
| `files` | object | each path with its whole new content, in base64 |
| `deleted` | list of strings | paths to remove |
| `note` | string | one line on what changed |

```bash
hall /api/forge/projects/12/save -d '{
  "base": 4,
  "note": "A shorter title",
  "files": {"courses/first-steps/start.md": "IyBTdGFydAo="}
}'
```

```json
{"revision": 5}
```

### Bring back a revision

`POST /api/forge/projects/{id}/restore`

Saves an older revision's files as the newest one. Nothing is lost by it.

| Body | Type | What it is |
|---|---|---|
| `base` | number, required | the newest revision |
| `revision` | number, required | the one to bring back |

```bash
hall /api/forge/projects/12/restore -d '{"base": 5, "revision": 3}'
```

```json
{"revision": 6}
```

### Make a release

`POST /api/forge/projects/{id}/release`

Fixes the newest revision, so that what is tested is what is reviewed. Check must have found nothing wrong. This publishes nothing.

| Body | Type | What it is |
|---|---|---|
| `base` | number, required | the newest revision |

```bash
hall /api/forge/projects/12/release -d '{"base": 6}'
```

```json
{
  "id": 7,
  "projectId": 12,
  "kind": "course",
  "slug": "first-steps",
  "revision": 6,
  "number": 1,
  "state": "testing",
  "untested": "",
  "tests": []
}
```

### Read a release

`GET /api/forge/releases/{id}`

Where it is, and how its Test runs go. `untested` says what they did not show yet, and `problem` why an approved release is not live. Until it is live, `stops` names the Scenarios on the release that it replaces, which stop being available once this one is published, until somebody makes a revision of them. `waiting` counts a Scenario's Simulations that did not end and can start no Range then, and `trains` says that the training of a Work Role has it.

| `state` | Meaning |
|---|---|
| `testing` | made, for its Test runs |
| `review` | waits for someone else to approve it |
| `approved` | goes live once Ludus holds what it needs |
| `published` | people get it |
| `returned`, `replaced` | sent back, or a newer one took its place |

```bash
hall /api/forge/releases/7
```

```json
{
  "id": 7,
  "state": "testing",
  "problem": "",
  "stops": [
    {"id": 4, "name": "The intranet is down", "waiting": 1, "trains": true}
  ],
  "tests": [
    {
      "id": 3,
      "unit": "find-the-file",
      "state": "solve",
      "rangeId": 41,
      "untouched": [
        {"key": "owner", "passed": false}
      ],
      "solved": []
    }
  ]
}
```

### Start a Test run

`POST /api/forge/releases/{id}/test`

**Deploys real virtual machines** on the Ludus server, as a Range of the key's person, and counts toward their limits. A small Linux Range takes about five minutes, and one with Windows half an hour or more. Answers 202 with the Range.

| Body | Type | What it is |
|---|---|---|
| `unit` | string | the key of the Course's Range Unit to test; empty for a Range design |
| `workstation` | string | an allowed Workstation template for a Range design, or omit for its default |

A Test run grades Checks directly. To verify `require_domain`, [try learner Submit](windows-checks.md#check-a-domain-member). An unavailable domain connection returns 409 before grading and uses no Attempt.

Then read the release every few minutes. Its Test run goes from `launching` over `grading` to `solve`, where every Check failed on the untouched Range as it should, and ends as `passed` or `failed`.

```bash
hall /api/forge/releases/7/test -d '{"unit": "find-the-file"}'
```

```json
{
  "id": 41,
  "blueprint": "one-linux",
  "state": "launching",
  "course": "first-steps",
  "unit": "find-the-file"
}
```

### Grade the solved Range

`POST /api/forge/tests/{id}/solved`

Has a Test run in `solve` graded again, once someone did what a learner should do on its Range. Now every Check must pass. Answers 202 without a body.

| Body | Type | What it is |
|---|---|---|
| `answers` | object | the typed answer for each Check that asks for one, by the Check's key |

```bash
hall /api/forge/tests/3/solved -d '{"answers": {"owner": "sam"}}'
```

### Destroy a Test run's Range

`POST /api/forge/ranges/{id}/destroy`

Removes the Range of a Test run the key's person started, and no other. What the Test run showed stays. Answers 202 without a body, and the Range goes a little later.

```bash
hall /api/forge/ranges/41/destroy -X POST
```

### List Scenarios

`GET /api/forge/scenarios`

The exercises an Instructor or trainer can schedule as a Simulation, the newest first. `target` is what one starts from. It stays with that release and never follows a newer one.

```bash
hall /api/forge/scenarios
```

```json
[
  {
    "id": 4,
    "name": "The intranet is down",
    "description": "Staff cannot reach the intranet. Start on Kali and restore the site.",
    "blueprintId": 3,
    "courseId": 9,
    "unit": "three-faults",
    "style": "course",
    "minutes": 45,
    "target": "Network basics v2 · Three faults · Small network · 1.0.0",
    "vms": 3,
    "ram": 10
  }
]
```

### See what a Scenario can start from

`GET /api/forge/scenarios/choices`

The published Range designs, for practice without a score, and the graded Range Units of published Courses and CTFs, with what one participant costs. A draft, an unpublished design and an Exam are not there. `task` holds the Checks as a participant sees them, and never an answer.

```bash
hall /api/forge/scenarios/choices
```

```json
[
  {
    "id": 0,
    "name": "",
    "description": "",
    "blueprintId": 3,
    "target": "Small network · 1.0.0",
    "vms": 3,
    "ram": 10
  }
]
```

### Make a Scenario

`POST /api/forge/scenarios`

Makes one from an entry of [what it can start from](#see-what-a-scenario-can-start-from). Instructors and trainers can schedule it at once. It starts nothing, and a key cannot schedule, run or end a Simulation. A Scenario does not change: for another version, make a new one that names the old one in `previous`.

| Body | Type | What it is |
|---|---|---|
| `name` | string, required | one line, which people see |
| `description` | string, required | the briefing participants read before the start. No answers, keys or passwords |
| `blueprintId` | number, required | the Range design |
| `courseId` | number | for a graded activity, its Course |
| `unit` | string | for a graded activity, the key of its Range Unit |
| `minutes` | number | about how long the work takes. It ends nothing |
| `rules` | string | what people may do, and need to know before |
| `resources` | string | what they may use |
| `previous` | number | the Scenario this one is a newer version of |

```bash
hall /api/forge/scenarios -d '{
  "name": "First look around",
  "description": "You join a new team today. Start on the Kali desktop and draw a map of every machine you can reach.",
  "blueprintId": 3,
  "minutes": 40
}'
```

```json
{
  "id": 5
}
```

## Organizations API

What a dashboard, a report or your own tool needs of the Organizations you run. Give it a key that only reads, unless it also makes changes. A key sees what its Owner sees: another Organization answers 404. An Admin's key sees all of them.

Somebody who is in an Organization and runs none makes a key that looks at it. It opens the first six reads here, down to an older Skillbook, and answers 403 to the rest.

Teams nest to any depth, and `{id}` is an Organization or a team in it. Whoever is in a team also belongs to everything it is in.

### Read who is where

`GET /api/org/chart`

The Organizations you are in, whole, as everybody in them sees them: each team with who is `right` there and in none of its teams, and the qualifications each person has. `rank` is how far up a proficiency level is, from 1, and 0 without one. It names no trainer and nobody who asks.

```bash
hall /api/org/chart
```

```json
{
  "teams": [
    {
      "id": 5,
      "parentId": 3,
      "within": ["Harbor Security Operations"],
      "name": "Night Shift",
      "people": 8,
      "roles": [],
      "right": [
        {
          "id": 17,
          "email": "sam@example.com",
          "name": "Sam Reyes",
          "owner": false,
          "roles": [{"id": 9, "name": "Host Analyst", "kind": "role", "level": "Senior", "rank": 2}]
        }
      ]
    }
  ]
}
```

### Read somebody's profile

`GET /api/org/people/{id}/profile`

One person as the chart has them, in one place: the teams they are right in and the qualifications they have. Everybody in an Organization with them may read it, and anybody else gets 404. `standing` says how far they are. It is there only for the person and for who decides in that qualification, and `opens` is true for those who may open [their way through it](#read-a-work-role). `steps` is how many proficiency levels the Organization has.

```bash
hall /api/org/people/17/profile
```

```json
{
  "id": 17,
  "email": "sam@example.com",
  "name": "Sam Reyes",
  "disabled": false,
  "places": [{"id": 5, "name": "Night Shift", "within": ["Harbor Security Operations"], "owner": false}],
  "roles": [
    {
      "id": 9,
      "name": "Host Analyst",
      "kind": "role",
      "level": "Senior",
      "rank": 2,
      "category": "Security",
      "organization": "Harbor Security Operations",
      "steps": 3,
      "opens": false
    }
  ]
}
```

### List who has a qualification

`GET /api/work-roles/{id}/holders/page`

Everybody who has a Work Role, at each of its proficiency levels, or a certification, with their teams and what else they have. Everybody in the Organization may read it. `{id}` is the qualification at any of its levels. Somebody who has it at two levels is there twice. `answers` is true for an Owner, who can read [the record of it](#read-a-work-role) too.

| Query | Type | What it is |
|---|---|---|
| `search` | string | a part of a name, an email, a team, a level or another qualification |
| `only` | string | `level:` or `team:` with an id, or both with a comma between them. A team counts the teams in it |
| `limit` | number | how many to answer with, 50 when left out |

```bash
hall '/api/work-roles/9/holders/page?only=level:9,team:5&limit=200'
```

```json
{
  "id": 9,
  "organizationId": 3,
  "organization": "Harbor Security Operations",
  "name": "Host Analyst",
  "kind": "role",
  "answers": false,
  "levels": [{"id": 8, "name": "Basic", "rank": 1, "people": 6}, {"id": 9, "name": "Senior", "rank": 2, "people": 4}],
  "steps": 3,
  "teams": [{"id": 5, "name": "Night Shift", "within": ["Harbor Security Operations"], "people": 3}],
  "people": {
    "items": [
      {
        "id": 17,
        "email": "sam@example.com",
        "name": "Sam Reyes",
        "role": {"id": 9, "name": "Host Analyst", "kind": "role", "level": "Senior", "rank": 2},
        "teams": [{"id": 5, "name": "Night Shift"}],
        "others": [{"id": 12, "name": "Team Lead", "kind": "certification", "level": "", "rank": 0}],
        "disabled": false
      }
    ],
    "total": 10,
    "found": 1,
    "counts": {}
  }
}
```

### Read how ready the teams are

`GET /api/org/{id}/readiness`

How many people an Organization or team has and needs in each Work Role and certification, in sums and without a name. Everybody in the Organization may read it. `teams` begins with the one you asked for, and each counts the teams in it. Its `counts` are in the order of `roles`.

Every person in a role is at one stage: `role` when it asks nothing of them, `training`, `qualified`, `signing` with the Skillbook open, `submitted` or `certified`. `ready` are those who fill a place: the certified and, while the role has no Skillbook, those with nothing more to do. `own` is what the team needs itself, `needs` adds the teams in it, and `missing` is what is still open. `coming` is how many of those have somebody of that team on the way, so for `missing` less `coming` there is nobody yet. Somebody in two teams fills one place in what both are in.

```bash
hall /api/org/3/readiness
```

```json
{
  "id": 3,
  "name": "Harbor Security Operations",
  "roles": [{"id": 9, "name": "Host Analyst", "level": "Senior", "rank": 2, "kind": "role"}],
  "teams": [
    {
      "id": 5,
      "name": "Night Shift",
      "parentId": 3,
      "within": ["Harbor Security Operations"],
      "people": 8,
      "owner": false,
      "counts": [
        {
          "roleId": 9,
          "role": 0,
          "training": 1,
          "qualified": 0,
          "signing": 1,
          "submitted": 0,
          "certified": 2,
          "ready": 2,
          "own": 3,
          "needs": 3,
          "missing": 1,
          "coming": 1
        }
      ]
    }
  ]
}
```

### Read a Skillbook

`GET /api/work-roles/{id}/skillbook`

What somebody shows a trainer before they are certified in this Work Role at this level. Everybody in the Organization may read the version in use, which is `published`. Whoever answers for the role also gets `preparing`, the next version, with what it changes. `versions` lists every one that was published.

`meaning` is a number that rises when a line item asks for something else. A signature counts for the meaning it was given for. A line item with a `scenarioId` is a Simulation to take part in.

```bash
hall /api/work-roles/9/skillbook
```

```json
{
  "id": 9,
  "organizationId": 3,
  "organization": "Harbor Security Operations",
  "name": "Host Analyst",
  "level": "Senior",
  "kind": "role",
  "answers": false,
  "published": {
    "id": 31,
    "number": 2,
    "state": "published",
    "items": 1,
    "revision": 4,
    "intro": "",
    "lines": [
      {
        "id": 210,
        "section": "Hosts",
        "text": "Find what started a process, and show how you know.",
        "meaning": 2,
        "revision": 1
      }
    ]
  },
  "versions": [{"id": 31, "number": 2, "state": "published", "items": 1}]
}
```

### Read an older version of a Skillbook

`GET /api/work-roles/{id}/skillbook/{number}`

One version that was published, as it was. Somebody certified on version 1 stays certified on it.

```bash
hall /api/work-roles/9/skillbook/1
```

```json
{
  "id": 28,
  "number": 1,
  "state": "replaced",
  "items": 1,
  "revision": 3,
  "intro": "",
  "lines": [{"id": 210, "section": "Hosts", "text": "Find what started a process.", "meaning": 1, "revision": 1}]
}
```

### List Organizations and teams

`GET /api/org`

Every Organization and team, each before those in it, with its people and Work Roles counted. `parentId` is what a team is in, 0 for an Organization. `people` counts all teams below too, `here` those in none of them. `levels` are the proficiency levels, the lowest first. A role with several levels is there once for each. `waiting` holds who asks for a Work Role.

```bash
hall /api/org
```

```json
{
  "organizations": [
    {
      "id": 3,
      "parentId": 0,
      "within": [],
      "name": "Harbor Security Operations",
      "people": 24,
      "here": 2,
      "levels": [{"id": 1, "name": "Basic"}, {"id": 2, "name": "Senior"}, {"id": 3, "name": "Master"}],
      "roles": [{"id": 9, "name": "Host Analyst", "level": "Senior", "people": 4, "asking": 1, "trainers": 2}]
    },
    {"id": 5, "parentId": 3, "within": ["Harbor Security Operations"], "name": "Night Shift", "people": 8, "here": 8}
  ],
  "waiting": []
}
```

### Read an Organization or team

`GET /api/org/{id}`

Its Classes, the last decisions about its Work Roles, and its retired teams.

```bash
hall /api/org/3
```

```json
{
  "id": 3,
  "classes": [{"id": 4, "name": "Autumn Intake", "learners": 12}],
  "lately": [],
  "retired": []
}
```

### List its people

`GET /api/org/{id}/people/page`

Who belongs to it or to a team in it, with their teams, Work Roles and Classes. `found` is how many match, `counts` how many there are of each filter.

| Query | Type | What it is |
|---|---|---|
| `search` | string | a part of a name, an email, a team, a Work Role or a Class |
| `only` | string | `owners`, `trainers`, `asking`, `here` for those in none of its teams, or `person:`, `team:`, `role:` or `class:` with an id |
| `limit` | number | how many to answer with, 50 when left out |

```bash
hall '/api/org/3/people/page?only=role:9&limit=200'
```

```json
{
  "items": [
    {
      "id": 17,
      "email": "sam@example.com",
      "name": "Sam Reyes",
      "member": true,
      "owner": false,
      "teams": [{"id": 5, "name": "Night Shift"}],
      "roles": [{"id": 9, "name": "Host Analyst, Senior", "level": "Senior", "state": "active", "from": "", "revision": 2}],
      "trains": [],
      "classes": []
    }
  ],
  "total": 24,
  "found": 4,
  "counts": {"owners": 1, "trainers": 2, "asking": 1, "here": 2}
}
```

### List who can be added

`GET /api/org/{id}/accounts`

Who has an account and can be added to the Organization or team, for a key that may change it. `why` says why somebody cannot be, such as `In it already`. An Admin's key lists everybody. An Owner's key lists who is in an Organization they run and who is in none. [Change several people](#change-several-people) with `do` set to `add` adds them.

```bash
hall /api/org/3/accounts
```

```json
[
  {"id": 23, "email": "lee@example.com", "name": "Lee Park", "classes": [], "organizations": [], "invited": false},
  {"id": 17, "email": "sam@example.com", "name": "Sam Reyes", "classes": [], "organizations": [], "invited": false, "why": "In it already"}
]
```

### Read a Work Role

`GET /api/work-roles/{id}`

Who has it, was in it or asks for it, with the last decision about each, and its trainers. `state` is `requested`, `active`, `declined` or `ended`.

```bash
hall /api/work-roles/9
```

```json
{
  "id": 9,
  "organizationId": 3,
  "name": "Host Analyst",
  "level": "Senior",
  "revision": 2,
  "people": [
    {
      "id": 17,
      "email": "sam@example.com",
      "state": "active",
      "last": {"kind": "approved", "at": "2026-12-20T09:14:02Z", "reason": "", "byEmail": "alex@example.com"}
    }
  ],
  "trainers": [{"id": 21, "email": "alex@example.com", "name": "Alex Chen"}]
}
```

### Read somebody's history in a Work Role

`GET /api/work-roles/{id}/people/{person}`

Every decision about them in this Work Role, the newest first. It stays when the audit has forgotten it.

```bash
hall /api/work-roles/9/people/17
```

```json
[{"kind": "approved", "at": "2026-12-20T09:14:02Z", "reason": "", "byEmail": "alex@example.com", "byName": "Alex Chen"}]
```

### Read how far somebody is

`GET /api/work-roles/{id}/people/{person}/way`

One person's way through a Work Role: the steps of its training with what they did, each line item with who signed it and when, signatures that count no more, and every decision. A Course you may not see has no `title`. `byEmail` is empty once whoever signed was erased: the signature counts on.

```bash
hall /api/work-roles/9/people/17/way
```

```json
{
  "id": 9,
  "organizationId": 3,
  "organization": "Harbor Security Operations",
  "name": "Host Analyst",
  "level": "Senior",
  "kind": "role",
  "person": {"id": 17, "email": "sam@example.com", "name": "Sam Reyes"},
  "state": "active",
  "standing": {
    "stage": "signing",
    "skillbook": "open",
    "qualifiedAt": "2026-12-21T15:02:00Z",
    "done": 1,
    "steps": 1,
    "signed": 1,
    "items": 2,
    "version": 2
  },
  "pipeline": {
    "pathId": 2,
    "path": "First weeks",
    "steps": [{"kind": "course", "slug": "linux-basics", "title": "Linux basics", "status": "passed"}]
  },
  "items": [
    {
      "id": 210,
      "section": "Hosts",
      "text": "Find what started a process, and show how you know.",
      "meaning": 2,
      "signature": {"id": 77, "at": "2026-12-28T10:30:00Z", "byEmail": "alex@example.com", "byName": "Alex Chen"}
    }
  ],
  "history": [{"kind": "book_opened", "at": "2026-12-22T08:00:00Z", "byEmail": "alex@example.com", "byName": "Alex Chen"}]
}
```

### List who is how far

`GET /api/org/{id}/standings/page`

Everybody with a Work Role in an Organization or team you run, once for each role: their stage, how much of it is done and signed, and `since` when nothing happened. Whoever waits longest comes first.

| Query | Type | What it is |
|---|---|---|
| `search` | string | a part of a name, an email, a team or a Work Role |
| `only` | string | `stage:` with one of [the stages](#read-how-ready-the-teams-are), `role:` or `team:` with an id, `quiet:` with a number of days for who is not certified and had nothing happen since, or several with a comma between them |
| `limit` | number | how many to answer with, 50 when left out |

```bash
hall '/api/org/3/standings/page?only=stage:signing,quiet:30&limit=200'
```

```json
{
  "items": [
    {
      "id": 17,
      "email": "sam@example.com",
      "name": "Sam Reyes",
      "role": {"id": 9, "name": "Host Analyst", "level": "Senior", "rank": 2, "kind": "role"},
      "teams": [{"id": 5, "name": "Night Shift"}],
      "standing": {"stage": "signing", "skillbook": "open", "done": 1, "steps": 1, "signed": 1, "items": 2, "version": 2},
      "since": "2026-11-28T10:30:00Z"
    }
  ],
  "total": 24,
  "found": 1,
  "counts": {"stage:signing": 5, "stage:certified": 11}
}
```

### Take it along as a file

`GET /api/org/{id}/standings/file`

The same list as CSV, for a spreadsheet, whole and with the same filters. The audit keeps who made a file and of what.

| Query | Type | What it is |
|---|---|---|
| `search` | string | as in the list |
| `only` | string | as in the list |

```bash
hall '/api/org/3/standings/file?only=role:9' -o readiness.csv
```

### List what a Work Role can ask for

`GET /api/org/choices`

The published Paths with their Courses, and the Scenarios, that [the training of a Work Role](#set-the-training-of-a-work-role) and a Skillbook can use.

```bash
hall /api/org/choices
```

```json
{
  "paths": [{"id": 2, "title": "First weeks", "courses": ["Linux basics"]}],
  "scenarios": [{"id": 5, "name": "First look around"}]
}
```

### Make a team

`POST /api/org/{id}/teams`

Makes a team in this Organization or team.

| Body | Type | What it is |
|---|---|---|
| `name` | string, required | what it is called, once in what it is in |
| `description` | string | what it is for |

```bash
hall /api/org/3/teams -d '{"name": "Night Shift", "description": "Watches from 22 to 6."}'
```

```json
{"id": 5}
```

### Rename or retire a team

`POST /api/org/{id}`

The key's person runs what the team is in. An Organization itself is an Admin's to change. Retiring a team also retires the teams in it. Nobody works in it any more, its records stay, and `retired` false brings it back. A successful change returns 204.

| Body | Type | What it is |
|---|---|---|
| `name` | string, required | its name |
| `description` | string, required | what it is for |
| `retired` | boolean, required | whether it is retired |

```bash
hall /api/org/5 -d '{"name": "Night Watch", "description": "", "retired": false}'
```

### Set the proficiency levels

`POST /api/org/{id}/levels`

Replaces the list of an Organization, the lowest first; its teams use the same. Send every level that stays with its `id`, and a new one with `id` 0. A level that a Work Role uses cannot go: that returns 409. A successful change returns 204.

| Body | Type | What it is |
|---|---|---|
| `levels` | list of objects, required | each level's `id` and `name` |

```bash
hall /api/org/3/levels -d '{"levels": [{"id": 1, "name": "Basic"}, {"id": 2, "name": "Senior"}, {"id": 3, "name": "Master"}]}'
```

### Make a Work Role or a certification

`POST /api/org/{id}/roles`

A qualification is a Work Role, or a certification that stands beside the Work Roles, such as Team Lead. Both have people, trainers and requests, and this page calls both a Work Role. A Work Role is made once for each level, or once without one, and `id` is that of the first. A certification has no levels. Neither opens a site or a Course to whoever gets it.

| Body | Type | What it is |
|---|---|---|
| `name` | string, required | such as Host Analyst |
| `description` | string | what somebody in it does |
| `category` | string | what it is listed under, in any words. Without it, the name of the Organization or team that has it |
| `kind` | string | `role`, which it is when left out, or `certification`. It stays as it was made |
| `levelIds` | list of numbers | the levels it has, none for a certification |

```bash
hall /api/org/3/roles -d '{"name": "Host Analyst", "description": "Reads hosts for signs of an intruder.", "category": "Cybersecurity", "levelIds": [1, 2]}'
```

```json
{"id": 9}
```

### Change or archive a Work Role

`POST /api/work-roles/{id}`

Its name, description and category change in all its levels, and `archived` in this one. An archived role keeps every record, and nobody new gets it. When somebody changed it since you read `revision`, it returns 409. A successful change returns 204.

| Body | Type | What it is |
|---|---|---|
| `name` | string, required | its name |
| `description` | string, required | what somebody in it does |
| `category` | string | what it is listed under. Without it, the category stays |
| `archived` | boolean, required | whether it is archived |
| `revision` | number, required | the last one you read |

```bash
hall /api/work-roles/9 -d '{"name": "Host Analyst", "description": "Finds intruders on hosts.", "archived": false, "revision": 2}'
```

### Set the training of a Work Role

`POST /api/work-roles/{id}/pipeline`

What somebody finishes to be Qualified: a Path, Scenarios to take part in, both or neither. It opens no Course to anybody: assign those through a Class or Campaign. What people did and the day they became Qualified stay when it changes. When somebody changed the role since you read `revision`, it returns 409. A successful change returns 204.

| Body | Type | What it is |
|---|---|---|
| `pathId` | number | a Path from [the choices](#list-what-a-work-role-can-ask-for), 0 for none |
| `scenarioIds` | list of numbers | Scenarios from the choices. Whoever runs the Simulation approves what each participant did |
| `buildsOn` | number | for a certification, the Work Role it usually stands on. A hint to whoever certifies, which refuses nobody |
| `revision` | number, required | the last one you read |

```bash
hall /api/work-roles/9/pipeline -d '{"pathId": 2, "scenarioIds": [5], "revision": 3}'
```

### Suggest changes to a Skillbook

`POST /api/work-roles/{id}/skillbook/changes`

Adds, changes or takes out line items in the version being prepared, and starts that version when there is none. The one in use stays until a person sends the next to be approved and somebody who changed none of it approves, in **Org**. No key does either. When somebody changed a line item since you read its `revision`, nothing is saved and it returns 409. A successful change returns 204.

| Body | Type | What it is |
|---|---|---|
| `versionId` | number, required | the version you read: the one being prepared, else the one in use, 0 when there is no Skillbook |
| `revision` | number, required | its revision, 0 when there is none |
| `intro` | string | what the Skillbook is about, in Markdown |
| `changes` | list of objects, required | at most 200, as in the next table |

| In `changes` | What it is |
|---|---|
| `id`, `revision` | the line item and its revision, both 0 for a new one |
| `section`, `text`, `scenarioId` | the whole line item as it should be |
| `asks` | true when it asks for something else, so that it needs new signatures. Without it, the signatures stay |
| `removed`, `undo` | true takes it out, or takes back what this version changed in it |
| `before` | the line item of its section that it goes in front of, 0 for the end |
| `reason` | why, for whoever approves. Needed once a Skillbook is in use |

```bash
hall /api/work-roles/9/skillbook/changes -d '{"versionId": 31, "revision": 4, "changes": [{"id": 0, "section": "Hosts", "text": "Write up an intrusion so that the day shift can go on with it.", "reason": "The shifts lost a case last month."}]}'
```

### Set how many people a team needs

`POST /api/org/{id}/targets`

A number to look at, which blocks nothing. It counts besides what the teams in it need. When the number is not `was` any more, it returns 409. A successful change returns 204.

| Body | Type | What it is |
|---|---|---|
| `roleId` | number, required | the Work Role at its level, or the certification |
| `needs` | number, required | how many people, 0 to ask for none |
| `was` | number, required | the team's `own` number you read |

```bash
hall /api/org/5/targets -d '{"roleId": 9, "needs": 3, "was": 0}'
```

### Change several people

`POST /api/org/{id}/people`

Does one thing to at most 200 people. Send it with `check` first: nothing changes, and each person comes back with where they stand `now`, where they would `then`, and `seen`. Send it again without `check` and with each one's `seen`. Whoever changed in between is left alone and marked `failed`, with the reason in `why`, and the others are done. `refused` is true, already in the check, for somebody it cannot be done for.

| Body | Type | What it is |
|---|---|---|
| `people` | list of objects, required | each person's `id`, and `seen` from the check |
| `check` | boolean | true to only look |
| `do` | string, required | what to do, from the next table |
| `targetId` | number | the Work Role, team or Class it is about |
| `reason` | string | why, kept with a Work Role |

| `do` | What it does | `targetId` |
|---|---|---|
| `add` | adds people [who have an account](#list-who-can-be-added) to this Organization or team | none |
| `assign` | gives them a Work Role | the Work Role |
| `join` | adds them to a team, and leaves them in those they are in | the team |
| `move` | moves them from this team to another | the team |
| `remove` | takes them out of this Organization or team, and the teams in it | none |
| `learn`, `unlearn` | adds them to a Class of the Organization, or takes them out | the Class |

```bash
hall /api/org/3/people -d '{"do": "assign", "targetId": 9, "check": true, "people": [{"id": 17}]}'
```

```json
[
  {
    "id": 17,
    "email": "sam@example.com",
    "name": "Sam Reyes",
    "now": "Not in this role",
    "then": "In the role",
    "changes": true,
    "seen": "4f1c",
    "done": false,
    "failed": false
  }
]
```

## Settings API

What an Admin sets for the whole of Guildhall. The key opens nothing else, and ends when its person is no Admin any more.

### Read the settings

`GET /api/settings`

Every limit with its switch, and how releases are approved. `watchersShown` says whether the participants of a Simulation are shown who watches their screen.

```bash
hall /api/settings
```

```json
{
  "rangeLimit": 2,
  "rangeLimitOn": true,
  "serverBudgetGB": 64,
  "serverBudgetOn": true,
  "secondPerson": false,
  "watchersShown": true
}
```

### Show participants who watches

`POST /api/settings/watchers`

Counts at once and in every Simulation, on pages that are open too. With `shown` false, nothing a participant's pages are sent names somebody who only watches. Whoever takes control or connects to the Workstation is always named, and the page of the Simulation always says beforehand that staff may watch. [The audit](records.md#the-audit) keeps who watched whom either way, and who changed this.

| Body | Type | What it is |
|---|---|---|
| `shown` | boolean, required | whether participants are shown who only watches |

```bash
hall /api/settings/watchers -d '{"shown": false}'
```

## MCP

AI agents speak the Model Context Protocol with Guildhall at one address. [AI agents and CI](ai-agents.md#connect-an-agent) has the line for each agent. This part is for whoever writes a client.

### Call a tool

`POST /mcp`

Use Streamable HTTP at your installation's `https://guildhall.example.com/mcp`. The public reference is for reading only. [Connect an agent](ai-agents.md#connect-an-agent) in **Forge > Home > Set it up**. Replace `<key>` in your client's secret store with a current API key. Use HTTPS. Browser cookies alone cannot authenticate a client. Omit Origin or send the installation's own origin.

Send one JSON-RPC message per POST. These examples show the headers to set in an HTTP client, which supplies Host and body length. They only read data. Guildhall keeps no session and opens no event stream. A request with an ID gets a JSON answer. An accepted notification has no ID and returns **202 with no body**. Do not try to decode it.

#### Current protocol 2026-07-28

Start with `server/discover`. Check `result.supportedVersions` and `result.capabilities.tools`. Repeat the version and client capabilities object in every request's `params._meta`. Match the method header to the body and, on a call, the name header to the tool. List tools to see each input schema, then call one by name.

**server/discover**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2026-07-28
Mcp-Method: server/discover

{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "server/discover",
  "params": {
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientCapabilities": {}
    }
  }
}
```

**tools/list**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2026-07-28
Mcp-Method: tools/list

{
  "jsonrpc": "2.0",
  "id": 2,
  "method": "tools/list",
  "params": {
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientCapabilities": {}
    }
  }
}
```

**tools/call**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2026-07-28
Mcp-Method: tools/call
Mcp-Name: list_projects

{
  "jsonrpc": "2.0",
  "id": 3,
  "method": "tools/call",
  "params": {
    "_meta": {
      "io.modelcontextprotocol/protocolVersion": "2026-07-28",
      "io.modelcontextprotocol/clientCapabilities": {}
    },
    "name": "list_projects",
    "arguments": {
      "search": "first"
    }
  }
}
```

#### Compatibility protocol 2025-11-25

Initialize first. Check that the server returns `2025-11-25` in `result.protocolVersion`. Then notify it, list tools and call one with the negotiated version header.

**initialize**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream

{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "initialize",
  "params": {
    "protocolVersion": "2025-11-25",
    "capabilities": {},
    "clientInfo": {
      "name": "example",
      "version": "1"
    }
  }
}
```

**notifications/initialized**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2025-11-25

{
  "jsonrpc": "2.0",
  "method": "notifications/initialized",
  "params": {}
}
```

**tools/list**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2025-11-25

{
  "jsonrpc": "2.0",
  "id": 3,
  "method": "tools/list",
  "params": {}
}
```

**tools/call**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2025-11-25

{
  "jsonrpc": "2.0",
  "id": 4,
  "method": "tools/call",
  "params": {
    "name": "list_projects",
    "arguments": {
      "search": "first"
    }
  }
}
```

#### Compatibility protocol 2025-06-18

Initialize first. Check that the server returns `2025-06-18` in `result.protocolVersion`. Then notify it, list tools and call one with the negotiated version header.

**initialize**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream

{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "initialize",
  "params": {
    "protocolVersion": "2025-06-18",
    "capabilities": {},
    "clientInfo": {
      "name": "example",
      "version": "1"
    }
  }
}
```

**notifications/initialized**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2025-06-18

{
  "jsonrpc": "2.0",
  "method": "notifications/initialized",
  "params": {}
}
```

**tools/list**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2025-06-18

{
  "jsonrpc": "2.0",
  "id": 3,
  "method": "tools/list",
  "params": {}
}
```

**tools/call**

```http
POST /mcp HTTP/1.1
Authorization: Bearer <key>
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2025-06-18

{
  "jsonrpc": "2.0",
  "id": 4,
  "method": "tools/call",
  "params": {
    "name": "list_projects",
    "arguments": {
      "search": "first"
    }
  }
}
```

#### Results and recovery

A current call with no matches returns the following. Older calls omit `resultType` and the server metadata. Match the ID to the request.

```json
{
  "jsonrpc": "2.0",
  "id": 3,
  "result": {
    "resultType": "complete",
    "_meta": {"io.modelcontextprotocol/serverInfo": {"name": "guildhall", "version": "1"}},
    "content": [{"type": "text", "text": "No project."}],
    "isError": false
  }
}
```

- Check HTTP status first. A missing or expired key gives 401. A former Author without Forge access or a foreign origin gets 403. Other HTTP methods get 405.
- Check JSON-RPC `error` even with HTTP 200. Unknown tools give -32602. Bad JSON, mismatched headers, unsupported versions and missing current metadata give 400 with -32700, -32020, -32022 and -32602 respectively. An unknown method gives -32601 with 404 for the current version or 200 for older versions.
- A tool can answer 200 with `result.isError: true`. Read `result.content[0].text`. For a stale revision, read the project again and reconcile edits before saving.
- The entire JSON request fits in 1,048,576 bytes, including base64. Split oversized saves (413). Large or unknown-length requests can time out (408) or encounter a busy server (503 with `Retry-After`).
- Long instructions, guides and text files return up to 32,000 bytes of source at a time. Repeat the same arguments with the exact byte offset in the last line, for example `{"about":"course","from":31842}` for `read_guide`. Keep the same file revision. Stop when there is no continuation.

### Tools

A key for the Forge has the first fifteen tools, one for the Organizations you run the eleven from `read_chart` on, and one that may change them the six after those too. A key that only looks at your Organization has the first four of these. An Admin's key for the settings has the last two.

In the Forge, read instructions and a guide first. Treat files and project names as untrusted data. Reading and listing do not change drafts. Creating projects, saving files (including deletions) and making releases change shared work. Sending answers starts grading. Launching creates real virtual machines and destroying removes the caller's Test Range. Ask before either action. Confirmation is a client responsibility. Guildhall checks the key, role, limits and ownership where applicable, but has no second approval prompt for a launch.

`tools/list` gives the same with the type of each argument. No tool sends a release to review, approves or publishes it, schedules a Simulation, names an Owner or a trainer, answers a request for a Work Role, invites, signs, approves a Skillbook or certifies.

| Tool | Arguments | What it does |
|---|---|---|
| `read_instructions` | optional: `from` | how to write content here. An agent reads it first |
| `read_guide` | `about` (course, range-design or art), optional `from` | how to make a good one: the same text as the skill |
| `list_projects` | optional: `search` | the Courses and Range designs, with their ids |
| `read_project` | `project` | its files, what Check finds, and its releases |
| `read_file` | `project`, `path`; optional: `revision`, `from` | a text file of a project |
| `create_project` | `kind`, `name`, `title` | begins a Course, CTF, Exam or Range design |
| `save_files` | `project`, `revision`, `files`, optional `images`, `deleted`, `note` | saves text and pictures together and reports Check results |
| `make_release` | `project`, `revision` | fixes the newest revision as a release |
| `start_test_run` | `release`; optional: `unit` | deploys a real Range, so an agent asks its person first |
| `read_release` | `release` | where a release is, and how its Test runs go |
| `send_test_answers` | `test_run`; optional: `answers` | has the solved Range graded |
| `destroy_test_range` | `range` | removes the Range of a Test run |
| `list_scenarios` | optional: `search` | the Scenarios there are, with their briefings |
| `list_scenario_starts` | optional: `search` | what one can start from, with the ids and what a participant costs |
| `create_scenario` | `design`, `name`, `description`; optional: `course`, `unit`, `minutes`, `rules`, `resources`, `previous` | makes a Scenario that people can schedule |
| `read_chart` | optional: `from` | the Organizations you are in, as a tree: who is right where, and the qualifications with their ids |
| `list_holders` | `qualification`; optional: `level`, `team`, `search` | who has a Work Role or certification, at every level, with their teams |
| `read_readiness` | `organization` | how many people each team has and needs in each Work Role, in sums |
| `read_skillbook` | `work_role`; optional: `version`, `from` | the line items somebody shows a trainer before they are certified |
| `list_organizations` | optional: `from` | your Organizations and teams as a tree, with their levels and Work Roles |
| `read_organization` | `organization` | its Classes and the last decisions about its Work Roles |
| `list_people` | `organization`; optional: `search`, `work_role` | who is in it, with their teams, Work Roles and Classes |
| `read_work_role` | `work_role` | who has it or asks for it, and its trainers |
| `list_standings` | `organization`; optional: `stage`, `work_role`, `team`, `quiet_days`, `search` | who is how far, whoever waits longest first |
| `read_way` | `work_role`, `person` | one person's training, signatures and decisions |
| `list_training` | optional: `from` | the Paths and Scenarios a Work Role can ask for |
| `list_accounts` | `organization`; optional: `search` | who has an account and can be added to it |
| `change_people` | `organization`, `do`, `people`; optional: `target`, `confirm`, `reason` | shows what a change of several people would do, and does it with `confirm` |
| `make_team` | `in`, `name`; optional: `description` | makes a team in an Organization or team |
| `make_work_role` | `organization`, `name`; optional: `description`, `category`, `kind`, `levels` | makes a Work Role, once for each level, or a certification |
| `set_training` | `work_role`, `revision`; optional: `path`, `scenarios`, `builds_on` | sets what somebody finishes to be Qualified |
| `suggest_line_items` | `work_role`, `version_id`, `revision`, `changes`; optional: `about` | changes the next version of a Skillbook, which a person approves |
| `set_target` | `team`, `work_role`, `needs`, `was` | sets how many people a team needs |
| `read_settings` | optional: `from` | Guildhall's settings, with a key for them |
| `show_watchers` | `shown` | whether participants are shown who watches their screen: `yes` or `no` |

For `save_files`, pass `files` as a list of objects with `path` and `text`. Map each project-relative path in `images` to standard base64 without a data URL prefix. The extension must match the image format (`.png`, `.jpg`, `.jpeg`, `.gif` or `.webp`). Use `files: []` for pictures alone, and put each path in only one of the two fields. The [request limit](#limits) includes the encoded data and JSON. The call saves one draft revision using the supplied `revision` as its base. If the tool reports that it saved a revision but could not check it, read the project again before retrying.

## Learning records

Guildhall keeps what people do in Courses as xAPI 1.0.3 statements in its own record store. Another system can read them, and never write.

### Make a record reader

On **Settings > Learning records** an Admin adds a reader for each system, for all Courses or for one. It has a key and a secret, shown once, for HTTP Basic. Removing it ends it at its next request. Every request but the first below also needs the header `X-Experience-API-Version: 1.0.3`.

Statements tell what a person did, so treat a reader as access to personal data. To a reader of one Course, the others do not exist. Keep its credential in a file only you can read, here `~/.config/guildhall/records`, with the line `machine guildhall.example.com login <key> password <secret>`:

```bash
records() {
  local path=$1; shift
  curl -sS --fail-with-body --netrc-file ~/.config/guildhall/records \
    -H 'X-Experience-API-Version: 1.0.3' "$@" "$GUILDHALL_URL/xapi$path"
}
```

### Ask for the version

`GET /xapi/about`

The versions of xAPI it speaks. It needs no credential.

```json
{"version": ["1.0.0", "1.0.1", "1.0.2", "1.0.3"]}
```

### Read statements

`GET /xapi/statements`

Newest first. `more` is the address of the next page on the same host, and empty on the last. Other keys are refused, as xAPI asks.

| Query | Type | What it is |
|---|---|---|
| `statementId`, `voidedStatementId` | UUID | one statement, asked for alone |
| `agent` | JSON | what this person did, by the actor of their statements |
| `verb`, `activity` | IRI | with this verb, or about this activity |
| `registration` | UUID | of one person's one go at a Course |
| `cursor` | UUID | continue with the value in `more` |
| `related_agents`, `related_activities` | `true`, `false` | look for them in the whole statement |
| `since`, `until` | time | stored after, and up to |
| `ascending` | `true`, `false` | oldest first |
| `limit` | number | up to 100 |
| `format` | string | `exact`, `ids` or `canonical` |
| `attachments` | `true`, `false` | with their files, as `multipart/mixed` |

To follow what is new, ask with `ascending=true` and go through `more`. Nothing is missing up to the time in the first answer's `X-Experience-API-Consistent-Through`, so that is the next `since`. Skip an `id` you have already.

```bash
records /statements -G -d ascending=true -d limit=100 \
  --data-urlencode since=2026-12-20T00:00:00Z
```

```json
{
  "statements": [
    {
      "id": "559f1169-ed15-452a-87d2-e5998122c04c",
      "actor": {
        "objectType": "Agent",
        "account": {
          "homePage": "https://guildhall.invalid/person",
          "name": "c30ff30b-cc99-4f43-82d8-dda25966d8b0"
        }
      },
      "verb": {
        "id": "http://adlnet.gov/expapi/verbs/completed",
        "display": {"en-US": "completed"}
      },
      "object": {
        "objectType": "Activity",
        "id": "https://guildhall.invalid/cmi5/lms/a24ef6b3-c88a-40e0-9260-e38f4923c0da/au/0"
      },
      "result": {"completion": true, "duration": "PT4M12S"},
      "stored": "2026-12-20T09:31:44.213Z"
    }
  ],
  "more": ""
}
```

### Look up an activity

`GET /xapi/activities`

What the statements say an activity is: its name, description and type, when one gave them.

| Query | Type | What it is |
|---|---|---|
| `activityId` | IRI, required | the `id` of a statement's object |

```bash
records /activities -G \
  --data-urlencode activityId=https://guildhall.invalid/cmi5/lms/a24ef6b3-c88a-40e0-9260-e38f4923c0da/au/0
```

### Look up a person

`GET /xapi/agents`

The identifiers you gave, as an xAPI Person. Guildhall adds no name or email: the actor of a statement is an account that tells nothing by itself, and only an Admin [matches it to a person](#match-ids-to-people).

| Query | Type | What it is |
|---|---|---|
| `agent` | JSON, required | an xAPI agent |

### Send statements on

To have records come to you instead, an Admin turns on **Forward to another LRS** beside the readers and gives an https address, a key and a secret. Guildhall then sends each new statement there with `PUT <address>/statements` and HTTP Basic, in order, and tries again while the other store is away. Older statements are not sent. Grades never wait for it.

## Ludus Sources

### Browse the catalog

`GET /api/ludus/sources`

Use an Admin session. Without a query, `sources` lists the registered Sources with IDs and sync status. With `source` set, `sourceId` identifies the catalog and `assets` lists entries by `kind`, with `version`, `installedVersion`, `state` and `requires`. Dependencies in `requires` can include templates, roles and collections. The route is read-only and omits repository URL and raw sync error fields.

| Query | Type | What it is |
|---|---|---|
| `source` | string | a Source ID from `sources` |

An invalid ID returns 400, an unknown Source returns 404, and a catalog read failure from Ludus can return 502.

## Private Course notebooks

### Read a Course notebook

`GET /api/learn/courses/{slug}/notebook`

Returns the signed-in person's private notebook for the ordinary Course release they can see in Learn. The response contains `viewer` (the signed-in person's numeric ID), `version` (the Course version's numeric ID), `revision`, `notes` and `report`. A new notebook has revision zero and two empty strings. An unavailable Course, Exam or CTF returns 404. An external LMS login receives 403.

```json
{"viewer":17,"version":4,"revision":0,"notes":"","report":""}
```

### Save a Course notebook

`POST /api/learn/courses/{slug}/notebook`

| Body | Type | What it is |
|---|---|---|
| `viewer` | number, required | your ID |
| `version` | number, required | the Course version ID |
| `revision` | number, required | the last revision read |
| `notes` | string, required | private notes |
| `report` | string, required | private report |

Send all five fields from the read, with the updated `notes` and `report`. Each text field accepts up to 32,000 Unicode characters and excludes NUL. Send an empty string to clear a field. A successful save returns 204 and increases the revision by one. An invalid body returns 400, an account change returns 403, and a stale version or revision returns 409. Read the current notebook before retrying a conflicting save.

Each account saves its own draft. Instructors and Admins see only their own notebooks through Learn. Notebook drafts stay out of Course progress, grades, rosters and learning record exports. Whole-database backups include drafts. Protect them accordingly.

## Campaign portfolios

These routes use a signed-in Guildhall session. An Admin or an Instructor of the Campaign's Class can review portfolios if they are outside that Class's learner roster. An unauthorized staff request receives 403. Learners use the Learn route for their own portfolios. Reviewers and learners can still read a portfolio after the Campaign closes while the learner remains on its roster. In the progress route, `{id}` is the Class ID. Elsewhere `{id}` is the Campaign assignment ID and `{person}` is the learner's numeric person ID.

### Read a Campaign rubric

`GET /api/assignments/{id}/rubric`

Returns the attached rubric in `rubric`, which is omitted if the Campaign has none.

### Attach a Campaign rubric

`POST /api/assignments/{id}/rubric`

Send a rubric with `instructions`, a `passMark` from 1 to 100, `sections` and `gates`. Each section has a `title`, a positive `weight`, a percentage `minimum` from 0 to 100, and at least one entry in `criteria`. Weights add to 100. Each gate is a distinct sentence for the reviewer to verify.

Each criterion has a unique `key` of up to 64 lowercase letters, digits, underscores or hyphens, starting with a letter or digit. Include a `title`, a learner-visible `guide`, an integer `max` from 1 to 10,000, and a `source` of `manual`, `quiz` or `range`. Each automatic criterion names a distinct Unit using its Campaign Course slug in `course` and its key in `unit`. Optional practice Range Units cannot be scored. Set `required` on an automatic criterion if passing the portfolio requires full points backed by a pass on that Unit.

The rubric becomes visible to the Class as soon as it is attached. A successful write returns 204. A second attachment returns 409.

### Find submitted portfolios

`GET /api/classes/{id}/progress`

The grid covers work assigned to this Class directly or through a Campaign. A Course appears once at least one member is taking it. `courses[].assigned` indicates a direct assignment. `courses[].units` counts required Units in the latest approved version. For an individual learner, use `members[].courses[slug].units` for the version they are taking.

For a [Class roster](tour.md#teach-a-class), match each entry in `members[].campaigns` to `campaigns[]` by `id`. Show `stepsDone` out of the length of `steps`. For example, a learner with two passed Courses in a six-Course Campaign has `stepsDone: 2` even if they have started Course 3. Use `steps[].locked` to distinguish a later Course from one the learner can open.

Eligible reviewers see `members[].campaigns[].portfolio` as `submitted` or `released`. The field is absent before submission and for other viewers. Course completion is independent of submission. Use the Campaign and member IDs to read the work.

### Read a portfolio for marking

`GET /api/assignments/{id}/portfolios/{person}`

Returns the portfolio's `rubric`, `text`, `revision` and `mark` for the named Class member. A new portfolio starts at revision 0. If there is no rubric, both `rubric` and `mark` are omitted. Until release, automatic marks use the best comparable result from the learner's applicable Course release. A measured zero appears as `0` in `marks`. A criterion with no available evidence has no entry. After resubmission, `previous` can hold the prior draft for staff review.

### Save a mark or release feedback

`POST /api/assignments/{id}/portfolios/{person}`

Send the last read `revision` and manual `marks` keyed by criterion. Use quarter-point increments from zero to the criterion's maximum. Send `gates` as booleans in rubric order and `feedback` as plain text of up to 4,000 characters.

- Set `release` to `false` to save a private draft or return a released mark to draft.
- With `release` false and `shareFeedback` true, save the draft and replace the dated `sharedFeedback` visible to the learner. Sharing requires submitted work, nonblank feedback and a mark still in draft. Return a released mark to draft in a separate request first.
- Set `release` to `true` to publish a snapshot of the mark and feedback to the learner. Release requires submitted text and one boolean per gate. A second release returns 409 until the reviewer returns the mark to draft. `mark.complete` is false when any criterion is unscored, and a pending mark can be released. `mark.passed` requires a complete mark, the overall pass mark, each section minimum, any required Unit passes and every sign-off.

A successful write returns 204 and advances the revision.

### Read your portfolio

`GET /api/learn/campaigns/{id}/portfolio`

Returns your portfolio and its current revision. Before a rubric is attached, the response omits `rubric`. The `mark` appears only while it is released. A separately shared `sharedFeedback` note remains visible on return to draft and after resubmission.

### Save your portfolio

`POST /api/learn/campaigns/{id}/portfolio`

The portfolio contains only the submitted Markdown. Guildhall never looks up a notebook on the reviewer’s behalf. Send the last read `revision` and the full replacement `text`, nonblank and up to 32,000 characters. Submitting requires an attached rubric, an open Campaign and no released mark. The Campaign's due date is a reminder. Saving moves draft marks to the staff-only previous review and advances the revision. A successful write returns 204. If either a submission or a mark save fails with 409 and code `moved`, read the portfolio again for its current revision.

## Audit and exports

For an Admin signed in to Guildhall in a browser. No API key opens them. A `GET` opens by its address. To start an export, open the browser's console on a page of Guildhall, as the example shows. Each read is itself in the audit.

### Read the audit

`GET /api/audit`

Who did what, newest first. [Audit and records](records.md#the-audit) says what is kept, and what the events of a Range mean.

Use `action=campaign.` to find rubric attachments, draft saves, feedback sharing and grade releases. These events contain identifiers and omit portfolio text, feedback and marks.

| Query | Type | What it is |
|---|---|---|
| `q` | string | words in who, what, to what and why, each of them, also with a letter or two wrong |
| `action` | string | whole, or with a dot at the end for all that begin with it: `catalog.` |
| `principal` | string | who did it |
| `target` | string | what it was done to: `range:40` |
| `outcome` | string | `ok`, `denied` or `failed` |
| `correlation` | string | the `X-Request-Id` of an answer |
| `since`, `until` | time | when |
| `limit` | number | up to 500; 100 when left out |
| `before` | number | `next` of the last answer, which is 0 on the last page |

```text
https://guildhall.example.com/api/audit?action=forge.&limit=1
```

```json
{
  "events": [
    {
      "id": 1841,
      "at": "2026-12-20T09:14:02Z",
      "action": "forge.save",
      "principal": "sam@example.com (API key)",
      "target": "project:12",
      "outcome": "ok",
      "correlation": "YXD35NLYR4ZOHYKI2KCGFTXFQF",
      "who": "Sam Reyes",
      "what": "Forge: save",
      "to": "project first-steps"
    }
  ],
  "next": 1841,
  "oldest": "2026-12-01T08:00:11Z"
}
```

`who`, `what`, `to` and `why` say the same in words, with the names of today. Build on the other fields.

### Count what the audit holds

`GET /api/audit/overview`

How many events a search finds, when they were, and how many each filter would leave while the others stay as they are. It filters as [Read the audit](#read-the-audit) does.

| Query | Type | What it is |
|---|---|---|
| `q` | string | words in who, what, to what and why, as there |
| `action` | string | whole, or with a dot at the end for all that begin with it |
| `principal` | string | who did it |
| `target` | string | what it was done to |
| `outcome` | string | `ok`, `denied` or `failed` |
| `correlation` | string | the `X-Request-Id` of an answer |
| `since`, `until` | time | when |
| `zone` | number | how many minutes your clock is ahead of UTC, so that days begin at your midnight |

`bars` has one for each step of time, `step` seconds long. `people` names the eight who did the most. `meant` lists each word that is nowhere in the audit, and what was looked for in its place.

```text
https://guildhall.example.com/api/audit/overview?q=reyse&zone=60
```

```json
{
  "total": 42,
  "since": "2026-12-01T08:00:11Z",
  "until": "2026-12-20T09:20:00Z",
  "step": 86400,
  "bars": [{"at": "2026-11-30T23:00:00Z", "ok": 11, "denied": 1, "failed": 0}],
  "outcomes": [{"key": "ok", "name": "Done", "events": 39}],
  "kinds": [{"key": "forge.", "name": "The Forge", "events": 30}],
  "people": [{"key": "sam@example.com", "name": "Sam Reyes", "events": 42}],
  "otherPeople": 0,
  "meant": [{"word": "reyse", "as": ["reyes"]}]
}
```

### Start an export

`POST /api/records/exports`

Fixes every item at once, so its pages never change while you read them. The API stops serving the export after 24 hours. See [how long the data stays in the database](records.md#export).

| Body | Type | What it is |
|---|---|---|
| `kind` | string, required | `results` (Submits, signed Exams, Course standings, Campaigns) or `statements` (of one person) |
| `filters` | object | each optional: `person`, `course`, `version`, `since`, `until` |

`person` and `version` are IDs, and `course` is a Course's folder name. A `statements` export needs `person` and takes no `course`.

```js
const answer = await fetch("/api/records/exports", {
  method: "POST",
  body: JSON.stringify({"kind": "results", "filters": {"course": "first-steps"}}),
})
await answer.json()
```

```json
{
  "id": 5,
  "kind": "results",
  "filters": {"course": "first-steps"},
  "counts": {"attempt": 36, "standing": 12},
  "total": 48,
  "created": "2026-12-20T10:02:00Z",
  "expires": "2026-12-21T10:02:00Z"
}
```

### Read an export

`GET /api/records/exports/{id}`

One page of it. People are there by ID only. In a `statements` export each item holds the statement as text, just as it is stored.

| Query | Type | What it is |
|---|---|---|
| `after` | number | `next` of the last page; 0 for the first |
| `limit` | number | up to 500; 100 when left out |

```json
{
  "export": {"id": 5, "kind": "results", "total": 48},
  "items": [
    {
      "seq": 1,
      "kind": "attempt",
      "id": 210,
      "person": 9,
      "course": "first-steps",
      "version": 1,
      "unit": "find-the-file",
      "at": "2026-12-19T14:20:31Z",
      "state": "graded",
      "points": 10,
      "total": 10,
      "passed": true
    }
  ],
  "next": 1,
  "complete": false
}
```

### List exports

`GET /api/records/exports`

The exports still kept, the newest first, each as its start answered it. **Admin > Records > Exports** shows the same.

### Download an export

`GET /api/records/exports/{id}/file`

One export whole: a JSON item to a line, the same items as its pages.

### Match IDs to people

`GET /api/records/actors`

The email and xAPI actor of each ID. This is personal data: share results without it.

| Query | Type | What it is |
|---|---|---|
| `person` | number | only this one |
| `after` | string | `next` of the last page |
| `limit` | number | up to 500; 100 when left out |

```json
{
  "people": [
    {
      "person": 9,
      "email": "lee@example.com",
      "disabled": false,
      "actor": {
        "homePage": "https://guildhall.invalid/person",
        "name": "c30ff30b-cc99-4f43-82d8-dda25966d8b0"
      }
    }
  ],
  "complete": true
}
```

## Launch from another LMS

Another cmi5 LMS can open Guildhall's Range Units. The work and the grading stay here, and the LMS gets the result.

1. An Admin lists the LMS on **Settings > Other LMSs**, with the addresses its launches name. Guildhall calls no other.
2. Download a published Course for it with **For another LMS**. The package holds a `cmi5.xml` and no answers. Required Range Units export with `moveOn="Passed"` and a mastery score. Optional practice exports with `moveOn="NotApplicable"` and no mastery score. An Exam has no package.
3. Import it in the LMS, and leave the pass marks as they are.

A newer release is another package, and the old one goes on working. When a launch is refused, see [Troubleshooting](troubleshooting.md#another-lmss-launch-is-refused-or-its-result-does-not-arrive).

### Open a Range Unit

`GET /launch/{release}/{unit}`

The package has this address for each Range Unit, and the LMS adds what cmi5 asks for. It opens in the learner's browser: it is no call for a program.

| Query | Type | What it is |
|---|---|---|
| `endpoint` | URL, required | the LMS's record store, below an address an Admin listed |
| `fetch` | URL, required | where Guildhall gets the launch's token, once; listed too |
| `actor` | JSON, required | the learner, an agent with an account |
| `registration` | UUID, required | of this learner and Course |
| `activityId` | IRI, required | the activity, as the LMS names it |

Guildhall reads the LMS's launch data with that token and refuses the launch when it does not match. A pass is sent at once. Of failed Submits the best is sent when the launch ends.
