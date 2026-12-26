import { cpSync, readFileSync } from "node:fs"
import { fileURLToPath } from "node:url"
import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, finishBuild, nav, onAdminPage, page, post, publish, shots } from "./staff"

onAdminPage(async () => {})

const root = fileURLToPath(new URL("../../", import.meta.url))
const file = (name: string) => root + "courses/" + name + ".json"
const copy = (path: string) => cpSync(root + path, process.env.GUILDHALL_CONTENT_DIR + "/" + path, { recursive: true })

test("review the two GOAD Campaign plans before choosing a Class and attaching the matching rubric", async () => {
  test.setTimeout(180_000)
  const classId = (await (await post("/api/classes", { name: "Directory seminar" })).json()).id
  await nav(page, "Teach", /^Assignments/)
  const win = page.getByRole("dialog", { name: "New Campaign" })
  const toggle = win.getByText("Load a Campaign plan", { exact: true })
  const input = win.getByLabel("Campaign JSON file")
  const load = win.getByRole("button", { name: "Use plan" })
  const chosen = win.getByRole("list", { name: "Chosen Courses, in order" }).getByRole("listitem")
  const open = async () => {
    await page.getByRole("link", { name: "New Campaign" }).click()
    await expect(toggle).toBeVisible()
    await toggle.press("Enter")
  }
  await open()
  await win.getByLabel("Title").fill("Unfinished work")
  await input.setInputFiles(file("campaign"))
  await expect(win.getByRole("alert")).toContainText("quay-directory")
  await expect(load).toBeDisabled()
  await expect(win.getByLabel("Title")).toHaveValue("Unfinished work")
  await expect(chosen).toHaveCount(0)
  await checkAll(page, "Campaign plan with missing releases")
  await shots(page, "plan-missing")
  await win.getByRole("button", { name: "Cancel" }).click()

  // Use the real approved materials in the disposable server. No student enrollment or guest launch.
  await finishBuild("win2022-server-x64-template")
  await finishBuild("win2019-server-x64-template")
  await finishBuild("win10-22h2-x64-enterprise-template")
  copy("ansible/roles/quay_manifest")
  for (const design of ["quay-mini", "goad-light", "minilab"]) {
    copy("blueprints/" + design)
    await publish(page.request, "blueprints/" + design, "C")
  }
  for (const [name, rubric] of [["campaign", "goad-rubric"], ["electives", "goad-electives"]]) {
    const plan = JSON.parse(readFileSync(file(name), "utf8")) as { title: string; goal: string; courses: string[] }
    for (const slug of plan.courses) {
      copy("courses/" + slug)
      await approvedCourse(slug)
    }
    await page.goto("/teach/assignments")
    await open()
    const invalid = async (change: object, message: string) => {
      await input.setInputFiles({ name: "wrong.json", mimeType: "application/json", buffer: Buffer.from(JSON.stringify({ ...plan, ...change })) })
      await expect(win.getByRole("alert")).toContainText(message)
      await expect(load).toBeDisabled()
      await expect(chosen).toHaveCount(0)
      await expect(win.getByLabel("Class")).toHaveValue("")
    }
    await input.setInputFiles({ name: "broken.json", mimeType: "application/json", buffer: Buffer.from("{") })
    await expect(win.getByRole("alert")).toContainText("valid JSON")
    await invalid({ title: " " }, "title")
    await invalid({ goal: " " }, "goal")
    await invalid({ courses: [plan.courses[0]] }, "two Course slugs")
    await invalid({ classIds: [classId] }, "Class")
    await invalid({ courses: [plan.courses[0], plan.courses[0]] }, "once")
    await invalid({ opensOn: "2026-01-01" }, "fields")
    await input.setInputFiles(file(name))
    await expect(load).toBeEnabled()
    await expect(win.getByLabel("Title")).toHaveValue("")
    await checkAll(page, "Preview " + name)
    await shots(page, name + "-preview", () => toggle.evaluate(el => el.scrollIntoView({ block: "center" })))
    await load.press("Enter")
    await expect(win.getByLabel("Title")).toBeFocused()
    await expect(win.getByLabel("Title")).toHaveValue(plan.title)
    await expect(win.getByLabel("Goal")).toHaveValue(plan.goal)
    await expect(chosen).toHaveCount(plan.courses.length)
    for (const [i, slug] of plan.courses.entries()) await expect(chosen.nth(i)).toContainText(slug)
    await expect(win.getByLabel("Class")).toHaveValue("")
    await checkAll(page, "Loaded " + name)
    await shots(page, name + "-order")
    await win.getByLabel("Class").selectOption(String(classId))
    const sent = page.waitForResponse(r => r.url().endsWith("/api/assignments") && r.request().method() === "POST")
    await win.getByRole("button", { name: "Assign Campaign" }).click()
    const response = await sent
    expect(response.ok()).toBe(true)
    expect(response.request().postDataJSON()).toMatchObject({ courses: plan.courses, classIds: [classId] })
    await expect(win).toBeHidden()
    await page.getByRole("link", { name: plan.title, exact: true }).click()
    await page.getByLabel("Rubric JSON file").setInputFiles(file(rubric))
    await page.getByRole("button", { name: "Review rubric" }).click()
    await page.getByRole("button", { name: "Attach rubric" }).click()
    await expect(page.getByText("Campaign rubric", { exact: true })).toBeVisible()
    await expect(page.getByLabel("Rubric JSON file")).toHaveCount(0)
    await expect(page.getByRole("dialog")).toHaveCount(0)
  }
})
