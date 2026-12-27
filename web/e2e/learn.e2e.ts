import type { AUOutcomes, Range } from "../src/api/types"
import { copyFileSync, mkdirSync, writeFileSync } from "node:fs"
import { chromium, expect, request, type APIRequestContext, type Browser, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { app, site, test } from "./server"
import { admin, approveAlone, failUntilRetry, publish, publishToAll } from "./staff"

// One outline and one Continue for every kind of AU: a Course of generated activities and a
// publisher's Course, through Home's Continue, a publisher's AU in a window of its own (status, a blocked window, a
// failed launch, return focus), a second session of the same registration, a Range Unit then a quiz, a replacement
// under a link, a page and its results, two grants of one Course, closed days and a removed Assignment.

const password = "learner password 1"
const pub = "learn-pub"
const acts = "learn-acts"
const mixed = "learn-mixed"
const swap = "learn-swap"
const reading = "learn-reading"

test.describe.configure({ mode: "serial" })
let browser: Browser
let staff: APIRequestContext
let cy: Page
let dee: Page
let fay: Page
let eve: Page
let gus: Page
let cyID = 0
let mixedLearner = 0
let pubAssignment = 0
let today = ""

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

async function json(r: Awaited<ReturnType<APIRequestContext["get"]>>, status: number) {
  const body = await r.text()
  expect(r.status(), body).toBe(status)
  return body ? JSON.parse(body) : undefined
}

const day = (n: number) => {
  const d = new Date(today + "T12:00:00Z")
  d.setUTCDate(d.getUTCDate() + n)
  return d.toISOString().slice(0, 10)
}

async function person(email: string): Promise<[Page, number]> {
  const invite = await json(await staff.post("/api/invites", { data: { list: email } }), 201)
  const ctx = await request.newContext({ baseURL: app })
  await json(await ctx.post("/api/invite/accept", { data: { token: invite.people[0].url.split("#")[1], password } }), 200)
  const id = ((await json(await staff.get("/api/people"), 200)) as { id: number; email: string }[]).find((p) => p.email === email)!.id
  const page = await (await browser.newContext({ baseURL: app, storageState: await ctx.storageState() })).newPage()
  return [page, id]
}

/** A release of a Course that everyone who has not passed goes on with. */
const releaseToAll = (slug: string) => publishToAll(staff, `courses/${slug}`)

function usePublisherZip(version: string) {
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${pub}`
  mkdirSync(dir, { recursive: true })
  copyFileSync(`${process.env.GUILDHALL_FIXTURES}/${version}.zip`, `${dir}/cmi5.zip`)
}

test.beforeAll(async () => {
  browser = await chromium.launch()
  staff = await request.newContext({ baseURL: app })
  await json(await staff.post("/api/setup", { data: { token: process.env.GUILDHALL_SETUP_TOKEN, ...admin } }), 201)
  await json(await staff.post("/api/login", { data: admin }), 200)
  await approveAlone(staff)
  today = (await json(await staff.get("/api/home"), 200)).today
  let deeID = 0, fayID = 0, gusID = 0
  ;[cy, cyID] = await person("cy@example.com")
  ;[dee, deeID] = await person("dee@example.com")
  ;[fay, fayID] = await person("fay@example.com")
  ;[eve, mixedLearner] = await person("eve@example.com")
  ;[gus, gusID] = await person("gus@example.com")
  usePublisherZip("v1")
  await releaseToAll(pub)
  pubAssignment = (await json(await staff.post("/api/assignments", { data: { kind: "course", slug: pub, personIds: [cyID] } }), 201)).id
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: pub, personIds: [fayID] } }), 201)
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${acts}`
  mkdirSync(dir, { recursive: true })
  writeFileSync(`${dir}/course.yml`, `title: Learn by doing
description: A knowledge check and a quiz, no Range.
units:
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
  await releaseToAll(acts)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: acts, personIds: [cyID], opensOn: today, closesOn: today } }), 201)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: acts, personIds: [deeID], opensOn: day(-3), closesOn: day(-1) } }), 201)
  writeCourse(swap, swapV1)
  await releaseToAll(swap)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: swap, personIds: [gusID] } }), 201)
})

const swapV1 = `title: Swapped
units:
  - kind: quiz
    key: first
    title: First quiz
    move_on: Passed
    pass_mark: 1
    questions:
      - {key: q, prompt: "Pick a", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
`

function writeCourse(slug: string, yml: string, files: Record<string, string> = {}) {
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`
  mkdirSync(dir, { recursive: true })
  writeFileSync(`${dir}/course.yml`, yml)
  for (const [name, text] of Object.entries(files)) writeFileSync(`${dir}/${name}`, text)
}

// What an AU's own page does in cmi5 through its host, in the AU's window: read its LaunchData, then send verbs and
// state as the steps say. It returns the registration and what each step answered.
async function speak(au: Page, steps: ({ verb: string; result?: object; moveOn?: boolean } | { put: string } | { get: true })[]) {
  return au.evaluate(async (steps) => {
    const q = new URLSearchParams(location.search)
    const tok = (await (await fetch(q.get("fetch")!, { method: "POST" })).json())["auth-token"]
    const ep = q.get("endpoint")!, actor = q.get("actor")!, reg = q.get("registration")!, act = q.get("activityId")!
    const H = { "X-Experience-API-Version": "1.0.3", Authorization: "Basic " + tok }
    const state = (id: string) => `${ep}/activities/state?` + new URLSearchParams({ stateId: id, activityId: act, agent: actor, registration: reg })
    const ld = await (await fetch(state("LMS.LaunchData"), { headers: H })).json()
    await fetch(`${ep}/agents/profile?` + new URLSearchParams({ profileId: "cmi5LearnerPreferences", agent: actor }), { headers: H }) // read before any statement, as cmi5 asks
    const out: unknown[] = []
    for (const s of steps) {
      if ("put" in s) {
        const r = await fetch(state("bookmark"), { method: "PUT", headers: { ...H, "Content-Type": "application/json", "If-None-Match": "*" }, body: s.put })
        out.push(r.ok ? r.status : `${r.status} ${await r.text()}`)
      } else if ("get" in s) {
        out.push(await (await fetch(state("bookmark"), { headers: H })).text())
      } else {
        const context = JSON.parse(JSON.stringify(ld.contextTemplate))
        context.registration = reg
        context.contextActivities = { ...context.contextActivities, category: [{ id: "https://w3id.org/xapi/cmi5/context/categories/cmi5" }, ...(s.moveOn ? [{ id: "https://w3id.org/xapi/cmi5/context/categories/moveon" }] : [])] }
        if (s.moveOn && ld.masteryScore !== undefined) context.extensions = { ...context.extensions, "https://w3id.org/xapi/cmi5/context/extensions/masteryscore": ld.masteryScore }
        const st = { id: crypto.randomUUID(), actor: JSON.parse(actor), verb: { id: s.verb }, object: { id: act }, timestamp: new Date().toISOString(), context, ...(s.result ? { result: s.result } : {}) }
        const r = await fetch(`${ep}/statements?statementId=${st.id}`, { method: "PUT", headers: { ...H, "Content-Type": "application/json" }, body: JSON.stringify(st) })
        out.push(r.ok ? r.status : `${r.status} ${await r.text()}`)
      }
    }
    return { reg, out }
  }, steps)
}
const verbs = { initialized: "http://adlnet.gov/expapi/verbs/initialized", completed: "http://adlnet.gov/expapi/verbs/completed", passed: "http://adlnet.gov/expapi/verbs/passed", terminated: "http://adlnet.gov/expapi/verbs/terminated" }
// kali-desktop approved, with its Dependencies installed, as an Admin would leave it (catalog.e2e.ts does it in the
// browser; here it is only the precondition of the mixed Course).
async function approvedKali() {
  const approved = async () => ((await json(await staff.get("/api/designs"), 200)) as { slug: string }[]).some((b) => b.slug === "kali-desktop")
  await publish(staff, "blueprints/kali-desktop", "E")
  expect(await approved()).toBe(true)
}

test.afterAll(async () => { await browser?.close() })

/** Home's one next step: Start before anything is done, Continue after, and Go to for a publisher's own window. */
const GO = /^(Start|Continue|Go to)\b/
const outlineOf = (p: Page, block = "Intro") => p.getByRole("list", { name: `Outline: ${block}`, exact: true })
const rowOf = (p: Page, title: string) => p.getByRole("listitem").filter({ has: p.getByRole("heading", { name: title, exact: true }) })
const nextOf = (p: Page) => p.getByRole("region", { name: "Your progress and what to do next" })
const launchMode = (p: Page) => p.waitForRequest((r) => /\/aus\/\d+\/launch$/.test(r.url())).then((r) => (r.postDataJSON() as { mode: string; version: number; unit: string }))

test("Home's Continue and the Course page offer the same next activity, which resumes where it was left", async () => {
  await cy.goto("/")
  const next = cy.getByRole("region", { name: "Your progress and what to do next" })
  // Nothing worked on yet: the eyebrow says what is next, as its button says Start.
  await expect(next.getByText("Up next · Learn by doing")).toBeVisible()
  await expect(next.getByText("Practice", { exact: true })).toBeVisible()
  // One entry per Course on Home, each with its one Open.
  const assigned = cy.getByRole("region", { name: "Assigned to you" }).or(cy.locator("section[aria-labelledby='assigned-title']"))
  await expect(assigned.getByRole("link", { name: "Open Learn by doing" })).toHaveCount(1)
  await shots(cy, "home-continue-activity")
  const href = await next.getByRole("link", { name: GO }).getAttribute("href")
  await cy.goto(`/courses/${acts}`)
  const cta = cy.getByRole("link", { name: /^Start Course: Practice/ })
  await expect(cta).toHaveAttribute("href", href!)
  const outline = cy.getByRole("list", { name: "Outline" })
  await expect(outline.locator("li[aria-current='step']")).toContainText("Practice")
  await expect(outline.getByRole("listitem")).toHaveCount(2)
  await expect(cy.getByText("2 required Units")).toBeVisible()
  await expect(cy.getByText(/^Course preview/)).toBeVisible()
  // No Range: no Rank or XP anywhere on the page.
  await expect(cy.locator(".xpt")).toHaveCount(0)
  await checkAll(cy, "Course page of activities")
  await shots(cy, "course-outline-activities")
  // The same as a path, whose stops are links; the browser remembers which of the two the person likes.
  const as = cy.getByRole("group", { name: "Show as" })
  await as.getByRole("button", { name: "Path" }).click()
  const way = cy.getByRole("group", { name: "Outline", exact: true })
  await expect(way.getByRole("link", { name: /^\d of 2: / })).toHaveCount(2)
  await expect(way.getByRole("link", { name: /^1 of 2: Practice/ })).toHaveAttribute("aria-current", "step")
  await expect(way.getByRole("link", { name: /^1 of 2: Practice/ })).toHaveAttribute("href", href!)
  await checkAll(cy, "Course page as a path")
  await shots(cy, "course-path")
  await cy.reload()
  await expect(way).toBeVisible()
  await as.getByRole("button", { name: "List" }).click()
  await expect(outline.getByRole("listitem")).toHaveCount(2)

  // The knowledge check done, the quiz opened and an answer saved, then back Home: Continue resumes the quiz, with
  // the saved answer, in a fresh session of the same registration.
  await cta.click()
  await expect(cy.getByRole("heading", { level: 1, name: "Practice" })).toBeVisible()
  const q = cy.getByRole("group", { name: /Which letter lets the owner run a file/ })
  await q.getByLabel("x", { exact: true }).check()
  await q.getByRole("button", { name: /Check answer/ }).click()
  await expect(cy.getByRole("list", { name: "At a glance" }).getByText("Finished")).toBeVisible()
  await cy.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last().click()
  await expect(cy.getByRole("list", { name: "Outline" }).locator("li[aria-current='step']")).toContainText("Final quiz")
  await cy.getByRole("link", { name: /^Continue: Final quiz/ }).click()
  await cy.getByRole("group", { name: /Pick a/ }).getByLabel("A", { exact: true }).check()
  await cy.getByRole("button", { name: "Save for later" }).click()
  await expect(cy.getByRole("status").filter({ hasText: "Saved." })).toBeVisible()
  await cy.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last().click()
  await cy.goto("/")
  await expect(next.getByText("Final quiz", { exact: true })).toBeVisible()
  await next.getByRole("link", { name: GO }).click()
  await expect(cy.getByRole("heading", { level: 1, name: "Final quiz" })).toBeVisible()
  await expect(cy.getByRole("group", { name: /Pick a/ }).getByLabel("A", { exact: true })).toBeChecked()
  await cy.getByRole("button", { name: "Submit answers" }).click()
  await expect(cy.getByRole("status").filter({ hasText: "You scored 100%" })).toBeVisible()
  await cy.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last().click()
  // Passed: the hero offers a read-only Review of the first unit, never a writable session.
  const review = cy.getByRole("link", { name: /^Review: Practice/ })
  await expect(review).toHaveAttribute("href", new RegExp(`/courses/${acts}/practice\\?mode=Review&v=\\d+$`))
})

test("a publisher's AU keeps its bookmark into a second session through Home, and once done Continue moves on", async () => {
  await fay.goto("/")
  await expect(nextOf(fay).getByText("How rocks form", { exact: true })).toBeVisible()
  const go = nextOf(fay).getByRole("link", { name: GO })
  await expect(go).toHaveAttribute("href", new RegExp(`^/courses/${pub}\\?v=\\d+&unit=[^#]+#au-0$`))
  await go.click()
  const open = rowOf(fay, "How rocks form").getByRole("button", { name: /^Open How rocks form/ })
  await expect(open).toBeFocused()
  let popup = fay.context().waitForEvent("page")
  await open.click()
  let au = await popup
  await expect(au.getByRole("heading", { name: "Lesson one v1" })).toBeVisible()
  const one = await speak(au, [{ verb: verbs.initialized }, { put: '{"page":3}' }, { verb: verbs.terminated, result: { duration: "PT1M" } }])
  expect(one.out).toEqual([204, 204, 204])
  await au.close()
  const signedIn = await fay.context().storageState()
  await fay.context().close()

  // Another browser, the same person: Home leads back to the AU, whose new session reads the bookmark it left.
  fay = await (await browser.newContext({ baseURL: app, storageState: signedIn })).newPage()
  await fay.goto("/")
  await expect(nextOf(fay).getByText("How rocks form", { exact: true })).toBeVisible()
  await nextOf(fay).getByRole("link", { name: GO }).click()
  popup = fay.context().waitForEvent("page")
  await rowOf(fay, "How rocks form").getByRole("button", { name: /^Open How rocks form/ }).click()
  au = await popup
  await expect(au.getByRole("heading", { name: "Lesson one v1" })).toBeVisible()
  const two = await speak(au, [{ get: true }, { verb: verbs.initialized }, { verb: verbs.completed, moveOn: true, result: { completion: true, duration: "PT2M" } }, { verb: verbs.terminated, result: { duration: "PT2M" } }])
  expect(two).toEqual({ reg: one.reg, out: ['{"page":3}', 204, 204, 204] })
  await au.close()
  // It counts at once: Continue goes on to the next AU in order, and the outline shows the first as met.
  await fay.goto("/")
  await expect(nextOf(fay).getByText("Quiz", { exact: true })).toBeVisible()
  await expect(nextOf(fay).getByRole("link", { name: GO })).toHaveAttribute("href", new RegExp(`^/courses/${pub}\\?v=\\d+&unit=[^#]+quiz#au-1$`))
  await nextOf(fay).getByRole("link", { name: GO }).click()
  await expect(rowOf(fay, "Quiz").getByRole("button", { name: /^Open Quiz/ })).toBeFocused()
  await expect(rowOf(fay, "How rocks form").getByText("Done", { exact: true })).toBeVisible()
  // The package's last AU passed: the Course is finished at once, with only Guildhall and its database running.
  popup = fay.context().waitForEvent("page")
  await rowOf(fay, "Quiz").getByRole("button", { name: /^Open Quiz/ }).click()
  au = await popup
  await au.waitForURL(/\/content\/quiz/)
  const last = await speak(au, [{ verb: verbs.initialized }, { verb: verbs.passed, moveOn: true, result: { success: true, score: { scaled: 1 }, duration: "PT1M" } }, { verb: verbs.terminated, result: { duration: "PT1M" } }])
  expect(last).toEqual({ reg: one.reg, out: [204, 204, 204] })
  await au.close()
  await fay.goto(`/courses/${pub}`)
  await expect(rowOf(fay, "Quiz").getByText("Done", { exact: true })).toBeVisible()
  await expect(fay.getByRole("link", { name: /^Review: How rocks form/ })).toBeVisible()
  expect((await json(await fay.request.get(`/api/learn/courses/${pub}`), 200)).passedAt).toBeTruthy()
})

test("a page read and a Range Unit passed lead on to the quiz, which resumes in a second session and finishes the Course", async () => {
  test.setTimeout(120_000)
  await approvedKali()
  writeCourse(mixed, `title: Flag then quiz
description: A page, a Range Unit, then a quiz.
units:
  - {kind: page, key: intro, title: Read first, page: intro.md}
  - key: one
    title: Find the flag
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
  - kind: quiz
    key: final
    title: Closing quiz
    move_on: Passed
    pass_mark: 1
    questions:
      - {key: q, prompt: "Pick b", choices: [{key: a, text: A}, {key: b, text: B}], answer: b}
`, { "intro.md": "Read this.\n", "one.md": "Find it.\n" })
  await releaseToAll(mixed)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: mixed, personIds: [mixedLearner] } }), 201)
  await eve.goto("/")
  await expect(nextOf(eve).getByText("Read first", { exact: true })).toBeVisible()
  await nextOf(eve).getByRole("link", { name: GO }).click()
  await eve.getByRole("button", { name: "Mark as read" }).click()
  await expect(eve.getByRole("heading", { level: 1, name: "Find the flag" })).toBeVisible()
  await eve.goto("/")
  await expect(nextOf(eve).getByText("Find the flag", { exact: true })).toBeVisible()
  await nextOf(eve).getByRole("link", { name: GO }).click()
  await eve.getByRole("button", { name: "Launch Range" }).click()
  const range = eve.getByRole("region", { name: /Kali desktop/ })
  await expect(range.getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })
  const checks = eve.getByRole("region", { name: "Checks" })
  await checks.getByLabel(/The answer/).fill("abc")
  await checks.getByRole("button", { name: "Submit" }).click()
  await expect(checks.getByText(/^Range Unit passed\./)).toBeVisible({ timeout: 15_000 })
  const upNext = eve.getByRole("main").getByRole("link", { name: "Next: Closing quiz" }).last()
  await expect(upNext).toHaveAttribute("href", new RegExp(`^/courses/${mixed}/final\\?v=\\d+$`))
  await upNext.click()
  await expect(eve.getByRole("heading", { level: 1, name: "Closing quiz" })).toBeVisible()
  await eve.getByRole("group", { name: /Pick b/ }).getByLabel("B", { exact: true }).check()
  await eve.getByRole("button", { name: "Save for later" }).click()
  await expect(eve.getByRole("status").filter({ hasText: "Saved." })).toBeVisible()
  const signedIn = await eve.context().storageState()
  await eve.goto(`/courses/${mixed}/one`)
  await range.getByRole("button", { name: "Destroy" }).click()
  await eve.getByRole("dialog", { name: "Destroy this Range?" }).getByRole("button", { name: "Destroy" }).click()
  await expect(range).toBeHidden({ timeout: 15_000 })
  await eve.context().close()

  eve = await (await browser.newContext({ baseURL: app, storageState: signedIn })).newPage()
  await eve.goto("/")
  await expect(nextOf(eve).getByText("Closing quiz", { exact: true })).toBeVisible()
  await nextOf(eve).getByRole("link", { name: GO }).click()
  await expect(eve.getByRole("heading", { level: 1, name: "Closing quiz" })).toBeVisible()
  await expect(eve.getByRole("group", { name: /Pick b/ }).getByLabel("B", { exact: true })).toBeChecked()
  await eve.getByRole("button", { name: "Submit answers" }).click()
  await expect(eve.getByRole("status").filter({ hasText: "You scored 100%" })).toBeVisible()
  // A page, a Range Unit and a quiz: the Course is passed at once, with only Guildhall and its database running.
  expect((await json(await eve.request.get(`/api/learn/courses/${mixed}`), 200)).passedAt).toBeTruthy()
  await eve.goto(`/courses/${mixed}`)
  await expect(eve.getByText("Passed", { exact: true }).first()).toBeVisible()
})

