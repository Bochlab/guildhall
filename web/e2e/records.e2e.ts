import type { AuditEvent, AuditPage, PersonImpact } from "../src/api/types"
import { expect } from "@playwright/test"
import { readFileSync } from "node:fs"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedSeed, invitedLearner, nav, onAdminPage, openPerson, page, person, shots } from "./staff"

// What Guildhall keeps of people, as an Admin reads it: the audit, the exports, and erasing somebody.

onAdminPage(async () => {
  await approvedSeed()
  await invitedLearner()
  await (await person("author@example.com", { isAuthor: true })).context().close()
})

const LEARNER = "learner@example.com"

test("the audit is read a page at a time, and filtered", async () => {
  await nav(page, "Admin", /^Records/)
  await expect(page.getByRole("heading", { level: 1, name: "Audit" })).toBeVisible()
  const events = page.getByRole("region", { name: "Events" })
  await expect(events.getByRole("row").nth(1)).toBeVisible()
  await expect(page.getByText(/^It goes back to \d{4}-/)).toBeVisible()
  await checkAll(page, "the audit")
  await shots(page, "audit")

  const kind = page.getByRole("region", { name: "Kind" }), who = page.getByRole("region", { name: "Who" })
  await kind.getByRole("button", { name: /^People/ }).click()
  await who.getByRole("button", { name: /^admin@example\.com/ }).click()
  await expect(page).toHaveURL(/action=person&by=admin%40example\.com/)
  await expect(events.getByText(/^Person: /).first()).toBeVisible()
  await expect(events.getByText(/^(Forge|Sign-in|Settings)/)).toHaveCount(0)
  await page.getByLabel("To", { exact: true }).fill("2020-01-01T00:00")
  await page.getByLabel("To", { exact: true }).press("Enter")
  await expect(page.getByText("No event matches this filter")).toBeVisible()
  await checkAll(page, "the audit, nothing found")
  await shots(page, "audit-none")
  await page.getByRole("button", { name: "Clear", exact: true }).click()
  await expect(events.getByRole("row").nth(1)).toBeVisible()

  // Older pages, from answers made for it: the server's own are tested in Go.
  const event = (id: number) => ({ id, at: "2026-12-01T10:00:00Z", action: "settings.change", principal: "admin@example.com", target: "settings", outcome: "ok", correlation: "c", what: "Settings: change" }) satisfies AuditEvent
  await page.route("**/api/audit?*", (r) => {
    const older = new URL(r.request().url()).searchParams.get("before")
    return r.fulfill({ json: older ? { events: [{ ...event(1), action: "person.erase", target: "person:7", what: "Person: erase" }], next: 0, oldest: "2026-12-01T10:00:00Z" } satisfies AuditPage : { events: [event(3), event(2)], next: 2, oldest: "2026-12-01T10:00:00Z" } satisfies AuditPage })
  })
  await page.reload()
  await page.getByRole("button", { name: "Older" }).click()
  await expect(events.getByText("Person: erase")).toBeVisible()
  await expect(page.getByRole("button", { name: "Older" })).toHaveCount(0)
  await expect(page.getByText("This is the last page.")).toBeVisible()
  await page.getByRole("button", { name: "Newest" }).click()
  await expect(events.getByText("Settings: change").first()).toBeVisible()
  await page.unroute("**/api/audit?*")
})

