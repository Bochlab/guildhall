import type { Blueprint, OutsideRange, Range, RangesPage, Topology } from "../src/api/types"
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs"
import { chromium, expect, request, type APIRequestContext, type Browser, type Page, type Route } from "@playwright/test"
import { checkAll } from "./check"
import { app, test } from "./server"
import { admin, approveAlone, failUntilRetry, inReview, publish, openPerson } from "./staff"

// The recovery paths: a Retry inside a form, a reply landing after the learner moved on, a Submit in doubt, Enter on a window that would discard, the publisher's holding window, and
// staff and learner pages whose second read failed. Mocks only the reads each case needs to fail.

const password = "learner password 1"
const slug = "rec-quiz"
const pub = "rec-pub"
const read = "rec-read"

test.describe.configure({ mode: "serial" })
let browser: Browser
let staff: APIRequestContext
let ana: Page
let boss: Page
let anaID = 0
let asg = 0

async function json(r: Awaited<ReturnType<APIRequestContext["get"]>>, status: number) {
  const body = await r.text()
  expect(r.status(), body).toBe(status)
  return body ? JSON.parse(body) : undefined
}

const release = (slug: string) => publish(staff, `courses/${slug}`)

test.beforeAll(async () => {
  browser = await chromium.launch()
  staff = await request.newContext({ baseURL: app })
  await json(await staff.post("/api/setup", { data: { token: process.env.GUILDHALL_SETUP_TOKEN, ...admin } }), 201)
  await json(await staff.post("/api/login", { data: admin }), 200)
  await approveAlone(staff)
  boss = await (await browser.newContext({ baseURL: app, storageState: await staff.storageState() })).newPage()
  const invite = await json(await staff.post("/api/invites", { data: { list: "ana@example.com" } }), 201)
  const ctx = await request.newContext({ baseURL: app })
  await json(await ctx.post("/api/invite/accept", { data: { token: invite.people[0].url.split("#")[1], password } }), 200)
  anaID = ((await json(await staff.get("/api/people"), 200)) as { id: number; email: string }[]).find((p) => p.email === "ana@example.com")!.id
  ana = await (await browser.newContext({ baseURL: app, storageState: await ctx.storageState() })).newPage()
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`
  mkdirSync(dir, { recursive: true })
  writeFileSync(`${dir}/intro.md`, "# Introduction\n\nEvery file has an owner, a group, and everyone else. Each can read, write, or run it.\n")
  writeFileSync(`${dir}/course.yml`, `title: Recovery
description: Read, practise, and pass a quiz.
units:
  - kind: page
    key: intro
    title: Introduction
    page: intro.md
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - key: run
        prompt: Which letter lets the owner run a file?
        choices:
          - {key: r, text: r, feedback: "No, that is read."}
          - {key: x, text: x, feedback: "Yes."}
        answer: x
  - kind: quiz
    key: final
    title: Final quiz
    move_on: Passed
    pass_mark: 1
    questions:
      - {key: q, prompt: "Pick a", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
`)
  await release(slug)
  asg = (await json(await staff.post("/api/assignments", { data: { kind: "course", slug, personIds: [anaID] } }), 201)).id
  const pdir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${pub}`
  mkdirSync(pdir, { recursive: true })
  copyFileSync(`${process.env.GUILDHALL_FIXTURES}/v1.zip`, `${pdir}/cmi5.zip`)
  await release(pub)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: pub, personIds: [anaID] } }), 201)
  // Three pages to read, each counted: focus after Mark as read.
  const rdir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${read}`
  mkdirSync(rdir, { recursive: true })
  const pages = ["one", "two", "three"]
  for (const n of pages) writeFileSync(`${rdir}/${n}.md`, `Read page ${n}.\n`)
  writeFileSync(`${rdir}/course.yml`, `title: Reading
description: Three pages to read.
units:
${pages.map((n) => `  - kind: page\n    key: ${n}\n    title: Page ${n}\n    page: ${n}.md\n`).join("")}`)
  await release(read)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: read, personIds: [anaID] } }), 201)
})

test.afterAll(async () => { await browser?.close() })

const outline = (p: Page) => p.getByRole("navigation", { name: "Outline" })

/** The player's reference shots, at the three reference widths. */
const shot = (p: Page, name: string) => shots(p, name)

test("signing in from a page asked for while signed out comes back to it", async () => {
  const ctx = await browser.newContext({ baseURL: app })
  const p = await ctx.newPage()
  await p.goto(`/courses/${slug}?from=link#outline`)
  await expect(p).toHaveURL(/\/login\?next=%2Fcourses%2Frec-quiz%3Ffrom%3Dlink%23outline$/)
  await p.getByLabel("Email").fill("ana@example.com")
  await p.getByLabel("Password", { exact: true }).fill(password)
  await p.getByRole("button", { name: "Sign in" }).click()
  await expect(p).toHaveURL(new RegExp(`/courses/${slug}\\?from=link#outline$`))
  await expect(p.getByRole("heading", { level: 1, name: "Recovery" })).toBeVisible()
  // Another origin is never a place to come back to.
  await ctx.clearCookies()
  await p.goto("/login?next=//evil.example/x")
  await p.getByLabel("Email").fill("ana@example.com")
  await p.getByLabel("Password", { exact: true }).fill(password)
  await p.getByRole("button", { name: "Sign in" }).click()
  await expect(p).toHaveURL(/:\d+\/$/)
  await ctx.close()
})

/** A screen at the three reference widths, full length, when GUILDHALL_SHOTS names a folder. */
async function shots(p: Page, name: string) {
  const dir = process.env.GUILDHALL_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  const was = p.viewportSize()
  for (const [w, h] of [[1440, 900], [2560, 1440], [390, 844]]) {
    await p.setViewportSize({ width: w, height: h })
    await p.waitForTimeout(300)
    await p.screenshot({ path: `${dir}/${name}-${w}.png`, fullPage: true })
  }
  if (was) await p.setViewportSize(was)
}

