import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { onAdminPage, page, person, shots } from "./staff"

// The starter content, added on an install that has nothing yet.

onAdminPage(async () => {})

test("the empty Forge offers the starter content, and adds it once as drafts", async () => {
  await page.goto("/forge/ranges")
  await expect(page.getByRole("button", { name: "Add starter content" })).toBeVisible()
  await page.goto("/forge")
  const offer = page.getByRole("button", { name: "Add starter content" })
  await expect(offer).toBeVisible()
  await checkAll(page, "the empty Forge")
  await shots(page, "empty-forge")
  await page.route("**/api/forge/starter", (r) => r.fulfill({ status: 409, json: { error: "A project changed. Try again." } }), { times: 1 })
  await offer.click()
  await expect(page.getByRole("alert")).toContainText("A project changed")
  await expect(offer).toBeEnabled()
  await offer.click()
  await expect(page.getByText("The starter content brought a new revision to 5 projects.")).toBeVisible()
  await expect(page.getByRole("list", { name: "You worked on" }).getByRole("listitem")).toHaveCount(5)
  await expect(offer).toHaveCount(0)
  await checkAll(page, "the Forge with the starter content")
  await shots(page, "imported-starter")

  // The last read saw an empty Forge, but someone else saved a project before the click.
  // The next read hides the offer. The reason for the refusal must stay.
  await page.route("**/api/forge", async (r) => {
    const current = await (await r.fetch()).json()
    await r.fulfill({ json: { ...current, projects: [] } })
  }, { times: 1 })
  await page.route("**/api/forge/starter", (r) => r.fulfill({ status: 409, json: { error: "Nothing was added: the Forge has other files already in kali-desktop" } }), { times: 1 })
  await page.reload()
  await offer.click()
  await expect(offer).toHaveCount(0)
  await expect(page.getByRole("alert")).toContainText("Nothing was added")
  await checkAll(page, "the Forge after a conflicting save")

  await page.reload()
  await expect(page.getByRole("list", { name: "You worked on" }).getByRole("listitem")).toHaveCount(5)
  await expect(offer).toHaveCount(0)
  await page.goto("/forge/projects")
  await expect(page.getByRole("list", { name: "Projects" }).getByRole("listitem")).toHaveCount(3)
  await expect(offer).toHaveCount(0)

  await page.getByRole("link", { name: /File permissions/ }).click()
  await page.getByRole("button", { name: "Preview", exact: true }).click()
  await expect(page.getByRole("heading", { name: "Preview: File permissions" })).toBeVisible()
  await page.getByRole("link", { name: "Play Check a handoff" }).click()
  for (const name of ["No access", "644"]) await page.getByRole("radio", { name }).check()
  await page.getByRole("button", { name: "Submit answers" }).click()
  await expect(page.getByRole("status").getByText("100%")).toBeVisible()
  await page.getByRole("button", { name: "Close and go back" }).click()
  await page.getByRole("button", { name: "End Preview" }).click()

  // Previewing a draft never grants it to the learner.
  const learner = await person("learner@example.com", {})
  for (const [path, title] of [["/", "Nothing assigned"], ["/courses", "No Courses yet"], ["/arena", "No CTFs yet"]]) {
    await page.goto(path)
    await expect(page.getByText(title, { exact: true })).toBeVisible()
    await expect(page.getByRole("link", { name: "Open Projects in the Forge" })).toHaveAttribute("href", "/forge/projects")
    await expect(page.getByText("File permissions")).toHaveCount(0)
    await shots(page, "empty-" + (path.slice(1) || "home"))
    await learner.goto(path)
    await expect(learner.getByText(title, { exact: true })).toBeVisible()
    await expect(learner.getByRole("link", { name: /Open Projects in the Forge|Open Courses in Teach/ })).toHaveCount(0)
  }
  await learner.context().close()
})

test("empty lists direct Authors to the Forge and Instructors to Teach", async () => {
  for (const isAuthor of [true, false]) {
    const staff = await person(isAuthor ? "author@example.com" : "instructor@example.com", { isAuthor, isInstructor: !isAuthor })
    for (const path of ["/courses", "/arena"]) {
      await staff.goto(path)
      await expect(staff.getByText(path === "/arena" ? "No CTFs yet" : "No Courses yet")).toBeVisible()
      await expect(staff.getByRole("link", { name: "Open Projects in the Forge" })).toHaveCount(isAuthor ? 1 : 0)
      await expect(staff.getByRole("link", { name: "Open Courses in Teach" })).toHaveCount(isAuthor ? 0 : 1)
    }
    await staff.context().close()
  }
})
