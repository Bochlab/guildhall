import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { finishBuild, onAdminPage, page, person, shots, stands } from "./staff"

// The Courses and Range designs that come with Guildhall: offered on an install that has nothing yet, and published with
// one button.

onAdminPage(async () => {})

test("before anything is published, the empty pages say so to a learner and lead an Author on", async () => {
  const learner = await person("learner@example.com", {})
  for (const [path, title] of [["/", "Nothing assigned"], ["/courses", "No Courses yet"], ["/arena", "No CTFs yet"]]) {
    await page.goto(path)
    await expect(page.getByText(title, { exact: true })).toBeVisible()
    await expect(page.getByRole("link", { name: "Open Courses in the Forge" })).toHaveAttribute("href", "/forge/projects")
    await shots(page, "empty-" + (path.slice(1) || "home"))
    await learner.goto(path)
    await expect(learner.getByText(title, { exact: true })).toBeVisible()
    await expect(learner.getByRole("link", { name: /Open Courses in the Forge|Open Courses in Teach/ })).toHaveCount(0)
  }
  await learner.context().close()
})

test("empty lists direct Authors to the Forge and Instructors to Teach", async () => {
  for (const isAuthor of [true, false]) {
    const staff = await person(isAuthor ? "author@example.com" : "instructor@example.com", { isAuthor, isInstructor: !isAuthor })
    for (const path of ["/courses", "/arena"]) {
      await staff.goto(path)
      await expect(staff.getByText(path === "/arena" ? "No CTFs yet" : "No Courses yet")).toBeVisible()
      await expect(staff.getByRole("link", { name: "Open Courses in the Forge" })).toHaveCount(isAuthor ? 1 : 0)
      await expect(staff.getByRole("link", { name: "Open Courses in Teach" })).toHaveCount(isAuthor ? 0 : 1)
    }
    await staff.context().close()
  }
})

test("an Admin publishes the ready-made Courses with one button, and learners find them", async () => {
  await page.goto("/forge/projects")
  await expect(page.getByRole("main").getByRole("link", { name: "ready-made ones" })).toHaveAttribute("href", "/forge/library/ready")
  await page.goto("/forge")
  const offer = page.getByRole("region", { name: "Start with File permissions" })
  await expect(offer).toBeVisible()
  await checkAll(page, "the empty Forge")
  await shots(page, "empty-forge")
  // Hidden, it stays in the Library.
  await offer.getByRole("button", { name: "Hide" }).click()
  await expect(offer).toHaveCount(0)
  await page.reload()
  await expect(page.getByText("Nothing waits for you", { exact: true })).toBeVisible()
  await expect(offer).toHaveCount(0)
  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /^Courses/ }).click()
  await page.getByRole("link", { name: "Ready-made", exact: true }).click()

  // An Author reads what there is, and who publishes it.
  const author = await person("writer@example.com", { isAuthor: true })
  await author.goto("/forge/library/ready")
  await expect(author.getByText("An Admin publishes these.")).toBeVisible()
  await expect(author.getByRole("button", { name: /^Publish/ })).toHaveCount(0)
  await author.context().close()

  const ready = page.getByRole("list", { name: "Ready to publish" }).getByRole("listitem")
  await expect(ready).toHaveText([/^File permissions/])
  const waiting = page.getByRole("region", { name: "Waits for a template" })
  await expect(waiting).toContainText("kali-x64-desktop-template: not built yet.")
  await checkAll(page, "the ready-made content")
  await shots(page, "ready-made")
  // Something changed since the page was read: nothing is published, and the page says why.
  const press = page.getByRole("button", { name: "Publish File permissions" })
  await page.route("**/api/forge/ready", (r) => r.request().method() === "POST" ? r.fulfill({ status: 409, json: { error: "what this would publish changed since you looked: read it again, then publish" } }) : r.fallback())
  await press.click()
  await expect(page.getByRole("alert")).toContainText("changed since you looked")
  await page.unrouteAll({ behavior: "wait" })
  await press.click()
  const live = page.getByRole("list", { name: "Published" }).getByRole("listitem")
  await expect(live).toHaveCount(1)
  // The others go on once Ludus built what they need.
  await waiting.getByRole("button", { name: "Build now" }).click()
  await expect(waiting).toContainText("kali-x64-desktop-template: Ludus is building it now.")
  await checkAll(page, "ready-made content that waits for a template")
  await shots(page, "ready-made-building")
  const { templates } = (await (await page.request.get("/api/forge/ready")).json()) as { templates: { name: string }[] }
  for (const t of templates) await finishBuild(t.name)
  await page.reload()
  await expect(ready).toHaveCount(14)
  await expect(page.getByText("This also puts onto your Ludus server:")).toContainText("guildhall_xrdp")
  await checkAll(page, "the ready-made content for Ludus")
  await shots(page, "ready-made-ludus")
  await page.getByRole("button", { name: "Publish these 14" }).click()
  await expect(live).toHaveCount(15, { timeout: 30_000 })
  await expect(page.getByRole("button", { name: /^Publish/ })).toHaveCount(0)
  await checkAll(page, "the ready-made content published")
  await shots(page, "ready-made-published")

  await page.goto("/forge/projects")
  await expect(page.getByRole("list", { name: "Published" }).getByRole("listitem")).toHaveCount(8)
  await page.getByRole("link", { name: /^File permissions/ }).click()
  await page.getByRole("button", { name: "Edit Course", exact: true }).click()
  await expect(stands()).toContainText("Learners take release 1.")
  await expect(stands().getByRole("button")).toHaveCount(0)
  await page.getByRole("button", { name: "Preview", exact: true }).click()
  await expect(page.getByRole("heading", { name: "Preview: File permissions" })).toBeVisible()
  await page.getByRole("link", { name: "Check a handoff" }).click()
  for (const name of ["No access", "644"]) await page.getByRole("radio", { name }).check()
  await page.getByRole("button", { name: "Submit answers" }).click()
  await expect(page.getByRole("status").getByText("100%")).toBeVisible()
  await page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link").last().click()
  await page.getByRole("button", { name: "End Preview" }).click()

  const learner = await person("newcomer@example.com", {})
  await learner.goto("/courses")
  await expect(learner.getByRole("link", { name: /File permissions/ })).toBeVisible()
  await checkAll(learner, "the ready-made Courses")
  await shots(learner, "ready-made-courses")
  await learner.goto("/courses/linux-basics")
  await shots(learner, "ready-made-course")
  await learner.goto("/ranges")
  await shots(learner, "ready-made-ranges")
  await learner.goto("/courses")
  await learner.goto("/arena")
  await expect(learner.getByRole("link", { name: /Sort the inbox/ })).toBeVisible()
  await learner.context().close()
})

test("Course setup keeps the exit in view even after publishing", async () => {
  await page.goto("/setup/courses")
  await expect(page.getByRole("list", { name: "Published" })).toBeVisible()
  const exit = page.getByRole("link", { name: /Go to Guildhall/ })
  for (const [width, height] of [[3840, 2160], [1440, 900], [390, 844]]) {
    await page.setViewportSize({ width, height })
    await expect(exit).toBeInViewport({ ratio: 1 })
  }
  await shots(page, "setup-finished")
  await exit.click()
  await expect(page).toHaveURL(/:\d+\/$/)
})
