import type { Status } from "../src/api/types"
import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test, vmFilesURL } from "./server"
import { admin, approveAlone, publish, shots as shotsOf } from "./staff"

// The connection to Ludus: entered at setup, changed on the Admin page Ludus.

const KEY = "guildhall.fake-ludus-admin-key" // fakeludus.Key

/** shots with nothing focused, scrolled through once so that the whole page is painted. */
const shots = (p: Page, name: string) => shotsOf(p, name, () => p.evaluate(async () => {
  (document.activeElement as HTMLElement | null)?.blur()
  scrollTo(0, document.body.scrollHeight)
  await new Promise((r) => setTimeout(r, 300))
  scrollTo(0, 0)
}))

/** Ludus shows a certificate nobody confirmed, so Guildhall stops calling it, as before the first setup. Returns its fingerprint. */
async function newCertificate(page: Page) {
  const fingerprint = await (await page.request.post(new URL("/ludus-new-certificate", vmFilesURL).href)).text()
  await expect.poll(async () => (await (await page.request.get("/api/status")).json()).ludusProblem).toContain("certificate changed")
  return fingerprint
}

test.describe.configure({ mode: "serial" })

test.beforeEach(async ({ page }) => {
  if ((await (await page.request.get("/api/setup")).json()).needed)
    expect((await page.request.post("/api/setup", { data: { token: process.env.GUILDHALL_SETUP_TOKEN, ...admin } })).status()).toBe(201)
  expect((await page.request.post("/api/login", { data: admin })).status()).toBe(200)
})

test("the setup step shows the fingerprint before the key is sent", async ({ page }) => {
  const fingerprint = await newCertificate(page)
  const bodies: string[] = []
  page.on("request", (r) => { if (r.method() === "POST") bodies.push(`${new URL(r.url()).pathname} ${r.postData()}`) })

  // Every page says what is missing, and leads to it.
  await page.goto("/")
  await expect(page.getByRole("status").filter({ hasText: "No Range can launch." })).toBeVisible()
  const away = { ludusVersion: "", ludusProblem: "", usage: (await (await page.request.get("/api/status")).json()).usage } satisfies Status
  await page.route("**/api/status", (r) => r.fulfill({ json: away }))
  await page.goto("/ranges")
  await expect(page.getByRole("status").filter({ hasText: "Ludus does not answer." })).toBeVisible()
  await page.unrouteAll()
  await page.goto("/admin")
  await expect(page.getByRole("region", { name: "Room" })).toContainText("not connected")
  await page.goto("/setup/ludus")
  const url = page.getByLabel("Ludus URL")
  const ludus = await url.inputValue()
  await checkAll(page, "Ludus setup")
  await shots(page, "setup-ludus")

  // What is wrong is said on the form, which keeps what was entered.
  await url.fill(ludus.replace("https", "http"))
  await page.getByLabel("Admin API key").fill("fake.wrong")
  await page.getByRole("button", { name: "Check the server" }).click()
  await expect(page.getByRole("alert")).toContainText("must be an https:// address")
  await url.fill(ludus.replace("127.0.0.1", "localhost")) // an address nobody confirmed a certificate for
  await page.getByRole("button", { name: "Check the server" }).click()
  await expect(page.getByRole("heading", { name: "Is this your Ludus server?" })).toBeFocused()
  await expect(page.getByText(fingerprint)).toBeVisible()
  await expect(page.getByText(/^\d{4}-\d\d-\d\d$/)).toBeVisible()
  expect(bodies.join("\n"), "the key left the browser before the fingerprint was confirmed").not.toContain("fake.wrong")
  await checkAll(page, "Ludus certificate")
  await shots(page, "setup-ludus-certificate")
  await page.getByRole("button", { name: "It matches, send the key" }).click()
  await expect(page.getByRole("alert")).toContainText("Ludus refused the key (Invalid API key)")
  await expect(page.getByLabel("Admin API key")).toBeFocused()

  // At the address an Admin confirmed another certificate for, the main button is the one that sends nothing.
  await url.fill(ludus)
  await page.getByLabel("Admin API key").fill(KEY)
  await page.getByRole("button", { name: "Check the server" }).click()
  await expect(page.getByRole("heading", { name: "The certificate changed. Is this still your Ludus server?" })).toBeFocused()
  await expect(page.getByText(fingerprint)).toBeVisible()
  await expect(page.locator(".btn.primary")).toHaveText("Go back, send nothing")
  await checkAll(page, "Ludus certificate changed")
  await shots(page, "setup-ludus-certificate-changed")
  await page.getByRole("button", { name: "Go back, send nothing" }).click()
  await expect(page.getByLabel("Admin API key")).toBeFocused()
  await page.getByRole("button", { name: "Check the server" }).click()
  expect(bodies.join("\n"), "the key left the browser before the changed certificate was confirmed").not.toContain(KEY)
  await page.getByRole("button", { name: "It matches, send the key" }).click()
  await expect(page.getByRole("status").filter({ hasText: "connected to Ludus, and the tunnel into Ranges is up" })).toBeVisible()
  await checkAll(page, "Ludus connected")
  await shots(page, "setup-ludus-connected")
  await page.getByRole("link", { name: "Continue" }).click()
  await expect(page).toHaveURL(/\/setup\/courses$/)
  await page.goto("/forge")
  await expect(page.getByText("No Range can launch.")).toHaveCount(0)
})

