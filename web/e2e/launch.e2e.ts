import { execFileSync } from "node:child_process"
import { randomUUID } from "node:crypto"
import { createServer, type Server } from "node:http"
import type { AddressInfo } from "node:net"
import { mkdtempSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedCourse, onAdminPage, openPerson, page, post, publish } from "./staff"

// Another cmi5 LMS opens a Range Unit here. The LMS is this file's own small server: what it checks of cmi5 is
// proven in Go (lms_test.go) and against CATAPULT; this is what people see.

let lms: Server
let at = ""
const verbs: string[] = []
let url = "" // the exported package's one AU
let publisher = "" // and its ID there, which an LMS repeats in each launch (cmi5 9.6.2.3)
const actor = { objectType: "Agent", account: { homePage: "https://campus.example", name: "kim" } }

test.beforeAll(async () => {
  lms = createServer((req, res) => {
    const u = new URL(req.url!, at)
    const json = (v: unknown) => res.writeHead(200, { "Content-Type": "application/json" }).end(JSON.stringify(v))
    if (u.pathname.startsWith("/fetch/")) return json({ "auth-token": "dG9rZW4=" })
    if (u.pathname === "/back") return res.writeHead(200, { "Content-Type": "text/html" }).end("<title>Campus</title><h1>Welcome back</h1>")
    if (u.searchParams.get("stateId") === "LMS.LaunchData") {
      return json({
        contextTemplate: { registration: u.searchParams.get("registration"), contextActivities: { grouping: [{ id: publisher }] }, extensions: { "https://w3id.org/xapi/cmi5/context/extensions/sessionid": randomUUID() } },
        launchMode: "Normal", launchMethod: "OwnWindow", moveOn: "Passed", masteryScore: 1, returnURL: `${at}/back`,
      })
    }
    if (u.pathname === "/xapi/statements" && req.method === "PUT") {
      let b = ""
      req.on("data", (d) => (b += d)).on("end", () => { verbs.push((JSON.parse(b) as { verb: { id: string } }).verb.id.split("/").pop()!); res.writeHead(204).end() })
      return
    }
    res.writeHead(404).end()
  })
  await new Promise<void>((ok) => lms.listen(0, "127.0.0.1", ok))
  at = `http://127.0.0.1:${(lms.address() as AddressInfo).port}`
})
test.afterAll(() => new Promise((ok) => { lms.closeAllConnections(); lms.close(ok) }))

/** A picture at each width the design is looked at, only when asked for. */
async function shots(p: Page, name: string) {
  if (!process.env.GUILDHALL_SHOTS) return
  const was = p.viewportSize()!
  for (const width of [390, 1440, 2560]) {
    await p.setViewportSize({ width, height: 1000 })
    await p.screenshot({ path: `${process.env.GUILDHALL_SHOTS}/${name}-${width}.png` })
  }
  await p.setViewportSize(was)
}

let course: number
onAdminPage(async () => {
  await publish(page.request, "blueprints/kali-desktop", "E")
  course = await approvedCourse("first-flag")
})

const launchURL = () => `${url}?${new URLSearchParams({ endpoint: `${at}/xapi/`, fetch: `${at}/fetch/${randomUUID()}`, actor: JSON.stringify(actor), registration: "11111111-1111-4111-8111-111111111111", activityId: "https://campus.example/au" })}`

test("an Admin lets an LMS launch, and downloads a Course's package for it", async () => {
  await page.goto("/admin/settings/lms")
  await expect(page.getByText("No other LMS may launch here")).toBeVisible()
  await checkAll(page, "Other LMSs, none yet")
  await page.getByRole("button", { name: "Add an LMS" }).click()
  const form = page.getByRole("dialog", { name: "Add an LMS" })
  await form.getByLabel("Name").fill("Campus")
  await form.getByLabel("Address of its fetch URLs").fill(`${at}/fetch`)
  await form.getByLabel("Address of its record store").fill(`${at}/xapi`)
  await form.getByRole("button", { name: "Save" }).click()
  await expect(form.getByRole("alert")).toContainText("http is only for an LMS on a private network")
  await form.getByLabel("It is on a private network").check()
  await checkAll(page, "the form of an LMS")
  await shots(page, "lms-form")
  await form.getByRole("button", { name: "Save" }).click()
  await expect(page.getByRole("heading", { name: "Campus" })).toBeVisible()

  await page.goto("/teach/courses/first-flag")
  const [file] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: /For another LMS/ }).click()])
  expect(file.suggestedFilename()).toBe("first-flag-v1-lms.zip")
  const dir = mkdtempSync(`${tmpdir()}/guildhall-launch-`)
  await file.saveAs(`${dir}/p.zip`)
  const xml = execFileSync("unzip", ["-p", `${dir}/p.zip`, "cmi5.xml"]).toString()
  rmSync(dir, { recursive: true })
  url = /<url>([^<]+)<\/url>/.exec(xml)![1]
  publisher = /<au id="([^"]+)"/.exec(xml)![1]
  expect(url).toMatch(/\/launch\/[^/]+\/flag$/)
  expect(course).toBeGreaterThan(0)
})

