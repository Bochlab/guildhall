import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { admin, approveAlone, archiveOf, cspViolations, destroy, editContent, failLudusOnce, inReview, menu, nav, onAdminPage, page, post, publish, shots, stands } from "./staff"

// From a fresh install to an approved Catalog: the first Admin, Range designs uploaded, tested, reviewed and published
// in the Forge, a Dependency installed, and a Range launched by itself.

onAdminPage()

test("first-Admin setup, then login", async () => {
  await page.goto("/")
  await expect(page).toHaveURL(/\/setup$/)
  await checkAll(page, "setup")
  await page.getByLabel("Setup token").fill(process.env.GUILDHALL_SETUP_TOKEN!)
  await page.getByLabel("Email").fill(admin.email)
  await page.getByLabel("Password").fill(admin.password)
  // Who publishes is asked, and nothing is chosen for the person.
  await expect(page.getByRole("radio", { checked: true })).toHaveCount(0)
  await page.getByRole("radio", { name: /^We are a team/ }).check()
  await shots(page, "setup")
  await page.getByRole("button", { name: "Create Admin" }).click()

  // Signed in, the next step is Ludus; this server has it already (ludus.e2e.ts enters it).
  await expect(page).toHaveURL(/\/setup\/ludus$/)
  await expect(page.getByRole("list", { name: "Getting started" }).getByText(/^2 Ludus/)).toHaveAttribute("aria-current", "step")
  expect((await (await page.request.get("/api/settings")).json()).secondPerson, "a team approves each other's releases").toBe(true)
  await page.getByRole("link", { name: "Continue" }).click()
  await expect(page).toHaveURL(/\/setup\/courses$/)
  await expect(page.getByRole("list", { name: "Getting started" }).getByText(/^3 Courses/)).toHaveAttribute("aria-current", "step")
  await expect(page.getByRole("list", { name: "Ready to publish" })).toContainText("File permissions")
  await checkAll(page, "the ready-made Courses in setup")
  const first = page.getByRole("checkbox", { name: "File permissions" })
  await first.check()
  const exit = page.getByRole("link", { name: /Go to Guildhall/ })
  const publishSelected = page.getByRole("button", { name: "Publish selected" })
  const was = page.viewportSize()!
  for (const [width, height] of [[3840, 2160], [1440, 900], [390, 844]]) {
    await page.setViewportSize({ width, height })
    await expect(exit).toBeInViewport({ ratio: 1 })
    await expect(publishSelected).toBeInViewport({ ratio: 1 })
    if (width === 3840 && process.env.GUILDHALL_SHOTS) await page.screenshot({ path: `${process.env.GUILDHALL_SHOTS}/setup-3840.png` })
  }
  await shots(page, "setup-choice")
  await page.setViewportSize(was)
  await publishSelected.click()
  await expect(page.getByRole("dialog")).toContainText("File permissions")
  await page.getByRole("button", { name: "Cancel" }).click()
  await first.uncheck()
  // It can wait: starter.e2e.ts publishes them.
  await page.getByRole("link", { name: "Not now" }).click()
  await expect(page).toHaveURL(/:\d+\/$/)
  await page.getByRole("button", { name: "Log out" }).click()

  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible()
  await checkAll(page, "login")
  await page.getByLabel("Email").fill(admin.email)
  await page.getByLabel("Password").fill(admin.password)
  await page.getByRole("button", { name: "Sign in" }).click()
  // Sign-in lands on Home, which on an empty install still says what to do.
  await expect(page).toHaveURL(/:\d+\/$/)
  // A first visit is welcomed, not welcomed back.
  await expect(page.getByRole("heading", { level: 1, name: "Welcome, admin" })).toBeVisible()
  await expect(page.getByText("Try a Course in the Forge")).toBeVisible()
  await expect(page.getByText("No Ranges running")).toBeVisible()
  await expect(page.getByText("Nothing assigned")).toBeVisible()
  await checkAll(page, "empty Home")
  await page.goto("/teach")
  await expect(page.getByText("No Exams to sign off or deadlines to track", { exact: true })).toBeVisible()
  await expect(page.getByRole("main").getByRole("link", { name: "Classes", exact: true })).toHaveAttribute("href", "/teach/classes")
  await checkAll(page, "empty Teach home")
  await page.goto("/forge")
  await expect(page.getByText("Nothing waits for you", { exact: true })).toBeVisible()
  await checkAll(page, "empty Forge home")
})

