import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { onAdminPage, page, person, post, shots } from "./staff"

// One program, five sites: who sees which, that the server says the same, and that a browser loads only the files of the
// site it is on.

const SITES = { Learn: "/", Arena: "/arena", Teach: "/teach", Forge: "/forge", Admin: "/admin" }
// A route behind each site, and the role that opens it.
const BEHIND = { Arena: "/api/learn/courses?style=ctf", Teach: "/api/reviews", Forge: "/api/forge", Admin: "/api/settings" }
const ROLE = { Teach: "the Instructor role", Forge: "the Author role", Admin: "the Admin role" }
type Site = keyof typeof SITES

onAdminPage(async () => {})

/** Opens every site as someone who may enter these, by its address and by the switcher. */
async function walk(p: Page, may: Site[]) {
  for (const site of Object.keys(SITES) as Site[]) {
    const files: string[] = []
    const keep = (r: { url(): string }) => { const f = /\/assets\/(.*)\.js$/.exec(r.url())?.[1]; if (f) files.push(f) }
    // A browser with nothing kept asks for every file the page needs.
    const fresh = await (await p.context().browser()!.newContext({ storageState: await p.context().storageState() })).newPage()
    fresh.on("request", keep)
    await fresh.goto(SITES[site])
    if (may.includes(site)) {
      await expect(fresh.getByRole("heading", { level: 1 })).toBeVisible()
      const sites = fresh.getByRole("navigation", { name: "Sites" })
      await expect(sites.getByRole("link")).toHaveText(may.map((s) => new RegExp(`^${s}`)))
      await expect(sites.getByRole("link", { name: new RegExp(`^${site}`) })).toHaveAttribute("aria-current", "true")
    } else {
      await expect(fresh.getByRole("heading", { level: 1, name: `You cannot open ${site}` })).toBeVisible()
      await expect(fresh.getByText(`An Admin can give you ${ROLE[site as keyof typeof ROLE]}.`)).toBeVisible()
      await expect(fresh.getByRole("link", { name: "Go to Learn" })).toBeVisible()
    }
    await fresh.waitForLoadState("networkidle")
    const other = files.filter((f) => Object.keys(SITES).some((s) => (s !== site || !may.includes(site)) && new RegExp(`^${s.toLowerCase()}[.-]`).test(f)))
    expect(other, `files of another site on ${site}`).toEqual([])
    if (may.includes(site)) expect(files.some((f) => f.startsWith(`${site.toLowerCase()}-`)), `the file of ${site} among ${files.join(" ")}`).toBe(true)
    await fresh.context().close()
    if (site !== "Learn") expect((await p.request.get(BEHIND[site])).status(), BEHIND[site]).toBe(may.includes(site) ? 200 : 403)
  }
}

test("a Trainee has Learn and the Arena, and no roles to switch between", async () => {
  const p = await person("trainee@example.com", {})
  await walk(p, ["Learn", "Arena"])
  await p.goto("/")
  await expect(p.getByRole("heading", { level: 1 })).toBeVisible()
  await expect(p.getByLabel("View as")).toHaveCount(0)
  await p.goto("/teach/reviews")
  await expect(p.getByRole("heading", { level: 1, name: "You cannot open Teach" })).toBeVisible()
  await p.context().close()
})

test("an Instructor has Teach too", async () => {
  const p = await person("instructor@example.com", { isInstructor: true })
  await walk(p, ["Learn", "Arena", "Teach"])
  await p.context().close()
})

test("an Instructor reads who everyone is, also on a phone", async () => {
  const p = await person("ivan@example.com", { isInstructor: true })
  await p.goto("/teach/classes/everyone")
  const row = p.getByRole("region", { name: "People" }).locator("tbody tr").filter({ hasText: "ivan@example.com" })
  await expect(row.getByText("ivan", { exact: true })).toBeVisible()
  await expect(p.getByRole("region", { name: "People" }).getByText("admin", { exact: true })).toBeVisible()
  await expect(p.getByRole("link", { name: /change on the Admin site/ })).toHaveCount(0)
  // The columns' names are not shown there, so each cell brings its own; one with nothing to say is left out.
  await p.setViewportSize({ width: 390, height: 844 })
  for (const label of ["Role", "Level", "Status"]) await expect(row.getByText(label, { exact: true })).toBeVisible()
  await shots(p, "teach-everyone")
  await page.goto("/admin/people")
  await shots(page, "admin-people")
  await p.context().close()
})

test("an Author has the Forge too, and loses it with the role", async () => {
  const p = await person("author@example.com", { isAuthor: true })
  await walk(p, ["Learn", "Arena", "Forge"])
  await p.goto("/forge")
  await expect(p.getByRole("heading", { level: 1, name: "The Forge" })).toBeVisible()
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  await post(`/api/people/${people.find((x) => x.email === "author@example.com")!.id}`, { isAdmin: false, isInstructor: false, isAuthor: false, disabled: false })
  // The page is still open: it learns of it by itself, and says so.
  await expect(p.getByRole("heading", { level: 1, name: "You cannot open Forge" })).toBeVisible()
  await checkAll(p, "a site the person may not open")
  await p.context().close()
})

