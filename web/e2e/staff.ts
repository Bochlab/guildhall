import { execFileSync } from "node:child_process"
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs"
import { gzipSync } from "node:zlib"
import { expect, type APIRequestContext, type Locator, type Page, type Route } from "@playwright/test"
import { checkAll } from "./check"
import { test, vmFilesURL } from "./server"

// What the groups that work from one Admin's page share: that page, and the state a group starts from, made through the
// API. catalog.e2e.ts does the same in the browser.

export const admin = { email: "admin@example.com", password: "correct horse battery" }

/** The Admin's page, the same through all of a group's tests. */
export let page: Page
/** Every flow runs under Guildhall's own content security policy, so what the policy would block in production fails the flow that caused it. */
export const cspViolations: string[] = []

/** Runs the file's tests in order on the Admin's page. With a start, the Admin exists and is signed in on Home, and
 * start then makes what the tests work on; without one, Guildhall is as installed. */
export function onAdminPage(start?: () => Promise<unknown>) {
  test.describe.configure({ mode: "serial" })
  test.beforeAll(async ({ browser }) => {
    page = await (await browser.newContext()).newPage() // axe needs an explicit context
    page.on("console", (m) => { if (m.text().includes("Content Security Policy")) cspViolations.push(`${page.url()}: ${m.text()}`) })
    if (!start) return
    await post("/api/setup", { token: process.env.GUILDHALL_SETUP_TOKEN, ...admin })
    await post("/api/login", admin)
    await approveAlone(page.request)
    await start()
    await page.goto("/")
  })
  test.afterEach(() => {
    expect(cspViolations.splice(0), "CSP violations on Guildhall's pages").toEqual([])
  })
  test.afterAll(async () => { await page?.close() }) // none when its server did not start
}

/** An API call by the Admin that must succeed. */
export async function post(path: string, data: object = {}) {
  const r = await page.request.post(path, { data })
  expect(r.ok(), `${path}: ${r.status()} ${await r.text()}`).toBe(true)
  return r
}

/** Turns off the rule that a second person approves a release, for the flows that are not about it (forge.e2e.ts is). */
export async function approveAlone(api: APIRequestContext) {
  const s = (await (await api.get("/api/settings")).json()) as object
  const r = await api.post("/api/settings", { data: { ...s, secondPerson: false } })
  expect(r.ok(), await r.text()).toBe(true)
}

/** Edits a file in the server's content folder, as an author's agent or editor would. */
export function editContent(path: string, change: (s: string) => string) {
  const p = `${process.env.GUILDHALL_CONTENT_DIR}/${path}`
  writeFileSync(p, change(readFileSync(p, "utf8")))
}

/** An archive of one project of the server's content folder, "courses/x" or "blueprints/x", with the roles and
 * templates beside a Range design, as an author would pack it. */
export function archiveOf(project: string) {
  const dir = process.env.GUILDHALL_CONTENT_DIR!
  const beside = project.startsWith("blueprints/") ? ["ansible", "templates"].filter((d) => existsSync(`${dir}/${d}`)) : []
  // Not tar -z: a Mac's pads what it writes to a pipe, after the end of the gzip stream.
  return gzipSync(execFileSync("tar", ["-cf", "-", "-C", dir, project, ...beside], { maxBuffer: 64 << 20 }))
}

type Release = { id: number; projectId: number; courseId: number; blueprintId: number; number: number; digest: string; state: string }

async function ok<T>(api: APIRequestContext, path: string, data: object | Buffer = {}) {
  const r = await api.post(path, { data })
  expect(r.ok(), `${path}: ${r.status()} ${await r.text()}`).toBe(true)
  return (await r.json()) as T
}

/** Uploads a project of the content folder as the draft of its project in the Forge. Returns the project's ID. */
export async function upload(api: APIRequestContext, project: string) {
  const data = archiveOf(project)
  const first = await api.post("/api/forge/archives", { data })
  if (first.ok()) return ((await first.json()) as { projectId: number; revision: number }[])[0]
  // On top of what is there: the answer names the revision.
  const { moved = [] } = (await first.json()) as { moved?: { project: string; revision: number }[] }
  const base = new URLSearchParams(moved.map((m) => ["base", `${m.project}@${m.revision}`]))
  return (await ok<{ projectId: number; revision: number }[]>(api, `/api/forge/archives?${base}`, data))[0]
}