test("Guildhall's policy blocks a script it did not ship and framing by another page", async ({ browser }) => {
  // The control for the listener above: a script injected inline does not run, and the browser reports it.
  const ran = await page.evaluate(() => {
    const s = document.createElement("script")
    s.textContent = "window.__injected = true"
    document.body.append(s)
    return (window as unknown as { __injected?: boolean }).__injected === true
  })
  expect(ran).toBe(false)
  await expect.poll(() => cspViolations.length).toBeGreaterThan(0)
  expect(cspViolations.join("\n")).toContain("script-src")
  cspViolations.length = 0
  // Another page cannot frame Guildhall.
  const other = await (await browser.newContext()).newPage()
  const refused: string[] = []
  other.on("console", (m) => { if (m.text().includes("frame-ancestors")) refused.push(m.text()) })
  await other.setContent(`<iframe src="${new URL("/login", page.url()).href}"></iframe>`)
  await expect.poll(() => refused.length).toBeGreaterThan(0)
  await other.context().close()
})

test("the login page loads no staff page and no Markdown", async ({ browser }) => {
  const visitor = await (await browser.newContext()).newPage()
  const scripts: Promise<string>[] = []
  visitor.on("response", (r) => { if (new URL(r.url()).pathname.endsWith(".js")) scripts.push(r.text()) })
  await visitor.goto("/login")
  await expect(visitor.getByRole("button", { name: "Sign in" })).toBeVisible()
  await visitor.waitForLoadState("networkidle")
  const js = (await Promise.all(scripts)).join("\n")
  expect(js.includes("Sign in"), "the login page loaded").toBe(true)
  expect(js.includes("Finished Exams wait here for your sign-off"), "the Reviews page loaded").toBe(false)
  expect(js.includes("http://course/"), "the Course Markdown loaded").toBe(false)
  await visitor.context().close()
})