test("a Continue left open across a replacement opens nothing, until the learner picks from the new outline", async () => {
  // Home keeps what it read before the replacement, as a tab left open does.
  let home: unknown
  await gus.route("**/api/home", async (r) => {
    if (!home) home = await (await r.fetch()).json()
    await r.fulfill({ json: home })
  })
  await gus.goto("/")
  const go = nextOf(gus).getByRole("link", { name: GO })
  await expect(nextOf(gus).getByText("First quiz", { exact: true })).toBeVisible()
  await expect(go).toHaveAttribute("href", new RegExp(`^/courses/${swap}/first\\?v=\\d+$`))
  writeCourse(swap, swapV1.replace("units:\n", `units:
  - kind: knowledge_check
    key: warmup
    title: Warm-up
    questions:
      - key: w
        prompt: Pick y
        choices:
          - {key: y, text: Y, feedback: "Yes."}
          - {key: n, text: N, feedback: "No."}
        answer: y
`))
  await releaseToAll(swap)
  const posts: string[] = []
  gus.on("request", (r) => { if (r.method() === "POST" && r.url().includes("/api/learn/")) posts.push(r.url()) })
  await go.click()
  await expect(gus.getByRole("alert")).toContainText("This Course changed since the link you followed was made, so nothing was opened.")
  await gus.unrouteAll({ behavior: "wait" })
  await gus.getByRole("link", { name: /^Read Swapped again/ }).click()
  const outline = gus.getByRole("list", { name: "Outline" })
  await expect(outline.getByRole("listitem").first()).toContainText("Warm-up")
  expect(posts).toEqual([])
  const sent = launchMode(gus)
  await rowOf(gus, "Warm-up").getByRole("link", { name: "Warm-up", exact: true }).click()
  expect(await sent).toMatchObject({ mode: "Normal", unit: "warmup" })
  await expect(gus.getByRole("heading", { level: 1, name: "Warm-up" })).toBeVisible()
})