test("leaving keeps unsaved answers, and a Save landing after Back stays with its own activity", async () => {
  await ana.goto(`/courses/${slug}`)
  // Nothing opened yet: required work says nothing, and not that it was missed.
  const finalRow = ana.getByRole("listitem").filter({ has: ana.getByRole("heading", { name: "Final quiz", exact: true }) })
  await expect(finalRow.getByText(/Not done|Started/)).toHaveCount(0)
  await ana.getByRole("link", { name: "Introduction", exact: true }).click()
  await shot(ana, "play-page")
  await ana.getByRole("button", { name: "Mark as read and go on" }).click()
  await expect(ana.getByRole("heading", { level: 1, name: "Practice" })).toBeVisible()
  const q = ana.getByRole("group", { name: /Which letter/ })
  await expect(q).toHaveAccessibleName("Question 1. Which letter lets the owner run a file?")
  await q.getByLabel("x", { exact: true }).check()
  await q.getByRole("button", { name: /Check answer/ }).click()
  await expect(q.getByRole("status")).toContainText("Yes.")
  await expect(outline(ana).getByRole("link", { name: "Introduction", exact: true })).toBeVisible()
  await shot(ana, "play-knowledge-check")
  await ana.getByRole("button", { name: /^Next: Final quiz/ }).click()
  await expect(ana.getByRole("heading", { level: 1, name: "Final quiz" })).toBeVisible()
  await expect(outline(ana)).toContainText("Unit 3 of 3")

  // An unsaved answer, then away to another unit and back: the answer is there.
  await ana.getByLabel("B", { exact: true }).check()
  await outline(ana).getByRole("link", { name: "Practice", exact: true }).click()
  await expect(ana.getByRole("heading", { level: 1, name: "Practice" })).toBeVisible()
  await outline(ana).getByRole("link", { name: "Final quiz", exact: true }).click()
  await expect(ana.getByLabel("B", { exact: true })).toBeChecked()
  await expect(ana.getByText("Your answers that were not saved are back.")).toBeVisible()

  // While Save is on its way the outline offers nothing else; Back during it, and the late reply stays with the quiz.
  let release = () => {}
  const held = new Promise<void>((r) => { release = r })
  await ana.route("**/api/learn/launches/*/state", async (route) => { await held; await route.continue() }, { times: 1 })
  await ana.getByRole("button", { name: "Save for later" }).click()
  await expect(outline(ana).getByRole("link")).toHaveCount(0)
  await ana.goBack()
  await expect(ana.getByRole("heading", { level: 1, name: "Practice" })).toBeVisible()
  release()
  await ana.waitForTimeout(1_000)
  await expect(ana.getByRole("heading", { level: 1, name: "Practice" })).toBeVisible()
  await expect(outline(ana)).toContainText("Unit 2 of 3")
  await expect(ana).toHaveURL(new RegExp(`/courses/${slug}/practice\\?`))
  await expect(ana.getByRole("group", { name: /Which letter/ })).toBeVisible()
})

test("a first Submit in doubt can only be checked: no Save, Submit or other unit, and no stale standing", async () => {
  await ana.goto(`/courses/${slug}`)
  await ana.getByRole("link", { name: "Final quiz", exact: true }).click()
  await expect(ana.getByRole("heading", { level: 1, name: "Final quiz" })).toBeVisible()
  await ana.getByLabel("A", { exact: true }).check()
  // The database had no turn for it: nothing was recorded, so nothing is in doubt and the same answers go again.
  const busy = { status: 503, headers: { "Retry-After": "5" }, json: { error: "Guildhall is busy. Try again in a few seconds.", code: "busy" } }
  await ana.route("**/api/learn/launches/*/responses", (route) => route.fulfill(busy), { times: 1 })
  await ana.getByRole("button", { name: "Submit answers" }).click()
  await expect(ana.getByRole("alert")).toContainText("Not saved: Guildhall is busy")
  await expect(ana.getByLabel("A", { exact: true })).toBeChecked()
  await ana.route("**/api/learn/launches/*/responses", async (route: Route) => { await route.fetch(); await route.abort() }, { times: 1 })
  await ana.getByRole("button", { name: "Submit answers" }).click()
  await expect(ana.getByRole("alert")).toContainText("may already be recorded")
  await expect(ana.getByRole("button", { name: "Submit answers" })).toBeDisabled()
  await expect(ana.getByRole("button", { name: "Save for later" })).toBeDisabled()
  await expect(outline(ana).getByRole("link")).toHaveCount(0)
  const glance = ana.getByRole("list", { name: "At a glance" })
  await expect(glance.getByText("Checking submission")).toBeVisible()
  await expect(glance.getByText(/^(Passed|Failed|Not finished|Finished)$/)).toHaveCount(0)
  await ana.getByRole("button", { name: "Check result" }).click()
  await expect(ana.getByRole("status").filter({ hasText: /(scored|last score was) 100%/ })).toContainText("passed")
  await expect(outline(ana).getByRole("link")).toHaveCount(2)
  // The last counted unit passed: the one next step is the Course's result, as after a Submit that answered.
  const result = ana.getByRole("button", { name: /View your Course result/ })
  await expect(result).toBeVisible()
  await shot(ana, "quiz-pass")
  await result.click()
  await expect(ana).toHaveURL(new RegExp(`/courses/${slug}$`))
  // Back on the Course, focus is on its title, at the top, not left on the body.
  await expect(ana.getByRole("heading", { level: 1, name: "Recovery" })).toBeFocused()
})