test("the Admin page Ludus replaces the key, sets the WireGuard address, and trusts a changed certificate", async ({ page }) => {
  await page.goto("/admin/ludus")
  await expect(page.getByText("Stored, encrypted")).toBeVisible()
  const details = page.getByRole("checkbox", { name: "Show details for passing checks" })
  await details.press("Space")
  await expect(page.getByRole("region", { name: "Health" }).locator(".chk .sr-only")).toHaveCount(0)
  await checkAll(page, "Ludus with details")
  await shots(page, "ludus-link")
  await details.uncheck()
  await page.getByRole("button", { name: "Replace the key or server" }).click()
  await expect(page.getByLabel("Admin API key")).toHaveValue("") // never shown again
  await checkAll(page, "the Ludus page, replacing the key")
  await page.getByLabel("Admin API key").fill(KEY)
  await page.getByRole("button", { name: "Check the server" }).click()
  await expect(page.getByText("Stored, encrypted")).toBeVisible() // the certificate is known, so nothing more is asked

  const address = page.getByLabel("WireGuard address")
  await address.fill("ludus.example.com")
  await page.getByRole("button", { name: "Save address" }).click()
  await expect(page.getByRole("alert")).toContainText("host:port")
  await address.fill("ludus.example.com:51821")
  await page.getByRole("button", { name: "Save address" }).click()
  await expect(page.getByText("Saved. The tunnel opens again.")).toBeVisible()
  await page.reload()
  await expect(address).toHaveValue("ludus.example.com:51821")
  await address.fill("")
  await page.getByRole("button", { name: "Save address" }).click()
  await expect(page.getByText("Saved. The tunnel opens again.")).toBeVisible()

  const fingerprint = await newCertificate(page)
  await page.reload()
  await expect(page.getByRole("alert").filter({ hasText: "The Ludus certificate changed." })).toBeVisible()
  await expect(page.getByText(fingerprint)).toBeVisible()
  await checkAll(page, "the Ludus page with a changed certificate")
  await shots(page, "ludus-link-changed")
  await page.getByRole("button", { name: "It matches, trust it" }).click()
  await expect(page.getByRole("alert")).toHaveCount(0)
})