test("a publisher's AU opens in a window of its own, says so, and focus comes back once", async () => {
  await cy.goto(`/courses/${pub}`)
  await expect(cy.getByRole("heading", { level: 3, name: "Intro", exact: true })).toBeVisible()
  await expect(outlineOf(cy, "Intro / Deeper").getByRole("heading", { name: "Quiz", exact: true })).toBeVisible()
  const first = rowOf(cy, "How rocks form")
  await expect(first).toHaveAttribute("aria-current", "step")
  await expect(first.locator(".xpt")).toHaveCount(0)
  await checkAll(cy, "publisher Course outline")
  await shots(cy, "course-outline-publisher")
  await cy.getByRole("link", { name: /^Start Course: How rocks form/ }).click()
  const open = first.getByRole("button", { name: /^Open How rocks form/ })
  await expect(open).toBeFocused()
  const popup = cy.context().waitForEvent("page")
  const sent = launchMode(cy)
  await open.click()
  expect(await sent).toMatchObject({ mode: "Normal", unit: "https://publisher.example/geology/au/how" })
  const au = await popup
  await expect(au.getByRole("heading", { name: "Lesson one v1" })).toBeVisible()
  expect(await au.evaluate(() => window.opener)).toBeNull()
  expect(au.url()).toContain(`${site}/`)
  await expect(first.getByRole("status")).toContainText("Opened in a new window")
  // Back on Guildhall's page: the Course is read again and focus returns to Open, once.
  const reread = cy.waitForRequest((r) => r.url().endsWith(`/api/learn/courses/${pub}`))
  await au.close()
  await cy.bringToFront()
  await cy.evaluate(() => window.dispatchEvent(new Event("focus")))
  await reread
  await expect(open).toBeFocused()
  await expect(first.getByRole("status")).toContainText("Back from How rocks form")
  const quizOpen = rowOf(cy, "Quiz").getByRole("button", { name: /^Open Quiz/ })
  await quizOpen.focus()
  await cy.evaluate(() => window.dispatchEvent(new Event("focus")))
  await expect(quizOpen).toBeFocused()
})

