import type { Source } from "../src/api/types"
import { readFileSync } from "node:fs"
import { expect, type Locator, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { onAdminPage, page, post, publish, shots, upload, openPerson, part, stands } from "./staff"

// The Forge's editor. An Author makes a Course with a page, a quiz and a Range Unit from nothing, without opening a
// file: once by touch on a phone, once with the keyboard alone. Then what two people, a reload, a lost connection, a
// linked project and a file no form can show do to it, and a Range design.

const password = "author horse battery"
let dana: Page // an Author who is no staff
let learner = 0

async function person(email: string, role?: string) {
  const { people: [{ url }] } = (await (await post("/api/invites", { list: email })).json()) as { people: { url: string }[] }
  const p = await (await page.context().browser()!.newContext({ baseURL: new URL(url).origin })).newPage()
  p.setDefaultTimeout(20_000)
  expect((await p.request.post("/api/invite/accept", { data: { token: url.split("#")[1], password } })).ok()).toBe(true)
  if (role) {
    await openPerson(page, email)
    await page.getByLabel("Role of " + email).selectOption(role)
    await expect(page.getByLabel("Role of " + email)).toHaveValue(role)
  }
  return p
}

onAdminPage(async () => {
  await publish(page.request, "blueprints/kali-desktop", "E")
  const s = await (await page.request.get("/api/settings")).json()
  await post("/api/settings", { ...s, secondPerson: true })
  dana = await person("dana@example.com", "Author")
})
test.afterAll(async () => { await dana?.context().close() })

type Hands = { press: (l: Locator) => Promise<void>; fill: (l: Locator, text: string) => Promise<void>; /** a page, key by key */ write: (l: Locator, text: string) => Promise<void>; pick: (l: Locator, label: string) => Promise<void>; right: (question: Locator, n: number) => Promise<void> }

const touch: Hands = {
  press: (l) => l.click(), fill: (l, text) => l.fill(text), write: async (l, text) => { await l.click(); await l.press("ControlOrMeta+a"); await l.pressSequentially(text) }, pick: async (l, label) => { await l.selectOption({ label }) },
  right: (q, n) => q.getByRole("radio", { name: `Answer ${n} is right` }).check(),
}

/** Tab until the control has focus, as someone without a mouse gets there. */
async function reach(p: Page, l: Locator) {
  await expect(l).toBeEnabled()
  const there = () => l.evaluate((e) => e === document.activeElement)
  for (let i = 0; i < 200 && !(await there()); i++) await p.keyboard.press("Tab")
  expect(await there(), "Tab reaches " + l).toBe(true)
}
const keyboard = (p: Page): Hands => ({
  press: async (l) => { await reach(p, l); await p.keyboard.press("Enter") },
  fill: async (l, text) => { await reach(p, l); await p.keyboard.press("ControlOrMeta+a"); await p.keyboard.type(text) },
  write: async (l, text) => { await reach(p, l); await p.keyboard.press("ControlOrMeta+a"); await p.keyboard.type(text) },
  pick: async (l, label) => { await reach(p, l); await p.keyboard.type(label); await expect(l.locator("option:checked")).toHaveText(label) },
  right: async (q, n) => { // while none is marked, Tab stops at any one of them
    const radios = q.getByRole("radio"), on = () => radios.evaluateAll((all) => all.indexOf(document.activeElement as HTMLElement))
    for (let i = 0; i < 200 && (await on()) < 0; i++) await p.keyboard.press("Tab")
    expect(await on(), "Tab reaches the answers").toBeGreaterThanOrEqual(0)
    await p.keyboard.press("Space")
    for (let i = await on(); i !== n - 1; i = await on()) await p.keyboard.press(i < n - 1 ? "ArrowDown" : "ArrowUp")
    await expect(radios.nth(n - 1)).toBeChecked()
  },
})

/** What a text field for a file holds, line by line. Of a long file it draws only what is near the view. */
const written = async (field: Locator) => (await field.locator(".cm-line").allTextContents()).join("\n")
const holds = (field: Locator, text: string | RegExp) => (typeof text === "string" ? expect.poll(() => written(field)).toBe(text) : expect.poll(() => written(field)).toMatch(text))
/** Puts a page in as its Markdown. */
const asText = async (p: Page, text: string) => { await button(p, "Markdown").click(); await p.getByRole("textbox", { name: "Page" }).fill(text) }
const outline = (p: Page, what = "Units") => p.getByRole("navigation", { name: what })
const button = (p: Page, name: string | RegExp) => p.getByRole("button", { name, exact: typeof name === "string" })
const saved = (p: Page, n: number) => expect(p.getByRole("region", { name: "Unsaved work" })).toContainText(`saved as revision ${n}`, { ignoreCase: true })

async function addUnit(p: Page, h: Hands, kind: string, title: string) {
  await h.press(button(p, "Add a unit"))
  const win = p.getByRole("dialog", { name: "Add a unit" })
  await h.pick(win.getByLabel("What it is"), kind)
  await h.fill(win.getByLabel("Title"), title)
  await h.press(win.getByRole("button", { name: "Add it" }))
  await expect(outline(p).getByRole("button", { name: title })).toHaveAttribute("aria-current", "true")
  // It opens at its top, also on a phone, where it is below the outline.
  await expect(p.getByRole("main").locator("h2:focus")).toBeInViewport({ ratio: 1 })
}

/** The whole way of an Author: a new Course, its three units, one mistake that Check leads to, a test run, the review. */
async function makeCourse(p: Page, h: Hands, title: string, look?: (where: string, name: string) => Promise<void>) {
  await p.goto("/forge/projects")
  await h.press(button(p, "New project"))
  await h.fill(p.getByLabel("Title"), title)
  await h.press(button(p, "Create project"))
  await h.write(p.getByRole("textbox", { name: "Page" }), "# Start here\nA file has an owner. Read it with **ls -l**.")
  await expect(p.getByRole("region", { name: "Page" }).locator("strong")).toHaveText("ls -l")

  await addUnit(p, h, "Quiz: questions with a score to pass", "Check yourself")
  const q = p.getByRole("list", { name: "Questions" }).getByRole("listitem").first()
  await h.fill(q.getByLabel("Question", { exact: true }), "Which command shows who owns a file?")
  await h.fill(q.getByLabel("Answer 1", { exact: true }), "cd")
  await h.right(q, 2) // its text is forgotten
  await expect(p.getByRole("heading", { level: 1, name: title, exact: true })).toBeVisible() // not its short name
  await look?.("a quiz being written", "editor-quiz")

  await addUnit(p, h, "Range Unit: work on a Range that Guildhall grades", "Read the flag")
  await h.pick(p.getByLabel("Range design"), "Kali desktop")
  await h.write(p.getByRole("textbox", { name: "Instructions" }), "Open a terminal and read the flag.")
  await h.press(button(p, "Add a Check"))
  await h.fill(p.getByLabel("What the learner has to do"), "The word in the flag")
  await h.fill(p.getByLabel("Right answer"), "guildhall")
  await look?.("a Range Unit being written", "editor-range-unit")

  await h.press(outline(p).getByRole("button", { name: "Course settings" }))
  await h.fill(p.getByLabel("Description"), "Who may read a file, and how to see it.")
  await look?.("Course settings", "editor-settings")
  await h.press(button(p, "Save"))
  await saved(p, 2)

  // The page says what is missing, and leads to the very field.
  const problem = p.getByRole("list", { name: "Problems" }).getByRole("listitem")
  await expect(problem).toHaveCount(1)
  await look?.("Check with a field to go to", "editor-check")
  await h.press(stands(p).getByRole("button", { name: "Fix 1 problem" }))
  const missing = q.getByLabel("Answer 2", { exact: true })
  await expect(missing).toBeFocused()
  await h.fill(missing, "ls -l")
  await h.press(button(p, "Save"))
  await saved(p, 3)
  const runs = p.getByRole("list", { name: "Test runs" })
  await h.press(stands(p).getByRole("button", { name: "Start a test run" }))
  await expect(runs.getByText("Failed, as it must")).toBeVisible({ timeout: 60_000 })
  await h.fill(runs.getByLabel(/^Answer to/), "guildhall")
  await h.press(runs.getByRole("button", { name: /^Grade/ }))
  await expect(stands(p)).toContainText("approves it.", { timeout: 30_000 })
  await expect(runs.getByText("Passed", { exact: true })).toHaveCount(2)
  await h.press(runs.getByRole("button", { name: /^Destroy it now/ }))
  await h.press(stands(p).getByRole("button", { name: "Send to review" }))
  await h.press(p.getByRole("dialog").getByRole("button", { name: "Send to review" }))
  await expect(stands(p)).toContainText("You made it, so you cannot.")
  return Number(new URL(p.url()).pathname.split("/").pop())
}

test("an Author makes a Course on a phone, someone else approves it, and a learner passes it", async () => {
  test.setTimeout(400_000)
  await dana.setViewportSize({ width: 390, height: 844 })
  const id = await makeCourse(dana, touch, "File owners", async (where, name) => { await checkAll(dana, where); await shots(dana, name) })
  await page.goto(`/forge/projects/${id}`)
  await page.getByRole("button", { name: "Approve and publish" }).click()
  await expect(stands().getByText("Published", { exact: true })).toBeVisible()

  const kim = await person("kim@example.com")
  learner = ((await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]).find((p) => p.email === "kim@example.com")!.id
  await post("/api/assignments", { kind: "course", slug: "file-owners", personIds: [learner] })
  await kim.goto("/courses/file-owners/start")
  await kim.getByRole("button", { name: "Mark as read and go on" }).click()
  await kim.getByRole("radio", { name: "ls -l" }).check()
  await kim.getByRole("button", { name: "Submit answers" }).click()
  await expect(kim.getByText("Passed", { exact: true }).first()).toBeVisible()
  await kim.goto("/courses/file-owners/read-the-flag")
  await kim.getByRole("button", { name: "Launch Range" }).click()
  await kim.getByLabel("The word in the flag").fill("guildhall", { timeout: 30_000 })
  await kim.getByRole("button", { name: "Submit" }).click()
  await expect(kim.getByText(/^Last Attempt: 10 of 10 points, passed/)).toBeVisible({ timeout: 30_000 })
  await kim.goto("/courses/file-owners")
  await expect(kim.getByText(/^3 of 3 required done/)).toBeVisible()
  await kim.context().close()
})

test("the same with the keyboard alone", async () => {
  test.setTimeout(400_000)
  await dana.setViewportSize({ width: 1440, height: 900 })
  await makeCourse(dana, keyboard(dana), "File groups")
})

/** A Course made through the API: a page, and the file it is. */
async function course(slug: string) {
  const { projectId: id } = (await (await post("/api/forge/projects", { kind: "course", slug, title: slug })).json()) as { projectId: number }
  return { id, start: `courses/${slug}/start.md`, yml: `courses/${slug}/course.yml`, at: `/forge/projects/${id}?tab=edit` }
}
const put = (id: number, base: number, file: string, text: string) => post(`/api/forge/projects/${id}/save`, { base, note: "", files: { [file]: Buffer.from(text).toString("base64") }, deleted: [] })
const read = async (id: number, revision: number, file: string) => (await (await page.request.get(`/api/forge/projects/${id}/files/${revision}/${file}`)).body()).toString()

test("two people work on one project, and nobody's work is lost", async () => {
  test.setTimeout(240_000)
  const c = await course("two-people")
  const text = dana.getByRole("textbox", { name: "Page" })
  await dana.goto(c.at)
  await asText(dana, "Dana was here.\n")
  // The Admin changes another file. It shows here by itself, and what Dana types stays; both are in the next revision.
  const yml = await read(c.id, 1, c.yml)
  await put(c.id, 1, c.yml, yml.replace("Start here", "Begin here"))
  await expect(dana.getByText(/saved by admin/)).toBeVisible({ timeout: 10_000 })
  await expect(outline(dana).getByRole("button", { name: "Begin here" })).toBeVisible()
  await expect(text).toHaveText("Dana was here.")
  await expect(text).toBeFocused()
  await button(dana, "Save").click()
  await expect(dana.getByText("Saved as revision 3, on top of admin's revision 2.")).toBeVisible()
  expect(await read(c.id, 3, c.yml)).toContain("Begin here")
  // The same file: both versions show, and Dana decides. Hers over it says so in the history.
  await asText(dana, "Dana was here twice.\n")
  await put(c.id, 3, c.start, "The Admin was here.\n")
  await expect(dana.getByText("Someone saved another version of start.md while you work on it.", { exact: false })).toBeVisible({ timeout: 10_000 })
  await expect(text).toHaveText("Dana was here twice.")
  await button(dana, "Save").click()
  const both = dana.getByRole("dialog", { name: "admin changed start.md too" })
  await expect(both.getByRole("region", { name: "Changes to " + c.start })).toContainText("- The Admin was here.")
  await expect(both).toContainText("+ Dana was here twice.")
  await checkAll(dana, "the window of two versions")
  await shots(dana, "editor-clash")
  await both.getByRole("button", { name: "Save mine over admin's revision 4" }).click()
  await saved(dana, 5)
  expect(await read(c.id, 4, c.start)).toBe("The Admin was here.\n")
  await outline(dana).getByRole("button", { name: "Revisions" }).click()
  await expect(dana.getByRole("list", { name: "Revisions" })).toContainText("start.md over revision 4 by admin")
  await checkAll(dana, "Revisions")
  await shots(dana, "editor-revisions")
  // Or theirs.
  await outline(dana).getByRole("button", { name: "Begin here" }).click()
  await asText(dana, "No, this.\n")
  await put(c.id, 5, c.start, "The Admin again.\n")
  await button(dana, "Save").click()
  await both.getByRole("button", { name: "Take admin's" }).click()
  await expect(text).toHaveText("The Admin again.")
})

test("unsaved work outlives a reload, every way off the page and a lost connection", async () => {
  test.setTimeout(240_000)
  const c = await course("kept-work")
  const text = dana.getByRole("textbox", { name: "Page" })
  await dana.goto(c.at)
  await asText(dana, "Not saved yet.\n")
  await expect(dana.getByText("Unsaved work is kept in this browser tab until you save it, close the tab or sign out.")).toBeVisible()
  let asked = 0
  const accept = (d: { type(): string; accept(): Promise<void> }) => { if (d.type() === "beforeunload") asked++; void d.accept() }
  dana.on("dialog", accept)
  await dana.reload()
  expect(asked, "the browser asks before a reload").toBe(1)
  await expect(text).toHaveText("Not saved yet.")
  // Every way off the page keeps it: the menu, the site switcher, a link, and Back. The lists say where it is.
  const main = dana.getByRole("navigation", { name: "Main" }), sites = dana.getByRole("navigation", { name: "Sites" })
  const back = async () => { await dana.goBack(); await expect(text).toHaveText("Not saved yet.") }
  await main.getByRole("link", { name: /^Releases/ }).click()
  await expect(dana.getByRole("heading", { level: 1, name: "Releases" })).toBeVisible()
  await back()
  await sites.getByRole("link", { name: /^Learn/ }).click()
  await expect(dana).toHaveURL(/\/$/)
  await back()
  await main.getByRole("link", { name: /^Projects/ }).click()
  const row = dana.getByRole("main").locator("ul.rows > li").filter({ hasText: "kept-work" })
  await expect(row).toContainText("Unsaved changes")
  await checkAll(dana, "the list with unsaved work")
  await dana.goto("/forge")
  await expect(dana.getByRole("list", { name: "You worked on" }).getByRole("listitem").first()).toContainText("Unsaved changes")
  await dana.getByRole("link", { name: /kept-work/ }).click()
  await expect(text).toHaveText("Not saved yet.")
  dana.off("dialog", accept)
  // The server saves it, and its answer is lost: the next try finds that it is there.
  await dana.route("**/save", async (r) => { await r.fetch(); await r.abort() }, { times: 1 })
  await button(dana, "Save").click()
  await expect(dana.getByRole("alert")).toContainText("Guildhall cannot be reached. Your work is still in this tab")
  await checkAll(dana, "a save that did not arrive")
  await button(dana, "Save").click()
  await expect(dana.getByText("Everything is saved.")).toBeVisible()
  expect(await read(c.id, 2, c.start)).toBe("Not saved yet.\n")
  // Drop it all.
  await asText(dana, "Never mind.\n")
  await button(dana, "Discard").click()
  await dana.getByRole("dialog").getByRole("button", { name: "Discard them" }).click()
  await expect(text).toHaveText("Not saved yet.")
})

test("signing out asks for unsaved work and drops it, a login that ran out keeps it, and nobody else gets it", async () => {
  test.setTimeout(240_000)
  const c = await course("left-behind")
  const text = dana.getByRole("textbox", { name: "Page" })
  const kept = () => dana.evaluate(() => Object.keys(sessionStorage).filter((k) => k.startsWith("guildhall-forge:")).length)
  const signIn = async (email: string) => {
    await dana.getByLabel("Email").fill(email)
    await dana.getByLabel("Password", { exact: true }).fill(password)
    await button(dana, "Sign in").click()
  }
  const accept = (d: { accept(): Promise<void> }) => void d.accept() // the browser's question before a reload
  dana.on("dialog", accept)
  await (await person("lee@example.com")).context().close()
  await dana.goto(c.at)
  await asText(dana, "The answer is 42.\n")

  // It ran out: Save says so and leads to the sign-in, and the same person finds it again.
  await dana.context().clearCookies()
  await button(dana, "Save").click()
  await expect(dana.getByRole("region", { name: "Unsaved work" }).getByRole("alert")).toContainText("Nothing was saved. Your work is still in this tab")
  await checkAll(dana, "a save after the login ran out")
  await dana.getByRole("link", { name: "Sign in again" }).click()
  await signIn("dana@example.com")
  await expect(text).toHaveText("The answer is 42.")

  // Signing out asks, and says where it is. Staying keeps it, also when the server does not answer.
  await button(dana, "Log out").click()
  const ask = dana.getByRole("dialog", { name: "Sign out and drop your unsaved changes?" })
  await expect(ask.getByRole("listitem")).toHaveText(["left-behind"])
  await checkAll(dana, "the window before signing out")
  await shots(dana, "editor-sign-out")
  await dana.route("**/api/logout", (r) => r.abort(), { times: 1 })
  await ask.getByRole("button", { name: "Sign out and drop them" }).click()
  await expect(ask.getByRole("alert")).toBeVisible()
  await ask.getByRole("button", { name: "Stay signed in" }).click()
  await expect(text).toHaveText("The answer is 42.")
  expect(await kept()).toBe(1)
  await dana.goto("/profile")
  await button(dana, "Sign out").click()
  await ask.getByRole("button", { name: "Sign out and drop them" }).click()
  await expect(dana).toHaveURL(/\/login$/)
  expect(await kept()).toBe(0)
  await signIn("dana@example.com")
  await expect(dana).toHaveURL(/:\d+\/$/)
  await dana.goto(c.at)
  await expect(text).toHaveText(/Write the first page/)

  // It ran out, and someone else signs in on the tab.
  await asText(dana, "The answer is 42.\n")
  await dana.context().clearCookies()
  await dana.reload()
  await signIn("lee@example.com")
  await expect(dana.getByRole("heading", { name: "You cannot open Forge" })).toBeVisible()
  await expect.poll(kept).toBe(0)
  await dana.goto("/")
  await button(dana, "Log out").click() // nothing to ask about
  await expect(dana).toHaveURL(/\/login$/)
  await signIn("dana@example.com")
  await expect(dana).toHaveURL(/:\d+\/$/)
  dana.off("dialog", accept)
})

const PNG = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64")

test("a page is written as the learner sees it, and only the lines that change are written anew", async () => {
  test.setTimeout(240_000)
  const c = await course("a-page")
  // A page of someone who writes Markdown in ways of their own, with what no block shows.
  const before = "# A page\n\nIt *has*   its own\nlines.\n\n* one\n* two\n\n| a | b |\n|:--|--:|\n| `x` | 1 |\n\n<img src=x onerror=\"document.title='ran'\">\n\n~~~console\n$ id\n~~~\n\nThe end.\n"
  await put(c.id, 1, c.start, before)
  await dana.goto(c.at)
  const text = dana.getByRole("textbox", { name: "Page" }), bar = dana.getByRole("group", { name: "Formatting" }), menu = dana.getByRole("listbox", { name: "Insert" })
  await expect(text.locator("table")).toBeVisible()
  await expect(dana.getByText("No unsaved changes.")).toBeVisible() // it was only opened
  await expect(text).toContainText("onerror")
  // The menu of /, by keyboard: a box, its kind, and back out of it.
  await text.getByText("The end.").click()
  await dana.keyboard.press("End")
  await dana.keyboard.press("Enter")
  await dana.keyboard.type("/ti")
  await expect(menu.getByRole("option")).toHaveText([/^Tip or warning/])
  await shots(dana, "editor-page-menu")
  await dana.keyboard.press("Enter")
  await dana.keyboard.type("Look at run.sh with *care*, or at https://example.com now.")
  await text.getByLabel("Kind of box").selectOption({ label: "Warning" })
  // A word in a cell, a row, and a block that moves up past the box.
  await text.getByRole("cell", { name: "1" }).click()
  await dana.keyboard.press("End")
  await dana.keyboard.type("2")
  await dana.getByRole("group", { name: "Table" }).getByRole("button", { name: "Add a row" }).click()
  await text.getByText("The end.").click()
  await dana.keyboard.press("Alt+ArrowDown")
  // A link asks for its address, and takes one without https://.
  await dana.keyboard.press("End")
  await bar.getByRole("button", { name: "Link" }).click()
  const win = dana.getByRole("dialog", { name: "Link" })
  await win.getByLabel("Text").fill("More")
  await win.getByLabel("Address").fill("example.org/x")
  await checkAll(dana, "the window of a link")
  await win.getByRole("button", { name: "Done" }).click()
  await expect(text.getByRole("link", { name: "More" })).toHaveAttribute("href", "https://example.org/x")
  await checkAll(dana, "a page being written")
  await shots(dana, "editor-page")
  await button(dana, "Save").click()
  await saved(dana, 3)
  expect(await read(c.id, 3, c.start)).toBe(before.replace("| `x` | 1 |", "| `x` | 12 |\n| | |").replace("The end.\n", "> [!WARNING]\n> Look at run.sh with *care*, or at <https://example.com> now.\n\nThe end.[More](https://example.org/x)\n"))
  // What is pasted is read as a page and runs nothing.
  await text.getByText("The end.").click()
  await dana.keyboard.press("End")
  await text.evaluate((e) => {
    const d = new DataTransfer()
    d.setData("text/html", `<p>Pasted <b>text</b><script>document.title = "ran"</script><img src=x onerror="document.title='ran'"><a href="javascript:document.title='ran'">here</a></p><iframe srcdoc="<script>parent.document.title='ran'</script>"></iframe>`)
    e.dispatchEvent(new ClipboardEvent("paste", { clipboardData: d, bubbles: true, cancelable: true }))
  })
  await expect(text).toContainText("Pasted text")
  await expect(text.locator("iframe, script, a[href^='javascript']")).toHaveCount(0)
  await button(dana, "As a learner").click()
  await expect(dana.getByRole("region", { name: "What the learner reads" })).toContainText("Pasted text")
  await button(dana, "Markdown").click()
  await holds(text, /Pasted \*\*text\*\*(?!.*(script|javascript|onerror))/)
  await expect(dana).not.toHaveTitle(/ran/)
  // Undo takes a change of the page back, and the file is as it was saved.
  await button(dana, "Discard").click()
  await dana.getByRole("dialog").getByRole("button", { name: "Discard them" }).click()
  await button(dana, "Write").click()
  await text.getByText("The end.").click()
  await dana.keyboard.type("x")
  await bar.getByRole("button", { name: "Undo" }).click()
  await expect(dana.getByText("No unsaved changes.")).toBeVisible()
})

test("a number that is too long to start a list stays as typed", async () => {
  const c = await course("long-number")
  await put(c.id, 1, c.start, "The end.\n")
  await dana.goto(c.at)
  const text = dana.getByRole("textbox", { name: "Page" }), thrown: string[] = []
  const heard = (e: Error) => thrown.push(e.message)
  dana.on("pageerror", heard)
  await text.getByText("The end.").click()
  await dana.keyboard.press("End")
  for (const line of ["999999999. in a list", "", "1234567890. a phone number"]) {
    await dana.keyboard.press("Enter")
    await dana.keyboard.type(line)
  }
  await expect(text.locator("ol")).toHaveText("in a list")
  await expect(text.getByText("1234567890. a phone number")).toBeVisible()
  await button(dana, "Save").click()
  await saved(dana, 3)
  expect(await read(c.id, 3, c.start)).toBe("The end.\n\n999999999. in a list\n\n1234567890\\. a phone number\n")
  dana.off("pageerror", heard)
  expect(thrown).toEqual([])
})

/** Pulls one thing onto another with the mouse, as a line of a drawing is drawn. */
async function drag(p: Page, from: Locator, to: Locator) {
  const mid = async (l: Locator) => { const b = (await l.boundingBox())!; return [b.x + b.width / 2, b.y + b.height / 2] as const }
  await p.mouse.move(...await mid(from))
  await p.mouse.down()
  await p.mouse.move(...await mid(to), { steps: 8 })
  await p.mouse.up()
}

test("a diagram is drawn by hand, and its text says the same", async () => {
  const c = await course("a-diagram")
  await put(c.id, 1, c.start, "Before.\n\n```diagram\nalt: Two boxes\nA (first) -> B: goes\n```\n\nAfter.\n")
  await dana.goto(c.at)
  const text = dana.getByRole("textbox", { name: "Page" }), box = (name: string) => text.locator(".react-flow__node-box").filter({ hasText: name }).getByRole("button")
  await text.getByRole("button", { name: "Edit diagram" }).click()
  await box("B").click()
  await expect(text.getByLabel("Name", { exact: true })).toHaveValue("B")
  await text.getByRole("button", { name: "Add a box after it" }).click()
  // Only what the text of a diagram can say is taken: no parentheses, no colon.
  await text.getByLabel("Name", { exact: true }).fill("Print: (er)")
  await expect(text.getByLabel("Name", { exact: true })).toHaveValue("Print er")
  await text.getByLabel("Under it").fill("10.0.0.9")
  // What cannot be a diagram yet is said, for as long as it is so and whatever is chosen.
  await text.getByLabel("Name", { exact: true }).fill("B")
  await box("first").click()
  await expect(text.getByRole("alert")).toHaveText("Not in the page yet: two boxes are called B.")
  await box("10.0.0.9").click()
  await text.getByLabel("Name", { exact: true }).fill("Print er")
  await expect(text.getByRole("alert")).toHaveCount(0)
  await checkAll(dana, "a diagram drawn by hand")
  await text.locator(".map").evaluate((e) => e.scrollIntoView({ block: "center" })) // from under the bar that stays
  await box("first").hover()
  await drag(dana, text.locator(".react-flow__node-box").filter({ hasText: "first" }).locator(".map-grip"), box("Print er"))
  await text.getByLabel("What the line from A to Print er says").fill("prints")
  await text.getByRole("button", { name: "Arrow" }).click()
  await text.getByRole("button", { name: "As text" }).click()
  await expect(text.getByLabel("Diagram as text")).toHaveValue("alt: Two boxes\nA (first) -> B: goes\nB -> Print er (10.0.0.9)\nA -- Print er: prints")
  await text.getByRole("button", { name: "Draw it" }).click()
  await box("B").click()
  await text.getByRole("button", { name: "Delete box" }).click()
  await dana.getByRole("button", { name: "Save", exact: true }).click()
  await expect(dana.getByRole("region", { name: "Unsaved work" })).toContainText("Saved as revision 3")
  expect(await read(c.id, 3, c.start)).toBe("Before.\n\n```diagram\nalt: Two boxes\nA (first) -- Print er (10.0.0.9): prints\n```\n\nAfter.\n")
})

test("words that are chosen get a small bar of their own", async () => {
  const c = await course("a-bar")
  await put(c.id, 1, c.start, "Some words here.\n")
  await dana.goto(c.at)
  const text = dana.getByRole("textbox", { name: "Page" }), bar = dana.locator(".page-over")
  await expect(bar).toHaveCount(0)
  await text.getByText("Some words here.").click({ clickCount: 3 })
  await expect(bar).toBeVisible()
  await bar.getByRole("button", { name: "Bold" }).click()
  await expect(text.locator("strong")).toHaveText("Some words here.")
  await checkAll(dana, "the bar over chosen words")
})

test("what is cut or copied in a page comes back whole", async () => {
  test.setTimeout(120_000)
  const c = await course("a-paste")
  const before = "# A page\n\n> [!WARNING]\n> Mind *this*.\n\n~~~console\n$ id\n~~~\n\n```diagram\nalt: Two boxes\nA -> B: goes\n```\n\n* one\n\n* two\n\n| a | b |\n|:--|--:|\n| `x` | 1 |\n\n![A picture](images/a.png) of\ntwo lines\n\n<!-- a remark -->\n\nThe end.\n"
  await put(c.id, 1, c.start, before)
  await dana.context().grantPermissions(["clipboard-read", "clipboard-write"])
  await dana.goto(c.at)
  const text = dana.getByRole("textbox", { name: "Page" })
  await text.getByText("The end.").click()
  await dana.keyboard.press("ControlOrMeta+a")
  await dana.keyboard.press("ControlOrMeta+x")
  await expect(text).not.toContainText("The end.")
  // Elsewhere it is Markdown.
  expect(await dana.evaluate(() => navigator.clipboard.readText())).toContain("```diagram\nalt: Two boxes")
  await dana.keyboard.press("ControlOrMeta+v")
  await expect(text).toContainText("The end.")
  await expect(dana.getByText("No unsaved changes.")).toBeVisible() // the file is as it was, to the letter
  // A few words are only words, and what an office program copies is its text and not the picture of it.
  const paste = (html: string, plain: string, picture = false) => text.evaluate((e, [html, plain, picture]) => {
    const d = new DataTransfer()
    d.setData("text/html", html as string)
    d.setData("text/plain", plain as string)
    if (picture) d.items.add(new File(["x"], "image.png", { type: "image/png" }))
    e.dispatchEvent(new ClipboardEvent("paste", { clipboardData: d, bubbles: true, cancelable: true }))
  }, [html, plain, picture] as const)
  await text.getByText("The end.").click()
  await dana.keyboard.press("End")
  await paste("<p>From the office</p>", "From the office", true)
  await expect(text).toContainText("The end.From the office")
  await expect(dana.getByRole("dialog")).toHaveCount(0)
  // Blocks that a page cannot hold are not taken from what another site put there: its text is.
  await paste(`<p data-blocks='{"content":[{"type":"raw","attrs":{"source":{"evil":1}}}]}'>, and more</p>`, ", and more")
  await expect(text).toContainText("From the office, and more")
  const x = '{"type":"paragraph","content":[{"type":"text","text":"x"}]}'
  const hostile = [
    "null", "{}", "[", '{"content":[{"type":"paragraph"}],"openStart":9,"openEnd":9}',
    `{"content":[{"type":"bulletList","content":[${x}]}]}`,
    `{"content":[{"type":"blockquote","content":[{"type":"listItem","content":[${x}]}]}]}`,
    `{"content":[{"type":"bulletList","content":[${x}]}],"openStart":1,"openEnd":1}`,
    `{"content":[{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableHeader","attrs":{"colspan":20000000},"content":[${x}]}]}]}]}`,
    `{"content":[{"type":"alert","attrs":{"kind":"sr-only"},"content":[${x}]}]}`,
    `{"content":[${'{"type":"blockquote","content":['.repeat(1800)}${x}${"]}".repeat(1800)}]}`,
  ]
  for (const [i, data] of hostile.entries()) {
    await paste(`<div data-blocks='${data}'><p>, safe ${i}</p></div>`, `, safe ${i}`)
    await expect(text, data.slice(0, 200)).toContainText(`, safe ${i}`)
  }
  // Nor are blocks that hide beside other text.
  await paste(`<div data-blocks='{"content":[${x}]}'></div><p>, the last</p>`, ", the last")
  await expect(text).toContainText(`, safe ${hostile.length - 1}, the last`)
  await button(dana, "Save").click()
  await saved(dana, 3)
  expect(await read(c.id, 3, c.start)).toContain("The end.From the office, and more, safe 0")
  // A word from a list, a box or a cell is that word elsewhere, without the marks of what it stood in.
  for (const word of ["two", "Mind", "x"]) {
    await (word === "x" ? text.getByRole("cell", { name: "x", exact: true }).locator("code") : text.getByText(word === "Mind" ? /^Mind/ : /^two$/)).dblclick(word === "Mind" ? { position: { x: 8, y: 8 } } : {})
    await dana.keyboard.press("ControlOrMeta+c")
    expect((await dana.evaluate(() => navigator.clipboard.readText())).trim()).toMatch(new RegExp("^`?" + word + "`?$"))
  }
  // An odd number in a list of another site costs nothing of the paste.
  await text.getByText("The end.").click()
  await dana.keyboard.press("End")
  await paste(`<p>, before</p><ol start="-2"><li>minus</li></ol><h2 data-level="9">odd</h2><p>after</p>`, "")
  await expect(text).toContainText(/, before\s*minus\s*odd\s*after/)
})

test("pictures go in together, with words for who cannot see them", async () => {
  test.setTimeout(240_000)
  const c = await course("with-pictures")
  await dana.goto(c.at)
  await dana.getByLabel("Add pictures").setInputFiles([{ name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("x") }])
  await expect(dana.getByRole("alert")).toContainText("notes.txt is not a PNG, JPEG, GIF or WebP picture.")
  await dana.getByLabel("Add pictures").setInputFiles([{ name: "The Map.png", mimeType: "image/png", buffer: PNG }, { name: "the-map.png", mimeType: "image/png", buffer: PNG }])
  const win = dana.getByRole("dialog", { name: "Add 2 pictures" })
  await win.getByLabel("What The Map.png shows").fill("The network")
  await win.getByLabel("What the-map.png shows").fill("The same network")
  await checkAll(dana, "the window of new pictures")
  await win.getByRole("button", { name: "Add to the page" }).click()
  await expect(win).toBeHidden()
  await expect.poll(() => dana.getByRole("img", { name: "The same network" }).evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(1)
  await button(dana, "Markdown").click()
  await holds(dana.getByRole("textbox", { name: "Page" }), /!\[The network\]\(images\/the-map\.png\)\n\n!\[The same network\]\(images\/the-map-2\.png\)/)
  await button(dana, "Save").click()
  await saved(dana, 3) // both pictures were one revision
})

test("any other file comes in through Files", async () => {
  test.setTimeout(240_000)
  const c = await course("with-a-video")
  await dana.goto(c.at)
  await outline(dana).getByRole("button", { name: "Files" }).click()
  await dana.getByLabel("Upload files").setInputFiles([{ name: "demo.webm", mimeType: "video/webm", buffer: readFileSync("e2e/fixtures/demo.webm") }, { name: "Demo words.vtt", mimeType: "text/vtt", buffer: Buffer.from("WEBVTT\n\n00:00.000 --> 00:01.000\nA demo.\n") }])
  const win = dana.getByRole("dialog", { name: "Upload 2 files" })
  await expect(win.getByLabel("Folder")).toHaveValue("courses/with-a-video/media/")
  await checkAll(dana, "the window of an upload")
  await win.getByRole("button", { name: "Upload" }).click()
  await saved(dana, 2)
  await expect(dana.getByRole("list", { name: "Files" })).toContainText("media/demo-words.vtt")
  await put(c.id, 2, c.yml, (await read(c.id, 2, c.yml)).trimEnd() + "\n      media: [{file: media/demo.webm, alt: A demo, captions: media/demo-words.vtt}]\n")
  await dana.goto(c.at)
  await expect(dana.getByText("It also plays 1 recording, which is set in the file.")).toBeVisible()
  await expect(stands(dana)).toContainText("Someone else has to approve it") // and no problem is left
})

test("two pictures for one card both show, and the person chooses", async () => {
  test.setTimeout(240_000)
  const c = await course("two-pictures"), card = "courses/two-pictures/banner.png"
  await dana.goto(c.at + "&at=settings")
  const pick = { name: "card.png", mimeType: "image/png", buffer: PNG }
  await expect(button(dana, "Upload a picture")).toBeVisible()
  const theirs = readFileSync("../starter/courses/linux-first-steps/banner.png")
  await post(`/api/forge/projects/${c.id}/save`, { base: 1, note: "", files: { [card]: theirs.toString("base64") }, deleted: [] })
  await dana.getByLabel("Upload a picture").setInputFiles(pick)
  await expect(dana.getByRole("alert")).toContainText("Someone saved the picture above meanwhile. Yours is not saved yet")
  await expect(dana.getByRole("img", { name: "The card's picture now" })).toBeVisible()
  await expect(dana.getByRole("img", { name: "Your picture" })).toBeVisible()
  await checkAll(dana, "two pictures for one card")
  await shots(dana, "editor-two-pictures")
  expect((await (await page.request.get(`/api/forge/projects/${c.id}`)).json()).project.revision).toBe(2)
  await button(dana, "Use yours instead").click()
  await saved(dana, 3)
})

test("what was removed comes back with its text, and a new one gets the focus", async () => {
  test.setTimeout(240_000)
  const c = await course("undone")
  await put(c.id, 1, c.yml, "title: Undone\nstyle: course\nunits:\n  - {kind: page, key: start, title: Start, page: start.md}\n  - kind: quiz\n    key: quiz\n    title: Quiz\n    pass_mark: 0.8\n    questions:\n      - key: q1 # the first\n        prompt: One?\n        choices: [{key: a, text: Yes}, {key: b, text: No}, {key: c, text: Perhaps}]\n        answer: a\n")
  await dana.goto(c.at + "&at=units/1")
  const questions = dana.getByRole("list", { name: "Questions" }), undo = button(dana, /^Undo/)
  await button(dana, "Add a question").click()
  await expect(questions.getByLabel("Question", { exact: true }).nth(1)).toBeFocused()
  await expect(dana.getByText("No answer is marked as right yet.")).toHaveCount(1)
  await questions.getByLabel("Question", { exact: true }).nth(1).fill("Two?")
  // A question, from the middle of the list, and an answer.
  await button(dana, "Remove question 1").click()
  await expect(undo).toBeFocused()
  await expect(dana.getByText("Question 1 is removed.")).toBeVisible()
  await expect(questions.getByLabel("Question", { exact: true })).toHaveValue("Two?")
  await checkAll(dana, "a removed question")
  await shots(dana, "editor-undo")
  await undo.press("Enter")
  await expect(questions.getByLabel("Question", { exact: true }).first()).toBeFocused()
  await expect(questions.getByLabel("Question", { exact: true }).first()).toHaveValue("One?")
  await button(dana, "Remove answer 3 of question 1").click()
  await undo.click()
  await expect(dana.getByLabel("Answer 3", { exact: true })).toBeFocused()
  await expect(dana.getByLabel("Answer 3", { exact: true })).toHaveValue("Perhaps")
  // It is offered until something else changes.
  await button(dana, "Remove question 2").click()
  await questions.getByLabel("Question", { exact: true }).fill("One!")
  await expect(undo).toHaveCount(0)
  // A unit, with its page.
  await outline(dana).getByRole("button", { name: "Start" }).click()
  await asText(dana, "Mine.\n")
  await dana.getByRole("heading", { name: "Page settings" }).click()
  await button(dana, "Remove unit").click()
  await expect(undo).toBeFocused()
  await undo.click()
  await expect(dana.getByRole("textbox", { name: "Page" })).toHaveText("Mine.")
  await expect(outline(dana).getByRole("list", { name: "Units" }).getByRole("listitem")).toHaveText([/^Start/, /^Quiz/])
  // Also once it is saved.
  await dana.getByRole("heading", { name: "Page settings" }).click()
  await button(dana, "Remove unit").click()
  await button(dana, "Save").click()
  await saved(dana, 3)
  await undo.click()
  await expect(dana.getByRole("textbox", { name: "Page" })).toHaveText("Mine.")
  await button(dana, "Save").click()
  await saved(dana, 4)
  expect(await read(c.id, 4, c.yml)).toContain("      - key: q1 # the first\n        prompt: \"One!\"\n")
})

test("a Check keeps its key when it moves, and the form says what the server reads", async () => {
  test.setTimeout(240_000)
  const c = await course("moved-check")
  const yml = "title: Moved\nstyle: course\nunits:\n  - kind: range\n    key: lab\n    title: Lab\n    blueprint: kali-desktop\n    instructions: start.md\n    checks:\n      - {key: old, kind: flag, description: One, points: 010, answer: 0042}\n"
  await put(c.id, 1, c.yml, yml)
  await post(`/api/forge/projects/${c.id}/release`, { base: 2 })
  await dana.goto(c.at)
  const checks = dana.getByRole("list", { name: "Checks" }).getByRole("listitem")
  await expect(checks.getByLabel("Right answer")).toHaveValue("0042")
  await expect(checks.getByText("Guildhall reads 010 as 8.")).toBeVisible()
  await button(dana, "Add a Check").click()
  await expect(checks.nth(1).getByLabel("How it is graded")).toBeFocused()
  await button(dana, "Move Check 1 down").click()
  await checks.nth(1).getByText("More", { exact: true }).click()
  await expect(checks.nth(1).getByLabel("Key")).toHaveValue("old")
  await expect(checks.nth(1).getByLabel("Key")).not.toBeEditable()
  await checks.nth(0).getByText("More", { exact: true }).click()
  await expect(checks.nth(0).getByLabel("Key")).toBeEditable()
  // The Range design is asked for before the Checks that name its VMs, on every width.
  const order = await dana.evaluate(() => { const at = (s: string) => document.getElementById(s)!; return !!(at("units/0/blueprint").compareDocumentPosition(at("checks-title")) & Node.DOCUMENT_POSITION_FOLLOWING) })
  expect(order).toBe(true)
})

test("a right answer that is removed takes its mark with it, and no key comes back", async () => {
  test.setTimeout(240_000)
  const c = await course("no-key-twice")
  await put(c.id, 1, c.yml, "title: Keys\nstyle: course\nunits:\n  - kind: quiz\n    key: quiz\n    title: Quiz\n    pass_mark: 0.8\n    questions:\n      - {key: q1, prompt: One, choices: [{key: a, text: Yes}, {key: b, text: No}], answer: a}\n      - key: q2\n        prompt: Two?\n        choices:\n          - {key: a, text: Red}\n          - {key: b, text: Blue}\n          - {key: c, text: Green}\n        answer: b\n")
  await dana.goto(c.at + "&at=units/0")
  const second = dana.getByRole("list", { name: "Questions" }).locator("> li").last(), none = dana.getByText("No answer is marked as right yet.")
  await expect(second.getByRole("radio", { name: "Answer 2 is right" })).toBeChecked()
  await button(dana, "Remove answer 2 of question 2").click()
  await expect(dana.getByText("Answer 2 of question 2 is removed, with its mark as the right one.")).toBeVisible()
  await expect(none).toHaveCount(1)
  await checkAll(dana, "a right answer that is removed")
  await shots(dana, "editor-right-answer")
  await button(dana, /^Undo/).click()
  await expect(second.getByRole("radio", { name: "Answer 2 is right" })).toBeChecked()
  await expect(none).toHaveCount(0)
  await button(dana, "Remove answer 2 of question 2").click()
  await second.getByRole("button", { name: "Add an answer" }).click()
  await second.getByLabel("Answer 3", { exact: true }).fill("Yellow")
  await expect(second.getByRole("radio", { checked: true })).toHaveCount(0)
  await button(dana, "Remove question 1").click()
  await button(dana, "Add a question").click()
  await button(dana, "Save").click()
  await saved(dana, 3)
  const yml = await read(c.id, 3, c.yml)
  expect(yml).not.toContain("answer:")
  expect(yml).toMatch(/key: d\n +text: Yellow/)
  expect(yml.match(/key: q\d/g)).toEqual(["key: q2", "key: q3"])
  const { problems } = (await (await page.request.get(`/api/forge/projects/${c.id}`)).json()) as { problems: { field: string }[] }
  expect(problems.map((p) => p.field)).toContain("units/0/questions/0/answer")
  // A unit of a title that was there before is another unit.
  await addUnit(dana, touch, "Page: something to read", "Spare")
  await outline(dana).getByRole("button", { name: /^Quiz/ }).click()
  await dana.getByRole("heading", { name: "Quiz settings" }).click()
  await button(dana, "Remove unit").click()
  await addUnit(dana, touch, "Page: something to read", "Quiz")
  await button(dana, "Save").click()
  await saved(dana, 4)
  expect(await read(c.id, 4, c.yml)).toContain("key: quiz-2\n")
})

test("another tab signs in someone else, and this one shows and saves nothing of the first", async () => {
  test.setTimeout(240_000)
  const c = await course("two-tabs")
  await (await person("mia@example.com", "Author")).context().close()
  await dana.goto(c.at)
  const text = dana.getByRole("textbox", { name: "Page" }), secret = "The answer is 42."
  await asText(dana, secret + "\n")
  const other = await dana.context().newPage()
  await other.goto("/")
  await button(other, "Log out").click()
  await other.getByLabel("Email").fill("mia@example.com")
  await other.getByLabel("Password", { exact: true }).fill(password)
  await button(other, "Sign in").click()
  await expect(other).toHaveURL(/:\d+\/$/)
  // Dana's work is not Mia's to save, whatever this tab knows by then.
  let sent = 0
  dana.on("request", (r) => { if (r.url().endsWith("/save")) sent++ })
  if ((await text.textContent().catch(() => "")) === secret) await button(dana, "Save").click({ timeout: 3000 }).catch(() => {})
  await dana.evaluate(() => window.dispatchEvent(new Event("visibilitychange"))).catch(() => {}) // the Save had it begin anew already
  await expect(text).toHaveText(/Write the first page/)
  await expect(dana.getByText("mia", { exact: true })).toBeVisible()
  expect(await dana.content()).not.toContain(secret)
  expect(await dana.evaluate(() => Object.keys(sessionStorage).filter((k) => k.startsWith("guildhall-forge:")).length)).toBe(0)
  expect(sent).toBe(0)
  await expect(button(dana, /^Undo/)).toHaveCount(1) // the one of the page's text, with nothing to take back
  await expect(button(dana, /^Undo/)).toBeDisabled()
  await button(other, "Log out").click()
  await other.getByLabel("Email").fill("dana@example.com")
  await other.getByLabel("Password", { exact: true }).fill(password)
  await button(other, "Sign in").click()
  await expect(other).toHaveURL(/:\d+\/$/)
  await other.close()
  await dana.goto(c.at)
  await expect(text).toHaveText(/Write the first page/)
})

test("the next step never speaks for unsaved work: that is saved first, and then it says what was found", async () => {
  const { at } = await course("half-a-check")
  await dana.goto(at)
  await expect(stands(dana).getByRole("button", { name: /^(Publish|Send to review)$/ })).toBeVisible()
  await addUnit(dana, touch, "Range Unit: work on a Range that Guildhall grades", "Read the flag")
  await dana.getByLabel("Range design").selectOption({ label: "Kali desktop" })
  await dana.getByRole("textbox", { name: "Instructions" }).fill("Open a terminal and read the flag.")
  await button(dana, "Add a Check").click()
  await dana.getByLabel("What the learner has to do").fill("The word in the flag") // and no right answer
  // Nothing goes on with what was saved before.
  await expect(stands(dana)).toContainText("Next: save your changes.")
  await expect(stands(dana).getByRole("button")).toHaveCount(0)
  await checkAll(dana, "a draft with unsaved work")
  await part(dana, "Test runs").click()
  await expect(stands(dana).getByRole("button")).toHaveCount(0)
  await button(dana, "Save").click()
  await expect(stands(dana).getByRole("button")).toHaveText(["Fix 1 problem"])
  await stands(dana).getByRole("button", { name: "Fix 1 problem" }).click()
  await dana.getByLabel("Right answer").fill("guildhall")
  await button(dana, "Save").click()
  await expect(dana.getByRole("list", { name: "Problems" })).toHaveCount(0)
  await expect(stands(dana).getByRole("button", { name: "Start a test run" })).toBeEnabled()
})

test("deleting a project drops its unsaved work", async () => {
  await dana.goto("/forge/projects")
  await button(dana, "New project").click()
  await dana.getByLabel("Title").fill("Short lived")
  await button(dana, "Create project").click()
  await dana.getByRole("textbox", { name: "Page" }).fill("The answer is 42.")
  const kept = () => dana.evaluate(() => Object.keys(sessionStorage).filter((k) => k.startsWith("guildhall-forge:")).length)
  const before = await kept()
  await outline(dana).getByRole("button", { name: "Course settings" }).click()
  await button(dana, "Delete project").click()
  await dana.getByRole("dialog").getByRole("button", { name: "Delete project" }).click()
  await expect(dana).toHaveURL(/\/forge\/projects$/)
  expect(await kept()).toBe(before - 1)
})

test("units move, go and keep their key once released", async () => {
  test.setTimeout(240_000)
  const c = await course("order")
  await dana.goto(c.at)
  await addUnit(dana, touch, "Page: something to read", "The end")
  const units = outline(dana).getByRole("list", { name: "Units" }).getByRole("listitem")
  const settings = dana.getByRole("heading", { name: "Page settings" }) // folded: it lacks nothing that Check needs
  await expect(dana.getByLabel("Key")).toBeHidden()
  await settings.click()
  await expect(dana.getByLabel("Key")).toHaveValue("the-end")
  await dana.getByLabel("Key").fill("last")
  await button(dana, "Move up").click()
  await expect(units).toHaveText([/^The end/, /^Start here/])
  await dana.getByLabel("Title").fill("First: the end")
  await button(dana, "Save").click()
  await saved(dana, 2)
  expect(await read(c.id, 2, c.yml)).toMatch(/units:\n +- kind: page\n +key: last\n +title: "First: the end"\n +page: the-end\.md\n +- /)
  await post(`/api/forge/projects/${c.id}/release`, { base: 2 })
  await dana.goto(c.at)
  await settings.click()
  await expect(dana.getByText("It was in a release. People's results are kept by it, so it stays.")).toBeVisible()
  await expect(dana.getByLabel("Key")).not.toBeEditable()
  await button(dana, "Remove unit").click()
  await expect(units).toHaveText([/^Start here/])
  await button(dana, "Save").click()
  await saved(dana, 3)
  expect((await page.request.get(`/api/forge/projects/${c.id}/files/3/courses/order/the-end.md`)).ok()).toBe(false)
})

test("a file that no form can show is opened as text at its line, and what is written by hand stays", async () => {
  test.setTimeout(240_000)
  const c = await course("by-hand")
  await put(c.id, 1, c.yml, "title: By hand\nunits: [\n")
  await dana.goto(c.at)
  await expect(dana.getByText("The forms cannot read")).toBeVisible()
  await checkAll(dana, "a file no form can show")
  await dana.getByRole("button", { name: /^Open the file, line/ }).click()
  await expect(dana.getByRole("textbox", { name: c.yml })).toBeFocused()
  await checkAll(dana, "Files")
  await shots(dana, "editor-files")
  await button(dana, "New file").click()
  await expect(dana.getByRole("dialog")).toBeVisible()
  await checkAll(dana, "the window of a new file")
  await dana.keyboard.press("Escape")
  const hand = "# Ours\ntitle: 'By hand' # keep\nstyle: course\nfuture_field: {a: 1}\nunits:\n  # the first\n  - {kind: page, key: start, title: Start, page: start.md} # one line\n"
  await dana.getByRole("textbox", { name: c.yml }).fill(hand)
  await outline(dana).getByRole("button", { name: "Course settings" }).click()
  await dana.getByLabel("Title").fill("By a form")
  await button(dana, "Save").click()
  await saved(dana, 3)
  expect(await read(c.id, 3, c.yml)).toBe(hand.replace("'By hand'", '"By a form"'))
})

test("the text of a file keeps its spelling and line endings, and marks what no YAML reader takes", async () => {
  const c = await course("highlight")
  const path = "courses/highlight/notes.yaml"
  const text = "# Montréal <b> & notes\nname: '001'  # keep\n" + "items:\n" + "  - false\n".repeat(20) + "long: " + "x".repeat(200) + "\n"
  await put(c.id, 1, path, text.replaceAll("\n", "\r\n"))
  await dana.goto(c.at)
  await outline(dana).getByRole("button", { name: "Files" }).click()
  await dana.getByRole("button", { name: path }).click()
  const field = dana.getByRole("textbox", { name: path })
  await holds(field, text)
  await field.press("ControlOrMeta+End")
  await field.pressSequentially("ok: [true")
  await expect(dana.locator(".cm-lint-marker-error")).toHaveCount(1)
  await field.pressSequentially("]")
  await expect(dana.locator(".cm-lint-marker-error")).toHaveCount(0)
  await field.press("Tab")
  await expect(field).not.toBeFocused()
  await button(dana, "Save").click()
  await saved(dana, 3)
  expect(await read(c.id, 3, path)).toBe((text + "ok: [true]").replaceAll("\n", "\r\n"))
  await dana.reload()
  await holds(field, text + "ok: [true]")
})

test("a YAML edit keeps mixed line endings through a draft reload and a second save", async () => {
  const c = await course("mixed")
  const path = "courses/mixed/notes.yml"
  const original = "# Résumé\r\nname: '001'\nactive: true\r\n# end\n"
  await put(c.id, 1, path, original)
  await dana.goto(c.at)
  await outline(dana).getByRole("button", { name: "Files" }).click()
  await dana.getByRole("button", { name: path }).click()
  const field = dana.getByRole("textbox", { name: path })
  const changed = original.replace("001", "002")
  await holds(field, original.replaceAll("\r\n", "\n"))
  await field.clear()
  await field.fill(changed.replaceAll("\r\n", "\n"))
  // A moved line takes its line end along.
  const moved = changed.replace("active: true\r\n# end\n", "# end\nactive: true\r\n")
  await field.fill(moved.replaceAll("\r\n", "\n"))
  await button(dana, "Save").click()
  await saved(dana, 3)
  expect(await read(c.id, 3, path)).toBe(moved)
  await field.fill(changed.replaceAll("\r\n", "\n"))
  await dana.reload()
  await holds(field, changed.replaceAll("\r\n", "\n"))
  await shots(dana, "forge-mixed-draft")
  await button(dana, "Save").click()
  await saved(dana, 4)
  expect(await read(c.id, 4, path)).toBe(changed)
  const again = changed.replace("true", "false")
  await field.fill(again.replaceAll("\r\n", "\n"))
  await button(dana, "Save").click()
  await saved(dana, 5)
  await dana.reload()
  await holds(field, again.replaceAll("\r\n", "\n"))
  expect(await read(c.id, 5, path)).toBe(again)
  // Someone else saves it with LF alone: the window shows the one line that differs, not all of them, and Dana's keep their ends.
  const mine = again.replace("002", "003")
  await field.fill(mine.replaceAll("\r\n", "\n"))
  await put(c.id, 5, path, again.replaceAll("\r\n", "\n"))
  await expect(dana.getByText("Someone saved another version of notes.yml while you work on it.", { exact: false })).toBeVisible({ timeout: 10_000 })
  await button(dana, "Save").click()
  const both = dana.getByRole("dialog", { name: "admin changed notes.yml too" })
  await expect(both).toContainText("- name: '002'")
  await expect(both).not.toContainText("- active")
  await expect(both).toContainText("end their lines differently")
  await both.getByRole("button", { name: "Save mine over admin's revision 6" }).click()
  await saved(dana, 7)
  expect(await read(c.id, 7, path)).toBe(mine)
})

test("a linked project can be read and not changed", async () => {
  test.setTimeout(240_000)
  const c = await course("linked")
  await dana.route(`**/api/forge/projects/${c.id}`, async (r) => {
    const res = await r.fetch()
    await r.fulfill({ json: { ...(await res.json()), source: { id: 1, url: "https://git.example.com/courses.git", ref: "main", hasCredential: false, commit: "0123456789ab", commitAuthor: "Ann", commitMessage: "More", linkedBy: "admin@example.com" } satisfies Partial<Source> } })
  })
  await dana.goto(c.at)
  await expect(dana.getByText("so it is read-only here")).toBeVisible()
  await expect(dana.getByLabel("Title")).toBeDisabled()
  await expect(dana.getByRole("region", { name: "What the learner reads" })).toContainText("Write the first page.")
  await expect(button(dana, "Add a unit")).toHaveCount(0)
  await checkAll(dana, "a linked project")
  await outline(dana).getByRole("button", { name: "Files" }).click()
  await expect(dana.getByRole("textbox", { name: c.yml })).toHaveAttribute("aria-readonly", "true")
  await dana.getByRole("textbox", { name: c.yml }).press("x")
  await expect(dana.getByRole("region", { name: "Unsaved work" })).toHaveCount(0)
  await checkAll(dana, "read-only YAML")
  await shots(dana, "linked-yaml")
  await expect(button(dana, "New file")).toHaveCount(0)
  await dana.unrouteAll({ behavior: "wait" })
})

test("a Range design: its form, map and YAML say the same, and a published role is no new code", async () => {
  test.setTimeout(400_000)
  await dana.goto("/forge/ranges")
  await button(dana, "New Range design").click()
  await dana.getByLabel("Title").fill("Two desks")
  await button(dana, "Create project").click()
  const map = dana.getByRole("region", { name: "Map" }), yaml = dana.getByRole("textbox", { name: "blueprints/two-desks/range-config.yml" })
  await expect(map).toContainText("server")
  await dana.getByLabel("Name", { exact: true }).fill("files")
  await dana.getByLabel("Memory, in GB").fill("6")
  await expect(map).toContainText("files")
  await expect(map).toContainText("6 GB")
  await button(dana, "YAML").click()
  await holds(yaml, /vm_name: "?'?\{\{ range_id \}\}-files/)
  // The YAML changes the form, a comment in it stays, and half a line drops nothing.
  await yaml.fill("# by hand\n" + (await written(yaml)).replace("ram_gb: 6", "ram_gb: 8 # more"))
  await expect(dana.getByLabel("Memory, in GB")).toHaveValue("8")
  const good = await written(yaml)
  await yaml.fill(good + "x: [\n")
  await expect(dana.getByText(/^Line \d+ cannot be read yet\.$/)).toBeVisible()
  await expect(dana.getByText("The form waits until the YAML can be read.")).toBeVisible()
  await expect(map).toContainText("files")
  await shots(dana, "yaml-broken")
  await yaml.fill(good)
  // What this Ludus does not take is marked as it is typed, with the word that was meant.
  await yaml.fill(good.replace("cpus:", "cpu:"))
  await dana.locator(".cm-lint-marker-error").first().hover()
  await expect(dana.getByText('A VM has no "cpu".')).toBeVisible()
  await yaml.press("F8")
  await dana.getByRole("button", { name: "Change it to cpus" }).first().click()
  await holds(yaml, good)
  await button(dana, "Add a VM").click()
  const win = dana.getByRole("dialog", { name: "Add a VM" })
  await win.getByLabel("Name").fill("Desk")
  await win.getByLabel("Template").selectOption("kali-x64-desktop-template")
  await win.getByLabel("Network (VLAN)").fill("20")
  await checkAll(dana, "Add a VM window")
  await win.getByRole("button", { name: "Add it" }).click()
  await expect(map).toContainText("VLAN 20")
  await expect(map.getByRole("button", { name: /^desk/ })).toHaveAttribute("aria-current", "true")
  await expect(dana.locator(".cm-open").first()).toContainText("-desk")
  await shots(dana, "yaml-open")
  await checkAll(dana, "the YAML beside the map")
  await button(dana, "Close YAML").click()
  await expect(yaml).toHaveCount(0)
  await dana.getByLabel("Add a role").selectOption("guildhall_xrdp")
  await expect(dana.getByRole("list", { name: "Roles of this VM" })).toContainText("guildhall_xrdp")
  await expect(dana.getByText("New: an Admin has to approve it.")).toHaveCount(0)
  await checkAll(dana, "a VM")
  await shots(dana, "editor-vm")
  // What Ludus does not take is said at the field, as it is typed.
  const last = dana.getByLabel("Last number of its address")
  await last.fill("254")
  await expect(dana.getByText("From 1 to 253.", { exact: true })).toBeVisible()
  await last.fill("11")
  await expect(dana.getByText("Its address is 10.x.20.11")).toBeVisible()
  await button(dana, "Remove VM").click()
  await expect(map).not.toContainText("desk")
  await button(dana, /^Undo/).click()
  await expect(map).toContainText("desk")
  await outline(dana, "VMs").getByRole("button", { name: "Network" }).click()
  await dana.getByLabel("Between VLANs, unless a rule says otherwise").selectOption("REJECT")
  await button(dana, "Add a rule").click()
  await dana.getByLabel("Ports").fill("443")
  await expect(map.getByRole("button", { name: /^Rule 1/ })).toContainText("443")
  await checkAll(dana, "the network of a Range design")
  // An arrow is drawn from the corner of a VLAN to anywhere on another one, a VM of it too.
  const rules = map.getByRole("button", { name: /^Rule \d/ }), nets = map.locator(".react-flow__node-net")
  await expect(rules).toHaveCount(1)
  const from = nets.filter({ hasText: "VLAN 20" }), onto = map.locator(".react-flow__node-vm").filter({ hasText: "files" })
  await from.scrollIntoViewIfNeeded()
  await drag(dana, from.locator(".map-grip"), onto)
  await expect(rules).toHaveCount(2)
  await expect(rules.nth(1)).toHaveAccessibleName(/^Rule 2: Let through 20 to \d+/)
  await button(dana, "Remove rule 2").click()
  await outline(dana, "VMs").getByRole("button", { name: "Range design settings" }).click()
  await dana.getByLabel("Workstation: the VM learners work from in the browser").selectOption({ label: "desk" })
  await expect(map).toContainText("Workstation")
  await checkAll(dana, "Range design settings")
  await button(dana, "Save").click()
  await expect(dana.getByRole("region", { name: "Unsaved work" })).toContainText("Saved as revision")
  await expect(stands(dana).getByRole("button", { name: "Start a test run" })).toBeVisible()
  const id = Number(new URL(dana.url()).pathname.split("/").pop())
  const r = await dana.request.post(`/api/forge/projects/${id}/release`, { data: { base: Number(/revision (\d+)/.exec(await dana.getByRole("region", { name: "Unsaved work" }).innerText())![1]) } })
  expect(((await r.json()) as { code: string[] }).code, "the role is on Ludus already").toEqual([])
  const { files } = (await (await page.request.get(`/api/forge/projects/${id}`)).json()) as { files: { path: string }[] }
  expect(files.filter((f) => f.path.startsWith("ansible/roles/guildhall_xrdp/")).length).toBe(3)
  const { project } = (await (await page.request.get(`/api/forge/projects/${id}`)).json()) as { project: { revision: number } }
  expect(await read(id, project.revision, "blueprints/two-desks/range-config.yml")).toMatch(/^# by hand\n[^]*ram_gb: 8 # more/)

  // A Course may use it before it is published, and says what that takes.
  const c = await course("on-a-draft")
  await dana.goto(c.at)
  await addUnit(dana, touch, "Range Unit: work on a Range that Guildhall grades", "Work")
  await dana.getByLabel("Range design").selectOption({ label: "Two desks (not published yet)" })
  await expect(dana.getByText("Two approvals are needed")).toBeVisible()
  await button(dana, "Add a Check").click()
  await dana.getByLabel("How it is graded").selectOption({ label: "A command on a VM shows it" })
  await expect(dana.getByLabel("VM", { exact: true }).getByRole("option", { name: "desk, kali-x64-desktop-template" })).toHaveCount(1)
})

test("what names a VM or a role goes with it, and one Undo brings all of it back", async () => {
  test.setTimeout(240_000)
  const { projectId: id } = (await (await post("/api/forge/projects", { kind: "design", slug: "names", title: "Names" })).json()) as { projectId: number }
  const vm = (name: string, vlan: number, more = "") => `  - vm_name: "{{ range_id }}-${name}"\n    hostname: ${name}\n    template: debian-13-x64-server-template\n    vlan: ${vlan}\n    ip_last_octet: 11\n    ram_gb: 2\n    cpus: 2\n    linux: true\n${more}`
  const config = "blueprints/names/range-config.yml", own = "blueprints/names/guildhall.yml"
  const yml = "ludus:\n" + vm("one", 10, "    roles: [acme.web, acme.db] # both\n    role_vars:\n      web_port: 80\n      db_name: x\n") + vm("two", 20) + "network:\n  rules:\n    - {name: out, vlan_src: 20, vlan_dst: public, protocol: all, ports: all, action: DROP}\n    - {name: in, vlan_src: 10, vlan_dst: 10, protocol: all, ports: all, action: DROP}\n"
  await put(id, 1, config, yml)
  await put(id, 2, own, 'workstation:\n  vm: "{{ range_id }}-two"\n  default: debian-13-x64-server-template\n  allowed: [debian-13-x64-server-template]\n')
  await dana.goto(`/forge/projects/${id}?tab=edit&at=ludus/1`)
  const code = dana.getByRole("textbox", { name: config }), undo = button(dana, /^Undo/)
  await button(dana, "YAML").click()
  await holds(code, yml)
  await button(dana, "Remove VM").click()
  await expect(dana.getByText("is removed, with the rules of its VLAN 20 and its place as the Workstation.")).toBeVisible()
  await expect.poll(() => written(code)).not.toMatch(/vlan_src: 20/)
  await holds(code, /vlan_src: 10/)
  await shots(dana, "editor-vm-removed")
  await undo.click()
  await holds(code, yml)
  await expect(dana.getByRole("region", { name: "Map" })).toContainText("Workstation")
  // A role, with the variables that are named after it.
  const map = dana.getByRole("region", { name: "Map" })
  await map.getByRole("button", { name: /^one/ }).click()
  const roles = dana.getByRole("list", { name: "Roles of this VM" })
  await button(dana, "Remove the role acme.web").click()
  await expect(dana.getByText("The role acme.web is removed, with 1 variable of it.")).toBeVisible()
  await expect.poll(() => written(code)).not.toMatch(/web_port/)
  await holds(code, /db_name/)
  await checkAll(dana, "a removed role")
  await undo.click()
  await holds(code, yml)
  await expect(roles.getByRole("listitem").first()).toBeFocused()
  await button(dana, "Remove the role acme.web").click()
  await button(dana, "Remove the role acme.db").click()
  await expect.poll(() => written(code)).not.toMatch(/role/)
  await undo.click()
  await holds(code, /roles: # both\n +- acme.db\n +role_vars:\n +db_name: x\n/)
  // Saved without the VM, nothing names it.
  await map.getByRole("button", { name: /^two/ }).click()
  await button(dana, "Remove VM").click()
  await button(dana, "Save").click()
  await saved(dana, 4)
  expect((await page.request.get(`/api/forge/projects/${id}/files/4/${own}`)).ok()).toBe(false)
  // A new rule names networks that are there.
  await outline(dana, "VMs").getByRole("button", { name: "Network" }).click()
  await button(dana, "Add a rule").click()
  await expect(dana.getByText(/^No VM is in VLAN/)).toHaveCount(0)
  await dana.getByRole("list", { name: "Rules" }).getByLabel(/^To/).last().fill("30")
  await expect(dana.getByText("No VM is in VLAN 30.")).toBeVisible()
})

test("a Range design without a Workstation keeps what else its file says", async () => {
  test.setTimeout(240_000)
  const { projectId: id } = (await (await post("/api/forge/projects", { kind: "design", slug: "no-desk", title: "No desk" })).json()) as { projectId: number }
  const own = "blueprints/no-desk/guildhall.yml"
  await put(id, 1, own, "# ours\nlater: {a: 1}\n")
  await dana.goto(`/forge/projects/${id}?tab=edit&at=settings`)
  const station = dana.getByLabel("Workstation: the VM learners work from in the browser")
  await station.selectOption({ label: "server" })
  await button(dana, "Save").click()
  await saved(dana, 3)
  expect(await read(id, 3, own)).toMatch(/^# ours\nlater: \{a: 1\}\nworkstation:\n +vm: /)
  await station.selectOption({ label: "None: the Range is reached over WireGuard only" })
  await button(dana, "Save").click()
  await saved(dana, 4)
  expect(await read(id, 4, own)).toBe("# ours\nlater: {a: 1}\n")
})

test("what comes from the starter content opens in the forms", async () => {
  test.setTimeout(240_000)
  const { projectId } = await upload(page.request, "courses/linux-first-steps")
  await dana.goto(`/forge/projects/${projectId}?tab=edit&at=units/1`)
  await expect(dana.getByRole("list", { name: "Checks" }).getByRole("listitem")).toHaveCount(4)
  await checkAll(dana, "a Range Unit with every kind of Check")
  await shots(dana, "editor-checks")
})

test("a network variant previews, cancels, applies and saves the forest references together", async () => {
  await dana.goto("/forge/ranges")
  await button(dana, "New Range design").click()
  await dana.getByLabel("Title").fill("Forest round")
  await button(dana, "Create project").click()
  const map = dana.getByRole("region", { name: "Map" })
  await expect(map).toContainText("server")
  const id = Number(new URL(dana.url()).pathname.split("/").at(-1))
  const file = "blueprints/forest-round/range-config.yml"
  await button(dana, "YAML").click()
  const yaml = dana.getByRole("textbox", { name: file })
  await yaml.fill(readFileSync("../blueprints/goad-forest/range-config.yml", "utf8"))
  await expect(map).toContainText("meereen")
  await button(dana, "Close YAML").click()
  await outline(dana, "VMs").getByRole("button", { name: "Network", exact: true }).click()
  const open = button(dana, "Preview a variant")
  await expect(open).toBeVisible()
  await open.press("Enter")
  const win = dana.getByRole("dialog", { name: "Network variant" })
  const round = win.getByLabel("Round number")
  await expect(round).toBeFocused()
  await round.fill("-1")
  await expect(win.getByRole("alert")).toContainText("999999")
  await expect(button(dana, "Apply to draft")).toHaveCount(0)
  await dana.keyboard.press("Escape")
  await expect(open).toBeFocused()
  await expect(map).toContainText("VLAN 10")
  for (const undo of [true, false]) {
    await open.click()
    await round.fill("26")
    await expect(win.getByRole("status")).toContainText("6 directory references")
    await expect(win.getByRole("row")).toHaveCount(6)
    const partner = await win.getByRole("row", { name: /meereen/ }).getByRole("cell").last().innerText()
    await button(dana, "Apply to draft").click()
    await expect(map).toContainText("10.x." + partner)
    if (undo) {
      await button(dana, "Undo variant").click()
      await expect(map).toContainText("10.x.10.13")
    } else {
      await button(dana, "Save").click()
      await saved(dana, 2)
      await dana.reload()
      await expect(map).toContainText("10.x." + partner)
      expect(await read(id, 2, file)).toContain('ludus_trust_partner_dc_ip: "10.{{ range_second_octet }}.' + partner + '"')
    }
  }
})

test("a newer project update wins while the previous revision is still loading", async () => {
  const c = await course("in-flight")
  const yml = await read(c.id, 1, c.yml)
  const at = `**/api/forge/projects/${c.id}`
  await dana.goto(c.at)
  await expect(outline(dana).getByRole("button", { name: "Start here" })).toBeVisible()
  let release!: () => void
  const held = new Promise<void>(resolve => { release = resolve })
  let captured!: () => void
  const loading = new Promise<void>(resolve => { captured = resolve })
  await dana.route(at, async route => {
    const response = await route.fetch()
    captured()
    await held
    await route.fulfill({ response })
  }, { times: 1 })
  try {
    await put(c.id, 1, c.yml, yml.replace("Start here", "Intermediate"))
    await loading
    const latest = dana.waitForResponse(async response => response.url().endsWith(`/projects/${c.id}/progress`) &&
      response.status() === 200 && (await response.json()).project.revision === 3)
    await put(c.id, 2, c.yml, yml.replace("Start here", "Newest"))
    await latest
    await expect(outline(dana).getByRole("button", { name: "Newest" })).toBeVisible()
  } finally {
    release()
    await dana.unrouteAll({ behavior: "wait" })
  }
})