test("an Admin gives up a Ludus server that is gone, and is sent back to one that still answers", async ({ page }) => {
  const post = async (path: string, data: object) => {
    const r = await page.request.post(path, { data })
    expect(r.ok(), `${path}: ${await r.text()}`).toBe(true)
    return r.json().catch(() => null)
  }
  const hook = (path: string) => page.request.post(new URL(path, vmFilesURL).href)
  // A Range on the old server.
  await approveAlone(page.request)
  const { blueprintId } = await publish(page.request, "blueprints/kali-desktop", "E")
  await post("/api/ranges", { blueprintId })
  await expect.poll(async () => (await (await page.request.get("/api/ranges")).json())[0]?.state).toBe("deployed")

  // Another server while the old one answers: the main way is back.
  const another = await (await hook("/ludus-another")).text()
  await page.goto("/admin/ludus")
  const old = await page.getByText(/^https:/).innerText()
  await page.getByRole("button", { name: "Replace the key or server" }).click()
  await page.getByLabel("Ludus URL").fill(another)
  await page.getByLabel("Admin API key").fill(KEY)
  await page.getByRole("button", { name: "Check the server" }).click()
  await page.getByRole("button", { name: "It matches, send the key" }).click()
  await expect(page.getByRole("heading", { name: "This is not the server Guildhall's Ranges are on" })).toBeFocused()
  await expect(page.getByText("A Ludus server still answers there.")).toBeVisible()
  await expect(page.getByLabel("To confirm, type")).toBeHidden()
  await checkAll(page, "the old Ludus server still answers")
  await shots(page, "ludus-link-old-answers")
  await page.getByRole("button", { name: "Keep the old server" }).click()
  await page.getByRole("button", { name: "Cancel" }).click()
  await expect(page.getByText(old, { exact: true })).toBeVisible()

  // The old server was reinstalled: the certificate first, then the Ranges it no longer has.
  await hook("/ludus-reinstalled")
  await expect.poll(async () => (await (await page.request.get("/api/status")).json()).ludusProblem).toContain("certificate changed")
  await page.reload()
  await page.getByRole("button", { name: "It matches, trust it" }).click()
  await expect(page.getByRole("alert").filter({ hasText: "This is not the server Guildhall's Ranges are on." })).toBeVisible()
  await checkAll(page, "the Ludus page to another server")
  await shots(page, "ludus-link-other-server")
  await page.getByRole("button", { name: "Connect this server" }).click()
  await page.getByLabel("Admin API key").fill(KEY)
  await page.getByRole("button", { name: "Check the server" }).click()
  await expect(page.getByText("A server answers at that address, but it is not the one Guildhall used.")).toBeVisible()
  const give = page.getByRole("button", { name: "The old server is gone" })
  await expect(give).toBeDisabled()
  await page.getByLabel("To confirm, type").fill("the old server is gone")
  await checkAll(page, "giving the old Ludus server up")
  await shots(page, "ludus-link-old-server-gone")
  await give.click()
  await expect(page.getByText("Stored, encrypted")).toBeVisible({ timeout: 60_000 })
  await expect(page.getByRole("alert")).toHaveCount(0)
  expect(await (await page.request.get("/api/ranges")).json()).toHaveLength(0)
})

test("browse Ludus Sources and find a blueprint by its dependency", async ({ page }) => {
  await page.goto("/forge/ranges")
  await expect(page.getByRole("button", { name: "New Range design" })).toBeVisible()
  await shots(page, "forge-sources")
  await page.locator("summary").filter({ hasText: "More" }).click()
  const browse = page.getByRole("link", { name: "Browse Ludus Sources" })
  await expect(browse).toBeVisible()
  await browse.click()
  await page.getByRole("button", { name: /Training labs/ }).click()
  await expect(page.getByRole("heading", { name: "Directory lab" })).toBeVisible()
  await shots(page, "ludus-catalog")
  const filter = page.getByRole("searchbox", { name: "Find an asset or dependency" })
  await filter.fill("windows-training")
  await page.getByLabel("Asset type").selectOption("blueprint")
  await expect(page.getByRole("heading", { name: "Directory lab" })).toBeVisible()
  await expect(page.getByText("classroom.directory", { exact: true })).toBeVisible()
  await expect(page.locator("main")).not.toContainText("hidden.example")
  await checkAll(page, "Ludus Sources")
  await shots(page, "ludus-sources")
  await filter.fill("absent")
  await page.getByRole("button", { name: "Clear filters" }).click()
  await expect(page.getByRole("heading", { name: "windows-training" })).toBeVisible()
})
