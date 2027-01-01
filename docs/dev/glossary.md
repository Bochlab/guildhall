# Glossary of Guildhall

A self-hosted, open-source training platform on any Ludus instance: on-demand ranges, structured courses, CTFs, and exams. Content is plain files that any AI agent or editor can write.

The words of the code and of the pages.

## Learning

**Course**:
A cmi5 course: a structure of blocks and assignable units that a Trainee launches and is graded on. Every piece of graded training is a Course.
_Avoid_: Module, lesson (for the whole)

**Paths**

The Learn page for assigned Campaigns and self-paced collections of Public Courses. A self-paced path suggests an order. It grants no access and creates no Class record. The Path button inside an outline shows its map.

**Instructor guide**

A teaching aid tied to a Course version. Instructors and Admins can read coaching prompts, hints, solutions and verification steps in Teach, and share notes for that version. Exams have no guide.

**Scenario**

A reusable exercise in Forge. It links to a published Range design for practice or a specific Course Lab or CTF activity for grading. An instructor can use it for several Simulations.

**Simulation**

One scheduled run of a Scenario. Whoever runs it chooses participants, prepares a separate Range for each person, opens access and ends the run in Teach. One of those who run it leads it, which participants see. Each participant sees their own invitation, workspace and results in Learn. Graded runs keep separate scores from the Course.

**Suspend, remove, destroy**

Three things that happen to one participant of a Simulation. Suspended, they cannot work in it for now. Removed, they are taken out and keep their results. Destroy deletes a Range, and is the only one of the three that touches machines.

**Portfolio**

Home links to the learner’s private Portfolio. Results holds recorded outcomes, Current collects active work, Schedule lists dates and Saved holds bookmarks. A Campaign submission is a report shared for review within one Campaign. Open Path returns to a saved path. Start Course records the release on the server, even before the first VM launch or submission. Continue resumes active work. Saved Courses open their previews. Open Results to review completed work. Save for later stores version IDs in the signed-in learner’s browser. It records no attempt. A replacement version needs a new bookmark. Removing a link leaves recorded work intact.

**Course package**:
The cmi5 ZIP of one Course: its `cmi5.xml`, one Guildhall entry and learner data per assignable unit, and the Course's pages and media, never its answers, Checks or range configs. Guildhall generates it the same way every time.
_Avoid_: Export, bundle, build (for the file)

**Imported Course**:
A Course whose project holds a publisher's `cmi5.zip`. Its outline comes from the ZIP. An optional `course.yml` beside it (the sidecar) adds style, provenance, card tags and appended Range Units. Guildhall keeps the original ZIP as delivered and plays the composed package.
_Avoid_: Third-party Course, external Course (for the Course)

**Preview**:
An Author playing a revision of a Course before its release, on the same engine as a Trainee but kept only in memory, as a disposable actor no one is: nothing it records is anyone's.
_Avoid_: Test run, dry run

**CTF**:
A style of Course whose assignable units are challenges graded by flags or checks, not a separate kind of thing.
_Avoid_: Challenge set, competition

**Scoreboard**:
The ranking of the people on one Assignment of a CTF, switched on per CTF: total points from each person's best Attempt at each Range Unit while the Assignment holds, ties going to who got there first. Only those on the Assignment and staff see it.
_Avoid_: Leaderboard, ranking (for the thing)

**Exam**:
A style of Course kept hidden from Trainees except while assigned, showing the Trainee only what they need to start, and completed when an Instructor marks it so.
_Avoid_: Test, assessment, certification

**Review**:
An Instructor's sign-off of one Trainee's finished Exam: passed or failed with an optional note, final once made. Only a passed Review gives the Exam's pass and XP; either one records the Exam's results as cmi5 statements.
_Avoid_: Grading, verdict, approval

**Range Unit**:
An assignable unit of a Course that gives the Trainee a Range and is graded by Checks.
_Avoid_: Lab, challenge unit, exercise

**Knowledge check**:
An assignable unit of a Course with practice questions and feedback on every answer, not scored. Satisfied once completed by default; it never earns XP, Exam credit or CTF points.
_Avoid_: Quiz (for the unscored kind), question set

**Quiz**:
An assignable unit of a Course with scored questions, each with a weight, passed when the share of weight answered right reaches its pass mark, as it is or rounded to the whole percent. Ordinary learning only: it never earns XP, Exam credit or CTF points.
_Avoid_: Test, exam (for a quiz)

