import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { onAdminPage, page, shots } from "./staff"

onAdminPage(async () => {})

test("install a pinned role and collection before making a Range design", async () => {
  await page.goto("/admin")
  await page.getByRole("main").getByRole("link", { name: "Range Library" }).click()
  await page.getByRole("link", { name: "Ansible", exact: true }).click()
  const add = page.getByRole("button", { name: "Add role or collection" })
  await expect(add).toBeVisible()
  const dialog = page.getByRole("dialog")
  const review = async (kind: string, name: string) => {
    await add.click()
    await dialog.getByLabel("Kind").selectOption(kind)
    await dialog.getByLabel("Full name").fill(name)
    await dialog.getByLabel("Version", { exact: true }).fill("1.2.3")
    if (kind === "role") {
      await checkAll(page, "Choose Galaxy release")
      await shots(page, "choose")
    }
    await dialog.getByRole("button", { name: "Review release" }).click()
  }
  for (const [kind, name] of [["role", "example.clock"], ["collection", "example.tools"]]) {
    await review(kind, name)
    await expect(dialog).toContainText("No dependencies")
    await expect(dialog).toContainText("No Range designs")
    await expect(dialog.getByRole("button", { name: "Cancel" })).toBeFocused()
    await checkAll(page, "Approve Galaxy " + kind)
    await shots(page, "review-" + kind)
    await dialog.getByRole("button", { name: "Approve and install" }).click()
    await expect(dialog).toContainText("Global version 1.2.3")
    await expect(dialog.getByRole("link", { name: "Use in a Range" })).toBeVisible()
    await shots(page, "installed-" + kind)
    await dialog.getByRole("button", { name: "Close" }).click()
    await expect(page.getByRole("row").filter({ hasText: name })).toContainText("Installed")
  }
  await review("collection", "example.tools")
  await expect(dialog).toContainText("already has a global copy")
  await expect(dialog.getByRole("button", { name: "Approve and install" })).toHaveCount(0)
  await page.keyboard.press("Escape")
  await page.getByRole("link", { name: "Jobs", exact: true }).click()
  await expect(page.getByText("example.tools 1.2.3")).toBeVisible()
  await shots(page, "jobs-installed")
  await page.goto("/forge/ranges")
  await page.getByRole("button", { name: "New Range design" }).click()
  await page.getByLabel("Title").fill("Clock server")
  await page.getByRole("button", { name: "Create project" }).click()
  await page.getByLabel("Add a role").selectOption("example.clock")
  await page.getByLabel("Add a collection").selectOption("example.tools")
  await expect(page.getByRole("list", { name: "Roles of this VM" })).toContainText("example.clock")
  await expect(page.getByText("example.tools 1.2.3")).toBeVisible()
  await shots(page, "use-configuration")
})
