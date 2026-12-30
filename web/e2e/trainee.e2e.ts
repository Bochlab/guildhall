import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test, vmFilesURL } from "./server"
import { approvedCourse, approvedExam, approvedSeed, destroy, failUntilRetry, menu, nav, onAdminPage, page, person, post, shots } from "./staff"

// A Trainee takes a Course, a CTF and an Exam, and staff follow them.

onAdminPage(approvedSeed)

test("a Trainee takes a Course from Home to passed, after waiting in the Launch Queue", async () => {
  test.setTimeout(300_000)
  // Staff approve a CTF, whose Course page shows a Scoreboard (forge.e2e.ts publishes one in the browser).
  await approvedCourse("first-flag")
  await page.goto("/teach/courses")
  await page.getByRole("link", { name: "First flag", exact: true }).click()
  const drawer = page.getByRole("main")
  await drawer.getByRole("switch", { name: "Scoreboard" }).click() // it turns on once the server has it
  await expect(drawer.getByRole("switch", { name: "Scoreboard" })).toBeChecked()
  await expect(drawer.getByText(/^Each Assignment of this CTF has a Scoreboard/)).toBeVisible()
  await checkAll(page, "a CTF's drawer with its Scoreboard switch")
  await page.keyboard.press("Escape")

  // Invite the Trainee, and assign them the Course and the CTF.
  await page.goto("/admin/people")
  await page.getByRole("button", { name: "Invite people" }).click()
  await page.getByLabel("Emails").fill("learner@example.com")
  await page.getByRole("button", { name: "Check the list" }).click()
  await page.getByRole("button", { name: "Invite 1 person" }).click()
  const invite = await page.getByLabel(/^Invite link for/).inputValue()
  for (const title of ["Linux first steps", "First flag (Private)"]) { // a new Course is Private
    await nav(page, "Teach", /^Assignments/)
    await page.getByRole("link", { name: "New Assignment" }).first().click()
    const win = page.getByRole("dialog", { name: "New Assignment" })
    await win.getByLabel("Assign", { exact: true }).selectOption({ label: title })
    await win.getByRole("checkbox", { name: "learner@example.com" }).check()
    await win.getByRole("button", { name: "Assign" }).click()
    await expect(win).toBeHidden()
  }

  // An Admin's Kali desktop fills the Server Budget, so the Trainee's launch waits.
  const kali = ((await (await page.request.get("/api/designs")).json()) as { id: number; slug: string }[]).find((b) => b.slug === "kali-desktop")!
  const held = await page.request.post("/api/ranges", { data: { blueprintId: kali.id } })
  expect(held.status()).toBe(202)
  await page.goto("/admin/settings")
  await page.getByLabel("Server Budget", { exact: true }).check()
  await page.getByLabel("Server Budget in GB of RAM").fill("10")
  await page.getByRole("button", { name: "Save" }).click()
  await expect(page.getByText("Saved.")).toBeVisible()

  const learner = await (await page.context().browser()!.newContext()).newPage()
  await learner.goto(invite)
  await learner.getByLabel("Password").fill("learner horse battery")
  await learner.getByRole("button", { name: "Set password" }).click()
  await expect(learner).toHaveURL(/:\d+\/$/)
  const assigned = learner.getByRole("region", { name: "Assigned to you" })
  await expect(assigned.getByRole("link", { name: "Open Linux first steps" })).toBeVisible()
  await checkAll(learner, "a Trainee's Home")
  await assigned.getByRole("link", { name: "Open Linux first steps" }).click()
  await expect(learner.getByRole("heading", { level: 1, name: "Linux first steps" })).toBeVisible()
  await learner.getByRole("link", { name: /^Start Course: Find your way around/ }).click()
  await learner.getByRole("button", { name: "Launch Range" }).click()
  const range = learner.getByRole("region", { name: /Kali desktop/ })
  await expect(range.getByText(/Launch Queue/).first()).toBeVisible()
  // Nothing opens before the Range is deployed: the WireGuard config waits too.
  await range.getByText("Other ways in").click()
  await expect(range.getByRole("button", { name: "WireGuard config" })).toBeDisabled()
  await expect(range.getByRole("link", { name: "WireGuard config" })).toHaveCount(0)
  await expect(range.getByText("The browser console, .rdp and WireGuard config open once the Range is deployed.")).toBeVisible()
  await checkAll(learner, "Range Unit waiting in the Launch Queue")
  await learner.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Home" }).click()
  await expect(learner.getByText("#1 in the Launch Queue")).toBeVisible()
  await checkAll(learner, "Home with a launch waiting")
  await learner.goBack()

  // It starts by itself once the Admin's Range is gone.
  expect((await page.request.post(`/api/ranges/${(await held.json()).id}/destroy`)).status()).toBe(202)
  await expect(range.getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })
  await range.getByText("Other ways in").click()
  await expect(range.getByRole("link", { name: "WireGuard config" })).toHaveAttribute("href", /\/wireguard$/)

  // The Trainee reads the flags on the VM and submits; the required state Check fails until they leave the file.
  const checks = learner.getByRole("region", { name: "Checks" })
  const debrief = checks.getByRole("heading", { name: "Debrief" })
  await expect(debrief).toHaveCount(0)
  await checks.getByLabel(/release codename/).fill("kali-rolling")
  await checks.getByLabel(/flag in \/root\/flag\.txt/).fill(await (await fetch(`${vmFilesURL}?path=/root/flag.txt`)).text())
  await learner.keyboard.press("Tab")
  await expect(checks.getByRole("button", { name: "Submit" })).toBeFocused()
  await learner.keyboard.press("Enter")
  await expect(checks.getByRole("status").first()).toHaveText("Last Attempt: 30 of 40 points, not passed.", { timeout: 15_000 })
  await expect(debrief).toBeVisible()
  // Its hints open one at a time, by keyboard too, and the last one takes the focus of the button it takes away.
  await expect(checks.getByText(/echo hello/)).toHaveCount(0)
  const file = checks.getByRole("listitem").filter({ hasText: "holds the word hello" })
  await file.getByRole("button", { name: "Open a hint 2 left, no points lost" }).press("Enter")
  await expect(file.getByText("The word goes into the file and nothing else does.")).toBeVisible()
  await expect(checks.getByText(/echo hello/)).toHaveCount(0)
  await checkAll(learner, "Range Unit with a hint open")
  await shots(learner, "range-unit-hint")
  await file.getByRole("button", { name: "Next hint 1 left, no points lost" }).press("Enter")
  await expect(file.getByText("echo hello > /tmp/guildhall.txt")).toBeVisible()
  await expect(file.getByRole("list", { name: "Hints" })).toBeFocused()
  await expect(checks.getByText("cat /tmp/guildhall.txt")).toBeHidden() // a Trainee never sees a state Check's command
  await expect(checks.getByText(/proctitle/)).toBeHidden() // nor an events Check's pattern
  expect((await fetch(`${vmFilesURL}?path=/tmp/guildhall.txt`, { method: "PUT", body: "hello\n" })).status).toBe(204)
  // Its grade counts at once: the pass and the debrief, with nothing on its way anywhere.
  await checks.getByRole("button", { name: "Submit" }).click()
  await expect(checks.getByText("Last Attempt: 40 of 40 points, passed.")).toBeVisible({ timeout: 15_000 })
  await expect(checks.getByText(/^Range Unit passed\./)).toBeVisible()
  // The next step is beside the result, once, and has the focus.
  await expect(checks.getByRole("link", { name: /^(Next: |View your Course result)/ })).toBeFocused()
  await expect(learner.locator("main .btn.primary")).toHaveCount(1)
  await expect(checks.getByRole("heading", { level: 3 })).toHaveText(["Debrief", "Attempts"])
  await expect(checks.getByText("You worked with two accounts.")).toBeVisible() // the Author's own, now that it is passed
  await expect(checks.getByText("What did you expect?")).toHaveCount(0)
  await expect(checks.getByRole("textbox")).toHaveCount(2)
  await learner.reload()
  await expect(checks.getByText(/needs staff/)).toBeHidden()
  await expect(debrief).toBeVisible()
  await checkAll(learner, "Range Unit passed")
  await shots(learner, "range-unit-passed")

  // The Course is passed.
  await learner.goto("/courses/linux-first-steps")
  await expect(learner.getByRole("heading", { level: 1, name: "Linux first steps" })).toBeVisible()
  await expect(learner.getByText("Passed", { exact: true }).first()).toBeVisible()
  await checkAll(learner, "a passed Course")

  // The Trainee stops auditd and submits again: the events Check that must match still passes on what it found,
  // the Trainee sees nothing of it, and staff see the Attempt marked with what was interrupted.
  await learner.goto("/courses/linux-first-steps/find-your-way")
  expect((await fetch(new URL("/stop-auditd", vmFilesURL), { method: "POST" })).status).toBe(204)
  await checks.getByLabel(/release codename/).fill("kali-rolling")
  await checks.getByLabel(/flag in \/root\/flag\.txt/).fill(await (await fetch(`${vmFilesURL}?path=/root/flag.txt`)).text())
  const graded = async () => {
    const c = (await (await learner.request.get("/api/learn/courses/linux-first-steps")).json()) as { units: { key: string; attempts?: { gradedAt?: string }[] }[] }
    return c.units.find((u) => u.key === "find-your-way")!.attempts!.filter((a) => a.gradedAt).length
  }
  const before = await graded()
  await checks.getByRole("button", { name: "Submit" }).click()
  await expect.poll(graded, { timeout: 15_000 }).toBe(before + 1)
  // The previous pass already shows 40/40 and one XP award. Wait for the retry to appear too.
  const history = checks.getByRole("list", { name: "Attempts", exact: true })
  await expect(history.getByRole("listitem")).toHaveCount(before + 1)
  await expect(checks.getByRole("status").first()).toHaveText("Last Attempt: 40 of 40 points, passed.")
  await expect(history.getByText(/XP/)).toHaveCount(1)
  await expect(learner.getByText(/auditd was stopped|interrupted/)).toBeHidden()
  await page.goto("/teach/courses")
  await page.getByRole("link", { name: "Linux first steps", exact: true }).click()
  const course = page.getByRole("main")
  await course.getByRole("link", { name: /^People/ }).click()
  await course.getByRole("region", { name: "People taking Linux first steps" }).getByRole("link", { name: /^learner/ }).click()
  const attempts = course.getByRole("region", { name: "Attempts at Find your way around" })
  await expect(attempts.getByText("Logging interrupted").first()).toBeVisible()
  await expect(attempts.getByText(/-desktop: auditd was stopped/).first()).toBeVisible()
  await checkAll(page, "an Attempt whose logging was interrupted")
  await page.keyboard.press("Escape")

  // The CTF's Scoreboard ranks the people on its Assignment.
  // Its page is in the Arena, where the address it would have in Learn leads too, and Learn's Courses do not list it.
  await learner.goto("/courses")
  await expect(learner.getByRole("list", { name: "Courses" }).getByRole("link", { name: /Linux first steps/ })).toBeVisible()
  await expect(learner.getByRole("link", { name: /First flag/ })).toHaveCount(0)
  await learner.goto("/courses/first-flag/flag?from=link#checks")
  await expect(learner).toHaveURL(/\/arena\/first-flag\/flag\?from=link#checks$/)
  await nav(learner, "Arena", /^Home/)
  await checkAll(learner, "the Arena")
  await shots(learner, "arena")
  await learner.getByRole("list", { name: "Open now" }).getByRole("link", { name: /First flag/ }).click()
  await expect(learner).toHaveURL(/\/arena\/first-flag$/)
  const board = learner.getByRole("region", { name: /^Scoreboard: / })
  await expect(board.getByText(/learner/).first()).toBeVisible()
  await checkAll(learner, "a CTF's Scoreboard")
  await shots(learner, "arena-scoreboard")

  // A Submit given back shows why, and no result.
  await learner.route("**/api/learn/courses/linux-first-steps", async (route) => {
    const c = await (await route.fetch()).json()
    const last = c.units.find((u: { key: string }) => u.key === "find-your-way").attempts[0]
    Object.assign(last, { points: 0, passed: false, results: [], givenBack: true, note: "The Range was gone before Guildhall could grade this Submit, so it does not count." })
    await route.fulfill({ json: c })
  })
  await learner.goto("/courses/linux-first-steps/find-your-way")
  await expect(history.getByRole("listitem").first()).toContainText("Not counted")
  await expect(history.getByRole("listitem").first()).toContainText("The Range was gone")
  await expect(checks.getByRole("status").first()).toHaveText(/^Your last Submit does not count/)
  await expect(checks.getByText("What did you expect?")).toHaveCount(0) // the unit stays passed, so its debrief does too
  await checkAll(learner, "a Submit given back")
  await shots(learner, "range-unit-not-counted")
  await learner.unroute("**/api/learn/courses/linux-first-steps")
  await learner.reload()
  await destroy(learner, /Kali desktop/)

  // Equipment has gone. The learner keeps the evidence and sees exactly
  // which staff can read the Level and XP in the directory.
  const me = await (await learner.request.get("/api/me")).json()
  expect(me.xp).toBeGreaterThan(0)
  const mine = "/api/learn/history/page"
  const results = await (await learner.request.get(mine + "?only=attempt")).json()
  expect(results.items.length).toBeGreaterThan(1)
  expect(results.items.reduce((sum: number, r: { xp?: number }) => sum + (r.xp ?? 0), 0)).toBe(me.xp)
  const detail = mine + "?record=" + encodeURIComponent(results.items[0].key)
  expect((await learner.request.get(detail)).status()).toBe(200)
  const teacher = await person("guide@example.com", { isInstructor: true })
  const unrelated = await person("visitor@example.com", { isInstructor: true })
  const classmate = await person("neighbour@example.com", {})
  const group = await (await teacher.request.post("/api/classes", { data: { name: "Workshop" } })).json()
  for (const p of [learner, classmate]) {
    const member = await (await p.request.get("/api/me")).json()
    await post(`/api/classes/${group.id}/learners`, { personId: member.id, learns: true })
    expect((await p.request.get("/api/people")).status()).toBe(403)
    expect((await p.request.get("/api/people/page")).status()).toBe(403)
    await p.goto("/profile")
    await expect(p.getByRole("navigation", { name: "Sites" }).getByRole("link", { name: "Teach" })).toHaveCount(0)
  }
  for (const p of [teacher, unrelated, page]) {
    const data = await (await p.request.get("/api/people/page?search=learner%40example.com")).json()
    expect(data.items.find((x: { id: number }) => x.id === me.id)?.xp).toBe(me.xp)
    await p.goto(p === page ? "/admin/people" : "/teach/classes/everyone")
    const row = p.getByRole("region", { name: "People" }).locator("tbody tr").filter({ hasText: me.email })
    await expect(row).toContainText(`${me.xp} XP`)
  }
  for (const p of [teacher, unrelated, page, classmate]) {
    expect((await p.request.get(detail)).status()).toBe(404)
    expect((await (await p.request.get(mine + "?personId=" + me.id)).json()).items).toEqual([])
    if (p !== page) await p.context().close()
  }
  await expect(learner.getByRole("region", { name: "Progress" })).toContainText(`${me.xp} XP`)
  await expect(learner.getByText(/all Instructors and Admins/)).toBeVisible()
  const picker = learner.getByRole("button", { name: "Choose avatar" })
  await expect(picker).toHaveAttribute("aria-expanded", "false")
  await shots(learner, "profile-progress")
  await picker.press("Enter")
  await expect(learner.getByRole("group", { name: "Your avatar" })).toBeVisible()
  await learner.getByRole("button", { name: "Hide avatars" }).press("Enter")
  await learner.getByRole("button", { name: "Change password" }).press("Enter")
  await expect(learner.getByLabel("Current password")).toBeVisible()
  await learner.getByRole("button", { name: "Cancel" }).press("Enter")
  await learner.getByRole("main").getByRole("link", { name: "Portfolio" }).press("Enter")
  await learner.getByRole("navigation", { name: "Portfolio" }).getByRole("link", { name: "Results" }).click()
  await learner.getByLabel("Activity type").selectOption("attempt")
  await learner.getByRole("region", { name: "Results", exact: true }).getByRole("listitem").first().getByRole("button").click()
  await expect(learner.getByText(/Counted pass #.*Latest #/)).toBeVisible()
  await shots(learner, "results-attempts")
  await learner.context().close()
  await page.goto("/admin/settings")
  await page.getByLabel("Server Budget", { exact: true }).uncheck()
  await page.getByRole("button", { name: "Save" }).click()
  await expect(page.getByText("Saved.")).toBeVisible()
})

test("a Trainee takes an Exam: each Submit is only received, an Instructor ends it, and signs it off from Reviews", async () => {
  test.setTimeout(240_000)
  await approvedExam()
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  const learnerID = people.find((p) => p.email === "learner@example.com")!.id
  const today = new Date().toLocaleDateString("sv-SE")
  const { id: classID } = (await (await post("/api/classes", { name: "Night shift" })).json()) as { id: number }
  await post(`/api/classes/${classID}/learners`, { personId: learnerID, learns: true })
  const asg = await page.request.post("/api/assignments", { data: { kind: "course", slug: "final-exam", personIds: [learnerID], classIds: [classID], opensOn: today, closesOn: today } })
  expect(asg.status()).toBe(201)

  const learner = await (await page.context().browser()!.newContext()).newPage()
  await learner.goto("/login")
  await learner.getByLabel("Email").fill("learner@example.com")
  await learner.getByLabel("Password").fill("learner horse battery")
  await learner.getByRole("button", { name: "Sign in" }).click()
  await expect(learner).toHaveURL(/:\d+\/$/)
  // An Instructor has the Class open all the while: it shows what happens without being read again.
  const grid = await page.context().newPage()
  await grid.goto(`/teach/classes/${classID}`)
  await grid.getByRole("button", { name: "Compare all" }).click()
  const standing = grid.getByRole("row").filter({ hasText: "learner" }).getByRole("link", { name: /evidence in Final exam/ })
  await expect(standing).toContainText("Not started")
  await learner.goto("/courses/final-exam")
  await expect(learner.getByRole("heading", { level: 1, name: "Final exam" })).toBeVisible()
  await expect(learner.getByText(/^0 of 2 Submits used · closes \d{4}-\d\d-\d\d 00:00 \S+$/)).toBeVisible()
  await checkAll(learner, "an open Exam")
  await learner.getByRole("link", { name: /^Start: First flag/ }).click()
  await learner.getByRole("button", { name: "Launch Range" }).click()
  await expect(learner.getByRole("region", { name: /Kali desktop/ }).getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })

  // A real sitting outranks live invitations. Opening Home must not start
  // another sitting or order equipment, even with several ready alternatives.
  const dashboard = await learner.context().newPage()
  const starts = new Date().toISOString()
  const runs = [1,2,3,4,5].map(id => ({ name: "Workshop", id, startsAt: starts, state: "live", seats: [{ state: id > 3 ? "failed" : "deployed", rangeId: 100 + id }] }))
  await dashboard.route("**/api/learn/simulations", r => r.fulfill({ json: runs }))
  const writes: string[] = []
  dashboard.on("request", r => { if (r.method() !== "GET") writes.push(r.method()) })
  await dashboard.goto("/")
  const primary = dashboard.getByRole("region", { name: "Your progress and what to do next" })
  await expect(dashboard.getByText(/5 live · 3 ready/)).toBeVisible()
  await expect(primary).toContainText("Active Exam")
  await expect(primary).toContainText("First flag")
  await expect(primary).toContainText("Ends")
  await expect(dashboard.getByRole("link", { name: "Join Simulation" })).toHaveCount(0)
  expect(writes).toEqual([])
  await shots(dashboard, "home-active-exam")
  await dashboard.close()

  // A Submit asks first, as it counts, and shows only that it was received: no result, no hint.
  const checks = learner.getByRole("region", { name: "Checks" })
  await expect(checks.getByRole("button", { name: "Submit" })).not.toHaveClass(/primary/)
  await checks.getByLabel("The flag").fill("zq")
  await expect(checks.getByRole("button", { name: "Submit" })).toHaveClass(/primary/)
  await learner.reload() // which forgets none of that
  await expect(checks.getByRole("button", { name: "Submit" })).toHaveClass(/primary/)
  // An Exam's answers are for the tabs that are open, and are not left behind in the browser.
  const beside = await learner.context().newPage(), flag = beside.getByRole("region", { name: "Checks" }).getByLabel("The flag")
  await beside.goto(learner.url())
  await expect(flag).toHaveValue("")
  await checks.getByLabel("The flag").fill("zq-wrong-flag")
  await expect(flag).toHaveValue("zq-wrong-flag")
  expect(await learner.evaluate(() => JSON.stringify(localStorage))).not.toContain("zq")
  await beside.close()
  await checks.getByRole("button", { name: "Submit" }).click()
  const ask = learner.getByRole("dialog", { name: "Use a Submit?" })
  await checkAll(learner, "Exam Submit confirmation")
  await ask.getByRole("button", { name: "Use a Submit" }).click()
  await expect(checks.getByText("Submit received. 0 Submits left for this Range Unit.")).toBeVisible()
  await expect(standing).toContainText("In progress", { timeout: 10_000 })
  await expect(checks.getByRole("list", { name: "Attempts" }).getByText("Received")).toBeVisible()
  await expect(checks.getByRole("button", { name: "Submit" })).toBeDisabled()
  await expect(checks.getByText(/^Hint/)).toBeHidden()
  await expect(checks.getByRole("heading", { name: "Debrief" })).toHaveCount(0)
  await checkAll(learner, "an Exam's Range Unit after its Submit")
  await shots(learner, "exam-range-unit-received")
  await expect(checks.getByRole("link", { name: "Next: Second flag" })).toBeFocused()

  // Two Ranges of one Range design: the list and the question before one goes name the Range Unit and the number.
  await checks.getByRole("link", { name: "Next: Second flag" }).click()
  await learner.getByRole("button", { name: "Launch Range" }).click()
  await expect(learner.getByRole("region", { name: /Kali desktop/ }).getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })
  await learner.goto("/ranges")
  const held = learner.getByRole("list", { name: "Your Ranges" })
  await expect(held.getByRole("button", { name: /First flag · Final exam · Range \d+/ })).toBeVisible()
  const second = held.getByRole("button", { name: /Second flag · Final exam · Range \d+/ })
  const number = (await second.innerText()).match(/Range \d+/)![0]
  await second.click()
  await learner.getByRole("region", { name: /Kali desktop/ }).getByRole("button", { name: "Destroy" }).click()
  const which = learner.getByRole("dialog", { name: "Destroy this Range?" })
  await expect(which).toContainText(`${number}, Kali desktop for Second flag in Final exam`)
  await which.getByRole("button", { name: "Destroy" }).click()
  await expect(held).toBeHidden({ timeout: 15_000 }) // one is left, which is no list
  await expect(learner.getByRole("region", { name: /Kali desktop/ })).toContainText("First flag of Final exam")
  // First flag has no Submit left, so the Course points on to Second flag, and First flag is still a link.
  await learner.goto("/courses/final-exam")
  await expect(learner.getByRole("link", { name: /^Continue: Second flag/ })).toBeVisible()
  await expect(learner.locator("ol[aria-label='Outline'] > li[aria-current='step']")).toContainText("Second flag")
  await expect(learner.getByRole("link", { name: "First flag", exact: true })).toBeVisible()

  // An Exam's days are required in the Assignment form, its due day is not.
  await nav(page, "Teach", /^Assignments/)
  await page.getByRole("link", { name: "New Assignment" }).first().click()
  const form = page.getByRole("dialog", { name: "New Assignment" })
  await form.getByLabel("Assign").selectOption({ label: "Final exam (Private)" })
  await expect(form.getByLabel(/^Opens/)).toHaveAttribute("required", "")
  await expect(form.getByLabel(/^Closes/)).toHaveAttribute("required", "")
  await expect(form.getByLabel(/^Due/)).not.toHaveAttribute("required", "")
  await expect(form.getByText("(optional)")).toHaveCount(1)
  await form.getByRole("button", { name: "Cancel" }).click()

  // The learner was staff for a moment in the middle of it, which whoever signs it off is told.
  const id = ((await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]).find((x) => x.email === "learner@example.com")!.id
  for (const isInstructor of [true, false]) expect((await page.request.post(`/api/people/${id}`, { data: { isInstructor } })).status()).toBe(200)

  // An Instructor ends it early; it is then waiting for review.
  await page.getByRole("region", { name: "Assignments" }).getByRole("link", { name: "Final exam", exact: true }).click()
  await page.getByRole("button", { name: "End Exam for learner" }).click()
  const end = page.getByRole("dialog", { name: "End the Exam for learner?" })
  await checkAll(page, "End Exam confirmation")
  await end.getByRole("button", { name: "End Exam" }).click()
  await expect(end).toBeHidden()
  await expect(page.getByRole("region", { name: "People on Final exam" }).getByText("Waiting for review").filter({ visible: true })).toBeVisible()
  await expect(menu(page, /^Reviews/)).toHaveAccessibleName(/1 waiting/)
  await expect(standing).toContainText(/1 of 2 Submits.*Waiting for review/, { timeout: 10_000 })
  await grid.close()
  await post(`/api/classes/${classID}/delete`)
  await learner.goto("/courses/final-exam")
  await expect(learner.getByText(/^Your Exam is waiting for review\. An Instructor signs it off/)).toBeVisible()
  await expect(learner.getByText(/Submits? left$/)).toHaveCount(0)
  await checkAll(learner, "an Exam waiting for review")

  // Another tab, on Home, says so too.
  const home = await learner.context().newPage()
  await home.goto("/")
  const sat = home.locator("section[aria-labelledby='assigned-title']").getByRole("listitem").filter({ hasText: "Final exam" })
  await expect(sat).toContainText("Waiting for review")

  // Teach's home names it, and the Instructor signs it off from Reviews.
  await page.goto("/teach")
  const todo = page.getByRole("region", { name: "Exams to sign off" })
  await expect(todo.getByRole("link", { name: /^Final exam/ })).toBeVisible()

  // A queue that fails to load says so and offers Retry; it is not "nothing waits".
  const down = { status: 503, json: { error: "The server is busy." } }
  let press = await failUntilRetry(page, "**/api/teach", down)
  await page.goto("/teach")
  await expect(page.getByRole("alert")).toContainText("What waits for you could not be loaded. The server is busy.")
  await expect(page.getByText(/^(No Exam|Nothing) waits for you$/)).toBeHidden()
  await checkAll(page, "Teach home with a queue down")
  await press(page.getByRole("button", { name: /^Retry/ }))
  await expect(todo.getByRole("link", { name: /^Final exam/ })).toBeVisible()

  // Evidence that fails to load says so, offers Retry, and no decision can be made until it loads.
  press = await failUntilRetry(page, "**/api/reviews/*/*", down)
  await nav(page, "Teach", /^Reviews/)
  const queue = page.getByRole("list", { name: "Exams waiting for review" })
  await expect(queue.getByRole("button", { name: /learner.*Final exam/ })).toBeVisible()
  const attempts = page.getByRole("region", { name: "Attempts", exact: true })
  await expect(attempts.getByRole("alert")).toContainText("The server is busy.")
  await expect(page.getByText("Loading the Attempts...")).toBeHidden()
  await expect(page.getByRole("group", { name: "Result" }).getByRole("button", { name: "Failed" })).toBeDisabled()
  await press(attempts.getByRole("button", { name: "Retry" }))
  await expect(page.getByRole("region", { name: "Attempts at First flag" }).getByText("Not passed")).toBeVisible()

  // Passed is refused while a Range Unit has no Submit, and says which.
  await expect(page.getByRole("group", { name: "Result" }).getByRole("button", { name: "Passed" })).toBeDisabled()
  await expect(page.getByText("Passed needs an Attempt at every Range Unit: Second flag has none.")).toBeVisible()
  await expect(queue.getByText("Could read the answers")).toBeVisible()
  await expect(page.getByRole("region", { name: "Sign off", exact: true }).getByText("learner was an Instructor during this Exam and could read its answers. Judge the pass with that in mind.")).toBeVisible()
  await checkAll(page, "Reviews")

  // On a phone a long queue scrolls on its own, and picking someone moves to their review.
  await page.setViewportSize({ width: 390, height: 844 })
  const real = (await (await page.request.get("/api/reviews")).json()) as { personId: number }[]
  const many = [{ ...real[0], personId: 9001 }, real[0], ...Array.from({ length: 21 }, (_, i) => ({ ...real[0], personId: 9002 + i }))]
  await page.route("**/api/reviews", (r) => r.fulfill({ json: many }))
  await page.reload()
  await queue.getByRole("button", { name: /learner.*Final exam/ }).nth(1).click()
  const heading = page.getByRole("heading", { level: 2, name: "Final exam" })
  await expect(heading).toBeFocused()
  await expect(heading).toBeInViewport()
  await page.getByRole("button", { name: "Back to the queue" }).click()
  await expect(queue.getByRole("button", { name: /learner.*Final exam/ }).nth(1)).toBeFocused()
  await page.unroute("**/api/reviews")
  await page.setViewportSize({ width: 1280, height: 720 })
  await page.reload()
  await expect(page.getByRole("region", { name: "Attempts at First flag" }).getByText("Not passed")).toBeVisible()
  await page.getByRole("group", { name: "Result" }).getByRole("button", { name: "Failed" }).click()
  await page.getByLabel(/^Note for learner/).fill("The flag was wrong. Read the logs again.")
  await page.getByRole("button", { name: "Sign off as failed" }).click()
  const sign = page.getByRole("dialog", { name: "Sign off learner's Exam as failed?" })
  await checkAll(page, "Sign-off confirmation")
  await sign.getByRole("button", { name: "Sign off as failed" }).click()
  await expect(sign).toBeHidden()
  await expect(page.getByRole("status").filter({ hasText: "Signed off learner's Exam as failed." })).toBeVisible()
  await expect(page.getByText("Nothing to review")).toBeVisible()
  // The Trainee's open tab, waiting for review, shows the result without a reload.
  await expect(learner.getByText(/^An Instructor signed off your Exam: failed./)).toBeVisible({ timeout: 15_000 })
  await expect(learner.getByLabel("Note from your Instructor")).toHaveText("The flag was wrong. Read the logs again.")
  await checkAll(learner, "an Exam signed off")
  await home.bringToFront()
  await expect(sat).toContainText("Failed", { timeout: 15_000 })
  await expect(sat).not.toContainText("Waiting for review")
  await home.close()

  // Staff follow the Exam's Submit to its sitting's Review on the Timeline; the answer and the Check output show in
  // the Attempt's Check detail only, never in the Timeline or the report.
  await nav(page, "Teach", /^Courses/)
  await page.getByRole("link", { name: "Final exam", exact: true }).click()
  const examDrawer = page.getByRole("main")
  await examDrawer.getByRole("link", { name: /^People/ }).click()
  const examReport = examDrawer.getByRole("region", { name: /^Report of version / })
  await expect(examReport).toBeVisible()
  await examDrawer.getByRole("region", { name: "People taking Final exam" }).getByRole("link", { name: /^learner/ }).click()
  await expect(examDrawer.getByRole("region", { name: "Attempts at First flag" })).toContainText("zq-wrong-flag")
  const examTimeline = examDrawer.getByRole("region", { name: "Timeline" })
  await examTimeline.locator("summary").click()
  const sittingLink = examTimeline.getByRole("listitem").filter({ has: page.getByText("Attempt", { exact: true }) }).getByRole("link", { name: /^Sitting \d+$/ }).first()
  const sitting = (await sittingLink.textContent())!.replace("Sitting ", "")
  await sittingLink.click()
  const review = examTimeline.locator(`#tl-review\\/${sitting}`)
  await expect(review).toBeFocused()
  await expect(review).toContainText("failed")
  for (const secret of ["zq-wrong-flag", "The flag was wrong", "Expected:", "Found:"]) {
    await expect(examTimeline).not.toContainText(secret)
  }
  await page.keyboard.press("Escape")

  await learner.goto("/courses/final-exam/first")
  await expect(checks.getByText("Your Exam is signed off: it takes no more launches or Submits.")).toBeVisible()
  await expect(checks.getByRole("link", { name: "Open your Exam" })).toBeVisible()
  await expect(learner.getByText(/Submits? left|may Submit again/)).toHaveCount(0)
  // While a Submit waits the server asks first, and the page passes the question on: Cancel keeps the Range.
  const asked: unknown[] = []
  await learner.route("**/api/ranges/*/destroy", async (route) => {
    asked.push(route.request().postDataJSON())
    await route.fulfill({ status: 409, json: { error: "Your Exam Submit still waits", code: "submit_waits" } })
  })
  const kaliRange = learner.getByRole("region", { name: /Kali desktop/ })
  await kaliRange.getByRole("button", { name: "Destroy" }).click()
  await learner.getByRole("dialog", { name: "Destroy this Range?" }).getByRole("button", { name: "Destroy" }).click()
  const useUp = learner.getByRole("dialog", { name: "Use up your Exam Submit?" })
  await expect(useUp).toContainText("that Submit counts as used")
  await expect(useUp.getByRole("button", { name: "Cancel" })).toBeFocused()
  await checkAll(learner, "destroy while an Exam Submit waits")
  await shots(learner, "destroy-exam-submit-window")
  await useUp.getByRole("button", { name: "Destroy and use the Submit" }).click()
  await expect(useUp.getByRole("alert")).toHaveText("Your Exam Submit still waits")
  expect(asked).toEqual([{}, { useSubmit: true }])
  await useUp.getByRole("button", { name: "Cancel" }).click()
  await learner.unroute("**/api/ranges/*/destroy")
  await destroy(learner, /Kali desktop/)
  await learner.context().close()
})