**Flashcards**:
An assignable unit of a Course for practice apart from questions: cards the learner turns, saying whether they knew each. Never scored. A missed card comes again the next day, a known one after a longer time each time. Satisfied once every card was seen by default.
_Avoid_: Deck, quiz (for these)

**Sheet**:
A cheat sheet: a page to keep beside the keyboard, such as a list of commands. The Player lets people copy it as text, download it and print it, with the Course's name and version.
_Avoid_: Handout

**What people get wrong**:
The part of a version's report that lists its Checks and questions by how many of the learners who tried never got them right, for everyone or one Class. Who is an Admin, Instructor or Author now is not counted. An Exam's work counts there once it is signed off.
_Avoid_: Item analysis, heat map

**Diagram**:
A small picture of boxes and lines that an Author writes as text in a page. It always comes with one line on what it shows, and the same as text.

**Question**:
Part of a Knowledge check or a Quiz: a single choice, a fill-in (a short typed answer, compared without its capital letters and extra spaces) or an ordering (steps put in order). It may have more than one right answer or order.

**Assignment**:
An Instructor's grant of a Course or Range design to Trainees or a Class, giving each Trainee their own Range. It may carry a window of days outside which it cannot be launched, a due date that only reminds, or for an Exam the day it is scheduled. A Campaign is the kind of Assignment that gives one Class several Courses in order.
_Avoid_: Enrollment, allocation

## Grading

**Check**:
One graded test of a Trainee's work: a flag answer, the state of a Range VM, or telemetry from the Range, each expected to match or not to match.
_Avoid_: Test, rule, objective, task

**Hint**:
One of up to five lines an Author gives a Check, in order. A learner opens them one at a time once their last Submit did not pass the Check. A hint costs no points, and an Instructor sees how many were opened.
_Avoid_: Clue, tip, help

**Debrief**:
An Author’s explanation that opens after a passing Range Attempt. It stays available after the learner destroys the Range. Without one, an ordinary Course asks three questions after each graded Submit. An Exam shows neither hints nor a debrief.
_Avoid_: Solution, walkthrough, summary

**Review comment**:
What a reviewer says of one unit, file or line of a release, sent together with the return. It keeps the text it was about, and stays with the project, never in the published Course. Its Author answers it and marks it as done; an open one stops no approval.
_Avoid_: Remark, thread, issue

**Report**:
What a learner says is unclear, wrong or out of date in a unit, in up to 500 characters if they like. The Course's Authors read it beside the project, with the release it is about and without who sent it, until one of them closes it with a reason. An Exam takes one only once it is signed off.
_Avoid_: Feedback, ticket, flag, comment

**Events Check**:
A Check that reads a log on a Range VM at Submit (auditd or the journal on Linux; Sysmon, the Security log, or PowerShell on Windows) and matches a pattern against each event since the Range was deployed or last Reset. When the logging on that VM was interrupted (stopped, reconfigured, uninstalled, or cleared) in that time, one that must not match fails, and staff see what was interrupted.
_Avoid_: Telemetry Check, sensor, detection

**Grader account**:
The account Guildhall's grader role makes on a Range VM that a state or events Check names, with a login only that VM takes (the controllers of one domain share theirs); a state Check's command and an events Check's log query run as it, and what it does itself never counts.
_Avoid_: Service account, checker user

**Tunnel**:
Guildhall's own WireGuard connection to the Ludus server, inside the program, through which the grader reaches Range VMs and the browser a Workstation's remote desktop. It uses the Ludus user the admin key belongs to.
_Avoid_: Gateway, forwarder, sidecar

**Attempt**:
One Submit of a Range-graded unit by a Trainee, with the result of every Check at that moment. Made by an action on the person's launch of the Range Unit's AU; the same action again is the same Attempt.
_Avoid_: Try, submission, run

**Standing**:
What one Registration has satisfied: the Course, each block and each AU. It changes in the same transaction as the statement or grade that causes it, so every page reads the same answer at once.
_Avoid_: Progress, completion

**Player**:
The page of Guildhall on which a Trainee does an Activity. It is part of the web UI, not a service: the Engine behind it runs in Guildhall.
_Avoid_: LMS (Guildhall is the LMS)

