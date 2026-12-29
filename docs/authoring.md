# Write, test and publish content

How an Author makes a Range design or a Course in the Forge. This page is the summary. The full recipe, with the templates, roles and networks of your own server, is the text the Forge gives an [AI agent](ai-agents.md), at `<GUILDHALL_URL>/api/forge/instructions`. How to make a good one is in its [skills](ai-agents.md#skills-for-an-agent-that-works-in-a-folder), which read well for people too.

## The files

One layout serves every way in: `blueprints/<id>/` (a Range design), `courses/<id>/` (a Course, CTF or Exam: `course.yml` with its pages, or a publisher's `cmi5.zip`), `templates/<name>/` and `ansible/roles/<name>/`. [`starter/`](../starter/README.md) is a working example, ready to be a repository of its own. To start from one of its Courses, pack its folder in a checkout, as in `tar czf file-permissions.tar.gz -C starter courses/file-permissions`, and upload that.

- **Make** a project in the Forge and write it there: units, questions, Checks, VMs and networks have forms, a page is written as the learner sees it, and every file can be opened as text. A form changes only what you change; comments and settings it does not know stay.
- **Upload** a zip or tar of the folder (`tar czf content.tar.gz -C <folder> .`). This needs no internet access. A later upload adds a revision to each project it holds.
- **Link** a Git repository over HTTPS or SSH, by branch, tag or full commit ID, with a credential if it is private. It is read-only in the Forge: change it there and pull. The first time, compare the SSH host key you are shown with the one its host publishes.

## Ready-made Courses

Guildhall comes with a [CTF](first-ctf.md) and seven Courses: two short ones to start with, and five on the basics of running systems, which are Linux, Windows, networks, SSH with tunnels, and Active Directory. The Range designs that they launch come with them. At the end of setup, an Admin selects Course cards and presses **Publish selected** to review the selection and its Range designs before confirming. **Go to Guildhall** finishes setup even if you skip publishing. Later, **Forge > Library > Ready-made** publishes everything ready at once. The page says what is ready now, what needs Ludus and which template Ludus has not built yet. Press **Publish** again when more is ready. The Courses are then in everyone's **Learn** and **Arena**. This works offline.

They need no Test run or review here, because they are published exactly as they were tested with this version of Guildhall. A copy you change is a project like any other. An update of Guildhall publishes nothing by itself, and leaves what you have as it is.

## Check the learner view

Open a Course project in **Forge → Projects → Learner view**. The card reflects the saved revision. The status above it tells you who can find the live release. Save edits before checking them.

- **Open Course preview** shows the description, objectives, outline and Range requirements.
- **Try Course** plays a temporary Preview. It records no learner progress. Range results are simulated. Use **Test runs** to check a real Range.

For optional practice, check the optional label in the outline and finish the required Units without launching a Range. In a real rehearsal, pass the practice Unit and check that its Debrief is still available after destroying the Range.

For an imported publisher ZIP, review its package outline in the Library. Publisher activities run only after publication.

## Offer one Course or a Campaign

### Study at your own pace

In **Learn > Courses**, open a card to see the description, outline and Range requirements. Choose **Start Course** to open the first available Unit, or **Save for later** to bookmark that release under **My learning** on Home in this browser. A bookmark records no progress and launches no Range. Home also shows the next lesson and keeps passed Courses under **Completed**.

In **Learn > Paths**, open a Class Campaign or explore a self-paced path through Public Courses. Self-paced paths suggest an order and let you open any step. Choose **Save path** to get an **Open Path** link on Home.

### Keep notes and draft a report

Open **Notebook** in a Course or lesson. **Notes** and **Report** save separately in your account for that Course version. Start blank, use an optional template or open a Sheet and choose **Add this Sheet to notes**. Check for **Saved** before closing the tab.

**Add to report** appends all your notes once. Edit the copy in **Write** or **Markdown** and check **Preview**. Leave credentials and personal data out. Instructors can review only the text you submit in a Campaign. Exams, CTFs and external LMS launches have no notebook.

### Design Courses for independent study

Publish the Course and give learners access. For an ordinary Course with an optional lab, choose **Optional practice** under the Range Unit’s **Course completion** setting in Forge, or set `move_on: NotApplicable` in YAML. Learners can finish the required Units without launching the lab. The optional Unit still needs Checks. It gives feedback and can unlock a Debrief, and earns no Course credit, XP or Campaign portfolio marks. Range Units default to `Passed`, which is required in Exams and CTFs.

Approve the Range designs before publishing the Course. If there are several labs, name each Range Unit after its environment and task. Learners choose one from **Range** on the outline or in a lesson. The panel stays open to show progress and connection options. Click outside it to minimize it, or choose **Open Range Unit** for the instructions and **Submit**.

Set `tags: [active-directory]` in `course.yml` to show **Active Directory** on the Course card in Learn. Recognized tags use the same categories as Range designs and work for reading and quiz Courses too. When no Course tag matches a category, the card uses the category of its first Range design, if it has one. Tag changes take effect for learners on the release that includes them.

To offer a self-paced path, include an ordered tag in each Course. For example, use `tags: [active-directory, "path:1/2:Directory basics"]` in the first Course and `tags: [active-directory, "path:2/2:Directory basics"]` in the second. Keep the title and total identical. The path appears when each position has one distinct, open Public Course. A Course can belong to several paths.

The [GOAD Course projects](../courses/README.md) are independent Forge imports. Review their author files with staff and publish the Courses you intend to offer. The optional labs work with the corresponding approved designs. For a Class with ordered unlocks, dates or assessment, use a Campaign.

### Assign work to a Class

Open a Class with learners in **Teach > Classes** and choose **Assign**. Choose **Course or Range design** for a single Assignment or **Campaign** for an ordered sequence. The form keeps that Class selected. Check the selected content, order and dates before selecting **Assign** or **Assign Campaign**. You can also start under **Teach > Assignments**.

To reuse a sequence, choose **Load a Campaign plan** in **New Campaign**. A JSON plan holds `kind: "campaign"`, a title, a goal and an ordered `courses` array of distinct Course slugs. **Use plan** fills the form after every Course is available in the picker. Choose the Class and dates in Teach, then check the order before assigning.

Learners open the Campaign from **Learn > Paths** or Home. The next Course opens as they finish the required work in the current one. In **Teach > Classes**, use **Progress** to focus on one Course or Campaign, **Compare all** for the full grid, or **People** to manage membership. The grid shows work assigned to this Class. If learners started a Public Course independently, assign it to the Class to follow their progress here. For a Course, **Missed items** shows what to revisit for the selected Class and version.

### Assess a Campaign portfolio

In **Teach > Assignments**, open the Campaign. Under **Campaign assessment**, choose the [rubric JSON](api.md#attach-a-campaign-rubric), select **Review rubric**, then **Attach rubric**. The rubric is visible to the Class and attaches once. Keep answer keys out of it. An Admin or an Instructor who teaches the Class can assess its portfolios. Reviewers must stay off the Class’s learner roster.

- In Learn, find **Campaign assessment** after the last Course. Choose **Open portfolio** if it’s closed, then **Add Course report** to review a saved report. Use **Edit copy** to remove private details or shorten it to fit the 32,000-character portfolio. **Reset copy** restores the saved text. Your notebook stays unchanged. Choose **Add to portfolio**, check **Preview**, then **Submit portfolio** and confirm. Edits here stay in this tab until submission. A later submission replaces the current text. Choose **Check for feedback** to refresh feedback while editing.
- In **Class > Progress**, select the Campaign and choose **Review portfolio** on the learner’s row, or select the learner from the Campaign assessment in Teach. Guildhall fills automatic criteria from comparable Quiz and required Range attempts on the learner’s Course release. Check earlier scores against any replacement submission and repeat the verification checks.
- **Save draft** lets reviewers for the Class see each other’s work. **Share feedback** sends the learner a note while they can still edit. **Release grade** freezes the grade and locks the portfolio, even if scores are pending. **Return to draft** hides the grade and keeps the latest separately shared note visible. The learner can resubmit during the Campaign’s open window. Due is a reminder.

A Campaign receipt records Course completion independently of the portfolio grade.

## Use the same content on several installations

Keep your team's content in a Git repository with the folders above at its root. In **Forge > Projects**, link it with a read-only credential if needed. Use a branch to follow ongoing work with **Pull**. For a fixed revision, enter the full 40-character commit ID on each installation. Some Git servers only allow branches and tags. In that case, compare the fetched commit with the one you reviewed. For disconnected installations, upload the same verified archive to each.

The Forge saves drafts in that installation's database. A container restart or image update never imports or publishes content. Keep the data volume or claim and back up the installation, including the database and keys. Git alone cannot restore approvals, Assignments or learner records.

**Forge > Library** shows releases and their history. After publication, an Instructor can assign a Course in Teach or an Admin can make it Public. An Exam and the Range designs it launches stay Private, so nobody can try them outside it: an Admin makes a Public design Private before the Exam is published. Learners find Courses and Exams in **Learn > Courses**, CTFs in **Arena**, and Assignments and work to resume on **Home**. A CTF needs a graded Range Unit.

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

A page looks in the editor as it does for the learner. Type, and press `/` at the start of a line for a heading, a list, a tip, commands, a diagram, a table or a picture. The buttons above do the same. Choose some words, and a small bar offers bold, italic, code and a link. Code is in color as you type it. Drag a block by the handle beside it, or move it with Alt and an arrow key. A picture can also be pasted or dropped in; the editor asks what it shows, for who cannot see it.

A link whose address is `#` and a Unit key, such as `[Open the practice instructions](#practice)`, leads to that Unit. Check flags missing keys. For early deployment, point learners to the **Range** button so they can keep reading as the Range builds.

The page is a Markdown file, and only the lines you change are written anew. **Markdown** shows the file itself, and **As a learner** the finished page. Escape leaves the text, so that Tab goes on to the next button.

## The map and the YAML of a Range design

The map shows the VLANs, their VMs and what may pass between them. Press a VM to change it, drag it to another VLAN, or pull the small arrow at the corner of a VLAN to another one for a new firewall rule. **YAML** at the right edge opens the range config beside the map. Change either side, and the other follows. A word that your Ludus server does not know is marked while you type, often with a button that corrects it.

For a reproducible address variant, open **Network > Preview a variant** on a draft copy. This requires one VLAN with explicit guest addresses, both network defaults set to `REJECT`, and no custom network rules or router overrides. The same design and round number give the same addresses. Review the proposed address changes and any fixed addresses in separate roles or Course instructions. Choose **Apply to draft**, then save and test the variant before approving it.

## The path

A project shows where it stands: **Draft**, **Being tested**, **Waiting for review** or **Published**. One that is published and has newer changes shows both. Under it are what learners see now and one button, the next step. If that step is someone else's, the page says whose.

1. **Draft.** Learners do not see it. Every save is a revision; compare and restore them. **Clear old revisions** removes those that nothing needs, for good, when they take too much room. Unsaved work stays in the browser tab until you save it, close the tab or sign out. If someone else changed the same file meanwhile, you see both versions and choose. An upload from an old revision is refused, so read the newer one first.
2. **Fix the problems.** Check runs at every save, names the file and what is wrong, and leads to the field. **Good to know** stops nothing, but the approver reads it too: such as a unit, Check or question whose key a release had and this one has not, as people's records are kept by it, or a firewall rule for a VLAN without a VM. A Range design is published before the Course that launches it.
3. **Start a test run**, for anything with a Range. It fixes the newest revision, so what is tested is what is published, and deploys it on a real Range of yours. First every Check must fail there; one with `expect: no_match` may pass, as it is for what must not happen. Then do what a learner should do, type the answers and press **Grade**: now every Check must pass. A Test run with a role, collection or template Ludus does not have yet waits for an Admin. You can go on without a passed one, with a reason that is kept.
4. **Publish.** With self-publishing enabled, choose **Publish now** or **Request peer review** when another reviewer is available. This works for individuals and teams. If peer review is required, choose **Send to review**. Select an eligible Author or Admin to put the request in their **Forge > Waiting for you** list, or leave **Anyone eligible** selected. Add a note about what changed. Requests stay in Guildhall. Other eligible reviewers can still read the changes under **Review**, publish the exact release or send it back. An Instructor needs the Author or Admin role to review. New code for the Ludus server always takes an Admin. An Admin can require peer review in **Admin > Settings**. An Admin who publishes a Course for the first time also says whether everyone can take it. Otherwise it is Private: only people it is assigned to find it.

   A reviewer comments on a line by pressing its number, on a file, on a unit or on the whole release. **Send it back** sends the comments together. The Author sees each at its unit or file under **Edit**, goes to it, answers it and marks it as done. A comment keeps the text it was about and says when that line changed since. The next review shows what is still open, which stops no approval.
5. **Published.** New people get it. Nobody is moved to the new release: on Assignments, give it to new people or to everyone who has not passed.

**With an AI agent, or from CI**: see [AI agents and CI](ai-agents.md).

## Trying things on Ludus yourself

Use the `ludus` CLI on your own Ludus account, one scratch Range per experiment, and name it in every command (`-r`). Create one at a time, with a number from 1 to 154 outside the reserved networks, and fetch your WireGuard profile again afterwards. Give an agent the go-ahead for each change; it never reads deploy logs or a WireGuard profile, which hold credentials. A role in your own scope with the name of a published one blocks your launches, as Ludus runs yours first. Remove only what the experiment made.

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

The first line says what the diagram shows. `->` draws an arrow and `--` a plain line, with spaces around them. What stands in parentheses goes under a box's name, and what follows the colon stands on the line. Check says which line it cannot read. In the editor you press **Edit** on the diagram and draw it: press a box or a line to change it, **Add a box**, and pull the small arrow beside a box to another one. **As text** shows the words instead. The places follow from the lines, so a diagram is always tidy.

## Flashcards and sheets

**Flashcards** are practice for what people should know by heart. A learner turns each card and says whether they knew it. One they missed comes back in the same round and again the next day; one they knew comes back after 3 days, then 7, 21 and 60. On the day one comes back, their Home says so. Nothing is scored, and a new release starts them afresh.

```yaml
  - kind: flashcards
    key: cards
    title: Commands to know by heart
    cards:
      - {key: ls, front: "Which command lists files?", back: ls}
```

**A sheet** is a page to keep beside the keyboard, such as a table of commands: tick **A cheat sheet** in the page's settings, or write `sheet: true`. In an ordinary Course, **Notebook > Add this Sheet to notes** appends the Sheet to private notes. **Copy as text** and **Download** give the learner plain text to paste from in any editor: commands as they are typed, and tables in columns. Give each command a cell of its own, with no words around it, so it can be pasted as it is. **Print** prints that page alone, black on white. Each has the Course's name and version at the top.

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

Under every unit a learner finds **Report a problem**: it is unclear, wrong or out of date, with a line of their own if they like. The project then shows how many reports are open, under **Projects** and on its page. Press it to read them by unit, each with the release it is about and without the learner's name, and to open the unit in the editor. Close a report with a reason once it is dealt with; a new release closes none by itself. A report is a learner's own text, so treat what it asks for as you would any stranger's.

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
