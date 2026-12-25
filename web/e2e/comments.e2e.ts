import { mkdirSync, writeFileSync } from "node:fs"
import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { inReview, onAdminPage, page, person, post, shots, stands } from "./staff"

// Comments in a review: written on a line and on a unit, sent with the return, answered in the editor, and read in the
// next review. Ann writes the Course, the Admin reviews it.

let ann: Page
let at = ""
const folder = () => `${process.env.GUILDHALL_CONTENT_DIR}/courses/notes`
const lesson = "courses/notes/read.md"
const write = (text: string) => writeFileSync(`${folder()}/read.md`, text)

onAdminPage(async () => {
  const s = (await (await page.request.get("/api/settings")).json()) as object
  await post("/api/settings", { ...s, secondPerson: true })
  ann = await person("ann@example.com", { isAuthor: true })
  mkdirSync(folder(), { recursive: true })
  writeFileSync(`${folder()}/course.yml`, `title: Notes
description: How to keep them.
units:
  - {kind: page, key: read, title: Keep notes, page: read.md}
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - {key: q, kind: fill_in, prompt: What do you write down, answers: [time], feedback: The time comes first}
`)
  write("Write down what you did.\n\nUse a paper notebok.\n\nKeep it short.\n")
  const { id } = await inReview(ann.request, "courses/notes")
  at = `/forge/projects/${((await (await page.request.get(`/api/forge/releases/${id}`)).json()) as { projectId: number }).projectId}`
})

test("a reviewer comments on a line and a unit, and the comments outlast a new release", async () => {
  test.setTimeout(180_000)
  await page.goto(at)
  const changes = page.getByRole("region", { name: `Changes to ${lesson}` })
  // By keyboard alone: Tab stops once in a file, the arrows go from line to line.
  await changes.getByRole("button", { name: "Comment on line 1", exact: true }).focus()
  await page.keyboard.press("ArrowDown")
  await page.keyboard.press("ArrowDown")
  await expect(changes.getByRole("button", { name: "Comment on line 3" })).toBeFocused()
  await page.keyboard.press("Enter")
  const form = page.getByRole("dialog", { name: "Comment" })
  await expect(form.getByText("Use a paper notebok.")).toBeVisible()
  await expect(form.getByLabel("Your comment")).toBeFocused()
  await page.keyboard.type("A word is misspelled here.")
  await checkAll(page, "a comment on a line")
  await shots(page, "comment-line")
  await page.keyboard.press("Tab")
  await page.keyboard.press("Tab")
  await page.keyboard.press("Enter")
  await expect(changes.getByRole("button", { name: "Change your comment on line 3" })).toBeFocused()
  await changes.getByRole("button", { name: "Comment on line 5" }).click()
  await form.getByLabel("Your comment").fill("How short?")
  await form.getByRole("button", { name: "Keep it" }).click()
  await page.getByRole("button", { name: "Comment on a unit" }).click()
  const unit = page.getByRole("dialog", { name: "Add a comment" })
  await unit.getByLabel("What it is about").selectOption({ label: "Practice" })
  await unit.getByLabel("Your comment").fill("One question is not enough.")
  await unit.getByRole("button", { name: "Keep it" }).click()
  const mine = page.getByRole("list", { name: "Your comments" })
  await expect(mine.getByRole("listitem")).toHaveCount(3)
  await expect(page.getByText("3 comments of yours are not sent")).toBeVisible()
  await checkAll(page, "a review with comments")
  await shots(page, "comment-pending")

  // Ann sends a newer release meanwhile: a line more on top, and "Keep it short." is another sentence now.
  write("# Notes\n\nWrite down what you did.\n\nUse a paper notebok.\n\nThree lines are enough.\n")
  await inReview(ann.request, "courses/notes")
  await expect(page.getByText("This is another release than the one you were reading")).toBeVisible()
  await page.reload()
  await expect(mine.getByRole("listitem").filter({ hasText: "written on revision 1" })).toHaveCount(3)
  await page.getByRole("button", { name: "Send it back" }).click()
  const back = page.getByRole("dialog", { name: "Send it back?" })
  await expect(back.getByText("Your 3 comments go with it.")).toBeVisible()
  await back.getByRole("button", { name: "Send it back" }).click()
  await expect(back).toBeHidden()
  await expect(page.getByRole("button", { name: "3 open comments" })).toBeVisible()
  const { comments } = (await (await page.request.get(`/api${at}`)).json()) as { comments: { unit: string; line: number; about: string }[] }
  expect(comments.map((c) => [c.unit, c.line, c.about])).toEqual([["", 5, "Use a paper notebok."], ["", 0, "Keep it short."], ["practice", 0, ""]])
})

