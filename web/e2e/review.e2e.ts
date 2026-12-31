import { copyFileSync, mkdirSync, rmSync, writeFileSync } from "node:fs"
import { chromium, expect, request, type APIRequestContext, type Browser, type Locator, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { app, test } from "./server"
import { admin, approveAlone, inReview, publish, stands } from "./staff"

// One Course over its releases, as staff read it on the Courses page: a change of source, a release replaced while its
// review was open, and a retirement while the drawer was open.

const password = "review password 1"
const slug = "review-journey"
const dir = () => `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`

test.describe.configure({ mode: "serial" })
let browser: Browser
let staff: APIRequestContext
let instructor: Page
let page: Page // the Admin's
let trainee = 0
let cspViolations: string[] = []

/** A screen at the three reference widths, full length, when GUILDHALL_SHOTS names a folder. */
async function shots(p: Page, name: string, at?: Locator) {
  const dir = process.env.GUILDHALL_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  const was = p.viewportSize()
  for (const [w, h] of [[1440, 900], [2560, 1440], [390, 844]]) {
    await p.setViewportSize({ width: w, height: h })
    await p.waitForTimeout(300)
    await at?.scrollIntoViewIfNeeded()
    await p.screenshot({ path: `${dir}/${name}-${w}.png`, fullPage: true })
  }
  if (was) await p.setViewportSize(was)
}

async function json(r: Awaited<ReturnType<APIRequestContext["get"]>>, status: number) {
  const body = await r.text()
  expect(r.status(), body).toBe(status)
  return body ? JSON.parse(body) : undefined
}

// asPerson signs a new person in, with the roles given, and returns a page of theirs.
async function asPerson(email: string, instructorRole: boolean): Promise<[Page, number]> {
  const invite = await json(await staff.post("/api/invites", { data: { list: email } }), 201)
  const ctx = await request.newContext({ baseURL: app })
  await json(await ctx.post("/api/invite/accept", { data: { token: invite.people[0].url.split("#")[1], password } }), 200)
  const id = ((await json(await staff.get("/api/people"), 200)) as { id: number; email: string }[]).find((p) => p.email === email)!.id
  if (instructorRole) await json(await staff.post(`/api/people/${id}`, { data: { isAdmin: false, isInstructor: true, disabled: false } }), 200)
  const p = await (await browser.newContext({ baseURL: app, storageState: await ctx.storageState() })).newPage()
  p.on("console", (m) => { if (m.text().includes("Content Security Policy")) cspViolations.push(`${p.url()}: ${m.text()}`) })
  return [p, id]
}

// useZip makes the Course folder a publisher's ZIP alone: its source changes from course.yml to cmi5.zip.
function useZip(name: string) {
  rmSync(dir(), { recursive: true, force: true })
  mkdirSync(dir(), { recursive: true })
  copyFileSync(`${process.env.GUILDHALL_FIXTURES}/${name}.zip`, `${dir()}/cmi5.zip`)
}

const rows = (p: Page) => p.getByRole("region", { name: "Courses", exact: true }).locator("tbody tr")

test.beforeAll(async () => {
  browser = await chromium.launch()
  staff = await request.newContext({ baseURL: app })
  await json(await staff.post("/api/setup", { data: { token: process.env.GUILDHALL_SETUP_TOKEN, ...admin } }), 201)
  await json(await staff.post("/api/login", { data: admin }), 200)
  await approveAlone(staff)
  page = await (await browser.newContext({ baseURL: app, storageState: await staff.storageState() })).newPage()
  page.on("console", (m) => { if (m.text().includes("Content Security Policy")) cspViolations.push(`${page.url()}: ${m.text()}`) })
  ;[instructor] = await asPerson("ivy@example.com", true)
  ;[, trainee] = await asPerson("tia@example.com", false)
  mkdirSync(dir(), { recursive: true })
  writeFileSync(`${dir()}/course.yml`, "title: Review journey\ndescription: A page to read.\nunits:\n  - kind: page\n    key: intro\n    title: Intro\n    page: intro.md\n")
  writeFileSync(`${dir()}/intro.md`, "# Intro\n\nRead this.\n")
})
test.afterEach(() => {
  const seen = cspViolations
  cspViolations = []
  expect(seen, "CSP violations on Guildhall's pages").toEqual([])
})
test.afterAll(async () => { await browser?.close() })

test("an Instructor reads a Course's release on its page, which only an Admin acts on, and sees no Forge", async () => {
  await inReview(staff, `courses/${slug}`)
  await instructor.goto("/teach/courses")
  await expect(instructor.getByRole("link", { name: /^The Forge/ })).toHaveCount(0)
  // Not published yet, it is not on the list of what can be given to people; its address still opens it.
  await expect(instructor.getByText("No Courses yet")).toBeVisible()
  await instructor.goto(`/teach/courses/${slug}`)
  const drawer = instructor.getByRole("main")
  await expect(drawer.getByText("This release is tested and reviewed in the Forge.")).toBeVisible()
  await expect(drawer.getByRole("region", { name: "Package" })).toContainText("Made in Guildhall")
  for (const name of [/^Approve/, /^Retire/, /Forge/]) await expect(drawer.getByRole("button", { name })).toHaveCount(0)
  await expect(drawer.getByRole("link", { name: /Forge/ })).toHaveCount(0)
  await checkAll(instructor, "Instructor's view of a Course")
})

test("a new version from a publisher's ZIP stays one Course, and nothing in it runs while staff read it", async () => {
  await publish(staff, `courses/${slug}`)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug, personIds: [trainee] } }), 201)
  for (const n of [1, 2, 3]) {
    const other = `${process.env.GUILDHALL_CONTENT_DIR}/courses/other-${n}`
    mkdirSync(other, { recursive: true })
    writeFileSync(`${other}/course.yml`, `title: Other ${n}\nunits:\n  - {kind: page, key: intro, title: Intro, page: intro.md}\n`)
    writeFileSync(`${other}/intro.md`, "# Intro\n\nRead this.\n")
    await publish(staff, `courses/other-${n}`)
  }
  useZip("review-v1")
  await inReview(staff, `courses/${slug}`)
  await page.goto("/teach/courses")
  await expect(page.locator(`tr[data-key="${slug}"]`)).toHaveCount(1)
  const keys = ((await json(await staff.get("/api/courses"), 200)) as { slug: string }[]).map((c) => c.slug)
  await expect(rows(page)).toHaveCount(new Set(keys).size)
  await page.getByLabel("Search Courses").fill(slug)
  await expect(page.getByText(`Showing 1 of ${new Set(keys).size}`)).toBeVisible()
  const row = page.locator(`tr[data-key="${slug}"]`)
  await expect(row.getByText("New release coming")).toBeVisible()

  // Nothing of the package runs or loads while staff read it: no request leaves for the publisher site or content.
  const seen: string[] = []
  const watch = (r: { url(): string }) => seen.push(r.url())
  page.on("request", watch)
  await row.getByRole("link", { name: "Review journey", exact: true }).click()
  let drawer = page.getByRole("main")
  const versions = drawer.getByRole("list", { name: "Versions" })
  await expect(versions.getByRole("listitem").filter({ hasText: "Imported cmi5 package" })).toHaveCount(1)
  await versions.getByRole("listitem").filter({ hasText: "Imported cmi5 package" }).getByRole("button", { name: /^Open/ }).click()
  drawer = page.getByRole("main")
  await expect(drawer.getByText(/Imported cmi5 package, sent by/)).toBeVisible()
  const outline = drawer.getByRole("list", { name: "Outline" })
  await expect(outline.getByText("<img src=x onerror=alert(1)> Quiz", { exact: true })).toBeVisible()
  await expect(outline.getByRole("listitem")).toHaveCount(5)
  await expect(drawer.locator("img[src=x], iframe")).toHaveCount(0)
  await expect(drawer.getByRole("link", { name: "cmi5.zip as delivered" })).toHaveAttribute("download", "")
  // Each AU's rule reads in words first, with mastery as a percentage, then as written.
  // The quiz's rule as written, Passed at mastery 0.8, stays readable beside the rule Guildhall applies.
  const quiz = outline.getByRole("listitem").filter({ hasText: "<img src=x onerror=alert(1)> Quiz" })
  await expect(quiz).toContainText(/passed at 80%/)
  await expect(quiz).toContainText(/Passed.*mastery 0\.8/)
  await checkAll(page, "an imported version")
  await shots(page, "imported-version", outline)
  page.off("request", watch)
  expect(seen.filter((u) => !u.startsWith(app) || /\/content\/|\/package\/(original|effective)/.test(u))).toEqual([])
})

