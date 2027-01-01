import { mkdirSync, writeFileSync } from "node:fs"
import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, approvedExam, invitedLearner, onAdminPage, page, post, publish, shots } from "./staff"

onAdminPage(async () => {
  await publish(page.request, "blueprints/kali-desktop", "E")
  const learner = await invitedLearner()
  const settings = await (await page.request.get("/api/settings")).json()
  await post("/api/settings", { ...settings, rangeLimitOn: true, rangeLimit: 1 })
  const courses = `${process.env.GUILDHALL_CONTENT_DIR}/courses`
  mkdirSync(`${courses}/reading`, { recursive: true })
  writeFileSync(`${courses}/reading/intro.md`, "Read this lesson.")
  writeFileSync(`${courses}/reading/course.yml`, `title: Reading
units:
  - {kind: page, key: intro, title: First lesson, page: intro.md}
`)
  await approvedCourse("reading")
  await post("/api/assignments", { kind: "course", slug: "reading", personIds: [learner] })
  const dir = `${courses}/range-practice`
  mkdirSync(dir, { recursive: true })
  writeFileSync(`${dir}/intro.md`, "Read this lesson while your Range deploys.\n\n".repeat(24))
  writeFileSync(`${dir}/practice.md`, "Do your graded work here.")
  writeFileSync(`${dir}/course.yml`, `title: Range practice
units:
  - {kind: page, key: intro, title: First lesson, page: intro.md}
  - kind: range
    key: first
    title: First practical
    blueprint: kali-desktop
    instructions: practice.md
    checks:
      - {key: answer, kind: flag, description: First answer, points: 10, answer: guildhall}
  - kind: range
    key: second
    title: Second practical
    blueprint: kali-desktop
    instructions: practice.md
    checks:
      - {key: answer, kind: flag, description: Second answer, points: 10, answer: guildhall}
`)
  await approvedCourse("range-practice")
  await post("/api/assignments", { kind: "course", slug: "range-practice", personIds: [learner] })
  const optional = `${courses}/optional-range`
  mkdirSync(optional, { recursive: true })
  writeFileSync(`${optional}/intro.md`, "Read this lesson.")
  writeFileSync(`${optional}/practice.md`, "Try the Checks.")
  writeFileSync(`${optional}/course.yml`, `title: Optional Range
units:
  - {kind: page, key: intro, title: First lesson, page: intro.md}
  - kind: range
    key: practice
    title: Practice Checks
    move_on: NotApplicable
    blueprint: kali-desktop
    instructions: practice.md
    checks:
      - {key: answer, kind: flag, description: Answer, points: 10, answer: guildhall}
`)
  const optionalID = await approvedCourse("optional-range")
  await post(`/api/courses/${optionalID}/visibility`, { public: true })
  await approvedExam()
  const future = new Date()
  future.setDate(future.getDate() + 1)
  const tomorrow = future.toLocaleDateString("sv-SE")
  await post("/api/assignments", { kind: "course", slug: "final-exam", personIds: [learner], opensOn: tomorrow, closesOn: tomorrow })
})

