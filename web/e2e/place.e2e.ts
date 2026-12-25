import { expect, type Page } from "@playwright/test"
import { FRESH } from "../src/api/client"
import { checkAll } from "./check"
import { app, test } from "./server"
import { admin, approvedCourse, approvedSeed, menu, nav, onAdminPage, page, person, post, shots, listed, stands } from "./staff"

// Back in a list, a person finds it as they left it: the filter, how much of it showed, and the row they had opened.

onAdminPage(async () => {
  await approvedSeed()
  for (const folder of ["first-flag", "file-permissions"]) await post(`/api/courses/${await approvedCourse(folder)}/visibility`, { public: true })
  await post("/api/invites", { list: "ana@example.com, ben@example.com, cy@example.com" })
  for (let i = 1; i <= 30; i++) await post("/api/classes", { name: `Intake ${String(i).padStart(2, "0")}` })
  for (let i = 1; i <= 55; i++) await post("/api/forge/projects", { kind: "course", slug: `draft-${i}`, title: `Draft ${String(i).padStart(2, "0")}` })
})

const box = (p: Page, name: RegExp) => p.getByRole("main").getByRole("searchbox", { name })
const heading = (p: Page, name: string) => p.getByRole("heading", { level: 1, name })

test("Classes come back filtered, as long as they were, on the row that was opened", async () => {
  await nav(page, "Teach", /^Classes/)
  const rows = page.getByRole("region", { name: "Classes" }).locator("tbody tr")
  await expect(rows).toHaveCount(25)
  await page.getByRole("button", { name: "Show 5 more" }).click()
  await expect(rows).toHaveCount(30)
  const late = rows.nth(28).getByRole("link").first()
  const name = (await late.textContent())!.split(":")[0]
  await late.press("Enter")
  await expect(heading(page, name)).toBeVisible()
  await page.goBack()
  await expect(rows).toHaveCount(30)
  await expect(late).toBeFocused()
  await expect(late).toBeInViewport()
  await checkAll(page, "Classes, back from one")

  // The breadcrumb is the way back too. What it leads to is the same visit, so Back from there leaves the list.
  await box(page, /Classes/).fill("intake 1")
  await expect(rows).toHaveCount(10)
  await rows.nth(4).getByRole("link").first().click()
  await page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "Classes" }).click()
  await expect(box(page, /Classes/)).toHaveValue("intake 1")
  await expect(rows.nth(4).getByRole("link").first()).toBeFocused()
  expect(page.url()).not.toContain("intake")
  await shots(page, "classes-back")

  // A Class that is gone meanwhile: the list as it is now, and the focus on its heading.
  const gone = rows.nth(2).getByRole("link").first()
  const id = /\d+$/.exec((await gone.getAttribute("href"))!)![0]
  await gone.click()
  await expect(page).toHaveURL(new RegExp(`/${id}$`))
  await post(`/api/classes/${id}/delete`)
  await page.waitForTimeout(FRESH) // what was read just before is not read again
  await page.goBack()
  await expect(rows).toHaveCount(9)
  await expect(heading(page, "Classes")).toBeFocused()

  // From the menu it is a new visit.
  await menu(page, /^Assignments/).click()
  await expect(heading(page, "Assignments")).toBeVisible()
  await menu(page, /^Classes/).click()
  await expect(rows).toHaveCount(25)
  await expect(box(page, /Classes/)).toHaveValue("")
})

