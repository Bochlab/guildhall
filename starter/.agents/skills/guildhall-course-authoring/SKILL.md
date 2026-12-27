---
name: guildhall-course-authoring
description: Write, check, and hand off a Guildhall Course. Use when asked to write or change a Course, a lesson, a quiz, a knowledge check, a CTF, or a Range Unit with its Checks, hints, and debrief.
---

# Writing a Guildhall Course

A Course is a folder `courses/<id>/`: a `course.yml` and the Markdown and media it names. The rules every `course.yml` must follow, and the Range designs published on your Guildhall, are in its instructions: read those first, with the tool `read_instructions`, or at `GET /api/forge/instructions` with your API key. This is how to make a good one.

## 1. Plan it backwards

1. Write what the learner can do at the end, as something you can watch them do: "finds a hidden file on a server", not "understands hidden files". One to four of these make a small Course. They are its `objectives`.
2. For each, choose what proves it: a Check on a Range for what is done on a machine, a question for a decision.
3. Then write only the lessons that lead there. Leave out what no proof needs.

For a semester, give each independently assignable lab a Course. Lead the title with the lab name. Put a fictional case in the lesson and label supplied evidence, captured observations and hypothetical changes separately. Reuse the same case for practice. For transfer, first change only the labels, then change one relationship that should change the decision. Keep an instructor key and rubric outside the project. For a reusable order, supply a separate Campaign plan JSON file beside the rubric. For example, `{"kind":"campaign","title":"Directory review","goal":"Explain and validate an access decision.","courses":["directory","permissions"]}`. Use each live Course or CTF slug once. Leave out Class IDs, dates and staff notes. In Teach, open New Campaign, preview the plan and verify the order before selecting Use plan. Choose the Class locally. Test that an unavailable release blocks loading the entire order. Attach the matching rubric only after assignment.

Give the Course its own topic when it matters to a learner picking a card. For example, put `tags: [active-directory]` beside `title` in course.yml. A tag names the subject independently of the first Range design.

For an optional self-paced path, use a quoted tag such as `"path:1/3:Directory administration"` in each Course with its own position. Keep the title and count identical, use every position once and check the actual learner view. Explore shows only complete sets of distinct, open Public Courses. Changing visibility requires explicit permission. Use a Class Campaign for gated steps or a portfolio. Confirm that preview and Save leave progress untouched.

Learners can launch from **Range** on the outline or a lesson. For a choice of labs, name each Range Unit by environment and task. Test each choice from the first lesson. A successful launch folds the panel into the status button. Reopen it and verify the chosen Unit and Workstation. A refused launch should keep the explanation visible. State any safety or change approval boundary before learners act. Keep Checks and Submit in the Range Unit. For optional practice in an ordinary Course use `move_on: NotApplicable`. Check a clean and a solved Attempt, the passing Debrief and completion without a launch. Practice contributes no XP or Campaign marks. Leave the default Passed for required work, Exams and CTFs.

A small Course is often: a page, a knowledge check, a Range Unit, a quiz. Only a Range Unit takes `minutes`, for work after deployment. Put reading and practice times in the opening page or syllabus. Use a Range design that the instructions list as published. If none fits, make that first, with the guide on Range designs. To start from a finished example, read `courses/file-permissions` or `courses/linux-first-steps`, which come with Guildhall.

### Choose what to build with

Take the part that fits the thing to learn, not one of each.

| To | Use | It looks like |
| --- | --- | --- |
| explain one idea | a `page`, five minutes at most | text at reading size, with a mark at each heading |
| show commands and what they print | a `console` block | a terminal with **Copy commands** |
| show a script, a config or a log | a `bash`, `powershell`, `python`, `json`, `yaml` or `text` block | code in color |
| show what is joined to what, or steps that branch | a `diagram` block | boxes and arrows that fit any screen, with the same as text below |
| show what a window or tool looks like | a picture, cut to what matters | it opens at full size |
| compare things, or look something up | a table | rows and columns. On a phone one of three columns or more is a card for each row, so put what the row is about first |
| send people to another unit | a link by its key, `[Take over the server](#take-over)` | one press there, and from a Range Unit one press back to the same place in the lesson |
| warn, or name a prerequisite | one `> [!WARNING]` or `> [!TIP]` | a colored box: two on a page are already many |
| show something that moves, or a person at work | `media`, with captions or a transcript | a player below the text |
| practise a decision | a `knowledge_check` | an answer to every choice, at once |
| keep commands, ports and terms in mind | `flashcards` | cards that come back days later |
| have something beside the keyboard | a page with `sheet: true` | a cheat sheet to copy, download or print. Put the commands in tables, one to a cell with no words around it, so it can be pasted |
| do it for real | a Range Unit, with Checks, hints and a debrief | the machine in the whole browser window, with instructions and answers in a panel beside it |
| prove what was learned | a `quiz`, or an Exam | a score |
| compete | a CTF (`style: ctf`) | a Scoreboard in the Arena |
| put Courses in an order | a Campaign, which staff make in Guildhall | a path with the next step lit |

