import { expect, type Locator, type Page } from "@playwright/test"
import { test, vmFilesURL } from "./server"
import { approvedSeed, onAdminPage, page, person, post, stands } from "./staff"

// What people do most, from the page they start on to the end. The presses each takes are printed, to see what a change
// does to them. What is typed is not counted.

onAdminPage(approvedSeed)

/** Does something, and prints in how many presses. */
async function takes(what: string, how: (press: (on: Locator) => Promise<void>, pick: (on: Locator, label: string) => Promise<void>) => Promise<void>) {
  let n = 0
  await how(async (on) => { await on.click(); n++ }, async (on, label) => { await on.selectOption({ label }); n++ })
  console.log(`${n} presses to ${what}`)
}
const main = (p: Page) => p.getByRole("main")
const menu = (p: Page, name: string) => p.getByRole("navigation", { name: "Main" }).getByRole("link", { name })

let ina: Page, learner: Page

test("an Instructor assigns a Course to a Class, from Teach or from the Class", async () => {
  ina = await person("ina@example.com", { isInstructor: true })
  const { id } = (await (await ina.request.post("/api/classes", { data: { name: "Night shift" } })).json()) as { id: number }
  await ina.goto("/teach")
  const win = ina.getByRole("dialog", { name: "New Assignment" })
  await takes("assign from Teach", async (press, pick) => {
    await press(main(ina).getByRole("link", { name: "New Assignment" }))
    await pick(win.getByLabel("Assign", { exact: true }), "Linux first steps")
    await press(win.getByRole("checkbox", { name: /Night shift/ }))
    await press(win.getByRole("button", { name: "Assign" }))
  })
  await expect(win).toBeHidden()

  await post("/api/invites", { list: "ben@example.com", classId: id })
  await ina.goto(`/teach/classes/${id}`)
  await takes("assign from the Class", async (press, pick) => {
    await press(main(ina).getByRole("button", { name: "Assign", exact: true }))
    await press(main(ina).getByRole("link", { name: "Course or Range design" }))
    await pick(win.getByLabel("Assign", { exact: true }), "Kali desktop")
    await expect(win.getByRole("checkbox", { name: /Night shift/ })).toBeChecked()
    await press(win.getByRole("button", { name: "Assign" }))
  })
  await expect(win).toBeHidden()
  await expect(ina.getByRole("heading", { level: 1, name: "Night shift" })).toBeVisible()

  // A Course's own page has it chosen already.
  await ina.goto("/teach/courses/linux-first-steps")
  await main(ina).getByRole("link", { name: "New Assignment" }).click()
  await expect(win.getByLabel("Assign", { exact: true })).toHaveValue("course:linux-first-steps")
  await win.getByRole("button", { name: "Cancel" }).click()
  await expect(ina.getByRole("heading", { level: 1, name: "Linux first steps" })).toBeVisible()
})

test("a learner joins a Class and starts its Course", async () => {
  const [{ id }] = (await (await page.request.get("/api/classes")).json()) as { id: number }[]
  const { people: [{ url }] } = (await (await post("/api/invites", { list: "lee@example.com", classId: id })).json()) as { people: { url: string }[] }
  learner = await (await page.context().browser()!.newContext()).newPage()
  await learner.goto(url)
  await learner.getByLabel("Password").fill("learner horse battery")
  await takes("join and start", async (press) => {
    await press(learner.getByRole("button", { name: "Set password" }))
    await press(main(learner).getByRole("link", { name: /^Start/ }))
  })
  await expect(learner.getByRole("heading", { level: 1, name: "Find your way around" })).toBeVisible()
})

test("a learner launches a Range and has its Checks graded", async () => {
  test.setTimeout(120_000)
  const checks = learner.getByRole("region", { name: "Checks" })
  await takes("launch and submit", async (press) => {
    await press(learner.getByRole("button", { name: "Launch Range" }))
    const open = learner.getByRole("button", { name: "Open in browser" })
    await expect(open).toBeEnabled({ timeout: 30_000 })
    const console = learner.waitForEvent("popup")
    await press(open)
    await (await console).close()
    await checks.getByLabel(/release codename/).fill("kali-rolling")
    await checks.getByLabel(/flag in \/root\/flag\.txt/).fill(await (await fetch(`${vmFilesURL}?path=/root/flag.txt`)).text())
    await press(checks.getByRole("button", { name: "Submit" }))
  })
  await expect(checks.getByRole("status").first()).toHaveText("Last Attempt: 30 of 40 points, not passed.", { timeout: 15_000 })
})

test("an Instructor sees who is stuck, and on what", async () => {
  await ina.goto("/teach")
  await takes("see who is stuck", async (press) => {
    await press(menu(ina, "Classes"))
    await press(main(ina).getByRole("link", { name: /^Night shift/ }))
    await press(main(ina).getByRole("link", { name: /lee@example.com's evidence in Linux first steps/ }))
  })
  await expect(main(ina)).toContainText("30 / 40 pts")
})

test("an Admin who works alone changes a Course and publishes it", async () => {
  await page.goto("/forge")
  const text = main(page).getByRole("textbox", { name: "Page" })
  await takes("change and publish", async (press) => {
    await press(menu(page, "Courses"))
    await press(main(page).getByRole("link", { name: /^Linux first steps/ }))
    await press(main(page).getByRole("button", { name: "Edit Course", exact: true }))
    await text.press("ControlOrMeta+End")
    await page.keyboard.type(" Ask when you are stuck.")
    await press(page.getByRole("button", { name: "Save", exact: true }))
    await press(stands().getByRole("button", { name: /^Publish/ }))
    const win = page.getByRole("dialog", { name: /^Publish / })
    await win.getByLabel("Why publish it without a passed test run").fill("One sentence more")
    await press(win.getByRole("button", { name: "Publish" }))
  })
  await expect(stands().getByText("Published", { exact: true })).toBeVisible()
  await ina.context().close()
  await learner.context().close()
})
