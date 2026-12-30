import { cpSync, mkdirSync, readFileSync, writeFileSync } from "node:fs"
import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, approvedSeed, onAdminPage, person, post, shots } from "./staff"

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
    await expect(learner.getByRole("link", { name: "Saved to Portfolio in this browser." })).toHaveAttribute("href", "/learning/saved")
    await shots(learner, "saved-path-preview")
    await learner.goto("/")
    const savedPath = learner.getByRole("region", { name: "Saved and completed" }).getByRole("link", { name: /Administration/ })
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

test("discovery keeps the selected goal, role, steps and focus between list and map", async () => {
  const p = await person("jasper@example.com", {})
  for (const [slug, title, tag] of [["signals", "Read signals", "1/2"], ["reports", "Write reports", "2/2"]]) {
    const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`
    mkdirSync(dir, { recursive: true })
    writeFileSync(`${dir}/course.yml`, `title: ${title}
description: Explain the handover.
tags: ["path:${tag}:Handover", "role:Operator", "entry:Basic networking", "logging"]
units:
  - key: reference
    title: Reference
    kind: page
    page: reference.md
`)
    writeFileSync(`${dir}/reference.md`, "Follow the handover guide.")
    const id = await approvedCourse(slug)
    await post(`/api/courses/${id}/visibility`, { public: true })
  }
  await p.goto("/campaigns")
  const search = p.getByRole("searchbox", { name: "Topic or goal" })
  await expect(search).toBeVisible()
  await search.fill("logging")
  await p.getByLabel("Role", { exact: true }).selectOption("Operator")
  const path = p.getByRole("link", { name: "Preview path: Handover" })
  await expect(p.getByText(/Basic networking/)).toBeVisible()
  await expect(p.getByText(/No Range required/)).toBeVisible()
  await shots(p, "path-search")
  await path.press("Enter")
  const list = p.getByRole("list", { name: /Handover: Courses/ })
  await expect(list.getByRole("listitem")).toHaveCount(2)
  await expect(p.getByText(/Basic networking/)).toBeVisible()
  await shots(p, "path-list")
  await p.getByRole("button", { name: "Path", exact: true }).click()
  const map = p.getByRole("group", { name: /Handover: Courses/ })
  const stops = map.getByRole("link", { name: /^\d of 2/ })
  await expect(stops).toHaveCount(2)
  await expect(stops.first()).toHaveAttribute("href", "/courses/signals")
  await expect(stops.last()).toHaveAttribute("href", "/courses/reports")
  await expect(p.getByText(/Basic networking/)).toBeVisible()
  await checkAll(p, "self-paced map")
  await shots(p, "path-map", () => p.evaluate(() => window.scrollTo(0, 0)))
  await p.goBack()
  await expect(path).toBeFocused()
  await expect(search).toHaveValue("logging")
  await expect(p.getByLabel("Role", { exact: true })).toHaveValue("Operator")
  await p.context().close()
})

test("renamed Campaigns keep both windows and replace the matching discovery card", async () => {
  const p = await person("pearl@example.com", {})
  const courses = ["Discover", "Compare"].map((title, i) => ({ slug: title.toLowerCase(), title, version: 1, id: i+1, status: "not_started", pathTags: [`path:${i+1}/2:Original`] }))
  const assigned = [1, 2].map(id => ({
    kind: "campaign", id, title: "Renamed", goal: "Compare observations", opensOn: "", closesOn: `2099-02-0${id}`, dueOn: "", open: true,
    steps: courses.map((c, i) => ({ ...c, position: i+1, locked: i > 0 })),
  }))
  await p.route("**/api/home", r => r.fulfill({ json: { courses, assigned, today: "2099-01-01" } }))
  await p.goto("/campaigns")
  const links = p.getByRole("link", { name: "Open Campaign: Renamed" })
  await expect(links).toHaveCount(2)
  await expect(links.first()).toHaveAttribute("href", "/campaigns/1")
  await expect(links.last()).toHaveAttribute("href", "/campaigns/2")
  await expect(p.getByText(/until 1 Feb 2099/)).toBeVisible()
  await expect(p.getByText(/until 2 Feb 2099/)).toBeVisible()
  await expect(p.getByRole("heading", { name: "Explore paths" })).toHaveCount(0)
  await shots(p, "paths-assigned")
  await p.context().close()
})
