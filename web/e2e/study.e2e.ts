import { expect, type Page } from "@playwright/test"
import { test } from "./server"
import { approvedCourse, approvedSeed, onAdminPage, page, person, post } from "./staff"

onAdminPage(async () => {
  await approvedSeed()
  const id = await approvedCourse("file-permissions")
  await post(`/api/courses/${id}/visibility`, { public: true })
})

async function inspect(p: Page, name: string) {
  for (const width of [390, 1440, 2560]) {
    await p.setViewportSize({ width, height: 920 })
    await p.evaluate(() => document.fonts.ready)
    expect(await p.evaluate(() => document.documentElement.scrollWidth), name).toBeLessThanOrEqual(width)
    if (process.env.GUILDHALL_SHOTS) await p.screenshot({ path: `${process.env.GUILDHALL_SHOTS}/${name}-${width}.jpg` })
  }
}

test("Course cards, a reviewed Path, explicit Start and instructor coaching", async () => {
  for (const [url, name] of [["/forge", "forgehome"], ["/forge/library/ready", "ready"], ["/teach/courses/linux-first-steps", "teachcourse"], ["/teach/courses/linux-first-steps/people", "teachpeople"]]) {
    await page.goto(url)
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible()
    if (name.startsWith("teach")) await expect(page.getByRole("link", { name: /Instructor guide/ }).first()).toBeVisible()
    await inspect(page, name)
  }
  await page.goto("/forge/projects")
  await expect(page.getByRole("heading", { level: 1, name: "Courses" })).toBeVisible()
  const card = page.getByRole("link", { name: /Linux first steps/ }).first()
  await expect(card).toBeVisible()
  await inspect(page, "courses")
  await card.click()
  await expect(page.getByRole("heading", { name: "Outline" })).toBeVisible()
  await inspect(page, "overview")
  await page.goto("/forge/paths")
  await page.getByRole("button", { name: "New Path" }).click()
  await page.getByLabel("Path name").fill("Linux skills")
  await page.getByRole("button", { name: /Add File permissions/i }).click()
  await page.getByRole("button", { name: /Add Linux first steps/ }).click()
  await page.getByRole("button", { name: "Move up Linux first steps" }).press("Enter")
  await expect(page.locator("#step-0")).toHaveText("Linux first steps")
  await inspect(page, "paths")
  await page.getByRole("button", { name: "Save draft" }).click()
  await page.getByRole("button", { name: "Review and publish" }).click()
  await page.getByRole("button", { name: "Publish Path" }).click()
  await page.getByRole("link", { name: "Assign published Path" }).click()
  await expect(page.getByRole("dialog")).toContainText("Linux first steps")
  await inspect(page, "assign")
  const learner = await person("reader@example.com", {})
  try {
    await learner.goto("/courses/linux-first-steps")
    await expect(learner.getByRole("link", { name: /Start Course/ })).toBeVisible()
    await inspect(learner, "start")
    await learner.getByRole("link", { name: /Start Course/ }).click()
    await expect(learner).toHaveURL(/linux-first-steps\//)
    await learner.goto("/")
    await expect(learner.getByText(/Continue learning/).first()).toBeVisible()
    await expect(learner.getByRole("link", { name: "Linux first steps", exact: true })).toBeVisible()
    await inspect(learner, "learn")
    await page.goto("/teach")
    await expect(page.getByRole("link", { name: "In progress" }).last()).toBeVisible()
    await inspect(page, "teach")
    await page.goto("/teach/active")
    const row = page.getByRole("link", { name: /reader@example.com/ })
    await expect(row).toContainText("Self-started")
    await expect(row).toContainText("Next · Find your way around")
    await inspect(page, "active")
    await row.click()
    await expect(page.getByRole("link", { name: /Instructor guide ·/ })).toBeVisible()
    await inspect(page, "progress")
    await page.getByRole("link", { name: /Instructor guide ·/ }).click()
    await page.locator("details").filter({ hasText: "release codename" }).first().locator("summary").first().click()
    await page.getByText("Show solution", { exact: true }).first().click()
    await expect(page.getByText(/In a Kali terminal run/)).toBeVisible()
    await inspect(page, "guide")
  } finally { await learner.context().close() }
})
