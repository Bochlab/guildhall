import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { advance, approvedSeed, onAdminPage, page, person, post } from "./staff"

// A Range near the end of its Range Lifetime. The clock moves on here, so this file has no other flow.

onAdminPage(async () => {
  await approvedSeed()
  const s = (await (await page.request.get("/api/settings")).json()) as object
  await post("/api/settings", { ...s, rangeLifetimeOn: true, rangeLifetimeHours: 4, rangeExtension: true })
})

test("a Range's owner is warned on every page an hour before it ends, extends it as often as it is in its last hour, and then it goes", async () => {
  const owner = await person("owner@example.com", {})
  // The page's clock follows Guildhall's: it says how long is left.
  let hours = 0
  const later = async (h: number) => {
    await advance(`${h}h`)
    hours += h
    await owner.clock.setFixedTime(Date.now() + hours * 3_600_000)
  }
  const designs = (await (await page.request.get("/api/blueprints")).json()) as { id: number; name: string }[]
  const launched = await owner.request.post("/api/ranges", { data: { blueprintId: designs.find((d) => d.name === "Kali desktop")!.id } })
  expect(launched.status()).toBe(202)
  await owner.goto("/ranges")
  const range = owner.getByRole("region", { name: /Kali desktop/ })
  await expect(range.getByText("Deployed", { exact: true })).toBeVisible({ timeout: 30_000 })

  // With more than an hour left nobody is warned.
  await later(2.9)
  await owner.reload()
  await expect(range.getByText(/^Time left: 1 ?h/)).toBeVisible()
  await expect(owner.getByRole("alert")).toHaveCount(0)
  await owner.goto("/")
  await expect(owner.getByRole("region", { name: "Your Ranges" }).getByText("Kali desktop", { exact: true })).toBeVisible()
  const warned = owner.getByRole("alert").filter({ hasText: "Kali desktop ends within the hour and Guildhall then destroys it." })
  await expect(warned).toHaveCount(0)

  // The open page says so by itself. Any write makes Guildhall look, as it else does once a minute.
  await later(0.2)
  await post("/api/classes", { name: "A write" })
  await expect(warned).toBeVisible({ timeout: 10_000 })
  await checkAll(owner, "Home with a Range that ends")
  await owner.goto("/courses")
  await expect(warned).toBeVisible()
  await page.goto("/")
  await expect(page.getByRole("region", { name: "Your Ranges" }).getByText("No Ranges running")).toBeVisible()
  await expect(page.getByText("ends within the hour")).toHaveCount(0) // an Admin is not warned of someone else's

  await warned.getByRole("link", { name: "Open Ranges" }).click()
  await expect(range.getByRole("alert")).toHaveText("This Range ends within the hour and Guildhall then destroys it. Save your work, or extend it.")
  await checkAll(owner, "a Range that ends")
  await range.getByRole("button", { name: "Extend" }).click()
  await expect(range.getByRole("alert")).toHaveCount(0)
  await expect(range.getByText(/^Time left: 4 ?h/)).toBeVisible()
  await expect(range.getByRole("button", { name: "Extend" })).toHaveCount(0)

  // In its last hour again, it is warned of again and may be extended again. Nobody does, and it goes.
  await later(4)
  await owner.reload()
  await expect(range.getByRole("alert")).toHaveText("This Range ends within the hour and Guildhall then destroys it. Save your work, or extend it.")
  await expect(range.getByRole("button", { name: "Extend" })).toBeVisible()
  await later(1)
  await expect(range).toHaveCount(0, { timeout: 15_000 })
  await owner.context().close()
})
