import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { onAdminPage, page } from "./staff"

// The starter content, added on an install that has nothing yet.

onAdminPage(async () => {})

test("the empty Forge offers the starter content, and adds it once as drafts", async () => {
  await page.goto("/forge/ranges")
  await expect(page.getByRole("button", { name: "Add starter content" })).toBeVisible()
  await page.goto("/forge")
  const offer = page.getByRole("button", { name: "Add starter content" })
  await expect(offer).toBeVisible()
  await checkAll(page, "the empty Forge")
  await page.route("**/api/forge/starter", (r) => r.fulfill({ status: 409, json: { error: "A project changed. Try again." } }), { times: 1 })
  await offer.click()
  await expect(page.getByRole("alert")).toContainText("A project changed")
  await expect(offer).toBeEnabled()
  await offer.click()
  await expect(page.getByText("The starter content brought a new revision to 3 projects.")).toBeVisible()
  await expect(page.getByRole("list", { name: "You worked on" }).getByRole("listitem")).toHaveCount(3)
  await expect(offer).toHaveCount(0)
  await checkAll(page, "the Forge with the starter content")

  // The last read saw an empty Forge, but someone else saved a project before the click.
  // The next read hides the offer. The reason for the refusal must stay.
  await page.route("**/api/forge", async (r) => {
    const current = await (await r.fetch()).json()
    await r.fulfill({ json: { ...current, projects: [] } })
  }, { times: 1 })
  await page.route("**/api/forge/starter", (r) => r.fulfill({ status: 409, json: { error: "Nothing was added: the Forge has other files already in kali-desktop" } }), { times: 1 })
  await page.reload()
  await offer.click()
  await expect(offer).toHaveCount(0)
  await expect(page.getByRole("alert")).toContainText("Nothing was added")
  await checkAll(page, "the Forge after a conflicting save")

  await page.reload()
  await expect(page.getByRole("list", { name: "You worked on" }).getByRole("listitem")).toHaveCount(3)
  await expect(offer).toHaveCount(0)
  await page.goto("/forge/projects")
  await expect(page.getByRole("list", { name: "Projects" }).getByRole("listitem")).toHaveCount(1)
  await expect(offer).toHaveCount(0)
})
