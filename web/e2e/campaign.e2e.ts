import { mkdirSync, writeFileSync } from "node:fs"
import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, failUntilRetry, invitedLearner, nav, onAdminPage, page, shots, openPerson } from "./staff"

// A Campaign from its making to its removal, and the learning records its Trainee keeps.

onAdminPage(invitedLearner)

/** An approved Private Course of one quiz. */
async function quizCourse(folder: string, title: string) {
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${folder}`
  mkdirSync(dir, { recursive: true })
  writeFileSync(`${dir}/course.yml`, `title: ${title}\nunits:\n  - kind: quiz\n    key: check\n    title: Check\n    pass_mark: 0.5\n    questions:\n      - {key: q1, prompt: "Is a share a folder?", choices: [{key: y, text: "Yes"}, {key: n, text: "No"}], answer: y}\n`)
  await approvedCourse(folder)
}

test("assign a Campaign to a Class: its member sees the goal, the first Course, no locked title, and the next once the first counts", async () => {
  test.setTimeout(300_000)
  // Two Private quiz Courses, approved; a Class with the learner in it.
  for (const [folder, title] of [["share-basics", "Share basics"], ["share-rights", "Share rights"]]) await quizCourse(folder, title)
  const night = (await (await page.request.post("/api/classes", { data: { name: "Night shift" } })).json()).id
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  const learnerID = people.find((p) => p.email === "learner@example.com")!.id
  expect((await page.request.post(`/api/classes/${night}/learners`, { data: { personId: learnerID, learns: true } })).status()).toBeLessThan(300)

  // Staff make it from Assignments: title, goal, the Courses in order, one Class.
  await nav(page, "Teach", /^Assignments/)
  await page.reload()
  await page.route("**/api/classes", (r) => r.fulfill({ status: 503, json: { error: "unavailable" } }), { times: 1 })
  await page.getByRole("link", { name: "New Campaign" }).click()
  const win = page.getByRole("dialog", { name: "New Campaign" })
  const retry = win.getByRole("button", { name: /Retry The Classes/ })
  await expect(retry).toBeVisible()
  await expect(win.getByLabel("Class")).not.toContainText("No Classes yet")
  await retry.click()
  await win.getByLabel("Title").fill("Shared folders")
  await win.getByLabel("Goal").fill("Read and change who may open a shared folder.")
  for (const slug of ["share-rights", "share-basics"]) {
    const course = win.getByLabel("Course to add")
    await course.selectOption(slug)
    await expect(course.locator("option:checked")).toContainText(slug)
    await win.getByRole("button", { name: "Add" }).click()
  }
  await win.getByRole("button", { name: /Move Share basics.*up/ }).click()
  await expect(win.getByRole("button", { name: /Move Share basics.*down/ })).toBeFocused()
  await expect(win.getByRole("status")).toContainText("Share basics (share-basics), Share rights (share-rights)")
  await expect(win.getByRole("list", { name: "Chosen Courses, in order" }).getByRole("listitem").first()).toContainText("share-basics")
  await win.getByLabel("Class").selectOption({ label: "Night shift (1 person)" })
  await checkAll(page, "New Campaign window")
  await shots(page, "new-campaign-window")
  await win.getByRole("button", { name: "Assign Campaign" }).click()
  await expect(win).toBeHidden()
  await expect(page.getByRole("link", { name: "New Campaign" })).toBeFocused()
  const list = page.getByRole("region", { name: "Assignments" })
  await list.getByRole("link", { name: "Shared folders", exact: true }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Shared folders" })).toBeVisible()
  await expect(page.getByRole("list", { name: "Courses in order" }).getByRole("listitem").nth(1)).toContainText("Share rights")
  await checkAll(page, "a Campaign")
  await shots(page, "campaign-detail")
  await page.goto(`/teach/classes/${night}`)
  await expect(page.getByRole("region", { name: "Progress of Night shift" })).toContainText("0/2 done")
  await expect(page.getByText(/No Course is assigned to this Class/)).toHaveCount(0)

  // The member's Home has one row, with the goal and where they are, and Continue says which Campaign it is of.
  const learner = await (await page.context().browser()!.newContext()).newPage()
  await learner.goto("/login")
  await learner.getByLabel("Email").fill("learner@example.com")
  await learner.getByLabel("Password").fill("learner horse battery")
  await learner.getByRole("button", { name: "Sign in" }).click()
  await expect(learner).toHaveURL(/:\d+\/$/)
  await expect(learner.getByText("Read and change who may open a shared folder.")).toBeVisible()
  await expect(learner.getByText("0/2 done · Course 1 of 2: Share basics")).toBeVisible()
  const next = learner.getByRole("region", { name: "Your progress and what to do next" })
  await expect(next).toContainText("Shared folders, Course 1 of 2")
  await checkAll(learner, "a Trainee's Home with a Campaign")
  const topOfHome = () => learner.evaluate(() => window.scrollTo(0, 0))
  await shots(learner, "home-campaign", topOfHome)
  await learner.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Paths", exact: true }).click({ timeout: 5000 })
  const paths = learner.getByRole("region", { name: "Assigned to you" })
  await expect(paths.getByRole("link", { name: "Open Campaign: Shared folders" })).toBeVisible()
  await expect(learner.getByRole("main")).not.toContainText("Share rights")
  await checkAll(learner, "Assigned paths")
  await paths.getByRole("link", { name: "Open Campaign: Shared folders" }).click()
  await expect(learner.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Paths", exact: true })).toHaveAttribute("aria-current", "page")
  await learner.goto("/")
  // Its page has the Courses in order: the first one open, the second locked and unnamed, with what opens it.
  await learner.getByRole("link", { name: "Open Shared folders" }).click()
  await expect(learner.getByRole("heading", { level: 1, name: "Shared folders" })).toBeFocused()
  const progress = learner.getByRole("region", { name: "Campaign progress" })
  await expect(progress).toContainText("0 of 2 Courses done")
  await expect(progress.getByRole("progressbar", { name: "Courses done" })).toHaveAttribute("aria-valuenow", "0")
  const steps = learner.getByRole("list", { name: "Shared folders: Courses in order" })
  await expect(steps.getByRole("listitem").first()).toContainText("Share basics")
  await expect(steps.getByRole("listitem").nth(1)).toContainText("Course 2")
  await expect(steps.getByRole("listitem").nth(1)).toContainText("Opens once you pass Course 1. Its title shows then")
  await expect(steps.getByRole("listitem").nth(1)).toContainText("Locked")
  await expect(steps.getByRole("listitem").nth(1).getByRole("link")).toHaveCount(0)
  await expect(learner.getByText("Read and change who may open a shared folder.")).toBeVisible()
  await expect(learner.getByText("Share rights")).toHaveCount(0)
  expect((await learner.request.get("/api/learn/courses/share-rights")).status()).toBe(404)
  expect((await learner.request.get("/api/learn/courses/share-basics")).status()).toBe(200)
  await checkAll(learner, "a Campaign's page")
  await shots(learner, "campaign", topOfHome)
  await expect(steps.locator("li[aria-current=step] details")).toHaveAttribute("open", "")
  const views = learner.getByRole("group", { name: "Show as" })
  await views.getByRole("button", { name: "Path" }).click()
  const map = learner.getByRole("group", { name: "Shared folders: Courses in order" })
  await expect(map).toContainText("Share basics")
  await expect(map).not.toContainText("Share rights")
  await learner.reload()
  await expect(map).toBeVisible()
  await views.getByRole("button", { name: "List" }).click()
  await expect(steps).toBeVisible()
  await expect(learner.getByRole("link", { name: "Start Course 1: Share basics" })).toBeVisible()
  await learner.getByRole("link", { name: "Start Course 1: Share basics" }).click()
  await expect(learner.getByRole("heading", { level: 1, name: "Share basics" })).toBeVisible()
  await expect(learner.getByText("Course 1 of 2 in the Campaign")).toBeVisible()
  await learner.getByRole("link", { name: "Shared folders" }).click()
  await expect(steps).toBeVisible()

  // Passing the first Course opens the second at once: its title shows, 1/2 done, and Start leads there.
  const basics = (await (await learner.request.get("/api/learn/courses/share-basics")).json()) as { units: { key: string; au?: number }[] }
  const au = basics.units.find((u) => u.key === "check")!.au
  const launch = (await (await learner.request.post(`/api/learn/courses/share-basics/aus/${au}/launch`, { data: {} })).json()) as { id: number }
  for (const [action, data] of [["start", {}], ["responses", { responses: { q1: "y" } }], ["close", {}]] as const) {
    expect((await learner.request.post(`/api/learn/launches/${launch.id}/${action}`, { data })).status()).toBeLessThan(300)
  }
  await expect(async () => {
    await learner.goto("/")
    await expect(learner.getByText("1/2 done")).toBeVisible({ timeout: 1000 })
  }).toPass({ timeout: 30_000 })
  await learner.getByRole("link", { name: "Open Shared folders" }).click()
  await expect(steps.getByRole("listitem").first()).toContainText("Passed")
  await expect(steps.getByRole("listitem").nth(1)).toContainText("Share rights")
  await expect(steps.getByRole("listitem").nth(1)).toContainText("Not started")
  await expect(learner.getByRole("link", { name: "Course overview Share rights" })).toBeVisible()
  expect((await learner.request.get("/api/learn/courses/share-rights")).status()).toBe(200)
  await checkAll(learner, "a Campaign's page with its second Course open")
  await shots(learner, "campaign-unlocked", topOfHome)
  await learner.getByRole("link", { name: "Start Course 2: Share rights" }).click()
  await expect(learner.getByRole("heading", { level: 1, name: "Share rights" })).toBeVisible()

  // Staff's roster shows each member as their Home does. Two more people named learner, one with a long
  // email and a Course with a new version, as the server would list them; the learner's own row is the server's.
  const campaignID = ((await (await page.request.get("/api/assignments/page")).json()) as { items: { assignment: { id: number; kind: string; title: string } }[] })
    .items.map((x) => x.assignment).find((a) => a.kind === "campaign" && a.title === "Shared folders")!.id
  const longEmail = `learner@${"night-shift-".repeat(5)}training.example.com`
  type Row = { id: number; email: string; direct: boolean; campaign: { stepsDone: number; waiting?: string; steps: { status?: string; locked: boolean }[] } }
  await page.route(`**/api/assignments/${campaignID}`, async (r) => {
    const res = await r.fetch()
    const c = (await res.json()) as { id: number; people: Row[] }
    const real = c.people.find((p) => p.email === "learner@example.com")!
    const fresh = (status: string, waiting?: string) => ({ ...real.campaign, stepsDone: 0, waiting,
      steps: real.campaign.steps.map((s, i) => ({ ...s, status: i === 0 ? status : "not_started", locked: i > 0 })) })
    c.people.push(
      { ...real, id: 90001, email: "learner@other.example", campaign: fresh("in_progress", "Course 1 has a new version. Continue there. Work on earlier versions is kept and unchanged Courses still count.") },
      { ...real, id: 90002, email: longEmail, campaign: fresh("not_started") },
      { ...real, id: 90003, email: "fourth@example.com", campaign: fresh("not_started") },
    )
    await r.fulfill({ response: res, json: c })
  })
  await page.goto(`/teach/assignments/${campaignID}`)
  const roster = page.getByRole("region", { name: "People on Shared folders" })
  const row = (email: string) => roster.getByRole("row").filter({ hasText: email })
  await expect(row("learner@example.com")).toContainText("1/2 done")
  await expect(row("learner@example.com")).toContainText("Next: open Share rights (Course 2, v1)")
  await expect(row("learner@other.example")).toContainText("Waiting")
  await expect(row("learner@other.example")).toContainText("Course 1 has a new version")
  await expect(row(longEmail)).toContainText("Not started")
  // Three people named learner, each told apart by the whole email beside the name.
  await expect(roster.getByRole("link", { name: /^learner\b.*open their evidence/ })).toHaveCount(3)
  await expect(row("learner@other.example").getByRole("link")).toHaveAccessibleName(/learner@other\.example/)
  await checkAll(page, "a Campaign's roster")
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await shots(page, "campaign-roster")
  await page.getByLabel("Search its people").fill("waiting")
  await expect(roster.getByRole("row")).toHaveCount(2)
  await expect(page.getByRole("status").filter({ hasText: "Showing 1 of 4" })).toBeVisible()
  await page.getByLabel("Search its people").fill("")
  // By keyboard, at phone width, a name reaches that person's evidence on the version their row shows.
  const wide = page.viewportSize()!
  await page.setViewportSize({ width: 390, height: 844 })
  const evidence = row("learner@example.com").getByRole("link", { name: /open their evidence in Share rights v1$/ })
  await evidence.focus()
  await expect(evidence).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(page).toHaveURL(new RegExp(`/teach/courses/share-rights/people/${learnerID}\\?v=1$`))
  await expect(page.getByRole("heading", { level: 1, name: "Share rights" })).toBeVisible()
  await expect(page.getByRole("main").getByText("learner@example.com", { exact: true })).toBeVisible()
  await page.setViewportSize(wide)
  await page.unrouteAll({ behavior: "ignoreErrors" })

  // A failed read offers Retry and keeps the Campaign in the address; it never says nobody is on it.
  let press = await failUntilRetry(page, `**/api/assignments/${campaignID}`)
  await page.goto(`/teach/assignments/${campaignID}`)
  const retryRoster = page.getByRole("button", { name: /^Retry/ })
  await expect(retryRoster).toBeVisible()
  await expect(page.getByText(/Nobody is/)).toHaveCount(0)
  await press(retryRoster)
  await expect(page.getByRole("heading", { level: 1, name: "Shared folders" })).toBeVisible()
  await expect(row("learner@example.com")).toContainText("1/2 done")

  // The Class's grid shows the same, its Course linking to that person's evidence; a member who moves leaves both.
  press = await failUntilRetry(page, `**/api/classes/${night}/progress`)
  await page.goto(`/teach/classes/${night}`)
  const retryGrid = page.getByRole("button", { name: /Retry This Class's progress/ })
  await expect(retryGrid).toBeVisible()
  await expect(page.getByText(/0 members|Nobody in this Class/)).toHaveCount(0)
  await press(retryGrid)
  const nightGrid = page.getByRole("region", { name: "Progress of Night shift" })
  await expect(nightGrid.getByRole("link", { name: /^Evidence.*learner@example\.com.*Share rights/ })).toBeVisible()
  await expect(nightGrid).toContainText("1/2 done")
  await expect(nightGrid).toContainText("Next: open Share rights (Course 2, v1)")
  await checkAll(page, "a Class's grid with a Campaign")
  await page.evaluate(() => { (document.activeElement as HTMLElement | null)?.blur(); document.querySelectorAll("[role=region]").forEach((r) => { r.scrollLeft = 0 }) })
  await shots(page, "class-grid-campaign")
  await page.setViewportSize({ width: 390, height: 844 })
  const gridEmail = nightGrid.getByRole("cell").first().getByText("learner@example.com", { exact: true })
  expect(await gridEmail.evaluate((e) => e.getBoundingClientRect().right <= e.closest("td")!.getBoundingClientRect().right)).toBe(true)
  const gridEvidence = nightGrid.getByRole("link", { name: /^Evidence.*learner@example\.com.*Share rights/ })
  await gridEvidence.focus()
  await expect(gridEmail).toBeInViewport()
  if (process.env.GUILDHALL_SHOTS) await page.screenshot({ path: `${process.env.GUILDHALL_SHOTS}/phone-class-grid-evidence.png` })
  await page.keyboard.press("Enter")
  await expect(page.getByRole("heading", { level: 1, name: "Share rights" })).toBeVisible()
  await expect(page.getByRole("main").getByText("learner@example.com", { exact: true })).toBeVisible()
  await page.setViewportSize(wide)
  // A missing version must never silently substitute the current version.
  await page.goto(`/teach/courses/share-rights/people/${learnerID}?v=2`)
  await expect(page.getByRole("alert").filter({ hasText: "share-rights v2" })).toBeVisible()
  await expect(page.getByRole("region", { name: "People taking Share rights" })).toHaveCount(0)
  await shots(page, "campaign-version-missing")
  expect((await page.request.post(`/api/classes/${night}/learners`, { data: { personId: learnerID, learns: false } })).status()).toBeLessThan(300)
  await page.goto(`/teach/assignments/${campaignID}`)
  await expect(page.getByText("Nobody is in Night shift yet.")).toBeVisible()
  // A failed refresh of an empty roster must not repeat the old empty state after a member joins.
  await page.getByRole("link", { name: /People and evidence of Share basics/ }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Share basics" })).toBeVisible()
  expect((await page.request.post(`/api/classes/${night}/learners`, { data: { personId: learnerID, learns: true } })).status()).toBeLessThan(300)
  press = await failUntilRetry(page, `**/api/assignments/${campaignID}`)
  await page.goBack()
  await expect(retryRoster).toBeVisible()
  await expect(page.getByText(/Nobody is in|0 people now/)).toHaveCount(0)
  await press(retryRoster)
  await expect(row("learner@example.com")).toContainText("1/2 done")

  // Passing the second Course keeps one dated receipt: Home and the roster say the same local day, Home
  // offers no Continue in it, and the receipt outlives the Campaign's removal.
  const rights = (await (await learner.request.get("/api/learn/courses/share-rights")).json()) as { units: { key: string; au?: number }[] }
  const rightsLaunch = (await (await learner.request.post(`/api/learn/courses/share-rights/aus/${rights.units.find((u) => u.key === "check")!.au}/launch`, { data: {} })).json()) as { id: number }
  for (const [action, data] of [["start", {}], ["responses", { responses: { q1: "y" } }], ["close", {}]] as const) {
    expect((await learner.request.post(`/api/learn/launches/${rightsLaunch.id}/${action}`, { data })).status()).toBeLessThan(300)
  }
  const completedBadge = learner.getByText(/^Completed \d{1,2} [A-Z][a-z]{2}$/)
  await expect(async () => {
    await learner.goto("/")
    await expect(completedBadge).toBeVisible({ timeout: 1000 })
  }).toPass({ timeout: 30_000 })
  const completed = (await completedBadge.textContent())!.trim()
  await checkAll(learner, "a Trainee's Home with a completed Campaign")
  await shots(learner, "home-campaign-completed", topOfHome)
  await learner.getByRole("link", { name: "Open Shared folders" }).click()
  await expect(learner.getByText(`${completed} on Course 1 v1, Course 2 v1. A later version of a Course never takes this back.`)).toBeVisible()
  await expect(learner.getByRole("link", { name: "Review Course 2: Share rights" })).toBeVisible()
  expect((await (await learner.request.get("/api/home")).json()).continue?.course ?? "").not.toMatch(/^share-/)
  await checkAll(learner, "a completed Campaign's page")
  await shots(learner, "campaign-completed", topOfHome)
  await page.reload()
  await expect(row("learner@example.com")).toContainText("Finished")
  await expect(row("learner@example.com")).toContainText(`${completed} on Course 1 v1, Course 2 v1.`)

  // Removing it asks first, and takes the Courses it opened away.
  await page.getByRole("button", { name: "Remove Campaign" }).click()
  const ask = page.getByRole("dialog", { name: "Remove the Assignment of Shared folders?" })
  await expect(ask).toContainText("Its Courses no longer open through it")
  // Even an open confirmation must stop if the roster goes stale.
  press = await failUntilRetry(page, `**/api/assignments/${campaignID}`)
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange", { bubbles: true })))
  await expect(ask.getByRole("button", { name: "Remove" })).toBeDisabled({ timeout: 35_000 })
  await ask.getByRole("button", { name: "Cancel" }).click()
  await press(retryRoster)
  await page.getByRole("button", { name: "Remove Campaign" }).click()
  await ask.getByRole("button", { name: "Remove" }).click()
  await expect(page.getByRole("heading", { level: 1, name: "Assignments" })).toBeVisible()
  await expect(page.getByRole("region", { name: "Assignments" }).getByText("Shared folders")).toHaveCount(0)
  expect((await learner.request.get("/api/learn/courses/share-basics")).status()).toBe(404)

  // A replacement can reverse the order. Long unbroken text still fits on a phone.
  const title = "C".repeat(200)
  const replacement = await page.request.post("/api/assignments", { data: {
    kind: "campaign", title, goal: "G".repeat(200), courses: ["share-rights", "share-basics"], classIds: [night],
  } })
  expect(replacement.status()).toBe(201)
  const id = (await replacement.json()).id
  await page.goto(`/teach/assignments/${id}`)
  await expect(page.getByRole("heading", { name: title })).toBeVisible()
  // Both Courses passed already: the new Campaign is completed as it is made, and its page offers its last Course to review.
  await learner.reload() // the page of the one that was removed
  await expect(learner.getByText("There is no such Campaign, or your Class no longer has it.")).toBeVisible()
  await learner.goto("/")
  await expect(learner.getByText(/^Completed \d{1,2} [A-Z][a-z]{2}$/)).toBeVisible()

  await learner.goto(`/campaigns/${id}`)
  await expect(learner.getByRole("link", { name: "Review Course 2: Share basics" })).toBeVisible()

  // Retiring a Course of a Campaign asks first, naming the Campaign, the step and that nobody could finish it.
  await page.goto("/teach/courses/share-basics")
  await page.getByRole("button", { name: "Retire" }).click()
  const retireWin = page.getByRole("dialog", { name: /^Retire Share basics/ })
  await expect(retireWin.getByLabel("Campaigns it changes")).toContainText(`Course 2 of ${title}: 0 people not finished.`)
  await expect(retireWin).toContainText("Retiring it leaves Course 2 of this Campaign with no published release.")
  await expect(retireWin).toContainText("Completed receipts stay")
  await checkAll(page, "a retirement that changes a Campaign")
  await shots(page, "courses-retire-campaign")
  for (const width of [390, 2560, 3840]) {
    await page.setViewportSize({ width, height: 420 })
    await expect(retireWin).toBeInViewport({ ratio: 0.99 })
  }
  await page.setViewportSize(wide)
  await retireWin.getByRole("button", { name: "Cancel" }).click()
  await page.goto(`/teach/assignments/${id}`)
  for (const p of [page, learner]) {
    const size = p.viewportSize()!
    await p.setViewportSize({ width: 320, height: 800 })
    expect.soft(await p.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
    if (p === page) {
      // The evidence link must leave enough room to read a short slug on one line.
      const slug = page.getByText("share-rights", { exact: true })
      expect(await slug.evaluate((el) => el.clientHeight / parseFloat(getComputedStyle(el).lineHeight))).toBeLessThan(1.5)
    }
    await p.setViewportSize(size)
  }
  // The window can stay open even though retirement blocks the first Course.
  const first = (await (await learner.request.get("/api/learn/courses/share-rights")).json()).id
  expect((await page.request.post(`/api/courses/${first}/retire`)).status()).toBe(204)
  await page.reload()
  await expect(page.getByText(/Course 1, Share rights, is retired/)).toBeVisible()
  await expect(page.getByText(/its first Course can be launched/)).toHaveCount(0)
  await learner.reload()
  await expect(learner.getByText(/^Completed \d{1,2} [A-Z][a-z]{2} on Course 1 v1/)).toBeVisible()
  await expect(learner.getByText(/Opens once you pass/)).toHaveCount(0)
  await expect(page.getByText(/It opens again once a new release of it is published/)).toBeVisible()
  await learner.context().close()
  // Deleting the Class leaves a fixed Campaign that cannot receive another member.
  await page.goto("/teach/classes")
  await expect(page.getByRole("region", { name: "Classes" })).toContainText(title)
  await page.getByRole("region", { name: "Classes" }).getByRole("link", { name: /^Night shift/ }).click()
  await page.getByRole("button", { name: "Delete Class" }).click()
  const removeClass = page.getByRole("dialog", { name: "Delete the Class Night shift?" })
  await expect(removeClass).toContainText("open the Campaign and choose Use again")
  await shots(page, "delete-campaign-class")
  await removeClass.getByRole("button", { name: "Delete" }).click()
  await expect(removeClass).toBeHidden()
  await page.goto(`/teach/assignments/${id}`)
  await expect(page.getByText(/The Class was deleted/)).toBeVisible()
  await shots(page, "campaign-class-deleted")
  expect((await page.request.post(`/api/assignments/${id}/delete`)).status()).toBe(204)
})

test("a Campaign is corrected while it runs, and used again for another Class", async () => {
  test.setTimeout(120_000)
  for (const [folder, title] of [["disk-basics", "Disk basics"], ["disk-rights", "Disk rights"], ["disk-audit", "Disk audit"]]) await quizCourse(folder, title)
  const make = async (name: string) => (await (await page.request.post("/api/classes", { data: { name } })).json()).id as number
  const [early, late] = [await make("Early shift"), await make("Late shift")]
  const made = await page.request.post("/api/assignments", { data: { kind: "campaign", title: "Disk cheks", goal: "Know your disks.", courses: ["disk-basics", "disk-rights"], classIds: [early] } })
  await page.goto(`/teach/assignments/${(await made.json()).id}`)

  // A title put right, a due date and a Course after the last. The Class and the Courses it has cannot move.
  await page.getByRole("button", { name: "Change" }).click()
  const win = page.getByRole("dialog", { name: "Change Disk cheks" })
  await expect(win.getByLabel("Class")).toHaveCount(0)
  await expect(win).toContainText("Class Early shift")
  await win.getByLabel("Title").fill("Disk checks")
  await win.getByLabel("Due").fill("2030-05-01")
  await win.getByLabel("Course to add").selectOption("disk-audit")
  await win.getByRole("button", { name: "Add" }).click()
  await expect(win.getByRole("button", { name: /^(Move|Take) Disk (basics|rights)/ })).toHaveCount(0)
  await expect(win.getByRole("button", { name: /^Take Disk audit/ })).toBeVisible()
  await checkAll(page, "a Campaign's change")
  await shots(page, "campaign-change")
  await win.getByRole("button", { name: "Save" }).click()
  await expect(win).toBeHidden()
  await expect(page.getByRole("heading", { level: 1, name: "Disk checks" })).toBeVisible()
  const order = page.getByRole("list", { name: "Courses in order" }).getByRole("listitem")
  await expect(order).toHaveCount(3)
  await expect(order.nth(2)).toContainText("Disk audit")

  // Another Class gets the same Courses, without one that was retired since, as a Campaign of its own.
  const live = ((await (await page.request.get("/api/courses")).json()) as { id: number; slug: string; status: string }[]).find((c) => c.slug === "disk-rights" && c.status === "approved")!
  expect((await page.request.post(`/api/courses/${live.id}/retire`)).status()).toBe(204)
  await page.reload()
  await page.getByRole("button", { name: "Use again" }).click()
  const again = page.getByRole("dialog", { name: "Use Disk checks again" })
  await expect(again).toContainText("Left out, as no release of it is live now: Disk rights.")
  await expect(again.getByLabel("Goal")).toHaveValue("Know your disks.")
  await expect(again.getByLabel("Due")).toHaveValue("")
  await again.getByRole("button", { name: /^Move Disk audit.*up/ }).click()
  await expect(again).toContainText("Left out")
  await again.getByLabel("Class").selectOption({ label: "Late shift (0 people)" })
  await checkAll(page, "a Campaign used again")
  await shots(page, "campaign-again")
  await again.getByRole("button", { name: "Assign Campaign" }).click()
  await expect(again).toBeHidden()
  await expect(page.getByText("Nobody is in Late shift yet.")).toBeVisible()
  await expect(order).toHaveCount(2)
  await expect(order.first()).toContainText("Disk audit")

  // Once someone has completed it, its window says why no Course can be added.
  await page.route("**/api/assignments/*", async (r) => {
    const res = await r.fetch()
    await r.fulfill({ response: res, json: { ...(await res.json()), completed: true } })
  })
  await page.reload()
  await page.getByRole("button", { name: "Change" }).click()
  await expect(page.getByRole("dialog")).toContainText("Someone has completed this Campaign, so no Course can be added.")
  await expect(page.getByLabel("Course to add")).toHaveCount(0)
  await page.getByRole("dialog").getByRole("button", { name: "Cancel" }).click()
  await page.unroute("**/api/assignments/*")
  for (const id of [early, late]) await page.request.post(`/api/classes/${id}/delete`)
})

test("a person with learning records is kept: Delete says why, and Disable offboards them", async () => {
  const people = await openPerson(page, "learner@example.com")
  await people.getByRole("button", { name: "Disable learner@example.com" }).click()
  // A failed read of what Delete would remove says so, offers no Delete, and recovers on a retry.
  let fail = true
  await page.route("**/api/people/*/impact", (route) => fail ? route.fulfill({ status: 503, contentType: "application/json", body: '{"error":"unavailable"}' }) : route.fallback())
  await people.getByRole("button", { name: "Delete learner@example.com" }).click()
  const ask = page.getByRole("dialog").last()
  await expect(ask.getByRole("alert")).toContainText("learner@example.com's records could not be loaded")
  await expect(ask.getByRole("button", { name: "Delete" })).toBeDisabled()
  await checkAll(page, "a person whose impact could not be read")
  fail = false
  await ask.getByRole("button", { name: /^Retry/ }).click()
  await expect(ask.getByRole("alert")).toHaveCount(0)
  await page.unroute("**/api/people/*/impact")
  // Kept: the window says how things stand for someone already disabled, and offers only Close.
  await expect(ask).toHaveAccessibleName("learner@example.com keeps their learning records")
  await expect(ask.getByRole("status")).toContainText("learning records")
  await expect(ask.getByRole("status")).toContainText("already disabled")
  await expect(ask.getByRole("button", { name: "Delete" })).toHaveCount(0)
  await checkAll(page, "a person with learning records, kept")
  await shots(page, "people-records-kept")
  await ask.getByRole("button", { name: "Close" }).click()
  await people.getByRole("button", { name: "Enable learner@example.com" }).click()
  await expect(people.getByRole("button", { name: "Disable learner@example.com" })).toBeVisible()
})
