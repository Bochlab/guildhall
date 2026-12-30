import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { onAdminPage, page, shots } from "./staff"

onAdminPage(async () => {})

test("find the Range Library from Home and Ludus before publishing a design", async () => {
  await page.goto("/admin")
  const main = page.getByRole("main")
  const library = main.getByRole("link", { name: "Range Library", exact: true })
  await expect(library).toBeVisible()
  await shots(page, "admin-home")
  await library.press("Enter")
  await expect(page.getByRole("heading", { name: "Images and templates" })).toBeVisible()
  await expect(page.locator(".nav").getByRole("link", { name: "Range Library" })).toHaveAttribute("aria-current", "page")
  await page.getByRole("link", { name: "Jobs", exact: true }).click()
  await expect(page.getByText("No builds or installs yet")).toBeVisible()
  await shots(page, "jobs")
  await page.getByRole("link", { name: "Sources", exact: true }).click()
  await expect(page.getByRole("heading", { name: "Sources", exact: true })).toBeVisible()
  await shots(page, "sources")
  await page.getByRole("link", { name: "Ludus", exact: true }).click()
  await expect(library).toBeVisible()
  await shots(page, "ludus")
  await library.click()
  await page.getByRole("link", { name: "Ansible", exact: true }).press("Enter")
  await expect(page.getByRole("heading", { name: "Ansible", exact: true })).toBeVisible()
  await checkAll(page, "Ansible before a design")
  await shots(page, "ansible")
})

test("an empty VM offers configuration and keeps the draft when visiting Admin", async () => {
  await page.goto("/forge/ranges")
  await page.getByRole("button", { name: "New Range design" }).click()
  await page.getByLabel("Title").fill("First design")
  await page.getByRole("button", { name: "Create project" }).click()
  await page.getByLabel("Name", { exact: true }).fill("desk")
  await expect(page.getByText("Add configuration", { exact: true })).toBeVisible()
  await shots(page, "configuration")
  await page.getByRole("link", { name: "Open Ansible in the Range Library" }).click()
  await expect(page).toHaveURL(/admin\/library\/ansible/)
  await page.goBack()
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue("desk")
})
