import { expect } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, approvedSeed, onAdminPage, page, person, post } from "./staff"

// Who may sign off an Exam. trainee.e2e.ts has the sign-off itself.

onAdminPage(async () => {
  await approvedSeed()
  await approvedCourse("final-exam")
  const s = (await (await page.request.get("/api/settings")).json()) as object
  await post("/api/settings", { ...s, secondPerson: true }) // as on a fresh install; approveAlone turned it off
})

test("an Instructor who sat an Exam cannot sign it off, and someone else can", async () => {
  const ina = await person("ina@example.com", { isInstructor: true })
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  const id = people.find((p) => p.email === "ina@example.com")!.id
  const today = new Date().toLocaleDateString("sv-SE")
  const asg = (await (await post("/api/assignments", { kind: "course", slug: "final-exam", personIds: [id], opensOn: today, closesOn: today })).json()) as { id: number }
  await post(`/api/assignments/${asg.id}/people/${id}/end`)

  // Their own Exam is on their list with what they did, and with the reason in the place of the sign-off.
  await ina.goto("/teach/reviews")
  await expect(ina.getByRole("list", { name: "Exams waiting for review" }).getByRole("button", { name: /ina.*Final exam/ })).toBeVisible()
  const theirs = ina.getByRole("region", { name: "Sign off", exact: true })
  await expect(theirs).toContainText("You sat this Exam yourself, so another Instructor or an Admin signs it off.")
  await expect(theirs.getByRole("button")).toHaveCount(0)
  await expect(theirs.getByRole("textbox")).toHaveCount(0)
  await checkAll(ina, "one's own Exam in Reviews")
  // The server refuses it too, whatever a page offers.
  const forced = await ina.request.post(`/api/reviews/${asg.id}/${id}`, { data: { result: "failed", note: "" } })
  expect(forced.status()).toBe(403)
  expect(((await forced.json()) as { error: string }).error).toContain("you sat this Exam yourself")

  // It still waits, for the Admin, who signs it off.
  await page.goto("/teach/reviews")
  const sign = page.getByRole("region", { name: "Sign off", exact: true })
  await sign.getByRole("button", { name: "Failed" }).click()
  await sign.getByRole("button", { name: "Sign off as failed" }).click()
  const ask = page.getByRole("dialog", { name: "Sign off ina's Exam as failed?" })
  await ask.getByRole("button", { name: "Sign off as failed" }).click()
  await expect(page.getByRole("status").filter({ hasText: "Signed off ina's Exam as failed." })).toBeVisible()
  await ina.reload()
  await expect(ina.getByText("Nothing to review")).toBeVisible()
  await ina.context().close()
})