test("staff read what counts: each unit's mark, each activity's result and the version of each standing", async () => {
  await boss.goto(`/teach/assignments/${asg}`)
  const units = boss.getByRole("region", { name: "Course" }).getByRole("list", { name: "Units" })
  // Every unit of this Course counts: nothing is marked, and no count is given.
  await expect(units.getByRole("listitem")).toHaveCount(3)
  await expect(units.locator(".bdg")).toHaveCount(0)
  await expect(boss.getByText(/units count toward passing/)).toHaveCount(0)
  // A unit that counts toward nothing (as the server marks a CTF's quiz) is marked as the learner's outline marks it.
  // Its count agrees with each row: ana's 2/2 are the two that count (the server's own counts are sitting_test's).
  let version = 0
  await boss.route(`**/api/assignments/${asg}`, async (route) => {
    const a = await (await route.fetch()).json()
    for (const u of a.units) if (u.title === "Practice") u.counted = false
    Object.assign(a.people[0], { unitsPassed: 2, units: 2 })
    if (version) a.version = version
    await route.fulfill({ json: a })
  })
  await boss.reload()
  await expect(units.getByRole("listitem").filter({ hasText: /Knowledge check/ }).getByText("Practice", { exact: true }).last()).toHaveClass(/bdg/)
  await expect(boss.getByText("On v1, 2 of 3 units count toward passing; the rest are practice or optional.")).toBeVisible()
  await expect(boss.getByRole("heading", { name: "Course, v1" })).toBeVisible()
  await shots(boss, "assignment-counted")
  // Someone measured on an earlier version than the units shown: their row and the line say whose units count.
  version = 2
  await boss.reload()
  await expect(boss.getByText(/^On v2, 2 of 3 units count toward passing; the rest are practice or optional\. Anyone on v1 counts that version's units/)).toBeVisible()
  await expect(boss.getByRole("region", { name: "People on Recovery" }).getByText("on v1", { exact: true }).locator("visible=true")).toBeVisible()
  await boss.unrouteAll({ behavior: "wait" })

  await boss.goto("/teach/courses")
  // The publisher's Course counts its AUs, where it showed a dash.
  const geo = boss.locator(`tr[data-key="${pub}"]`)
  await expect(geo.getByText(/^\d+ activit(y|ies)$/)).toBeVisible()
  // Every reader gets it: the cell's accessible name is the count shown.
  const shown = await geo.getByText(/^\d+ activit(y|ies)$/).textContent()
  await expect(geo.getByRole("cell", { name: shown!, exact: true })).toBeVisible()
  await shots(boss, "manage-courses-activities")
  await boss.getByRole("link", { name: "Recovery", exact: true }).click()
  const drawer = boss.getByRole("main")
  await drawer.getByRole("link", { name: /^People/ }).click()
  const roster = drawer.getByRole("region", { name: "People taking Recovery" })
  await expect(roster.getByText(/^Measured on v\d+$/).locator("visible=true").first()).toBeVisible()
  await roster.getByRole("link", { name: /^ana/ }).click()
  const acts = drawer.getByRole("region", { name: "Activities" })
  await expect(acts.getByRole("listitem").filter({ hasText: "Final quiz" })).toContainText(/best 100% in \d+ submissions?/)
  await expect(acts.getByRole("listitem").filter({ hasText: "Final quiz" })).toContainText("Done")
  await shots(boss, "trainee-activities")
  await boss.keyboard.press("Escape")
})

test("the publisher's holding window wears the theme, not a bare page", async () => {
  await ana.goto(`/courses/${pub}`)
  let release = () => {}
  const held = new Promise<void>((r) => { release = r })
  await ana.route("**/aus/*/launch", async (route) => { await held; await route.continue() }, { times: 1 })
  const popup = ana.context().waitForEvent("page")
  await ana.getByRole("button", { name: /^Open How rocks form/ }).click()
  const w = await popup
  await expect.poll(() => w.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe(await ana.evaluate(() => getComputedStyle(document.documentElement).backgroundColor))
  const look = await w.evaluate(() => {
    const of = (s: string) => getComputedStyle(document.querySelector(s)!)
    return { ground: of(".window").backgroundColor, ink: of("h1").color, text: document.body.innerText }
  })
  expect(look.ground).not.toBe("rgba(0, 0, 0, 0)")
  expect(look.ink).not.toBe("rgb(0, 0, 0)")
  expect(look.text).toContain("How rocks form")
  release()
  await expect(w.getByRole("heading", { name: "Lesson one v1" })).toBeVisible()
  await w.close()
})

test("failed lists and settings offer a Retry before showing empty states or dependent actions", async () => {
  test.setTimeout(180_000)
  for (const [path, api, what, loaded] of [
    ["/admin/people", "people/page?*", "people", "ana@example.com"],
    ["/admin/people", "classes", "Classes", "ana@example.com"],
    ["/admin/settings", "settings", "settings", "Range Limit"],
    ["/admin/settings/forge", "settings", "settings", "A second person approves every release"],
    ["/admin/ludus/ranges", "ranges/page?*", "Ranges", "Nobody has a Range"],
    ["/ranges", "ranges", "Ranges", "No Ranges running"],
    ["/ranges", "designs", "Range designs", "Nothing to launch yet"],
  ]) {
    const route = "**/api/" + api
    const press = await failUntilRetry(boss, route, { status: 500, json: { error: "unavailable" } })
    await boss.goto(path)
    const retry = boss.getByRole("button", { name: "Retry The " + what, exact: true })
    await expect(retry).toBeVisible()
    const content = boss.getByText(loaded, { exact: true }).first()
    if (api === "classes") await expect(content).toBeVisible()
    else await expect(content).toHaveCount(0)
    await checkAll(boss, path + " failed " + api)
    await shots(boss, "retry" + path.replaceAll("/", "-") + "-" + api.split("/")[0])
    await press(retry, () => retry.press("Enter"))
    await expect(retry).toHaveCount(0)
    await expect(content).toBeVisible()
  }
})

test("a read that fails again keeps its message, and the keyboard's place on Retry", async () => {
  let reads = 0, answer = () => {}, works = false
  await boss.route("**/api/classes", async (r) => {
    if (r.request().method() !== "GET" || works) return r.fallback()
    if (reads++) await new Promise<void>((done) => { answer = done })
    await r.fulfill({ status: 500, json: { error: "unavailable" } })
  })
  await boss.goto("/teach/classes")
  const retry = boss.getByRole("button", { name: /^Retry(ing\.\.\.)? The Classes$/ }), says = boss.getByRole("alert").filter({ hasText: "The Classes could not be loaded." })
  await expect(retry).toHaveText("Retry The Classes")
  await retry.focus()
  // Whatever takes the message or the button off the page, for however short a time, shows here.
  await says.evaluate((el) => new MutationObserver(() => { if (!el.isConnected) document.body.dataset.gone = "yes" }).observe(document.body, { childList: true, subtree: true }))
  for (const _ of [1, 2]) {
    const before = reads
    await retry.press("Enter")
    await expect(retry).toHaveText("Retrying... The Classes")
    await expect(retry).toBeFocused()
    await expect(boss.getByText("Reading it again.")).toHaveRole("status")
    await retry.press("Enter") // reads once at a time
    await expect(says).toBeVisible()
    await expect.poll(() => reads).toBe(before + 1)
    answer()
    await expect(retry).toHaveText("Retry The Classes")
    await expect(retry).toBeFocused()
    await expect(boss.getByText("It failed again.")).toHaveRole("status")
  }
  expect(await boss.evaluate(() => document.body.dataset.gone)).toBeUndefined()
  await checkAll(boss, "a read that failed again")
  works = true
  await retry.press("Enter")
  await expect(retry).toHaveCount(0)
  await expect(says).toHaveCount(0)
  await boss.unroute("**/api/classes")

  // The same on a page that reads again by itself.
  let more = 0, reply = () => {}
  await boss.route("**/api/classes/5/progress", async (r) => {
    if (more++) await new Promise<void>((done) => { reply = done })
    await r.fulfill({ status: 500, json: { error: "unavailable" } })
  })
  await boss.goto("/teach/classes/5")
  const again = boss.getByRole("button", { name: /^Retry(ing\.\.\.)? This Class's progress$/ })
  await again.focus()
  await expect(again).toHaveText("Retrying... This Class's progress", { timeout: 15_000 })
  await expect(again).toBeFocused()
  reply()
  await expect(again).toHaveText("Retry This Class's progress")
  await expect(again).toBeFocused()
  await expect(boss.getByText("It failed again.")).toHaveCount(0) // nobody pressed it
  await boss.unrouteAll({ behavior: "ignoreErrors" })
})

test("Missing Courses open by touch without leaving the list", async () => {
  const ctx = await browser.newContext({ baseURL: app, storageState: await staff.storageState(), hasTouch: true, viewport: { width: 390, height: 844 } })
  const p = await ctx.newPage()
  await p.route("**/api/assignments/page?*", async (r) => {
    const list = await (await r.fetch()).json()
    const row = list.items.find((item: { assignment: { id: number } }) => item.assignment.id === asg), a = row.assignment
    Object.assign(a, { to: "Evening Class", classes: [{ id: 5, name: "Evening Class" }], newer: { version: 2 } })
    const campaign = { ...a, id: 900, kind: "campaign", title: "Foundations", newer: undefined, gaps: ["Course 2 has no published release."] }
    await r.fulfill({ json: { ...list, items: [row, { ...row, assignment: campaign }] } })
  })
  await p.goto("/teach/assignments")
  const row = p.getByRole("row").filter({ hasText: "Recovery" })
  await expect(row.getByText("Assigned v1 · Latest v2")).toBeVisible()
  await expect(row.getByText("Evening Class · 1 person")).toBeVisible()
  const missing = p.locator("summary").filter({ hasText: "1 Course gone" })
  await missing.tap()
  await expect(p.getByText("Course 2 has no published release.")).toBeVisible()
  await expect(p).toHaveURL(/\/teach\/assignments$/)
  await checkAll(p, "expanded Assignment rows")
  await shots(p, "assignments-expanded")
  await missing.press("Space")
  await expect(p.getByText("Course 2 has no published release.")).toBeHidden()
  await shots(p, "assignments-closed")
  await row.getByRole("link", { name: "Recovery" }).tap()
  await expect(p.getByRole("heading", { name: "Recovery", level: 1 })).toBeVisible()
  await checkAll(p, "Assignment detail")
  await shots(p, "assignment-detail")
  await ctx.close()
})

test("a failed refresh keeps the person open and locks changes until Retry", async () => {
  const win = await openPerson(boss, "ana@example.com")
  await win.getByRole("button", { name: /^Link existing/ }).click()
  const input = win.getByLabel("Ludus user ID")
  await input.fill("Example")
  const press = await failUntilRetry(boss, "**/api/people/*", { status: 500, json: { error: "unavailable" } })
  await boss.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(win.getByRole("alert")).toContainText("could not be read again")
  await expect(input).toBeDisabled()
  await expect(win.getByLabel("Role of ana@example.com")).toBeDisabled()
  await shots(boss, "person-stale")
  await press(win.getByRole("button", { name: /^Retry/ }))
  await expect(input).toBeEnabled()
  await expect(input).toHaveValue("Example")
  await boss.keyboard.press("Escape")
})

test("a failed refresh keeps Range details and the confirmation open without allowing changes", async () => {
  const p = await boss.context().newPage()
  const range = { id: 71, number: 71, blueprint: "Practice", owner: admin.email, blueprintVersion: "1", state: "deployed", error: "", createdAt: new Date().toISOString(), since: new Date().toISOString(), extended: false, warning: false, course: slug, unit: "intro" } satisfies Range
  const outside = { rangeId: "Example", number: 72, owner: admin.email, state: "deployed" } satisfies OutsideRange
  let fail = false
  const unavailable = { status: 500, json: { error: "unavailable" } }
  await p.route("**/api/status", async (r) => {
    const s = await (await r.fetch()).json()
    s.usage.outsideTracked = true
    await r.fulfill({ json: s })
  })
  await p.route("**/api/ranges", (r) => r.fulfill(fail ? unavailable : { json: [range] }))
  await p.route("**/api/ranges/page?*", (r) => r.fulfill(fail ? unavailable : { json: { ranges: { items: [range], total: 1, found: 1, counts: {} } } satisfies RangesPage }))
  await p.route("**/api/outside-ranges", (r) => r.fulfill(fail ? unavailable : { json: [outside] }))
  await p.route("**/api/ranges/71/topology", (r) => r.fulfill({ json: { vms: [], network: { rules: [], blocked: [], interVlanDefault: "REJECT", externalDefault: "ACCEPT", wireguardDefault: "REJECT" } } satisfies Topology }))
  await p.route("**/api/ranges/71/log", (r) => r.fulfill({ contentType: "text/event-stream", body: 'data: {"text":"Ready"}\n\nevent: end\ndata: {}\n\n' }))
  for (const [path, action] of [["/ranges", "Reset"], ["/admin/ludus/ranges", "Destroy"]]) {
    await p.goto(path)
    const log = p.getByRole("region", { name: "Deploy log" })
    await p.getByText("Deploy log", { exact: true }).click() // folded, as the Range is there
    await expect(log).toHaveText("Ready")
    await expect(p.getByText("Example", { exact: true })).toBeVisible()
    await p.getByRole("button", { name: action, exact: true }).click()
    const win = p.getByRole("dialog")
    const confirm = win.getByRole("button", { name: action, exact: true })
    await expect(confirm).toBeEnabled()
    fail = true
    await p.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
    await expect(win.getByRole("alert")).toContainText("could not be read again")
    await expect(confirm).toBeDisabled()
    await expect(win.getByRole("button", { name: "Cancel" })).toBeEnabled()
    await shots(p, "confirm-stale-" + action)
    await win.getByRole("button", { name: "Cancel" }).click()
    await expect(log).toHaveText("Ready")
    const destroy = p.getByRole("button", { name: "Destroy", exact: true })
    const reset = p.getByRole("button", { name: "Reset", exact: true })
    await expect(destroy).toBeDisabled()
    await expect(reset).toBeDisabled()
    await expect(p.getByRole("button", { name: "Power on" })).toBeDisabled()
    await expect(destroy).toHaveCSS("color", await reset.evaluate((el) => getComputedStyle(el).color))
    await expect(p.getByRole("button", { name: "WireGuard config" })).toBeDisabled()
    await expect(p.getByText("Example", { exact: true })).toBeVisible()
    const retry = p.getByRole("button", { name: "Retry The Ranges", exact: true })
    const again = p.getByRole("button", { name: /Retry The Ranges made outside/ })
    await expect(again).toBeVisible()
    await shots(p, "range-stale-" + action)
    // Live reads also retry on their own.
    fail = false
    await p.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
    await expect(retry).toHaveCount(0)
    await expect(again).toHaveCount(0)
    await expect(p.getByRole("button", { name: action, exact: true })).toBeEnabled()
  }
  await p.close()
})

test("a failed refresh keeps the selected Workstation and locks Launch until Retry", async () => {
  const p = await boss.context().newPage()
  const b = { id: 71, slug: "sample", name: "Sample", tags: [], version: "1", vms: [], cpus: 2, ramGB: 4,
    network: { rules: [], blocked: [], interVlanDefault: "REJECT", externalDefault: "ACCEPT", wireguardDefault: "REJECT" }, workstation: { vm: "one", default: "one", allowed: ["one", "two"] } } satisfies Partial<Blueprint>
  let fail = false
  await p.route("**/api/designs", (r) => r.fulfill(fail ? { status: 500, json: { error: "unavailable" } } : { json: [b] }))
  await p.goto("/ranges?launch=sample")
  const win = p.getByRole("dialog")
  const choice = win.getByRole("group", { name: "Workstation" }).getByRole("button").last()
  await choice.click()
  const launch = win.getByRole("button", { name: "Launch Range" })
  await expect(launch).toBeEnabled()
  fail = true
  await p.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(launch).toBeDisabled()
  await expect(choice).toHaveAttribute("aria-pressed", "true")
  await shots(p, "launch-stale")
  fail = false
  await win.getByRole("button", { name: /^Retry/ }).click()
  await expect(launch).toBeEnabled()
  await expect(choice).toHaveAttribute("aria-pressed", "true")
  await p.close()
})

test("a failed refresh keeps unsaved settings and locks Save until Retry", async () => {
  const p = await boss.context().newPage()
  await p.goto("/admin/settings")
  const toggle = p.getByRole("switch", { name: "Range Limit", exact: true })
  await toggle.setChecked(true)
  const limit = p.getByLabel("Range Limit in per person")
  await limit.fill("7")
  const save = p.getByRole("button", { name: "Save", exact: true })
  await expect(save).toBeEnabled()
  await p.route("**/api/settings", (r) => r.fulfill({ status: 500, json: { error: "unavailable" } }))
  await p.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(save).toBeDisabled()
  await expect(limit).toHaveValue("7")
  await shots(p, "settings-stale")
  await p.unroute("**/api/settings")
  await p.getByRole("button", { name: "Retry The settings" }).click()
  await expect(limit).toHaveValue("7")
  await expect(save).toBeEnabled()
  await p.close()
})

test("Retry in the New Assignment window reads again and never assigns", async () => {
  await boss.goto("/teach/assignments")
  await expect(boss.getByRole("heading", { level: 1, name: "Assignments" })).toBeVisible()
  let fail = true
  await boss.route("**/api/classes", (route) => fail ? route.fulfill({ status: 503, json: { error: "unavailable" } }) : route.fallback())
  const posts: string[] = []
  boss.on("request", (r) => { if (r.method() === "POST" && r.url().endsWith("/api/assignments")) posts.push(r.url()) })
  await boss.getByRole("link", { name: "New Assignment" }).click()
  const win = boss.getByRole("dialog", { name: "New Assignment" })
  await win.getByLabel("Assign", { exact: true }).selectOption(`course:${slug}`)
  await win.getByRole("checkbox", { name: /ana@example.com/ }).check()
  await expect(win.getByRole("alert")).toContainText("People and Classes could not be loaded")
  fail = false
  await win.getByRole("button", { name: "Retry People and Classes" }).click()
  await expect(win.getByRole("alert")).toHaveCount(0)
  await boss.waitForTimeout(500)
  expect(posts).toEqual([])
  await expect(win).toBeVisible()
  await expect(win.getByRole("checkbox", { name: /ana@example.com/ })).toBeChecked()
  await expect(win.getByLabel("Assign", { exact: true })).toHaveValue(`course:${slug}`)
  await win.getByRole("button", { name: "Cancel" }).click()
  await boss.unroute("**/api/classes")
})

/** The Assignments read, the one Assignment's first person given a sitting. */
async function sitting(p: Page, get: () => { state: string; status?: string; doneAt?: string }) {
  await p.route(`**/api/assignments/${asg}`, async (route) => {
    const s = get()
    const a = (await (await route.fetch()).json()) as { id: number; people: Record<string, unknown>[] }
    if (s.state) Object.assign(a.people[0], { examState: s.state, ...(s.status ? { status: s.status, doneAt: s.doneAt } : {}) })
    return route.fulfill({ json: a })
  })
}

test("on a phone an Exam's sitting, its End Exam and a dated pass show as on a desktop", async () => {
  let s: { state: string; status?: string; doneAt?: string } = { state: "open" }
  await sitting(boss, () => s)
  await boss.setViewportSize({ width: 390, height: 844 })
  await boss.goto(`/teach/assignments/${asg}`)
  const people = boss.getByRole("region", { name: "People on Recovery" })
  await expect(people.getByRole("button", { name: /^End Exam for / })).toHaveCount(1)
  await expect(people.getByRole("button", { name: /^End Exam for / })).toBeVisible()
  await expect(people.getByText("Open", { exact: true }).locator("visible=true")).toBeVisible()
  await expect(people.getByText(/^\d\/\d$/).locator("visible=true")).toBeVisible()
  s = { state: "review" }
  await boss.reload()
  await expect(people.getByText("Waiting for review").locator("visible=true")).toBeVisible()
  await expect(people.getByRole("button", { name: /^End Exam/ })).toHaveCount(0)
  s = { state: "passed", status: "passed", doneAt: "2026-12-18T15:00:00Z" }
  await boss.reload()
  await expect(people.getByText("Passed", { exact: true }).locator("visible=true").first()).toBeVisible()
  await expect(people.getByText(/^18 Dec( 2026)?$/).locator("visible=true")).toBeVisible()
  await boss.unrouteAll({ behavior: "wait" })
  await boss.setViewportSize({ width: 1440, height: 900 })
})

test("while the Assignment's read is failing, nothing on it can be changed, and a good read gives the controls back", async () => {
  await sitting(boss, () => ({ state: "open" }))
  await boss.goto(`/teach/assignments/${asg}`)
  await expect(boss.getByRole("button", { name: "Change" })).toBeEnabled()
  const press = await failUntilRetry(boss, `**/api/assignments/${asg}`)
  await boss.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(boss.getByRole("alert")).toContainText("could not be read again just now")
  await expect(boss.getByRole("button", { name: "Change" })).toBeDisabled()
  await expect(boss.getByRole("button", { name: "Remove Assignment" })).toBeDisabled()
  await expect(boss.getByRole("button", { name: /^End Exam for / })).toBeDisabled()
  await expect(boss.getByRole("link", { name: /: open their evidence$/ })).toBeVisible()
  await press(boss.getByRole("button", { name: /^Retry/ }))
  await expect(boss.getByRole("alert")).toHaveCount(0)
  await expect(boss.getByRole("button", { name: "Change" })).toBeEnabled()
  await expect(boss.getByRole("button", { name: "Remove Assignment" })).toBeEnabled()
  await expect(boss.getByRole("button", { name: /^End Exam for / })).toBeEnabled()
  await boss.unrouteAll({ behavior: "wait" })
})

test("a submitted Exam on Home shows its receipt, and a Home that cannot be read guesses nothing", async () => {
  // Home's own read as for an Exam submitted and waiting: nothing to continue, its one Assignment an Exam.
  await ana.route("**/api/home", async (route) => {
    const h = await (await route.fetch()).json()
    h.continue = undefined
    h.assigned = h.assigned.filter((a: { slug: string }) => a.slug === slug).map((a: object) => ({ ...a, style: "exam", examState: "review", status: undefined, passedAt: undefined, unitsPassed: 0, unitsTotal: 1 }))
    return route.fulfill({ json: h })
  })
  const press = await failUntilRetry(ana, "**/api/home")
  await ana.goto("/")
  await expect(ana.getByRole("alert")).toContainText("Your Home could not be loaded")
  await expect(ana.getByText(/cannot be started today|required done|with an Instructor/)).toHaveCount(0)
  await press(ana.getByRole("button", { name: /^Retry/ }))
  const next = ana.getByRole("region", { name: "Your progress and what to do next" })
  const row = ana.locator("section[aria-labelledby='assigned-title']").getByRole("listitem").filter({ hasText: "Recovery" })
  await expect(next).toContainText("Your Exam is with an Instructor")
  await expect(row).toContainText("Waiting for review")
  await expect(row).not.toContainText("required done")
  await expect(ana.getByRole("alert")).toHaveCount(0)
  await ana.unrouteAll({ behavior: "wait" })
})

/** Signs a page in through the login form. */
async function signIn(p: Page, email: string) {
  await p.getByLabel("Email").fill(email)
  await p.getByLabel("Password", { exact: true }).fill(email === admin.email ? admin.password : password)
  await p.getByRole("button", { name: "Sign in" }).click()
}

test("a logout leaves the next person on the tab nothing: no page to return to, no Course read, no launch", async () => {
  const invite = await json(await staff.post("/api/invites", { data: { list: "bea@example.com" } }), 201)
  const c = await request.newContext({ baseURL: app })
  await json(await c.post("/api/invite/accept", { data: { token: invite.people[0].url.split("#")[1], password } }), 200)
  const ctx = await browser.newContext({ baseURL: app })
  const p = await ctx.newPage()
  const launches: string[] = []
  p.on("request", (r) => { if (/\/launch$/.test(r.url())) launches.push(r.url()) })
  await p.goto("/login")
  await signIn(p, "ana@example.com")
  await expect(p).toHaveURL(/:\d+\/$/)
  await p.goto(`/courses/${slug}`)
  await expect(p.getByRole("heading", { level: 1, name: "Recovery" })).toBeVisible()
  await p.getByRole("button", { name: "Log out" }).click()
  await expect(p).toHaveURL(/\/login$/)

  // Bea signs in on the same tab and moves to ana's private Course in the app: while its read waits and once it is
  // refused, nothing of ana's shows.
  await signIn(p, "bea@example.com")
  await expect(p).toHaveURL(/:\d+\/$/)
  let release = () => {}
  const held = new Promise<void>((r) => { release = r })
  await p.route(`**/api/learn/courses/${slug}`, async (r) => { await held; await r.fallback() })
  await p.evaluate((to) => { history.pushState({}, "", to); dispatchEvent(new PopStateEvent("popstate")) }, `/courses/${slug}`)
  await p.waitForTimeout(500)
  await expect(p.getByRole("heading", { level: 1, name: "Recovery" })).toHaveCount(0)
  await expect(p.getByText("Introduction")).toHaveCount(0)
  release()
  await expect(p.getByRole("alert").first()).toBeVisible()
  await expect(p.getByRole("heading", { level: 1, name: "Recovery" })).toHaveCount(0)
  await expect(p.getByRole("list", { name: /^Outline/ })).toHaveCount(0)
  await p.unroute(`**/api/learn/courses/${slug}`)

  // A lost session (not a logout) names the page; signing in returns to it, and an activity waits for a click.
  await ctx.clearCookies()
  await p.goto(`/courses/${slug}/intro`)
  await expect(p).toHaveURL(/\/login\?next=%2Fcourses%2Frec-quiz%2Fintro$/)
  await signIn(p, "ana@example.com")
  await expect(p).toHaveURL(new RegExp(`/courses/${slug}/intro$`))
  await expect(p.getByRole("heading", { level: 1, name: "Open this activity?" })).toBeVisible()
  expect(launches).toEqual([])
  await p.getByRole("button", { name: "Open the activity" }).click()
  await expect(p.getByRole("heading", { level: 1, name: "Introduction" })).toBeVisible()
  expect(launches).toHaveLength(1)
  await ctx.close()
})

test("single sign-on from a signed-out activity link comes back to it, path, query and fragment", async () => {
  const adminID = ((await json(await staff.get("/api/people"), 200)) as { id: number; email: string }[]).find((x) => x.email === admin.email)!.id
  await json(await staff.post(`/api/people/${adminID}/sso-link`, { data: { open: true } }), 200)
  const v = ((await json(await staff.get("/api/courses"), 200)) as { id: number; slug: string; status: string }[]).find((x) => x.slug === slug && x.status === "approved")!.id
  const ctx = await browser.newContext({ baseURL: app })
  const p = await ctx.newPage()
  const launches: string[] = []
  p.on("request", (r) => { if (/\/launch$/.test(r.url())) launches.push(r.url()) })
  const asked = `/courses/${slug}/intro?v=${v}#top`
  await p.goto(asked)
  await expect(p).toHaveURL(/\/login\?next=/)
  await p.getByRole("link", { name: "Continue with SSO" }).click()
  await expect(p).toHaveURL(app + asked)
  expect(launches).toEqual([])
  // Another origin never rides along.
  await ctx.clearCookies()
  await p.goto("/login?next=//evil.example/x")
  await p.getByRole("link", { name: "Continue with SSO" }).click()
  await expect(p).toHaveURL(/:\d+\/$/)
  await ctx.close()
})

test("Mark as read hands focus on: to the next unit, to the Course result once it arrives, else to what the page says", async () => {
  await ana.setViewportSize({ width: 390, height: 844 })
  // The first page, its Course read as if nothing followed it: no Next comes, so focus goes to what the page says.
  await ana.route(`**/api/learn/courses/${read}`, async (r) => {
    const c = await (await r.fetch()).json()
    delete c.next
    for (const u of c.units) if (u.key !== "one") u.satisfied = true
    await r.fulfill({ json: c })
  })
  await ana.goto(`/courses/${read}`)
  await ana.getByRole("link", { name: "Page one", exact: true }).click()
  const units = outline(ana)
  const toggle = ana.getByRole("button", { name: "Outline Unit 1 of 3" })
  await expect(toggle).toHaveAttribute("aria-expanded", "false")
  await toggle.press("Enter")
  await expect(units.locator("li[aria-current]")).toContainText("Page one")
  await expect(units.getByRole("link", { name: "Page three", exact: true })).toBeVisible()
  await shots(ana, "phone-outline")
  await toggle.press("Space")
  await expect(units).toBeHidden()
  await ana.getByRole("button", { name: "Mark as read" }).click()
  await expect(ana.getByText("You read this page.")).toBeFocused()
  // Focus can move while the Course refresh is still inside route.fetch(). Let it finish before navigating.
  await ana.unrouteAll({ behavior: "wait" })
  // A page with another after it: that one opens, with focus on its title.
  await ana.goto(`/courses/${read}`)
  await ana.getByRole("link", { name: "Page two", exact: true }).click()
  await ana.getByRole("button", { name: "Mark as read" }).click()
  await expect(ana.getByRole("heading", { level: 1, name: "Page three" })).toBeFocused()
  // The last: the Course's read that brings its result lands late, and focus moves to it, never left on the page.
  await ana.route(`**/api/learn/courses/${read}`, async (r) => { await new Promise((d) => setTimeout(d, 400)); await r.fallback() })
  await ana.getByRole("button", { name: "Mark as read" }).click()
  // The page's own record lands with its Close, so here no result comes yet: focus is on what the page says, never on the body.
  await expect.poll(() => ana.evaluate(() => document.activeElement?.textContent?.trim()), { timeout: 3000 }).toMatch(/^(You read this page|View your Course result)/)
  await ana.waitForTimeout(800)
  expect(await ana.evaluate(() => document.activeElement?.textContent?.trim())).toMatch(/^(You read this page|View your Course result)/)
  await ana.unrouteAll({ behavior: "wait" })
  await ana.setViewportSize({ width: 1440, height: 900 })
})

test("an outline whose read failed again offers no launch, the fallback link included, until a read succeeds", async () => {
  await ana.goto(`/courses/${pub}`)
  await ana.evaluate(() => { window.open = () => null })
  const first = ana.getByRole("listitem").filter({ has: ana.getByRole("heading", { name: "How rocks form", exact: true }) })
  await first.getByRole("button", { name: /^Open How rocks form/ }).click()
  await expect(first.getByRole("link", { name: "Open How rocks form in a new window" })).toBeVisible()
  const press = await failUntilRetry(ana, `**/api/learn/courses/${pub}`)
  await ana.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(ana.locator("#outline-stale")).toBeVisible()
  const outline = ana.locator("#outline")
  await expect(outline.getByRole("link", { name: /in a new window$/ })).toHaveCount(0)
  await expect(outline.getByRole("button", { name: /^(Open|Review|Try again)/ })).toHaveCount(0)
  await expect(outline.getByText("Waiting for a fresh read").first()).toBeVisible()
  await expect(ana.getByRole("link", { name: /^(Start|Continue|Review):/ })).toHaveCount(0)
  await shots(ana, "course-outline-stale")
  await press(ana.getByRole("button", { name: /^Retry/ }))
  await expect(ana.locator("#outline-stale")).toHaveCount(0)
  await ana.unrouteAll({ behavior: "wait" })
  await expect(first.getByRole("button", { name: /^Open How rocks form/ }).or(first.getByRole("link", { name: /in a new window$/ })).first()).toBeVisible()
})

test("on a phone every control of a disabled person's window shows, unobscured", async () => {
  const beaID = ((await json(await staff.get("/api/people"), 200)) as { id: number; email: string }[]).find((x) => x.email === "bea@example.com")!.id
  await json(await staff.post(`/api/people/${beaID}`, { data: { isAdmin: false, isInstructor: false, disabled: true } }), 200)
  await boss.setViewportSize({ width: 390, height: 844 })
  await openPerson(boss, "bea@example.com")
  const role = boss.getByLabel("Role of bea@example.com")
  await role.focus()
  for (let i = 0; i < 4; i++) {
    const seen = await boss.evaluate(() => {
      const e = document.activeElement as HTMLElement
      const r = e.getBoundingClientRect()
      const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)
      const row = e.closest("dialog")
      return { inRow: !!row?.textContent?.includes("bea@example.com"), shown: !!hit && (hit === e || e.contains(hit)), inView: r.left >= 0 && r.right <= innerWidth, label: e.getAttribute("aria-label") ?? e.textContent }
    })
    if (!seen.inRow) break
    expect(seen, `focus ${i}`).toMatchObject({ shown: true, inView: true })
    await boss.keyboard.press("Tab")
  }
  await expect(boss.getByRole("button", { name: "Enable bea@example.com" })).toBeInViewport()
  await shots(boss, "people-phone")
  await boss.setViewportSize({ width: 1440, height: 900 })
})

test("a Candidate that reuses a key for another quiz shows each person's evidence of the version it measures", async () => {
  // v2 keeps the key final for a different quiz, Geometry.
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`
  const yml = readFileSync(`${dir}/course.yml`, "utf8")
  writeFileSync(`${dir}/course.yml`, yml.replace("title: Final quiz", "title: Geometry"))
  await inReview(staff, `courses/${slug}`)
  await boss.goto("/teach/courses")
  const drawer = boss.getByRole("main")
  await boss.getByRole("link", { name: "Recovery", exact: true }).click()
  await drawer.getByRole("list", { name: "Versions" }).getByRole("button", { name: "Open v2" }).click()
  await expect(drawer.getByText("tested and reviewed in the Forge")).toBeVisible()

  // ana's evidence from the Candidate: v1's standing, Final quiz and its score, and v1's Timeline; nothing of Geometry.
  await drawer.getByRole("link", { name: /^People/ }).click()
  await drawer.getByRole("region", { name: /^People taking Recovery/ }).getByRole("link", { name: /^ana/ }).click()
  const acts = drawer.getByRole("region", { name: "Activities" })
  await expect(acts.getByRole("heading", { name: "Activities, v1" })).toBeVisible()
  await expect(acts.getByRole("listitem").filter({ hasText: "Final quiz" })).toContainText(/best 100% in \d+ submissions?/)
  await expect(drawer.getByText("Their standing, activities and Timeline are of v1, the version they work on.")).toBeVisible()
  const tl = drawer.getByRole("region", { name: "Timeline" })
  await tl.locator("summary").click()
  await expect(tl.getByRole("heading", { name: "Timeline, v1" })).toBeVisible()
  await expect(tl.getByText("Final quiz").first()).toBeVisible()
  await expect(drawer.getByText("Geometry")).toHaveCount(0)
  await shots(boss, "trainee-measured-version")
  await boss.keyboard.press("Escape")
})

test("two publisher AUs of one title read apart by their place in a person's Activities and Timeline", async () => {
  const dup = "rec-dup"
  const ddir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${dup}`
  mkdirSync(ddir, { recursive: true })
  copyFileSync(`${process.env.GUILDHALL_FIXTURES}/dup.zip`, `${ddir}/cmi5.zip`)
  await release(dup)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: dup, personIds: [anaID] } }), 201)
  for (const au of [0, 2]) await json(await ana.request.post(`/api/learn/courses/${dup}/aus/${au}/launch`, { data: { cookiesApart: true } }), 201)
  await boss.setViewportSize({ width: 390, height: 844 })
  await boss.goto("/teach/courses")
  await boss.getByRole("link", { name: "Rocks twice", exact: true }).click()
  const drawer = boss.getByRole("main")
  await drawer.getByRole("link", { name: /^People/ }).click()
  await drawer.getByRole("region", { name: /^People taking Rocks twice/ }).getByRole("link", { name: /^ana/ }).click()
  const acts = drawer.getByRole("region", { name: "Activities" })
  for (const n of [1, 3]) await expect(acts.getByText(`How rocks form (AU ${n})`, { exact: true })).toBeVisible()
  const tl = drawer.getByRole("region", { name: "Timeline" })
  await tl.locator("summary").click()
  for (const n of [1, 3]) await expect(tl.getByRole("listitem").filter({ hasText: "Launch" }).getByText(`How rocks form (AU ${n})`, { exact: true }).first()).toBeVisible()
  await expect(drawer.getByText("How rocks form", { exact: true })).toHaveCount(0)
  await shots(boss, "trainee-same-title-aus")
  await boss.setViewportSize({ width: 1440, height: 900 })
  await boss.keyboard.press("Escape")
})
