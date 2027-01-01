import { expect, request, type APIRequestContext, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { app, test } from "./server"
import { approvedCourse, approvedSeed, nav, onAdminPage, page, person, post, shots } from "./staff"

// The way through a Work Role, from asking for it to Certified, with its Skillbook changed on the way. What each may do is
// proved request by request in internal/server/skillbook_test.go; here is what they see and press.

type Line = { id: number; revision: number; section: string; text: string; scenarioId?: number; change?: string }
type Version = { id: number; revision: number; lines: Line[] }
type Way = { revision: number; versionId: number; items: { id: number; meaning: number; text: string; scenarioId?: number }[] }
let olive: Page, theo: Page, tara: Page, lena: Page
const id: Record<string, number> = {}
const main = (p: Page) => p.getByRole("main"), box = (p: Page) => p.getByRole("dialog").last()
const button = (p: Page, name: string | RegExp) => main(p).getByRole("button", { name })
const CREW: [string, string, string][] = [["amara", "Amara Diallo", "knight"], ["bruno", "Bruno Keller", "viking"], ["chen", "Chen Wei", "ninja"], ["dana", "Dana Price", "witch"], ["elif", "Elif Aydin", "elf-ranger"]]
const as: Record<string, APIRequestContext> = {}

/** One thing done through the API, which must work. */
async function does(api: APIRequestContext, path: string, data: object = {}) {
  const r = await api.post(path, { data })
  expect(r.ok(), `${path}: ${r.status()} ${await r.text()}`).toBe(true)
  return r
}
const read = async <T>(api: APIRequestContext, path: string) => (await (await api.get(path)).json()) as T
async function put(what: string, targetId: number, ids: number[]) {
  const seen = (await (await post(`/api/org/${id.org}/people`, { do: what, targetId, check: true, people: ids.map((x) => ({ id: x })) })).json()) as { id: number; seen: string }[]
  const done = (await (await post(`/api/org/${id.org}/people`, { do: what, targetId, people: seen.map((x) => ({ id: x.id, seen: x.seen })) })).json()) as { failed: boolean }[]
  expect(done.filter((x) => x.failed)).toEqual([])
}
const shown = async (role: number) => { const b = await read<{ preparing?: Version; published?: Version }>(theo.request, `/api/work-roles/${role}/skillbook`); return b.preparing ?? b.published ?? { id: 0, revision: 0, lines: [] } }
/** Theo changes the Skillbook. */
async function suggest(role: number, changes: object[], intro?: string) {
  const v = await shown(role)
  await does(theo.request, `/api/work-roles/${role}/skillbook/changes`, { versionId: v.id, revision: v.revision, intro, changes: changes.map((c) => ({ id: 0, revision: 0, section: "", text: "", scenarioId: 0, asks: false, removed: false, undo: false, reason: "It reads better.", ...c })) })
}
async function decides(p: Page, role: number, decision: string) {
  const v = await shown(role)
  await does(p.request, `/api/work-roles/${role}/skillbook/${decision}`, { versionId: v.id, revision: v.revision, reason: "" })
}
const wayOf = (role: number, who: number) => read<Way>(theo.request, `/api/work-roles/${role}/people/${who}/way`)
async function decide(p: Page, role: number, who: number, decision: string, reason = "") { await does(p.request, `/api/work-roles/${role}/people/${who}/${decision}`, { reason, revision: (await wayOf(role, who)).revision }) }
async function sign(role: number, who: number, from: number, to: number) {
  const w = await wayOf(role, who)
  await does(theo.request, `/api/work-roles/${role}/people/${who}/signatures`, { versionId: w.versionId, items: w.items.slice(from, to).map(({ id, meaning }) => ({ id, meaning })), note: "", simulationId: 0 })
}
async function goes(api: APIRequestContext, role: number, step: string) {
  const w = await read<Way>(api, `/api/learn/roles/${role}`)
  await does(api, `/api/learn/roles/${role}/${step}`, { reason: "", revision: w.revision, versionId: w.versionId })
}
const made = async (path: string, data: object) => ((await (await post(path, data)).json()) as { id: number }).id
const role = (name: string, description: string) => made(`/api/org/${id.org}/roles`, { name, description, levelIds: [] })

onAdminPage(async () => {
  await approvedSeed()
  await post(`/api/courses/${await approvedCourse("file-permissions")}/visibility`, { public: true })
  const draft = { title: "First week", courses: ["linux-first-steps", "file-permissions"] }
  id.path = await made("/api/forge/paths", { draft })
  await post("/api/forge/paths/publish", { id: id.path, revision: 1, draft })
  const { blueprintId } = (await read<{ blueprintId: number; target: string }[]>(page.request, "/api/forge/scenarios/choices")).find((c) => /Kali desktop/i.test(c.target))!
  id.scenario = await made("/api/forge/scenarios", { name: "Suspicious login", description: "Find out who signed in, and from where.", blueprintId })
  olive = await person("olive@example.com", {})
  theo = await person("theo@example.com", {})
  tara = await person("tara@example.com", {})
  lena = await person("lena@example.com", {})
  const { people: links } = (await (await post("/api/invites", { list: CREW.map(([e]) => `${e}@example.com`).join("\n") })).json()) as { people: { url: string; email: string }[] }
  for (const [email, , avatar] of CREW) {
    as[email] = await request.newContext({ baseURL: app })
    await does(as[email], "/api/invite/accept", { token: links.find((x) => x.email.startsWith(email))!.url.split("#")[1], password: "learner horse battery" })
    await does(as[email], "/api/me/avatar", { avatar })
  }
  for (const p of await read<{ id: number; email: string }[]>(page.request, "/api/people")) id[p.email.split("@")[0]] = p.id
  for (const [email, name] of [...CREW, ["olive", "Olive Hart"], ["theo", "Theo Marsh"], ["tara", "Tara Quinn"], ["lena", "Lena Fischer"]]) await post(`/api/people/${id[email]}/name`, { name })
  id.org = await made("/api/organizations", { name: "Harbor Security Operations", description: "Watches the harbor's networks", retired: false })
  await post(`/api/organizations/${id.org}/owners`, { personId: id.olive, owner: true })
  await post(`/api/org/${id.org}/invites`, { list: [...CREW.map(([e]) => e), "theo", "tara", "lena"].map((e) => `${e}@example.com`).join("\n") })
  id.cyber = await made(`/api/org/${id.org}/teams`, { name: "Cybersecurity", description: "", retired: false })
  id.night = await made(`/api/org/${id.cyber}/teams`, { name: "Night Watch", description: "", retired: false })
  id.day = await made(`/api/org/${id.cyber}/teams`, { name: "Day Watch", description: "", retired: false })
  await put("join", id.night, [id.lena, id.amara, id.bruno])
  await put("join", id.day, [id.chen, id.dana, id.elif])
  const { levels } = (await read<{ organizations: { id: number; levels: { id: number }[] }[] }>(page.request, "/api/org")).organizations.find((o) => o.id === id.org)!
  id.host = await made(`/api/org/${id.org}/roles`, { name: "Host Analyst", description: "Reads what happens on a computer, and finds an intruder there.", levelIds: [levels[0].id] })
  for (const who of [id.theo, id.tara]) await post(`/api/work-roles/${id.host}/trainers`, { personId: who, trains: true })
})
test.afterAll(async () => { for (const p of [olive, theo, tara, lena]) await p?.context().close(); for (const a of Object.values(as)) await a.dispose() })

const bookOf = (r = id.host) => `/org/qualifications/${r}/skillbook`, wayOfLena = () => `/org/qualifications/${id.host}/people/${id.lena}`

test("an Owner chooses the training, and a trainer writes the Skillbook, which another one approves", async () => {
  await olive.goto("/org/readiness")
  await expect(main(olive).getByText("Nothing to count yet")).toBeVisible()
  await shots(olive, "readiness-empty")
  await olive.goto(`/org/qualifications/${id.host}`)
  await expect(main(olive).getByText("nobody becomes Qualified by themself", { exact: false })).toBeVisible()
  await shots(olive, "way-empty")
  await button(olive, "Add training").click()
  await box(olive).getByLabel("Path", { exact: true }).selectOption({ label: "First week" })
  await box(olive).getByLabel("Suspicious login").check()
  await checkAll(olive, "choosing the training")
  await shots(olive, "way-choose")
  await box(olive).getByRole("button", { name: "Save" }).click()
  await expect(main(olive).getByRole("list", { name: "The training" }).getByRole("listitem")).toHaveCount(3)

  await theo.goto(`/org/qualifications/${id.host}`)
  await expect(button(theo, "Change the training")).toHaveCount(0) // an Owner's
  await main(theo).getByRole("link", { name: "New Skillbook" }).click()
  await expect(main(theo).getByText("No Skillbook yet")).toBeVisible()
  await checkAll(theo, "no Skillbook yet")
  await shots(theo, "book-empty")
  await button(theo, "Write the first line item").click()
  await box(theo).getByRole("button", { name: "Markdown" }).click()
  await box(theo).getByRole("textbox", { name: "What they show" }).fill("List the **running processes** of a Linux host, and name three that belong there.")
  await box(theo).getByLabel("Section").fill("Seeing what is there")
  await checkAll(theo, "a new line item")
  await shots(theo, "book-line")
  await box(theo).getByRole("button", { name: "Save" }).click()
  await expect(main(theo).getByRole("region", { name: "Seeing what is there" })).toContainText("running processes")
  await suggest(id.host, [
    { section: "Seeing what is there", text: "Show who is signed in, and since when." },
    { section: "Seeing what is there", text: "Read the sign-in log of one day, and say what is unusual in it:\n\n- a time nobody works\n- an address nobody knows" },
    { section: "Finding an intruder", scenarioId: id.scenario, text: "They name the account that was used, and how they know." },
    { section: "Finding an intruder", text: "Write down what you found so that the next shift can go on with it." },
  ], "Work through it in any order. Show each item **on the job**, to a trainer who did not help with it.")
  await theo.reload()
  await expect(main(theo).getByRole("region", { name: "Finding an intruder" }).getByRole("listitem")).toHaveCount(2)
  await expect(button(theo, "Approve and publish")).toHaveCount(0)
  await button(theo, "Send for approval").click()
  await expect(main(theo).getByText("Waits for approval").first()).toBeVisible()
  await expect(button(theo, "Approve and publish")).toHaveCount(0) // they wrote it
  await checkAll(theo, "a Skillbook being prepared")
  await shots(theo, "book-review-own")

  // Another trainer finds it among what waits, and approves it.
  await tara.goto("/")
  await nav(tara, "Org", /^Requests/)
  await expect(main(tara).getByText("Theo Marsh").first()).toBeVisible()
  await checkAll(tara, "a Skillbook that waits")
  await shots(tara, "requests-book")
  await main(tara).getByRole("link", { name: /Look and approve/ }).click()
  await button(tara, "Approve and publish").click()
  await checkAll(tara, "publishing a Skillbook")
  await box(tara).getByRole("button", { name: "Publish" }).click()
  await expect(main(tara).getByText("Waits for approval")).toHaveCount(0)
  await shots(tara, "book-first")
  await lena.goto(bookOf())
  await expect(main(lena).getByText("running processes")).toBeVisible()
  await expect(button(lena, /Add|Change/)).toHaveCount(0)
  await shots(lena, "book-member")
})

test("a learner asks, trains and asks for the Skillbook early, and a trainer signs several items at once", async () => {
  await lena.goto("/qualifications")
  await main(lena).getByRole("link", { name: "Host Analyst" }).click()
  await expect(main(lena).getByText("This is what somebody with it can show.")).toBeVisible()
  await checkAll(lena, "a Work Role to ask for")
  await shots(lena, "learn-open")
  await button(lena, "Ask for it").click()
  await box(lena).getByLabel(/Why you/).fill("I want to work the night shift alone.")
  await box(lena).getByRole("button", { name: "Ask for it" }).click()
  await expect(main(lena).getByText("You asked for it.", { exact: false })).toBeVisible()
  await shots(lena, "learn-asked")
  await theo.goto(wayOfLena())
  await expect(main(theo).getByText("Lena Fischer asks for it")).toBeVisible()
  await button(theo, "Approve").click()
  await expect(main(lena).getByText("Next: Linux first steps")).toBeVisible()
  await checkAll(lena, "the training of a Work Role")
  await shots(lena, "learn-training")
  await button(lena, "Path").click()
  await shots(lena, "learn-training-path")
  await button(lena, "Ask for it early").click()
  await expect(box(lena)).toContainText("3 steps of the training")
  await box(lena).getByRole("button", { name: "Ask for the Skillbook" }).click()
  await expect(main(theo).getByText("Still to do of the training: 3 steps", { exact: false })).toBeVisible()
  await shots(theo, "way-asks-book")
  await button(theo, "Open their Skillbook").click()
  await expect(main(theo).getByRole("checkbox", { name: /They showed/ })).toHaveCount(4)

  // Signed on a phone, beside the person.
  await theo.setViewportSize({ width: 390, height: 844 })
  for (const n of [1, 2, 3]) await main(theo).getByRole("checkbox", { name: `They showed ${n}` }).check()
  await theo.getByLabel("A note, if it needs one").fill("Shown on the night shift.")
  await checkAll(theo, "signing several line items")
  if (process.env.GUILDHALL_SHOTS) await theo.screenshot({ path: `${process.env.GUILDHALL_SHOTS}/way-sign-phone.png` })
  await shots(theo, "way-sign")
  await button(theo, "Sign all 3").click()
  await expect(main(theo).getByText("3 line items signed.")).toBeVisible()
  await theo.setViewportSize({ width: 1280, height: 720 })
  await expect(main(lena).getByText("3 of 5 signed. Show each", { exact: false })).toBeVisible()
  // One was too early, and is taken back with a reason that the learner reads.
  await button(theo, "Withdraw the signature of 2").click()
  await box(theo).getByLabel(/Why|Reason/).fill("That was another host.")
  await box(theo).getByRole("button", { name: "Withdraw" }).click()
  await expect(main(lena).getByText("That was another host.", { exact: false })).toBeVisible()
  await expect(main(theo).getByText("2 of 5 signed.", { exact: false })).toBeVisible()
  await checkAll(lena, "a Skillbook of one's own")
  await shots(lena, "learn-signing")
  await shots(theo, "way-signing")
})

test("a trainer signs a Simulation from its run, and approves it", async () => {
  test.setTimeout(120_000)
  const run = ((await (await does(theo.request, "/api/teach/simulations", { name: "Night practice", scenarioId: id.scenario, startsAt: new Date(Date.now() + 3600_000).toISOString(), people: [id.lena], who: { by: "role", roleId: id.host } })).json()) as { id: number }).id
  await does(theo.request, `/api/teach/simulations/${run}/launch`)
  await theo.goto(`/teach/simulations?id=${run}`)
  await expect(theo.getByText("1 of 1 ready")).toBeVisible({ timeout: 40_000 })
  await expect(button(theo, /^Approve what Lena Fischer did/)).toBeVisible()
  await checkAll(theo, "a run to approve and sign")
  await shots(theo, "teach-approve")
  await button(theo, /^Approve what Lena Fischer did/).click()
  await expect(button(theo, /Take it back/)).toBeVisible()
  await button(theo, "Sign it for Lena Fischer").click()
  await expect(main(theo).getByText("Signed", { exact: true })).toBeVisible()
  await shots(theo, "teach-approved")
  await expect(main(lena).getByText("3 of 5 signed.", { exact: false })).toBeVisible()
  await expect(main(lena).getByRole("link", { name: "Night practice" }).first()).toBeVisible()
  await does(theo.request, `/api/teach/simulations/${run}/end`)
})

test("a new version keeps each signature whose meaning is the same", async () => {
  await theo.goto(bookOf())
  const line = (p: Page, text: string) => main(p).getByRole("listitem").filter({ hasText: text })
  await line(theo, "running processes").getByRole("button", { name: /Change/ }).click()
  await box(theo).getByRole("button", { name: "Markdown" }).click()
  await box(theo).getByRole("textbox", { name: "What they show" }).fill("List the **running processes** of a Linux host, and name three that belong to it.")
  await expect(box(theo).getByRole("button", { name: "Put it into version 2" })).toBeDisabled() // neither the reason nor what it means
  await box(theo).getByRole("radio", { name: /Only the words change/ }).check()
  await box(theo).getByLabel("Why", { exact: true }).fill("Nobody read \"belong there\" the same way.")
  await checkAll(theo, "changing a line item")
  await shots(theo, "book-change")
  await box(theo).getByRole("button", { name: "Put it into version 2" }).click()
  await expect(box(theo)).toHaveCount(0)
  await line(theo, "Read the sign-in log").getByRole("button", { name: /Change/ }).click()
  await box(theo).getByRole("button", { name: "Markdown" }).click()
  await box(theo).getByRole("textbox", { name: "What they show" }).fill("Read the sign-in log of one week, and say what is unusual in it.")
  await box(theo).getByRole("radio", { name: /It asks for something else/ }).check()
  await box(theo).getByLabel("Why", { exact: true }).fill("One day shows no habit.")
  await box(theo).getByRole("button", { name: "Put it into version 2" }).click()
  await expect(box(theo)).toHaveCount(0)
  await suggest(id.host, [{ section: "Finding an intruder", text: "Say whom you call, and when.", reason: "The night shift asked for it." }])
  await theo.reload()
  await button(theo, "Send for approval").click()
  await expect(button(theo, "Approve and publish")).toHaveCount(0)
  await olive.goto(bookOf())
  const aside = olive.getByRole("complementary", { name: "Version 2" })
  await expect(aside).toContainText("1 person is partway and needs 2 new signatures")
  await checkAll(olive, "approving a new version")
  await shots(olive, "book-approve")
  await aside.getByRole("button", { name: "Approve and publish" }).click()
  await shots(olive, "book-publish")
  await box(olive).getByRole("button", { name: "Publish" }).click()
  await expect(main(olive).getByRole("navigation", { name: "Versions" }).getByRole("link")).toHaveCount(2)
  await main(olive).getByRole("link", { name: /Version 1/ }).click()
  await expect(main(olive).getByText("as it was published", { exact: false })).toBeVisible()
  await shots(olive, "book-old")
  // Three were signed: one only reads better now, one asks for something else, and the run stays.
  await expect(main(lena).getByText("2 of 6 signed.", { exact: false })).toBeVisible()
  await expect(main(lena).getByText("It asks for something else now: show it again")).toBeVisible()
  await shots(lena, "learn-changed")
})

test("everything signed, the learner submits, and an Owner sends it back once and then certifies", async () => {
  await theo.goto(wayOfLena())
  await expect(main(theo).getByRole("checkbox", { name: /They showed/ })).toHaveCount(4)
  for (const c of await main(theo).getByRole("checkbox", { name: /They showed/ }).all()) await c.check()
  await button(theo, "Sign all 4").click()
  await expect(main(theo).getByText("6 of 6 signed.", { exact: false })).toBeVisible()
  await lena.goto("/")
  await expect(main(lena).getByRole("link", { name: /^Submit it ?: Host Analyst, Basic/ })).toBeVisible()
  await checkAll(lena, "Home with a Skillbook to submit")
  await shots(lena, "home-submit")
  await main(lena).getByRole("link", { name: /^Submit it ?: Host Analyst, Basic/ }).click()
  await button(lena, "Submit for certification").click()
  await box(lena).getByRole("button", { name: "Submit" }).click()
  await expect(main(lena).getByText("An Owner of Harbor Security Operations has it")).toBeVisible()
  await expect(button(theo, "Certify")).toHaveCount(0) // an Owner's
  await olive.goto("/org/manage")
  await shots(olive, "manage-certify")
  await main(olive).getByRole("link", { name: /Look and certify/ }).click()
  await expect(main(olive).getByText("Certify Lena Fischer?")).toBeVisible()
  await checkAll(olive, "certifying")
  await shots(olive, "way-certify")
  await button(olive, "Send back").click()
  await box(olive).getByLabel(/Why|Reason/).fill("Show the week's log to Tara as well.")
  await box(olive).getByRole("button", { name: "Send back" }).click()
  await expect(main(lena).getByText("Show the week's log to Tara as well.", { exact: false }).first()).toBeVisible()
  await shots(lena, "learn-returned")
  await button(lena, "Submit for certification").click()
  await box(lena).getByRole("button", { name: "Submit" }).click()
  await button(olive, "Certify").click()
  await box(olive).getByRole("button", { name: "Certify" }).click()
  await expect(main(lena).getByText("You are certified")).toBeVisible()
  await checkAll(lena, "certified")
  await shots(lena, "learn-certified")
  await expect(button(theo, /Withdraw/)).toHaveCount(0) // for good
  await shots(olive, "way-certified")
})

test("Readiness says what each team has and needs, and an Owner reads who is how far", async () => {
  await put("assign", id.host, [id.amara, id.bruno, id.chen, id.dana, id.elif])
  await decide(olive, id.host, id.bruno, "qualify", "Did it at the last employer.")
  for (const [who, signed] of [["chen", 2], ["dana", 6], ["elif", 6]] as const) {
    await goes(as[who], id.host, "ask-skillbook")
    await decide(theo, id.host, id[who], "open-skillbook")
    const w = await wayOf(id.host, id[who]), texts = w.items.filter((x) => !x.scenarioId)
    await does(theo.request, `/api/work-roles/${id.host}/people/${id[who]}/signatures`, { versionId: w.versionId, items: texts.slice(0, signed).map(({ id, meaning }) => ({ id, meaning })), note: "", simulationId: 0 })
  }
  await olive.goto("/org/readiness")
  // As cards at first. One opens its teams, with who is in them.
  const view = (p: Page, name: string) => main(p).getByRole("group", { name: "Show as" }).getByRole("button", { name, exact: true })
  await expect(view(olive, "Cards")).toHaveAttribute("aria-pressed", "true")
  const card = main(olive).getByRole("list", { name: "Qualifications" }).getByRole("button", { name: /^Host Analyst/ }), night = olive.getByRole("dialog").getByRole("region", { name: "Host Analyst, Basic in Night Watch" })
  await card.click()
  await expect(night.getByRole("list", { name: "Who is in it" })).toContainText("Lena FischerCertified")
  await night.getByRole("button", { name: /Change/ }).click()
  await box(olive).getByLabel("People").fill("3")
  await checkAll(olive, "setting what a team needs")
  await shots(olive, "readiness-target")
  await box(olive).getByRole("button", { name: "Save" }).click()
  await expect(night).toContainText("1 of 3 ready, 2 on the way")
  await does(olive.request, `/api/org/${id.day}/targets`, { roleId: id.host, needs: 5, was: 0 })
  await expect(olive.getByRole("dialog").getByRole("region", { name: "Host Analyst, Basic in Day Watch" })).toContainText("2 nobody yet")
  await checkAll(olive, "a qualification of Readiness")
  await shots(olive, "readiness-card")
  await olive.getByRole("dialog").getByRole("button", { name: "Close" }).click()
  await expect(card.getByRole("img")).toHaveAccessibleName("Host Analyst, Basic: 1 of 8 ready, 5 on the way, 2 nobody yet")
  await checkAll(olive, "Readiness as cards")
  await shots(olive, "readiness-cards")
  // As a board: every team beside every qualification, and a cell opens below it.
  await view(olive, "Board").click()
  await main(olive).getByRole("table").first().getByRole("button", { name: /^.*Host Analyst, Basic, Night Watch/ }).click()
  await expect(main(olive).getByRole("region", { name: "Host Analyst, Basic in Night Watch" })).toContainText("Lena Fischer")
  await checkAll(olive, "Readiness as a board")
  await shots(olive, "readiness-board")
  // As the drawing of the teams, which stays the choice when somebody comes back.
  await view(olive, "Team map").click()
  await main(olive).getByRole("group", { name: "Teams of Harbor Security Operations" }).getByRole("button", { name: /^.*Day Watch/ }).click()
  await expect(main(olive).getByRole("region", { name: "Day Watch", exact: true })).toContainText("2 nobody yet")
  await checkAll(olive, "Readiness as a map")
  await shots(olive, "readiness-map")
  await olive.reload()
  await expect(view(olive, "Team map")).toHaveAttribute("aria-pressed", "true")
  await expect(main(olive).getByRole("group", { name: "Teams of Harbor Security Operations" })).toBeVisible()
  await main(olive).getByLabel("Stage").selectOption("signing")
  await expect(main(olive).getByRole("region", { name: "Who is how far" }).last().getByRole("row").filter({ hasText: "@example.com" })).toHaveCount(3)
  const file = olive.waitForEvent("download")
  await main(olive).getByRole("link", { name: "Export" }).click()
  expect((await file).suggestedFilename()).toMatch(/\.csv$/)
  await olive.goto(`/org/qualifications/${id.host}`)
  await expect(main(olive).getByText("3 people are partway.", { exact: false })).toBeVisible()
  await checkAll(olive, "a Work Role with its way")
  await shots(olive, "way-filled")
  await main(olive).getByRole("region", { name: "Training" }).getByRole("button", { name: /^Path$|Drawing|^Map$/ }).click()
  await shots(olive, "way-filled-path")
  await lena.goto("/org/readiness")
  await button(lena, /^Host Analyst/).first().click()
  const day = lena.getByRole("dialog").getByRole("region", { name: "Host Analyst, Basic in Day Watch" })
  await expect(day).toContainText("2 nobody yet")
  await expect(day.getByRole("list", { name: "Who is in it" })).toHaveCount(0)
  await expect(lena.getByRole("dialog").getByRole("button", { name: /Change|Set|Give/ })).toHaveCount(0)
  await lena.getByRole("dialog").getByRole("button", { name: "Close" }).click()
  await expect(main(lena).getByText("Who is how far")).toHaveCount(0) // names are the Owners'
  await expect(button(lena, /Change/)).toHaveCount(0)
  await shots(lena, "readiness-member")
})

test("a learner with a Work Role in every state sees what is next", async () => {
  const names: [string, string][] = [["Network Analyst", "Reads traffic, and says what is normal."], ["Malware Analyst", "Takes a program apart, and says what it does."], ["Threat Hunter", "Looks for what no alarm told."], ["Incident Handler", "Leads the answer to an attack from the first call to the report."], ["Log Engineer", "Brings every log to one place."], ["Forensic Analyst", "Keeps what was found so that it holds."], ["Cloud Analyst", "Watches what runs at a provider."]]
  const r: number[] = []
  for (const [name, says] of names) r.push(await role(name, says))
  await put("assign", r[0], [id.lena])
  for (const x of r.slice(1, 6)) await put("assign", x, [id.lena])
  for (const x of r.slice(0, 6)) {
    await post(`/api/work-roles/${x}/trainers`, { personId: id.theo, trains: true })
    if (x === r[4]) continue // one that asks for nothing
    const { revision } = await read<{ revision: number }>(olive.request, `/api/work-roles/${x}`)
    await does(olive.request, `/api/work-roles/${x}/pipeline`, { pathId: id.path, scenarioIds: [], buildsOn: 0, revision })
    await suggest(x, [1, 2, 3].map((n) => ({ section: "On the job", text: `Show the ${["first", "second", "third"][n - 1]} thing it takes.` })))
    await decides(theo, x, "send")
    await decides(olive, x, "publish")
  }
  for (const x of [r[1], r[2], r[3]]) {
    await goes(lena.request, x, "ask-skillbook")
    await decide(theo, x, id.lena, "open-skillbook")
    await sign(x, id.lena, 0, x === r[1] ? 1 : 3)
  }
  for (const x of [r[2], r[3]]) await goes(lena.request, x, "submit")
  await decide(olive, r[3], id.lena, "return", "Tell us more about the second one.")
  await decide(theo, r[5], id.lena, "qualify", "Did it before.")
  await does(lena.request, `/api/learn/roles/${r[6]}/ask`, { reason: "", revision: 0 })
  await lena.goto("/qualifications")
  const yours = main(lena).getByRole("region", { name: /Yours/ })
  await expect(yours.getByRole("listitem")).toHaveCount(7)
  for (const [name, word] of [["Host Analyst", "Certified"], ["Network Analyst", "In training"], ["Malware Analyst", "Skillbook open"], ["Threat Hunter", "With an Owner"], ["Incident Handler", "Sent back"], ["Log Engineer", "Has it"], ["Forensic Analyst", "Qualified"]]) await expect(yours.getByRole("listitem").filter({ hasText: name })).toContainText(word)
  await expect(yours.getByRole("listitem").first()).toContainText("read what is missing") // what is to do comes first
  await checkAll(lena, "a learner with seven Work Roles")
  await shots(lena, "learn-seven")
  await lena.goto("/")
  await expect(main(lena).getByRole("link", { name: /^See what is missing ?: Incident Handler/ })).toBeVisible()
  await shots(lena, "home-returned")
  // Nobody else reads any of it.
  const other = (await as.amara.get(`/api/learn/roles/${r[3]}`)).text()
  expect(await other).not.toContain("Tell us more")
  const way = await as.amara.get(`/api/work-roles/${r[3]}/people/${id.lena}/way`)
  expect(way.status()).toBe(403)
})

test("a name opens a short profile, which tells a colleague less than an Owner", async () => {
  const path = `/org/qualifications/${id.host}`, badge = (p: Page) => main(p).getByRole("region", { name: /^Work Roles/ }).getByText("Skillbook open")
  await lena.goto(path)
  await main(lena).getByRole("link", { name: "Chen Wei" }).click()
  await expect(lena).toHaveURL(new RegExp(`/org/people/${id.chen}$`))
  await expect(main(lena).getByRole("heading", { level: 1, name: "Chen Wei" })).toBeVisible()
  await expect(main(lena).getByRole("region", { name: "Teams" })).toContainText("Day Watch")
  await expect(main(lena).getByRole("region", { name: /^Work Roles/ }).getByRole("link", { name: "Host Analyst" })).toHaveAttribute("href", path)
  await expect(badge(lena)).toHaveCount(0)
  await checkAll(lena, "a colleague's profile")
  await shots(lena, "profile-colleague")
  await lena.goBack()
  await expect(main(lena).getByRole("link", { name: "Chen Wei" })).toBeVisible()
  await lena.goto(`/org/people/${id.lena}`)
  await expect(main(lena).getByText("Everybody in the Organization sees", { exact: false })).toBeVisible()
  await shots(lena, "profile-own")
  await olive.goto(`/org/people/${id.chen}`)
  await expect(main(olive).getByRole("region", { name: /^Qualifications/ }).getByText("Skillbook open")).toBeVisible()
  await checkAll(olive, "a profile for an Owner")
  await shots(olive, "profile-owner")
  await olive.goto("/org/people/999999")
  await expect(main(olive).getByText("Nobody here has this profile")).toBeVisible()
  await shots(olive, "profile-none")
})

test("what was decided lately reads day by day, and the same about several people is one line", async () => {
  await olive.goto("/org/manage")
  const lately = main(olive).getByRole("region", { name: "Lately" })
  await expect(lately.getByRole("heading", { name: "Today" })).toBeVisible()
  await shots(olive, "manage")
  await button(olive, /^Show \d+ more$/).click()
  await expect(lately.getByRole("listitem").filter({ hasText: "Elif Aydin, Dana Price, Chen Wei, Bruno Keller and Amara Diallo are in Host Analyst" })).toContainText("put there by")
  await expect(lately.getByRole("listitem").filter({ hasText: "Elif Aydin, Dana Price, Chen Wei and Lena Fischer asked for the Skillbook of Host Analyst" })).toHaveCount(1)
  await checkAll(olive, "Management with what was decided")
  await shots(olive, "manage-lately")
})
