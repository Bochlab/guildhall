import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { admin, approvedSeed, nav, onAdminPage, page, openPerson, shots } from "./staff"

// What only an Admin does: single sign-on, outside Ranges, record readers, their Ludus key, Health and everyone's logins.

onAdminPage(approvedSeed)

test("an Admin links their own single sign-on on purpose", async ({ browser }) => {
  // The provider signs in the Admin's email; the account has a password and never chose this sign-in.
  const sso = async () => {
    const p = await (await browser.newContext()).newPage()
    await p.goto("/api/oidc/login")
    return p
  }
  let visitor = await sso()
  await expect(visitor).toHaveURL(/\/login\?sso_error=not-linked$/)
  await expect(visitor.getByRole("alert")).toContainText("not linked to your single sign-on")
  await checkAll(visitor, "login refused for an unlinked account")
  await visitor.context().close()

  const people = await openPerson(page, "admin@example.com")
  const allow = people.getByRole("button", { name: "Allow SSO link for admin@example.com" })
  await expect(allow).toHaveAccessibleDescription(/their next single sign-on/)
  await allow.press("Enter")
  await expect(people.getByText("SSO link open")).toBeVisible()
  await expect(people.getByText(/The next unlinked identity/)).toBeVisible()
  await expect(people.getByRole("button", { name: /^Close SSO link/ })).toHaveAccessibleDescription(/until you close the link/)
  await checkAll(page, "a person with an SSO link open")
  await shots(page, "people-sso-open")

  visitor = await sso()
  await expect(visitor).toHaveURL(/:\d+\/$/)
  await expect(visitor.getByRole("heading", { level: 1, name: /^Welcome( back)?, admin$/ })).toBeVisible()
  await visitor.context().close()
  await page.reload()
  await expect(people.getByText("SSO linked")).toBeVisible()
  await expect(people.getByText("SSO link open")).toBeHidden()
  await expect(allow).toHaveAccessibleDescription(/different identity with this verified email/)
  await shots(page, "people-sso-linked")
})

test("an Admin tracks Ranges made outside Guildhall, which show read-only", async () => {
  const track = async (on: boolean) => {
    await page.goto("/admin/settings")
    const sw = page.getByLabel("Track Ranges made outside Guildhall")
    await expect(sw).toBeChecked({ checked: !on })
    await sw.setChecked(on)
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByText("Saved.")).toBeVisible()
    // Right now follows the next sweep without leaving the page.
    await expect(page.locator("dt:text-is('Made outside Guildhall') + dd")).toHaveText(on ? "1" : "not tracked", { timeout: 15_000 })
  }
  // What the Forge may keep is the one limit that is on.
  await page.goto("/admin/settings")
  await expect(page.getByLabel("Forge storage", { exact: true })).toBeChecked()
  await expect(page.getByLabel("Server Budget", { exact: true })).not.toBeChecked()
  await page.getByLabel("Forge storage in GB").fill("5")
  await page.getByRole("button", { name: "Save" }).click()
  await expect(page.getByText("Saved.")).toBeVisible()
  await shots(page, "settings")

  // Off on a fresh install: the Range a staff key made is not shown.
  await page.goto("/admin/ludus/ranges")
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible()
  await page.waitForLoadState("networkidle")
  await expect(page.getByRole("list", { name: "Ranges made outside Guildhall" })).toBeHidden()

  await track(true)
  await page.goto("/admin/ludus/ranges")
  const outside = page.getByRole("list", { name: "Ranges made outside Guildhall" })
  await expect(outside.getByText("cli-probe")).toBeVisible({ timeout: 15_000 })
  await expect(outside.getByText("No owner in Ludus")).toBeVisible()
  await expect(outside.getByRole("button")).toHaveCount(0)
  await checkAll(page, "Ranges made outside Guildhall")

  await track(false)
  await page.goto("/admin/ludus/ranges")
  await expect(outside).toBeHidden({ timeout: 15_000 })
})