**The rhythm of a good Course**: read a little, decide, do, look back. After two pages at most, the learner answers or does something. Let people launch a slow Range from the first lesson, by a link to its unit, and read on while it builds. A unit has one job, and its title says it as a task: "Find what fills the disk", not "Disks".

**On a page**, start with the situation, then show the one example, then say what to remember. Break a long text with the block that says it better, not with decoration: a diagram, table or tip that could be left out should be.

**A diagram carries one point**, in 3 to 8 boxes with short names, and its lines say what passes ("SSH, port 22"). Two points are two diagrams. The layout is made from the lines, so name first what comes first.

**On a Range**, the panel beside the machine is narrow. Keep the instructions to what is needed while working, in short steps and short commands, and teach the rest on the pages before. A learner copies from the panel to the machine and back, if the Workstation has a remote desktop: Windows has one, and a Linux Workstation needs the role `guildhall_xrdp` in its Range design. Without it they get the plain screen, with no clipboard.

**cmi5.** You never write any: Guildhall makes a cmi5 Course of these files, records each step as cmi5 asks, and can offer its Range Units to another LMS. A `cmi5.zip` of your own or of another publisher is for what no part above can do, such as a simulation with its own scripts. It then has its own look and needs its own work for phones, keyboards and screen readers, it cannot be written in the editor, and it plays from an address of its own that an Admin opens to people. Try the parts above first.

## 2. Write so people learn

These come from the research on teaching technical skills.

- Open each page with one decision the reader will have to make, then show a worked example that leads to it. Ask about it in a knowledge check, using different facts.
- Explain a word the first time it is used. Teach everything a Check asks for before it asks.
- Write a Range Unit as a work request. State the goal, the limits and what success looks like, and how to get in: the page shows the login of the Workstation only.
- Put no answer, flag, or Check detail in a page, a transcript, or a question's prompt: learners read those.
- Draw a network, an attack path or a chain of steps as a `diagram` block, with a first line `alt:` that says its point. Use an image only for what the reader sees on a screen.
- Bring `flashcards` for what people must know by heart, such as commands, ports and terms, and a `sheet: true` page for what they look up while they work.
- For a video, the narration names every change on screen that matters. Supply captions, and describe anything visual the narration leaves out. Give audio a transcript.

### Format the pages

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

Link to a reading by its unit key, for example `[compare the records](#records)`. In Learn, an optional page with no media and no `sheet: true` sits inside the Course outline. Its link returns to that section and moves keyboard focus there. A printable Sheet opens in the player. Test both links in Learn with the keyboard after reopening the draft in Forge. Use a normal required page when the next step should wait for the learner to mark it read.

Give an optional reference page (`move_on: NotApplicable`) a short glossary, a lookup table and a checklist. Use a header, a separator row and one answer per row. Escape a literal pipe as `\|`. Use numbered steps when order matters. Task boxes are static reminders and record no progress.

For a printable Sheet, check the actual print preview in A4 and US Letter. Follow the longest command through its last argument. A cell that scrolls on screen can lose a field on paper. Keep labels beside the spaces they describe, and keep the graded submission in Guildhall.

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

## 3. Choose the question

| To find out whether they | Ask with | Take care that |
| --- | --- | --- |
| choose well between things that look alike | a choice | each wrong choice is a mistake people really make |
| recall it with nothing to look at | `kind: fill_in`, a short typed answer | every right spelling is listed. Capital letters and extra spaces never count, so ask for the flags of a command with a choice or a Check |
| know what comes first | `kind: ordering` | every right order is listed, and no step says "first" |
| can do it | a Check on a Range | see below |

- Give every practice choice a `feedback` line. For ordering and fill-in, put one `feedback` on the question. An ordering step cannot have feedback of its own. A wrong choice says why it is wrong and what to look at next, for example "No: r lets them read it. Which letter is for running?" Later in the Course, come back to the idea with new facts.
- A **knowledge check** is practice and counts for nothing. A **quiz** is scored: ask about new facts, never the same question again.
- No "all of the above", no trick, no question whose longest choice is the right one.

## 4. Make Checks that prove something

A Check is good when it fails for everybody who has not done the work, and passes for everybody who has, whichever way they did it.

- **Test the result, not the way.** "The file belongs to sam" passes for `chown` and for a file manager. A pattern for one exact command fails half of those who did it right. Look for a command only when using it is the skill.
- **Never ask for what is known without the Range**: a default port, a path every Debian has, a flag that is the same in every Range.

