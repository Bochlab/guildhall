import { expect } from "@playwright/test"
import { test } from "./server"
import { finishBuild, onAdminPage, page, shots } from "./staff"

onAdminPage(async () => {})

test("choosing one Course publishes it with only its own Range design", async () => {
  await page.goto("/setup/courses")
  await page.getByRole("button", { name: "Build now" }).click()
  await expect(page.getByText(/building it now/).first()).toBeVisible()
  const { templates } = await (await page.request.get("/api/forge/ready")).json()
  for (const template of templates) await finishBuild(template.name)
  await page.reload()
  await page.getByRole("button", { name: "Select all" }).click()
  await expect(page.getByRole("checkbox", { checked: true })).toHaveCount(8)
  await page.getByRole("button", { name: "Clear selection" }).click()
  await page.getByText("Linux first steps", { exact: true }).click()
  await expect(page.getByRole("checkbox", { checked: true })).toHaveCount(1)
  await shots(page, "setup-selected")
  await page.getByRole("button", { name: "Publish selected" }).click()
  const dialog = page.getByRole("dialog")
  await expect(dialog).toContainText("Kali desktop")
  await dialog.getByRole("button", { name: "Publish", exact: true }).click()
  await expect(page.getByRole("list", { name: "Published" })).toContainText("Linux first steps")
  await expect(page.getByRole("checkbox")).toHaveCount(7)
  await expect(page.getByRole("link", { name: /Go to Guildhall/ })).toBeInViewport({ ratio: 1 })
})