test("an Admin adds a reader of the learning records, removes it, and turns the copy on and off", async () => {
  await page.goto("/admin/settings/records")
  const readers = page.getByRole("region", { name: "Record readers" })
  await expect(readers.getByText("No other system can read the records.")).toBeVisible()
  await readers.getByLabel("Name").fill("Warehouse")
  await readers.getByRole("button", { name: "Add reader" }).click()
  const made = readers.getByRole("status").filter({ hasText: "Warehouse can read now." })
  await expect(made).toBeVisible()
  const [key, secret] = await made.locator("code").allInnerTexts()
  await checkAll(page, "a reader just made")
  const read = () => page.request.get("/xapi/statements", { headers: { Authorization: `Basic ${btoa(`${key}:${secret}`)}`, "X-Experience-API-Version": "1.0.3" } })
  expect((await read()).status()).toBe(200)
  await page.reload() // the secret was shown once
  await expect(readers.getByRole("list").getByText(/last read/)).toBeVisible()
  await expect(page.getByText(secret)).toHaveCount(0)
  // Busy, a window stays whatever is pressed; what the server refused shows in it; closed, the focus is where it was.
  let answer = () => {}
  const held = new Promise<void>((r) => { answer = r })
  await page.route("**/api/settings/records/readers/*/delete", async (r) => { await held; await r.fulfill({ status: 503, json: { error: "try again" } }) }, { times: 1 })
  const remove = readers.getByRole("button", { name: "Remove Warehouse" }), win = page.getByRole("dialog", { name: "Remove Warehouse?" })
  await remove.click()
  await win.getByRole("button", { name: "Remove reader" }).click()
  await expect(win.getByRole("button", { name: "Cancel" })).toBeDisabled()
  for (let i = 0; i < 3; i++) await page.keyboard.press("Escape")
  await page.mouse.click(5, 5)
  await expect(win).toBeVisible()
  answer()
  await expect(win.getByRole("alert")).toHaveText("try again")
  await page.keyboard.press("Escape")
  await expect(win).toHaveCount(0)
  await expect(remove).toBeFocused()
  await remove.click()
  await win.getByRole("button", { name: "Remove reader" }).click()
  await expect(readers.getByText("No other system can read the records.")).toBeVisible()
  expect((await read()).status()).toBe(401)

  const copy = page.getByRole("form", { name: "Forward to another LRS" })
  await expect(copy.getByLabel("Forward new statements")).not.toBeChecked()
  await copy.getByLabel("Forward new statements").check()
  await copy.getByLabel("xAPI endpoint").fill("https://localhost:9/xapi/")
  await copy.getByLabel("Key").fill("guildhall")
  await copy.getByLabel("Secret").fill("not shown again")
  await copy.getByRole("button", { name: "Apply" }).click()
  await expect(copy.getByText("Applied.")).toBeVisible()
  await expect(copy.getByText("Waiting")).toBeVisible()
  await expect(copy.getByLabel("Secret")).toHaveValue("")
  await checkAll(page, "the copy to another LRS on")
  // Nothing waits: a change needs no question. Told that something does, the page asks before any is dropped.
  await copy.getByLabel("xAPI endpoint").fill("https://localhost:9/other")
  await copy.getByLabel("Secret").fill("not shown again")
  await copy.getByRole("button", { name: "Apply" }).click()
  await expect(copy.getByText("https://localhost:9/other")).toBeVisible()
  await page.route("**/api/settings/records", async (r) => {
    const res = await r.fetch(), body = await res.json()
    await r.fulfill({ response: res, json: { ...body, copy: { ...body.copy, waiting: body.copy.enabled ? 3 : 0 } } })
  })
  await page.reload()
  const sent: { enabled: boolean; url: string; keepWaiting: boolean }[] = []
  page.on("request", (r) => { if (r.url().endsWith("/api/settings/records/copy")) sent.push(r.postDataJSON()) })
  const ask = page.getByRole("dialog")
  await copy.getByLabel("xAPI endpoint").fill("https://localhost:9/third")
  await copy.getByLabel("Secret").fill("not shown again")
  await copy.getByRole("button", { name: "Apply" }).click()
  await expect(ask.getByText("3 statements still wait to be sent.")).toBeVisible()
  await expect(ask.getByLabel("Send what waits to the new address")).toBeChecked()
  await checkAll(page, "forwarding, a new address while some wait")
  await ask.getByRole("button", { name: "Cancel" }).click()
  expect(sent).toEqual([])
  await copy.getByRole("button", { name: "Apply" }).click()
  await ask.getByRole("button", { name: "Change and send them there" }).click()
  await expect(ask).toBeHidden()
  await expect(copy.getByText("https://localhost:9/third")).toBeVisible()
  await copy.getByLabel("Forward new statements").uncheck()
  await copy.getByRole("button", { name: "Apply" }).click()
  await ask.getByRole("button", { name: "Stop and drop 3 statements" }).click()
  await expect(copy.getByText("Waiting")).toBeHidden()
  expect(sent.map((s) => [s.enabled, s.url, s.keepWaiting])).toEqual([[true, "https://localhost:9/third", true], [false, "https://localhost:9/third", false]])
  await page.unrouteAll({ behavior: "wait" })
})