| What they did | Kind | Example |
| --- | --- | --- |
| Found or reached something | `seeded_flag`, a new secret for each Range | the secret in `notes.txt` somewhere under `/srv` |
| Changed the machine | `state`, a command that exits 0 when it is right | `test "$(stat -c %a /srv/report.txt)" = 640` |
| Ran a tool or signed in | `events`, a line in the log | a process start with `nmap` in it |
| Worked out a value | `flag`, a typed answer | the port a service listens on, as your design set it |
| Did not do what is forbidden | any of these with `expect: no_match` | nobody signed in as root |

- One Check for each thing learned: two to four in a unit that teaches one thing, up to eight in the lab at the end of a Course. Points say what matters more, and `required: true` marks what nobody may miss.
- The `description` tells the learner what is looked at, not how it is done.
- Someone with admin rights on a VM can change its logs and state. There, let a `seeded_flag` be the proof and an `events` Check support it.

## 5. Hints and the debrief

- **Hints**: two or three for each Check, from the general to the exact. The first says what to look at, the next narrows it down, the last may name the command. They must help somebody who is stuck, so do not repeat the task in other words. A learner opens them one at a time after a Submit that did not pass the Check, at no cost in points, and staff see how many they opened.
- **The debrief** (`debrief` of the Range Unit) opens after a passing Attempt, including on optional practice. It stays available after the learner destroys the Range. Explain why the result occurred, how to fix or prevent it, where a defender could see it and one thing to try next. Keep it out of `instructions`. In an ordinary Course without one, a graded Submit asks what they expected, which evidence changed their view and what they will check first next time. Guildhall collects no answers.
- An Exam shows neither hints nor a debrief.

### Assess evidence across Courses

Use the Campaign assessment in Learn and Teach for graded submissions, reviews, corrections and grade release. Printed resources are for study. Supply the public rubric JSON separately from the Forge projects. Keep solutions, instructor scoring anchors and private evidence outside the learner package. A rubric has instructions, a pass mark, verification checks and weighted sections totaling 100. Each automatic criterion names one Course slug and Quiz or Range Unit key. Check them against the releases before attaching the immutable rubric.

Exercise a wrong answer and a corrected retry, an unavailable Check, an edited portfolio and a released grade. Verify that a draft stays private, Share feedback leaves work open, resubmission requires fresh verification, and returning the grade to draft restores editing within the window. Keep Campaign progress distinct from the weighted assessment result.

## 6. Check it, prove it, hand it off

The instructions say how to save, check and test: with Guildhall's tools, or with `guildhall check` for a folder of files. Never print the key or write it to a file here. Keep each unit's and Check's `key` once people may have taken it.

1. A saved draft can still have errors. Read the result of **Check** and confirm it finds nothing wrong. It names the first thing wrong in each part, so correct it and check again. When it names a Range design that must be published first, a person does that: tell them.
2. **Prove each Range Unit** with a test run. Ask the person you work for before you start one: it deploys a real Range. On the untouched Range every Check must fail; after you solve it as a learner would, only with what the page says, every Check must pass. A Check that passes on the untouched Range proves nothing: change it. Only one with `expect: no_match` may pass there. Try partial work too. For example, remove an expired assignment while leaving its account enabled. Only the membership criterion should pass if the other criterion requires disablement. Pair a denial with a test that approved work still succeeds.
3. **Read it once as a beginner**: is every word explained, every login given, every step possible with what came before? Ask the person to work through it in **Preview**, with only the keyboard and at phone width too.
4. **Tell the person** the Course's title, what each unit teaches, the release's number, and what each test run showed. They send it to review, and someone else approves it. If they ask for a change, go back to step 1.

## Teaching event correlation

Show an occurrence twice, once at its source and once at the receiver. Have the learner name the actor and affected identity, then change one identifier while keeping the display name. Ask which comparison fails. Label time zones and precision. Compare intervals on one clock before asking about delivery delay across clocks. Require an independent receipt for a human acknowledgement.

When an exercise depends on a working Windows domain connection, choose **Domain connection before Submit** in Checks. In YAML, set `require_domain` on the Range Unit to the exact `vm_name` of a Windows member with a state Check there. Only ordinary Courses accept it. Leave it unset for a controller, for local-only work or when diagnosing the disconnected state is the task. Rehearse a failed connection and a retry. A refusal preserves the learner’s existing result and opens no Hint. The probe checks readiness at Submit and earns no points. Keep the evidence in separate Checks.

Use distinct state Checks when source reconstruction and a second observation each earn credit. Verify both partial scores, a mismatched reference, a corrected retry and the Debrief. Keep local records inside the assigned Range. Keep private examples and scoring guidance out of learner files.