test("retire a Course, which then cannot be started", async () => {
  await nav(page, "Teach", /^Courses/)
  await page.getByRole("link", { name: "Linux first steps", exact: true }).click()
  const drawer = page.getByRole("main")
  await drawer.getByRole("button", { name: "Retire" }).click()
  const ask = page.getByRole("dialog", { name: "Retire Linux first steps v1?" })
  await checkAll(page, "Course retire confirmation")
  await ask.getByRole("button", { name: "Retire" }).click()
  await expect(ask).toBeHidden()
  await expect(drawer.getByText("Retired", { exact: true })).toBeVisible()
  await shots(page, "course-retired")
  await page.goto("/courses/linux-first-steps")
  await expect(page.getByText(/This Course is retired/)).toBeVisible()
  await expect(page.getByRole("button", { name: /^Launch/ })).toHaveCount(0)

  // It comes back as it was approved, without a new review.
  await page.goto("/teach/courses/linux-first-steps")
  await drawer.getByRole("button", { name: "Bring back" }).click()
  const back = page.getByRole("dialog", { name: /^Bring back Linux first steps/ })
  await checkAll(page, "the window to bring a Course back")
  await back.getByRole("button", { name: "Bring back" }).click()
  await expect(back).toBeHidden()
  await expect(drawer.getByText("Approved", { exact: true }).first()).toBeVisible()
  await page.goto("/courses/linux-first-steps")
  await expect(page.getByText(/This Course is retired/)).toHaveCount(0)
})