test("only the launch the page follows offers a fallback, and Try again keeps its mode", async () => {
  const first = rowOf(cy, "How rocks form"), quiz = rowOf(cy, "Quiz")
  await cy.evaluate(() => { window.open = () => null })
  await first.getByRole("button", { name: /^Open How rocks form/ }).click()
  const link = first.getByRole("link", { name: "Open How rocks form in a new window" })
  await expect(link).toHaveAttribute("rel", "noopener noreferrer")
  await shots(cy, "course-outline-window-blocked")
  await quiz.getByRole("button", { name: /^Open Quiz/ }).click()
  await expect(quiz.getByRole("link", { name: "Open Quiz in a new window" })).toBeVisible()
  await expect(link).toHaveCount(0)
  const popup = cy.context().waitForEvent("page")
  await quiz.getByRole("link", { name: "Open Quiz in a new window" }).click()
  await (await popup).close()

  await cy.route("**/aus/0/launch", (r) => r.fulfill({ status: 503, json: { error: "Guildhall did not answer. Try again in a moment.", launch: 0 } }), { times: 1 })
  await first.getByRole("button", { name: /^Open How rocks form/ }).click()
  await expect(first.getByRole("alert")).toContainText("Guildhall did not answer.")
  const sent = launchMode(cy)
  await first.getByRole("button", { name: /^Try again How rocks form/ }).click()
  expect((await sent).mode).toBe("Normal")
  await expect(first.getByRole("link", { name: "Open How rocks form in a new window" })).toBeVisible()
})

