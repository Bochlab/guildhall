import { expect, type Page } from "@playwright/test"
import type { Range } from "../src/api/types"
import { checkAll } from "./check"
import { test } from "./server"
import { admin, onAdminPage, page, shots } from "./staff"

// What a page does while Guildhall does not answer, and what a tab in the back tells of a Range that comes up.

onAdminPage(async () => {})

const again = (p: Page) => p.evaluate(() => window.dispatchEvent(new Event("visibilitychange"))) // as a return to the tab reads again

test("a page stays while Guildhall does not answer, with what was typed, and goes on by itself", async () => {
  await page.goto("/teach/classes")
  await page.getByRole("button", { name: "New Class" }).click()
  const name = page.getByLabel("Name")
  await name.fill("Evening shift")
  await page.route("**/api/setup", (r) => r.abort())
  await page.route("**/api/classes", (r) => r.abort())
  await page.waitForTimeout(5_100) // an answer serves five seconds
  await again(page)
  const says = page.getByText("Guildhall does not answer. This page is connecting again")
  await expect(says).toContainText("connecting again")
  await expect(name).toHaveValue("Evening shift")
  await checkAll(page, "a page without its server")
  await shots(page, "no-connection")
  const failed = page.getByRole("button", { name: "Retry", includeHidden: true })
  await expect(failed).toHaveCount(1)
  await page.unroute("**/api/classes")
  await page.unroute("**/api/setup")
  await expect(says).toHaveCount(0, { timeout: 15_000 })
  await expect(failed).toHaveCount(0) // what could not be read is read again
  await expect(name).toHaveValue("Evening shift")
})

test("a page opened while Guildhall does not answer comes by itself once it does", async () => {
  const p = await page.context().newPage()
  await p.route("**/api/setup", (r) => r.abort())
  await p.goto("/teach/classes")
  await expect(p.getByText("Guildhall does not answer")).toBeVisible()
  await shots(p, "no-connection-first")
  await p.unroute("**/api/setup")
  await expect(p.getByRole("heading", { level: 1, name: "Classes" })).toBeVisible({ timeout: 15_000 })
  await p.close()
})

test("a Range that is ready says so in a tab in the back, to a screen reader and as a notice of the browser", async () => {
  const p = await page.context().newPage()
  await p.addInitScript(() => {
    const told: string[] = []
    let may = "default"
    class Notice { static get permission() { return may } static requestPermission = async () => (may = "granted"); close() {} onclick = null; constructor(title: string, o?: { body?: string }) { told.push(`${title}|${o?.body}`) } }
    Object.assign(window, { Notification: Notice, told })
  })
  let state = "deploying"
  const at = new Date().toISOString()
  const range = () => ({ id: 71, number: 71, blueprint: "Practice", owner: admin.email, blueprintVersion: "1", state, error: "", createdAt: at, since: at, extended: false, warning: false,
    progress: { step: 6, steps: 9, says: "Setting up the domain", began: at, usualSeconds: 1500 } } satisfies Range)
  await p.route("**/api/ranges", (r) => r.fulfill({ json: [range()] }))
  await p.goto("/ranges")
  await p.getByRole("button", { name: "Tell me when it is ready" }).click()
  await expect(p.getByText("Your browser tells you when it is ready.")).toBeVisible()
  await expect(p.getByText("Setting up the domain, step 6 of 9")).toBeVisible()
  await expect(p.getByText(/^Usually ready in about 25 min\. \d+ min \d+ s so far\.$/)).toBeVisible()
  await checkAll(p, "a Range that comes up")
  await shots(p, "tell-me")
  await p.evaluate(() => { Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "hidden" }); document.dispatchEvent(new Event("visibilitychange")) })
  state = "deployed"
  await expect(p).toHaveTitle(/^Ready: Practice/, { timeout: 30_000 })
  await expect(p.locator("[aria-live=polite]").filter({ hasText: "Your Range Practice is ready." })).toBeAttached()
  expect(await p.evaluate(() => (window as unknown as { told: string[] }).told)).toEqual(["Your Range is ready|Practice"])
  // Looked at again, the tab has its own name back.
  await p.evaluate(() => { Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "visible" }); document.dispatchEvent(new Event("visibilitychange", { bubbles: true })) })
  await expect(p).toHaveTitle(/^Ranges/)
  await p.close()
})
