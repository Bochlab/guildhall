import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, onAdminPage, page, person, post, publish, shots } from "./staff"

// The example teams that an Owner adds to an empty Organization and removes again. That no record is lost is proved in
// internal/server/examples_test.go; here is what the Owner sees and presses.

let olive: Page
let org = 0
const main = () => olive.getByRole("main")
const box = () => olive.getByRole("dialog").last()

onAdminPage(async () => {
  for (const b of ["small-network", "linux-server"]) await publish(page.request, `blueprints/${b}`, "E")
  for (const c of ["network-basics", "linux-basics"]) await post(`/api/courses/${await approvedCourse(c)}/visibility`, { public: true })
  olive = await person("olive@example.com", {})
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  org = ((await (await post("/api/organizations", { name: "Harbor Security Operations", description: "", retired: false })).json()) as { id: number }).id
  await post(`/api/organizations/${org}/owners`, { personId: people.find((p) => p.email === "olive@example.com")!.id, owner: true })
})
test.afterAll(() => olive?.context().close())

test("an Owner fills an empty Organization with example teams", async () => {
  await olive.goto("/org")
  await expect(main().getByRole("link", { name: "Make your own teams" })).toBeVisible()
  await checkAll(olive, "the Home of an empty Organization")
  await shots(olive, "examples-home")
  await main().getByRole("link", { name: "Add examples" }).click()
  await expect(box().getByRole("checkbox")).toHaveCount(5)
  // Two Courses are Public, which is all that the Networking team trains with. The others say what they lack.
  await expect(box().getByText(/These Courses are not Public here yet: .*Windows basics/)).toBeVisible()
  await checkAll(olive, "adding example teams")
  await shots(olive, "examples-add")
  for (const name of [/^Blue Team/, /^SOC/]) await box().getByRole("checkbox", { name }).uncheck()
  await box().getByRole("button", { name: "Add 3 teams" }).click()
  await expect(box()).toHaveCount(0)
  const panel = main().getByRole("region", { name: "Example teams" })
  await expect(panel.getByRole("listitem")).toHaveText([/^Help Desk/, /^Networking Team/, /^Red Team/])
  await checkAll(olive, "Management with example teams")
  await shots(olive, "examples-manage")
  for (const [at, heading] of [["/org", "Harbor Security Operations"], ["/org/teams", "Teams"], ["/org/qualifications", "Qualifications"]]) {
    await olive.goto(at)
    await expect(olive.getByRole("heading", { level: 1, name: heading })).toBeVisible()
    await checkAll(olive, `${at} with example teams`)
    await shots(olive, `examples-${at.slice(1).replace("/", "-")}`)
  }
})

test("an Owner removes the examples that nobody changed or joined", async () => {
  const teams = ((await (await olive.request.get("/api/org")).json()) as { organizations: { id: number; name: string }[] }).organizations
  const red = teams.find((t) => t.name === "Red Team")!.id
  expect((await olive.request.post(`/api/org/${red}/roles`, { data: { name: "Report Writer", description: "", levelIds: [] } })).ok()).toBe(true)
  await olive.goto(`/org/manage?org=${org}`)
  const panel = main().getByRole("region", { name: "Example teams" })
  await expect(panel.getByRole("listitem").filter({ hasText: "Red Team" })).toContainText("Stays. It was changed here")
  await panel.getByRole("button", { name: "Remove examples" }).click()
  await expect(box()).toContainText("Help Desk and Networking Team go for good")
  await expect(box().getByRole("listitem")).toHaveText([/^Red Team/])
  await checkAll(olive, "removing example teams")
  await shots(olive, "examples-remove")
  await box().getByRole("button", { name: "Remove 2 teams" }).click()
  await expect(box()).toHaveCount(0)
  await expect(panel.getByRole("listitem")).toHaveText([/^Red Team/])
  await expect(panel.getByRole("button", { name: "Remove examples" })).toHaveCount(0)
})