test("Review is read-only throughout: from the hero, the row, and its Try again", async () => {
  // The Course as it reads once its AUs are done and it is passed.
  await cy.route(`**/api/learn/courses/${pub}`, async (r) => {
    const c = await (await r.fetch()).json()
    c.passedAt = new Date().toISOString()
    for (const u of c.units) if (u.satisfied !== undefined) u.satisfied = true
    delete c.next
    await r.fulfill({ json: c })
  })
  await cy.goto(`/courses/${pub}`)
  await cy.evaluate(() => { window.open = () => null })
  const first = rowOf(cy, "How rocks form")
  const hero = cy.getByRole("link", { name: /^Review: How rocks form/ })
  await expect(hero).toHaveAttribute("href", new RegExp(`^/courses/${pub}\\?v=\\d+&unit=https%3A%2F%2Fpublisher\\.example%2Fgeology%2Fau%2Fhow#au-0-review$`))
  await hero.click()
  const review = first.getByRole("button", { name: /^Review How rocks form/ })
  await expect(review).toBeFocused()
  let sent = launchMode(cy)
  await review.click()
  expect((await sent).mode).toBe("Review")
  await expect(first.getByRole("link", { name: "Open Review of How rocks form in a new window" })).toBeVisible()
  await cy.route("**/aus/0/launch", (r) => r.fulfill({ status: 503, json: { error: "Guildhall did not answer. Try again in a moment.", launch: 0 } }), { times: 1 })
  await review.click()
  await expect(first.getByRole("alert")).toBeVisible()
  sent = launchMode(cy)
  await first.getByRole("button", { name: /^Try again Review of How rocks form/ }).click()
  expect((await sent).mode).toBe("Review")
  await expect(first.getByRole("link", { name: "Open Review of How rocks form in a new window" })).toBeVisible()
  await cy.unrouteAll({ behavior: "wait" })
})

test("a returned AU's results read apart", async () => {
  await cy.route(`**/api/learn/courses/${pub}/outcomes`, async (r) => {
    const { version } = await (await r.fetch()).json()
    await r.fulfill({ json: { version, aus: [{ au: 1, key: "https://publisher.example/geology/au/quiz", completed: true, passed: false, score: 0.4 }] } satisfies AUOutcomes })
  })
  await cy.goto(`/courses/${pub}`)
  const quiz = rowOf(cy, "Quiz")
  // The row says where it stands; what the AU reported is one click away.
  await expect(quiz.getByText("Started")).toBeVisible()
  await quiz.getByText("What it reported").click()
  await expect(quiz.getByRole("list", { name: "Its results" })).toHaveText(["Completed", "Failed", "Score 40%"].join(""))
  await expect(quiz.getByText("Started")).toBeVisible()
  await shots(cy, "course-outline-results")
  await cy.unrouteAll({ behavior: "wait" })
})

test("a page left open on an earlier version launches nothing else, then the fresh outline does", async () => {
  usePublisherZip("v2")
  await releaseToAll(pub)
  // The tab keeps the v2 outline it read, whatever reads it makes in the background, until the click.
  let stale: unknown
  await cy.route(`**/api/learn/courses/${pub}`, async (r) => {
    if (!stale) stale = await (await r.fetch()).json()
    await r.fulfill({ json: stale })
  })
  await cy.goto(`/courses/${pub}`)
  await cy.evaluate(() => { window.open = () => null })
  const first = rowOf(cy, "How rocks form")
  await expect(first).toBeVisible()
  usePublisherZip("v3")
  await releaseToAll(pub)
  await cy.unrouteAll({ behavior: "wait" })
  const answer = cy.waitForResponse((r) => /\/aus\/0\/launch$/.test(r.url()))
  await first.getByRole("button", { name: /^Open How rocks form/ }).click()
  expect((await answer).status()).toBe(409)
  await expect(cy.getByRole("alert")).toContainText("This Course changed since the page was opened")
  const fresh = rowOf(cy, "Where rocks come from")
  await expect(fresh).toBeVisible()
  await expect(rowOf(cy, "How rocks form")).toHaveCount(0)
  await fresh.getByRole("button", { name: /^Open Where rocks come from/ }).click()
  const popup = cy.context().waitForEvent("page")
  await fresh.getByRole("link", { name: "Open Where rocks come from in a new window" }).click()
  const au = await popup
  await expect(au.getByRole("heading", { name: "Lesson one v3" })).toBeVisible()
  await au.close()
  // One card, the publisher's activities counted on it.
  await cy.goto("/courses")
  const card = cy.getByRole("list", { name: "Courses" }).getByRole("link", { name: /Introduction to Geology/ })
  await expect(card).toHaveCount(1)
  await expect(card).toContainText("3 activities")
  await shots(cy, "courses-publisher-card")
})

test("results and a fallback of an earlier version stay with it when the outline is read again", async () => {
  // Read on v3; the results read is held until v4, with another AU first, is on the page.
  const v3 = await json(await cy.request.get(`/api/learn/courses/${pub}`), 200)
  let release = () => {}
  const held = new Promise<void>((r) => { release = r })
  await cy.route(`**/api/learn/courses/${pub}/outcomes`, async (r) => {
    await held
    await r.fulfill({ json: { version: v3.id, aus: [{ au: 0, key: "https://publisher.example/geology/au/origin", completed: true, passed: true, score: 0.9 }] } satisfies AUOutcomes })
  })
  await cy.goto(`/courses/${pub}`)
  await cy.evaluate(() => { window.open = () => null })
  const old = rowOf(cy, "Where rocks come from")
  await old.getByRole("button", { name: /^Open Where rocks come from/ }).click()
  await expect(old.getByRole("link", { name: "Open Where rocks come from in a new window" })).toBeVisible()
  usePublisherZip("v4")
  await releaseToAll(pub)
  await cy.evaluate(() => window.dispatchEvent(new Event("visibilitychange"))) // as a return to the tab reads again
  const fresh = rowOf(cy, "How rocks form")
  await expect(fresh).toBeVisible()
  const answered = cy.waitForResponse((r) => r.url().endsWith("/outcomes"))
  release()
  await answered
  await cy.evaluate(() => window.dispatchEvent(new Event("focus")))
  await expect(cy.getByRole("link", { name: /in a new window$/ })).toHaveCount(0)
  await expect(cy.getByRole("list", { name: "Its results" })).toHaveCount(0)
  await expect(fresh.getByRole("button", { name: /^Open How rocks form/ })).not.toBeFocused()
  await expect(fresh.getByRole("status")).toHaveText("")
  await cy.unrouteAll({ behavior: "wait" })
})

