import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedSeed, failDeploy, nav, onAdminPage, page, person, post, shots } from "./staff"

// A learner's Range failed. Their Instructor finds it, reads why, and destroys it, so that the learner launches again.

let ana: Page
let ina: Page
let launch = async () => 0

onAdminPage(async () => {
  await approvedSeed()
  ana = await person("ana@example.com", {})
  ina = await person("ina@example.com", { isInstructor: true })
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  const made = async (path: string, data: object) => {
    const r = await ina.request.post(path, { data })
    expect(r.ok(), `${path}: ${await r.text()}`).toBe(true)
    return r
  }
  const classId = ((await (await made("/api/classes", { name: "Night shift" })).json()) as { id: number }).id
  await made(`/api/classes/${classId}/learners`, { personId: people.find((p) => p.email === "ana@example.com")!.id, learns: true })
  await post("/api/invites", { list: "ben@example.com, cy@example.com", classId })
  await made("/api/assignments", { kind: "course", slug: "linux-first-steps", classIds: [classId] })
  const course = (await (await ana.request.get("/api/learn/courses/linux-first-steps")).json()) as { id: number; units: { key: string; kind: string; blueprint?: { id: number } }[] }
  const unit = course.units.find((u) => u.kind === "range")!
  launch = async () => (await ana.request.post(`/api/learn/courses/linux-first-steps/units/${unit.key}/launch`, { data: { version: course.id, blueprint: unit.blueprint!.id } })).status()
})
test.afterAll(async () => { await ana?.context().close(); await ina?.context().close() })

const heading = (name: string) => ina.getByRole("heading", { level: 1, name })
const table = (name: RegExp) => ina.getByRole("region", { name })

test("an Instructor reads why a learner's Range failed, and destroys it", async () => {
  await failDeploy()
  expect(await launch()).toBe(202)
  await ana.goto("/ranges")
  const told = ana.getByRole("alert")
  await expect(told).toContainText("tell your Instructor", { timeout: 15_000 })
  await expect(told).toContainText(/failed at step \d+ of \d+: Waiting for the VMs to start/)
  await expect(ana.locator("body")).not.toContainText("Connection timed out") // the deploy log's words
  await shots(ana, "failed-range-learner")

  await ina.goto("/teach")
  await nav(ina, "Teach", /^Assignments/)
  await ina.getByRole("link", { name: /^Linux first steps/ }).first().click()
  const failed = table(/^People on/).getByRole("link", { name: /Failed.*open ana's Range/ })
  await expect(failed).toBeVisible()
  await checkAll(ina, "an Assignment with a failed Range")
  await shots(ina, "failed-range-assignment")
  await failed.click()

  await expect(heading("ana's Range")).toBeVisible()
  const range = ina.getByRole("region", { name: /Kali desktop/ })
  await expect(range).toContainText("Why it failed")
  await expect(range).toContainText("Waiting for the VMs to start")
  await expect(range).toContainText("kali, at \"Wait for SSH\": Failed to connect to the host via ssh: Connection timed out")
  await expect(range).toContainText("In this state since")
  await expect(range.getByRole("region", { name: "Deploy log" })).toContainText("UNREACHABLE")
  await expect(range.getByRole("button")).toHaveCount(1) // no way in: Destroy alone
  await checkAll(ina, "a learner's failed Range")
  await shots(ina, "failed-range")

  // Back is where they were, from the Class as from the Assignment.
  await ina.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "Linux first steps" }).click()
  await expect(failed).toBeFocused()
  await nav(ina, "Teach", /^Classes/)
  await ina.getByRole("link", { name: /^Night shift/ }).click()
  await checkAll(ina, "a Class with a failed Range")
  await shots(ina, "failed-range-class")
  await table(/^Progress of/).getByRole("link", { name: /Failed.*open ana's Range/ }).click()

  await expect(heading("ana's Range")).toBeVisible()
  await ina.getByRole("button", { name: "Destroy" }).click()
  const ask = ina.getByRole("dialog", { name: "Destroy this Range?" })
  await expect(ask).toContainText("held by ana@example.com")
  await checkAll(ina, "destroy a learner's Range")
  await ask.getByRole("button", { name: "Destroy" }).click()
  await expect(ina.getByText("ana can launch again.")).toBeVisible({ timeout: 15_000 })
  await checkAll(ina, "a learner's Range that is gone")
  expect(await launch()).toBe(202)
})
