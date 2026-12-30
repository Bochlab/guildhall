import { expect } from "@playwright/test"
import { test } from "./server"
import { onAdminPage, page, person, shots } from "./staff"

onAdminPage(async () => {})

test("My Learning is directly below Home for learners and staff", async () => {
  const learner = await person("reed@example.com", {})
  for (const p of [learner, page]) {
    await p.goto("/")
    const nav = p.getByRole("navigation", { name: "Main" })
    await expect(nav.getByRole("link").nth(1)).toHaveText("My Learning")
    await p.getByRole("main").getByRole("link", { name: "My Learning", exact: true }).click()
    await expect(p).toHaveURL(/\/learning$/)
    for (const section of ["Saved", "Results", "Current"]) {
      await p.getByRole("navigation", { name: "My Learning" }).getByRole("link", { name: section }).click()
      await expect(p.getByRole("heading", { name: "My Learning" })).toBeVisible()
    }
    await nav.getByRole("link", { name: "Simulations" }).click()
    await expect(p.getByText("No invitations yet")).toBeVisible()
    await nav.getByRole("link", { name: "Profile" }).click()
    await p.getByRole("main").getByRole("link", { name: "My Learning" }).click()
    await expect(p.getByRole("heading", { name: "My Learning" })).toBeVisible()
    if (p === learner) await shots(p, "learning-empty")
  }
})
