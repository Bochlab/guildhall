import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedSeed, finishBuild, onAdminPage, page, shots } from "./staff"

onAdminPage(async () => { await approvedSeed() })

test("review highlighted role files from Ludus without losing their contents", async () => {
  await page.goto("/admin/ludus/content")
  await page.getByRole("row", { name: /guildhall_xrdp/ }).getByRole("button", { name: /, open version/ }).click()
  const dialog = page.getByRole("dialog")
  await dialog.locator("summary").filter({ hasText: "tasks/main.yml" }).first().click()
  await expect(dialog.locator("pre .hljs-attr").first()).toBeVisible()
  await checkAll(page, "Read a role")
  await shots(page, "role-files")
})

test("add one template, read the recipe, build it and use it in a new design", async () => {
  await page.goto("/admin/library")
  await expect(page.getByRole("button", { name: "Add template" })).toBeVisible()
  await page.getByRole("button", { name: "Add template" }).click()
  const dialog = page.getByRole("dialog")
  await shots(page, "upload")
  await dialog.getByLabel("Template file").setInputFiles({
    name: "office.pkr.hcl", mimeType: "text/plain",
    buffer: Buffer.from('source "proxmox-iso" "vm" {\n  vm_name = "office-x64-template"\n}\n'),
  })
  await dialog.getByRole("button", { name: "Review template" }).click()
  await expect(dialog).toContainText("office-x64-template")
  await dialog.locator("summary").filter({ hasText: ".pkr.hcl" }).first().click()
  await expect(dialog.locator("pre")).toContainText("vm_name")
  await expect(dialog.locator("pre .hljs-attr")).toHaveText("vm_name")
  await checkAll(page, "Check a template before installation")
  await shots(page, "recipe")
  await dialog.getByRole("button", { name: "Approve template" }).click()
  const row = page.getByRole("row").filter({ hasText: "office-x64-template" })
  await row.getByRole("button", { name: /Install on Ludus/ }).click()
  await dialog.getByRole("button", { name: "Install", exact: true }).click()
  await expect(row).toContainText("Building")
  await page.getByRole("link", { name: "Jobs", exact: true }).click()
  await expect(page.getByText("office-x64-template", { exact: true })).toBeVisible()
  await shots(page, "building")
  await finishBuild("office-x64-template")
  await page.getByRole("link", { name: "Images and templates" }).click()
  await row.getByRole("link", { name: /Use in a Range/ }).click()
  await expect(dialog).toContainText("office-x64-template")
  await shots(page, "preselected")
  await dialog.getByLabel("Title").fill("Office machine")
  await dialog.getByRole("button", { name: "Create project" }).click()
  await expect(page.getByLabel("Template", { exact: true }).first()).toHaveValue("office-x64-template")
})

test("a catalog claim and actual inventory stay separate", async () => {
  await page.goto("/admin/library/sources?source=training-labs")
  const card = page.getByRole("listitem").filter({ has: page.getByRole("heading", { name: "windows-training" }) })
  await expect(card).toContainText("Source reports installed")
  await expect(card).toContainText("Not visible to Guildhall")
  await expect(page.getByRole("link", { name: "windows-training", exact: true })).toHaveAttribute("href", "/admin/library?q=windows-training")
  await shots(page, "source-catalog")
  await card.getByRole("link", { name: "Compare in Images and templates" }).click()
  await expect(page.getByRole("searchbox", { name: "Search templates" })).toHaveValue("windows-training")
  await expect(page.getByText("Not reviewed", { exact: true })).toHaveCount(0)
})

test("a new Admin can find the path from a VM to an assignment", async () => {
  await page.goto("/admin")
  await expect(page.getByRole("link", { name: "Design a Range in the Forge" })).toBeVisible()
  await expect(page.getByRole("link", { name: "Assign in Teach" })).toHaveAttribute("href", "/teach/assignments/new")
  await page.getByRole("link", { name: "Choose a VM template" }).click()
  await expect(page.getByRole("heading", { name: "Images and templates" })).toBeVisible()
  if (!process.env.GUILDHALL_SHOTS) return
  for (const [path, name] of [["/", "learn"], ["/arena", "arena"], ["/teach", "teach"], ["/forge", "forge"], ["/forge/ranges", "designs"], ["/admin", "admin"], ["/admin/ludus/content", "versions"]]) {
    await page.goto(path)
    await page.waitForLoadState("networkidle")
    await shots(page, "tour-" + name)
  }
})

test("Commando uses Windows even when only the built image is visible", async () => {
  await finishBuild("commando-vm-template")
  await page.goto("/admin/library")
  await page.getByRole("link", { name: "Use in a Range with commando-vm-template" }).click()
  const dialog = page.getByRole("dialog")
  await dialog.getByLabel("Title").fill("Operator station")
  await dialog.getByRole("button", { name: "Create project" }).click()
  const system = page.getByLabel("System", { exact: true }).first()
  await expect(system).toHaveValue("windows")
  await system.selectOption("linux")
  await expect(page.getByText(/Commando needs Windows/).first()).toBeVisible()
  await shots(page, "commando-warning")
  await system.selectOption("windows")
  await expect(page.getByText(/Commando needs Windows/)).toHaveCount(0)
  await shots(page, "commando-fixed")
})

test("a Source shows which requirements need attention", async () => {
  await page.goto("/admin/library/sources?source=training-labs")
  await expect(page.getByText("No install recorded by this Source")).toHaveCount(0)
  await expect(page.getByText("2 requirements to check")).toBeVisible()
  await checkAll(page, "Source requirements")
  await shots(page, "requirements")
})