test("Approve on a page whose release a newer one replaced is refused, and the page says so", async () => {
  await page.keyboard.press("Escape")
  await page.goto("/forge/projects")
  await page.getByRole("main").getByRole("link", { name: /Geology/ }).first().click()
  await page.getByRole("button", { name: "Read the changes" }).click()
  await expect(page.getByRole("button", { name: "Approve and publish" })).toBeEnabled()
  // An activity of a publisher's can give answers away where Guildhall cannot see it: the approver is told.
  await expect(page.getByText(/It holds a publisher's cmi5 package/)).toBeVisible()
  await expect(page.getByRole("list", { name: "Changed files" })).toContainText("cmi5.zip")
  useZip("review-v2")
  await inReview(staff, `courses/${slug}`)
  await page.getByRole("button", { name: "Approve and publish" }).click()
  await expect(page.getByRole("alert")).toContainText("another release than the one you were reading")
  await expect(page.getByRole("button", { name: "Approve and publish" })).toHaveCount(0)
  await checkAll(page, "a review whose release was replaced")
  await page.getByRole("button", { name: "I read them" }).click()
  await expect(page.getByRole("button", { name: "Approve and publish" })).toBeEnabled()
  const list = (await json(await staff.get("/api/courses"), 200)) as { slug: string; version: number; status: string }[]
  expect(list.filter((c) => c.slug === slug).map((c) => c.status)).toContain("replaced")
  expect(list.filter((c) => c.slug === slug && c.status === "approved")).toHaveLength(1)
  await page.getByRole("button", { name: "Approve and publish" }).click()
  await expect(stands(page).getByText("Published", { exact: true })).toBeVisible()
  await page.getByRole("link", { name: "View published release" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Introduction to Geology" })).toBeVisible()
  await expect(page.getByRole("button", { name: "Retire" })).toBeEnabled()
})

test("Retire in a drawer someone else retired is refused, and the drawer shows it retired", async () => {
  const drawer = page.getByRole("main")
  const v2 = ((await json(await staff.get("/api/courses"), 200)) as { id: number; slug: string; version: number; status: string }[]).find((c) => c.slug === slug && c.version === 2 && c.status === "approved")!
  // Opening the window reads everything again; a read that fails there is said there, and Retire waits for it.
  await page.route("**/api/courses/*/reach", (r) => r.fulfill({ status: 500, json: { error: "database down" } }))
  await drawer.getByRole("button", { name: "Retire" }).click()
  const ask = page.getByRole("dialog", { name: "Retire Introduction to Geology v2?" })
  await expect(ask.getByRole("alert")).toContainText("Could not read who it reaches (database down)")
  await expect(ask.getByRole("button", { name: "Retire" })).toBeDisabled()
  await expect(ask).not.toContainText("worked on v2")
  await page.unroute("**/api/courses/*/reach")
  await ask.getByRole("button", { name: "Try again" }).click()
  await expect(ask.getByRole("button", { name: "Retire" })).toBeEnabled()
  await expect(ask).toContainText("1 Assignment reaches 1 person with it; 0 people worked on v2.")
  await json(await staff.post(`/api/courses/${v2.id}/retire`), 204)
  await ask.getByRole("button", { name: "Retire" }).click()
  // Refused, the window reads it again and says how it stands now, with nothing left to confirm.
  const done = page.getByRole("dialog", { name: "Introduction to Geology v2 is already retired" })
  await expect(done.getByRole("button", { name: "Retire" })).toHaveCount(0)
  await done.getByRole("button", { name: "Close" }).click()
  await expect(drawer.getByText("Retired", { exact: true }).first()).toBeVisible()
  await expect(drawer.getByRole("button", { name: "Retire" })).toHaveCount(0)
})