test("finish the first lesson without launching its optional practice Range", async ({ page: learner }) => {
  const login = await learner.request.post("/api/login", { data: { email: "learner@example.com", password: "learner horse battery" } })
  expect(login.ok()).toBe(true)
  await learner.goto("/courses")
  const card = learner.getByRole("list", { name: "Courses" }).getByRole("link").filter({ hasText: "Optional Range" })
  await expect(card.getByText("1 optional Range Unit", { exact: true })).toBeVisible()
  await expect(card.getByText("0 XP", { exact: true })).toHaveCount(0)
  await shots(learner, "course-range-cards")
  await card.click()
  await expect(learner.getByText("Optional practice", { exact: true })).toBeVisible()
  await checkAll(learner, "optional practice in the Course outline")
  const read = async () => (await learner.request.get("/api/learn/courses/optional-range")).json()
  const before = await read()
  const saved = learner.getByRole("region", { name: "Saved and completed" })
  await learner.getByRole("button", { name: "Save for later" }).click({ timeout: 5000 })
  await learner.goto("/")
  await saved.getByRole("button", { name: "Remove Optional Range from saved Courses" }).click()
  await expect(saved.getByRole("link", { name: "Optional Range" })).toHaveCount(0)
  await learner.goto("/courses/optional-range")
  await learner.getByRole("button", { name: "Save for later" }).click()
  await learner.goto("/")
  await learner.reload()
  await saved.getByRole("link", { name: "Optional Range" }).click()
  expect((await read()).progress).toEqual(before.progress)
  expect((await read()).units.some((u: { started?: boolean }) => u.started)).toBe(false)
  const start = learner.getByRole("link", { name: "Start Course: First lesson" })
  await expect(start).toHaveAttribute("href", (await learner.getByRole("link", { name: "First lesson", exact: true }).getAttribute("href"))!)
  await start.click()
  await expect(learner.getByRole("button", { name: "Mark as read", exact: true })).toBeVisible()
  await learner.goto("/")
  const next = learner.getByRole("region", { name: "Your progress and what to do next" })
  const remove = next.getByRole("button", { name: "Remove Optional Range from saved Courses" })
  await expect(remove).toBeVisible()
  await expect(saved.getByText("Optional Range", { exact: true })).toHaveCount(0)
  await remove.click()
  await expect(remove).toHaveCount(0)
  await expect(next.getByRole("link", { name: "Optional Range" })).toBeVisible()
  await next.getByRole("link", { name: "Continue: First lesson" }).click()
  const range = learner.getByRole("button", { name: "Range", exact: true })
  const dialog = learner.getByRole("dialog", { name: "Course Ranges" })
  for (const width of [390, 1440]) {
    await learner.setViewportSize({ width, height: 844 })
    await range.click()
    await expect(dialog.getByText("Optional practice", { exact: true })).toBeVisible()
    await expect(dialog.getByRole("button", { name: "Launch Range" })).toBeEnabled()
    await learner.keyboard.press("Escape")
    await expect(dialog).toHaveCount(0)
  }
  await learner.getByRole("button", { name: "Mark as read", exact: true }).click()
  await expect(learner).toHaveURL(/\/optional-range\/intro\?v=\d+$/)
  const result = learner.getByRole("button", { name: "View your Course result" })
  await expect(result).toBeVisible()
  await result.click()
  await expect(learner.getByText("Passed", { exact: true })).toBeVisible()
  await learner.getByRole("link", { name: "Practice Checks", exact: true }).click()
  await expect(learner.getByText("Optional practice · no Course credit or XP", { exact: true })).toBeVisible()
  await expect(learner.getByRole("button", { name: "Launch Range" })).toBeEnabled()
  await checkAll(learner, "optional practice Range Unit")
  await learner.goto("/")
  const completed = saved.locator("details")
  await expect(completed.locator("summary")).toHaveText("Completed (1)")
  const review = completed.getByRole("link", { name: /Optional Range/ })
  await expect(review).toBeHidden()
  await completed.locator("summary").click()
  await expect(review).toBeVisible()
  await review.click()
  await expect(learner).toHaveURL(/\/courses\/optional-range$/)
})

test("the Course Ranges opened while an activity still opens stay open", async ({ page: learner }) => {
  const login = await learner.request.post("/api/login", { data: { email: "learner@example.com", password: "learner horse battery" } })
  expect(login.ok()).toBe(true)
  let go = () => {}
  const held = new Promise<void>((resolve) => { go = resolve })
  await learner.route("**/api/learn/courses/range-practice/aus/*/launch", async (route) => { await held; await route.continue() })
  await learner.goto("/courses/range-practice")
  await learner.getByRole("link", { name: "First lesson", exact: true }).click()
  await expect(learner.getByRole("heading", { name: "Opening the activity" })).toBeVisible()
  await learner.getByRole("button", { name: "Range", exact: true }).click()
  const dialog = learner.getByRole("dialog", { name: "Course Ranges" })
  await expect(dialog).toBeVisible()
  go()
  await expect(learner.getByRole("heading", { name: "First lesson", level: 1 })).toBeVisible()
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole("button", { name: "Minimize Course Ranges" })).toBeFocused()
  await learner.keyboard.press("Escape")
  await expect(dialog).toHaveCount(0)
})

