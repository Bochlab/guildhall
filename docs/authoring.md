# Write, test and publish content

To try a lesson without a lab, [publish a ready-made Course](#ready-made-courses). To create your own, open **Forge > Courses** and choose how to start.

## The files

- **Make** a project in the Forge. Use forms for Units, questions, Checks, VMs and networks. Edit a page as the learner sees it, or open any file as text. Forms preserve comments and settings they do not recognize.
- **Upload** a ZIP or tar archive. This works offline. A later upload adds a revision to each project in the archive.
- **Link** a Git repository over HTTPS or SSH. Choose a branch, tag or full commit ID. For private repositories, supply a credential. Verify the SSH host key against the host’s published key. Linked projects are read-only in the Forge. Edit in Git and pull the changes.

### Upload a starter project

From the root of a Guildhall checkout, pack one Course from [the starter library](../starter/README.md).

```bash
tar czf file-permissions.tar.gz -C starter courses/file-permissions
```

Upload `file-permissions.tar.gz` in the Forge. For your own content, pack the folder with `tar czf content.tar.gz -C <folder> .` and keep this layout.

| Project | Folder | Contents |
| --- | --- | --- |
| Range design | `blueprints/<id>/` | VMs and networks |
| Course, CTF or Exam | `courses/<id>/` | `course.yml` and pages, or a publisher’s `cmi5.zip` |
| Template | `templates/<name>/` | VM template |
| Ansible role | `ansible/roles/<name>/` | Role files |

For your server’s templates, roles and networks, read the [Forge instructions](ai-agents.md) at `<GUILDHALL_URL>/api/forge/instructions`. The [authoring skills](ai-agents.md#skills-for-an-agent-that-works-in-a-folder) also work as writing guides.

## Ready-made Courses

Guildhall includes seven Courses, a [CTF](first-ctf.md) and their Range designs. Start with a short lesson or explore Linux, Windows, networks, SSH tunnels and Active Directory.

- **During setup**, select Course cards and press **Publish selected**. Review the Range designs and confirm. **Go to Guildhall** skips publishing.
- **After setup**, open **Forge > Courses > Ready-made**. Check which Courses need Ludus or an unbuilt template. **Publish** publishes everything ready at once. Return when more is ready.

Everyone who signs in can find the published content in **Learn** and **Arena**. This works offline.

The bundled files were tested with this version of Guildhall, so they need no additional Test run or review. Edited copies follow the usual process. An update leaves existing content alone and publishes nothing automatically.

## Arrange a Path

Open **Forge > Paths** and choose **New Path**. Add at least two Courses. Move them up or down, preview the order, then save the draft. An Admin can publish the reviewed order when every step is public. A Path grants no access on its own.

Choose **Assign published Path** to copy the order into a Campaign in Teach. Later Path edits leave that Campaign unchanged.

## Check the learner view

Open a card in **Forge → Courses**. Start on **Overview** and choose **Edit Course** when you want to make changes. The card reflects the saved revision. The status above it tells you who can find the live release. Save edits before checking them.

- The expanded **Course preview** shows the description, objectives, outline and Range requirements.
- **Try Course** plays a temporary Preview. It records no learner progress. Range results are simulated. Use **Test runs** to check a real Range.

![Saved Course card with Open Course preview and Try Course controls](assets/learner-view.webp)

*Compare the saved card with the live release status before sharing the Course.*

For optional practice, check the optional label in the outline and finish the required Units without launching a Range. In a real rehearsal, pass the practice Unit and check that its Debrief is still available after destroying the Range.

For an imported publisher ZIP, review its package outline under **Courses > All versions**. Publisher activities run only after publication.

## Offer one Course or a Campaign

### Study at your own pace

In **Learn > Courses**, open a card to see the description, outline and Range requirements. Choose **Start Course** to open the first available Unit, or **Save for later** to bookmark that release under **My Learning > Saved** for your account in this browser. A bookmark records no progress and launches no Range. Home shows the next lesson. Find completed work in **My Learning > Results**.

In **Learn > Paths**, open a Class Campaign or explore a self-paced path through Public Courses. Self-paced paths suggest an order and let you open any step. Choose **Save path** to get an **Open Path** link under **My Learning > Saved**.

### Keep notes and draft a report

Open **Notebook** in a Course or lesson. **Notes** and **Report** save separately in your account for that Course version. Start blank, use an optional template or open a Sheet and choose **Add this Sheet to notes**. Check for **Saved** before closing the tab.

**Add to report** appends all your notes once. Edit the copy in **Write** or **Markdown** and check **Preview**. Leave credentials and personal data out. Instructors can review only the text you submit in a Campaign. Exams, CTFs and external LMS launches have no notebook.

### Design Courses for independent study

Publish the Course and give learners access. Range Units default to `Passed`, which is required in Exams and CTFs.

For an optional lab in an ordinary Course, choose **Optional practice** under **Course completion** in Forge. In the Range Unit’s YAML, set:

```yaml
move_on: NotApplicable
```

Learners can finish the required Units without launching the lab. An optional Unit still needs Checks. It gives feedback and can unlock a Debrief but earns no Course credit, XP or Campaign portfolio marks.

Approve the Range designs before publishing the Course. If there are several labs, name each Range Unit after its environment and task. Learners choose one from **Range** on the outline or in a lesson. The panel stays open to show progress and connection options. Click outside it to minimize it, or choose **Open Range Unit** for the instructions and **Submit**.

Set `tags: [active-directory]` in `course.yml` to show **Active Directory** on the Course card in Learn. Recognized tags use the same categories as Range designs and work for reading and quiz Courses too. When no Course tag matches a category, the card uses the category of its first Range design, if it has one. Tag changes take effect for learners on the release that includes them.

To offer a self-paced path, include an ordered tag in each Course. For example, use `tags: [active-directory, "path:1/2:Directory basics"]` in the first Course and `tags: [active-directory, "path:2/2:Directory basics"]` in the second. Keep the title and total identical. The path appears when each position has one distinct, open Public Course. A Course can belong to several paths.

The [GOAD Course projects](../courses/README.md) are independent Forge imports. Review their author files with staff and publish the Courses you intend to offer. The optional labs work with the corresponding approved designs. For a Class with ordered unlocks, dates or assessment, use a Campaign.

### Assign work to a Class

Open a Class with learners in **Teach > Classes** and choose **Assign**. Choose **Course or Range design** for a single Assignment or **Campaign** for an ordered sequence. The form keeps that Class selected. Check the selected content, order and dates before selecting **Assign** or **Assign Campaign**. You can also start under **Teach > Assignments**.

To reuse a sequence, choose **Load a Campaign plan** in **New Campaign**. A JSON plan holds `kind: "campaign"`, a title, a goal and an ordered `courses` array of distinct Course slugs. **Use plan** fills the form after every Course is available in the picker. Choose the Class and dates in Teach, then check the order before assigning.

Learners open the Campaign from **Learn > Paths** or Home. Completing the required work unlocks the next Course.

In **Teach > Classes**, choose the view for your task.

- **Progress** focuses on one Course or Campaign. For a Course, use **Missed items** to see what this Class needs to revisit on the selected version.
- **Compare all** shows the full grid of assigned work. Assign a Public Course to the Class to follow independent learners here.
- **People** manages membership.

### Assess a Campaign portfolio

> **Before attaching a rubric.** The Class can see it and you can attach it only once. Keep answer keys out. An Admin or an Instructor who teaches the Class can review portfolios. Reviewers must stay off the learner roster.

**Set up the assessment**

1. Open the Campaign in **Teach > Assignments**.
2. Under **Campaign assessment**, choose the [rubric JSON](api.md#attach-a-campaign-rubric).
3. Select **Review rubric**, then **Attach rubric**.

**Submit a portfolio as a learner**

1. In Learn, find **Campaign assessment** after the last Course. Choose **Open portfolio** if closed.
2. Choose **Add Course report**. Use **Edit copy** to remove private details and fit the 32,000-character limit. **Reset copy** restores the saved text. Your notebook stays unchanged.
3. Choose **Add to portfolio** and check **Preview**. Edits stay in this tab until submission. Use **Check for feedback** to refresh feedback while editing.
4. Choose **Submit portfolio** and confirm. A later submission replaces the current text.

**Review and release a grade**

In **Class > Progress**, select the Campaign and choose **Review portfolio** on the learner’s row. You can also select the learner in the Campaign assessment in Teach.

![Submitted work and rubric in the Campaign assessment view](assets/portfolio.webp)

*Compare the submission with the rubric. Repeat verification checks and recheck earlier scores after a replacement submission.*

Guildhall fills automatic criteria from comparable Quiz and required Range attempts on the learner’s Course release.

| Action | Effect |
| --- | --- |
| **Save draft** | Other reviewers for the Class can see the draft. |
| **Share feedback** | The learner sees your note and can keep editing. |
| **Release grade** | Freezes the grade and locks the portfolio, even with pending scores. |
| **Return to draft** | Hides the grade and keeps the latest separately shared note visible. |

Learners can resubmit while the Campaign is open. The due date is a reminder.

A Campaign receipt records Course completion independently of the portfolio grade.

## Use the same content on several installations

Keep your team’s content in a Git repository with the project folders at its root. Link it in **Forge > Courses** with a read-only credential if needed.

- **Ongoing work**. Track a branch and use **Pull** to refresh it.
- **Same revision everywhere**. Enter the full 40-character commit ID on each installation. If the server only allows branches or tags, compare the fetched commit with the one you reviewed.
- **Disconnected installations**. Upload the same verified archive to each.

The Forge saves drafts in that installation's database. A container restart or image update never imports or publishes content. Keep the data volume or claim and back up the installation, including the database and keys. Git alone cannot restore approvals, Assignments or learner records.

**Forge > Courses > All versions** shows released Courses. Open a Course card and choose **Releases** for its history. After publication, an Instructor can assign a Course in Teach or an Admin can make it Public. An Exam and the Range designs it launches stay Private, so nobody can try them outside it: an Admin makes a Public design Private before the Exam is published. Learners find Courses and Exams in **Learn > Courses**, CTFs in **Arena**, and Assignments and work to resume on **Home**. A CTF needs a graded Range Unit.

## Roles of an Ansible collection

A Range design uses a role of a collection in two steps. Pin the collection in `blueprints/<id>/requirements.yml`:

```yaml
collections:
  - name: community.example
    version: 1.4.0
```

Then name the role in full, as `namespace.collection.role`, in the VM's `roles` in the range config:

```yaml
    roles:
      - community.example.web_server
```

Only the collection is pinned, installed and approved; its roles come with it. Check refuses a collection without a version, and a role whose collection is not in the file. As it runs on the Ludus host, an Admin approves it, before a Test run too. Collections that it needs are installed along with it, in whatever version fits that day: list them too, to fix theirs. In your own Ludus user, a copy of the collection, or a role with such a full name, blocks your launches, as Ludus could run yours instead.

## Recordings

The editor adds pictures to a page. Audio, video and captions come in through **Files**, **Upload files**, and the page names them in `course.yml`:

```yaml
    media:
      - {file: media/demo.mp4, alt: What it shows, captions: media/demo.vtt, transcript: media/demo.md}
```

A video needs captions or a transcript, and audio a transcript. A file may be 30 MB and a Course 60 MB: at 1 Mbit/s that is about four minutes of video in one file and eight in all.

Every published version keeps its files. Guildhall's data folder grows by about five times the size of a video with its first release, so leave room for that on the disk and in its backups.

## Writing a page

What a Course can be made of, and when to use what, is in the skill [guildhall-course-authoring](../starter/.agents/skills/guildhall-course-authoring/SKILL.md#choose-what-to-build-with).

The editor shows the page as learners see it.

| Task | How |
| --- | --- |
| Add a block | Press `/` at the start of a line or use the toolbar for headings, lists, tips, commands, diagrams, tables and pictures. |
| Format words | Select the text to apply bold, italic, code or a link. Code highlights as you type. |
| Move a block | Drag the side handle or press Alt and an arrow key. |
| Add a picture | Paste or drop it, then describe it for readers who cannot see it. |

A link whose address is `#` and a Unit key, such as `[Open the practice instructions](#practice)`, leads to that Unit. Check flags missing keys. For early deployment, point learners to the **Range** button so they can keep reading as the Range builds.

The page is a Markdown file, and only the lines you change are written anew. **Markdown** shows the file itself, and **As a learner** the finished page. Escape leaves the text, so that Tab goes on to the next button.

## The map and the YAML of a Range design

The map shows VLANs, their VMs and the traffic allowed between them.

- Select a VM to edit it or drag it to a different VLAN.
- Drag the arrow at the corner of one VLAN to another to create a firewall rule.
- Open **YAML** on the right to see the range config. Edits on either side update the other. The editor flags unknown terms and offers corrections when available.

### Preview an address variant

Use a draft with one VLAN, explicit guest addresses and both network defaults set to `REJECT`. Custom network rules and router overrides prevent this preview.

1. Open **Network > Preview a variant**. The same design and round number produce the same addresses.
2. Compare the proposed changes with fixed addresses in roles or Course instructions.
3. Choose **Apply to draft**, then save and test before approval.

## The path

A project shows where it stands: **Draft**, **Being tested**, **Waiting for review** or **Published**. One that is published and has newer changes shows both. Under it are what learners see now and one button, the next step. If that step is someone else's, the page says whose.

### Save and check the draft

Learners cannot see a draft. Each save creates a revision you can compare and restore. Unsaved changes stay in this tab until you save, close it or sign out.

- **Conflicting edits**. Compare both versions and choose which to keep. An upload from an old revision is refused. Read the newer revision first.
- **Clear old revisions** permanently removes revisions nothing needs.
- **Check** runs on save and links each problem to the file and field. Publish a Range design before its Course.
- **Good to know** lists nonblocking warnings for the approver. Look for removed Unit, Check or question keys used by learner records, or firewall rules for a VLAN with no VM.

### Test a Range

1. Press **Start a test run**. Guildhall fixes the latest revision and deploys it on your real Range. A missing role, collection or template requires an Admin.
2. Before doing the task, verify that every Check fails. A Check with `expect: no_match` may already pass because it checks what must stay absent.
3. Complete the learner’s steps, enter the answers and press **Grade**. Every Check should now pass. If you proceed without a passing run, Guildhall records your reason.

### Publish or request review

An Admin sets the review policy in **Admin > Settings**. New code for the Ludus server always needs an Admin.

| Policy | Available actions |
| --- | --- |
| Self-publishing, alone or in a team | **Publish now**, or **Request peer review** when a reviewer is available |
| Required peer review | **Send to review** |

Choose an eligible Author or Admin to put the request in **Forge > Waiting for you**, or leave **Anyone eligible** selected. Add a note about the change. Requests stay in Guildhall. An Instructor needs the Author or Admin role to review.

- **Reviewer**. Open **Review** to publish the exact release or send it back. Other eligible reviewers can do this too. Comment on a line by pressing its number, or comment on a file, Unit or release. **Send it back** sends the comments together.
- **Author**. Open **Edit** to reply and mark comments done. Each comment keeps the original text and indicates changes. Open comments appear in the next review but do not block approval.

### Check who can start

On first publication, an Admin can make a Course available to everyone. Otherwise it is Private and only assigned learners find it.

New learners get the new release. Existing learners stay on their release. In Assignments, give the update to new people or to everyone who has not passed.

**With an AI agent, or from CI**: see [AI agents and CI](ai-agents.md).

## Trying things on Ludus yourself

Use the `ludus` CLI with your own account.

1. Create one scratch Range at a time. Choose a number from 1 to 154 outside reserved networks, then fetch your WireGuard profile again.
2. Name the Range with `-r` in every command. Approve each agent change individually. Keep deploy logs and WireGuard profiles away from the agent because they hold credentials.
3. Remove only what the experiment created. Roles in your scope run first, so a name shared with a published role blocks your launches.

Keep keys, WireGuard configs, Range passwords and raw logs out of the content, Git and the agent's context.

## Questions

A knowledge check or a quiz asks three kinds of questions:

- **One answer picked** from 2 to 12 choices.
- **A typed answer** (`kind: fill_in`), right when it equals one of up to 20 `answers`. Capital letters do not count, nor spaces at the ends, and several spaces are one. Everything else counts, so list each spelling that is right. Where capitals matter, as in the flags of a command, use a choice or a Check on a Range.
- **Steps put in order** (`kind: ordering`), written in a right order. When more than one is right, add the others as `orders`, each one line of keys such as `"b, a, c"`. Learners get the steps sorted by the alphabet and move them with buttons, by mouse, touch or keyboard.

```yaml
      - key: show
        kind: fill_in
        prompt: Which command prints the working directory?
        answers: [pwd, /bin/pwd]
        feedback: "pwd is short for print working directory."
      - key: order
        kind: ordering
        prompt: Put the steps of a safe change in order.
        choices: [{key: a, text: Copy the file}, {key: b, text: Edit it}, {key: c, text: Compare both}]
        feedback: Keep a copy before you change anything.
```

In a knowledge check these two need their own `feedback`, shown after each answer. Once a release is in use, the editor shows under each question the wrong answers people gave and how many people gave each, without names. If one of them is right after all, press **Accept it** and make a new release; scores that were recorded stay as they are.

## Diagrams

Write a small diagram as text in a page, in the instructions or in a debrief. Guildhall draws it as a still picture and gives the same as text below it, for a screen reader or a small phone.

````markdown
```diagram
alt: The attacker reaches the server only through the workstation.
Attacker (10.2.99.1) -> Workstation: RDP
Workstation (10.2.10.21) -> Server: SMB
Workstation -- Printer
```
````

Describe the diagram on the first line. Check identifies lines it cannot read.

- Surround `->` with spaces for an arrow or `--` for a plain line.
- Put supporting text in parentheses under a box name. Text after the colon labels the line.

To draw instead, press **Edit**. Select a box or line to change it. Choose **Add a box**, then drag the arrow beside a box to another one. Guildhall arranges the boxes from their connections. **As text** returns to the source.

## Flashcards and sheets

**Flashcards** are practice for what people should know by heart. A learner turns each card and says whether they knew it. One they missed comes back in the same round and again the next day; one they knew comes back after 3 days, then 7, 21 and 60. On the day one comes back, their Home says so. Nothing is scored, and a new release starts them afresh.

```yaml
  - kind: flashcards
    key: cards
    title: Commands to know by heart
    cards:
      - {key: ls, front: "Which command lists files?", back: ls}
```

**A sheet** is a page to keep beside the keyboard. Tick **A cheat sheet** in the page settings or set `sheet: true`. Put each command in a cell of its own so learners can paste it directly.

- **Notebook > Add this Sheet to notes** appends the Sheet to private notes in an ordinary Course.
- **Copy as text** and **Download** preserve commands and table columns as plain text.
- **Print** prints just the Sheet in black and white.

Each copy includes the Course name and version at the top.

## Hints and the debrief

A Check takes up to five `hints`. Write them from the general to the exact: the first says what to look at, the last may name the command. A learner opens them one at a time after a Submit that did not pass the Check, and loses no points. You see how many they opened on their page under Trainees. Many opened hints at one Check mean that the lesson before it leaves something out.

A Range Unit takes a `debrief` in Markdown, without images. A passing Attempt unlocks it, including on optional practice. Learners can return to it after destroying the Range. Explain why the change worked, what a defender would have seen and what to try next. Exams show neither Hints nor Debriefs.

```yaml
    debrief: |
      `sudo` lent your account the rights of root for one command.
    checks:
      - key: root-flag
        kind: seeded_flag
        description: The flag in /root/flag.txt.
        points: 10
        vm: "{{ range_id }}-desktop"
        path: /root/flag.txt
        hints:
          - Only root can look into /root. Which command lets you act as root?
          - The kali user may use sudo.
```

## What learners report

Under every unit a learner finds **Report a problem**: it is unclear, wrong or out of date, with a line of their own if they like. The Course card and its overview show how many reports are open. Press it to read them by unit, each with the release it is about and without the learner's name, and to open the unit in the editor. Close a report with a reason once it is dealt with; a new release closes none by itself. A report is a learner's own text, so treat what it asks for as you would any stranger's.

One person has at most three open reports on a unit and 20 on a Course. An Exam takes reports only after its sign-off.

## Writing lessons and reference pages

Use a short heading for each decision. The player supplies the activity title. Put file names, flags and short commands in backticks. Put a diagram on its own line, for example `![Owner and group fields in a listing](images/fields.png)`. Use a local PNG, JPEG, GIF or WebP, then explain the takeaway beside it.

Use a fenced `console` session for commands with output. Start commands at column one with `$` followed by a space. **Copy commands** takes these lines in order, strips the prompt and preserves backslash continuations, including indentation. If any line starts with a dollar prompt, lines beginning with `#` are output. Only a block without dollar prompts treats `#` followed by a space as a command prompt. Keep the two prompt styles in separate blocks.

Put output that resembles the active prompt in a separate `text` fence. For `PS C:\>` or `user@host` prompts, remove the prompt and use a `powershell` or `bash` fence for the commands. Split examples at a decision or when commands are alternatives. Use `bash` without prompts for scripts. Other highlighted fences are `python`, `json` and `yaml`.

```console
$ whoami
sam
```

Use a top-level quote with a marker alone on the first line for an exception or a prerequisite. Choose NOTE, TIP, IMPORTANT, WARNING or CAUTION. Keep ordinary explanations in paragraphs.

```md
> [!TIP]
> Read the owner column first.
```

Give an optional reference page (`move_on: NotApplicable`) a short glossary, a lookup table and a checklist. Use a header, a separator row and one answer per row. Escape a literal pipe as `\|`. Use numbered steps when order matters. Task boxes are static reminders and record no progress.

```md
## Quick reference

| Question | Command |
| --- | --- |
| Who am I? | `whoami` |
| Where am I? | `pwd` |

## Checklist

- [ ] Confirm the account.
- [ ] Check the working directory.
```

Preview the draft at phone width. Tab to wide tables and code, scroll them with the arrow keys, open diagrams at full size and paste copied commands into a text editor to verify them.

## Practice again later, without help

People keep what they use again some days later with nothing to look at. An example for the ready-made Course **File permissions**: keep the exercise with the Instructor, outside the Course. During guided work, use the example's `chmod 640 notes.txt` to show how the group bits tell you whether a teammate can edit the file.

Later, put the worked example away. Give the learner only this new case and allow time for an unaided decision before offering help.

> The file listing reads `-rw-rw---- 1 pat reviewers 86 Mar 12 11:15 outline.txt`. Lee belongs to `reviewers` and Jo does not. Based on these permissions, can Lee edit the file contents? Can Jo? Point to the evidence for each decision.

Count success when the learner makes both decisions correctly and points to the group and other write bits. In the pilot, have the Instructor record each learner's unaided success (yes/no), time from seeing the case to giving both decisions, and number of requests for help. Keep separate rows for guided work and later independent practice. Mark any answer reached with a hint as assisted. A two-person class tests feasibility only.