**Engine**:
The part of Guildhall that plays cmi5 (`internal/cmi5`): it keeps Registrations, launch sessions, the activity's documents and statements, and decides what moveOn and satisfied mean. The live Courses and Preview both use it.
_Avoid_: Player (the page), runtime, LRS

**Registration**:
One person's run through one Course version: one per person and version, shared by every ordinary Assignment of it, and one per sitting for an Exam.
_Avoid_: Enrollment, attempt (an Attempt is a graded Submit)

**Launch**:
One opening of an AU in a Registration, with a cmi5 session of its own. At most one is live per Registration: a later launch of any AU in it abandons the one before.
_Avoid_: Session (a login's), handoff (the browser's exchange, below)

**Other LMS**:
A cmi5 LMS beside Guildhall that an Admin allows to launch Range Units here. Its learners get an account that only its launches open, and it is told their results.
_Avoid_: LMS alone (Guildhall is one), consumer, tenant

**Handoff**:
The single-use, two-minute link a launch of a publisher's AU answers with, on the launch's own path of the publisher site. Opening it rechecks the login and access and trades it, once, for the Lease.
_Avoid_: Launch URL (the cmi5 URL it leads to, which carries the fetch link)

**Lease**:
The cookie of one launch's path on the publisher site, held for the browser that opened the Handoff. Every file, fetch and xAPI request with it is checked again against the launch, the login that made it and the person's access, so it ends with any of them.
_Avoid_: Session, token

**Activity**:
A generated unit a Trainee opens in the Player: a page to read, a knowledge check or a quiz. Guildhall checks its answers on the server and records the results; a Review shows it and records nothing.

**Publisher site**:
The separate origin another publisher's packages play from, so that their scripts cannot act as the person signed in to Guildhall. By default it is port 8444 of Guildhall's own address. The checklist shows it as Publisher hosting.
_Avoid_: CDN, content server

## Progression

**XP**:
Points a Trainee earns once for each Range Unit or Exam they pass, in an amount set by its Range design's Rank.
_Avoid_: Score, points, credits

