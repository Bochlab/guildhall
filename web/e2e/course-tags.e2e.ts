import { cpSync, mkdirSync, readFileSync, writeFileSync } from "node:fs"
import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, approvedSeed, onAdminPage, person, post } from "./staff"

onAdminPage(async () => {
  await approvedSeed()
  for (const [slug, title, tags] of [
    ["directory-reading", "Directory reading", "tags: [active-directory, \"path:1/2:Administration\"]\n"],
    ["general-reading", "General reading", 'tags: ["path:2/2:Administration"]\n'],
  ]) {
    const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`
    mkdirSync(dir, { recursive: true })
    writeFileSync(`${dir}/course.yml`, `title: ${title}
description: Read the reference.
${tags}units:
  - key: reference
    title: Reference
    kind: page
    page: reference.md
`)
    writeFileSync(`${dir}/reference.md`, "The reference is here.\n")
    const id = await approvedCourse(slug)
    await post(`/api/courses/${id}/visibility`, { public: true })
  }
  const courses = `${process.env.GUILDHALL_CONTENT_DIR}/courses`
  const practical = `${courses}/directory-practical`
  cpSync(`${courses}/linux-first-steps`, practical, { recursive: true })
  const yaml = `${practical}/course.yml`
  writeFileSync(yaml, readFileSync(yaml, "utf8").replace("title: Linux first steps", "title: Directory practical\ntags: [active-directory]"))
  const id = await approvedCourse("directory-practical")
  await post(`/api/courses/${id}/visibility`, { public: true })
})

test("Course tags appear on Learn cards without a Range Unit", async () => {
  const learner = await person("reader@example.com", {})
  try {
    await learner.goto("/courses")
    const card = learner.getByRole("list", { name: "Courses" }).getByRole("link")
    const directory = card.filter({ hasText: "Directory reading" })
    const practical = card.filter({ hasText: "Directory practical" })
    const general = card.filter({ hasText: "General reading" })
    const linux = card.filter({ hasText: "Linux first steps" })
    for (const width of [390, 1440, 2560]) {
      await learner.setViewportSize({ width, height: 900 })
      await expect(directory.getByText("Active Directory", { exact: true })).toBeVisible()
      await expect(directory).toHaveAccessibleName(/Active Directory/)
      await expect(directory.getByText("1 page", { exact: true })).toBeVisible()
      await expect(directory.getByText(/^[0-9]+ Range Units?$/)).toHaveCount(0)
      await expect(practical.getByText("Active Directory", { exact: true })).toBeVisible()
      await expect(practical.getByText("1 Range Unit", { exact: true })).toBeVisible()
      await expect(practical.getByText("Kali", { exact: true })).toHaveCount(0)
      await expect(general).toBeVisible()
      await expect(general.locator(".cat")).toHaveCount(0)
      await expect(linux.getByText("Kali", { exact: true })).toBeVisible()
      expect(await learner.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      if (process.env.GUILDHALL_SHOTS) {
        await learner.screenshot({ path: `${process.env.GUILDHALL_SHOTS}/course-tags-${width}.png`, fullPage: true })
      }
    }
  } finally {
    await learner.context().close()
  }
})

test("a self-paced path can be saved without enrollment and disappears if a Course becomes private", async () => {
  const learner = await person("independent@example.com", {})
  try {
    await learner.goto("/campaigns")
    await expect(learner.getByRole("heading", { name: "Assigned to you" })).toHaveCount(0)
    await learner.getByRole("link", { name: "Preview path: Administration" }).click()
    const pathURL = learner.url()
    const steps = learner.getByRole("list", { name: "Administration: Courses in order" })
    await expect(steps.getByRole("listitem").first()).toContainText("Directory reading")
    await expect(learner.getByRole("link", { name: "Open lesson" })).toBeVisible()
    await checkAll(learner, "Self-paced path")
    await learner.getByRole("button", { name: "Save path" }).click()
    await learner.goto("/")
    const savedPath = learner.getByRole("region", { name: "My learning" }).getByRole("link", { name: /Administration/ })
    await expect(savedPath).toContainText("Open Path")
    await expect(savedPath).toContainText("0 of 2 Courses done")
    await savedPath.click()
    await expect(learner).toHaveURL(pathURL)
    const home = await (await learner.request.get("/api/home")).json()
    expect(home.assigned).toEqual([])
    expect(home.continue).toBeUndefined()
    const course = await (await learner.request.get("/api/learn/courses/general-reading")).json()
    await post(`/api/courses/${course.id}/visibility`, { public: false })
    await learner.reload()
    await expect(learner.getByText(/This path has changed/)).toBeVisible()
    await expect(learner.getByRole("main")).not.toContainText("General reading")
    await learner.goto("/")
    await expect(learner.getByRole("region", { name: "Assignment calendar" })).toBeVisible()
    await expect(learner.getByRole("main")).not.toContainText("Administration")
  } finally {
    await learner.context().close()
  }
})