test("another page takes the focus to its heading, and a window or a kept tab does not lose it", async () => {
  await page.goto("/teach")
  await expect(page.getByRole("heading", { level: 1, name: "Teach" })).toBeVisible()
  expect(await page.evaluate(() => document.activeElement === document.body)).toBe(true) // the page as it opened
  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /^Assignments/ }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Assignments" })).toBeFocused()
  await page.getByRole("main").getByRole("link", { name: "Courses" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Courses" })).toBeFocused()
  await page.goBack()
  await page.getByRole("link", { name: "New Assignment" }).click()
  await expect(page.getByRole("dialog", { name: "New Assignment" })).toBeVisible()
  await page.waitForTimeout(300)
  expect(await page.evaluate(() => !!document.activeElement!.closest("[role=dialog]"))).toBe(true)
})

test("an address of something that is not there says so, and one of a person opens that person", async () => {
  await page.goto("/teach/assignments/999999")
  await expect(page.getByRole("alert")).toContainText("There is no such Assignment")
  await page.getByRole("link", { name: "Assignments" }).last().click()
  await expect(page.getByRole("heading", { level: 1, name: "Assignments" })).toBeVisible()
  await page.goto("/teach/classes/everyone")
  await page.getByRole("region", { name: "People" }).getByRole("link", { name: /^author/ }).click()
  await expect(page).toHaveURL(/\/admin\/people\?person=\d+$/)
  await expect(page.getByRole("dialog", { name: "author" }).getByLabel("Role of author@example.com")).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(page).toHaveURL(/\/admin\/people$/)
  await page.goto("/admin/people?person=999999")
  await expect(page.getByRole("alert")).toContainText("There is no such person here")
  await expect(page.getByRole("region", { name: "People" })).toBeVisible()
  await page.goto("/forge")
  await page.getByRole("link", { name: "Your API keys" }).click()
  await expect(page.getByText("API keys", { exact: true })).toBeInViewport()
})

test("someone who is both has four, and an Admin all five", async () => {
  const p = await person("both@example.com", { isInstructor: true, isAuthor: true })
  await walk(p, ["Learn", "Arena", "Teach", "Forge"])
  await p.context().close()
  await walk(page, ["Learn", "Arena", "Teach", "Forge", "Admin"])
})

test("who has more roles works in one of them, and a page of another offers the way back", async () => {
  const p = await person("roles@example.com", { isInstructor: true, isAuthor: true })
  const sites = p.getByRole("navigation", { name: "Sites" }).getByRole("link"), as = p.getByLabel("View as")
  const other = await p.context().newPage() // a second tab of the same login
  await other.goto("/teach/classes")
  await expect(other.getByRole("heading", { level: 1, name: "Classes" })).toBeVisible()
  await p.goto("/teach/classes")
  await expect(as.locator("option")).toHaveText(["All my roles", "Learner", "Instructor", "Author"])
  // With the keyboard every role is in reach: the arrows only pick, and Tab goes on to the button that switches.
  const pick = p.getByRole("button", { name: "Switch", exact: true })
  const anew = (act: () => Promise<unknown>) => Promise.all([p.waitForEvent("load"), act()])
  await expect(pick).toHaveCount(0)
  // On a Mac the arrows open the system's own menu, out of a test's reach.
  const arrow = async (key: string, role: string) => { await (process.platform === "darwin" ? as.selectOption(role) : p.keyboard.press(key)) }
  await as.focus()
  for (const role of ["learner", "instructor", "author"]) {
    await arrow("ArrowDown", role)
    await expect(as).toHaveValue(role)
    await expect(as).toBeFocused()
  }
  await expect(p.getByRole("heading", { level: 1, name: "Classes" })).toBeVisible()
  expect((await p.request.get("/api/reviews")).status()).toBe(200) // nothing switched yet
  await checkAll(p, "a role picked and not switched to")
  await as.focus()
  for (const role of ["instructor", "learner"]) await arrow("ArrowUp", role)
  await p.keyboard.press("Tab")
  await expect(pick).toBeFocused()
  await anew(() => p.keyboard.press("Enter"))
  await expect(p).toHaveURL(/:\d+\/$/) // a learner has no Teach, so they are at Learn's home
  await expect(sites).toHaveText([/^Learn/, /^Arena/])
  await expect(as).toHaveValue("learner")
  expect((await p.request.get("/api/reviews")).status()).toBe(403)
  await checkAll(p, "Learn as a learner with more roles")
  // The other tab learns of it when it is looked at again.
  await other.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(other.getByRole("heading", { level: 1, name: "You cannot open Teach" })).toBeVisible()
  await other.close()
  await p.goto("/forge/projects")
  await expect(p.getByText("The Author role opens it, and you work as Learner now.")).toBeVisible()
  await checkAll(p, "a site another role of theirs opens")
  await anew(() => p.getByRole("button", { name: "Switch to Author" }).click())
  await expect(p.getByRole("heading", { level: 1, name: "Projects" })).toBeVisible()
  await expect(sites).toHaveText([/^Learn/, /^Arena/, /^Forge/])
  // The browser asks before it loads the page anew over unsaved work. Whoever stays has the page of the new role all the
  // same, and their work.
  const work = "guildhall-forge:roles@example.com:1"
  await p.evaluate((k) => sessionStorage.setItem(k, JSON.stringify({ title: "Draft", drafts: {} })), work)
  let asked = 0
  p.on("dialog", (d) => { asked++; void d.dismiss() })
  await as.selectOption("Learner")
  await pick.click()
  await expect.poll(() => asked).toBe(1)
  await expect(p).toHaveURL(/:\d+\/$/)
  await expect(sites).toHaveText([/^Learn/, /^Arena/])
  expect(await p.evaluate((k) => sessionStorage.getItem(k), work)).toContain("Draft")
  await p.evaluate((k) => sessionStorage.removeItem(k), work)
  await as.selectOption("All my roles")
  await anew(() => pick.click())
  await expect(sites).toHaveText([/^Learn/, /^Arena/, /^Teach/, /^Forge/])
  // The Admin role is not theirs, so no switch is offered for it.
  await p.goto("/admin")
  await expect(p.getByText("An Admin can give you the Admin role.")).toBeVisible()
  await expect(p.getByRole("button")).toHaveCount(0)
  await p.context().close()
})

test("a theme is there from the first byte, follows its person to another browser, and is the install's for the rest", async ({ browser }) => {
  const theme = (p: Page) => p.evaluate(() => document.documentElement.dataset.theme)
  const first = async (p: Page) => /<html[^>]* data-theme="(\w+)"/.exec(await (await p.request.get("/")).text())?.[1]
  const p = await person("themed@example.com", {})
  await p.goto("/profile")
  await p.getByRole("group", { name: "Your theme" }).getByRole("button", { name: "Modern light" }).click()
  await expect.poll(() => theme(p)).toBe("light")
  expect(await first(p)).toBe("light")
  await checkAll(p, "Profile in Modern light")
  const notices = await p.getByRole("link", { name: "Open source notices" }).getAttribute("href")
  expect(await (await p.request.get(notices!)).text()).toContain("Mozilla Public License")

  // An Admin sets the install's: it reaches whoever chose none, at once on the Admin's own page.
  await page.goto("/admin/settings/appearance")
  await page.getByRole("group", { name: "Theme of the install" }).getByRole("button", { name: "Modern dark" }).click()
  await expect.poll(() => theme(page)).toBe("dark")
  expect(await first(p)).toBe("light")

  // Another browser has the install's until they sign in there, and their own from then on.
  const q = await (await browser.newContext()).newPage()
  await q.goto("/login")
  expect(await theme(q)).toBe("dark")
  expect((await q.request.post("/api/login", { data: { email: "themed@example.com", password: "learner horse battery" } })).ok()).toBe(true)
  await q.goto("/profile")
  expect(await theme(q)).toBe("light")
  await q.getByRole("group", { name: "Your theme" }).getByRole("button", { name: "As your Admin set it" }).click()
  await expect.poll(() => theme(q)).toBe("dark")
  expect(await first(q)).toBe("dark")
  // A login that ended leaves its theme in the browser: whoever chose none and signs in next does not keep it.
  await q.context().addCookies([{ name: "guildhall_theme", value: "light", url: q.url() }])
  await q.reload()
  await expect.poll(() => theme(q)).toBe("dark")
  await q.context().addCookies([{ name: "guildhall_theme", value: "nonsense", url: q.url() }])
  expect(await first(q)).toBe("dark")
  await q.context().close()
  await p.context().close()
})

test("on a phone the sites and the menu stay in reach, and the focus goes to the page they lead to", async () => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto("/")
  const sites = page.getByRole("navigation", { name: "Sites" }), menu = page.getByRole("navigation", { name: "Main" })
  await sites.getByRole("link", { name: "Teach" }).focus()
  await page.keyboard.press("Enter")
  await expect(page.getByRole("heading", { level: 1, name: "Teach" })).toBeFocused()
  await menu.getByRole("link", { name: "Classes" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Classes" })).toBeFocused()
  // Both stay where they are at the end of a long page, and cover nothing of it.
  await page.goto("/admin/settings")
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible()
  await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight))
  await expect(sites).toBeInViewport({ ratio: 1 })
  await expect(menu).toBeInViewport({ ratio: 1 })
  const end = (await page.getByRole("main").locator("button, a, input").last().boundingBox())!
  expect(end.y + end.height).toBeLessThanOrEqual((await menu.boundingBox())!.y)
  await expect(page.getByRole("button", { name: "Log out" })).toBeVisible()
  await page.setViewportSize({ width: 1280, height: 720 })
})
