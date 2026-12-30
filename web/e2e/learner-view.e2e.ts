import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { onAdminPage, page, post, publish } from "./staff"

let project: number, design: number, course: number
onAdminPage(async () => {
  design = (await publish(page.request, "blueprints/kali-desktop", "E")).projectId
  const live = await publish(page.request, "courses/linux-first-steps")
  project = live.projectId
  course = live.courseId
  await post(`/api/courses/${course}/visibility`, { public: true })
})

test("authors see a saved Course without starting it and can try a separate Preview", async () => {
  await page.goto(`/forge/projects/${project}`)
  const view = page.getByRole("button", { name: "Overview", exact: true })
  await view.click({ timeout: 8000 })
  await expect(view).toHaveAttribute("aria-pressed", "true")
  await expect(page.getByText(/Release 1 is public/)).toBeVisible()
  const card = page.getByRole("region", { name: "Course card" })
  await expect(card).toContainText("Linux first steps")
  await expect(card).toContainText("1 Range Unit")
  await expect(card).toContainText("10 XP")
  await expect(card.locator("img")).toHaveJSProperty("complete", true)
  await expect.poll(() => card.locator("img").evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0)
  await page.getByRole("button", { name: "Close Course preview" }).click()
  const starts: string[] = []
  page.on("request", r => { if (r.method() === "POST" && /\/preview$|\/launch$/.test(r.url())) starts.push(r.url()) })
  for (const width of [390, 1180, 1440, 2560]) {
    await page.setViewportSize({ width, height: 920 })
    const capture = async (name: string) => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      if (process.env.GUILDHALL_SHOTS) await page.screenshot({ path: `${process.env.GUILDHALL_SHOTS}/${name}-${width}.jpg`, fullPage: true })
    }
    await capture("card")
    await page.getByRole("button", { name: "Open Course preview" }).click()
    const preview = page.getByRole("region", { name: "Course preview" })
    await expect(preview).toContainText("Read system facts from the command line")
    await expect(preview).toContainText("Before you start")
    await expect(preview).toContainText("Find your way around")
    await expect(preview.getByRole("link")).toHaveCount(0)
    await capture("preview")
    if (width === 1180) await checkAll(page, "Forge Course preview")
    await page.getByRole("button", { name: "Close Course preview" }).click()
  }
  expect(starts).toEqual([])
  await page.getByRole("button", { name: "Try Course" }).click()
  await expect(page.getByRole("heading", { name: "Preview: Linux first steps" })).toBeVisible()
  expect(starts).toHaveLength(1)
  await page.getByRole("button", { name: "End Preview" }).click()
  await expect(page).toHaveURL(new RegExp(`/forge/projects/${project}`))
  await post(`/api/courses/${course}/visibility`, { public: false })
  await page.goto(`/forge/projects/${project}?tab=learner`)
  await expect(page.getByText(/Release 1 is private/)).toBeVisible()
  await page.goto(`/forge/projects/${design}?tab=learner`)
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Kali")
  await expect(view).toHaveCount(0)
  await expect(card).toHaveCount(0)
})
