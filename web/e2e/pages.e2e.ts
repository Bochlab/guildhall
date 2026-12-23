import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, approvedSeed, onAdminPage, page, person, post } from "./staff"

// Every page of the five sites, on an install in use, as each role that may open it: it passes the accessibility checks
// at phone, tablet and desktop widths, reads nothing twice, and asks no more than it did.

const id: Record<string, string | number> = {}

onAdminPage(async () => {
  await approvedSeed()
  for (const slug of ["first-flag", "final-exam"]) await approvedCourse(slug)
})

/** The pages of each role, and how many answers of the API each reads when it is opened. A number that grows needs a reason. */
const PAGES: Record<string, Record<string, number>> = {
  learner: { "/": 5, "/courses": 5, "/courses/linux-first-steps": 5, "/courses/linux-first-steps/:unit": 5, "/arena": 5, "/arena/first-flag": 5, "/arena/first-flag/flag": 5, "/ranges": 5, "/profile": 4, "/teach": 2, "/forge": 2, "/admin": 2 },
  instructor: { "/teach": 6, "/teach/classes": 7, "/teach/classes/everyone": 7, "/teach/classes/:class": 6, "/teach/assignments": 6, "/teach/assignments/new": 10, "/teach/assignments/:assignment": 7,
    "/teach/courses": 7, "/teach/courses/linux-first-steps": 10, "/teach/courses/linux-first-steps/people": 9, "/teach/courses/linux-first-steps/people/:person": 10,
    "/teach/designs": 6, "/teach/designs/kali-desktop": 6, "/teach/reviews": 7, "/teach/reviews/:exam/:person": 7, "/forge": 2 },
  author: { "/forge": 6, "/forge/projects": 6, "/forge/projects/:project": 7, "/forge/projects/:project?step=draft": 7, "/forge/projects/:project?step=draft&at=units/1": 10,
    "/forge/projects/:project?step=draft&at=settings": 7, "/forge/projects/:project?step=draft&at=files": 7, "/forge/projects/:project?step=draft&at=revisions": 8, "/forge/projects/:design?step=draft": 9,
    "/forge/projects/:design?step=draft&at=network": 7, "/forge/projects/:design?step=draft&at=settings": 8, "/forge/preview/:preview": 6, "/forge/ranges": 6, "/forge/library/courses": 7, "/forge/library/courses/linux-first-steps": 9,
    "/forge/library/designs": 6, "/forge/library/designs/kali-desktop": 6, "/forge/releases": 6, "/profile": 6, "/admin": 2 },
  admin: { "/": 6, "/teach": 6, "/teach/courses/linux-first-steps": 11, "/teach/designs/kali-desktop": 6, "/forge/projects/:project": 7, "/admin": 6, "/admin/people": 7, "/admin/people?person=:person": 7, "/admin/ludus": 6,
    "/admin/ludus/ranges": 5, "/admin/ludus/content": 6, "/admin/settings": 6, "/admin/settings/forge": 6, "/admin/settings/records": 7, "/admin/settings/lms": 6, "/admin/settings/appearance": 6, "/admin/health": 6 },
}

async function every(p: Page, role: string) {
  const asked: string[] = []
  p.on("request", (r) => { const u = new URL(r.url()); if (u.pathname.startsWith("/api/") && u.pathname !== "/api/events") asked.push(u.pathname + u.search) })
  for (const [path, most] of Object.entries(PAGES[role])) {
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
}

test("a learner's pages", async () => {
  test.setTimeout(300_000)
  const p = await person("learner@example.com", {})
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  id.person = people.find((x) => x.email === "learner@example.com")!.id
  id.class = ((await (await post("/api/classes", { name: "Night shift" })).json()) as { id: number }).id
  await post(`/api/people/${id.person}/class`, { classId: id.class })
  const today = new Date().toLocaleDateString("sv-SE")
  const assign = async (slug: string, days = {}) => ((await (await post("/api/assignments", { kind: "course", slug, personIds: [id.person], ...days })).json()) as { id: number }).id
  id.assignment = await assign("linux-first-steps")
  await assign("first-flag")
  id.exam = await assign("final-exam", { opensOn: today, closesOn: today })
  const course = (await (await p.request.get("/api/learn/courses/linux-first-steps")).json()) as { units: { key: string; kind: string }[] }
  id.unit = course.units.find((u) => u.kind === "range")!.key
  await every(p, "learner")
  await p.context().close()
})

test("an Instructor's pages", async () => {
  test.setTimeout(400_000)
  await post(`/api/assignments/${id.exam}/people/${id.person}/end`)
  const p = await person("instructor@example.com", { isInstructor: true })
  await every(p, "instructor")
  await p.context().close()
})

test("an Author's pages", async () => {
  test.setTimeout(400_000)
  const p = await person("author@example.com", { isAuthor: true })
  const forge = (await (await p.request.get("/api/forge")).json()) as { projects: { id: number; slug: string }[] }
  id.project = forge.projects.find((x) => x.slug === "linux-first-steps")!.id
  id.design = forge.projects.find((x) => x.slug === "kali-desktop")!.id
  const r = await p.request.post(`/api/forge/projects/${id.project}/preview`, { data: {} })
  id.preview = ((await r.json()) as { id: string }).id
  await every(p, "author")
  await p.context().close()
})

test("an Admin's pages", async () => {
  test.setTimeout(400_000)
  await every(page, "admin")
})