test("staff see their own Ludus key once", async () => {
  await page.goto("/profile")
  // Before the button: asking for a key takes the account out of graded Exams, even if none appears: with the key they
  // could read or change what the Exam is graded by.
  await expect(page.getByText(/once you ask for one, this account can no longer sit such an Exam, even if no key appears/)).toBeVisible()
  // A screen reader hears it on the button, before pressing it.
  await expect(page.getByRole("button", { name: "Show my Ludus key" })).toHaveAccessibleDescription(/no longer sit such an Exam, even if no key appears/)
  await page.getByRole("button", { name: "Show my Ludus key" }).click()
  await expect(page.getByLabel(/Run this in your shell/)).toHaveValue(/LUDUS_API_KEY='fake-user-key-/)
  await checkAll(page, "Ludus key")
})

test("Health counts what needs attention, and a failed read shows neither success nor actions", async () => {
  type Row = { name: string; state: string; value?: string; detail?: string; action?: string; counts?: { name: string; value: number }[] }
  const real = (await (await page.request.get("/api/health")).json()) as { checkedAt: string; services: Row[]; work: Row[] }
  const ok = { ...real, services: real.services.map((s) => ({ ...s, state: "ok" })), work: real.work.map((w) => ({ ...w, state: "ok", action: "" })) }
  ok.services.push({ name: "HTTPS certificate", state: "ok", value: "until 2035-12-26T00:05:00Z", detail: "Both ports use a certificate that expires at 2035-12-26T00:05:00Z." })
  const oneService = { ...ok, services: ok.services.map((s) => (s.name === "Tunnel into Ranges" ? { ...s, state: "down", value: "down", detail: "The tunnel is down.", recovery: "Fix it." } : s)) }
  const both = { ...oneService, work: ok.work.map((w) => (w.name === "Grading" ? { ...w, state: "degraded", action: "grades", counts: [{ name: "waiting", value: 0 }, { name: "failed", value: 3 }] } : w)) }
  let answer: object | null = ok
  await page.route("**/api/health", (r) => (answer ? r.fulfill({ json: answer }) : r.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: "The health check did not answer in time; try again in a moment" }) })))
  await nav(page, "Admin", /^Health/)
  await expect(page.getByText("of the 5.0 GB it may")).toBeVisible()
  await expect(page.getByText(/^until (25|26) Dec( 2035)? \d{2}:\d{2}$/)).toBeVisible()
  const details = page.getByRole("checkbox", { name: "Show details for passing checks" })
  await details.press("Space")
  await expect(details).toBeChecked()
  await expect(page.getByText(/Both ports use a certificate/)).not.toHaveClass(/sr-only/)
  await checkAll(page, "Health with details")
  await shots(page, "health-details")
  await details.uncheck()
  const status = page.getByRole("status").first()
  await expect(status).toContainText("Every service Guildhall uses answers")

  answer = oneService
  await page.getByRole("button", { name: "Check again" }).click()
  await expect(status).toContainText("1 service needs attention.")

  answer = both
  await page.getByRole("button", { name: "Check again" }).click()
  await expect(status).toContainText("1 service and 1 kind of work need attention.")
  const run = page.getByRole("button", { name: "Grade again for Grading" })
  await expect(run).toBeVisible()

  // The read fails: the last rows stay, marked out of date, with no success wording and no action on them.
  answer = null
  await page.getByRole("button", { name: "Check again" }).click()
  await expect(page.getByRole("alert").getByText("Cannot read the health of the services")).toBeVisible()
  await expect(status).toContainText("may be out of date")
  await expect(page.getByText(/need attention|Every service Guildhall uses answers/)).toHaveCount(0)
  await expect(run).toHaveCount(0)
  await checkAll(page, "Health after a failed read")

  answer = ok
  // One retry: the page's own Check again.
  await expect(page.getByRole("alert").getByRole("button")).toHaveCount(0)
  await expect(page.getByRole("button", { name: /^Retry/ })).toHaveCount(0)
  await page.getByRole("button", { name: "Check again" }).click()
  await expect(status).toContainText("Every service Guildhall uses answers")
  await expect(page.getByRole("alert")).toHaveCount(0)
  await page.unroute("**/api/health")
})

test("an Admin signs everyone else out, and stays in", async ({ browser }) => {
  const other = await (await browser.newContext()).newPage()
  await other.goto("/login")
  await other.getByLabel("Email").fill(admin.email)
  await other.getByLabel("Password").fill(admin.password)
  await other.getByRole("button", { name: "Sign in" }).click()
  await expect(other).toHaveURL(/:\d+\/$/)

  await page.goto("/admin/people")
  await page.getByRole("button", { name: "Sign everyone out" }).click()
  const ask = page.getByRole("dialog", { name: "Sign everyone out?" })
  await expect(ask).toContainText("except in this browser")
  await checkAll(page, "sign everyone out confirmation")
  await ask.getByRole("button", { name: "Sign everyone out" }).click()
  await expect(ask).toBeHidden()
  await expect(page.getByRole("status").getByText(/Signed everyone else out: \d+ logins? ended/)).toBeVisible()
  await checkAll(page, "People after signing everyone out")

  expect((await other.request.get("/api/me")).status()).toBe(401)
  await other.reload()
  await expect(other).toHaveURL(/\/login/)
  await other.context().close()
  await page.reload()
  await expect(page.getByRole("heading", { level: 1, name: "People" })).toBeVisible()
})
