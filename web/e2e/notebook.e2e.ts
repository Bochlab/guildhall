import { mkdirSync, writeFileSync } from "node:fs"
import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, onAdminPage, page, person, post, shots } from "./staff"

const slug = "observe-access"
onAdminPage(async () => {
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`
  mkdirSync(dir, { recursive: true })
  writeFileSync(`${dir}/course.yml`, `title: Investigate access
units:
  - {kind: page, key: change, title: Review a directory change, page: change.md}
  - {kind: page, key: verify, title: Verify the decision, page: verify.md, sheet: true}
`)
  writeFileSync(`${dir}/change.md`, "## What changed?\n\nAt 08:10 UTC the directory recorded an addition to the dispatch group. Did the new member open the file?")
  writeFileSync(`${dir}/verify.md`, "## Verify\n\nCheck your evidence.")
  const other = `${process.env.GUILDHALL_CONTENT_DIR}/courses/check-access`
  mkdirSync(other, { recursive: true })
  writeFileSync(`${other}/course.yml`, "title: Confirm scope\nunits:\n  - {kind: page, key: case, title: Case, page: case.md}\n")
  writeFileSync(`${other}/case.md`, "Review scope.")
  await approvedCourse("check-access")
  const id = await approvedCourse(slug)
  expect((await post(`/api/courses/${id}/visibility`, { public: true })).status()).toBe(204)
})

test("private Course notes survive reload and only chosen text enters the report", async () => {
  const learner = await person("reader@example.com", {})
  const button = (name: string) => learner.getByRole("button", { name, exact: true })
  await learner.goto(`/courses/${slug}`)
  await learner.getByRole("link", { name: /Start Course/ }).click()
  await expect(button("Notebook")).toBeVisible()
  await button("Notebook").click()
  const book = learner.getByRole("region", { name: "Private notebook" })
  const notes = book.getByRole("textbox", { name: "Course notes" })
  await notes.click()
  await learner.keyboard.type("A membership change alone does not prove file access.")
  await expect(book.getByText("Saved", { exact: true })).toBeVisible()
  await button("Add to report").click()
  await button("Preview").click()
  await expect(book.getByRole("region", { name: "Course report preview" }).getByText(/A membership change alone/)).toBeVisible()
  await expect(book.getByText("Saved", { exact: true })).toBeVisible()
  await shots(learner, "notebook-report")
  await button("Notes").click()
  await button("Markdown").click()
  await notes.fill("Private reasoning")
  await expect(book.getByText("Saved", { exact: true })).toBeVisible()
  await learner.reload()
  await button("Notebook").click()
  await expect(notes).toContainText("Private reasoning")
  await shots(learner, "notebook")
  await checkAll(learner, "Course notebook")
  await button("Report").click()
  await button("Markdown").click()
  const report = book.getByRole("textbox", { name: "Course report" })
  await expect(report).toHaveValue(/A membership change alone/)
  await expect(report).not.toHaveValue(/Private reasoning/)
  const storage = await learner.evaluate(() => JSON.stringify([localStorage, sessionStorage]))
  expect(storage).not.toContain("Private reasoning")
  await button("Close notebook").click()
  await expect(button("Notebook")).toBeFocused()
})

test("only a reviewed Course report enters the submitted Campaign portfolio", async () => {
  const learner = await person("reporter@example.com", {})
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  const who = people.find((p) => p.email === "reporter@example.com")!.id
  const classId = (await (await post("/api/classes", { name: "Evidence" })).json()).id
  expect((await post(`/api/classes/${classId}/learners`, { personId: who, learns: true })).status()).toBe(204)
  const { id } = await (await post("/api/assignments", {
    kind: "campaign", title: "Case review", goal: "Distinguish inference from observation.", courses: [slug, "check-access"], classIds: [classId],
  })).json()
  await page.goto(`/teach/assignments/${id}`)
  const rubric = {
    instructions: "Cite a record.", passMark: 75, gates: ["Scope verified"],
    sections: [{ title: "Report", minimum: 0, weight: 100, criteria: [
      { key: "case", source: "manual", title: "Citation", guide: "Identify the source.", max: 10 },
    ] }],
  }
  await page.getByLabel("Rubric JSON file").setInputFiles({ name: "assessment.json", mimeType: "application/json", buffer: Buffer.from(JSON.stringify(rubric)) })
  await page.getByRole("button", { name: "Review rubric" }).click()
  const dialog = page.getByRole("dialog")
  await dialog.getByRole("button", { name: "Attach rubric" }).click()
  const roster = page.getByLabel("Learner", { exact: true })
  await expect(roster).toBeVisible()
  await learner.goto(`/campaigns/${id}`)
  const open = (name: string) => learner.getByRole("button", { name, exact: true }).click()
  await learner.goto(`/courses/${slug}`)
  await learner.getByRole("link", { name: /Start Course/ }).click()
  await open("Notebook")
  await open("Markdown")
  await learner.getByRole("textbox", { name: "Course notes" }).fill("Personal reminder")
  await open("Report")
  await open("Markdown")
  await learner.getByRole("textbox", { name: "Course report" }).fill("## Findings\n\nRecord **C2** needs corroboration.")
  await expect(learner.getByText("Saved", { exact: true })).toBeVisible()
  await learner.goto(`/campaigns/${id}`)
  const field = learner.getByLabel("Redacted portfolio")
  await field.fill("Scope reviewed.")
  await open("Add Course report")
  const preview = learner.getByRole("dialog")
  await expect(preview.locator("strong")).toHaveText("C2")
  await expect(preview).not.toContainText("Personal reminder")
  await open("Cancel")
  await expect(field).toHaveValue("Scope reviewed.")
  await open("Add Course report")
  await open("Add to portfolio")
  await expect(field).toHaveValue("Scope reviewed.\n\n## Findings\n\nRecord **C2** needs corroboration.")
  // Leave exactly three characters for an excerpt after the two line breaks.
  const earlier = "a".repeat(31_995)
  await field.fill(earlier)
  await open("Add Course report")
  const append = preview.getByRole("button", { name: "Add to portfolio" })
  await expect(append).toBeDisabled()
  await open("Edit copy")
  const copy = preview.getByRole("textbox", { name: "Report copy" })
  await expect(copy).toBeFocused()
  await expect(preview.getByRole("combobox")).toBeDisabled()
  await shots(learner, "report-excerpt")
  await checkAll(learner, "Trim a Course report")
  await copy.fill("🔎 C2")
  await expect(preview.getByText("Remove 1 character to fit.")).toBeVisible()
  await expect(append).toBeDisabled()
  await copy.fill("  ")
  await expect(append).toBeDisabled()
  await copy.fill("🔎C2")
  await append.click()
  await expect(field).toHaveValue(earlier + "\n\n🔎C2")
  await field.fill("Scope reviewed.")
  await open("Add Course report")
  await open("Edit copy")
  await expect(copy).toHaveValue("## Findings\n\nRecord **C2** needs corroboration.")
  await copy.fill("An unfinished edit.")
  await open("Reset copy")
  await expect(preview.getByRole("combobox")).toBeEnabled()
  await expect(preview.locator("strong")).toHaveText("C2")
  await open("Edit copy")
  await copy.fill("Discard this edit.")
  await open("Cancel")
  await expect(field).toHaveValue("Scope reviewed.")
  await open("Add Course report")
  await open("Edit copy")
  await copy.fill("## Findings\n\nRecord **C2**")
  await append.click()
  await expect(field).toHaveValue("Scope reviewed.\n\n## Findings\n\nRecord **C2**")
  await open("Preview")
  await shots(learner, "portfolio-preview")
  await roster.selectOption(String(who))
  await expect(page.getByText(/No portfolio submitted/)).toBeVisible()
  await open("Submit portfolio")
  await preview.getByRole("button", { name: "Submit portfolio" }).click()
  await expect(learner.getByText("Portfolio submitted.")).toBeVisible()
  await page.reload()
  await roster.selectOption(String(who))
  await expect(page.getByRole("heading", { name: "Findings" })).toBeVisible()
  await expect(page.getByText("C2", { exact: true })).toBeVisible()
  await expect(page.locator("body")).not.toContainText("needs corroboration")
  await expect(page.locator("body")).not.toContainText("Personal reminder")
})

test("a Sheet can start a notebook and a second tab cannot overwrite it", async () => {
  const learner = await person("writer@example.com", {})
  const other = await learner.context().newPage()
  try {
    for (const tab of [learner, other]) {
      await tab.goto(`/courses/${slug}/verify`)
      await tab.getByRole("button", { name: "Notebook", exact: true }).click()
      await expect(tab.getByRole("textbox", { name: "Course notes" })).toBeVisible()
    }
    const add = learner.getByRole("button", { name: "Add this Sheet to notes" })
    await add.click()
    await expect(add).toHaveCount(0)
    await expect(learner.getByText("Saved", { exact: true })).toBeVisible()
    await other.getByRole("button", { name: "Markdown", exact: true }).click()
    const field = other.getByRole("textbox", { name: "Course notes" })
    await field.fill("Later observation")
    await expect(other.getByText(/Another copy changed/)).toBeVisible()
    await expect(field).toHaveValue("Later observation")
    await other.getByRole("button", { name: "Reload notebook" }).click()
    await other.getByRole("button", { name: "Discard and reload" }).click()
    await expect(field).toContainText("Check your evidence.")
    await expect(field).not.toContainText("Later observation")
  } finally {
    await other.close()
  }
})
