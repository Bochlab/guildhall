import { expect } from "@playwright/test"
import { test } from "./server"
import { admin, onAdminPage, page, person, shots } from "./staff"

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

test("Saved keeps unavailable releases removable and reports blocked storage", async () => {
  const p = await person("willow@example.com", {})
  await p.goto("/learning/saved")
  const me = await (await p.request.get("/api/me")).json()
  await p.evaluate(id => localStorage.setItem("guildhall-saved-" + id, "701,702-703"), me.id)
  await p.reload()
  await expect(p.getByText("Unavailable Course")).toBeVisible({ timeout: 3000 })
  await expect(p.getByText("Unavailable Path")).toBeVisible()
  await shots(p, "saved-unavailable")
  await p.getByRole("button", { name: /Remove Unavailable Course/ }).click()
  await expect(p.getByText("Unavailable Course")).toHaveCount(0)
  expect((await p.request.post("/api/logout")).ok()).toBe(true)
  expect((await p.request.post("/api/login", { data: admin })).ok()).toBe(true)
  await p.reload()
  await expect(p.getByText("Nothing saved yet")).toBeVisible()
  await expect(p.getByText("Unavailable Path")).toHaveCount(0)
  await p.addInitScript(() => Object.defineProperty(window, "localStorage", { get() { throw new Error("Denied") } }))
  await p.reload()
  await expect(p.getByRole("alert")).toContainText("storage")
  await expect(p.getByText("Nothing saved yet")).toHaveCount(0)
  await p.context().close()
})