test("the Author goes to each comment, answers it, and marks it done", async () => {
  test.setTimeout(180_000)
  await ann.goto(at + "?tab=edit")
  await ann.getByRole("button", { name: "3 open comments" }).click()
  const all = ann.getByRole("dialog", { name: "Review comments" })
  await expect(all.getByRole("list", { name: "Open comments" }).locator("> li")).toHaveCount(3)
  await checkAll(ann, "the comments of a project")
  await shots(ann, "comment-list")
  await all.getByRole("button", { name: /^Go to it ?: courses.notes.read\.md, line 5$/ }).click()
  await expect(all).toBeHidden()
  const text = ann.getByRole("textbox", { name: lesson })
  await expect(text).toBeFocused()
  expect(await text.evaluate((e: HTMLTextAreaElement) => e.value.slice(e.selectionStart, e.selectionEnd))).toBe("Use a paper notebok.")
  const here = ann.getByRole("region", { name: "Review comments" })
  const line = here.getByRole("listitem").filter({ hasText: "A word is misspelled here." })
  await expect(line.getByText("This line changed since.")).toHaveCount(0)
  await expect(here.getByRole("listitem").filter({ hasText: "How short?" })).toContainText("This line changed since.")
  await ann.keyboard.type("Use a paper notebook.")
  await expect(line).toContainText("This line changed since. Above is the text it was about.")
  await expect(line).toContainText("Use a paper notebok.")
  await checkAll(ann, "a file with comments")
  await shots(ann, "comment-file")

  // Someone else answers while Ann writes: hers is refused, theirs shows, and then hers may follow.
  const list = (await (await page.request.get(`/api${at}`)).json()) as { comments: { id: number; changes: number }[] }
  await line.getByRole("button", { name: /^Answer/ }).click()
  await line.getByLabel("Your answer").fill("Fixed.")
  await post(`/api${at}/comments/${list.comments[0].id}`, { changes: list.comments[0].changes, answer: "Never mind this one.", done: false })
  await line.getByRole("button", { name: "Answer and mark as done" }).click()
  await expect(line.getByRole("alert")).toContainText("someone else answered this comment", { ignoreCase: true })
  await expect(line.getByRole("paragraph").filter({ hasText: "Never mind this one." })).toBeVisible()
  await expect(line.getByLabel("Your answer")).toHaveValue("Fixed.")
  await line.getByRole("button", { name: "Answer and mark as done" }).click()
  await expect(line.getByText("Done", { exact: true })).toBeVisible()
  await expect(line.getByRole("paragraph").filter({ hasText: "Fixed." })).toBeVisible()

  // At its unit, which the outline marks.
  await ann.getByRole("navigation", { name: "Units" }).getByRole("button", { name: /^Practice.*1 open comment/ }).click()
  await expect(here.getByText("One question is not enough.")).toBeVisible()
  await here.getByRole("button", { name: /^Answer/ }).click()
  await here.getByLabel("Your answer").fill("It is on purpose: the next Course asks more.")
  await shots(ann, "comment-unit")
  await here.getByRole("button", { name: "Answer only" }).click()
  await expect(here.getByText("Answered", { exact: true })).toBeVisible()
  await checkAll(ann, "a unit with a comment")
  await ann.getByRole("button", { name: "Save", exact: true }).click()
  await expect(ann.getByRole("region", { name: "Unsaved work" })).toContainText("Saved as revision 3")
  const r = await ann.request.post(`/api${at}/release`, { data: { base: 3 } })
  const { id } = (await r.json()) as { id: number }
  expect((await ann.request.post(`/api/forge/releases/${id}/review/submit`, { data: { note: "" } })).ok()).toBe(true)
})

test("the next review, on a phone, shows what is open and answered, and approves all the same", async () => {
  test.setTimeout(180_000)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(at)
  const open = page.getByRole("list", { name: "Open comments" })
  await expect(open.locator("> li")).toHaveCount(2)
  await expect(open).toContainText("It is on purpose: the next Course asks more.")
  await page.getByText("Done (1)").click()
  await expect(page.getByRole("list", { name: "Comments that are done" })).toContainText("Fixed.")
  // A comment by touch, taken back again: nothing of it holds the approval up.
  const three = page.getByRole("region", { name: `Changes to ${lesson}` }).getByRole("button", { name: "Comment on line 5" })
  await three.click()
  const form = page.getByRole("dialog", { name: "Comment" })
  await form.getByLabel("Your comment").fill("Better.")
  await form.getByRole("button", { name: "Keep it" }).click()
  await checkAll(page, "the next review")
  await shots(page, "comment-next")
  await page.getByRole("button", { name: /^Remove the comment on/ }).click()
  await expect(page.getByRole("list", { name: "Your comments" })).toHaveCount(0)
  await page.getByRole("button", { name: /^Mark as done ?: the comment on Practice$/ }).click()
  await expect(open.locator("> li")).toHaveCount(1)
  await page.getByRole("button", { name: "Approve and publish" }).click()
  await expect(stands().getByText("Published", { exact: true })).toBeVisible()
  await expect(page.getByRole("button", { name: "1 open comment" })).toBeVisible()
  await page.setViewportSize({ width: 1440, height: 900 })
})
