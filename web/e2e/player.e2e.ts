import { mkdirSync, readFileSync, writeFileSync } from "node:fs"
import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, approvedExam, approvedSeed, invitedLearner, nav, onAdminPage, page, person, post, shots, openPerson } from "./staff"

// The Course player from first page to passed quiz; then every page, on an install in use: Courses of each style, and a
// learner they are assigned to.

onAdminPage(async () => {
  await approvedSeed()
  const learner = await invitedLearner()
  await approvedCourse("first-flag")
  await approvedExam()
  const today = new Date().toLocaleDateString("sv-SE")
  for (const slug of ["linux-first-steps", "first-flag"]) await post("/api/assignments", { kind: "course", slug, personIds: [learner] })
  await post("/api/assignments", { kind: "course", slug: "final-exam", personIds: [learner], opensOn: today, closesOn: today })
})

/** Back to the Course, by the breadcrumb. */
const up = (p: Page) => p.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last().click()

test("play a Course's page, knowledge check, and quiz in the Course player", async () => {
  test.setTimeout(300_000) // accessibility checks at two widths on six screens
  // An author's generated Course: a page with a video, a knowledge check, a quiz passing at two of three, and a page
  // there to watch, with a short playable video, its captions, and a transcript whose image sits one folder up.
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/basics`
  mkdirSync(`${dir}/media/notes`, { recursive: true })
  writeFileSync(`${dir}/course.yml`, `title: Basics
description: Read, practise, and pass a quiz.
units:
  - kind: page
    key: intro
    title: Introduction
    page: intro.md
    media:
      - file: media/demo.mp4
        alt: A terminal listing files
        captions: media/demo.vtt
        transcript: media/demo.md
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - key: run
        prompt: Which letter lets the owner run a file?
        choices:
          - {key: r, text: r, feedback: "No: r lets them read it."}
          - {key: x, text: x, feedback: "Yes: x lets them run it."}
        answer: x
      - {key: where, kind: fill_in, prompt: "Which command prints the working directory?", answers: [pwd], feedback: It is short for print working directory.}
      - key: safe
        kind: ordering
        prompt: Put the steps of a safe change in order.
        choices: [{key: copy, text: Copy the file}, {key: edit, text: Change the file}, {key: compare, text: Compare both files}]
        orders: ["copy, compare, edit"]
        feedback: Keep a copy before you change anything.
  - kind: quiz
    key: final
    title: Final quiz
    pass_mark: 0.67
    questions:
      - {key: q1, prompt: "Which command lists files?", choices: [{key: a, text: ls}, {key: b, text: cd}], answer: a}
      - {key: q2, prompt: "Which command prints the working directory?", choices: [{key: a, text: pwd}, {key: b, text: rm}], answer: a}
      - {key: q3, prompt: "Which command shows a file?", choices: [{key: a, text: cat}, {key: b, text: mv}], answer: a}
  - kind: page
    key: watch
    title: Watch the listing
    move_on: NotApplicable
    page: watch.md
    media:
      - file: media/demo.webm
        alt: A test pattern while the listing scrolls
        captions: media/demo-webm.vtt
        transcript: media/notes/listing.md
`)
  writeFileSync(`${dir}/intro.md`, `# Files

Every file has an owner, a group, and permissions.

| Position | Who it applies to |
| --- | --- |
| First | Owner |
| Second | Group |
| Third | Everyone else |

## Read a listing

\`\`\`console
$ ls -l \\
    notes.txt
-rw-r----- 1 sam editors 42 Dec 20 09:00 notes.txt
$ cat notes.txt
# A comment in the file
\`\`\`

> [!TIP]
> Start with the owner. Read each group of three letters from left to right.

## Checklist

- [ ] Find the owner and group.
- [ ] Check who can read \`notes.txt\`.
`)
  writeFileSync(`${dir}/media/demo.mp4`, "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom")
  writeFileSync(`${dir}/media/demo.vtt`, "WEBVTT\n\n00:00.000 --> 00:02.000\nls -l lists files\n")
  writeFileSync(`${dir}/media/demo.md`, "The presenter runs ls -l and reads the owner column.\n")
  writeFileSync(`${dir}/watch.md`, "Watch the listing, then read its transcript.\n")
  writeFileSync(`${dir}/media/demo.webm`, readFileSync(new URL("./fixtures/demo.webm", import.meta.url)))
  writeFileSync(`${dir}/media/demo-webm.vtt`, "WEBVTT\n\n00:00.000 --> 00:03.000\nThe listing scrolls by\n")
  writeFileSync(`${dir}/media/notes/listing.md`, "The listing, as a picture:\n\n![The listing](../shot.png)\n")
  writeFileSync(`${dir}/media/shot.png`, readFileSync(new URL("./fixtures/shot.png", import.meta.url)))
  const id = await approvedCourse("basics")
  expect((await page.request.post(`/api/courses/${id}/visibility`, { data: { public: true } })).status()).toBe(204)

  // Its card on the Course list counts its activities, as every read of the person's standing does.
  await page.goto("/courses")
  const card = page.getByRole("list", { name: "Courses" }).getByRole("link", { name: /Basics/ })
  await expect(card.getByRole("progressbar", { name: "Units done" })).toBeVisible()
  await expect(card).not.toContainText("Reading only")
  await page.goto("/courses/basics")
  const activities = page.getByRole("list", { name: "Outline" })
  // Each row is one link, named as its unit.
  await expect(activities.getByRole("link", { name: "Introduction", exact: true })).toBeVisible()
  await expect(activities.getByRole("listitem").filter({ hasText: "Introduction" }).getByRole("link")).toHaveCount(1)
  await checkAll(page, "Course page with activities")

  // A page: its video with captions and a transcript, then Mark as read, which records it once.
  await activities.getByRole("link", { name: "Introduction", exact: true }).click()
  await expect(page).toHaveURL(/\/courses\/basics\/intro\?v=\d+$/)
  await expect(page.getByRole("heading", { level: 1, name: "Introduction" })).toBeVisible()
  await expect(page.getByRole("region", { name: "Page" }).getByText("Every file has an owner")).toBeVisible()
  const watch = page.getByRole("region", { name: "Watch" })
  await expect(watch.locator("video track[kind=captions]")).toHaveAttribute("src", /\/api\/learn\/launches\/\d+\/files\/media\/demo\.vtt$/)
  await expect(watch.getByText("A terminal listing files")).toBeVisible()
  await watch.getByText("Transcript").click()
  await expect(watch.getByText("The presenter runs ls -l")).toBeVisible()
  await shots(page, "lesson", () => page.evaluate(() => window.scrollTo(0, 0)))
  const read = page.getByRole("region", { name: "Page" })
  await expect(read.getByRole("columnheader", { name: "Position" })).toBeVisible()
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"])
  await read.getByRole("button", { name: "Copy commands" }).click()
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe("ls -l \\\n    notes.txt\ncat notes.txt")
  await page.context().clearPermissions()
  const viewport = page.viewportSize()!
  await page.setViewportSize({ width: 320, height: 800 })
  for (const block of [read.locator("pre"), read.getByRole("table").locator("..")]) {
    await block.focus()
    await page.keyboard.press("ArrowRight")
    await expect.poll(() => block.evaluate((e) => e.scrollLeft)).toBeGreaterThan(0)
  }
  await page.setViewportSize(viewport)
  await checkAll(page, "page activity")
  // One press records it and opens the next unit, which the page names.
  await expect(page.getByText("Next: Practice", { exact: true })).toBeVisible()
  await page.getByRole("button", { name: "Mark as read and go on" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Practice" })).toBeVisible()
  // Opened again, it is done, and the one next step is right there.
  await page.goBack()
  await expect(page.getByRole("list", { name: "At a glance" }).getByText("Finished")).toBeVisible()
  await expect(page.getByRole("button", { name: /^Next: Practice/ })).toBeVisible()
  await checkAll(page, "page activity done, with its next step")
  await shots(page, "play-page-next")
  await up(page)
  await expect(page).toHaveURL(/\/courses\/basics$/)
  await expect(activities.getByRole("listitem").filter({ hasText: "Introduction" }).getByText("Done", { exact: true })).toBeVisible()

  // A page there to watch opens from the Course: its video plays, a caption cue loads, and the transcript's image,
  // one folder up from it, shows from the frozen version.
  await activities.getByRole("link", { name: "Watch the listing", exact: true }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Watch the listing" })).toBeVisible()
  const video = page.getByRole("region", { name: "Watch" }).locator("video")
  await video.evaluate((v: HTMLVideoElement) => { v.muted = true; v.textTracks[0].mode = "hidden"; return v.play() })
  await expect.poll(() => video.evaluate((v: HTMLVideoElement) => v.currentTime)).toBeGreaterThan(0.2)
  await expect.poll(() => video.evaluate((v: HTMLVideoElement) => v.textTracks[0].cues?.length ?? 0)).toBe(1)
  await page.getByRole("region", { name: "Watch" }).getByText("Transcript").click()
  const img = page.getByRole("img", { name: "The listing" })
  await expect(img).toHaveAttribute("src", new RegExp(`/api/courses/${id}/files/media/shot\\.png$`))
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(16)
  await expect(page.getByRole("button", { name: "Mark as read" })).toHaveCount(0)
  // Nothing in it is scored: it reads Optional, never Practice, and promises no score.
  const watchGlance = page.getByRole("list", { name: "At a glance" })
  await expect(watchGlance.getByText("Optional", { exact: true })).toBeVisible()
  await expect(watchGlance.getByText("Practice", { exact: true })).toHaveCount(0)
  await expect(page.getByText(/what you score here|Practice:/)).toHaveCount(0)
  await video.evaluate((v: HTMLVideoElement) => v.pause())
  await checkAll(page, "page to watch")
  await up(page)

  // A knowledge check: feedback on each answer, shown only beside the answer it is for, and it completes once every
  // question is answered.
  await activities.getByRole("link", { name: "Practice", exact: true }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Practice" })).toBeVisible()
  await expect(page.getByRole("navigation", { name: "Outline" }).getByRole("heading")).toHaveText(/^Unit \d+ of \d+$/)
  const q = page.getByRole("group", { name: /Which letter lets the owner run a file/ })
  await q.getByLabel("r", { exact: true }).check()
  await q.getByRole("button", { name: /Check answer/ }).click()
  await expect(q.getByRole("status")).toContainText("Not quite. No: r lets them read it.")
  await q.getByLabel("x", { exact: true }).check()
  await expect(q.getByRole("status")).toHaveCount(0)
  await q.getByRole("button", { name: /Check answer/ }).click()
  await expect(q.getByRole("status")).toContainText("Right. Yes: x lets them run it.")
  // A typed answer: its capital letters and spaces do not count, and Enter checks it.
  const typed = page.getByRole("group", { name: /prints the working directory/ })
  await expect(typed.getByRole("button", { name: /Check answer/ })).toBeDisabled()
  await typed.getByRole("textbox").fill("print")
  await typed.getByRole("textbox").press("Enter")
  await expect(typed.getByRole("status")).toContainText("Not quite. It is short for")
  await typed.getByRole("textbox").fill("  PWD ")
  await expect(typed.getByRole("status")).toHaveCount(0)
  await typed.getByRole("button", { name: /Check answer/ }).click()
  await expect(typed.getByRole("status")).toContainText("Right.")
  // Steps come sorted by the alphabet, move with the keyboard alone, and the focus goes along with the step.
  const steps = page.getByRole("group", { name: /steps of a safe change/ })
  const now = () => steps.getByRole("listitem").allInnerTexts().then((all) => all.map((t) => t.replace(/^\d+\s*/, "").trim()))
  expect(await now()).toEqual(["Change the file", "Compare both files", "Copy the file"])
  await expect(steps.getByRole("button", { name: /Check answer/ })).toBeDisabled()
  await steps.getByRole("button", { name: "Keep this order" }).click()
  await steps.getByRole("button", { name: /Check answer/ }).click()
  await expect(steps.getByText("Not quite. Keep a copy")).toBeVisible()
  // An arrow that cannot move its step is faded, beside the one that can.
  await expect(steps.getByRole("button", { name: "Move Copy the file down" })).toBeDisabled()
  await expect(steps.getByRole("button", { name: "Move Copy the file down" })).toHaveCSS("opacity", "0.4")
  await expect(steps.getByRole("button", { name: "Move Copy the file up" })).toHaveCSS("opacity", "1")
  await steps.getByRole("button", { name: "Move Copy the file up" }).focus()
  await page.keyboard.press("Enter")
  await expect(steps.getByRole("button", { name: "Move Copy the file up" })).toBeFocused()
  await expect(steps.getByText("Copy the file is now step 2 of 3.")).toBeAttached()
  await page.keyboard.press("Enter")
  await expect(steps.getByRole("button", { name: "Move Copy the file down" })).toBeFocused()
  expect(await now()).toEqual(["Copy the file", "Change the file", "Compare both files"])
  await steps.getByRole("button", { name: /Check answer/ }).click()
  await expect(steps.getByText("Right. Keep a copy")).toBeVisible()
  // By touch it is a tap on the same buttons: the other right order.
  await steps.getByRole("button", { name: "Move Change the file down" }).click()
  await steps.getByRole("button", { name: /Check answer/ }).click()
  await expect(steps.getByText("Right. Keep a copy")).toBeVisible()
  await shots(page, "play-practice")
  await expect(page.getByRole("list", { name: "At a glance" }).getByText("Finished")).toBeVisible()
  await checkAll(page, "knowledge check")
  // Next closes this activity and leads straight on.
  await page.getByRole("button", { name: /^Next: Final quiz/ }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Final quiz" })).toBeVisible()
  await up(page)

  // A quiz: Save for later says so, the outline waits for it, and the answer comes back later. A failed save says
  // so and keeps the choices.
  await activities.getByRole("link", { name: "Final quiz", exact: true }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Final quiz" })).toBeVisible()
  const question = (n: string) => page.getByRole("group", { name: new RegExp(n) })
  await question("lists files").getByLabel("ls").check()
  await expect(page.getByRole("button", { name: "Submit answers" })).toBeDisabled()
  await checkAll(page, "quiz")
  let release = () => {}
  await page.route("**/api/learn/launches/*/state", async (route) => {
    await new Promise<void>((r) => { release = r })
    await route.continue()
  }, { times: 1 })
  await page.getByRole("button", { name: "Save for later" }).click()
  await expect(page.getByRole("navigation", { name: "Outline" }).getByRole("link")).toHaveCount(0)
  release()
  await expect(page.getByRole("status").filter({ hasText: "Saved." })).toBeVisible()
  // The next edit is not saved yet: the confirmation goes, and the page says so beside Save.
  await question("working directory").getByLabel("rm").check()
  await expect(page.getByRole("status").filter({ hasText: "Saved." })).toHaveCount(0)
  await expect(page.getByText("Unsaved changes")).toBeVisible()
  // Unsaved, it survives a reload in this tab, and says it is back.
  await page.reload()
  await expect(question("working directory").getByLabel("rm")).toBeChecked()
  await expect(page.getByText("Your answers that were not saved are back.")).toBeVisible()
  await page.route("**/api/learn/launches/*/state", (route) => route.fulfill({ status: 503, json: { error: "This could not be saved. Try again." } }), { times: 1 })
  await page.getByRole("button", { name: "Save for later" }).click()
  await expect(page.getByRole("alert")).toContainText("could not be saved")
  await expect(question("working directory").getByLabel("rm")).toBeChecked()
  // Leaving never drops them: they are back when the quiz opens again, the saved and the unsaved one.
  await up(page)
  await expect(page).toHaveURL(/\/courses\/basics$/)
  await activities.getByRole("link", { name: "Final quiz", exact: true }).click()
  await expect(question("lists files").getByLabel("ls")).toBeChecked()
  await expect(question("working directory").getByLabel("rm")).toBeChecked()
  await expect(page.getByText("Your answers that were not saved are back.")).toBeVisible()
  await shots(page, "play-quiz-unsaved")

  // One of three right fails: completed, but its rule not met. Try again opens it afresh, and two of three, the
  // mastery boundary, passes, even when the first reply to it is lost and it is submitted again.
  await question("working directory").getByLabel("rm").check()
  await question("shows a file").getByLabel("mv").check()
  await page.getByRole("button", { name: "Submit answers" }).click()
  await expect(page.getByRole("status").filter({ hasText: "You scored 33%" })).toContainText("not passed; the quiz passes at 67%")
  await expect(page.getByRole("radio").first()).toBeDisabled()
  await expect(page.getByRole("list", { name: "At a glance" }).getByText("Failed")).toBeVisible()
  await expect(page.getByRole("list", { name: "At a glance" }).getByText("Finished")).toHaveCount(0)
  await checkAll(page, "failed quiz")
  await shots(page, "play-quiz-failed")
  await page.getByRole("button", { name: "Edit and submit again" }).click()
  await expect(question("lists files").getByRole("radio").first()).toBeFocused() // where the work goes on
  // A fresh attempt is in progress, with the last submission apart: not a failure still showing.
  await expect(page.getByRole("status").filter({ hasText: "Your last score was 33%" })).toBeVisible()
  await expect(page.getByRole("list", { name: "At a glance" }).getByText("Failed")).toHaveCount(0)
  await question("working directory").getByLabel("pwd").check()
  // The server takes the Submit and the reply is lost: the page never claims it failed, and checks before answering again.
  await page.route("**/api/learn/launches/*/responses", async (route) => { await route.fetch(); await route.abort() }, { times: 1 })
  await page.getByRole("button", { name: "Submit answers" }).click()
  await expect(page.getByRole("alert")).toContainText("may already be recorded")
  await expect(page.getByRole("button", { name: "Submit answers" })).toBeDisabled()
  await expect(page.getByRole("radio").first()).toBeDisabled()
  await checkAll(page, "quiz with its Submit in doubt")
  await page.getByRole("button", { name: "Check result" }).click()
  await expect(page.getByRole("status").filter({ hasText: /(scored|last score was) 67%/ })).toContainText("passed")
  await expect(page.getByRole("list", { name: "At a glance" }).getByText("Passed")).toBeVisible()
  await expect(page.getByRole("list", { name: "At a glance" }).getByText("Finished")).toBeVisible()
  // Checked and passed, the Course is passed too: the one step on is its result, as after a Submit that answered.
  await expect(page.getByRole("button", { name: "View your Course result" })).toBeVisible()
  await up(page)

  // Review, by its address: the saved result, and nothing recorded: no Submit, nothing to change.
  await page.goto(`/courses/basics/final?mode=Review&v=${id}`)
  await expect(page).toHaveURL(/\/courses\/basics\/final\?mode=Review&v=\d+$/)
  await expect(page.getByText("Review: your saved work, to read.")).toBeVisible()
  await expect(page.getByRole("status").filter({ hasText: "Your last score was 67%" })).toBeVisible()
  await expect(page.getByRole("button", { name: "Submit answers" })).toHaveCount(0)
  await expect(page.getByRole("radio").first()).toBeDisabled()
  await expect(page.getByRole("link", { name: "Open it to work on it" })).toBeVisible()
  await checkAll(page, "quiz in Review")
  await up(page)

  // A learner does the same. Only their answers count in what people get wrong, as the Admin above is staff.
  const learner = await person("quiz-learner@example.com", {})
  const answer = async (unit: string, answers: Record<string, string>) => {
    const { units } = (await (await learner.request.get("/api/learn/courses/basics")).json()) as { units: { key: string; au?: number }[] }
    const send = async (path: string, data: object) => {
      const r = await learner.request.post(path, { data })
      expect(r.ok(), `${path}: ${r.status()} ${await r.text()}`).toBe(true)
      return r
    }
    const launch = `/api/learn/courses/basics/aus/${units.find((u) => u.key === unit)!.au}/launch`
    const { id: l } = (await (await send(launch, { cookiesApart: true })).json()) as { id: number }
    await send(`/api/learn/launches/${l}/start`, {})
    await send(`/api/learn/launches/${l}/responses`, { responses: answers })
    await send(`/api/learn/launches/${l}/close`, {})
  }
  await answer("practice", { run: "x", where: "pwd", safe: "3,1,2" }) // an order names the steps as they stood
  await answer("final", { q1: "a", q2: "a", q3: "b" })
  await learner.context().close()

  // The version's report counts the quiz as a percentage of its recorded submissions, never as Range Attempts, and
  // holds none of its answers; nor does the Timeline.
  await nav(page, "Teach", /^Assignments/, /^Courses/)
  await page.getByRole("link", { name: "Basics", exact: true }).click()
  const basics = page.getByRole("main")
  await basics.getByRole("link", { name: /^People/ }).click()
  const quizReport = basics.getByRole("region", { name: /^Report of version / })
  await expect(quizReport.getByText(/^Final quiz: best 67% in \d+ submissions?$/)).toBeVisible()
  await expect(quizReport).not.toContainText(/final: best .* Attempts?/)
  // What to explain again: the question nobody got, with a way to its unit; the rest only when asked for.
  const wrong = basics.getByRole("region", { name: "What people get wrong", exact: true }).first()
  await expect(wrong.getByRole("row")).toHaveCount(2)
  await expect(wrong.getByRole("row").nth(1)).toContainText("Which command shows a file?")
  await expect(wrong.getByRole("row").nth(1)).toContainText("1 of 1 person")
  await wrong.getByRole("button", { name: "Show all 6 that people tried" }).click()
  await expect(wrong.getByRole("row").filter({ hasText: "Practice" })).toHaveCount(3)
  await checkAll(page, "what people get wrong")
  await shots(page, "teach-misses")
  await wrong.getByRole("link", { name: "Final quiz" }).first().click()
  await expect(page.getByRole("region", { name: "Quiz: Final quiz" })).toBeFocused()
  await expect(page.getByRole("region", { name: "Quiz: Final quiz" })).toBeInViewport()
  await page.goBack()
  await basics.getByRole("link", { name: /^admin/ }).click()
  const quizTimeline = basics.getByRole("region", { name: "Timeline" })
  await quizTimeline.locator("summary").click()
  await expect(quizTimeline.getByText("Launch", { exact: true }).first()).toBeVisible()
  for (const secret of ["Which command", "pwd", "Expected:"]) {
    await expect(quizTimeline).not.toContainText(secret)
  }
  await page.keyboard.press("Escape")
})

test("a lesson with a diagram, flashcards that come back, and a sheet to print", async () => {
  test.setTimeout(180_000)
  const id = await approvedCourse("file-permissions")
  expect((await page.request.post(`/api/courses/${id}/visibility`, { data: { public: true } })).status()).toBe(204)
  await page.goto("/courses/file-permissions/read")
  const picture = page.getByRole("img", { name: "Linux asks two questions and then uses exactly one of the three sets." })
  await expect(picture).toBeVisible()
  await expect(picture).toContainText("Owner set")
  await page.getByText("This diagram as text").click()
  await expect(page.getByText("Do you own the file? to Owner set: yes")).toBeVisible()
  await checkAll(page, "a page with a diagram")
  await shots(page, "play-diagram")

  await page.goto("/courses/file-permissions/cards")
  const cards = page.getByRole("region", { name: "Flashcards" })
  await expect(cards.getByText("5 cards to go")).toBeVisible()
  await expect(cards.getByText("4", { exact: true })).toHaveCount(0)
  await cards.getByRole("button", { name: "Show the answer" }).focus()
  await page.keyboard.press("Enter")
  await expect(cards.getByText("4", { exact: true })).toBeFocused()
  await checkAll(page, "a flashcard turned")
  await shots(page, "play-flashcards")
  await cards.getByRole("button", { name: "Not yet" }).click() // it comes back at the end of the round
  for (let left = 5; left > 1; left--) {
    await expect(cards.getByRole("button", { name: "Show the answer" })).toBeFocused()
    await page.keyboard.press("Enter")
    await page.keyboard.press("Tab")
    await page.keyboard.press("Tab")
    await page.keyboard.press("Enter")
    await expect(cards.getByText(left === 2 ? "1 card to go, one you missed before" : `${left - 1} cards to go`)).toBeVisible()
  }
  await expect(cards.getByText("What is read worth?")).toBeVisible()
  await cards.getByRole("button", { name: "Show the answer" }).click()
  await cards.getByRole("button", { name: "I knew it" }).click()
  await expect(cards.getByText("That is all for now.")).toBeFocused()
  await expect(cards.getByText(/^You missed 1 card\. The next card comes again on /)).toBeVisible()
  await checkAll(page, "flashcards done")
  await page.reload()
  await expect(cards.getByRole("button", { name: "Go through all of them again" })).toBeVisible()

  // On the day a card comes again, Home says so.
  await page.route("**/api/home", async (r) => { const a = await r.fetch(); await r.fulfill({ response: a, json: { ...await a.json(), cards: [{ course: "file-permissions", version: id, style: "course", courseTitle: "File permissions", unit: "cards", title: "Modes to know by heart", count: 1 }] } }) })
  await page.goto("/")
  const again = page.getByRole("region", { name: "Flashcards for today" })
  await expect(again).toContainText("File permissions · 1 card")
  await checkAll(page, "Home with flashcards for today")
  await shots(page, "home-flashcards")
  await again.getByRole("link", { name: "Practice Modes to know by heart" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Modes to know by heart" })).toBeVisible()
  await page.unroute("**/api/home")

  await page.goto("/courses/file-permissions/sheet")
  // On a phone its table of three columns is a card for each row, and nothing of it scrolls sideways.
  const size = page.viewportSize()!
  await expect(page.locator("main .table-scroll")).toHaveCount(2)
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    expect(await page.locator("main .table-scroll").evaluateAll((all) => all.map((t) => t.scrollWidth - t.clientWidth))).toEqual([0, 0])
  }
  await checkAll(page, "a table of a lesson on a phone")
  await page.setViewportSize(size)
  await page.evaluate(() => { window.print = () => { document.documentElement.dataset.printed = "yes" } })
  // Its text can be pasted from: commands as they are typed, and no marks around them.
  const keep = page.getByRole("group", { name: "Keep this sheet" }), said = /^# Permissions on one page\nFile permissions, version \d+\n[^]*Letter {2}Worth {2}On a file\n[^]*\nr {7}4 {6}Read its contents\n[^]*\$ chmod 644 notes\.txt\n$/
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"])
  await keep.getByRole("button", { name: "Copy as text" }).click()
  await expect(keep.getByText("Copied")).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(said)
  const saving = page.waitForEvent("download")
  await keep.getByRole("button", { name: "Download" }).click()
  const file = await saving
  expect(file.suggestedFilename()).toBe("permissions-on-one-page.txt")
  expect(readFileSync(await file.path(), "utf8")).toMatch(said)
  await keep.getByRole("button", { name: "Print" }).click()
  await expect(page.locator("html[data-printed=yes]")).toHaveCount(1)
  await checkAll(page, "a sheet")
  await shots(page, "play-sheet")
  const paper = page.locator("body > article.sheet")
  await expect(paper).toBeHidden()
  await page.emulateMedia({ media: "print" })
  // Chromium colors the page margins from the root scheme when backgrounds are printed.
  await expect(page.locator("html")).toHaveCSS("color-scheme", "light")
  await expect(paper.getByText(/^File permissions, version \d+$/)).toBeVisible()
  await expect(paper.getByRole("cell", { name: "Read its contents" })).toBeVisible()
  await expect(page.getByRole("button", { name: "Print" })).toBeHidden()
  // Its words are black, so nothing behind them may keep the colors of the screen.
  expect(await paper.locator("th, tr, code").evaluateAll((all) => all.map((e) => {
    const c = document.createElement("canvas").getContext("2d", { willReadFrequently: true })!
    c.fillStyle = "#fff"; c.fillRect(0, 0, 1, 1)
    c.fillStyle = getComputedStyle(e).backgroundColor; c.fillRect(0, 0, 1, 1)
    return Math.min(...c.getImageData(0, 0, 1, 1).data)
  }).filter((light) => light < 200))).toEqual([])
  await shots(page, "print-sheet")
  // A reader can scroll a long command on screen. On paper the entire cell must fit.
  const table = paper.locator(".table-scroll").first()
  await table.evaluate((el) => {
    el.style.width = "180mm"
    el.querySelector("td code")!.textContent = "Get-NetFirewallProfile -Name Domain -PolicyStore ActiveStore | Select-Object Name,Enabled"
  })
  expect(await table.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  await page.emulateMedia({ media: null })
})

test("a learner reports a problem with a unit, and an Author reads and closes it", async () => {
  await page.goto("/courses/basics")
  await page.getByRole("link", { name: /Practice/ }).first().click()
  await page.getByRole("button", { name: "Report a problem" }).click()
  const form = page.getByRole("dialog", { name: "Report a problem" })
  await form.getByRole("radio", { name: "It is wrong" }).check()
  await form.getByLabel("What did you see? (optional)").fill("The <b>second</b> answer is right too. javascript:alert(1)")
  await checkAll(page, "a report being written")
  await shots(page, "report-form")
  await form.getByRole("button", { name: "Send" }).click()
  await expect(page.getByText("Thank you. The Authors of this Course will read it.")).toBeVisible()
  await shots(page, "report-sent")

  await page.goto("/forge/projects")
  const row = page.getByRole("listitem").filter({ hasText: "1 report" })
  await expect(row).toHaveCount(1)
  await shots(page, "report-projects")
  await row.getByRole("link").click()
  await page.getByRole("button", { name: "1 report" }).click()
  const list = page.getByRole("dialog", { name: "Learners' reports" })
  await expect(list.getByText("The <b>second</b> answer is right too. javascript:alert(1)", { exact: true })).toBeVisible()
  await expect(list).not.toContainText("@")
  await checkAll(page, "the reports of a Course")
  await shots(page, "report-list")
  // To the unit it is about, in the editor, and back.
  await list.getByRole("button", { name: /^Open the unit/ }).click()
  await expect(page.getByRole("list", { name: "Questions" })).toBeVisible()
  await page.getByRole("button", { name: "1 report" }).click()
  await list.getByRole("button", { name: /^Close it/ }).click()
  await expect(list.getByLabel("Why do you close it?")).toBeFocused()
  await list.getByLabel("Why do you close it?").fill("Fixed in the next release")
  await shots(page, "report-closing")
  await list.getByRole("button", { name: "Close report" }).click()
  await expect(list.getByText("No report is open.")).toBeVisible()
  await list.getByText("Closed", { exact: true }).click()
  await expect(list.getByText("Fixed in the next release")).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(page.getByRole("button", { name: "1 report" })).toHaveCount(0)
})

test("an Author reads which wrong answers people gave and accepts one", async () => {
  test.setTimeout(120_000)
  const { projects } = (await (await page.request.get("/api/forge")).json()) as { projects: { id: number; slug: string }[] }
  await page.goto(`/forge/projects/${projects.find((p) => p.slug === "basics")!.id}?tab=edit&at=units/1`)
  const items = page.getByRole("list", { name: "Questions" }).locator("> li")
  await expect(items).toHaveCount(3)
  await items.nth(1).getByText("Wrong answers that people gave").click()
  await expect(items.nth(1).getByRole("listitem").filter({ hasText: "print" })).toContainText("1 person")
  await items.nth(1).getByRole("button", { name: /^Accept it ?: print$/ }).click()
  await expect(items.nth(1).getByText("Accepted now")).toBeVisible()
  await items.nth(2).getByText("Wrong answers that people gave").click()
  await expect(items.nth(2).getByText("Change the file, then Compare both files, then Copy the file")).toBeVisible()
  // Another right order, by the numbers of the steps.
  await expect(items.nth(2).getByLabel("Also right: order 1")).toHaveValue("1, 3, 2")
  await items.nth(2).getByLabel("Also right: order 1").fill("1, 3, 3")
  await expect(items.nth(2).getByText("Name each step above once, by its number.")).toBeVisible()
  await items.nth(2).getByLabel("Also right: order 1").fill("2, 1, 3")
  await expect(page.getByText("This cannot be changed here")).toHaveCount(0)
  await checkAll(page, "questions with their wrong answers")
  await shots(page, "editor-questions")
  // A step more, and the other order names it once its number is there. Removed, it leaves that order too.
  await items.nth(2).getByRole("button", { name: "Add a step" }).click()
  await items.nth(2).getByLabel("Step 4 of question 3", { exact: true }).fill("Delete the copy")
  await expect(items.nth(2).getByText("Name each step above once, by its number.")).toBeVisible()
  await items.nth(2).getByLabel("Also right: order 1").fill("2, 1, 4, 3")
  await items.nth(2).getByRole("button", { name: "Remove step 1 of question 3" }).click()
  await expect(items.nth(2).getByLabel("Also right: order 1")).toHaveValue("1, 3, 2")
  // Flashcards and a sheet have their forms too.
  await page.getByRole("button", { name: "Add a unit" }).click()
  const add = page.getByRole("dialog", { name: "Add a unit" })
  await add.getByLabel("What it is").selectOption({ label: "Flashcards: practice that comes again on later days" })
  await add.getByLabel("Title").fill("Words")
  await add.getByRole("button", { name: "Add it" }).click()
  await page.getByLabel("Front").fill("Print the working directory")
  await page.getByLabel("Back").fill("pwd")
  await page.getByRole("button", { name: "Add a card" }).click()
  await expect(page.getByLabel("Front").nth(1)).toBeFocused()
  await page.getByRole("button", { name: "Remove card 2" }).click()
  await checkAll(page, "flashcards in the editor")
  await shots(page, "editor-flashcards")
  await page.getByRole("navigation", { name: "Units" }).getByRole("button", { name: /^Watch the listing/ }).click()
  await page.getByRole("heading", { name: "Page settings" }).click()
  await page.getByLabel("A cheat sheet").check()
  await page.getByRole("navigation", { name: "Units" }).getByRole("button", { name: /^Practice/ }).click()
  // The last question becomes a typed answer: what the other kind took is gone from the file.
  await items.nth(2).getByLabel("How it is answered").selectOption({ label: "The learner types a short answer" })
  await items.nth(2).getByLabel("Right answer 1", { exact: true }).fill("copy")
  await page.getByRole("button", { name: "Save", exact: true }).click()
  await expect(page.getByRole("region", { name: "Unsaved work" })).toContainText("Saved as revision 2")
  const id = page.url().match(/projects\/(\d+)/)![1]
  const { problems } = (await (await page.request.get(`/api/forge/projects/${id}`)).json()) as { problems: unknown[] }
  expect(problems).toEqual([])
})

test("the one standing on Home, Assignments, the Course list and a Course page (UI gate shots)", async () => {
  test.setTimeout(120_000)
  for (const [path, name] of [["/", "home"], ["/teach/assignments", "assignments"], ["/courses", "courses"], ["/courses/basics", "course-activities"]] as const) {
    await page.goto(path)
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible()
    await shots(page, name)
  }
  // One Assignment open: each person's units bar is the one standing of their own sitting or version.
  await page.goto("/teach/assignments")
  await page.getByRole("region", { name: "Assignments" }).getByRole("link", { name: "Linux first steps", exact: true }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Linux first steps" })).toBeVisible()
  await expect(page.getByRole("region", { name: "People on Linux first steps" })).toBeVisible()
  await shots(page, "assignment-detail")
})

test("an Admin invites a person, whose link opens signed out", async () => {
  await page.goto("/admin/people")
  await page.getByRole("button", { name: "Invite people" }).click()
  await page.getByLabel("Emails").fill("trainee@example.com")
  await page.getByRole("button", { name: "Check the list" }).click()
  await page.getByRole("button", { name: "Invite 1 person" }).click()
  await expect(page.getByLabel(/^Invite link for/)).toBeVisible()
  await checkAll(page, "invite form")

  // The invite link, opened by someone with no session.
  const url = await page.getByLabel(/^Invite link for/).inputValue()
  const stranger = await (await page.context().browser()!.newContext()).newPage()
  await stranger.goto(url)
  await expect(stranger.getByRole("heading", { level: 1, name: "Welcome to Guildhall" })).toBeVisible()
  await checkAll(stranger, "invite page")
  await stranger.context().close()
})

test("an Admin deletes an invited person, after asking", async () => {
  const people = await openPerson(page, "trainee@example.com")
  await people.getByRole("button", { name: "Delete trainee@example.com" }).click()
  const ask = page.getByRole("dialog").last()
  await expect(ask).toHaveAccessibleName("Delete trainee@example.com for good?")
  await expect(ask.getByRole("button", { name: "Delete" })).toBeEnabled()
  await checkAll(page, "person delete confirmation")
  // Reopened, a failed read leaves no Delete on the answer it had before, until a retry reads again.
  await ask.getByRole("button", { name: "Cancel" }).click()
  await page.route("**/api/people/*/impact", (route) => route.fulfill({ status: 503, contentType: "application/json", body: '{"error":"unavailable"}' }))
  await people.getByRole("button", { name: "Delete trainee@example.com" }).click()
  // Until it is read, the window says nothing it cannot stand behind: no removal wording, only what failed.
  await expect(ask.getByRole("alert")).toContainText("trainee@example.com's records could not be loaded")
  await expect(ask).not.toContainText("for good")
  await expect(ask.getByRole("button", { name: "Delete" })).toBeDisabled()
  await page.unroute("**/api/people/*/impact")
  await ask.getByRole("button", { name: /^Retry/ }).click()
  await expect(ask.getByRole("alert")).toHaveCount(0)
  await expect(ask.getByRole("button", { name: "Delete" })).toBeEnabled()
  await ask.getByRole("button", { name: "Delete" }).click()
  await expect(ask).toBeHidden()
  await expect(page.getByRole("region", { name: "People" }).getByText("trainee@example.com", { exact: true })).toBeHidden({ timeout: 15_000 })
})
