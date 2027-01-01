import { expect, test, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { approvedCourse, approvedExam, approvedSeed, failDeploy, page, person, post } from "./staff"

// Every page of the six sites, on an install in use, as each role that may open it: it passes the accessibility checks
// at phone and desktop widths, and reads nothing twice. A role is a file of its own,
// pages-<role>.e2e.ts, so that they run side by side.

const id: Record<string, string | number> = {}

/** What the Admin published before anyone came. */
export async function published() {
  await approvedSeed()
  await approvedCourse("first-flag")
  await approvedExam()
}

/** The people of the install in the order they came, each with what they or the Admin did then. A role finds what those
 * before it left: the learner's Exam is open to the learner, and over for everyone after. */
const CAME = {
  learner: async () => {
    const p = await person("learner@example.com", {})
    const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
    id.person = people.find((x) => x.email === "learner@example.com")!.id
    id.class = ((await (await post("/api/classes", { name: "Night shift" })).json()) as { id: number }).id
    await post(`/api/classes/${id.class}/learners`, { personId: id.person, learns: true })
    const today = new Date().toLocaleDateString("sv-SE")
    const assign = async (slug: string, days = {}) => ((await (await post("/api/assignments", { kind: "course", slug, personIds: [id.person], ...days })).json()) as { id: number }).id
    id.assignment = await assign("linux-first-steps")
    await assign("first-flag")
    id.exam = await assign("final-exam", { opensOn: today, closesOn: today })
    const course = (await (await p.request.get("/api/learn/courses/linux-first-steps")).json()) as { units: { key: string; kind: string }[] }
    id.unit = course.units.find((u) => u.kind === "range")!.key
    return p
  },
  instructor: async () => {
    await post(`/api/assignments/${id.exam}/people/${id.person}/end`)
    const p = await person("instructor@example.com", { isInstructor: true })
    // A Range that failed, so that its deploy log has ended and the page comes to rest.
    await failDeploy()
    const design = ((await (await p.request.get("/api/designs")).json()) as { id: number; slug: string }[]).find((x) => x.slug === "kali-desktop")!
    const r = await p.request.post("/api/ranges", { data: { blueprintId: design.id } })
    expect(r.ok(), await r.text()).toBe(true)
    const held = async () => ((await (await p.request.get("/api/ranges")).json()) as { id: number; state: string }[])[0]
    await expect.poll(async () => (await held()).state, { timeout: 30_000 }).toBe("failed")
    id.range = (await held()).id
    return p
  },
  author: async () => {
    const p = await person("author@example.com", { isAuthor: true })
    const forge = (await (await p.request.get("/api/forge")).json()) as { projects: { id: number; slug: string }[] }
    id.project = forge.projects.find((x) => x.slug === "linux-first-steps")!.id
    id.design = forge.projects.find((x) => x.slug === "kali-desktop")!.id
    const r = await p.request.post(`/api/forge/projects/${id.project}/preview`, { data: {} })
    id.preview = ((await r.json()) as { id: string }).id
    return p
  },
  // An Owner of an Organization in use: teams in teams, a Work Role with levels, its trainer and somebody who asks.
  owner: async () => {
    const p = await person("owner@example.com", {})
    const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
    const owner = people.find((x) => x.email === "owner@example.com")!.id
    const made = async (path: string, data: object) => ((await (await post(path, data)).json()) as { id: number }).id
    id.org = await made("/api/organizations", { name: "Harbor Security Operations", description: "Watches the harbor's networks", retired: false })
    await post(`/api/organizations/${id.org}/owners`, { personId: owner, owner: true })
    const cyber = await made(`/api/org/${id.org}/teams`, { name: "Cybersecurity", description: "", retired: false })
    const night = await made(`/api/org/${cyber}/teams`, { name: "Night Watch", description: "", retired: false })
    await made(`/api/org/${id.org}/teams`, { name: "Finance", description: "", retired: false })
    await post(`/api/org/${night}/invites`, { list: "learner@example.com" })
    const site = (await (await page.request.get("/api/org")).json()) as { organizations: { id: number; levels: { id: number }[] }[] }
    id.role = await made(`/api/org/${id.org}/roles`, { name: "Host Analyst", description: "Reads what happens on a computer.", levelIds: site.organizations.find((o) => o.id === id.org)!.levels.map((l) => l.id) })
    // It has a Skillbook in use, a number its team needs, and the learner on the way.
    const several = async (data: object) => (await (await post(`/api/org/${id.org}/people`, data)).json()) as { id: number; seen: string }[]
    const [{ seen }] = await several({ do: "assign", targetId: id.role, check: true, people: [{ id: id.person }] })
    await several({ do: "assign", targetId: id.role, people: [{ id: id.person, seen }] })
    const book = `/api/work-roles/${id.role}/skillbook`, line = { id: 0, revision: 0, section: "On the job", text: "Read a log.", scenarioId: 0, asks: false, removed: false, undo: false, reason: "" }
    await post(`${book}/changes`, { versionId: 0, revision: 0, changes: [line, { ...line, text: "Write a report." }] })
    for (const decision of ["send", "publish"]) {
      const { preparing: v } = (await (await page.request.get(book)).json()) as { preparing: { id: number; revision: number } }
      expect((await (decision === "send" ? page : p).request.post(`${book}/${decision}`, { data: { versionId: v.id, revision: v.revision, reason: "" } })).ok()).toBe(true)
    }
    await post(`/api/org/${night}/targets`, { roleId: id.role, needs: 2, was: 0 })
    return p
  },
  admin: async () => page,
}

/** Lets everyone come up to this role, and returns its page. */
async function comeTo(role: keyof typeof CAME): Promise<Page> {
  for (const [who, came] of Object.entries(CAME)) {
    const p = await came()
    if (who === role) return p
    await p.context().close()
  }
  throw new Error(`nobody came as ${role}`)
}

/** How many answers of the API any page may read when it is opened. */
const READS = 12

/** Opens each of a role's pages. */
export async function everyPage(role: keyof typeof CAME, pages: string[]) {
  test.setTimeout(400_000)
  const p = await comeTo(role)
  const asked: string[] = []
  p.on("request", (r) => { const u = new URL(r.url()); if (u.pathname.startsWith("/api/") && u.pathname !== "/api/events") asked.push(u.pathname + u.search) })
  await p.goto("about:blank") // what an open page still reads of the others' coming is not counted
  for (const path of pages) {
    const at = path.replace(/:(\w+)/g, (_, k: string) => String(id[k]))
    asked.length = 0
    await p.goto(at)
    await expect(p.locator("h1").last()).toBeVisible() // also behind a window
    await p.waitForLoadState("networkidle")
    const reads = asked.filter((x) => !x.includes("/files/")).sort()
    expect.soft(reads, `${role} on ${path} reads something twice`).toEqual([...new Set(reads)])
    expect.soft(reads.length, `${role} on ${path} reads ${reads.join(" ")}`).toBeLessThanOrEqual(READS)
    await checkAll(p, `${role} on ${at}`)
  }
  if (role !== "admin") await p.context().close()
}