test("closed days: every unit says why, and nothing is offered", async () => {
  await dee.goto(`/courses/${acts}`)
  const outline = dee.getByRole("list", { name: "Outline" })
  await expect(outline.getByRole("listitem")).toHaveCount(2)
  await expect(outline.getByRole("button")).toHaveCount(0)
  await expect(outline.getByRole("link")).toHaveCount(0)
  // Why is said once above the rows; each row says it briefly, tied to that note.
  await expect(dee.locator("#outline-blocked")).toContainText(/closed/i)
  await expect(outline.getByText("Not open now")).toHaveCount(2)
  await expect(outline.getByText("Not open now").first()).toHaveAttribute("aria-describedby", "outline-blocked")
  await expect(dee.getByRole("link", { name: /^(Start(?: Course)?|Continue):/ })).toHaveCount(0)
  await expect(dee.getByRole("button", { name: "Save for later" })).toHaveCount(0)
  await checkAll(dee, "Course page on closed days")
  await shots(dee, "course-outline-closed")
  await dee.goto("/")
  await expect(dee.getByRole("region", { name: "Your progress and what to do next" }).getByText("Nothing to pick up")).toBeVisible()
})

test("a removed Assignment takes the Course away, from Continue and from Assigned", async () => {
  await cy.goto("/")
  const next = cy.getByRole("region", { name: "Your progress and what to do next" })
  const assigned = cy.locator("section[aria-labelledby='assigned-title']")
  await expect(next).toContainText("Introduction to Geology")
  await expect(assigned.getByRole("link", { name: "Open Introduction to Geology" })).toHaveCount(1)
  await json(await staff.post(`/api/assignments/${pubAssignment}/delete`), 204)
  await cy.goto(`/courses/${pub}`)
  await expect(cy.getByRole("alert")).toContainText("There is no such Course, or it is not open to you.")
  await expect(cy.getByRole("alert").getByRole("link", { name: "Open Ranges" })).toBeVisible()
  const gone = await cy.getByRole("alert").innerText()
  await expect(cy.getByRole("list", { name: /^Outline/ })).toHaveCount(0)
  await cy.goto("/courses/never-was/one") // and one that never was says the same
  await expect(cy.getByRole("alert")).toHaveText(gone.replace(/\s+/g, " "))
  // A Range of a Course that is closed to them opens on its own, and has no way to instructions that are gone.
  const held = { id: 77, blueprint: "Kali desktop", blueprintVersion: "1", owner: (await json(await cy.request.get("/api/me"), 200)).email, number: 7, state: "deployed", error: "", createdAt: new Date().toISOString(), since: new Date().toISOString(),
    extended: false, warning: false, course: pub, unit: "one", courseTitle: "Introduction to Geology", unitTitle: "Rocks", courseClosed: true } satisfies Range
  await cy.route("**/api/ranges", (r) => r.fulfill({ json: [held] }))
  await cy.route("**/api/ranges/77/*", (r) => r.fulfill({ status: 404, json: { error: "no such Range" } }))
  await cy.goto("/")
  await cy.getByRole("region", { name: "Your Ranges" }).getByRole("link", { name: "Open Range 7, Kali desktop for Rocks in Introduction to Geology" }).click()
  await expect(cy.getByRole("region", { name: /Kali desktop/ })).toBeVisible()
  await expect(cy.getByRole("link", { name: "open its instructions" })).toHaveCount(0)
  await cy.unrouteAll({ behavior: "wait" })
  await cy.goto("/")
  await expect(assigned.getByRole("link", { name: "Open Learn by doing" })).toHaveCount(0) // passed: nothing left to do
  await expect(next).not.toContainText("Introduction to Geology")
  await expect(assigned).not.toContainText("Introduction to Geology")
})

test("two grants of one Course show once on Home, and its Assignment lists every counted unit", async () => {
  writeCourse(reading, `title: Reading first
units:
  - page: plain.md
  - kind: page
    key: intro
    title: Intro
    page: intro.md
    move_on: Completed
  - kind: knowledge_check
    key: kc
    title: Check
    questions:
      - key: q
        prompt: Pick a
        answer: a
        choices:
          - {key: a, text: A, feedback: "Yes."}
          - {key: b, text: B, feedback: "No."}
`, { "plain.md": "# Plain\n", "intro.md": "# Intro\n" })
  await releaseToAll(reading)
  const readers = await json(await staff.post("/api/classes", { data: { name: "Readers" } }), 201)
  expect((await staff.post(`/api/classes/${readers.id}/learners`, { data: { personId: cyID, learns: true } })).ok()).toBe(true)
  const direct = await json(await staff.post("/api/assignments", { data: { kind: "course", slug: reading, personIds: [cyID], dueOn: day(5) } }), 201)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: reading, classIds: [readers.id], closesOn: day(9) } }), 201)

  await cy.goto("/")
  const row = cy.locator("section[aria-labelledby='assigned-title']").getByRole("listitem").filter({ hasText: "Reading first" })
  await expect(row).toHaveCount(1)
  await expect(row).toContainText("2 Assignments")
  await expect(row).toContainText("0/2 required done")
  await expect(row).toContainText("due in 5 days")
  await expect(row).toContainText("closes in 9 days")
  await expect(row.getByRole("link", { name: "Open Reading first" })).toHaveCount(1)
  await shots(cy, "home-two-assignments")

  const admin = await (await browser.newContext({ baseURL: app, storageState: await staff.storageState() })).newPage()
  await admin.goto(`/teach/assignments/${direct.id}`)
  const units = admin.getByRole("list", { name: "Units" })
  await expect(units.getByRole("listitem")).toHaveText(["IntroPage", "CheckKnowledge check"])
  await expect(admin.getByRole("columnheader", { name: "Range" })).toHaveCount(0)
  await expect(admin.getByRole("region", { name: "People on Reading first" })).toContainText("0/2")
  await checkAll(admin, "an Assignment of pages and a knowledge check")
  await admin.context().close()
})

