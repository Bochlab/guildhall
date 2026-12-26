import { expect, test, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { approvedCourse, approvedExam, approvedSeed, failDeploy, page, person, post } from "./staff"

// Every page of the five sites, on an install in use, as each role that may open it: it passes the accessibility checks
// at phone, tablet and desktop widths, reads nothing twice, and asks no more than it did. A role is a file of its own,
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

/** Opens each of a role's pages. The number is how many answers of the API the page reads when it is opened: one that
 * grows needs a reason. */
export async function everyPage(role: keyof typeof CAME, pages: Record<string, number>) {
  test.setTimeout(400_000)
  const p = await comeTo(role)
  const asked: string[] = []
  p.on("request", (r) => { const u = new URL(r.url()); if (u.pathname.startsWith("/api/") && u.pathname !== "/api/events") asked.push(u.pathname + u.search) })
  await p.goto("about:blank") // what an open page still reads of the others' coming is not counted
  for (const [path, most] of Object.entries(pages)) {
    const at = path.replace(/:(\w+)/g, (_, k: string) => String(id[k]))
    asked.length = 0
    await p.goto(at)
    await expect(p.locator("h1").last()).toBeVisible() // also behind a window
    await p.waitForLoadState("networkidle")
    const reads = asked.filter((x) => !x.includes("/files/")).sort()
    expect.soft(reads, `${role} on ${path} reads something twice`).toEqual([...new Set(reads)])
    expect.soft(reads.length, `${role} on ${path} reads ${reads.join(" ")}`).toBeLessThanOrEqual(most)
    await checkAll(p, `${role} on ${at}`)
  }
  if (role !== "admin") await p.context().close()
}
