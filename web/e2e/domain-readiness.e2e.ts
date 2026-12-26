import { cpSync } from "node:fs"
import { fileURLToPath } from "node:url"
import { expect, type Locator } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, destroy, finishBuild, onAdminPage, page, post, publish, shots, upload } from "./staff"

// The whole page includes long command blocks. Also capture the decision at reading size.
async function review(where: string, control: Locator) {
  await shots(page, where, async () => {
    await control.evaluate((el) => el.scrollIntoView({ block: "center", behavior: "instant" }))
    await page.screenshot({ path: `${process.env.GUILDHALL_SHOTS}/${where}-detail-${page.viewportSize()!.width}.png` })
  })
}

onAdminPage(async () => {
  const root = fileURLToPath(new URL("../../", import.meta.url))
  for (const path of ["blueprints/goad-ws01", "courses/ws01-practical"]) {
    cpSync(root + path, process.env.GUILDHALL_CONTENT_DIR + "/" + path, { recursive: true })
  }
  await finishBuild("win2022-server-x64-template")
  await finishBuild("win10-22h2-x64-enterprise-template")
  await publish(page.request, "blueprints/goad-ws01", "C")
})

test("a Course author can remove and restore the WS01 domain requirement", async () => {
  const { projectId, revision } = await upload(page.request, "courses/ws01-practical")
  await page.goto(`/forge/projects/${projectId}?tab=edit&at=units/2`)
  const member = page.getByRole("combobox", { name: "Domain connection before Submit" })
  const ws = "{{ range_id }}-WS01"
  await expect(member).toHaveValue(ws)
  await expect(member.locator("option")).toHaveCount(2)
  await member.focus()
  await checkAll(page, "WS01 domain requirement")
  await review("domain", member)
  for (const [i, value] of ["", ws].entries()) {
    await member.selectOption(value)
    await page.getByRole("button", { name: "Save", exact: true }).click()
    await expect(page.getByRole("region", { name: "Unsaved work" })).toContainText(`saved as revision ${revision + i + 1}`, { ignoreCase: true })
    await page.reload()
    await expect(member).toHaveValue(value)
  }
})

test("a missing domain response leaves the learner free to retry", async () => {
  const id = await approvedCourse("ws01-practical")
  await post(`/api/courses/${id}/visibility`, { public: true })
  await page.goto("/courses/ws01-practical/policy-cycle")
  await page.getByRole("button", { name: "Launch Range" }).click()
  await expect(page.getByText("Deployed", { exact: true })).toBeVisible({ timeout: 20_000 })
  const checks = page.getByRole("region", { name: "Checks" })
  const submit = checks.getByRole("button", { name: "Submit" })
  await submit.click()
  const hold = checks.getByRole("alert")
  await expect(hold).toContainText("No Submit was used")
  await expect(submit).toBeEnabled()
  await expect(checks.getByRole("button", { name: /^Open a hint/ })).toHaveCount(0)
  await expect(checks.getByText(/^Last Attempt:/)).toHaveCount(0)
  await checkAll(page, "WS01 waiting for its domain")
  await review("waiting", hold)
  await page.goto("/ranges")
  await destroy(page, /WS01 policy review/)
})