test("launch the chosen Range from the first lesson and grade on its Unit", async ({ page: learner }) => {
  const login = await learner.request.post("/api/login", { data: { email: "learner@example.com", password: "learner horse battery" } })
  expect(login.ok()).toBe(true)
  await learner.goto("/courses/reading")
  await expect(learner.getByRole("heading", { level: 1, name: "Reading" })).toBeVisible()
  const range = learner.getByRole("button", { name: /^Range(?: |$)/ })
  await expect(range).toHaveCount(0)

  await learner.goto("/courses/range-practice")
  await expect(range).toBeVisible()
  const viewport = learner.viewportSize()!
  for (const width of [320, 390]) {
    await learner.setViewportSize({ width, height: 844 })
    // The button stands over the last of the menu, and covers neither it nor the way to Profile at the top.
    const last = learner.getByRole("navigation", { name: "Main" }).getByRole("link").filter({ visible: true }).last()
    const lastBox = (await last.boundingBox())!
    const dock = (await range.boundingBox())!
    expect(dock.y + dock.height).toBeLessThanOrEqual(lastBox.y)
    expect(dock.x + dock.width).toBeLessThanOrEqual(width)
    expect(dock.x + dock.width).toBeGreaterThan(width - 32)
    await last.click({ trial: true })
    await learner.getByRole("link", { name: "Your Profile" }).click({ trial: true })
    await range.click({ trial: true })
  }
  await learner.setViewportSize(viewport)
  await shots(learner, "course-range-outline")
  const dialog = learner.getByRole("dialog", { name: "Course Ranges" })
  await range.focus()
  await learner.keyboard.press("Enter")
  await expect(dialog).toBeVisible()
  await expect(dialog.getByLabel("Range Unit")).toHaveValue("first")
  await learner.keyboard.press("Escape")
  await expect(range).toBeFocused()

  await learner.getByRole("link", { name: "First lesson", exact: true }).click()
  await expect(learner.getByRole("heading", { name: "First lesson", level: 1 })).toBeVisible()
  await expect(range).toBeVisible()
  await checkAll(learner, "lesson with the Range shortcut")
  await shots(learner, "course-range-lesson")
  // The sticky outline runs out of room at the end of a long lesson on a short laptop.
  await learner.setViewportSize({ width: 1366, height: 620 })
  await expect(learner.getByRole("navigation", { name: "Outline" })).toBeVisible()
  await learner.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
  const position = await learner.evaluate(() => window.scrollY)
  expect(position).toBeGreaterThan(0)
  await range.press("Enter")
  const minimize = dialog.getByRole("button", { name: "Minimize Course Ranges" })
  await expect(minimize).toBeFocused()
  await expect(minimize).toBeInViewport({ ratio: 1 })
  await expect(dialog.getByRole("button", { name: "Launch Range" })).toBeInViewport({ ratio: 1 })
  await dialog.getByRole("link", { name: "Open Range Unit" }).press("Tab")
  await expect(learner.getByRole("navigation", { name: "Outline" }).getByRole("link").first()).toBeFocused()
  await expect(dialog).toBeHidden()
  expect(await learner.evaluate(() => window.scrollY)).toBe(position)
  // At high zoom the panel itself scrolls. Reopening must reveal the focused control.
  await learner.setViewportSize({ width: 683, height: 310 })
  await range.press("Enter")
  await expect(minimize).toBeFocused()
  const scrolled = await dialog.evaluate(el => {
    el.scrollTop = el.scrollHeight
    return el.scrollTop
  })
  expect(scrolled).toBeGreaterThan(0)
  await learner.keyboard.press("Escape")
  await range.press("Enter")
  await expect(minimize).toBeFocused()
  await expect(minimize).toBeInViewport({ ratio: 1 })
  expect(await dialog.evaluate(el => el.scrollTop)).toBe(0)
  await learner.keyboard.press("Escape")
  await learner.evaluate(() => window.scrollTo(0, 0))
  await learner.setViewportSize(viewport)
  await range.click()
  const unit = dialog.getByLabel("Range Unit")
  await unit.selectOption("second")
  for (const [width, height] of [[390, 844], [1180, 740], [1440, 900], [2560, 1440]]) {
    await learner.setViewportSize({ width, height })
    await expect(dialog.getByRole("button", { name: "Launch Range" })).toBeInViewport({ ratio: 1 })
    const button = (await range.boundingBox())!
    const panel = (await dialog.boundingBox())!
    const gap = button.y - (panel.y + panel.height)
    expect(gap).toBeGreaterThanOrEqual(0)
    expect(gap).toBeLessThan(button.height)
    expect(panel.x + panel.width).toBeCloseTo(button.x + button.width, 0)
  }
  await learner.setViewportSize(viewport)
  await expect(dialog.getByRole("link", { name: "Open Range Unit" })).toHaveAttribute("href", "/courses/range-practice/second")
  await expect(dialog.getByRole("button", { name: "Submit", exact: true })).toHaveCount(0)
  await shots(learner, "course-range-launch")
  // Start each sweep before Minimize. Leaving the panel folds it until reopened.
  await range.focus()
  await checkAll(learner, "Course Ranges window", async () => {
    if (!await dialog.isVisible()) await range.click()
    await expect(unit).toHaveValue("second")
    await range.focus()
  })
  await learner.route("**/units/second/launch", (route) =>
    route.fulfill({ status: 409, json: { error: "A slot is unavailable." } }), { times: 1 })
  await dialog.getByRole("button", { name: "Launch Range" }).click()
  await expect(dialog.getByText(/A slot is unavailable/)).toBeVisible()
  await expect(unit).toHaveValue("second")
  await expect(range).toHaveAccessibleName("Range Launch refused")
  const launch = learner.waitForResponse((r) => r.request().method() === "POST" && r.url().endsWith("/units/second/launch"))
  await dialog.getByRole("button", { name: "Launch Range" }).click()
  expect((await launch).status()).toBe(202)
  await expect(learner).toHaveURL(/\/range-practice\/intro\?v=\d+$/)
  await expect(dialog).toBeVisible()
  await expect(range).toHaveAttribute("aria-expanded", "true")
  await expect(range).toHaveAccessibleName("Range Deployed", { timeout: 30_000 })
  await expect(dialog.getByText("Deployed", { exact: true })).toBeVisible()
  await learner.getByRole("heading", { name: "First lesson", level: 1 }).click()
  await expect(dialog).toBeHidden()
  await expect(range).toHaveAttribute("aria-expanded", "false")
  await expect(range).toHaveAccessibleName("Range Deployed")
  await range.click()
  await expect(unit).toHaveValue("second")
  await expect(dialog.getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })
  await expect(dialog.getByRole("button", { name: "Open in browser" })).toBeEnabled({ timeout: 30_000 })
  await dialog.getByText("Other ways in").click()
  await expect(dialog.getByRole("link", { name: "WireGuard config" })).toBeVisible()
  await shots(learner, "course-range-access")
  await unit.selectOption("first")
  await expect(dialog.getByRole("button", { name: "Launch Range" })).toBeDisabled()
  await unit.selectOption("second")
  await dialog.getByRole("link", { name: "Open Range Unit" }).click()
  await expect(learner.getByRole("heading", { name: "Second practical", level: 1 })).toBeVisible()
  await expect(range).toHaveCount(0)
  await expect(dialog).toHaveCount(0)
  await expect(learner.getByRole("button", { name: "Open in browser" })).toHaveCount(1)
  await expect(learner.getByRole("button", { name: "Submit", exact: true })).toBeVisible()
  await learner.getByLabel("Second answer").fill("guildhall")
  await learner.getByRole("button", { name: "Submit", exact: true }).click()
  await expect(learner.getByText(/Passed on/).first()).toBeVisible()

  await learner.goto("/courses/final-exam")
  await expect(learner.getByRole("heading", { level: 1, name: "Final exam" })).toBeVisible()
  await expect(range).toHaveCount(0)
})