test("a launch that is refused says why, to its learner and to the Admin", async () => {
  await page.goto(launchURL().replace("/flag?", "/other?"))
  await expect(page.getByRole("alert")).toContainText("Guildhall has no such Range Unit to launch")
  await page.goto("/admin/settings/lms")
  await expect(page.getByRole("list", { name: "Launches Guildhall refused:" })).toContainText("Guildhall has no such Range Unit to launch")
})

test("a launch asks before it signs an Admin out", async () => {
  await page.goto(launchURL())
  await expect(page.getByRole("heading", { name: "Capture it" })).toBeVisible()
  await expect(page.getByText("Campus sent you here")).toBeVisible()
  await page.getByRole("button", { name: "Open", exact: true }).click()
  await expect(page.getByRole("alert")).toContainText("admin@example.com is signed in")
  await expect(page.getByRole("button", { name: "Sign out and open" })).toBeVisible()
  await checkAll(page, "a launch over an Admin's login")
  await shots(page, "launch-asks")
  await page.goto("/")
  await expect(page).toHaveURL(/:\d+\/$/)
})

test("a learner from the LMS works in the one Range Unit, and goes back with the result", async ({ browser }) => {
  const kim: Page = await (await browser.newContext()).newPage()
  const denied: string[] = []
  kim.on("response", (r) => { if (r.status() === 403) denied.push(r.url()) })
  await kim.goto(launchURL())
  await kim.getByRole("button", { name: "Open", exact: true }).click()
  await expect(kim).toHaveURL(/\/courses\/first-flag\/flag$/)
  await expect(kim.getByText("Opened from Campus")).toBeVisible()
  await kim.getByRole("button", { name: "Launch Range" }).click()
  await expect(kim.getByRole("button", { name: "Open in browser" })).toBeEnabled({ timeout: 20_000 })
  await checkAll(kim, "a launched Range Unit")
  await shots(kim, "launched-unit")
  await kim.goto("/admin/people")
  await expect(kim).toHaveURL(/\/courses\/first-flag\/flag$/)

  await kim.getByLabel("The flag").fill("wrong")
  await kim.getByRole("button", { name: "Submit" }).click()
  await expect(kim.getByText("Last Attempt: 0 of 10 points, not passed.").first()).toBeVisible()
  await kim.getByRole("button", { name: "Finish and return" }).click()
  const ask = kim.getByRole("dialog", { name: "Finish and return?" })
  await expect(ask).toContainText("your best Submit as not passed")
  await checkAll(kim, "finishing a launch")
  await shots(kim, "launched-finish")
  await ask.getByRole("button", { name: "Cancel" }).click()
  await kim.getByLabel("The flag").fill("guildhall")
  await kim.getByRole("button", { name: "Submit" }).click()
  await expect(kim.getByText(/Passed on/).first()).toBeVisible()
  await kim.getByRole("button", { name: "Finish and return" }).click()
  await ask.getByRole("button", { name: "Finish and return" }).click()
  await expect(kim.getByRole("heading", { name: "Welcome back" })).toBeVisible()
  await expect.poll(() => verbs).toEqual(["initialized", "completed", "passed", "terminated"])

  // Back in Guildhall by hand, the launch is over.
  await kim.goto(new URL("/courses/first-flag/flag", url).href)
  await expect(kim.getByRole("heading", { name: "This launch has ended" })).toBeVisible()
  await expect(kim.getByRole("link", { name: "Back to Campus" })).toBeVisible()
  await checkAll(kim, "a launch that ended")
  await shots(kim, "launched-ended")
  expect(denied, "calls a launched page makes in vain").toEqual([])
  await kim.context().close()
})

test("staff see who came from the LMS, and what became of the result", async () => {
  await page.goto("/admin/settings/lms")
  await page.getByRole("button", { name: "Show launches of Campus" }).click()
  const list = page.getByRole("list", { name: "Launches of Campus" })
  await expect(list.getByRole("listitem")).toHaveCount(1)
  await expect(list).toContainText("Reported")
  await expect(list).toContainText("passed, 10 of 10")
  await checkAll(page, "Other LMSs")
  await shots(page, "lms")
  const kim = await openPerson(page, "kim")
  await expect(kim).toContainText("From Campus")
  await expect(kim.getByRole("combobox")).toHaveCount(0)
  await checkAll(page, "a person from another LMS")
  await shots(page, "people-lms")
})
