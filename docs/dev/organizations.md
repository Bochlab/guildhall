# Organizations, Work Roles and Skillbooks

**Batches 1 to 4 are built**: Organizations with their teams, proficiency levels, Work Roles, trainers, requests, and the people picker; then who runs a Simulation, and people who come late, pause, leave or need another Range; then the way through a Work Role, with its training, Skillbook, signatures and certification, and how ready the teams are; then example teams, the guides and the public page. The [build order](#build-order) says what each batch brings. A batch that ships changes this page in the same pull request, and its words move to the [glossary](glossary.md).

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
- **Qualified** is recorded once, when the Path is passed and every Simulation of the pipeline is approved, in any order and through whichever Class or Campaign. An Owner or a trainer can also record it with a reason, for somebody who learned the job elsewhere. The date stays when the Path, a Course or a grade changes later.
- **Certified is for good.** No new version, changed Path or changed Course reopens it or takes it away.
- **A person can hold any number of roles**, in one Organization or several.
- **A certification stands on top of a role**, such as Team Lead for a senior penetration tester who leads the engagements and agrees them with the client. It is no job of its own and has no levels: somebody has it or not. Otherwise it is what a role is, with requests, trainers and a Skillbook, so it is the same row with another `kind`, which is fixed when it is made. The pages call both **qualifications**. The code, the tables and the API say work role. A certification can name the role and level it usually stands on. That is a hint to whoever certifies and refuses nobody, as an Owner may know better.
- **A qualification has a category**, in the Organization's own words, such as Red Team, made on the spot. Without one it is under what has it, a certification under Certifications. A category is a word: it gives no right, and it is gone when nothing has it. All levels of a role share it.
- **A role can have proficiency levels.** Each level is a role of its own, with its own people, trainers and way through it. An Organization starts with Basic, Senior and Master, and names its own. A role can also have none.

## Words

| Word | Meaning |
| --- | --- |
| Organization | A company, a department or a command with its own Owners, people and Work Roles. One Guildhall can hold many. |
| Team | A part of an Organization, or of another team, to any depth. Whoever is in a team belongs to all it is in, and people can be at any level. |
| Proficiency level | How far somebody is in a Work Role, in the Organization's own words. |
| Readiness target | How many people a team needs in a Work Role at a level. |
| Owner | Runs one Organization or more, or a team, with every team in it. It is not a server role: an Owner reads no server settings. |
| Qualification | What somebody can have in an Organization: a Work Role or a certification. |
| Work Role | A job somebody is trained for, in one Organization. It gives no access to a site or a private Course. |
| Certification | Something on top of a job, such as Team Lead. It is not the state *Certified* at the end of a Work Role, which says that somebody may do that job alone. |
| Trainer | A checkbox on a person, for one Work Role. They sign its line items and run its Simulations. They need not be an Instructor. |
| Runs a Simulation | Whoever sees one in Teach and acts on it: Admins, the people named for it, and the Instructors of its Class, the trainers of its Work Role or every Instructor, as it was chosen. One of them **leads** it. |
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

**Nobody says of themself how they did**, whatever else they are: no signature, no Qualified by hand, nothing sent back and no certification. Whoever runs the Organization does begin for themself: they give themself a qualification, answer their own request and mark themself a trainer, as they could give any of it to somebody else. A trainer who is no Owner does neither. An Admin who must certify is first named an Owner, which the audit keeps. A Skillbook change is the one exception: a sole Owner can approve their own, as otherwise it could never be published.

**A qualification belongs to a team and is open to the whole Organization.** Everybody in it reads every one with its training and Skillbook, asks for it and can be given it, in whichever team they are. So leaving a team ends nothing, and leaving the Organization ends all of it there.

**An Owner finds accounts by name** to add them (`GET /api/org/{id}/accounts`): who is in an Organization they run something of, and who is in none. An Admin finds everybody. Somebody who is only elsewhere is not told apart from nobody, and comes by an invite to their whole email address.

**Everybody in an Organization looks at it**: its teams, who is right where, and their qualifications with the level, as in the chart of a company. `GET /api/org/chart` reads that, and `GET /api/work-roles/{id}/holders/page` who has one qualification, at every level. A name leads to a short profile, `GET /api/org/people/{id}/profile`: their teams and qualifications, as the chart has them, and how far they are only for themself and whoever decides in that qualification. They give no request, no trainer, no Class and nobody of another Organization, and say who has not come yet only to whoever runs that team. Whoever is disabled or being deleted is not in them, but for those who answer for the qualification. The Skillbook in use and the sums of Readiness are theirs to read too. Everything else in Org asks `internal/org` for an Owner or a trainer, so nobody changes anything by looking.

A trainer opens Org with *Requests* for the Work Roles they train, and Teach with Simulations alone: no Classes, no grades and no Simulation but those of their roles. An Owner opens Org with their Organizations and manages the learners of the Classes these own. Neither gains grades, other Classes or people's records elsewhere.

## Where it shows

| Site | What is new |
| --- | --- |
| **Org**, the sixth site | For everybody in an Organization, *Home*: its teams as a drawing and a table with who is where, in which Work Role, how far and with which certifications; and *Qualifications*: a card for each with its art, its category and how many are at each level. A card opens everybody who has it, by level, with their team and what else they have. Nothing there changes anything. A trainer also has *Requests*. An Owner has *Management* instead, and all that changes something is in it: what waits, Owners, proficiency levels and what was decided lately on its first page, then *People* and *Teams*. Each person and each team opens on a page of its own, where all about them is changed. *Add people* is on all of them, for who has an account and for who is new. What gives somebody something is done at one press, and what takes something away for several people, or for good, is looked at first. For whoever answers for a qualification, its page also has who asks or waits, its training, its Skillbook, how far each person is, its trainers and its Simulations. A person there opens their way: what they did, what is signed and what comes next, where a trainer signs and an Owner certifies. *Readiness* is for everybody in the Organization. One switch at the top goes to another Organization or team. |
| **Learn** | *Qualifications* in the menu: those a person has, those they asked for, and every other one of their Organization as a card, to ask for. Each opens on its way, its Skillbook and its history. What needs the person comes first, there and on Home: a Skillbook that was sent back, one to submit, one to ask for. |
| **Teach** | One people picker for Classes and Simulations, with filters for Class and Organization. A Class can belong to an Organization. A Campaign can start from a Path. A Simulation says who can run it. Whoever runs one approves what a participant did, and a trainer signs the line items it showed from there. |
| **Forge** | Nothing new. Paths and Scenarios are made there as today, and a Work Role points at them. |
| **Admin** | People > Organizations: make or retire one and name its first Owner. Accounts, their names and server rights stay here. |

Org is built for a desktop: lists with filters, a person's Skillbook beside their details, sections that fold. A phone gets what is done standing beside somebody: sign an item, approve a request, look somebody up.

One React Flow drawing shows the way through a role, from the same parts as the map of a Path (`PathMap.tsx`). It shows the training, in Learn and in Org, and a list of the same is one press away. The stages themselves are five steps in a line (`Steps` in `web/src/shared/Standing.tsx`). Line items stay a list, as 100 boxes say nothing.

A line item's text and a Skillbook's introduction are written with the Tiptap editor of the notebook, with the same safe subset of Markdown. No new editor is needed.

## The tables

Every change is an addition. No released table is rebuilt, and an installation without Organizations works as before. A draft of these tables was run on SQLite and Postgres, over a database with a live run, with a Skillbook of 100 items changed partway. A released file never changes.

`people`, `classes`, `study_paths`, `scenarios`, `simulations` and `simulation_seats` exist today. The other tables are new.

### `0015`: Organizations and Work Roles

```mermaid
erDiagram
    organizations ||--o{ organization_people : "has"
    people ||--o{ organization_people : "belongs"
    organizations ||--o{ organizations : "team in"
    organizations ||--o{ work_roles : "owns"
    organizations ||--o{ proficiency_levels : "names"
    proficiency_levels |o--o{ work_roles : "level of"
    organizations |o--o{ classes : "may own"
    study_paths |o--o{ work_roles : "pipeline of"
    work_roles ||--o{ work_role_trainers : "trained by"
    work_roles ||--o{ work_role_people : "held by"
    work_role_people ||--o{ work_role_events : "history"
```

| Table | Holds |
| --- | --- |
| `api_keys.opens` | new column: what the key is for, the Forge or its person's Organizations, to read or also to change them |
| `people.name` | new column: the name shown instead of the part before the @. Empty is allowed. |
| `organizations` | name, key for comparing, description, what it is in if it is a team, retired date, and which shipped example it came from |
| `organization_people` | who belongs to which Organization or team, and whether they are an Owner. Whoever is in a team also has a row in each it is in. |
| `proficiency_levels` | the levels of an Organization in their order |
| `classes.organization_id` | new column: the Organization whose Owners may manage the Class. Empty for every Class of today. |
| `work_roles` | Organization or team, name, level if it has one, description, its Path, archived date, revision. The levels of one role are rows of one name. |
| `work_role_trainers` | one row for each ticked checkbox |
| `work_role_people` | one row for a person in a role: state, Qualified and Certified dates, state of the Skillbook, and the version they submitted |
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

`simulations.instructor_id` stays and means who leads the run, and no more. Who may touch it is one question with one answer, `RunsOf` in `internal/catalog/simulation_access.go`. Every read, action and live update asks it when it happens, so a right that is taken away ends what was open.

## Who runs a Simulation

Whoever schedules one says who can run it, and can change it later. A trainer who is no Instructor schedules for a Work Role they train, with the people in that role, and sees nothing else of Teach.

- **Nobody gives themself a right.** An Owner says who runs a Simulation of their Work Role, among the Instructors of their Organization. They do not run it by being its Owner, and never read who takes part. Whoever chooses others and leaves themself out says so on purpose, and loses it at once.
- **When nobody is left**, it goes on as it is. Every Admin is told under Teach, and the Owners of its Work Role under Org. Whoever is named next finds the open requests for help and the cleanup there. Grades and results stay.
- **Three different things**: *suspend* closes the seat of one participant for now, *remove* takes them out and keeps their results, *destroy* deletes one Range. Only the last touches machines. Removing asks beside it whether the Range goes too, and does not tick that by itself.
- **People can come late** while it is scheduled, being prepared or live. *Add only* starts nothing. *Add and deploy* starts their Ranges, and shows first what these take and what the whole run takes then.
- **Every change names the roster it was made on**, and one to a Range names that exact Range. Of two people at once, the second reads that it changed. An End wins over an addition.
- **A Range is replaced in two steps**: destroy it, then deploy another once Ludus says that the first is gone. In one step, two of them could take the memory of one.
- **An API key** makes Scenarios. It never schedules, runs or ends a Simulation.

### `0017`: categories and certifications

`work_roles.category` and `work_roles.kind` (`role` or `certification`). What is there becomes a `role` without a category.

### `0019`: Skillbooks, signatures and targets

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
    work_roles ||--o{ readiness_targets : "needed in"
    organizations ||--o{ readiness_targets : "needs"
```

| Table | Holds |
| --- | --- |
| `work_role_scenarios` | the Simulations of a pipeline. Its Path is `work_roles.path_id` |
| `work_roles.builds_on` | the Work Role a certification usually stands on, at its least level |
| `simulation_seats.approved_at` | when whoever runs the Simulation approved what the participant did. `approved_by` says who |
| `skillbook_versions` | number, state (`draft`, `review`, `published`, `replaced`), who published it and when. One is published and at most one is being changed. |
| `skillbook_items` | the identity of a line item, which outlives its wording and place |
| `skillbook_lines` | a line item in one version: section, place, text, meaning number, Scenario if it is a Simulation, and who changed or removed it and why |
| `skillbook_editors` | everybody who changed the version being prepared. None of them approves it, but for a sole Owner |
| `skillbook_signatures` | person in the role, line item, **meaning number**, trainer, date, note, the Simulation it rests on, and why it was withdrawn if it was. An index lets one count for an item and meaning, so two trainers at once sign it once |
| `readiness_targets` | how many people a team needs in a Work Role, besides the teams in it |

### `0020`: what an example brought with it

| Table | Holds |
| --- | --- |
| `organization_example_parts` | the Paths and Scenarios that came with an example team, so that they can go with the last team that uses them |

`organizations.example` is from `0015`. It holds the key of the example and a digest of what the team was when it was made.

Who signed or decided is a link to `people`, never a copied email. So erasing a person needs no step for these tables: the link empties, the signature counts on, and the page says "somebody who is gone". `people.name` goes with its row. `TestErasingLeavesNoName` and `TestWhatAnErasedTrainerSignedStays` prove both.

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

A change says whether it alters **what must be shown** or only the wording. The first raises the meaning number of the line. A signature counts while its meaning number is the one in the published version. Publishing therefore copies and rewrites no signatures. Before somebody approves a version they read how many people are partway, and how many new signatures it asks of them.

Each line item has a revision of its own, so two trainers work on different items at once, and the second to change the same one reads that it changed. A version waits with its changes and their reasons beside the text in use. Every published version stays readable, for everybody in the Organization.

| Somebody is | A new version is published |
| --- | --- |
| partway through, 80 of 100 signed | Unchanged items stay signed. New and changed ones need a signature. A removed one is no longer asked for and stays in the history. |
| submitted, waiting for the Owner | They are certified on the version they submitted. |
| certified | Nothing changes. Their record says "Certified on version 1". |

A signature given by mistake can be withdrawn with a reason until the person is certified. The row stays.

## Rules the server holds

- One place answers what a person may do in an Organization, a role and a run. `routes.go` gets two guards, one for Owners and one for Owners and trainers. The handler then checks which Organization or role it is, as it does for Ranges today. `rights_test.go` gets a column for each.
- A right is read when it is used. Unticking a trainer or removing an Owner ends what they had open. Each request and each live answer asks again (`Orgs.act` in `internal/org`), so nothing has to be closed for it. `accessEnds` in `internal/db/grants.go` matches the statements that take a Simulation away, so that open pages and screens are asked again at once.
- **View as** offers Owner and Trainer beside the other roles, and still only takes rights away.
- Every decision names the revision it was made on. An old page cannot certify, sign or publish what has changed since.
- A pipeline gives no access. A Course that whoever looks may not see is there without its name, and neither is its Path named.
- An Owner sees names, emails, stages, signatures and dates for their own Organization. They see no answers, private notes or unreleased feedback, and nothing of a person's roles elsewhere.
- A key of somebody who only belongs to an Organization reads what everybody in it does (`orgLookRoutes`).
- An Owner's API key reads their Organizations, or also changes teams, roles and people in them, sets training and targets, and suggests line items, over the API and MCP. It adds who has an account already, and invites nobody by link. It names no Owner or trainer and answers no request. It signs nothing, approves no Skillbook and certifies nobody: a person does.
- What was decided goes to `work_role_events`, and to the audit as well.

## The API

Org's pages use `/api/org` and `/api/work-roles`, and Learn's `/api/learn/roles`. What a program may rely on is the [Organizations API](../api.md#organizations-api), by the order in [Programs come first](architecture.md#programs-come-first).

## Readiness

A leader asks: do I have the people I need, and how far are the others? **Org > Readiness** answers it for an Organization or any team in it.

- **Somebody is ready** once they are certified. While a role has no Skillbook, whoever has nothing more to do in it is. A level counts for itself: who is certified as a Senior fills no place for a Basic.
- **A readiness target** is a number for a team, a Work Role and a level. An Owner sets it for their team, besides what the teams in it need, and the numbers add up to the top. It is a number to look at, never a rule: it blocks nothing.
- **Somebody in two teams fills a place in each, and one place in what both are in.** Otherwise the sum would promise a person twice. `internal/org/readiness.go` counts the lowest teams first for that.
- **Somebody too many in one team covers no place of another.** So the server counts `coming`: how many of the missing places have somebody of the same team on the way. A place that is missing and not coming has nobody yet, and that is what the page shows first.
- **Three views of the same numbers**, chosen at the top and kept in the browser: cards by what is missing (`ReadyCards`), every team beside every qualification (`ReadyBoard`), and the teams as a drawing (`ReadyMap`). What they share is in `web/src/sites/org/ready.tsx`. A team stands with a qualification only when it is its own, not when it is just the sum of the teams in it.
- **Everybody in the Organization reads the sums.** Only its Owners read who is how far, with filters for role, stage, team and how long nothing happened, whoever waits longest first. They take the same along as a file for a spreadsheet, and the audit keeps each one.
- **Programs read the same**: `GET /api/org/{id}/readiness` and its people over the [API](../api.md#read-how-ready-the-teams-are) and MCP, with the key that only reads and the rights of the page.

The statements of what people did in Courses can be read today, by a [record reader](../api.md#learning-records).

## Examples that ship with it

An Owner whose Organization has no teams and no qualifications finds **Add examples** on Org > Home, and under Management. They are teams: Help Desk, Networking Team, Red Team, Blue Team and SOC. Each has one or two Work Roles with a short Skillbook and a readiness target. The first level of each has training: a Path of the Courses that come with Guildhall, and a Simulation where one fits. The Red Team also has a certification, Team Lead, for a senior penetration tester who runs the engagement and answers for its agreements and scope.

- **They are files** under `starter/organizations/`, inside the program. An upgrade adds none by itself, so nobody finds them uninvited. They are offered only while the Organization has nothing of its own, so that an example never mixes with real teams.
- **They are ordinary rows once they are there.** An Owner changes them like their own.
- **Training needs Courses that are Public.** Without them the team comes without its Path, and the window names the Courses an Admin can publish first. A Path of an example is in Learn for everybody, as every Path is, and two Organizations share one.
- **Remove examples takes only what nobody used or changed.** An example stays when somebody belongs to it, when anybody has, had or asked for a Work Role in it, when a Class belongs to it or its trainers run a Simulation, when a certification of another team builds on it, and when anything in it differs from what was added. The window says what stays and why before anything goes, and the server asks again when it removes. The Paths and Scenarios go when nothing else uses them.
- **Programs cannot add or remove them.** An Owner does it once, on a page, so it has private routes and no tool.

`TestExamplesAreAddedAndRemovedWithoutLosingARecord` proves that no record goes, on SQLite and Postgres.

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
| 1. Org, built | [#247](https://github.com/Bochlab/guildhall/issues/247), [#207](https://github.com/Bochlab/guildhall/issues/207), [#208](https://github.com/Bochlab/guildhall/issues/208), [#209](https://github.com/Bochlab/guildhall/issues/209), [#210](https://github.com/Bochlab/guildhall/issues/210), [#248](https://github.com/Bochlab/guildhall/issues/248), [#229](https://github.com/Bochlab/guildhall/issues/229), [#249](https://github.com/Bochlab/guildhall/issues/249) | an Owner builds teams and roles, marks a trainer, and a learner asks for a role and gets it |
| 2. Simulations, built | [#176](https://github.com/Bochlab/guildhall/issues/176), [#250](https://github.com/Bochlab/guildhall/issues/250), [#211](https://github.com/Bochlab/guildhall/issues/211), [#212](https://github.com/Bochlab/guildhall/issues/212), [#213](https://github.com/Bochlab/guildhall/issues/213), [#214](https://github.com/Bochlab/guildhall/issues/214), [#257](https://github.com/Bochlab/guildhall/issues/257), [#258](https://github.com/Bochlab/guildhall/issues/258) | a trainer who is no Instructor runs a Simulation, adds somebody late and hands it over |
| 3. Skillbooks, built | [#263](https://github.com/Bochlab/guildhall/issues/263), [#265](https://github.com/Bochlab/guildhall/issues/265) and [#266](https://github.com/Bochlab/guildhall/issues/266); then [#227](https://github.com/Bochlab/guildhall/issues/227), [#230](https://github.com/Bochlab/guildhall/issues/230), [#226](https://github.com/Bochlab/guildhall/issues/226), [#231](https://github.com/Bochlab/guildhall/issues/231), [#232](https://github.com/Bochlab/guildhall/issues/232), [#234](https://github.com/Bochlab/guildhall/issues/234), [#251](https://github.com/Bochlab/guildhall/issues/251), [#233](https://github.com/Bochlab/guildhall/issues/233) | one person goes from asking for a role to Certified, with the Skillbook changed on the way, and a leader reads how ready the teams are |
| 4. Explain it, built | [#252](https://github.com/Bochlab/guildhall/issues/252), [#253](https://github.com/Bochlab/guildhall/issues/253), [#274](https://github.com/Bochlab/guildhall/issues/274), [#275](https://github.com/Bochlab/guildhall/issues/275) | somebody new adds the examples and understands them from the public page |
| 5. Forge | #215 to #225, #235 to #239 | as those issues say. Questions are no longer matched to requirements. |
| 6. Final pass | #240 to #243, then #244 and #245 if wanted | the whole way works across all six sites |

`TestAnActiveSimulationSurvivesUpgradeAndRecovery` upgrades a database with an active Simulation seat, and restores it beside a new one, on SQLite and Postgres. Every later file that touches `simulation_seats` has to pass it.

## The public page

`how-it-works/` on the public site explains the whole idea to somebody who never saw Guildhall. It is in the menu as **How it works**, as it shows how Org, the Forge, Learn and Teach fit together. The front page has the same nine steps in one row, as plain HTML, and each leads to its step here.

1. **One React Flow drawing**: nine steps in the middle, who acts above them and the site below. Pressing a step shows its text and a real picture of that page. One button goes on to the next step, and the address names the step, so a link can lead to one.
2. **The same steps as a list**, one press away. A phone and a browser without JavaScript get the list alone. It is in the HTML, so the page is complete before any script arrives.
3. **The five examples**, read from `starter/organizations/`, then links to the guides.

The steps are in `site/how-it-works.mjs`, and the list, the drawing and the row on the front page are made from it, so they cannot differ. The drawing is `site/drawing.jsx`, which `site/build.mjs` bundles with Vite from the packages in `web/`. It weighs about 155 kB packed. Only this page loads it, and only where the window is wide enough to draw in.

Two guides go with it: [Run an Organization](../organizations.md) for Owners, and [Train and sign off](../sign-off.md) for trainers. They belong to the release that has Skillbooks, as the site describes the newest release.

## Kept simple on purpose

- **No deadlines, expiry dates or trainer evaluations.** Nobody needs them to run a role, and each would be a rule that Guildhall imposes. A trainer has no level.
- **Courses are not matched to single line items.** The pipeline is a Path. A line item is signed by a person who watched the work.
- **No separate change requests.** A suggestion is a line in the next version, so there is one place to review and nothing to merge.
- **One row for a person in a role**, with its history beside it, instead of one table for each stage.
