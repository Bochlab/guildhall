import type { TimelineEvent } from "../src/api/types"
import { mkdirSync, writeFileSync } from "node:fs"
import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, approvedSeed, destroy, editContent, nav, onAdminPage, page, person, post, shots, upload, openPerson } from "./staff"

// Staff assign a Course and follow it, an Admin takes it, and a draft is previewed.

onAdminPage(approvedSeed)

test("assign a Course, follow it, then remove the Assignment", async () => {
  test.setTimeout(180_000) // accessibility checks at two widths on five screens
  await nav(page, "Teach", /^Assignments/)
  await expect(page.getByRole("heading", { level: 1, name: "Assignments" })).toBeVisible()
  await checkAll(page, "Assignments, none yet")
  await page.getByRole("link", { name: "New Assignment" }).first().click()
  const win = page.getByRole("dialog", { name: "New Assignment" })
  await win.getByLabel("Assign", { exact: true }).selectOption({ label: "Linux first steps" })
  await win.getByRole("checkbox", { name: "admin@example.com" }).check()
  // On a phone too a name shows whole, and whoever is chosen stays in sight while searching for the next.
  await page.setViewportSize({ width: 320, height: 720 })
  const email = win.getByText("admin@example.com")
  expect(await email.evaluate((e) => { const list = e.closest("ul")!; return e.getBoundingClientRect().right <= list.getBoundingClientRect().right && list.scrollWidth <= list.clientWidth })).toBe(true)
  await win.getByLabel("Find Classes or people").fill("nobody-like-this")
  await expect(win.getByText('Nobody matches "nobody-like-this".')).toBeVisible()
  await expect(win.getByRole("checkbox", { name: "admin@example.com" })).toBeChecked()
  await win.getByLabel("Find Classes or people").fill("")
  await page.setViewportSize({ width: 1280, height: 720 })
  await win.getByLabel(/^Due/).fill("2020-01-01")
  await checkAll(page, "New Assignment window")
  await win.getByRole("button", { name: "Assign" }).click()
  await expect(win).toBeHidden()
  const list = page.getByRole("region", { name: "Assignments" })
  await expect(list.getByText("1 past due")).toBeVisible()
  await checkAll(page, "Assignments")
  await list.getByRole("link", { name: "Linux first steps", exact: true }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Linux first steps" })).toBeVisible()
  await expect(page.getByRole("region", { name: "People on Linux first steps" }).getByText("Past due")).toBeVisible()
  await checkAll(page, "one Assignment")
  // Remove asks first, and keeps what its people did.
  await page.getByRole("button", { name: "Remove Assignment" }).click()
  const ask = page.getByRole("dialog", { name: "Remove the Assignment of Linux first steps?" })
  await checkAll(page, "remove Assignment confirmation")
  await ask.getByRole("button", { name: "Remove" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Assignments" })).toBeVisible()
  await expect(page.getByText("No Assignments yet")).toBeVisible()
  // A Range design Assignment links to that Range design's page.
  await page.goto("/teach/designs/ad-basic")
  await expect(page.getByRole("heading", { level: 1, name: "AD basic" })).toBeVisible()
})

test("group people in a Class and assign a Course to it", async () => {
  test.setTimeout(180_000)
  await page.goto("/teach/classes")
  await expect(page.getByText("No Classes yet")).toBeVisible()
  await checkAll(page, "Classes, none yet")
  await page.getByRole("button", { name: "New Class" }).first().click()
  await page.getByLabel("Name").fill("SOC 2026-Q4")
  await page.getByRole("button", { name: "Create" }).click()
  const classes = page.getByRole("list", { name: "Classes" })
  await expect(classes.getByText("SOC 2026-Q4")).toBeVisible()

  // A person joins from their row, and the list counts them. The roster belongs on the Class page.
  await openPerson(page, "admin@example.com")
  await page.getByLabel("Add admin@example.com to a Class").selectOption({ label: "SOC 2026-Q4 (teaches it now)" })
  await expect(page.getByRole("list", { name: "Classes of admin@example.com" })).toContainText("SOC 2026-Q4")
  await checkAll(page, "a person with a Class")
  await shots(page, "person-classes")
  await page.goto("/teach/classes")
  await expect(classes.getByText("1 member", { exact: true })).toBeVisible()
  await checkAll(page, "Classes with a member")
  await shots(page, "classes-summary")
  // An Admin also changes who is in a class on its own page.
  await classes.getByRole("link", { name: /^SOC 2026-Q4/ }).click()
  const tabs = page.getByRole("navigation", { name: "Parts of this Class" })
  await expect(tabs.getByRole("link", { name: "Progress" })).toHaveAttribute("aria-current", "page")
  await tabs.getByRole("link", { name: /^People/ }).click()
  const members = page.getByRole("list", { name: "People in SOC 2026-Q4" })
  await members.getByRole("button", { name: "Remove admin@example.com" }).click()
  await expect(page.getByText("Nobody learns in this Class yet")).toBeVisible()
  await expect(page.getByText("Nobody teaches this Class now.")).toBeVisible()
  await page.getByRole("button", { name: "Add learners" }).click()
  const add = page.getByRole("dialog")
  await add.getByRole("checkbox", { name: /admin@example\.com/ }).check() // staff are chosen one by one
  await add.getByRole("button", { name: "See what changes" }).click()
  await add.getByRole("button", { name: "Add 1 person" }).click()
  await expect(add.getByText("1 person changed.")).toBeVisible()
  await add.getByRole("button", { name: "Close" }).last().click()
  await expect(members.getByRole("combobox", { name: "Role of admin@example.com" })).toHaveValue("learner")
  await checkAll(page, "a class, as an Admin")
  // Who learned in it teaches it, by the role beside the name; as before, the Admin learns in it for what follows.
  const role = members.getByRole("combobox", { name: "Role of admin@example.com" })
  await role.selectOption({ label: "Instructor" })
  await expect(page.getByText(/^Taught by admin\. 0 members/)).toBeVisible()
  await shots(page, "class-people")
  await role.selectOption({ label: "Learner" })
  await expect(page.getByText("Nobody teaches this Class now.")).toBeVisible()

  // An Assignment to the Class reaches its member.
  await nav(page, "Teach", /^Assignments/)
  await page.getByRole("link", { name: "New Assignment" }).first().click()
  const win = page.getByRole("dialog", { name: "New Assignment" })
  await win.getByLabel("Assign", { exact: true }).selectOption({ label: "Linux first steps" })
  await win.getByRole("checkbox", { name: /SOC 2026-Q4/ }).check()
  await win.getByRole("button", { name: "Assign" }).click()
  await expect(win).toBeHidden()
  const list = page.getByRole("region", { name: "Assignments" })
  await expect(list.getByText("SOC 2026-Q4")).toBeVisible()
  await list.getByRole("link", { name: "Linux first steps", exact: true }).click()
  await expect(page.getByRole("region", { name: "People on Linux first steps" }).getByText("through SOC 2026-Q4")).toBeVisible()

  // The Class shows what is assigned to it; deleting it asks first.
  await page.goto("/teach/classes")
  await expect(classes.getByText("Linux first steps")).toBeVisible()
  await checkAll(page, "Classes")
  await classes.getByRole("link", { name: /^SOC 2026-Q4/ }).click()
  await page.getByRole("button", { name: "Change", exact: true }).click()
  await page.getByRole("dialog").getByLabel("Name").fill("SOC 2027-Q1")
  await page.getByRole("button", { name: "Save" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "SOC 2027-Q1" })).toBeVisible()
  await page.getByRole("button", { name: "Delete Class" }).click()
  const ask = page.getByRole("dialog", { name: "Delete the Class SOC 2027-Q1?" })
  await checkAll(page, "delete Class confirmation")
  await ask.getByRole("button", { name: "Delete" }).click()
  await expect(page.getByText("No Classes yet")).toBeVisible()
  await nav(page, "Teach", /^Assignments/)
  await list.getByRole("link", { name: "Linux first steps", exact: true }).click()
  await page.getByRole("button", { name: "Remove Assignment" }).click()
  await page.getByRole("dialog", { name: "Remove the Assignment of Linux first steps?" }).getByRole("button", { name: "Remove" }).click()
  await expect(page.getByText("No Assignments yet")).toBeVisible()
})

test("take a Course: read its pages and launch a Range Unit", async () => {
  test.setTimeout(180_000) // accessibility checks at two widths on six screens
  await nav(page, "Learn", /^Courses/)
  await expect(page.getByRole("heading", { level: 1, name: "Courses" })).toBeVisible()
  await checkAll(page, "Courses to take")
  await page.getByRole("link", { name: /Linux first steps/ }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Linux first steps" })).toBeVisible()
  await expect(page.getByRole("region", { name: "Page: Before you start" })).toBeVisible()
  await checkAll(page, "Course page")
  // The Course page previews; nothing on it deploys. Its one call to action opens the first unit to read.
  await expect(page.getByRole("button", { name: /^Launch/ })).toHaveCount(0)
  await expect(page.getByRole("list", { name: "Outline" }).getByText(/^4 Checks · /)).toBeVisible()
  await page.getByRole("link", { name: /^Start Course: Find your way around/ }).click()
  await expect(page).toHaveURL(/\/courses\/linux-first-steps\/find-your-way$/)
  await expect(page.getByRole("heading", { level: 1, name: "Find your way around" })).toBeVisible()
  await expect(page.getByRole("region", { name: "Instructions" })).toBeVisible()
  // Before launch the unit shows the lab it deploys and what that uses.
  await expect(page.getByRole("region", { name: "Your Range" }).getByRole("heading", { name: "Kali desktop" })).toBeVisible()
  await checkAll(page, "Range Unit before launch")
  // A required Check needs room for its description even in a narrow panel.
  const size = page.viewportSize()!
  await page.setViewportSize({ width: 390, height: 844 })
  const required = page.getByRole("region", { name: "Checks" }).getByText("Required", { exact: true }).first()
  await expect(required).toBeVisible()
  expect(await required.evaluate((badge) => {
    const text = document.createRange()
    text.selectNodeContents(badge.closest("label")!)
    text.setEndBefore(badge)
    return text.getBoundingClientRect().bottom <= badge.getBoundingClientRect().top
  })).toBe(true)
  await page.setViewportSize(size)
  // The unit shows no deploy log, not even to an Admin: it can print the answers. Under Ranges it is folded and asks for
  // nothing until opened; a finished deploy's log then comes once, with no reconnects.
  const logReads: string[] = []
  const onRequest = (r: { url(): string }) => { if (/\/api\/ranges\/\d+\/log$/.test(r.url())) logReads.push(r.url()) }
  page.on("request", onRequest)
  await page.getByRole("button", { name: "Launch Range" }).click()
  await expect(page.getByRole("region", { name: /Kali desktop/ }).getByText("Deployed", { exact: true })).toBeVisible({ timeout: 15_000 })
  await checkAll(page, "Range Unit page")
  await expect(page.getByText("Deploy log")).toHaveCount(0)
  const unitUrl = page.url()
  await page.goto("/ranges")
  await expect(page.getByText("Deploy log", { exact: true })).toBeVisible()
  expect(logReads).toHaveLength(0)
  await page.getByText("Deploy log", { exact: true }).click()
  await expect(page.getByRole("region", { name: "Deploy log" })).toContainText("PLAY RECAP SUCCESS")
  await page.waitForTimeout(4_000) // longer than EventSource's reconnect delay
  expect(logReads).toHaveLength(1)
  await expect(page.getByRole("region", { name: "Deploy log" })).toContainText("PLAY RECAP SUCCESS")
  page.off("request", onRequest)
  await page.goto(unitUrl)
  // The machine opens in a tab of its own, with the lesson and the same answers beside it.
  const opened = page.waitForEvent("popup")
  await page.getByRole("button", { name: "Open in browser" }).click()
  const machine = await opened, panel = machine.getByRole("complementary", { name: "Panel" }), codename = /release codename/
  await expect(panel.getByRole("heading", { level: 2, name: "Find your way around" })).toBeVisible()
  await expect(panel.getByRole("tab", { name: "Instructions" })).toHaveAttribute("aria-selected", "true")
  await checkAll(machine, "Console with its instructions")
  // A tab opens again where it was left.
  const reading = panel.getByRole("tabpanel"), at = () => reading.evaluate((e) => e.scrollTop), window = machine.viewportSize()!
  await machine.setViewportSize({ width: window.width, height: 360 })
  await reading.evaluate((e) => { e.scrollTop = 90 })
  await expect.poll(at).toBe(90)
  await panel.getByRole("tab", { name: "Machine" }).click()
  await panel.getByRole("tab", { name: "Instructions" }).click()
  await expect.poll(at).toBe(90)
  await machine.setViewportSize(window)
  await panel.getByRole("tab", { name: "Checks (4)" }).click()
  await panel.getByLabel(codename).fill("kali")
  await expect(page.getByRole("region", { name: "Checks" }).getByLabel(codename)).toHaveValue("kali")
  await page.getByRole("region", { name: "Checks" }).getByLabel(codename).fill("kali-r")
  await expect(panel.getByLabel(codename)).toHaveValue("kali-r")
  await machine.reload()
  await expect(panel.getByRole("tab", { name: "Checks (4)" })).toHaveAttribute("aria-selected", "true") // where they were
  await expect(panel.getByLabel(codename)).toHaveValue("kali-r")
  await checkAll(machine, "Console with its Checks")
  await shots(machine, "desktop-checks")
  await machine.close()
  // Submit grades every Check; the hints open after a fail, and the state Check fails on what the VM holds.
  const checks = page.getByRole("region", { name: "Checks" })
  await checks.getByLabel(/release codename/).fill("kali-rolling")
  // A Submit the server had no turn for is not counted; the same button sends it again.
  await page.route("**/api/learn/launches/*/submit", (route) => route.fulfill({ status: 503, json: { error: "Guildhall is busy. Try again in a few seconds.", code: "busy" } }), { times: 1 })
  await checks.getByRole("button", { name: "Submit" }).click()
  await expect(checks.getByRole("alert")).toContainText("Not submitted: Guildhall is busy")
  await checks.getByRole("button", { name: "Submit" }).click()
  const grade = checks.getByRole("status").filter({ hasText: /^Last Attempt:/ })
  await expect(grade).toHaveText("Last Attempt: 10 of 40 points, not passed.", { timeout: 15_000 })
  await expect(checks.getByRole("button", { name: /^Open a hint/ })).toHaveCount(3)
  for (const how of await checks.getByText("How it is graded").all()) await how.click()
  await expect(checks.getByText("cat /tmp/guildhall.txt")).toBeVisible() // staff see a state Check's command
  await expect(checks.getByText("proctitle=.*cat /root/flag\\.txt")).toBeVisible() // and an events Check's pattern
  await expect(checks.getByRole("list", { name: "Attempts" }).getByText("Not passed")).toBeVisible()
  await checkAll(page, "Range Unit with an Attempt")
  await shots(page, "range-checks")
  // Reset asks first, rolls the Range back to right after deploy, and keeps the Attempt.
  await page.getByRole("button", { name: "Reset", exact: true }).click()
  await checkAll(page, "Reset confirmation")
  await page.getByRole("dialog", { name: "Reset this Range?" }).getByRole("button", { name: "Reset" }).click()
  await expect(page.getByRole("dialog", { name: "Reset this Range?" })).toBeHidden()
  await expect(page.getByRole("region", { name: /Kali desktop/ }).getByText("Deployed", { exact: true })).toBeVisible({ timeout: 15_000 })
  await expect(checks.getByRole("list", { name: "Attempts" }).getByText("Not passed")).toBeVisible()
  await destroy(page, /Kali desktop/)
  await expect(page.getByRole("button", { name: "Launch Range" })).toBeEnabled({ timeout: 15_000 })
  await expect(grade).toHaveText("Last Attempt: 10 of 40 points, not passed.")
  await expect(checks.getByRole("heading", { name: "Debrief" })).toBeVisible()
})

test("Home offers to continue the Range Unit last worked on", async () => {
  await nav(page, "Learn", /^Home/)
  const next = page.getByRole("region", { name: "Your progress and what to do next" })
  await expect(next.getByText("Find your way around", { exact: true })).toBeVisible()
  await checkAll(page, "Home")
  await shots(page, "home-continue")
  await next.getByRole("link", { name: /^Continue/ }).click()
  await expect(page).toHaveURL(/\/courses\/linux-first-steps\/find-your-way$/)
  await expect(page.getByRole("heading", { level: 1, name: "Find your way around" })).toBeVisible()
})

test("follow a Course's Trainees to an Attempt, and a Class's grid", async () => {
  test.setTimeout(180_000)
  await nav(page, "Teach", /^Courses/)
  await page.getByRole("link", { name: "Linux first steps", exact: true }).click()
  const drawer = page.getByRole("main")
  await drawer.getByRole("link", { name: /^People/ }).click()
  const trainees = drawer.getByRole("region", { name: "People taking Linux first steps" })
  await expect(trainees.getByText("In progress").locator("visible=true").first()).toBeVisible()
  // The version's report heads the list: an explicit denominator, sessions, and best scores.
  const report = drawer.getByRole("region", { name: /^Report of version / })
  await expect(report.getByText(/^\d+ of \d+ passed$/)).toBeVisible()
  await expect(report.getByText(/sessions?$/)).toBeVisible()
  await checkAll(page, "a Course's Trainees")
  await shots(page, "course-trainees-drawer")
  // Back from a person, the list is as it was left: what was searched for, and the focus on their name.
  await page.route(/\/api\/courses\/\d+\/trainees$/, async (route) => {
    const res = await route.fetch()
    const [one] = (await res.json()) as { id: number; email: string }[]
    await route.fulfill({ response: res, json: [one, ...["ann", "bob", "cyd"].map((n, i) => ({ ...one, id: 90001 + i, email: `${n}@example.com` }))] })
  })
  await page.reload()
  const search = drawer.getByRole("searchbox", { name: "Search people" })
  await search.fill("admin")
  // The first time they go back before the person's Attempts are read, while the focus is on the page's heading.
  let letGo = () => {}
  const held = new Promise<void>((r) => (letGo = r))
  const attemptsOf = /\/api\/courses\/\d+\/trainees\/\d+$/
  await page.route(attemptsOf, async (route) => { await held; await route.continue() })
  for (const [back, took] of [
    [() => page.goBack(), () => drawer.getByRole("heading", { level: 1 })],
    [() => page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "Linux first steps" }).click(), () => drawer.locator("b[tabindex='-1']")],
  ] as const) {
    await expect(trainees.getByRole("link")).toHaveCount(1)
    await trainees.getByRole("link", { name: /^admin/ }).click()
    await expect(trainees).toHaveCount(0)
    await expect(took()).toBeFocused()
    await back()
    letGo()
    await expect(search).toHaveValue("admin")
    await expect(trainees.getByRole("link", { name: /^admin/ })).toBeFocused()
  }
  await page.unroute(attemptsOf)
  await page.unroute(/\/api\/courses\/\d+\/trainees$/)
  // Each Check of an Attempt shows what it expected beside what was found.
  await trainees.getByRole("link", { name: /^admin/ }).click()
  const attempts = drawer.getByRole("region", { name: "Attempts at Find your way around" })
  await expect(attempts.getByRole("list", { name: "Check results" }).getByText("Expected:").first()).toBeVisible()
  await expect(attempts.getByText("kali-rolling").first()).toBeVisible()
  // The person's timeline: each launch, its Attempt, and the statements recorded of them.
  const timeline = drawer.getByRole("region", { name: "Timeline" })
  await timeline.locator("summary").click()
  await expect(timeline.getByText("Launch", { exact: true }).first()).toBeVisible()
  await expect(timeline.getByText("Attempt", { exact: true }).first()).toBeVisible()
  await timeline.getByRole("checkbox", { name: "Show unit keys and statement details" }).press("Space")
  await expect(timeline.getByText("find-your-way", { exact: true }).first()).toBeVisible()
  await checkAll(page, "a Trainee's Attempts")
  await shots(page, "trainee-attempts-drawer", () => timeline.scrollIntoViewIfNeeded())
  await page.keyboard.press("Escape")

  // A paged fixture over the real Timeline. Its first page holds a launch whose Attempt is on the second page, and two
  // launches of publisher AUs of one title, which read apart. The second page fails once: following the link then
  // stops until Older asks again.
  const at = new Date().toISOString()
  let secondPage = 0
  const attempt = (id: number, passed: boolean) => ({ key: `attempt/${id}`, at, kind: "attempt", unit: "find-your-way", attemptId: id, points: passed ? 40 : 10, total: 40, passed, state: "graded" }) satisfies TimelineEvent
  await page.route(/\/api\/courses\/\d+\/trainees\/\d+\/timeline/, async (route) => {
    const u = new URL(route.request().url())
    if (u.searchParams.get("before") === "fixture") {
      if (secondPage++ === 0) return route.fulfill({ status: 503, json: { error: "The server is busy." } })
      return route.fulfill({ json: { events: [attempt(4242, false)] } })
    }
    const real = await (await route.fetch()).json()
    real.events = [
      { key: "launch/4242", at, kind: "launch", unit: "find-your-way", launchId: 4242, attemptId: 4242, state: "ended" },
      { key: "launch/4301", at, kind: "launch", unit: "How rocks form (AU 1)", launchId: 4301, state: "ended" },
      { key: "launch/4303", at, kind: "launch", unit: "How rocks form (AU 3)", launchId: 4303, state: "ended" },
      ...real.events,
    ]
    real.next = "fixture"
    return route.fulfill({ json: real })
  })
  await page.reload() // the person has an address of their own
  await timeline.locator("summary").click()
  await expect(timeline.getByText("How rocks form (AU 1)")).toBeVisible()
  await expect(timeline.getByText("How rocks form (AU 3)")).toBeVisible()
  await timeline.getByRole("link", { name: "Attempt #4242" }).click()
  await expect(timeline.getByRole("alert")).toContainText("The server is busy.")
  await page.waitForTimeout(1_500)
  expect(secondPage).toBe(1) // the failed page is not asked again on its own
  await expect(timeline.getByText("How rocks form (AU 1)")).toBeVisible() // what loaded still shows
  await expect(timeline.getByRole("button", { name: "Older", exact: true })).toHaveCount(0) // one way to ask again
  await timeline.getByRole("button", { name: "Retry Older events" }).click()
  await expect(timeline.locator("#tl-attempt\\/4242")).toBeVisible()
  await timeline.getByRole("link", { name: "Attempt #4242" }).click()
  await expect(timeline.locator("#tl-attempt\\/4242")).toBeFocused()
  await page.unrouteAll({ behavior: "ignoreErrors" })
  await page.keyboard.press("Escape")

  // A Class's grid: its members against the Courses they are taking.
  await page.goto("/teach/classes")
  await page.getByRole("button", { name: "New Class" }).first().click()
  await page.getByLabel("Name").fill("Red Cell")
  await page.getByRole("button", { name: "Create" }).click()
  await openPerson(page, "admin@example.com")
  await page.getByLabel("Add admin@example.com to a Class").selectOption({ label: "Red Cell (teaches it now)" })
  await expect(page.getByRole("list", { name: "Classes of admin@example.com" })).toContainText("Red Cell")
  // The grid is of what the Class was assigned, whatever else its people take.
  const { id: red } = ((await (await page.request.get("/api/classes")).json()) as { id: number; name: string }[]).find((c) => c.name === "Red Cell")!
  const { id: given } = (await (await post("/api/assignments", { kind: "course", slug: "linux-first-steps", classIds: [red] })).json()) as { id: number }
  await page.goto("/teach/classes")
  // Many Classes come a page at a time, and the search finds any of them.
  await page.route("**/api/classes", async (r) => {
    const real = (await (await r.fetch()).json()) as { id: number; name: string }[]
    await r.fulfill({ json: [...real, ...Array.from({ length: 30 }, (_, i) => ({ ...real[0], id: 9000 + i, name: `Intake ${i + 1}` }))] })
  })
  await page.reload()
  const classes = page.getByRole("list", { name: "Classes" }).getByRole("listitem")
  await expect(classes).toHaveCount(25)
  await page.getByRole("button", { name: /^Show \d+ more$/ }).click()
  await expect(page.getByRole("link", { name: /^Intake 30/ })).toBeVisible()
  await page.reload()
  await page.getByLabel("Search Classes").fill("Intake 30")
  await expect(classes).toHaveCount(1)
  await page.unroute("**/api/classes")
  await page.reload()
  await page.getByRole("list", { name: "Classes" }).getByRole("link", { name: /^Red Cell/ }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Red Cell" })).toBeVisible()
  const grid = page.getByRole("region", { name: "Progress of Red Cell" })
  await expect(grid.getByText("In progress")).toBeVisible()
  await checkAll(page, "a Class's grid")
  await shots(page, "class-grid")
  await expect(grid.getByRole("link", { name: /open admin@example.com's evidence in Linux first steps$/ })).toHaveAttribute("href", /\/teach\/courses\/[^/]+\/people\/\d+$/)
  await grid.getByRole("link", { name: /^Linux first steps/ }).click()
  await expect(page.getByRole("main").getByRole("region", { name: "People taking Linux first steps" })).toBeVisible()
  await page.keyboard.press("Escape")
  await post(`/api/assignments/${given}/delete`)
})

test("an Author previews a draft before any release, and nothing is recorded", async () => {
  test.setTimeout(300_000) // accessibility checks at two widths on three screens
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/draft-lesson`
  mkdirSync(dir, { recursive: true })
  writeFileSync(`${dir}/course.yml`, `title: Draft lesson
description: A draft to play before a release.
units:
  - kind: page
    key: intro
    title: Read first
    page: intro.md
  - kind: quiz
    key: check
    title: Quick quiz
    pass_mark: 1
    questions:
      - {key: q1, prompt: "Which command lists files?", choices: [{key: a, text: ls}, {key: b, text: cd}], answer: a}
  - kind: range
    key: lab
    title: Hands-on
    blueprint: kali-desktop
    instructions: lab.md
    checks:
      - {key: answer, kind: flag, description: The flag, points: 10, answer: guildhall}
`)
  writeFileSync(`${dir}/intro.md`, "# Draft\n\nThis page is a draft.\n")
  writeFileSync(`${dir}/lab.md`, "Find the flag.\n")
  const before = ((await (await page.request.get("/api/courses")).json()) as unknown[]).length

  const { projectId } = await upload(page.request, "courses/draft-lesson")
  const project = `/forge/projects/${projectId}`
  await page.goto(project)
  await page.getByRole("button", { name: "Preview", exact: true }).click()
  await expect(page).toHaveURL(/\/forge\/preview\/[^/]+$/)
  await expect(page.getByRole("heading", { level: 1, name: "Preview: Draft lesson" })).toBeVisible()
  await checkAll(page, "Preview")

  // The page, read in the Preview.
  await page.getByRole("link", { name: "Read first" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Read first" })).toBeVisible()
  await expect(page.getByText("A staff Preview of a draft")).toBeVisible()
  await checkAll(page, "Preview activity")
  await page.getByRole("button", { name: "Mark as read and go on" }).click()

  // The quiz comes next, passed.
  await expect(page.getByRole("heading", { level: 1, name: "Quick quiz" })).toBeVisible()
  await page.getByRole("radio", { name: "ls" }).check()
  await page.getByRole("button", { name: "Submit answers" }).click()
  await expect(page.getByRole("status").getByText("100%")).toBeVisible()

  // The Range Unit: no Range, a simulated grader marked so.
  await page.getByRole("button", { name: /^Next: Hands-on/ }).click()
  await expect(page.getByRole("heading", { level: 2, name: "Simulated grader" })).toBeVisible()
  await page.getByRole("button", { name: "Simulate a pass" }).click()
  await expect(page.getByText("Simulated: Passed")).toBeVisible()
  await checkAll(page, "Preview Range Unit")
  await shots(page, "preview-play-range")
  await page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last().click()

  // End goes back to the project, with nothing released, and Back finds it ended.
  await page.getByRole("button", { name: "End Preview" }).click()
  await expect(page).toHaveURL(new RegExp(`${project}$`))
  await page.goBack()
  await expect(page.getByRole("alert").filter({ hasText: "This Preview has ended" })).toBeVisible()
  await expect(page.getByRole("button", { name: "End Preview" })).toHaveCount(0)
  expect(((await (await page.request.get("/api/courses")).json()) as unknown[]).length).toBe(before)
})

test("Remove says whose Assignment goes when a Course has two", async () => {
  const slug = "linux-first-steps"
  for (const name of ["maya", "noor"]) await (await person(`${name}@example.com`, {})).context().close()
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  const { id: klass } = (await (await post("/api/classes", { name: "Night shift" })).json()) as { id: number }
  const idOf = (email: string) => people.find((p) => p.email === email)!.id
  await post(`/api/classes/${klass}/learners`, { personId: idOf("noor@example.com"), learns: true })
  const ids: number[] = []
  for (const to of [{ personIds: [idOf("maya@example.com")] }, { classIds: [klass], opensOn: "2020-01-01", closesOn: "2020-01-02" }])
    ids.push(((await (await post("/api/assignments", { kind: "course", slug, ...to })).json()) as { id: number }).id)
  const ask = page.getByRole("dialog", { name: "Remove the Assignment of Linux first steps?" })
  await page.goto(`/teach/assignments/${ids[1]}`)
  await page.getByRole("button", { name: "Remove Assignment" }).click()
  await expect(ask).toContainText("Class Night shift")
  await expect(ask).toContainText("1 Jan 2020 to 2 Jan 2020")
  await expect(ask).not.toContainText("maya")
  await ask.getByRole("button", { name: "Cancel" }).click()
  await page.goto(`/teach/assignments/${ids[0]}`)
  await page.getByRole("button", { name: "Remove Assignment" }).click()
  await expect(ask).toContainText("maya@example.com")
  await expect(ask).not.toContainText("Night shift")
  await checkAll(page, "remove one of two Assignments")
  await shots(page, "assignment-remove")
  await ask.getByRole("button", { name: "Remove" }).click()
  // The other one is over, so it is under Closed.
  await expect(page.getByText("Nothing is assigned now")).toBeVisible()
  await page.getByRole("button", { name: "Show closed" }).click()
  await expect(page.getByRole("region", { name: "Assignments" }).getByText("Night shift")).toBeVisible()
  await shots(page, "assignments-only-closed")
})

test("a phone opens the Arena outline and moves to another challenge", async () => {
  editContent("courses/first-flag/course.yml", (s) => s + `
  - key: second
    title: Second challenge
    blueprint: kali-desktop
    instructions: flag.md
    checks:
      - {key: second, kind: flag, description: The second flag, points: 10, answer: two}
`)
  const courseId = await approvedCourse("first-flag")
  await post(`/api/courses/${courseId}/visibility`, { public: true })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto("/arena/first-flag/flag")
  const nav = page.getByRole("navigation", { name: "Course", exact: true })
  await nav.getByText(/^Unit 1 of \d+$/).click()
  const next = nav.getByRole("link", { name: "Second challenge", exact: true })
  await expect(next).toBeVisible()
  await checkAll(page, "open Arena outline")
  await shots(page, "arena-outline")
  await next.click()
  await expect(page.getByRole("heading", { level: 1, name: "Second challenge" })).toBeVisible()
  await expect(nav.getByRole("list", { name: "Outline" })).toHaveCount(0)
})

test("a lesson leads to the Range Unit and back, and what comes next names what it leaves out", async () => {
  test.setTimeout(120_000)
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/there-and-back`
  mkdirSync(dir, { recursive: true })
  writeFileSync(`${dir}/course.yml`, `title: There and back
units:
  - {kind: page, key: start, title: Start here, page: start.md}
  - kind: range
    key: lab
    title: The lab
    blueprint: kali-desktop
    instructions: lab.md
    checks: [{key: word, kind: flag, description: The word, points: 10, answer: sesame}]
  - {kind: page, key: sheet, title: On one page, page: sheet.md, sheet: true, move_on: NotApplicable}
  - {kind: page, key: end, title: The end, page: end.md}
`)
  const long = Array.from({ length: 40 }, (_, i) => `Line ${i + 1}.`).join("\n\n")
  writeFileSync(`${dir}/start.md`, `${long}\n\nOpen [the lab](#lab) and launch it.\n\n${long}\n`)
  for (const f of ["lab", "sheet", "end"]) writeFileSync(`${dir}/${f}.md`, "Text.\n")
  await post(`/api/courses/${await approvedCourse("there-and-back")}/visibility`, { public: true })
  await page.goto("/courses/there-and-back/start")
  const there = page.getByRole("region", { name: "Page", exact: true }).getByRole("link", { name: "the lab" })
  await there.click()
  await expect(page.getByRole("heading", { level: 1, name: "The lab" })).toBeVisible()
  await expect(page.getByRole("link", { name: "Back to: Start here" })).toBeVisible()
  await checkAll(page, "a Range Unit opened from a lesson")
  await page.getByRole("button", { name: "Launch Range" }).click()
  // While it comes up, the way back ends at the words they left.
  await page.getByRole("link", { name: "Read on: Start here" }).click()
  await expect(there).toBeFocused()
  await expect(there).toBeInViewport()
  await there.click()
  await expect(page.getByRole("region", { name: /Kali desktop/ }).getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })
  const opened = page.waitForEvent("popup")
  await page.getByRole("button", { name: "Open in browser" }).click()
  const machine = await opened, panel = machine.getByRole("complementary", { name: "Panel" })
  await panel.getByRole("tab", { name: "Checks (1)" }).click()
  await expect(panel.getByRole("button", { name: "Submit" })).toHaveClass(/primary/)
  await panel.getByLabel("The word").fill("sesame")
  await panel.getByRole("button", { name: "Submit" }).click()
  // Passed: the console leads on too, and Submit is not the thing to press any more.
  const on = panel.getByRole("link", { name: "Next: Start here" })
  await expect(on).toBeVisible({ timeout: 15_000 })
  await expect(panel.getByRole("button", { name: "Submit" })).not.toHaveClass(/primary/)
  await checkAll(machine, "Console after a pass")
  await on.click()
  await expect(machine).toHaveURL(/\/courses\/there-and-back\/start/)
  await machine.getByRole("button", { name: "Mark as read and go on" }).click()
  await expect(machine).not.toHaveURL(/\/start$/) // it goes on once the read is saved
  await machine.close()
  await page.goto("/courses/there-and-back/lab")
  await expect(page.getByRole("link", { name: "Next: The end" })).toBeVisible()
  await expect(page.getByText("Optional: On one page")).toBeVisible()
  await expect(page.getByRole("link", { name: /^(Read on|Back to): / })).toHaveCount(0)
  await checkAll(page, "a passed Range Unit with an optional unit after it")
  await page.getByRole("link", { name: "On one page" }).first().click()
  await expect(page.getByRole("heading", { level: 1, name: "On one page" })).toBeVisible()
  await page.goto("/courses/there-and-back/lab")
  await destroy(page, /Kali desktop/)
})
