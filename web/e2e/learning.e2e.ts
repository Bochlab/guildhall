import { checkAll } from "./check"
import { expect } from "@playwright/test"
import { test } from "./server"
import { admin, onAdminPage, page, person, shots } from "./staff"

onAdminPage(async () => {})

test("My Learning is directly below Home for learners and staff", async () => {
  const learner = await person("reed@example.com", {})
  for (const p of [learner, page]) {
    await p.goto("/")
    const nav = p.getByRole("navigation", { name: "Main" })
    await expect(nav.getByRole("link").nth(1)).toHaveText("My Learning")
    await p.getByRole("main").getByRole("link", { name: "My Learning", exact: true }).click()
    await expect(p).toHaveURL(/\/learning$/)
    for (const section of ["Saved", "Results", "Current"]) {
      await p.getByRole("navigation", { name: "My Learning" }).getByRole("link", { name: section }).click()
      await expect(p.getByRole("heading", { name: "My Learning" })).toBeVisible()
    }
    await nav.getByRole("link", { name: "Simulations" }).click()
    await expect(p.getByText("No invitations yet")).toBeVisible()
    await nav.getByRole("link", { name: "Profile" }).click()
    await p.getByRole("main").getByRole("link", { name: "My Learning" }).click()
    await expect(p.getByRole("heading", { name: "My Learning" })).toBeVisible()
    if (p === learner) await shots(p, "learning-empty")
  }
})

test("Saved keeps unavailable releases removable and reports blocked storage", async () => {
  const p = await person("willow@example.com", {})
  await p.goto("/learning/saved")
  const me = await (await p.request.get("/api/me")).json()
  await p.evaluate(id => localStorage.setItem("guildhall-saved-" + id, "701,702-703"), me.id)
  await p.reload()
  await expect(p.getByText("Unavailable Course")).toBeVisible({ timeout: 3000 })
  await expect(p.getByText("Unavailable Path")).toBeVisible()
  await shots(p, "saved-unavailable")
  await p.getByRole("button", { name: /Remove Unavailable Course/ }).click()
  await expect(p.getByText("Unavailable Course")).toHaveCount(0)
  expect((await p.request.post("/api/logout")).ok()).toBe(true)
  expect((await p.request.post("/api/login", { data: admin })).ok()).toBe(true)
  await p.reload()
  await expect(p.getByText("Nothing saved yet")).toBeVisible()
  await expect(p.getByText("Unavailable Path")).toHaveCount(0)
  await p.addInitScript(() => Object.defineProperty(window, "localStorage", { get() { throw new Error("Denied") } }))
  await p.reload()
  await expect(p.getByRole("alert")).toContainText("storage")
  await expect(p.getByText("Nothing saved yet")).toHaveCount(0)
  await p.context().close()
})