test("a Range Unit whose Course read failed again launches nothing, from its page or its outline row", async () => {
  await eve.goto(`/courses/${mixed}`)
  const row = eve.getByRole("listitem").filter({ has: eve.getByRole("heading", { name: "Find the flag" }) })
  await expect(row).toBeVisible()
  let press = await failUntilRetry(eve, `**/api/learn/courses/${mixed}`)
  await eve.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(eve.locator("#outline-stale")).toBeVisible()
  await expect(row.getByText("Waiting for a fresh read")).toBeVisible()
  // Its page still reads, as evidence; its Launch waits for a fresh read.
  await row.getByRole("link", { name: "Find the flag", exact: true }).click()
  await expect(eve.getByRole("heading", { level: 1, name: "Find the flag" })).toBeVisible()
  await eve.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(eve.getByText(/Launch waits until the Course is read again/)).toBeVisible()
  await expect(eve.getByRole("button", { name: "Launch Range" })).toBeDisabled()
  await expect(eve.getByRole("button", { name: /^Retry/ }).first()).toBeEnabled() // that read has failed too
  await press(eve.getByRole("button", { name: /^Retry/ }).first())
  await expect(eve.getByText(/Launch waits until the Course is read again/)).toHaveCount(0)

  // The last-slot window open, with the quiz after it: the read fails, and neither its Launch nor Next to the quiz
  // launches anything until a read succeeds.
  const launches: string[] = []
  eve.on("request", (r) => { if (r.method() === "POST" && /\/(units\/[^/]+|aus\/\d+)\/launch$/.test(r.url())) launches.push(r.url()) })
  await eve.route("**/api/status", async (r) => {
    const s = await (await r.fetch()).json()
    await r.fulfill({ json: { ...s, usage: { ...s.usage, rangeLimit: 2, rangesUsed: 1 } } })
  })
  await eve.reload()
  await eve.getByRole("button", { name: "Launch Range" }).click()
  const ask = eve.getByRole("dialog", { name: "Use your last Range slot?" })
  await expect(ask).toBeVisible()
  press = await failUntilRetry(eve, `**/api/learn/courses/${mixed}`)
  await eve.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(eve.getByText(/Launch waits until the Course is read again/)).toBeVisible()
  await expect(ask).toHaveCount(0)
  const units = eve.getByRole("navigation", { name: "Outline" })
  await expect(units.getByText("Closing quiz")).toBeVisible()
  await expect(units.getByRole("link", { name: "Closing quiz" })).toHaveCount(0)
  await eve.waitForTimeout(500)
  expect(launches).toEqual([])
  await press(eve.getByRole("button", { name: /^Retry/ }).first())
  await expect(units.getByRole("link", { name: "Closing quiz" })).toBeVisible()
  await expect(eve.getByRole("button", { name: "Launch Range" })).toBeEnabled()
  await eve.unrouteAll({ behavior: "wait" })
})

test("nothing launches while Ludus does not answer, until it does", async () => {
  await eve.route("**/api/status", async (r) => {
    const s = await (await r.fetch()).json()
    await r.fulfill({ json: { ...s, ludusVersion: "" } })
  })
  await eve.goto(`/courses/${mixed}/one`)
  const launch = eve.getByRole("button", { name: "Launch Range" })
  await expect(eve.getByText("Ludus does not answer, so no Range can launch now.")).toBeVisible()
  await expect(launch).toBeDisabled()
  await eve.unrouteAll({ behavior: "wait" })
  await eve.getByRole("button", { name: "Check again" }).click()
  await expect(launch).toBeEnabled()
  // It goes away as they press Launch: the server refuses, and the page knows then.
  await eve.route("**/units/one/launch", (r) => r.fulfill({ status: 502, json: { error: "Ludus does not answer, so nothing was launched. Try again once it does" } }))
  await eve.route("**/api/status", async (r) => {
    const s = await (await r.fetch()).json()
    await r.fulfill({ json: { ...s, ludusVersion: "" } })
  })
  await launch.click()
  await expect(eve.getByRole("alert")).toContainText("nothing was launched")
  await expect(launch).toBeDisabled()
  await eve.unrouteAll({ behavior: "wait" })
})

test("a Range Unit's launch names the Range design it previewed, and a new Range design version closes the last-slot window", async () => {
  await eve.route("**/api/status", async (r) => {
    const s = await (await r.fetch()).json()
    await r.fulfill({ json: { ...s, usage: { ...s.usage, rangeLimit: 2, rangesUsed: 1 } } })
  })
  await eve.goto(`/courses/${mixed}/one`)
  await eve.getByRole("button", { name: "Launch Range" }).click()
  const ask = eve.getByRole("dialog", { name: "Use your last Range slot?" })
  await expect(ask).toBeVisible()
  // A compatible revision of the unit's Range design is approved while the window is open; the Course stays the same.
  let shown = 0
  await eve.route(`**/api/learn/courses/${mixed}`, async (r) => {
    const c = await (await r.fetch()).json()
    for (const u of c.units) if (u.blueprint) shown = u.blueprint.id += 1000
    await r.fulfill({ json: c })
  })
  await eve.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(ask).toHaveCount(0)
  // Launching again asks again, and names the Range design now shown.
  const posted: { version: number; blueprint: number }[] = []
  await eve.route("**/units/one/launch", async (r) => {
    posted.push(r.request().postDataJSON())
    await r.fulfill({ status: 409, json: { error: "This changed since you opened it.", code: "changed" } })
  })
  await eve.getByRole("button", { name: "Launch Range" }).click()
  await expect(ask).toBeVisible()
  await ask.getByRole("button", { name: "Launch" }).click()
  await expect.poll(() => posted).toHaveLength(1)
  expect(posted[0].blueprint).toBe(shown)
  await eve.unrouteAll({ behavior: "wait" })
})