test("upload a Range design, test it, and publish it", async () => {
  test.setTimeout(240_000)
  await approveAlone(page.request) // the second person is forge.e2e.ts's
  await page.goto("/teach/designs")
  await page.getByRole("link", { name: "Open the Forge" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Ranges" })).toBeVisible()
  await checkAll(page, "an empty Forge")
  // One Check refuses is kept as a draft, which says what is wrong and where, and cannot be released.
  const upload = async (project: string, over = false) => {
    const chosen = page.waitForEvent("filechooser")
    await page.locator("summary").filter({ hasText: "More" }).click()
    await page.getByRole("button", { name: "Bring in files" }).click()
    await page.getByRole("button", { name: /^Upload an archive/ }).click()
    await (await chosen).setFiles({ name: "content.tar.gz", mimeType: "application/gzip", buffer: archiveOf(project) })
    if (over) {
      const ask = page.getByRole("dialog", { name: "Save it on top of what is here?" })
      await expect(ask).toContainText(`${project}, revision 2 by ${admin.email}`)
      await checkAll(page, "an upload over a project")
      await ask.getByRole("button", { name: "Save on top" }).click()
    }
    await expect(page.getByText("content.tar.gz brought a new revision to 1 project.")).toBeVisible()
  }
  await upload("blueprints/broken-lab")
  await page.getByRole("link", { name: "broken-lab", exact: true }).first().click()
  await expect(page.getByRole("list", { name: "Problems" })).toContainText("range-config.yml")
  await expect(stands().getByText("Draft", { exact: true })).toBeVisible()
  await expect(stands()).toContainText("Learners cannot see this yet.")
  await expect(stands().getByRole("button")).toHaveText([/^Fix \d+ problems?$/])
  await checkAll(page, "a draft with problems")
  // An upload over what was saved here since says so first.
  await post(page.url().replace(/.*(\/forge\/projects\/\d+).*/, "/api$1/save"), { base: 1, note: "", files: { "blueprints/broken-lab/notes.md": btoa("x") }, deleted: [] })
  await page.goto("/forge/ranges")
  await upload("blueprints/broken-lab", true)
  await page.getByRole("link", { name: "broken-lab", exact: true }).first().click()
  await page.getByRole("button", { name: "Range design settings" }).click()
  await page.getByRole("button", { name: "Delete project" }).click()
  await page.getByRole("dialog").getByRole("button", { name: "Delete project" }).click()
  await expect(page).toHaveURL(/\/forge\/ranges$/)

  // With packages to install on a VM, which Ludus does on its host and an Admin lets in first.
  editContent("blueprints/ad-basic/range-config.yml", (s) => s.replace("{sysprep: false}", "{sysprep: false, chocolatey_packages: [7zip]}"))
  await upload("blueprints/ad-basic")
  await page.getByRole("link", { name: "ad-basic", exact: true }).first().click()
  // Its test run is a Range of the Author's own, and passes when it deployed. An Admin lets its code in by the same press.
  const project = page.url()
  await stands().getByRole("button", { name: "Start a test run" }).click()
  const code = page.getByRole("dialog", { name: "Let this code onto the Ludus server?" })
  await expect(code.getByRole("list", { name: "New code for the Ludus host" })).toContainText("chocolatey")
  await checkAll(page, "code that waits for an Admin")
  await shots(page, "forge-let-code")
  await code.getByRole("button", { name: "Cancel" }).click()
  await expect(stands().getByText("Draft", { exact: true })).toBeVisible()
  await stands().getByRole("button", { name: "Start a test run" }).click()
  await code.getByRole("button", { name: "Let it in and start" }).click()
  await expect(page.getByRole("list", { name: "Test runs" }).getByText("Passed", { exact: true })).toBeVisible({ timeout: 30_000 })
  await checkAll(page, "a Range design's test run")
  await page.getByRole("link", { name: "Open its Range" }).click()
  await expect(page).toHaveURL(/\/ranges\?range=\d+$/)
  await expect(page.getByRole("region", { name: /AD basic/ }).getByText("Deployed", { exact: true })).toBeVisible({ timeout: 15_000 })
  await destroy(page)

  await page.goto(project)
  // Whoever works alone publishes what they tested, in one window.
  await expect(stands()).toContainText("It is tested and ready.")
  await stands().getByRole("button", { name: "Publish" }).click()
  const ask = page.getByRole("dialog", { name: "Publish AD basic?" })
  await expect(ask).toContainText("Exactly what you tested goes live, as release 1.")
  await expect(ask.getByLabel(/^Why publish it/)).toHaveCount(0)
  await ask.getByLabel("Rank").selectOption("C")
  await checkAll(page, "the window that publishes a Range design")
  await shots(page, "forge-publish")
  await ask.getByRole("button", { name: "Publish" }).click()
  await expect(stands().getByText("Published", { exact: true })).toBeVisible()
  await page.getByRole("link", { name: "View published release" }).click()
  const drawer = page.getByRole("main")
  await expect(drawer.getByRole("button", { name: "Retire" })).toBeVisible() // only an Approved Range design can be retired
  await checkAll(page, "an Approved Range design in the Library")
})

test("a release with a role is read whole in its review, and goes live once Ludus holds the role", async () => {
  await inReview(page.request, "blueprints/kali-desktop")
  await page.goto("/forge/releases")
  // The menu counts what waits for a review.
  await expect(menu(page, /^Releases.*1 waiting/)).toBeVisible()
  await checkAll(page, "Releases with one to review")
  await shots(page, "forge-releases")
  await page.getByRole("link", { name: /^Kali desktop/ }).click()
  await expect(page.getByRole("list", { name: "New code for the Ludus host" })).toContainText("guildhall_xrdp")
  const first = page.getByRole("list", { name: "Changed files" }).getByRole("listitem").first()
  await expect(first).toContainText("ansible/roles/guildhall_xrdp/")
  await expect(first).toContainText("Runs on the Ludus host")
  await expect(page.getByRole("list", { name: "Warnings" })).toBeVisible()
  await checkAll(page, "a review with code for the Ludus host")
  // Without a passed test run the approver says why.
  await page.getByLabel("Rank").selectOption("E")
  await expect(page.getByRole("button", { name: "Approve and publish" })).toBeDisabled()
  await page.getByLabel(/Why publish it/).fill("Deployed on my own Ludus account.")
  await failLudusOnce("PUT", "/api/v2/ansible/role/fromtar")
  await page.getByRole("button", { name: "Approve and publish" }).click()
  await expect(stands().getByText(/It could not go live: .*guildhall_xrdp/)).toBeVisible()
  await expect(page.getByRole("button", { name: "Try again" })).toBeVisible()
  await checkAll(page, "an approved release that is not live")
})

test("install an approved Dependency on Ludus, which asks first", async () => {
  await page.goto("/admin/ludus/content")
  await expect(page.getByText(/1 approved role or template is not installed on Ludus/)).toBeVisible()
  const row = page.getByRole("row", { name: /guildhall_xrdp/ })
  await expect(row.getByText("Not installed on Ludus")).toBeVisible()
  await checkAll(page, "Roles and templates with one to install")
  await row.getByRole("button", { name: "Install on Ludus role guildhall_xrdp" }).click()
  const ask = page.getByRole("dialog", { name: "Install the role guildhall_xrdp on Ludus?" })
  await expect(ask).toContainText("shared copy")
  await checkAll(page, "install confirmation")
  await ask.getByRole("button", { name: "Cancel" }).click()
  await expect(ask).toBeHidden()
  await expect(row.getByText("Not installed on Ludus")).toBeVisible()
  await row.getByRole("button", { name: "Install on Ludus role guildhall_xrdp" }).click()
  // Another Admin installs another version meanwhile, and the list refreshes under the open window: Install still
  // sends what this window showed, so the server can refuse a review gone stale.
  let refreshed = 0
  await page.route("**/api/dependencies", async (route) => {
    const res = await route.fetch()
    const list = (await res.json()) as { name: string; replacing: number; affects: string[] }[]
    refreshed++
    await route.fulfill({ response: res, json: list.map((d) => (d.name === "guildhall_xrdp" ? { ...d, replacing: 999999, affects: ["Other v9.0.0"] } : d)) })
  })
  await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange"))) // as a return to the tab reads again
  await expect.poll(() => refreshed, { timeout: 20_000 }).toBeGreaterThan(0)
  await expect(ask).not.toContainText("Other v9.0.0")
  const sent = page.waitForRequest((r) => r.url().endsWith("/install"))
  await ask.getByRole("button", { name: "Install" }).click()
  expect((await sent).postDataJSON()).toEqual({ replacing: 0, affects: [], affectsIds: [], adopt: false, restore: false })
  // The install refreshes the list while the handler may still be in route.fetch. A plain unroute then makes
  // Playwright continue that request itself, and the handler's fulfill fails with "Route is already handled!".
// Waiting lets the handler finish first.
  await page.unrouteAll({ behavior: "wait" })
  await expect(ask).toBeHidden()
  await expect(row.getByText(/^Installed just now/)).toBeVisible()
  await expect(row.getByText("Ludus reports no comparable version, so a change cannot be seen")).toBeVisible()
  await expect(page.getByText(/not installed on Ludus/)).toHaveCount(0)
})

test("the release that waited goes live, and a Course on it is published and made Public", async () => {
  await page.goto("/forge/releases")
  await page.getByRole("link", { name: /^Kali desktop/ }).click()
  await page.getByRole("button", { name: "Try again" }).click()
  await expect(stands().getByText("Published", { exact: true })).toBeVisible()
  await publish(page.request, "courses/linux-first-steps")

  await nav(page, "Teach", /^Courses/)
  await page.reload()
  await expect(page.getByRole("link", { name: "Linux first steps", exact: true })).toBeVisible()
  await checkAll(page, "Courses")
  await page.getByRole("link", { name: "Linux first steps", exact: true }).click()
  const drawer = page.getByRole("main")
  // Every page is rendered and every Check shows what grades it.
  await expect(drawer.getByRole("region", { name: "Page: Before you start" }).getByRole("heading").first()).toBeVisible()
  const unit = drawer.getByRole("region", { name: "Range Unit: Find your way around" })
  await expect(unit.getByText("kali-rolling")).toBeVisible()
  await expect(unit.getByText("cat /tmp/guildhall.txt")).toBeVisible()
  // A new Course is Private; staff make it Public for everyone.
  const visibility = drawer.getByRole("group", { name: "Visibility" })
  await expect(visibility.getByRole("button", { name: "Private" })).toHaveAttribute("aria-pressed", "true")
  await visibility.getByRole("button", { name: "Public" }).click()
  await expect(visibility.getByRole("button", { name: "Public" })).toHaveAttribute("aria-pressed", "true")
  await checkAll(page, "Approved Course drawer")
  await page.keyboard.press("Escape")
})

test("launch a Range by itself, then destroy it", async () => {
  await nav(page, "Learn", /^Ranges/)
  await page.getByRole("region", { name: "Launch a Range" }).getByRole("button", { name: /^AD basic/ }).click()
  await expect(page).toHaveURL(/\?launch=ad-basic$/)
  await expect(page.getByRole("dialog", { name: "AD basic" })).toBeVisible()
  // A card opens its Launch panel as a drawer; checkAll checks it at phone and desktop widths.
  await checkAll(page, "launch panel")
  await page.getByRole("dialog", { name: "AD basic" }).getByRole("button", { name: "Launch Range" }).click()
  await expect(page).toHaveURL(/\/ranges\?range=\d+$/)
  await expect(page.getByRole("region", { name: /AD basic/ }).getByText("Deployed", { exact: true })).toBeVisible({ timeout: 15_000 })
  await checkAll(page, "deployed Range")
  const id = new URL(page.url()).searchParams.get("range")
  // What draws a screen loads with the console's own page only, which the one browser button opens.
  const vnc = (p: Page) => p.evaluate(() => performance.getEntriesByType("resource").filter((r) => /\/Console-[^/]*\.js/.test(r.name)).length)
  expect(await vnc(page)).toBe(0)
  const opened = page.waitForEvent("popup")
  await page.getByRole("button", { name: "Open in browser" }).click()
  const console = await opened
  console.on("console", (m) => { if (m.text().includes("Content Security Policy")) cspViolations.push(`console: ${m.text()}`) })
  await expect(console).toHaveURL(`/console/${id}`)
  await expect(console.getByRole("heading", { level: 1, name: "AD basic, Workstation" })).toBeAttached()
  await expect(console.getByRole("region", { name: "Workstation screen" })).toBeVisible()
  expect(await vnc(console)).toBe(1)
  // Without a lesson the panel is folded away, and the machine has the whole window. The arrow at the edge brings it.
  const panel = console.getByRole("complementary", { name: "Panel" }), arrow = console.getByRole("button", { name: "Panel" })
  await expect(panel).toBeHidden()
  await arrow.click()
  await expect(panel.getByRole("button", { name: "Ctrl+Alt+Del" })).toBeVisible()
  await expect(panel.getByRole("link", { name: "Ranges" })).toHaveAttribute("href", `/ranges?range=${id}`)
  await expect(panel.getByText("localuser", { exact: true })).toBeVisible()
  // This VM has no remote desktop, so it is its plain screen, which says that it has no clipboard and types instead.
  await expect(panel.getByRole("heading", { name: "Type for me" })).toBeVisible({ timeout: 30_000 })
  await checkAll(console, "console")
  await console.reload()
  await expect(panel, "the panel is as the person left it").toBeVisible()
  await arrow.click()
  await expect(panel).toBeHidden()
  await console.close()
  await destroy(page)
  await expect(page.getByText("No Ranges running")).toBeVisible({ timeout: 15_000 })
})

test("Retire asks first", async () => {
  await nav(page, "Teach", /^Assignments/, /^Range designs/)
  await page.getByRole("link", { name: /^AD basic/ }).click()
  const drawer = page.getByRole("main")
  await drawer.getByRole("button", { name: "Retire" }).click()
  const ask = page.getByRole("dialog", { name: /^Retire AD basic v[\d.]+\?$/ })
  await checkAll(page, "retire confirmation")
  await ask.getByRole("button", { name: "Cancel" }).click()
  await expect(ask).toBeHidden()
  await expect(drawer.getByRole("button", { name: "Retire" })).toBeVisible() // still Approved
  await page.keyboard.press("Escape")
})
