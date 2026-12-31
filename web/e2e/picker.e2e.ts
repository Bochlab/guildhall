import { expect, request, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { app, test } from "./server"
import { approvedCourse, approvedSeed, nav, onAdminPage, page, post, publish, shots } from "./staff"

// One people picker for Classes and Simulations: people of two Classes and three Organizations, two of them of one name
// and one in both Classes. What was chosen stays through filters, and what a Class gives follows who is in it, while a
// Simulation keeps whom it was scheduled with.

const id: Record<string, number> = {}
const main = (p: Page) => p.getByRole("main")
const box = (p: Page) => p.getByRole("dialog").last()
const made = async (path: string, data: object) => ((await (await post(path, data)).json()) as { id: number }).id
const NAMES: Record<string, string> = { ada: "Ada Novak", ben: "Ben Osei", cleo: "Cleo Ruiz", dev: "Dev Patel", eve: "Alex Roe", finn: "Finn Berg", gita: "Gita Rao", hana: "Hana Sato", ivan: "Alex Roe", june: "June Park" }

onAdminPage(async () => {
  await approvedSeed()
  await publish(page.request, "blueprints/linux-server", "E")
  await post(`/api/courses/${await approvedCourse("linux-basics")}/visibility`, { public: true })
  const { people: links } = (await (await post("/api/invites", { list: Object.keys(NAMES).map((e) => `${e}@example.com`).join("\n") })).json()) as { people: { email: string; url: string }[] }
  for (const e of ["ada", "eve", "gita"]) { // the others have not come yet: they can learn in a Class, and have no seat in a Simulation
    const api = await request.newContext({ baseURL: app })
    expect((await api.post("/api/invite/accept", { data: { token: links.find((x) => x.email.startsWith(e))!.url.split("#")[1], password: "learner horse battery" } })).ok()).toBe(true)
    await api.dispose()
  }
  for (const p of (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]) id[p.email.split("@")[0]] = p.id
  for (const [e, name] of Object.entries(NAMES)) await post(`/api/people/${id[e]}/name`, { name })
  id.day = await made("/api/classes", { name: "Day shift" })
  id.night = await made("/api/classes", { name: "Night shift" })
  id.new = await made("/api/classes", { name: "Harbor intake" })
  for (const e of ["ada", "ben", "cleo", "dev"]) await post(`/api/classes/${id.day}/learners`, { personId: id[e], learns: true })
  for (const e of ["dev", "eve", "finn", "gita"]) await post(`/api/classes/${id.night}/learners`, { personId: id[e], learns: true })
  for (const [name, list] of [["Finance", "ada ben"], ["Cybersecurity", "eve finn"], ["Logistics", "gita hana ivan"]]) {
    const org = await made("/api/organizations", { name, description: "", retired: false })
    await post(`/api/org/${org}/invites`, { list: list.split(" ").map((e) => `${e}@example.com`).join("\n") })
  }
})

test("two Classes and two more people become one roster, chosen by keyboard and through filters", async () => {
  await nav(page, "Teach", /^Classes/)
  await main(page).getByRole("link", { name: /^Harbor intake/ }).click()
  await main(page).getByRole("link", { name: /^People/ }).click()
  await page.getByRole("button", { name: "Add learners" }).click()
  const w = box(page), chosen = w.getByRole("region", { name: /^Selected/ })
  await w.getByLabel("Class", { exact: true }).selectOption("Day shift")
  await w.getByRole("button", { name: "Select these 4" }).press("Enter")
  await w.getByLabel("Class", { exact: true }).selectOption("Night shift")
  await w.getByRole("button", { name: "Select these 3" }).press("Enter") // one of the four is chosen already
  await w.getByLabel("Class", { exact: true }).selectOption("")
  await w.getByRole("searchbox", { name: "Find people" }).fill("alex roe")
  // Two people of one name are two lines, told apart by their address.
  await expect(w.getByRole("list", { name: "People to choose from" }).getByRole("listitem")).toHaveText([/Alex Roe \(eve\)/, /Alex Roe \(ivan\)/])
  await w.getByRole("checkbox", { name: /ivan@example\.com/ }).press("Space")
  await w.getByRole("searchbox", { name: "Find people" }).fill("june")
  await w.getByRole("checkbox", { name: /june@example\.com/ }).press("Space")
  await expect(chosen.getByText("8 of the 9 are not in the list as it shows now.")).toBeVisible()
  await expect(chosen.getByRole("listitem")).toHaveCount(9)

  // One taken out by keyboard, and back.
  await chosen.getByRole("button", { name: "Take out gita@example.com" }).press("Enter")
  await expect(chosen.getByRole("listitem")).toHaveCount(8)
  await chosen.getByRole("button", { name: "Undo" }).press("Enter")
  await expect(chosen.getByRole("listitem")).toHaveCount(9)
  await w.getByRole("searchbox", { name: "Find people" }).fill("")
  await w.getByLabel("Organization", { exact: true }).selectOption("Logistics")
  await expect(w.getByRole("list", { name: "People to choose from" }).getByRole("listitem")).toHaveCount(3)
  await checkAll(page, "the people picker")
  await shots(page, "picker")
  await chosen.getByRole("button", { name: "See what changes" }).press("Enter")
  await expect(box(page).getByText("9 people will change. Nothing is changed yet.")).toBeVisible()
  await shots(page, "picker-review")
  await box(page).getByRole("button", { name: "Add 9 people" }).press("Enter")
  await expect(box(page).getByText("9 people changed.")).toBeVisible()
  await box(page).getByRole("button", { name: "Close" }).last().press("Enter")
  const people = (await (await page.request.get("/api/people")).json()) as { email: string; classIds: number[] }[]
  expect(people.filter((p) => p.classIds.includes(id.new)).map((p) => p.email.split("@")[0]).sort()).toEqual(["ada", "ben", "cleo", "dev", "eve", "finn", "gita", "ivan", "june"])
  await shots(page, "class-people-new")
})

test("a Path becomes a Campaign of the Class, and a Simulation keeps its people when the Class changes", async () => {
  const draft = { title: "First week", courses: ["linux-first-steps", "linux-basics"] }
  const saved = (await (await post("/api/forge/paths", { draft })).json()) as { id: number }
  await post("/api/forge/paths/publish", { id: saved.id, revision: 1, draft })
  await nav(page, "Teach", /^Assignments/)
  await page.getByRole("link", { name: "New Campaign" }).click()
  await box(page).getByLabel(/Start from a Path/).selectOption({ label: "First week (2 Courses)" })
  await expect(box(page).getByLabel("Title", { exact: true })).toHaveValue("First week")
  await expect(box(page).getByRole("list", { name: "Chosen Courses, in order" }).getByRole("listitem")).toHaveText([/linux-first-steps/, /linux-basics/])
  await box(page).getByLabel("Goal", { exact: true }).fill("Find your way on a Linux server.")
  await box(page).getByLabel("Class", { exact: true }).selectOption(String(id.new))
  await shots(page, "campaign-from-path")
  await box(page).getByRole("button", { name: "Assign Campaign" }).click()
  await expect(main(page).getByRole("link", { name: /First week/ }).first()).toBeVisible()
  // Joining the Class now says what it gives.
  await page.goto(`/teach/classes/${id.new}?tab=people`)
  await page.getByRole("button", { name: "Add learners" }).click()
  await expect(box(page).getByRole("region", { name: /^Selected/ })).toContainText("First week")
  await page.keyboard.press("Escape")

  const { blueprintId } = ((await (await page.request.get("/api/forge/scenarios/choices")).json()) as { blueprintId: number; target: string }[]).find((c) => /Kali desktop/i.test(c.target))!
  const scenario = await made("/api/forge/scenarios", { name: "Team practice", description: "Explore the workstation", blueprintId })
  await page.goto(`/teach/simulations?scenario=${scenario}`)
  await page.getByLabel("Start time").fill("2099-12-30T12:00")
  await page.getByRole("button", { name: "Choose participants" }).click()
  await expect(main(page).getByText("whoever joins or leaves a Class later changes nothing here", { exact: false })).toBeVisible()
  await page.getByLabel("Class", { exact: true }).selectOption("Harbor intake")
  // Whoever has not used the invite is there, with the reason, and is not taken with the group.
  await expect(page.getByRole("checkbox", { name: /ben@example\.com/ })).toBeDisabled()
  await page.getByRole("button", { name: "Select these 3" }).click()
  await shots(page, "simulation-picker")
  await page.getByRole("button", { name: "Review capacity" }).click()
  await page.getByRole("button", { name: "Schedule Simulation" }).click()
  await expect(page).toHaveURL(/id=\d+/)
  const run = new URL(page.url()).searchParams.get("id")
  const roster = async () => ((await (await page.request.get(`/api/teach/simulations/${run}`)).json()) as { seats: { personId: number }[] }[])[0].seats.map((s) => s.personId).sort()
  const before = await roster()
  expect(before).toEqual([id.ada, id.eve, id.gita].sort())

  // Eve leaves the Class and June, who learned in it, stays: the Class changes, and the run keeps its three seats.
  await post(`/api/classes/${id.new}/learners`, { personId: id.eve, learns: false })
  expect(await roster()).toEqual(before)
  const eve = await request.newContext({ baseURL: app })
  await eve.post("/api/login", { data: { email: "eve@example.com", password: "learner horse battery" } })
  expect(await (await eve.get("/api/learn/simulations")).json()).toHaveLength(1)
  expect(JSON.stringify(await (await eve.get("/api/home")).json())).not.toContain("Find your way on a Linux server.")
  await eve.dispose()
})