test("a link within a lesson does not make the breadcrumb go anywhere but up", async () => {
  await page.goto("/courses/file-permissions")
  const course = heading(page, "File permissions")
  await expect(course).toBeVisible()
  await page.evaluate(() => { location.hash = "part" }) // as a link to a part of a lesson does: an entry React Router did not make
  const unit = page.getByRole("list", { name: /^Outline/ }).getByRole("link").first()
  await unit.click()
  await expect(course).toHaveCount(0)
  await page.evaluate(() => { location.hash = "part" })
  await page.getByRole("navigation", { name: "Outline" }).getByRole("link").first().click()
  await expect(page).not.toHaveURL(/#/)
  await page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "File permissions" }).click()
  await expect(page).toHaveURL(/\/courses\/file-permissions(#part)?$/)
  await expect(course).toBeVisible()
})

test("the Forge's Projects come back past their first page, and People keeps its filter behind a person", async () => {
  await nav(page, "Forge", /^Projects/)
  const rows = listed()
  await expect(rows).toHaveCount(50)
  await page.getByRole("button", { name: /^Show \d+ more/ }).click()
  await expect(page.getByRole("button", { name: /^Show \d+ more/ })).toHaveCount(0)
  const n = await rows.count()
  expect(n).toBeGreaterThan(54)
  const last = rows.nth(n - 1).getByRole("link")
  await last.click()
  await expect(stands()).toBeVisible()
  await page.goBack()
  await expect(rows).toHaveCount(n)
  await expect(last).toBeFocused()

  await nav(page, "Admin", /^People/)
  await box(page, /people/).fill("admin@")
  await page.getByRole("region", { name: "People" }).getByRole("link").first().click()
  await expect(page.getByRole("dialog")).toBeVisible()
  await page.goBack()
  await expect(page.getByRole("dialog")).toHaveCount(0)
  await expect(box(page, /people/)).toHaveValue("admin@")
})

test("People come in pages: more on request, found by the server, and as they were on the way back", async () => {
  await post("/api/invites", { list: Array.from({ length: 60 }, (_, i) => `person${String(i + 1).padStart(2, "0")}@example.com`).join(", ") })
  await nav(page, "Admin", /^People/)
  const rows = page.getByRole("region", { name: "People" }).locator("tbody tr")
  await expect(rows).toHaveCount(50)
  await expect(page.getByText(/^Showing 50 of \d+$/)).toBeVisible()
  await page.getByRole("button", { name: /^Show \d+ more/ }).press("Enter")
  await expect(page.getByRole("button", { name: /^Show \d+ more/ })).toHaveCount(0)
  const n = await rows.count()
  expect(n).toBeGreaterThan(60)
  await expect(rows.nth(50).getByRole("link")).toBeFocused() // the first of what came
  await shots(page, "people-more")
  const last = rows.nth(n - 1).getByRole("link")
  await last.click()
  await expect(page.getByRole("dialog", { name: "person60" })).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(page.getByRole("dialog")).toHaveCount(0)
  await expect(rows).toHaveCount(n)

  // Someone far down is found though no page showed them, and what they are is on the server too.
  await menu(page, /^Home/).click()
  await menu(page, /^People/).click()
  await expect(rows).toHaveCount(50)
  await box(page, /people/).fill("person60")
  await expect(rows).toHaveCount(1)
  await expect(page.getByText(`Showing 1 of ${n}`)).toBeVisible()
  await box(page, /people/).fill("nobody like this")
  await expect(page.getByText("No people match this filter")).toBeVisible()
  await checkAll(page, "People, none found")
  await page.getByRole("button", { name: "Clear filter" }).click()
  await expect(rows).toHaveCount(50)
})

test("on a phone a Course and a CTF bring the person back to their card, and the next login finds nothing of it", async ({ browser }) => {
  const someone = await person("sam@example.com", {})
  const ctx = await browser.newContext({ baseURL: app, storageState: await someone.context().storageState(), hasTouch: true, viewport: { width: 390, height: 844 } })
  const p = await ctx.newPage()
  // Few Courses have no filter, so there are more of each here.
  await ctx.route(/\/api\/learn\/courses\?/, async (route) => {
    const all = (await (await route.fetch()).json()) as { slug: string; title: string }[]
    await route.fulfill({ json: all.flatMap((c) => [c, ...Array.from({ length: 6 }, (_, i) => ({ ...c, slug: `${c.slug}-${i}`, title: `Other ${i} ${c.slug}` }))]) })
  })
  for (const [at, noun, title] of [["/courses", /Courses/, "Linux first steps"], ["/arena", /CTFs/, "First flag"]] as const) {
    await p.goto(at)
    const word = title.slice(0, 5).toLowerCase()
    await box(p, noun).fill(word)
    const card = p.getByRole("main").getByRole("link", { name: new RegExp(`^${title}`) }).first()
    await card.tap()
    await expect(heading(p, title)).toBeVisible()
    await p.goBack()
    await expect(box(p, noun)).toHaveValue(word)
    await expect(card).toBeFocused()
    await expect(card).toBeInViewport()
  }
  await shots(p, "arena-back")
  await p.getByRole("button", { name: "Log out" }).first().click()
  await expect(p).toHaveURL(/\/login$/)
  await p.getByLabel("Email").fill(admin.email)
  await p.getByLabel("Password", { exact: true }).fill(admin.password)
  await p.getByRole("button", { name: "Sign in" }).click()
  await expect(p).toHaveURL(/:\d+\/$/)
  await p.goto("/arena")
  await expect(box(p, /CTFs/)).toHaveValue("")
  await p.goBack()
  await p.goForward()
  await expect(box(p, /CTFs/)).toHaveValue("")
  await ctx.close()
  await someone.context().close()
})

test("a login that ran out says so, keeps what was typed, and signing in leads back", async () => {
  const ivy = await person("ivy@example.com", { isInstructor: true })
  const ended = ivy.getByRole("alert").filter({ hasText: "Your login ran out." })
  await ivy.goto("/teach/classes")
  await ivy.getByRole("button", { name: "Invite people" }).click()
  const typed = ivy.getByLabel("Emails")
  await typed.fill("ana@example.com")
  // A server that is in trouble says nothing about the login.
  await ivy.route("**/api/**", (r) => r.fulfill({ status: 503, json: { error: "unavailable" } }))
  await ivy.getByRole("button", { name: "Check the list" }).click()
  await expect(ivy.getByRole("alert").filter({ hasText: "unavailable" }).first()).toBeVisible()
  await expect(ended).toHaveCount(0)
  await ivy.unroute("**/api/**")

  // A write is refused: the page and what was typed stay.
  await ivy.context().clearCookies()
  await ivy.getByRole("button", { name: "Check the list" }).click()
  await expect(ended).toBeVisible()
  await expect(ended).toBeInViewport()
  await expect(typed).toHaveValue("ana@example.com")
  await checkAll(ivy, "a page whose login ran out")
  await shots(ivy, "login-ended")
  // So is a read. The way back is the page they went to, also while its code still loads.
  await ivy.route(/teach\.Reviews-.*\.js$/, async (r) => { await new Promise((go) => setTimeout(go, 1500)); await r.continue().catch(() => {}) })
  await nav(ivy, "Teach", /^Reviews/)
  await expect(ivy).toHaveURL(/\/teach\/reviews$/)
  await expect(ended).toBeVisible()
  await ended.getByRole("link", { name: "Sign in again" }).press("Enter")
  await expect(ivy).toHaveURL(/\/login\?next=/)
  await ivy.getByLabel("Email").fill("ivy@example.com")
  await ivy.getByLabel("Password", { exact: true }).fill("learner horse battery")
  await ivy.getByRole("button", { name: "Sign in" }).click()
  await expect(ivy).toHaveURL(/\/teach\/reviews$/)
  await expect(heading(ivy, "Reviews")).toBeVisible()
  await expect(ended).toHaveCount(0)
  await ivy.context().close()
})