**Level**:
A person's numbered standing, rising with their total XP and never falling.
_Avoid_: Rank (that is a Range design's), tier, grade

## Ranges

**Range Library**:
The Admin pages for images and templates, Ansible roles and collections, Ludus Sources and Jobs. Forge groups published content with Courses and Ranges.

**Range design**:
What a Range is made from: its VMs and networks, with the roles and templates it needs. An Author writes one in the Forge, and several Courses may use it. Files, code and the API call it `blueprint`, which is Ludus's word.
_Avoid_: Blueprint (in what people read), lab, environment, scenario, template (for the whole range)

**Range**:
One deployed copy of a Range design, owned by a single person's Ludus user. A person launches one for a Range Unit, or by itself from the Ranges page.
_Avoid_: Instance, deployment, lab

**Reset**:
Putting a Range Unit's Range back as it was right after deploy, by rolling it back to the Ludus snapshot Guildhall took then. Only the Range's owner resets it; Attempts and passes stay.
_Avoid_: Revert, restore

**Workstation**:
The one VM in a Range that is the Trainee's entry point, reached from the browser or a one-click remote desktop file, and destroyed with its Range.
_Avoid_: jump box, attack box

**Range Limit**:
The most Ranges one person may hold at once, counting every Range until it is destroyed.
_Avoid_: Quota, slots

**Server Budget**:
The memory the Admin sets aside for Ranges, which the Ranges in existence may not exceed together.
_Avoid_: Capacity, quota

**Range Lifetime**:
How long a Range lives before Guildhall destroys it, which its owner may extend, and again whenever it is in its last hour.
_Avoid_: Expiry, TTL, lease

**Launch Queue**:
The first-come-first-served line of launches waiting for the Server Budget or a free deploy to start.
_Avoid_: Waitlist, backlog

**Visibility**:
Whether a Course or Range design is Public, seen and startable by any Trainee, or Private, seen only by those currently granted access.
_Avoid_: Access level, permissions

## The Forge

**Forge**:
The part of Guildhall where Authors make, test and publish content.
_Avoid_: editor (for the whole)

**Project**:
The internal name for one Course (including CTFs and Exams) or one Range design in the Forge, with its revisions and releases. An Author can make it there, upload it or link it to a Git repository. The pages show one state: Draft, Being tested, Waiting for review, Published or Retired, and Published with newer changes shows both.
_Avoid_: Repository, folder, workspace

**Revision**:
One save of a project, with its author, time and note. It never changes; restoring an old one makes a new one, and those that nothing needs can be cleared.
_Avoid_: Version (a release's number), commit (Git's)

**Release**:
One revision frozen for review with everything it uses, numbered, and never changed. Published, it is the version new people get.
_Avoid_: Version (for what is in review), build

**Check** (of a project):
What Guildhall tests by itself at every save: that the files make a working Course or Range design. `guildhall check` asks for the same from a command line.
_Avoid_: Validation, lint

**Test run**:
A release deployed on a real Range before review: every Check of a Range Unit must fail on the untouched Range and pass after the Author's solution.
_Avoid_: Test deploy, dry run, Attempt

**API key**:
A secret with which an agent or a program works as its person in one area: in the Forge on drafts and Test runs, or in Organizations, to look at those they are in, or to read or also change those they run. It never signs, approves or certifies.
_Avoid_: Token, password

## Catalog

**Catalog**:
The Range designs and Courses one install has approved for its people.
_Avoid_: Marketplace, content store

**Library**:
The Forge's pages of every Course and Range design that has a release: what is live and what was, to read and download. Instructors read the same in Teach.
_Avoid_: Manage Courses, repository

**Ready-made**:
A Course or Range design that comes with this version of Guildhall. An Admin publishes it, unchanged, with one button. Changed, it is a project like any other.
_Avoid_: Starter content (the folder in the repository), sample, template (a Ludus template)

**Candidate**:
A version of a Range design, Course or Dependency in a release that is not published yet. The pages say Being tested, Waiting for review or, in a list of versions, Not published yet.
_Avoid_: Draft (a project's newest revision), proposal

**Replaced**:
A Range design, Course or Dependency version that a newer release took the place of. People who started a Course on it go on with it, and new ones get the newer. A replaced Dependency version is never installed again, except the template a failed replacement removed, which is restored. Lists show each Range design, Course or Dependency once; its other versions are its history.
_Avoid_: Superseded, obsolete, deleted

**Approval**:
The act by which a person admits a release: another Author or an Admin than those who made it, unless an Admin turned that rule off. Code for the Ludus host always takes an Admin. It names the digest that was shown, and publishing follows from it. The button for it says Publish.
_Avoid_: Sign-off (an Instructor's, of an Exam)

**Dependency**:
Code a Range design needs on the Ludus server: a role, collection, or template, pinned to the exact version that was approved (a galaxy version, or the content digest of a project's role or template).
_Avoid_: Package, module, plugin

**Install**:
Putting an approved Dependency version on the Ludus server, replacing the copy of that name every Range uses. Publishing a release does it, or an Admin on the Dependencies page. Guildhall's own grader role is installed by Guildhall itself, at the first launch that needs it.
_Avoid_: Deploy, provision, sync

**Drift**:
An installed role or collection that the Ludus server no longer holds as Guildhall installed it: missing, at another version, or replaced by a later install. Flagged on the Dependencies page and in the review, never assumed away.
_Avoid_: Frozen environment

**Rank**:
A Range design's difficulty, one of E, D, C, B, A, S, or S+, from easiest to hardest.
_Avoid_: Level (that is a person's), tier, difficulty score

## People

**Admin**:
A person who manages everything in Guildhall, including the Ludus connection, users, and the Catalog.
_Avoid_: superuser, operator

**Author**:
A person who makes content in the Forge and approves other Authors' releases, but not code for the Ludus host.
_Avoid_: Editor, creator, content developer

**Instructor**:
A person permitted to assign and grade Courses, follow people's work and choose who goes on with a new release. Content is made by an Author.
_Avoid_: teacher

**Trainee**:
A person who launches assigned or self-selected training and works in its Range. The pages say person, and Learner where they name the role.
_Avoid_: Student, user

**Organization**:
A company, a department or a command with its own people, Work Roles and Owners. Belonging to one changes no Class, grade or right.
_Avoid_: Tenant, company, workspace

**Team**:
A part of an Organization or of another team, to any depth. Whoever is in a team belongs to everything it is in.
_Avoid_: Group, unit, department (for the thing)

**Example team**:
A team that comes with Guildhall, with its qualifications, Skillbooks, training and readiness targets. An Owner adds it to an empty Organization, and it is an ordinary team from then on.
_Avoid_: Template, which is a VM image, sample, demo

**Owner**:
Runs an Organization or a team, and every team in it: its people, qualifications, trainers and Classes. It is no server role.
_Avoid_: Manager, organization admin

**Qualification**:
What somebody can have in an Organization: a Work Role or a certification. It opens no site and no Course by itself. The API says work role for both.
_Avoid_: Credential, badge

**Work Role**:
A job somebody trains for in an Organization, such as Host Analyst. It can have proficiency levels.
_Avoid_: Position, billet, job role

**Certification**:
A qualification on top of a job, such as Team Lead. Somebody has it or not: it has no levels.
_Avoid_: Role (it is no job), certificate

**Category**:
What an Organization lists qualifications under, in its own words, such as Red Team.
_Avoid_: Group, department

**Watch, take control, connect**:
What whoever runs a Simulation does at a participant's Workstation: see its screen, use its keyboard and pointer beside the participant, or open it themself while the participant has not. The last two are always shown to the participant, and the first unless an Admin turned that off.
_Avoid_: Proctor, spy, shadow, hijack

**Proficiency level**:
How far somebody is in a Work Role, such as Basic, Senior and Master. Each Organization names its own.
_Avoid_: Level (alone: that is of XP), grade, rank

**Trainer**:
A checkbox on a person for one qualification, at one level: they answer who asks for it, sign its line items and suggest changes to its Skillbook. They need not be an Instructor.
_Avoid_: Mentor, evaluator

**Pipeline**:
What a qualification asks for before Qualified: a Path, Scenarios to take part in, both or nothing. The pages say **training**. It opens no Course to anybody.
_Avoid_: Curriculum, requirements

**Qualified**:
The day somebody finished the training of a Work Role, or an Owner or trainer recorded with a reason that they know the job. They work with supervision. It is recorded once and stays.
_Avoid_: Passed, certified

**Skillbook**:
What somebody shows a trainer before they are certified in a qualification, as numbered line items in sections. It comes in versions: one is in use, and at most one is being prepared. Somebody asks for it, and an Owner or trainer opens it.
_Avoid_: Checklist, logbook

**Line item**:
One thing in a Skillbook to show and have signed. It can be a Simulation to take part in.
_Avoid_: Task, requirement, step

**Signature**:
A trainer's word, with the date, that somebody showed a line item. It counts while the line item asks for the same, whatever its wording. One given by mistake is withdrawn with a reason, and both stay.
_Avoid_: Sign-off, approval

**Certified**:
An Owner decided that somebody may work alone in a qualification, on the version of the Skillbook they submitted. It is for good.
_Avoid_: Qualified, certification (that is a kind of qualification)

**Readiness target**:
How many people a team needs in a Work Role at a level, besides what the teams in it need. It blocks nothing.
_Avoid_: Quota, requirement

**Class**:
A named group of Trainees that can receive Assignments together. A person learns in as many Classes as they are put in. Joining one gives them what it was assigned, and leaving it takes only that. A Class has one or more Instructors, who choose its people; an Admin does so in every Class. Staff may learn in a Class too.
_Avoid_: Cohort, team, group

**Erase**:
Deleting a person with everything they did, and taking their email out of what stays. An Admin does it, to someone disabled, with their email typed as the confirmation. What others use stays, as by an "erased person". Deleting without erasing is only for someone who has no history.
_Avoid_: Purge, anonymize, forget

**Campaign**:
An Assignment of an ordered list of two or more Courses to one Class, CTFs among them but no Exam, with a title and a goal written for the whole Class. Members start with the first Course. Each later Course opens through the Campaign once all preceding Courses are passed, and stays open for good once opened. Credit earned out of order adds to the count without opening a Course. A locked Private Course stays unnamed unless the member has another grant. Staff may change its title, goal and days, and add a Course after the last until someone completes it. Its Class and the order of its Courses stay; Use again makes a new Campaign from it for another Class or order. Its roster on the Assignments page and its column in the Class's grid show each member the same count, current Course and reason to wait as their Home and the Campaign's own page. Once a member completes it, Guildhall keeps one dated completion receipt with the exact Course versions, which a later Approval, retirement or removal never withdraws.
_Avoid_: Program, path, track, curriculum
