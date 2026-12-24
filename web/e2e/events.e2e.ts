import { expect, type Page } from "@playwright/test"
import { test } from "./server"
import { approvedSeed, onAdminPage, page, post } from "./staff"

// One event stream per page tells of what changed. Over plain HTTP a browser has six connections for all its tabs.

onAdminPage(async () => {})

/** What the browser does when a tab goes behind another: headless pages are always shown. */
const show = (p: Page, on: boolean) => p.evaluate((state) => {
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => state })
  document.dispatchEvent(new Event("visibilitychange"))
}, on ? "visible" : "hidden")

const waits = (p: Page) => p.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /^Assignments/ })

test("eight tabs over one address each load and act, and the one shown gets what changed", async () => {
  const context = page.context()
  const tabs: Page[] = []
  for (let i = 0; i < 8; i++) {
    const p = await context.newPage()
    await p.goto("/teach/assignments")
    await expect(waits(p)).toBeVisible()
    await expect(p.getByRole("heading", { level: 1, name: "Assignments" })).toBeVisible()
    tabs.push(p)
    if (i < 7) await show(p, false)
  }
  const shown = tabs[7], hidden = tabs[0]
  const reads: string[] = []
  hidden.on("request", (r) => { if (r.url().includes("/api/")) reads.push(new URL(r.url()).pathname) })
  await shown.goto("/admin/people")
  await expect(shown.getByRole("heading", { level: 1, name: "People" })).toBeVisible()
  await shown.waitForTimeout(1_000) // its stream is open
  // Someone else's doing shows without a reload, where it is looked at.
  await post("/api/invites", { list: "eighth@example.com" })
  await expect(shown.getByText("eighth@example.com").filter({ visible: true }).first()).toBeVisible({ timeout: 10_000 })
  expect(reads).toEqual([])
  // A tab in the back still answers a click, and shown again it follows once more.
  await hidden.getByRole("link", { name: "Classes" }).first().click()
  await expect(hidden.getByRole("heading", { level: 1, name: "Classes" })).toBeVisible()
  const opened = hidden.waitForRequest((r) => r.url().includes("/api/events?"))
  await show(shown, false)
  await show(hidden, true)
  await opened
  for (const p of tabs) await p.close()
})

test("an answer the server was too busy to give is asked for again, with no new word from it", async () => {
  const p = await page.context().newPage()
  await p.goto("/admin/people")
  await expect(p.getByRole("heading", { level: 1, name: "People" })).toBeVisible()
  await p.waitForTimeout(1_000)
  let failed = 0
  await p.route("**/api/people/page?*", (r) => (failed++ ? r.continue() : r.fulfill({ status: 503, json: { error: "Guildhall is busy." } })))
  await post("/api/invites", { list: "busy@example.com" })
  await expect(p.getByRole("alert")).toContainText("Guildhall is busy.", { timeout: 10_000 })
  await expect(p.getByText("busy@example.com").filter({ visible: true }).first()).toBeVisible({ timeout: 10_000 })
  await expect(p.getByRole("alert")).toHaveCount(0)
  await p.close()
})

test("a page whose stream is held back on its way reads by itself", async () => {
  const p = await page.context().newPage()
  await p.clock.install()
  await p.route("**/api/events?*", () => {}) // as a proxy does that waits for the end
  await p.goto("/admin/people")
  await expect(p.getByRole("heading", { level: 1, name: "People" })).toBeVisible()
  await p.waitForTimeout(500)
  await p.clock.runFor(11_000)
  await post("/api/invites", { list: "held@example.com" })
  await p.clock.runFor(61_000)
  await expect(p.getByText("held@example.com").filter({ visible: true }).first()).toBeVisible()
  await p.close()
})

test("a page refused a stream reads by itself, and says nothing is wrong", async () => {
  const p = await page.context().newPage()
  await p.clock.install()
  await p.route("**/api/events?*", (r) => r.fulfill({ status: 429, json: { error: "too many pages of yours are open: close some" } }))
  await p.goto("/admin/people")
  await expect(p.getByRole("heading", { level: 1, name: "People" })).toBeVisible()
  await p.waitForTimeout(500)
  await post("/api/invites", { list: "later@example.com" })
  await p.clock.runFor(61_000)
  await expect(p.getByText("later@example.com").filter({ visible: true }).first()).toBeVisible()
  await expect(p.getByRole("alert")).toHaveCount(0)
  await p.close()
})

test("a build and a power change made elsewhere show by themselves", async () => {
  test.setTimeout(90_000)
  await approvedSeed()
  const p = await page.context().newPage()
  await p.clock.install()
  await p.goto("/admin/ludus/content")
  const row = p.getByRole("row", { name: /kali-x64-desktop-template/ })
  await expect(row).toBeVisible()
  await expect(row.getByText("Building", { exact: false })).toHaveCount(0)
  await p.route("**/api/dependencies", async (r) => {
    const all = (await (await r.fetch()).json()) as { name: string; build: string }[]
    await r.fulfill({ json: all.map((d) => (d.name === "kali-x64-desktop-template" ? { ...d, build: "building" } : d)) })
  })
  await p.clock.runFor(61_000)
  await expect(p.getByText("Building 1 template.")).toBeVisible()

  const designs = (await (await page.request.get("/api/blueprints")).json()) as { id: number; slug: string }[]
  const { id } = (await (await post("/api/ranges", { blueprintId: designs.find((b) => b.slug === "kali-desktop")!.id })).json()) as { id: number }
  const range = async (path = "") => (await (await page.request.get(`/api/ranges/${id}${path}`)).json())
  await expect.poll(async () => (await range()).state, { timeout: 30_000 }).toBe("deployed")
  await p.goto(`/ranges?range=${id}`)
  await expect(p.getByRole("button", { name: "Power off" })).toBeVisible()
  await post(`/api/ranges/${id}/power`, { on: false })
  const on = async () => ((await range("/topology")).vms as { router: boolean; poweredOn: boolean }[]).some((v) => !v.router && v.poweredOn)
  await expect.poll(on, { timeout: 30_000 }).toBe(false)
  await p.clock.runFor(61_000)
  await expect(p.getByRole("button", { name: "Power on" })).toBeVisible()
  await p.close()
})
