import { readFileSync } from "node:fs"
import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { app, test } from "./server"
import { nav, onAdminPage, page, person, post, shots } from "./staff"

// An Instructor brings a whole class in: a Class of their own, a list, the links, and a mistyped one taken back.

let ina: Page
onAdminPage(async () => {
  ina = await person("ina@example.com", { isInstructor: true })
  await person("free@example.com", {})
  await person("busy@example.com", {})
  const { id } = (await (await post("/api/classes", { name: "Day shift" })).json()) as { id: number }
  const people = (await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]
  await post(`/api/classes/${id}/learners`, { personId: people.find((p) => p.email === "busy@example.com")!.id, learns: true })
})

const main = (p: Page) => p.getByRole("main")
const button = (p: Page, name: string | RegExp) => main(p).getByRole("button", { name })
const CSV = `Name,Email,Manager
"Silva, Ana",ana@example.com,boss@example.com
Ben,ben@example.com,boss@example.com
Cy,cy@,boss@example.com
Dee,,boss@example.com
Eli,ely@example.com,boss@example.com
Free,free@example.com,boss@example.com
Busy,busy@example.com,boss@example.com
`

test("an Instructor makes a Class and invites its people from a CSV file, by keyboard", async () => {
  await ina.goto("/teach/classes")
  await button(ina, "New Class").first().click()
  await ina.getByLabel("Name").fill("Night shift")
  await ina.keyboard.press("Enter")
  await main(ina).getByRole("link", { name: /^Night shift/ }).click()
  await expect(ina.getByRole("heading", { level: 1, name: "Night shift" })).toBeVisible()
  // The Class is theirs to fill; its name and end are an Admin's.
  await expect(button(ina, "Change")).toHaveCount(0)
  await expect(button(ina, "Delete Class")).toHaveCount(0)
  await button(ina, "Invite people").click()
  await expect(ina.getByLabel("Emails")).toBeFocused()
  await expect(ina.getByLabel("Class", { exact: true }).locator("option:checked")).toHaveText("Night shift")
  await expect(ina.getByLabel("Class", { exact: true }).getByRole("option")).toHaveText(["No Class", "Night shift"])
  await ina.getByLabel("CSV file").setInputFiles({ name: "class.csv", mimeType: "text/csv", buffer: Buffer.from(CSV) })
  await expect(ina.getByLabel("Emails")).toHaveValue(CSV)
  await checkAll(ina, "the list to invite")
  await shots(ina, "invite-list")
  await button(ina, "Check the list").press("Enter")

  // What it would do is said first, and nothing is made.
  await expect(ina.getByRole("heading", { name: "Before anyone is invited" })).toBeFocused()
  await expect(main(ina).getByText("3 people will get an invite link, and 5 will join Night shift. Nothing is made yet.")).toBeVisible()
  await expect(ina.getByRole("list", { name: "Left out" }).getByRole("listitem")).toHaveText([/^Line 4, cy@: not an email address$/, /^Line 5, Dee,,boss@example\.com: no email address$/])
  const plan = ina.getByRole("region", { name: "People on the list" })
  await expect(plan.getByRole("row", { name: /^ana@example\.com/ })).toHaveText(/Now-ThenNight shift.*New\.\s*$/)
  await expect(plan.getByRole("row", { name: /^free@example\.com/ })).toHaveText(/Now-ThenNight shift.*Has an account\.\s*$/)
  await expect(plan.getByRole("row", { name: /^busy@example\.com/ })).toHaveText(/NowDay shiftThenDay shift, Night shift.*Has an account\.\s*$/)
  await expect(plan.getByRole("row", { name: /boss@/ })).toHaveCount(0)
  expect((await (await page.request.get("/api/people")).json()) as unknown[]).toHaveLength(4)
  await checkAll(ina, "what the list would do")
  await shots(ina, "invite-plan")

  await button(ina, "Invite 3 people").press("Enter")
  await expect(ina.getByRole("heading", { name: "3 invite links" })).toBeFocused()
  const link = ina.getByLabel("Invite link for ana@example.com")
  await expect(link).toHaveValue(/\/invite#\w+$/)
  await checkAll(ina, "the links")
  await shots(ina, "invite-links")
  const download = ina.waitForEvent("download")
  await button(ina, "Download as CSV").click()
  const saved = readFileSync(await (await download).path(), "utf8").trim().split("\r\n")
  expect(saved).toHaveLength(4)
  expect(saved[1]).toBe(`"ana@example.com","${await link.inputValue()}"`)
  const members = main(ina).getByRole("list", { name: "People in Night shift" })
  await expect(members.getByRole("listitem")).toHaveCount(6) // with the Instructor who made it

  const ctx = await ina.context().browser()!.newContext({ baseURL: app })
  const ana = await ctx.newPage()
  await ana.goto(await link.inputValue())
  await expect(ana.getByRole("heading", { level: 1, name: "Welcome to Guildhall" })).toBeVisible()
  await ctx.close()
  await button(ina, "Close").first().click()
  await expect(link).toHaveCount(0)
})

test("the same list again makes nobody twice, and new links are asked for", async () => {
  await button(ina, "Invite people").click()
  await ina.getByLabel("Emails").fill("ana@example.com\nben@example.com")
  await button(ina, "Check the list").click()
  await expect(main(ina).getByText("Nobody gets a link. Nothing is made yet.")).toBeVisible()
  await expect(button(ina, /^Invite \d/)).toHaveCount(0)
  await ina.getByRole("checkbox", { name: /^Make a new link for the 2 invited already/ }).check()
  await expect(button(ina, "Invite 2 people")).toBeVisible()
  await button(ina, "Change the list").click()
  await expect(ina.getByLabel("Emails")).toHaveValue("ana@example.com\nben@example.com")
  // Someone else's invite is not theirs to make a link for.
  await post("/api/invites", { list: "theirs@example.com" })
  await ina.getByLabel("Emails").fill("theirs@example.com")
  await button(ina, "Check the list").click()
  await expect(main(ina).getByRole("row", { name: /^theirs@example\.com/ })).toContainText("Invited already, and their link still works")
  await expect(ina.getByRole("checkbox")).toHaveCount(0)
  await button(ina, "Change the list").click()
  await button(ina, "Close").first().click()
})

test("an Instructor takes back a mistyped invite of theirs, and no other", async () => {
  await post("/api/invites", { list: "admins@example.com" })
  await nav(ina, "Teach", /^Classes/, /^Everyone/)
  const rows = main(ina).getByRole("region", { name: "People" })
  await expect(rows.getByRole("row", { name: /admins@example\.com/ })).toContainText("Invited")
  await expect(rows.getByRole("button", { name: "Take back the invite of admins@example.com" })).toHaveCount(0)
  await shots(ina, "everyone-invited")
  await rows.getByRole("button", { name: "Take back the invite of ely@example.com" }).click()
  await ina.getByRole("dialog").getByRole("button", { name: "Take back" }).click()
  await expect(main(ina).getByText(/^The invite of ely@example\.com is taken back/)).toBeVisible()
  await expect(rows.getByRole("row", { name: /ely@example\.com/ })).toHaveCount(0)
  await checkAll(ina, "Everyone, with an invite taken back")
})
