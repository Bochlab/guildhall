---
name: guildhall-course-authoring
description: Write, check, and hand off a Guildhall Course in this repository. Use when asked to write or change a Course, a lesson, a quiz, a knowledge check, or a Range Unit here.
---

# Writing a Guildhall Course

A Course is a folder under `courses/<id>/`: a `course.yml` and the Markdown and media it names. The rules every `course.yml` must follow, and the Range designs published on your Guildhall, are in its instructions: `GET /api/forge/instructions` with your API key, or **Authoring instructions** on the Forge page for a person. Read them first.

## The loop: from a topic to a release

### 1. Write

Start from `courses/file-permissions/` at the root of this content repository: copy it to `courses/<id>/` (the folder name is the Course's id: lowercase letters, digits and `-`), then change the title, units and pages to the topic. If that example is absent, use the Course layout in the instructions above. Keep each unit's `key` once people may have taken it.

- A Range Unit launches one Range design. Use only one the instructions list as published, and name its VMs as that line names them.
- Put no answer, flag, or Check detail in a page, a transcript, or a question's prompt: learners read those.

#### Write so people learn

These come from the research on teaching technical skills.

- Open each page with one decision the reader will have to make, then show a worked example that leads to it. Ask about it in a knowledge check, using different facts.
- Give every practice choice a `feedback` line. A wrong choice says why it is wrong and what to look at next, for example "No: r lets them read it. Which letter is for running?" Later in the Course, come back to the idea with new facts.
- Draw a network, an attack path or a chain of steps as a `diagram` block, with a first line `alt:` that says its point. Use an image only for what the reader sees on a screen.
- Bring `flashcards` for what people must know by heart, such as commands, ports and terms, and a `sheet: true` page for what they look up while they work.
- Ask for a typed answer (`kind: fill_in`) when recalling it is the skill, such as the name of a command, and for an order (`kind: ordering`) when the sequence is. List every spelling and every order that is right. Capital letters and extra spaces never count in a typed answer.
- Write a Range Unit as a work request. State the goal, the limits and what success looks like. Give each Check `hints`, in order: the first says what to look at, the last may name the command. A learner opens them one at a time after a Submit that did not pass the Check, at no cost in points, and staff see how many they opened.
- Leave the debrief out of `instructions` and write it as the Range Unit's `debrief`: why it worked, what a defender would have seen, and something to try while the Range is still there. A learner reads it once they passed the unit. In an ordinary Course a graded Submit also asks what they expected, which evidence changed their view and what they will check first next time, as long as there is no debrief to read. Guildhall collects no answers. An Exam shows neither hints nor a debrief.
- For a video, the narration names every change on screen that matters. Supply captions, and describe anything visual the narration leaves out. Give audio a transcript.
- In Preview, work through the Course with only the keyboard and at phone width.

#### Format the lesson and reference page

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

Preview at phone width. Tab to wide tables and code, scroll them with the arrow keys, open diagrams at full size and paste copied commands into a text editor to verify them.

#### Later independent practice for the File permissions example

Keep this exercise with the Instructor, outside the Course package. During guided work, use the example's `chmod 640 notes.txt` to show how the group bits tell you whether a teammate can edit the file.

Later, put the worked example away. Give the learner only this new case and allow time for an unaided decision before offering help.

> The file listing reads `-rw-rw---- 1 pat reviewers 86 Mar 12 11:15 outline.txt`. Lee belongs to `reviewers` and Jo does not. Based on these permissions, can Lee edit the file contents? Can Jo? Point to the evidence for each decision.

Count success when the learner makes both decisions correctly and points to the group and other write bits. In the pilot, have the Instructor record each learner's unaided success (yes/no), time from seeing the case to giving both decisions, and number of requests for help. Keep separate rows for guided work and later independent practice. Mark any answer reached with a hint as assisted. A two-person class tests feasibility only.

### 2. Check

With `GUILDHALL_URL` and `GUILDHALL_API_KEY` set, `guildhall check .` saves every project of this folder as a draft and prints what is wrong with each. Fix it and run it again until it exits 0. Exit code 4 names a Range design that a person must publish first: tell them. Never print the key or write it to a file here.

### 3. Prove the Checks

Make a release and a test run of each Range Unit, as the instructions say under "Check and test". Ask the person you work for before you start one: it deploys a real Range. On the untouched Range every Check must fail; after you solve it as a learner would, every Check must pass. A Check that passes on the untouched Range proves nothing: change it. Only one with `expect: no_match`, for what must not happen, may pass there.

### 4. Hand off

Tell the person you work for the Course's title, what each activity teaches, the release's number, and what each test run showed. They play it with **Preview**, send it to review, and someone else approves it. If they ask for a change, go back to step 1.