test("a misspelled search finds who did it, and the chart narrows the time", async () => {
  await nav(page, "Admin", /^Records/)
  const events = page.getByRole("region", { name: "Events" }), chart = page.getByRole("slider", { name: "Events over time" })
  await page.getByLabel("Search the audit").fill("lerner acepted")
  await expect(page.getByText("It was taken for learner")).toBeVisible()
  await expect(page).toHaveURL(/q=lerner\+acepted/)
  const row = events.getByRole("row").filter({ hasText: LEARNER })
  await expect(row).toHaveCount(1)
  await expect(page.getByText("1 event", { exact: true })).toBeVisible()

  // The event opens in place, as it is kept.
  await row.getByRole("button", { name: "Person: accept invite" }).click()
  await expect(events.getByText("person.accept_invite")).toBeVisible()
  await expect(events.getByRole("region", { name: "Of the same request" })).toContainText("Nothing else that the audit keeps.")
  await checkAll(page, "an event of the audit")
  await shots(page, "audit-event")

  // The address leads to the same search.
  await page.reload()
  await expect(page.getByLabel("Search the audit")).toHaveValue("lerner acepted")
  await expect(row).toHaveCount(1)
  await page.getByRole("button", { name: "Clear", exact: true }).click()

  // The keyboard and the mouse both choose a time. The last bars hold what just happened.
  await expect(page).not.toHaveURL(/q=/)
  await chart.focus()
  await chart.press("End")
  await expect(chart).toHaveAttribute("aria-valuetext", /events?/)
  await chart.press("Shift+ArrowLeft")
  await chart.press("Enter")
  await expect(page).toHaveURL(/from=.*&to=/)
  await page.getByRole("button", { name: "All of it" }).click()
  await expect(page).not.toHaveURL(/from=/)
  const box = (await chart.boundingBox())!
  await page.mouse.move(box.x + 4, box.y + 40)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width - 2, box.y + 40, { steps: 5 })
  await page.mouse.up()
  await expect(page).toHaveURL(/from=.*&to=/)
  await expect(events.getByRole("row").nth(1)).toBeVisible()
  await page.getByRole("region", { name: "Result" }).getByRole("button", { name: /^Done/ }).click()
  await expect(page).toHaveURL(/outcome=ok/)
  await page.getByRole("button", { name: "Clear", exact: true }).click()
})

test("a long email address goes on after its @ on a desktop, and fits a phone", async () => {
  const long = "maximiliana.oberhauser@securityoperations.example.com"
  const event = { id: 9, at: "2026-12-01T10:00:00Z", action: "person.invite", principal: long, who: long, target: "person:7", to: `konstantin.${long}`, why: "This link was sent to somebody else before, so a new one was made for the people of the Night Watch and the old one ended.", outcome: "ok", correlation: "c", what: "Organization: invite somebody to a team and its Work Roles" } satisfies AuditEvent
  await page.route("**/api/audit?*", (r) => r.fulfill({ json: { events: [event], next: 0, oldest: "2026-12-01T10:00:00Z" } satisfies AuditPage }))
  await page.goto("/admin/audit")
  const events = page.getByRole("region", { name: "Events" }), size = page.viewportSize()!
  for (const [width, whole] of [[1440, true], [2560, true], [390, false]] as const) {
    await page.setViewportSize({ width, height: 900 })
    await expect(events.getByText("konstantin.")).toBeVisible()
    // The letters before and after each place where a line of the row ends between two letters.
    const broken = await events.getByRole("row").last().evaluate((row) => {
      const out: string[] = [], walk = document.createTreeWalker(row, NodeFilter.SHOW_TEXT), r = document.createRange()
      for (let n = walk.nextNode(); n; n = walk.nextNode()) {
        const s = n.textContent!
        const top = (i: number) => { r.setStart(n!, i); r.setEnd(n!, i + 1); return r.getBoundingClientRect().top }
        for (let i = 1; i < s.length; i++) if (/\w/.test(s[i - 1]) && /\w/.test(s[i]) && top(i) > top(i - 1) + 4) out.push(`${s.slice(0, i)}|${s.slice(i)}`)
      }
      return out
    })
    if (whole) expect(broken, `${width} pixels`).toEqual([])
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `${width} pixels`).toBeLessThanOrEqual(width)
  }
  await page.setViewportSize(size)
  await checkAll(page, "the audit with long addresses")
  await shots(page, "audit-addresses")
  await page.unroute("**/api/audit?*")
})