test("a new version's Range Unit starts fresh, its earlier Attempts folded under Earlier versions", async () => {
  // fay passes v1's Find the flag, and not the Course, as eve did: a pass would keep her on v1. v2 keeps the unit and
  // Check keys.
  const fayID = ((await json(await staff.get("/api/people"), 200)) as { id: number; email: string }[]).find((p) => p.email === "fay@example.com")!.id
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug: mixed, personIds: [fayID] } }), 201)
  await fay.goto(`/courses/${mixed}/one`)
  await fay.getByRole("button", { name: "Launch Range" }).click()
  const range = fay.getByRole("region", { name: /Kali desktop/ })
  await expect(range.getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })
  await fay.getByRole("region", { name: "Checks" }).getByLabel(/The answer/).fill("abc")
  await fay.getByRole("region", { name: "Checks" }).getByRole("button", { name: "Submit" }).click()
  await expect(fay.getByRole("region", { name: "Checks" }).getByText(/^Range Unit passed\./)).toBeVisible({ timeout: 15_000 })
  await range.getByRole("button", { name: "Destroy" }).click()
  await fay.getByRole("dialog", { name: "Destroy this Range?" }).getByRole("button", { name: "Destroy" }).click()
  await expect(range).toBeHidden({ timeout: 15_000 })
  writeFileSync(`${process.env.GUILDHALL_CONTENT_DIR}/courses/${mixed}/one.md`, "Find it again.\n")
  await releaseToAll(mixed)
  await fay.goto(`/courses/${mixed}/one`)
  await expect(fay.getByRole("heading", { level: 1, name: "Find the flag" })).toBeVisible()
  const checks = fay.getByRole("region", { name: "Checks" })
  // Nothing of v1 marks v2's Checks or its status line, and Submit is not held by it.
  await expect(checks.getByLabel("Passed", { exact: true })).toHaveCount(0)
  await expect(checks.getByText(/^Last Attempt/)).toHaveCount(0)
  await expect(checks.getByRole("list", { name: "Attempts", exact: true })).toHaveCount(0)
  const earlier = checks.getByText("Earlier versions (1)", { exact: true })
  await expect(earlier).toBeVisible()
  const history = checks.getByRole("list", { name: "Attempts on earlier versions" })
  await expect(history).toBeHidden()
  await shots(fay, "unit-earlier-versions-closed")
  await earlier.click()
  await expect(history.getByRole("listitem")).toHaveCount(1)
  await expect(history.getByText("Passed", { exact: true })).toBeVisible()
  await expect(history.getByText("10 / 10 pts")).toBeVisible()
  await checkAll(fay, "a new version's Range Unit with its earlier Attempts")
  await shots(fay, "unit-earlier-versions-open")
})

/** Answers p's event stream: path reads as tag says, looked at every 200 ms. */
const saying = (p: Page, path: string, tag: () => string) => p.route("**/api/events?*", (r) =>
  r.fulfill({ contentType: "text/event-stream", body: `retry: 200\ndata: ${JSON.stringify({ path, tag: tag() })}\n\n` }))

test("an earlier version's Attempt still grading is followed until its grade shows", async () => {
  // v1's pass, as it read while its grade had not committed: the server says when the Course reads otherwise.
  let grading = true
  await saying(fay, `/api/learn/courses/${mixed}`, () => String(grading))
  await fay.route(`**/api/learn/courses/${mixed}`, async (r) => {
    const c = await (await r.fetch()).json()
    if (grading) for (const u of c.units) for (const a of u.earlierAttempts ?? []) delete a.gradedAt
    await r.fulfill({ json: c })
  })
  await fay.goto(`/courses/${mixed}/one`)
  const checks = fay.getByRole("region", { name: "Checks" })
  await checks.getByText("Earlier versions (1)", { exact: true }).click()
  const history = checks.getByRole("list", { name: "Attempts on earlier versions" })
  await expect(history.getByText("Grading", { exact: true })).toBeVisible()
  // Nothing of it holds the current Checks or Submit.
  await expect(checks.getByText(/^Last Attempt/)).toHaveCount(0)
  grading = false
  await expect(history.getByText("Passed", { exact: true })).toBeVisible()
  await fay.unrouteAll({ behavior: "wait" })
})

test("a reload with a current and an earlier Attempt grading follows the current one first", async () => {
  // V1's grade keeps retrying while v2's finishes, which frees Submit whatever v1's does.
  const current = 999999
  let done = false
  await saying(fay, `/api/learn/courses/${mixed}`, () => String(done))
  await fay.route(`**/api/learn/courses/${mixed}`, async (r) => {
    const c = await (await r.fetch()).json()
    for (const u of c.units) {
      if (u.key !== "one") continue
      const old = u.earlierAttempts[0]
      delete old.gradedAt
      const now = { ...old, id: current, courseId: c.id, createdAt: new Date().toISOString() }
      if (done) now.gradedAt = now.createdAt
      u.attempts = [now]
    }
    await r.fulfill({ json: c })
  })
  await fay.goto(`/courses/${mixed}/one`)
  const checks = fay.getByRole("region", { name: "Checks" })
  await expect(checks.getByRole("button", { name: "Grading..." })).toBeVisible()
  await checks.getByText("Earlier versions (1)", { exact: true }).click()
  const history = checks.getByRole("list", { name: "Attempts on earlier versions" })
  await expect(history.getByText("Grading", { exact: true })).toBeVisible()
  done = true
  await expect(checks.getByRole("list", { name: "Attempts", exact: true }).getByText("Passed", { exact: true })).toBeVisible()
  await expect(checks.getByRole("button", { name: "Grading..." })).toHaveCount(0)
  await expect(checks.getByRole("button", { name: "Submit" })).toBeVisible()
  await expect(history.getByText("Grading", { exact: true })).toBeVisible()
  await fay.unrouteAll({ behavior: "wait" })
})

test("a Range Unit whose Course is taken away while it is open keeps the answer, takes no Submit and leads to Ranges", async () => {
  await fay.goto(`/courses/${mixed}/one`)
  await fay.getByRole("button", { name: "Launch Range" }).click()
  await expect(fay.getByRole("region", { name: /Kali desktop/ }).getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })
  const checks = fay.getByRole("region", { name: "Checks" })
  await checks.getByLabel(/The answer/).fill("half an answer")
  await expect(checks.getByRole("button", { name: "Submit" })).toBeEnabled()
  const mine = ((await json(await staff.get("/api/assignments/page?search=fay@example.com"), 200)) as { items: { assignment: { id: number; slug: string } }[] }).items.map((x) => x.assignment).filter((a) => a.slug === mixed)
  for (const a of mine) await json(await staff.post(`/api/assignments/${a.id}/delete`), 204)
  await expect(fay.getByRole("alert").getByRole("link", { name: "Open Ranges" })).toBeVisible({ timeout: 10_000 })
  await expect(fay.getByRole("button", { name: /^Retry/ })).toHaveCount(0)
  await expect(checks.getByRole("button", { name: "Submit" })).toBeDisabled()
  await expect(checks.getByRole("status")).toContainText("no longer open to you")
  await expect(checks.getByLabel(/The answer/)).toHaveValue("half an answer")
  await checkAll(fay, "a Range Unit whose Course was taken away")
  await shots(fay, "range-unit-gone")
  await fay.getByRole("alert").getByRole("link", { name: "Open Ranges" }).click()
  await expect(fay.getByRole("region", { name: /Kali desktop/ })).toBeVisible()
})