test("busy Home has one live action, a closing Course and every endangered Range", async () => {
  const p = await person("mica@example.com", {})
  const today = (await (await p.request.get("/api/home")).json()).today
  const grant = { kind: "course", slug: "signals", style: "course", title: "Signals", id: 1, open: true, units: [], unitsPassed: 0, unitsTotal: 2, dueOn: "", opensOn: "", closesOn: today, createdBy: "", pastDue: false }
  const runs = Array.from({ length: 5 }, (_, i) => ({ name: i === 1 ? "First expiry" : i < 3 ? "Handoff" : "Blocked " + i, description: "Review the handoff log.", id: i + 1, scenarioId: 1, startsAt: "2026-01-01T09:00:00Z", state: "live", seats: [{ state: i < 3 ? "deployed" : "failed", rangeId: i + 1 }] }))
  const ranges = [3,2,4,5,6,0.6,0.8].map((hours,i) => ({
    id: i+1, number: i+1, blueprint: i < 5 ? "Training desktop" : "Practice " + i, blueprintVersion: "1", owner: "mica@example.com", state: i === 3 || i === 4 ? "failed" : "deployed",
    warning: hours < 1, extended: false, error: "", simulation: i < 5, createdAt: new Date().toISOString(), since: new Date().toISOString(), endsAt: new Date(Date.now()+hours*3600000).toISOString(),
  }))
  await p.route("**/api/learn/simulations", r => r.fulfill({ json: runs }))
  await p.route("**/api/home", r => r.fulfill({ json: { today, assigned: [grant, { ...grant, id: 2, title: "Pending", slug: "pending", style: "exam", examState: "review" }] } }))
  await p.route("**/api/ranges", r => r.fulfill({ json: ranges }))
  await p.goto("/")
  await expect(p.getByRole("link", { name: "Join Simulation" })).toHaveAttribute("href", "/ranges?range=2", { timeout: 3000 })
  await expect(p.getByText(/5 live · 3 ready · 2 need help/)).toBeVisible()
  await expect(p.getByText(/Blocked 3/)).toBeVisible()
  await expect(p.getByText("closes today")).toBeVisible()
  await expect(p.getByRole("alert").getByRole("link", { name: /Open Ranges/ })).toHaveCount(2)
  await expect(p.locator("main .btn.primary")).toHaveCount(1)
  await checkAll(p, "busy Home")
  await shots(p, "home-busy")
  await p.goto("/learning")
  await expect(p.getByRole("list").getByText("Waiting for review")).toBeVisible()
  await checkAll(p, "busy Current")
  await shots(p, "learning-busy")
  await p.goto("/simulations")
  await expect(p.getByRole("link", { name: "Join Simulation" })).toHaveCount(3)
  await checkAll(p, "invitation directory")
  await shots(p, "simulations")
  await p.context().close()
})

test("Agenda keeps assignment days and local session times across the clock change and Back", async () => {
  const p = await person("lark@example.com", {})
  await p.clock.setFixedTime(new Date("2027-03-13T20:00:00Z"))
  const zone = await p.context().newCDPSession(p)
  await zone.send("Emulation.setTimezoneOverride", { timezoneId: "America/New_York" })
  const grant = { kind: "course", slug: "signals", style: "course", title: "Signals", id: 4, open: true, units: [], unitsPassed: 0, unitsTotal: 2, dueOn: "2027-03-14", opensOn: "", closesOn: "2027-03-16", createdBy: "", pastDue: false }
  const runs = ["2027-03-14T07:01:00Z", "2027-03-14T04:55:00Z", "2027-03-14T06:59:00Z"].map((startsAt, i) => ({
    id: 1+i, name: ["Morning", "Late shift", "Before sunrise"][i], state: "scheduled", startsAt, description: "", seats: [],
  }))
  await p.route("**/api/home", r => r.fulfill({ json: { today: "2027-03-13", assigned: [grant] } }))
  await p.route("**/api/learn/simulations", r => r.fulfill({ json: runs }))
  await p.goto("/")
  const calendar = p.getByRole("region", { name: "Assignment calendar" })
  await expect(calendar.getByRole("link", { name: "Full agenda" })).toBeVisible()
  await expect(calendar.getByRole("listitem").first()).toContainText("Late shift")
  const day = calendar.getByRole("button", { name: /14 Mar.*3 scheduled/ })
  await day.click()
  await calendar.getByRole("link", { name: /Open 14 Mar/ }).click()
  await expect(p).toHaveURL(/learning\/agenda\?day=2027-03-14/)
  await expect(calendar.getByRole("listitem")).toHaveCount(3)
  await expect(calendar.getByRole("listitem").first()).toContainText("Signals")
  await expect(calendar.getByRole("listitem").nth(1)).toContainText("01:59 EST")
  await expect(calendar.getByRole("listitem").last()).toContainText("03:01 EDT")
  await checkAll(p, "selected day")
  await shots(p, "learning-agenda", () => p.evaluate(() => window.scrollTo(0, 0)))
  const link = calendar.getByRole("link", { name: /Before sunrise/ })
  await link.click()
  await expect(p.locator("#simulation-3")).toBeFocused()
  await p.goBack()
  await expect(link).toBeFocused()
  await p.goBack()
  await expect(day).toHaveAttribute("aria-pressed", "true")
  await expect(calendar.getByRole("link", { name: /Open 14 Mar/ })).toBeFocused()
  await p.context().close()
})