test("an export is made, listed and downloaded", async () => {
  await nav(page, "Admin", /^Records/)
  await page.getByRole("link", { name: "Exports" }).click()
  await expect(page.getByText("No export is kept now")).toBeVisible()
  await checkAll(page, "Exports with none")
  await page.getByRole("button", { name: "Make the export" }).click()
  await expect(page.getByRole("status").getByText(/^Ready to download|^No record matches/)).toBeVisible()
  const list = page.getByRole("region", { name: "Exports" })
  await expect(list.getByRole("cell", { name: "Everyone", exact: true })).toBeVisible()
  await page.getByLabel("What", { exact: true }).selectOption({ label: "Statements of one person" })
  await page.getByLabel("Person", { exact: true }).selectOption({ label: LEARNER })
  await page.getByRole("button", { name: "Make the export" }).click()
  const row = list.getByRole("row").filter({ hasText: LEARNER })
  await expect(row).toBeVisible()
  await checkAll(page, "Exports")
  await shots(page, "exports")
  const [file] = await Promise.all([page.waitForEvent("download"), row.getByRole("link", { name: /^Download/ }).click()])
  expect(file.suggestedFilename()).toMatch(/^guildhall-statements-\d+\.jsonl$/)
  const lines = readFileSync(await file.path(), "utf8").split("\n").filter(Boolean)
  await expect(row).toContainText(`${lines.length} record`)
  for (const l of lines) JSON.parse(l)
})

test("erasing a person says what goes and what stays, and asks for their email", async () => {
  const win = await openPerson(page, LEARNER)
  await expect(win.getByRole("button", { name: `Erase ${LEARNER}` })).toHaveCount(0)
  await win.getByRole("button", { name: `Disable ${LEARNER}` }).click()
  await win.getByRole("button", { name: `Erase ${LEARNER}` }).click()
  const ask = page.getByRole("dialog").last()
  await expect(ask).toHaveAccessibleName(`Erase ${LEARNER} for good?`)
  await expect(ask.getByRole("region", { name: "Stays" })).toContainText("Backups made before today still hold them")
  await expect(ask.getByRole("button", { name: "Erase", exact: true })).toBeDisabled()
  await checkAll(page, "erase a person")
  await shots(page, "erase-person")
  await ask.getByLabel(`Type ${LEARNER} to confirm`).fill(LEARNER)
  await ask.getByRole("button", { name: "Erase", exact: true }).click()
  await expect(ask).toBeHidden()
  await expect(async () => {
    await page.goto("/admin/people")
    await expect(page.getByRole("region", { name: "People" }).getByText("admin@example.com")).toBeVisible()
    await expect(page.getByText(LEARNER)).toHaveCount(0, { timeout: 500 })
  }).toPass()
  await page.goto("/admin/audit?action=person")
  await expect(page.getByText("Person: erase", { exact: true })).toBeVisible()
  await expect(page.getByText(LEARNER)).toHaveCount(0)
})

test("a person with something under way is not erased yet, and the window says why", async () => {
  await page.route("**/api/people/*/impact", (r) => r.fulfill({ json: { held: [], attempts: 0, examRecords: 0, reviews: 0, registrations: 0, launches: 0, actor: false, retained: false, revisions: 0, releases: 0, assignments: 0, signOffs: 0, eraseWaits: "this person still has a Range: destroy it first, and erase them once it is gone" } satisfies PersonImpact }))
  const win = await openPerson(page, "author@example.com")
  await win.getByRole("button", { name: "Disable author@example.com" }).click()
  await win.getByRole("button", { name: "Erase author@example.com" }).click()
  const ask = page.getByRole("dialog").last()
  await expect(ask.getByRole("status")).toContainText("This person still has a Range")
  await expect(ask.getByRole("button", { name: "Erase", exact: true })).toHaveCount(0)
  await checkAll(page, "erase a person with a Range")
  await page.unroute("**/api/people/*/impact")
})
