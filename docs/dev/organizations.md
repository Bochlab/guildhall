# Organizations, Work Roles and Skillbooks

**This is a plan. None of it is built yet.** The [build order](#build-order) says what each batch brings. A batch that ships changes this page in the same pull request: what is built is described as it runs, and its words move to the [glossary](glossary.md).

An organization uses Guildhall to bring people into a work role: first training, then supervised work signed off by somebody who knows the job, then a certification that says they can work alone. The organization decides what a role asks for. Guildhall sets no deadlines, no minimum numbers and no requirements for trainers.

## The way through a role

```mermaid
flowchart TD
    ask["Learner asks for a role<br/>or an Owner assigns it"] -->|"Owner or trainer approves"| pipe["Pipeline<br/>Courses, Classes, Simulations"]
    pipe -->|"all of it done"| qual["Qualified<br/>works with supervision"]
    qual --> askbook["Learner asks for the Skillbook"]
    pipe -.->|"may ask early"| askbook
    askbook -->|"Owner or trainer approves"| book["Skillbook open<br/>trainers sign line items<br/>and Simulations"]
    book -->|"everything signed"| submit["Learner submits<br/>for certification"]
    submit -->|"Owner certifies"| cert["Certified<br/>may work alone"]
    submit -.->|"Owner sends it back<br/>with a reason"| book
```

- **A Skillbook never opens by itself.** The learner asks for it, even before the pipeline is finished. Whoever approves sees what is unfinished and decides.
- **A role can leave stages out.** One without a pipeline starts at the Skillbook. One without a Skillbook ends at Qualified.
- **Qualified** is recorded once the pipeline is done. An Owner or a trainer can also record it with a reason, for somebody who learned the job elsewhere.
- **Certified is for good.** No new version, changed Path or changed Course reopens it or takes it away.
- **A person can hold any number of roles**, in one Organization or several.
- **There are no levels.** "Basic host analyst" and "Senior host analyst" are two roles with two names.

## Words

| Word | Meaning |
| --- | --- |
| Organization | A department or team with its own Owners, people, Work Roles and reports. One Guildhall can hold many. |
| Owner | Runs one Organization or more. It is not a server role: an Owner reads no server settings. |
| Work Role | A job somebody is trained for, in one Organization. It gives no access to a site or a private Course. |
| Trainer | A checkbox on a person, for one Work Role. They sign its line items and run its Simulations. They need not be an Instructor. |
| Pipeline | What a Work Role asks before Qualified: a Path and any Simulations. It gives no access: private Courses are assigned through a Class or Campaign, as today. |
| Skillbook | The list of what somebody must show on the job in a Work Role. |
| Line item | One thing in a Skillbook to show and have signed. A required Simulation is a line item too. |

## Who does what

```mermaid
flowchart LR
    subgraph people["People"]
        learner["Learner"]
        trainer["Trainer"]
        instructor["Instructor"]
        author["Author"]
        owner["Owner"]
        admin["Admin"]
    end
    learner --> learn["Learn<br/>ask for a role, follow it, submit"]
    trainer --> org["Org<br/>roles, Skillbooks, people, reports"]
    owner --> org
    trainer --> teach["Teach<br/>Classes and Simulations"]
    instructor --> teach
    author --> forge["Forge<br/>Courses, Paths, Scenarios"]
    admin --> adminsite["Admin<br/>server, connections, first Owner"]
```

| | Trainer of the role | Owner of the Organization | Instructor | Admin |
| --- | --- | --- | --- | --- |
| Approve a request for a role or Skillbook | yes | yes | no | yes |
| Assign a role without a request | no | yes | no | yes |
| Mark a trainer | in that role | yes | no | yes |
| Remove a trainer | no | yes | no | yes |
| Sign a line item | yes | only as a trainer | no | only as a trainer |
| Run a Simulation of the role | yes | assign who runs it | no | yes |
| Suggest a change to a Skillbook | yes | yes | no | yes |
| Approve that change | when none of it is theirs | yes | no | yes |
| **Certify** | no | **yes** | no | no |
| Add people to the Organization | no | yes | no | yes |
| Name an Owner | no | yes | no | yes |
| Remove the last Owner | no | no | no | yes |

**Nobody approves, signs, marks or certifies themself**, whatever else they are. An Admin who must certify is first named an Owner, which the audit keeps. A Skillbook change is the one exception: a sole Owner can approve their own, as otherwise it could never be published.

A trainer opens Org with the Work Roles they train, and Teach with Simulations alone. An Owner opens Org with their Organizations and manages the learners of the Classes these own. Neither gains grades, other Classes or people's records elsewhere.

## Where it shows

| Site | What is new |
| --- | --- |
| **Org**, a sixth site | *Home*: what waits for this person, which is requests, Skillbook changes to review and people ready to certify. *Work Roles*: the pipeline, Skillbook, trainers and people of each. *People*: members, invites and their Classes. *Reports*. With several Organizations, one switch at the top. |
| **Learn** | *Work Roles* in the menu: the roles a person has with progress, and the roles they can ask for. A role opens on its way, its Skillbook and its history. **Submit for certification** appears there and as the next action on Home. |
| **Teach** | A Simulation says who can run it. The people picker is shared with Org. |
| **Forge** | Nothing new. Paths and Scenarios are made there as today, and a Work Role points at them. |
| **Admin** | Make or retire an Organization and name its first Owner. Accounts and server rights stay here. |

Org is built for a desktop: lists with filters, a person's Skillbook beside their details, sections that fold. A phone gets what is done standing beside somebody: sign an item, approve a request, look somebody up.

One React Flow drawing shows the way through a role, from the same parts as the map of a Path (`PathMap.tsx`). It is in Learn, in the role's editor and on the public site, with the list beside it. Line items stay a list, as 100 boxes say nothing.

A line item's text and a Skillbook's introduction are written with the Tiptap editor of the notebook, with the same safe subset of Markdown. No new editor is needed.

## The tables

Every change is an addition. No released table is rebuilt, and an installation without Organizations works as before. A draft of these tables was run on SQLite and Postgres, over a database with a live run, with a Skillbook of 100 items changed partway. Files 0001 to 0014 stay as they are.

`people`, `classes`, `study_paths`, `scenarios`, `simulations` and `simulation_seats` exist today. The other tables are new.

### `0015`: Organizations and Work Roles

```mermaid
erDiagram
    organizations ||--o{ organization_people : "has"
    people ||--o{ organization_people : "belongs"
    organizations ||--o{ work_roles : "owns"
    organizations |o--o{ classes : "may own"
    study_paths |o--o{ work_roles : "pipeline of"
    work_roles ||--o{ work_role_trainers : "trained by"
    work_roles ||--o{ work_role_people : "held by"
    work_role_people ||--o{ work_role_events : "history"
```

| Table | Holds |
| --- | --- |
| `people.name` | new column: the name shown instead of the part before the @. Empty is allowed. |
| `organizations` | name, key for comparing, description, retired date, and which shipped example it came from |
| `organization_people` | who belongs to which Organization, and whether they are an Owner |
| `classes.organization_id` | new column: the Organization whose Owners may manage the Class. Empty for every Class of today. |
| `work_roles` | Organization, name, description, its Path, archived date, revision |
| `work_role_trainers` | one row for each ticked checkbox |
| `work_role_people` | one row for a person in a role: state, Qualified date, state of the Skillbook, and the version they submitted |
| `work_role_events` | each request, decision, Qualified and Certified, with who, when and why. It stays, while the audit is cut after its retention time. |

### `0016`: who can run a Simulation

```mermaid
erDiagram
    classes |o--o{ simulations : "run by its Instructors"
    work_roles |o--o{ simulations : "run by its trainers"
    simulations ||--o{ simulation_staff : "run by name"
    simulations ||--o{ simulation_seats : "taken part in by"
```

| Column or table | Holds |
| --- | --- |
| `simulations.run_by` | `named`, `class`, `role` or `instructors`. Runs of today become `named`: their own Instructor and Admins, so nobody gains access through the upgrade. |
| `simulations.class_id`, `simulations.work_role_id` | the Class or Work Role that `run_by` means |
| `simulation_staff` | further people named for this one run |
| `simulation_seats.access` | `open`, `suspended` or `removed`. A removed seat keeps its results. |

`simulations.instructor_id` stays and means who leads the run. Today it also decides who may touch it. That question moves to one query that every read, action and live stream asks.

### `0017`: Skillbooks

```mermaid
erDiagram
    work_roles ||--o{ skillbook_versions : "has"
    skillbook_versions ||--o{ skillbook_lines : "lists"
    skillbook_items ||--o{ skillbook_lines : "worded as"
    skillbook_items ||--o{ skillbook_signatures : "signed in"
    work_role_people ||--o{ skillbook_signatures : "has"
    simulations |o--o{ skillbook_signatures : "shown in"
    work_roles ||--o{ work_role_scenarios : "pipeline"
    scenarios ||--o{ work_role_scenarios : "used in"
```

| Table | Holds |
| --- | --- |
| `work_role_scenarios` | the Simulations of a pipeline |
| `skillbook_versions` | number, state (`draft`, `review`, `published`, `replaced`), who published it and when. One is published and at most one is being changed. |
| `skillbook_items` | the identity of a line item, which outlives its wording and place |
| `skillbook_lines` | a line item in one version: section, place, text, meaning number, Scenario if it is a Simulation, and who changed or removed it and why |
| `skillbook_signatures` | person in the role, line item, **meaning number**, trainer, date, note, the Simulation it rests on, and why it was withdrawn if it was |

Who signed or decided is a link to `people`, never a copied email. So erasing a person needs no new step for these tables: the link empties and the page says "erased person". `people.name` goes with its row. `TestErasingLeavesNoName` has to prove both.

## How a Skillbook changes

```mermaid
stateDiagram-v2
    [*] --> Draft: first version, or a suggestion
    Draft --> Review: sent with a reason for each change
    Review --> Draft: sent back
    Review --> Published: Owner, or a trainer who changed none of it
    Published --> Replaced: the next version is published
    Replaced --> [*]
```

A trainer opens a line item and suggests new text, its removal or a new one, with a reason. The change goes into the one version being prepared. The published version stays in use until the next one is approved.

A change says whether it alters **what must be shown** or only the wording. The first raises the meaning number of the line. A signature counts while its meaning number is the one in the published version. Publishing therefore copies and rewrites no signatures.

| Somebody is | A new version is published |
| --- | --- |
| partway through, 80 of 100 signed | Unchanged items stay signed. New and changed ones need a signature. A removed one is no longer asked for and stays in the history. |
| submitted, waiting for the Owner | They are certified on the version they submitted. |
| certified | Nothing changes. Their record says "Certified on version 1". |

A signature given by mistake can be withdrawn with a reason until the person is certified. The row stays.

## Rules the server holds

- One place answers what a person may do in an Organization, a role and a run. `routes.go` gets two guards, one for Owners and one for Owners and trainers. The handler then checks which Organization or role it is, as it does for Ranges today. `rights_test.go` gets a column for each.
- A right is read when it is used. Unticking a trainer or removing an Owner ends what they had open. `accessEnds` in `internal/db/grants.go` has to match the statements that do so, or an open page would keep its access.
- **View as** offers Owner and Trainer beside the other roles, and still only takes rights away.
- Every decision names the revision it was made on. An old page cannot certify, sign or publish what has changed since.
- An Owner sees names, emails, stages, signatures and dates for their own Organization. They see no answers, private notes or unreleased feedback, and nothing of a person's roles elsewhere.
- API keys and people's own AI agents get none of these routes. A person signs and certifies.
- What was decided goes to `work_role_events`, and to the audit as well.

## The API

New routes are under `/api/org` for Owners and trainers and `/api/learn/roles` for the person. The names below may change while building.

| Route | For |
| --- | --- |
| `GET /api/org` | what waits, and the Organizations and roles this person works with |
| `GET`, `POST /api/org/{id}/people` | members, a page at a time, and adding or removing them |
| `GET`, `POST /api/org/roles/{id}` | a Work Role with its pipeline, trainers and people |
| `POST /api/org/roles/{id}/people/{person}/{decision}` | approve, decline, open the Skillbook, qualify, certify, send back |
| `POST /api/org/roles/{id}/people/{person}/sign` | sign or withdraw one line item or several |
| `GET`, `POST /api/org/roles/{id}/skillbook` | the published version, the one being changed and their difference |
| `GET /api/org/{id}/report` | people by role and stage, and the same as a file |
| `GET /api/learn/roles` | own roles and those to ask for |
| `POST /api/learn/roles/{id}/{step}` | ask for the role, ask for the Skillbook, submit |

The [API reference](../api.md) describes what programs may rely on. These routes serve the pages and stay out of it, until somebody needs the report in a program.

## Examples that ship with it

An empty Org offers **Add examples**: Help desk, Networking team, Red team, Blue team and SOC. Each has one to three Work Roles with a short Skillbook, a pipeline of the Courses that come with Guildhall and a Simulation where one fits. They show how the parts connect, and an Owner edits them like their own.

They are files under `starter/`, not rows added by an upgrade, so nobody finds them uninvited. **Remove examples** deletes each one that nobody has joined and lists those it kept.

## Build order

Each batch works by itself, ends with the whole test run on SQLite and Postgres, and can be used before the next one starts.

```mermaid
flowchart LR
    A["1. Org<br/>Organizations, Work Roles,<br/>trainers, requests"] --> B["2. Simulations<br/>who can run one,<br/>late, suspended, replaced"]
    B --> C["3. Skillbooks<br/>versions, signatures,<br/>certification, reports"]
    C --> D["4. Explain it<br/>examples, guides,<br/>public page"]
    D --> E["5. Forge<br/>navigation, reuse, quizzes"]
    E --> F["6. Final pass<br/>access, speed,<br/>one whole journey"]
```

| Batch | Issues | Works when |
| --- | --- | --- |
| 1. Org | [#247](https://github.com/Bochlab/guildhall/issues/247), [#207](https://github.com/Bochlab/guildhall/issues/207), [#208](https://github.com/Bochlab/guildhall/issues/208), [#209](https://github.com/Bochlab/guildhall/issues/209), [#210](https://github.com/Bochlab/guildhall/issues/210), [#248](https://github.com/Bochlab/guildhall/issues/248), [#229](https://github.com/Bochlab/guildhall/issues/229), [#249](https://github.com/Bochlab/guildhall/issues/249) | an Owner builds a team and its roles, marks a trainer, and a learner asks for a role and gets it |
| 2. Simulations | [#176](https://github.com/Bochlab/guildhall/issues/176), [#250](https://github.com/Bochlab/guildhall/issues/250), [#211](https://github.com/Bochlab/guildhall/issues/211), [#212](https://github.com/Bochlab/guildhall/issues/212), [#213](https://github.com/Bochlab/guildhall/issues/213), [#214](https://github.com/Bochlab/guildhall/issues/214) | a trainer who is no Instructor runs a Simulation, adds somebody late and hands it over |
| 3. Skillbooks | [#227](https://github.com/Bochlab/guildhall/issues/227), [#230](https://github.com/Bochlab/guildhall/issues/230), [#226](https://github.com/Bochlab/guildhall/issues/226), [#231](https://github.com/Bochlab/guildhall/issues/231), [#232](https://github.com/Bochlab/guildhall/issues/232), [#234](https://github.com/Bochlab/guildhall/issues/234), [#251](https://github.com/Bochlab/guildhall/issues/251), [#233](https://github.com/Bochlab/guildhall/issues/233) | one person goes from asking for a role to Certified, with the Skillbook changed on the way |
| 4. Explain it | [#252](https://github.com/Bochlab/guildhall/issues/252), [#253](https://github.com/Bochlab/guildhall/issues/253) | somebody new adds the examples and understands them from the public page |
| 5. Forge | #215 to #225, #235 to #239 | as those issues say. Questions are no longer matched to requirements. |
| 6. Final pass | #240 to #243, then #244 and #245 if wanted | the whole way works across all six sites |

An upgrade test with an active Simulation seat, on both databases ([#176](https://github.com/Bochlab/guildhall/issues/176)), comes in batch 2 before `simulation_seats` changes.

## The public page

A page of its own on the public site, `organizations/`, beside the home page and linked from its menu as **Organizations**. It explains the whole idea to somebody who never saw Guildhall:

1. One interactive React Flow drawing: the way through a role in the middle, who acts at each step above it, and the site where it happens below. Pressing a step shows a short text and a real picture of that page.
2. The same steps as a list, which is what a phone, a screen reader and a browser without JavaScript get.
3. The five examples, then links to the guides.

The site is plain files made by `site/build.mjs`, and it stays that way. The drawing is one script that only this page loads, bundled from the React Flow already in `web/`. The list is in the HTML, so the page is complete before the script arrives. Its text and steps come from one file, so the drawing and the list cannot differ.

The page is published with the release that has Skillbooks. Before that it would promise what nobody can install.

The same batch brings two guides, *Run an Organization* for Owners and *Train and sign off* for trainers, the new pictures in the [tour](../tour.md), and the changed parts of [Architecture](architecture.md), [People and rights](people.md) and the [glossary](glossary.md).

## Kept simple on purpose

- **No levels, deadlines, expiry dates or trainer evaluations.** Nobody needs them to run a role, and each would be a rule that Guildhall imposes.
- **Courses are not matched to single line items.** The pipeline is a Path. A line item is signed by a person who watched the work.
- **No separate change requests.** A suggestion is a line in the next version, so there is one place to review and nothing to merge.
- **One row for a person in a role**, with its history beside it, instead of one table for each stage.