/** Uploads a project of the content folder, makes a release of it and sends it to review. */
export async function inReview(api: APIRequestContext, project: string) {
  const p = await upload(api, project)
  const r = await ok<Release>(api, `/api/forge/projects/${p.projectId}/release`, { base: p.revision })
  if (r.state === "review") return r // the same files are in review already
  return ok<Release>(api, `/api/forge/releases/${r.id}/review/submit`, { note: "" })
}

/** Publishes a project of the content folder: a Range design with its Rank, and its roles installed on Ludus. */
export async function publish(api: APIRequestContext, project: string, rank = "") {
  const r = await inReview(api, project)
  const live = await ok<Release>(api, `/api/forge/releases/${r.id}/review/approve`, { digest: r.digest, rank, reason: "Tested before." })
  expect(live.state, project).toBe("published")
  return live
}

/** Publishes a Course and gives the release to everyone who has not passed, as an Instructor may choose to: a release
 * alone moves nobody. */
export async function publishToAll(api: APIRequestContext, project: string) {
  const r = await publish(api, project)
  await ok(api, `/api/courses/${r.courseId}/move`, { assignmentId: 0, everyone: true })
  return r
}

/** The starter content's Range designs AD basic and Kali desktop published, and its Course Linux first steps published
 * and Public. Returns the Course's ID. */
export async function approvedSeed() {
  await publish(page.request, "blueprints/ad-basic", "C")
  await publish(page.request, "blueprints/kali-desktop", "E")
  const id = await approvedCourse("linux-first-steps")
  await post(`/api/courses/${id}/visibility`, { public: true })
  return id
}

/** A Course of the content folder published. Returns its ID. */
export const approvedCourse = async (folder: string) => (await publish(page.request, `courses/${folder}`)).courseId

/** The Course final-exam published. Its Range design becomes Private first: an Exam's is launched in the Exam alone. */
export async function approvedExam() {
  const designs = (await (await page.request.get("/api/blueprints")).json()) as { id: number; slug: string; status: string }[]
  await post(`/api/blueprints/${designs.find((d) => d.slug === "kali-desktop" && d.status === "approved")!.id}/visibility`, { public: false })
  return approvedCourse("final-exam")
}

/** A request to what stands around the server (vmFiles in e2e_test.go). */
async function fakeLudus(what: string, q: Record<string, string>) {
  expect((await fetch(`${new URL(what, vmFilesURL)}?${new URLSearchParams(q)}`, { method: "POST" })).status).toBe(204)
}
/** The fake Ludus fails the next call of a method to a path, as when it breaks mid-install. */
export const failLudusOnce = (method: string, path: string) => fakeLudus("/ludus-fail-once", { method, path })
export const pauseDelete = (pause: boolean) => fakeLudus("/ludus-pause-delete", { pause: pause ? "yes" : "no" })
/** The next deploy fails, once Ludus has run it. */
export const failDeploy = () => fakeLudus("/ludus-fail-deploy", {})
/** The fake Ludus ends the build of a template. */
export const finishBuild = (name: string) => fakeLudus("/ludus-finish-build", { name })

/** Moves the clock of Ranges, Assignments and Exams on, by a Go duration such as "2h59m". Logins keep theirs. */
export const advance = (by: string) => fakeLudus("/advance", { by })

/** learner@example.com, who took an invite and set a password. Returns their ID. */
export async function invitedLearner() {
  const { people: [{ url }] } = (await (await post("/api/invites", { list: "learner@example.com" })).json()) as { people: { url: string }[] }
  const visitor = await page.context().browser()!.newContext()
  const r = await visitor.request.post("/api/invite/accept", { data: { token: url.split("#")[1], password: "learner horse battery" } })
  expect(r.ok(), await r.text()).toBe(true)
  await visitor.close()
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  return people.find((p) => p.email === "learner@example.com")!.id
}

/** The page of a new person, signed in, who has these roles. */
export async function person(email: string, roles: { isInstructor?: boolean; isAuthor?: boolean }) {
  const { people: [{ url }] } = (await (await post("/api/invites", { list: email })).json()) as { people: { url: string }[] }
  const p = await (await page.context().browser()!.newContext()).newPage()
  expect((await p.request.post("/api/invite/accept", { data: { token: url.split("#")[1], password: "learner horse battery" } })).ok()).toBe(true)
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  await post(`/api/people/${people.find((x) => x.email === email)!.id}`, { isAdmin: false, isInstructor: false, isAuthor: false, disabled: false, ...roles })
  return p
}

