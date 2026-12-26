import { mkdirSync, writeFileSync } from "node:fs"
import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, onAdminPage, page, person, post, shots } from "./staff"

const courses = ["read-evidence", "explain-evidence"]

onAdminPage(async () => {
  for (const slug of courses) {
    const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`
    mkdirSync(dir, { recursive: true })
    writeFileSync(`${dir}/course.yml`, `title: ${slug}\nunits:\n  - {kind: page, key: case, title: Case, page: case.md}\n`)
    writeFileSync(`${dir}/case.md`, "Read the case.")
    await approvedCourse(slug)
  }
})

test("Campaign portfolio keeps drafts private and returns a released grade for revision", async () => {
  const learner = await person("review@example.com", {})
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  const who = people.find((p) => p.email === "review@example.com")!.id
  const classId = (await (await post("/api/classes", { name: "Evidence" })).json()).id
  expect((await post(`/api/classes/${classId}/learners`, { personId: who, learns: true })).status()).toBe(204)
  const { id } = await (await post("/api/assignments", {
    kind: "campaign", title: "Case review", goal: "Distinguish inference from observation.", courses, classIds: [classId],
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
  const field = learner.getByLabel("Redacted portfolio")
  const text = "C2 records a request."
  await field.fill(text)
  await learner.getByRole("link", { name: /Start Course 1/ }).click()
  await expect(learner).toHaveURL(/courses\/read-evidence/)
  await expect(field).toBeHidden()
  await learner.getByRole("button", { name: "Log out" }).click({ timeout: 6000 })
  const leave = learner.getByRole("dialog", { name: "Sign out and drop your unsaved changes?" })
  await expect(leave.getByRole("listitem")).toHaveText("Campaign assessment")
  await shots(learner, "assessment-sign-out")
  await leave.getByRole("button", { name: "Stay signed in" }).click()
  await learner.goBack()
  await expect(field).toHaveValue(text)
  const jump = learner.getByRole("link", { name: /Campaign assessment/ })
  await expect(jump).toBeVisible()
  await jump.click()
  await expect(learner.getByRole("heading", { name: "Campaign assessment" })).toBeFocused()
  await shots(learner, "assessment")
  await checkAll(learner, "Campaign assessment shortcut")
  await learner.getByRole("button", { name: "Submit portfolio" }).click()
  await learner.getByRole("dialog").getByRole("button", { name: "Submit portfolio" }).click()
  await expect(learner.getByText("Portfolio submitted.")).toBeVisible()
  const receipt = learner.getByRole("status").filter({ hasText: "Portfolio submitted." })
  await expect(receipt).toBeFocused()
  await expect(receipt).toHaveAccessibleName("Portfolio submitted.")
  await expect(receipt).toHaveAttribute("aria-live", "off")
  await learner.keyboard.press("Shift+Tab")
  await expect(field).toBeFocused()
  await page.goto(`/teach/classes/${classId}`)
  const review = page.getByRole("link", { name: /Review portfolio.*review@example.com/ })
  await expect(review).toBeVisible()
  await expect(page.getByText("0/2 done")).toBeVisible()
  await expect(page.getByText(text)).toHaveCount(0)
  await review.click()
  await expect(roster).toHaveValue(String(who))
  await expect(page.getByText(text)).toBeInViewport()
  await expect(page.getByRole("heading", { name: "Campaign assessment" })).toBeFocused()
  await roster.selectOption(String(who))
  await expect(page.getByText(text)).toBeVisible()
  await expect(page.getByText("Current score")).toBeVisible()
  await expect(page.getByText("Saved grade")).toHaveCount(0)
  await shots(page, "marking")
  await page.getByRole("button", { name: "Release grade" }).click()
  await expect(dialog).toContainText("Missing scores will leave the grade pending")
  await expect(dialog).toContainText("Share feedback")
  await dialog.getByRole("button", { name: "Cancel" }).click()
  await page.getByLabel("Citation", { exact: true }).fill("7.5")
  await page.getByLabel("Scope verified").check()
  const feedback = "Cite the time as well."
  await page.getByLabel("Feedback", { exact: true }).fill(feedback)
  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /Assignments/ }).click({ timeout: 8000 })
  await expect(roster).toBeHidden()
  await page.goBack()
  await roster.selectOption(String(who))
  await expect(page.getByLabel("Feedback", { exact: true })).toHaveValue(feedback)
  await expect(page.getByLabel("Citation", { exact: true })).toHaveValue("7.5")
  await expect(page.getByLabel("Scope verified")).toBeChecked()
  await page.getByRole("button", { name: "Save draft" }).click()
  await expect(page.getByText("Draft saved.")).toBeVisible()
  await checkAll(page, "private Campaign review")
  await learner.reload()
  await expect(field).toHaveValue(text)
  await expect(learner.getByText(feedback)).toHaveCount(0)
  for (const action of ["Release grade", "Return to draft"]) {
    await page.getByRole("button", { name: action }).click()
    if (action === "Release grade") {
      await expect(dialog).toContainText("locks the portfolio")
    } else {
      await expect(dialog).toContainText("Separately shared feedback stays visible")
      await expect(dialog).toContainText("while the Campaign is open")
    }
    await dialog.getByRole("button", { name: action }).click()
    await expect(dialog).toBeHidden()
    await learner.reload()
    if (action === "Release grade") {
      const grade = learner.getByRole("region", { name: "Released grade" })
      await expect(grade).toContainText("75%")
      await expect(grade).toContainText("Passed")
      await expect(grade).toContainText(feedback)
      await expect(field).toHaveCount(0)
      await checkAll(learner, "released Campaign result")
    } else {
      await expect(field).toBeEditable()
      await expect(learner.getByText(feedback)).toHaveCount(0)
    }
  }
  await page.getByRole("button", { name: "Share feedback" }).click()
  await dialog.getByRole("button", { name: "Share feedback" }).click()
  await expect(page.getByText("Feedback shared.")).toBeVisible()
  await learner.getByRole("button", { name: "Check for feedback" }).click()
  await expect(learner.getByText(feedback, { exact: false })).toBeVisible()
  await shots(learner, "feedback")
  await learner.reload()
  await expect(learner.getByText(feedback, { exact: false })).toBeVisible()
  await expect(field).toBeEditable()
  const portfolio = learner.getByRole("region", { name: "Portfolio", exact: true })
  const submitted = portfolio.getByText("Submitted", { exact: true })
  const revision = portfolio.getByText("Unsubmitted changes", { exact: true })
  await expect(submitted).toBeVisible()
  await field.fill("C2 records a request at 04:00 UTC.")
  await expect(revision).toBeVisible()
  await expect(submitted).toHaveCount(0)
  await field.fill(text)
  await expect(submitted).toBeVisible()
  await expect(revision).toHaveCount(0)
  await field.fill("C2 records a request at 04:00 UTC.")
  await expect(revision).toBeVisible()
  await learner.getByRole("button", { name: "Submit portfolio" }).click()
  await learner.getByRole("dialog").getByRole("button", { name: "Submit portfolio" }).click()
  await expect(learner.getByText("Portfolio submitted.")).toBeVisible()
  await expect(submitted).toBeVisible()
  await expect(revision).toHaveCount(0)
  await expect(receipt).toBeFocused()
  await page.reload()
  await roster.selectOption(String(who))
  await page.getByText("Previous review · staff only").click()
  await page.getByRole("button", { name: "Fill blank scores from previous review" }).click()
  await expect(page.getByLabel("Citation", { exact: true })).toHaveValue("7.5")
  await expect(page.getByLabel("Scope verified")).not.toBeChecked()
  await learner.context().close()
})

test("Class Assign keeps the Class when creating a Campaign and goes straight to its rubric", async () => {
  const { id } = await (await post("/api/classes", { name: "Review group" })).json()
  const learner = await person("group@example.com", {})
  const who = (await (await learner.request.get("/api/me")).json()).id
  await learner.context().close()
  expect((await post(`/api/classes/${id}/learners`, { personId: who, learns: true })).status()).toBe(204)
  await page.goto(`/teach/classes/${id}`)
  const assign = page.getByRole("button", { name: "Assign", exact: true })
  await assign.click()
  const campaign = page.getByRole("link", { name: /^Campaign/ })
  await expect(campaign).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(assign).toBeFocused()
  await expect(campaign).toBeHidden()
  await assign.click()
  await campaign.click()
  const win = page.getByRole("dialog", { name: "New Campaign" })
  await expect(win.getByLabel("Class", { exact: true })).toHaveValue(String(id))
  await win.getByRole("button", { name: "Cancel" }).click()
  await expect(page).toHaveURL(new RegExp("/teach/classes/" + id + "$"))
  await assign.click()
  await campaign.click()
  await win.getByLabel("Title").fill("Follow the evidence")
  await win.getByLabel("Goal").fill("Check the timeline.")
  for (const slug of ["read-evidence", "explain-evidence"]) {
    await win.getByLabel("Course to add").selectOption(slug)
    await win.getByRole("button", { name: "Add", exact: true }).click()
  }
  const sent = page.waitForResponse(r => r.url().endsWith("/api/assignments") && r.request().method() === "POST")
  await win.getByRole("button", { name: "Assign Campaign" }).click()
  const response = await sent
  expect(response.request().postDataJSON().classIds).toEqual([id])
  const made = (await response.json()).id
  await expect(page).toHaveURL(new RegExp("/teach/assignments/" + made + "$"))
  await expect(page.getByLabel("Rubric JSON file")).toBeAttached()
})