/** An entry of the menu of the site the page is on. */
export const menu = (page: Page, name: RegExp) => page.getByRole("navigation", { name: "Main" }).getByRole("link", { name })

/** Goes to a site by the switcher, then to an entry of its menu, and to one of that entry's tabs when named. */
export async function nav(page: Page, site: "Learn" | "Arena" | "Teach" | "Org" | "Forge" | "Admin", name: RegExp, tab?: RegExp) {
  const to = page.getByRole("navigation", { name: "Sites" }).getByRole("link", { name: new RegExp(`^${site}`) })
  await to.click()
  // Learn, Teach and the Forge each have Courses in their menu: wait until the menu is this site's.
  await expect(to).toHaveAttribute("aria-current", "true")
  await menu(page, name).click()
  if (tab) await page.getByRole("main").getByRole("navigation").getByRole("link", { name: tab }).click()
}

/** Opens a person's window on the Admin's People page. */
export async function openPerson(p: Page, email: string) {
  await p.goto("/admin/people")
  await p.getByRole("region", { name: "People" }).getByRole("row").filter({ hasText: email }).getByRole("link").click()
  const win = p.locator("dialog").first()
  await expect(win).toContainText(email)
  return win
}

/** Where a project of the Forge stands, with its next step, and one of the parts of its page. */
export const stands = (p: Page = page) => p.getByRole("region", { name: "Where it stands" })
export const part = (p: Page, name: "Edit" | "Test runs" | "Review" | "Releases") => p.getByRole("navigation", { name: "Parts of the project" }).getByRole("button", { name, exact: true })
/** Every project in the list of the Forge's page, published ones first. */
export const listed = (p: Page = page) => p.getByRole("main").locator("ul.rows > li")

/** Destroys the open Range, which must ask first. */
export async function destroy(page: Page, name = /AD basic/) {
  const range = page.getByRole("region", { name })
  await range.getByRole("button", { name: "Destroy" }).click()
  const ask = page.getByRole("dialog", { name: "Destroy this Range?" })
  await checkAll(page, "destroy confirmation")
  await ask.getByRole("button", { name: "Cancel" }).click()
  await expect(ask).toBeHidden()
  await range.getByRole("button", { name: "Destroy" }).click()
  await ask.getByRole("button", { name: "Destroy" }).click()
  await expect(ask).toBeHidden()
  await expect(range).toBeHidden({ timeout: 15_000 })
}

/** Saves a page at the widths pages are looked at when GUILDHALL_SHOTS names a folder, for comparing with the reference
 * screens; otherwise it does nothing. */
export async function shots(p: Page, name: string, prep?: () => Promise<void>) {
  const dir = process.env.GUILDHALL_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  const was = p.viewportSize()
  for (const [w, h] of [[1440, 900], [2560, 1440], [390, 844]]) {
    await p.setViewportSize({ width: w, height: h })
    await p.waitForTimeout(300)
    if (prep) await prep()
    // Overlay masks miss the login.
    await p.screenshot({
      path: `${dir}/${name}-${w}.png`, fullPage: true,
      style: '[aria-labelledby="login-title"] dd.font-mono { background: var(--line); color: transparent }',
    })
  }
  if (was) await p.setViewportSize(was)
}

/** Reads of url fail until the function it returns has pressed Retry, by a click unless told otherwise. A page that the
 * server could not answer reads again by itself, so with a failure that ends before the press, Retry may be gone. */
export async function failUntilRetry(p: Page, url: string, answer: { status: number; json: object } = { status: 503, json: { error: "unavailable" } }) {
  await p.evaluate(() => { delete (window as { retried?: boolean }).retried })
  const fail = async (r: Route) => {
    const over = await p.evaluate(() => "retried" in window).catch(() => false) // it is going to another page
    return over || r.request().method() !== "GET" ? r.fallback() : r.fulfill(answer)
  }
  await p.route(url, fail)
  return async (button: Locator, press = () => button.click()) => {
    await button.evaluate(() => {
      const count = (e: Event) => {
        if ((e.target as Element).closest("[aria-disabled=true]")) return
        removeEventListener("click", count, true)
        Object.assign(window, { retried: true })
      }
      addEventListener("click", count, true)
    })
    // While a page reads again by itself, Retry does nothing.
    do await press()
    while (!(await p.evaluate(() => "retried" in window)))
    await p.unroute(url, fail)
  }
}
