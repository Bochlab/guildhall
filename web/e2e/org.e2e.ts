import { expect, request, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { app, test } from "./server"
import { nav, onAdminPage, page, person, post, shots } from "./staff"

// An Organization in use: an Admin makes it, its Owner fills it, a learner asks for a Work Role and a trainer answers.
// What each may reach is proved request by request in internal/server/org_test.go; here is what they see and press.

type Named = { id: number; email: string }
let olive: Page, lena: Page, theo: Page
const id: Record<string, number> = {}
const made = async (path: string, data: object) => ((await (await post(path, data)).json()) as { id: number }).id
const people = async () => Object.fromEntries(((await (await page.request.get("/api/people")).json()) as Named[]).map((p) => [p.email.split("@")[0], p.id]))
const main = (p: Page) => p.getByRole("main")
const button = (p: Page, name: string | RegExp) => main(p).getByRole("button", { name })
/** Goes to a page of a site, and waits until it is the one on the screen. */
async function to(p: Page, site: "Learn" | "Org", name: string) {
  await nav(p, site, new RegExp(`^${name}`))
  if (name === "Home") await expect(p.getByRole("heading", { level: 1, name: "Harbor Security Operations" })).toBeVisible()
  else await expect(p.getByRole("heading", { level: 1, name, exact: true })).toBeVisible()
}
/** Opens a page of Management, by its tab. */
async function manage(p: Page, name: "Overview" | "People" | "Teams") {
  await nav(p, "Org", /^Management/, new RegExp(`^${name}`))
  await expect(p.getByRole("heading", { level: 1, name: name === "Overview" ? "Management" : name, exact: true })).toBeVisible()
}
const box = (p: Page) => p.getByRole("dialog").last()

/** Does one thing to several people as the Admin, on what the check showed. */
async function change(org: number, what: string, targetId: number, ids: number[]) {
  const path = `/api/org/${org}/people`
  const seen = (await (await post(path, { do: what, targetId, check: true, people: ids.map((id) => ({ id })) })).json()) as { id: number; seen: string }[]
  const done = (await (await post(path, { do: what, targetId, people: seen.map(({ id, seen }) => ({ id, seen })) })).json()) as { failed: boolean; why?: string }[]
  expect(done.filter((x) => x.failed)).toEqual([])
}

const CREW: [string, string, string][] = [
  ["amara", "Amara Diallo", "knight"], ["bruno", "Bruno Keller", "viking"], ["chen", "Chen Wei", "ninja"], ["dana", "Dana Price", "witch"],
  ["elif", "Elif Aydin", "elf-ranger"], ["farid", "Farid Nasser", "pirate"], ["grace", "Grace Obi", "wizard"], ["hugo", "Hugo Laurent", "samurai"],
]

onAdminPage(async () => {
  olive = await person("olive@example.com", {})
  lena = await person("lena@example.com", {})
  theo = await person("theo@example.com", {})
  const { people: links } = (await (await post("/api/invites", { list: CREW.map(([e]) => `${e}@example.com`).join("\n") })).json()) as { people: { url: string; email: string }[] }
  for (const [email, , avatar] of CREW) {
    const api = await request.newContext({ baseURL: app })
    expect((await api.post("/api/invite/accept", { data: { token: links.find((x) => x.email.startsWith(email))!.url.split("#")[1], password: "learner horse battery" } })).ok()).toBe(true)
    expect((await api.post("/api/me/avatar", { data: { avatar } })).ok()).toBe(true)
    await api.dispose()
  }
  const who = await people()
  for (const [email, name] of [...CREW, ["olive", "Olive Hart"], ["theo", "Theo Marsh"]]) await post(`/api/people/${who[email]}/name`, { name })
  Object.assign(id, who)
})
test.afterAll(async () => { for (const p of [olive, lena, theo]) await p?.context().close() })

test("an Admin makes an Organization and names its first Owner", async () => {
  await expect(olive.getByRole("navigation", { name: "Sites" }).getByRole("link", { name: /^Org/ })).toHaveCount(0)
  await nav(page, "Admin", /^People/, /^Organizations/)
  await expect(main(page).getByText("No Organization yet")).toBeVisible()
  await button(page, "New Organization").click()
  await box(page).getByLabel("Name").fill("Harbor Security Operations")
  await box(page).getByLabel("Description").fill("Watches the harbor's networks")
  await box(page).getByRole("button", { name: "Make Organization" }).click()
  // The next thing it needs is an Owner, so that window opens.
  await expect(box(page).getByText("Nobody owns it yet.")).toBeVisible()
  await box(page).getByRole("searchbox", { name: "Name an Owner" }).fill("oliv")
  await checkAll(page, "naming an Owner")
  await shots(page, "admin-owner")
  await box(page).getByRole("button", { name: /Make Owner/ }).click()
  await expect(box(page).getByRole("list", { name: "Owners" }).getByText("Olive Hart")).toBeVisible()
  await box(page).getByRole("button", { name: "Done" }).click()
  await expect(main(page).getByRole("row", { name: /Harbor Security Operations/ })).toContainText("Olive Hart")

  // A second one, which nobody of the first may see.
  id.pier = await made("/api/organizations", { name: "Pier Nine Logistics", description: "", retired: false })
  id.tide = await made(`/api/org/${id.pier}/roles`, { name: "Tide Watcher", description: "", levelIds: [] })
  await page.reload()
  await shots(page, "admin-organizations")
  const row = main(page).getByRole("row", { name: /Pier Nine/ })
  await expect(row).toContainText("No Owner")
  await row.getByRole("button", { name: /Retire/ }).click()
  await box(page).getByRole("button", { name: "Retire Organization" }).click()
  await expect(row).toContainText("Retired")
  await row.getByRole("button", { name: /Bring back/ }).click()
  await expect(row).not.toContainText("Retired")
})

test("an Owner makes teams, levels and a Work Role", async () => {
  await olive.goto("/")
  await manage(olive, "Teams")
  await button(olive, "New team").click()
  await box(olive).getByLabel("Name").fill("Cybersecurity")
  await box(olive).getByRole("button", { name: "Make team" }).click()
  await expect(olive.getByRole("heading", { level: 1, name: "Cybersecurity" })).toBeVisible() // it opens, to add its people
  const site = (await (await olive.request.get("/api/org")).json()) as { organizations: { id: number; name: string }[] }
  id.org = site.organizations.find((o) => o.name.startsWith("Harbor"))!.id
  id.cyber = site.organizations.find((o) => o.name === "Cybersecurity")!.id
  for (const [name, up] of [["Finance", id.org], ["Information Technology", id.org], ["Day Watch", id.cyber], ["Night Watch", id.cyber]] as const) id[name] = await made(`/api/org/${up}/teams`, { name, description: "", retired: false })
  id["Red Team"] = await made(`/api/org/${id["Night Watch"]}/teams`, { name: "Red Team", description: "", retired: false })
  await change(id.org, "join", id.Finance, [id.amara]).catch(() => {}) // nobody belongs yet: refused, as the next step invites them
  await manage(olive, "Overview")
  await main(olive).getByRole("button", { name: "Change the levels" }).click()
  await expect(box(olive).getByLabel("Level 1")).toHaveValue("Basic")
  await box(olive).getByLabel("Level 2").fill("Journeyman")
  await box(olive).getByRole("button", { name: "Save" }).click()
  await expect(main(olive).getByRole("list", { name: /Levels/ })).toContainText("Journeyman")
  await main(olive).getByRole("button", { name: "Change the levels" }).click()
  await box(olive).getByLabel("Level 2").fill("Senior")
  await box(olive).getByRole("button", { name: "Save" }).click()
  await expect(main(olive).getByRole("list", { name: /Levels/ })).toContainText("Senior")

  await to(olive, "Org", "Qualifications")
  await olive.getByLabel("Organization or team").selectOption({ label: "Harbor Security Operations" })
  await button(olive, "New qualification").click()
  await box(olive).getByLabel("Name").fill("Host Analyst")
  await box(olive).getByLabel("What somebody with it does").fill("Reads what happens on a computer, and finds an intruder there.")
  for (const l of ["Basic", "Senior", "Master"]) await box(olive).getByLabel(l).check()
  await box(olive).getByLabel("Category", { exact: true }).selectOption({ label: "New category..." })
  await box(olive).getByLabel("Name of the new category").fill("Threat Detection")
  await checkAll(olive, "a new Work Role")
  await shots(olive, "org-new-role")
  await box(olive).getByRole("button", { name: "Make Work Role" }).click()
  await expect(olive.getByRole("heading", { level: 1, name: "Host Analyst" })).toBeVisible()
  id.host = Number(new URL(olive.url()).pathname.split("/").at(-1))
  // The next one can go under it, or under another new one, and changes later.
  await main(olive).getByRole("button", { name: "Edit" }).click()
  await expect(box(olive).getByLabel("Category", { exact: true })).toHaveValue("Threat Detection")
  await box(olive).getByLabel("Category", { exact: true }).selectOption({ label: "New category..." })
  await box(olive).getByLabel("Name of the new category").fill("Cybersecurity Blue Team")
  await box(olive).getByRole("button", { name: "Save" }).click()
  await expect(main(olive).getByText("Cybersecurity Blue Team. Of Harbor Security Operations")).toBeVisible()
  await to(olive, "Org", "Qualifications")
  await expect(main(olive).getByRole("article").filter({ hasText: "Host Analyst" })).toContainText("Cybersecurity Blue Team")
  // A certification comes on top of a Work Role, and has no levels.
  await button(olive, "New qualification").click()
  await box(olive).getByRole("radio", { name: "Certification" }).check()
  await expect(box(olive).getByLabel("Basic")).toHaveCount(0)
  await box(olive).getByLabel("Name", { exact: true }).fill("Team Lead")
  await box(olive).getByLabel("What somebody with it does").fill("Leads an engagement and agrees its scope with the client.")
  await checkAll(olive, "a new certification")
  await shots(olive, "org-new-certification")
  await box(olive).getByRole("button", { name: "Make certification" }).click()
  await expect(olive.getByRole("heading", { level: 1, name: "Team Lead" })).toBeVisible()
  id.lead = Number(new URL(olive.url()).pathname.split("/").at(-1))
  id.network = await made(`/api/org/${id.cyber}/roles`, { name: "Network Analyst", description: "Reads traffic, and says what is normal.", levelIds: [] })
})

test("an Owner adds who has an account, invites others, and retries who changed meanwhile", async () => {
  await manage(olive, "People")
  // By name, and with a qualification in the same window.
  await button(olive, "Add people").first().click()
  await box(olive).getByLabel("And give them").selectOption({ label: "Network Analyst" })
  await box(olive).getByRole("searchbox", { name: "Find people" }).fill("grace")
  await box(olive).getByRole("checkbox", { name: /Grace Obi/ }).check()
  await checkAll(olive, "adding who has an account")
  await shots(olive, "org-add")
  await box(olive).getByRole("button", { name: "Add 1 person" }).click()
  await expect(main(olive).getByText("Grace Obi: in Harbor Security Operations now.")).toBeVisible()
  await expect(main(olive).getByText("Grace Obi: has Network Analyst.")).toBeVisible()
  await expect(main(olive).getByRole("row").filter({ hasText: "Grace Obi" })).toContainText("Network Analyst")
  await button(olive, "Add people").first().click()
  await expect(box(olive).getByRole("checkbox", { name: /Grace Obi/ })).toBeDisabled() // in it already
  // One new person needs no second look: the link is there at once, and the qualification with it.
  await box(olive).getByRole("radio", { name: /They are new here/ }).check()
  await expect(olive.getByLabel("Role", { exact: true })).toHaveCount(0) // an Owner's invite gives no server role
  await olive.getByLabel("Emails").fill("nova@example.com")
  await box(olive).getByLabel("And give them").selectOption({ label: "Network Analyst" })
  await box(olive).getByRole("button", { name: "Make the links" }).click()
  await expect(box(olive).getByLabel("Invite link for nova@example.com")).toBeVisible()
  await expect(box(olive).getByText(/: has Network Analyst\./)).toBeVisible()
  await checkAll(olive, "an invite link")
  await shots(olive, "org-invite-link")
  await box(olive).getByRole("button", { name: "Close" }).last().click()
  // A list with somebody to look at is shown first.
  await button(olive, "Add people").first().click()
  await box(olive).getByRole("radio", { name: /They are new here/ }).check()
  await olive.getByLabel("Emails").fill([...CREW.map(([e]) => `${e}@example.com`), "lena@example.com", "theo@example.com", "nova@example.com", "amara@example.com"].join("\n"))
  await box(olive).getByRole("button", { name: "Make the links" }).click()
  await expect(olive.getByRole("heading", { name: "Before anyone is invited" })).toBeVisible()
  await shots(olive, "org-invite-review")
  await box(olive).getByRole("button", { name: /^Put \d+ people in/ }).click()
  await expect(box(olive).getByText(/^\d+ people joined Harbor Security Operations/)).toBeVisible()
  await box(olive).getByRole("button", { name: "Close" }).last().click()
  await expect(main(olive).getByRole("region", { name: "People" }).getByText("Amara Diallo")).toBeVisible()

  // Several people into a team, of whom one is moved in another tab before the confirmation.
  for (const name of ["Amara Diallo", "Bruno Keller"]) await main(olive).getByRole("checkbox", { name: new RegExp(`^Select ${name}`) }).check()
  await olive.getByLabel("What to do").selectOption({ label: "Move to another team" })
  await olive.getByLabel("Team", { exact: true }).selectOption(String(id["Day Watch"]))
  await button(olive, "See what changes").click()
  await expect(box(olive).getByText("2 people will change. Nothing is changed yet.")).toBeVisible()
  await change(id.org, "join", id["Day Watch"], [id.bruno])
  await box(olive).getByRole("button", { name: /^Move 2 people/ }).click()
  await expect(box(olive).getByText("1 person changed, 1 not.")).toBeVisible()
  await checkAll(olive, "a change with one failure")
  await shots(olive, "org-change-failed")
  await change(id["Day Watch"], "remove", 0, [id.bruno]) // and out again, so that there is something to do
  await box(olive).getByRole("button", { name: "Look at them again" }).click()
  await box(olive).getByRole("button", { name: /^Move 1 person/ }).click()
  await expect(box(olive).getByText("1 person changed.")).toBeVisible()
  await box(olive).getByRole("button", { name: "Close" }).last().click()

  // What gives somebody something is done at one press.
  await main(olive).getByRole("checkbox", { name: /^Select Farid Nasser/ }).check()
  await olive.getByLabel("What to do").selectOption({ label: "Add to a team" })
  await olive.getByLabel("Team", { exact: true }).selectOption(String(id.Finance))
  await button(olive, "Add 1 person").click()
  await expect(main(olive).getByText("Farid Nasser: in Finance now.")).toBeVisible()
  await change(id.Finance, "remove", 0, [id.farid])

  await change(id.org, "join", id["Night Watch"], [id.chen, id.dana, id.lena])
  await change(id.org, "join", id["Red Team"], [id.elif, id.farid])
  await change(id.org, "join", id["Information Technology"], [id.grace])
  await change(id.org, "assign", id.host, [id.amara, id.chen, id.elif, id.theo])
  await change(id.cyber, "assign", id.network, [id.dana, id.farid])
  await change(id.org, "assign", id.lead, [id.elif, id.bruno])
})

test("an Owner sees to one person and to one team, each on its page", async () => {
  await manage(olive, "People")
  await main(olive).getByRole("link", { name: "Grace Obi" }).click()
  await expect(olive.getByRole("heading", { level: 1, name: "Grace Obi" })).toBeVisible()
  const has = main(olive).getByRole("region", { name: /^Qualifications/ }), teams = main(olive).getByRole("region", { name: /^Teams/ })
  await expect(has).toContainText("Network Analyst")
  await button(olive, "Give a qualification").click()
  await box(olive).getByLabel("Qualification").selectOption({ label: "Team Lead" })
  await checkAll(olive, "giving one person a qualification")
  await box(olive).getByRole("button", { name: "Give it" }).click()
  await expect(has).toContainText("Team Lead")
  await teams.getByRole("combobox", { name: "Add to a team" }).selectOption(String(id.Finance))
  await teams.getByRole("button", { name: "Add" }).click()
  await expect(teams.getByRole("link", { name: "Finance" })).toBeVisible()
  await checkAll(olive, "a person to manage")
  await shots(olive, "org-person")
  for (const name of ["Team Lead", "Network Analyst"]) {
    await has.getByRole("button", { name: new RegExp(`^End ${name}`) }).click()
    await box(olive).getByLabel("Reason").fill("Only to try it.")
    await box(olive).getByRole("button", { name: "End" }).click()
    await expect(has).not.toContainText(name)
  }

  // The team, from there: somebody in, and both out again, who stay in the Organization.
  await teams.getByRole("link", { name: "Finance" }).click()
  await expect(olive.getByRole("heading", { level: 1, name: "Finance" })).toBeVisible()
  await button(olive, "Add people").first().click()
  await box(olive).getByRole("checkbox", { name: /Bruno Keller/ }).check()
  await box(olive).getByRole("button", { name: "Add 1 person" }).click()
  const rows = main(olive).getByRole("row")
  await expect(rows.filter({ hasText: "Bruno Keller" })).toBeVisible()
  await checkAll(olive, "a team to manage")
  await shots(olive, "org-team")
  for (const name of ["Bruno Keller", "Grace Obi"]) {
    await button(olive, `Take out ${name}`).click()
    await expect(main(olive).getByText(`${name}: out of Finance, and still in Harbor Security Operations.`)).toBeVisible()
  }
  await expect(main(olive).getByText("Nobody is in Finance yet")).toBeVisible()
  // A qualification is given on its own page too, and nobody has it twice.
  await olive.goto(`/org/qualifications/${id.lead}`)
  await button(olive, "Give to people").click()
  await expect(box(olive).getByRole("checkbox", { name: /Bruno Keller/ })).toBeDisabled()
  await box(olive).getByRole("checkbox", { name: /Dana Price/ }).check()
  await checkAll(olive, "giving a qualification to people")
  await shots(olive, "org-give")
  await box(olive).getByRole("button", { name: "Give it to 1 person" }).click()
  await expect(main(olive).getByText("Dana Price: has Team Lead.")).toBeVisible()
  await button(olive, "End for Dana Price").click()
  await box(olive).getByLabel("Reason").fill("Only to try it.")
  await box(olive).getByRole("button", { name: "End" }).click()
})

test("a learner asks for a Work Role, and a trainer of it answers", async () => {
  await lena.goto("/profile")
  await lena.getByLabel(/What people see/).fill("Lena Fischer")
  // What everybody is called comes last here, and the menu, which only knows that list, shows the new name too.
  await lena.route("**/api/names", async (r) => { await new Promise((go) => setTimeout(go, 500)); await r.continue() })
  await lena.getByRole("button", { name: "Save name" }).click()
  await expect(lena.getByRole("heading", { level: 1, name: "Lena Fischer" })).toBeVisible()
  await expect(lena.getByRole("link", { name: /^Lena Fischer/ })).toBeVisible()
  await lena.unroute("**/api/names")
  await shots(lena, "learn-profile")
  await to(lena, "Learn", "Qualifications")
  await expect(main(lena).getByText("You have no qualification yet.")).toBeVisible()
  await button(lena, "Ask for it: Host Analyst, Basic").click()
  await box(lena).getByLabel(/Why you/).fill("I finished the Linux Course and want to go on.")
  await checkAll(lena, "asking for a Work Role")
  await box(lena).getByRole("button", { name: "Ask for it" }).click()
  await expect(main(lena).getByRole("region", { name: /Waiting for an answer/ })).toContainText("Host Analyst")
  await shots(lena, "learn-qualifications")

  // The Owner ticks a trainer, who then reaches this role alone.
  await olive.goto(`/org/qualifications/${id.host}`)
  await main(olive).getByRole("checkbox", { name: "Theo Marsh is a trainer" }).click()
  await expect(main(olive).getByRole("checkbox", { name: "Theo Marsh is a trainer" })).toBeChecked()
  await expect(main(olive).getByRole("checkbox", { name: /Olive Hart/ })).toHaveCount(0)
  await shots(olive, "org-role")
  await theo.goto("/")
  await theo.getByRole("navigation", { name: "Sites" }).getByRole("link", { name: /^Org/ }).click()
  await expect(theo.getByRole("navigation", { name: "Main" }).getByRole("link")).toHaveText([/Home/, /Qualifications/, /Readiness/, /Requests/])
  await to(theo, "Org", "Requests")
  await expect(main(theo).getByText("I finished the Linux Course and want to go on.")).toBeVisible()
  await expect(main(theo).getByText("Network Analyst")).toHaveCount(0)
  await checkAll(theo, "a trainer's requests")
  await shots(theo, "trainer-requests")
  await button(theo, "Approve Lena Fischer").or(button(theo, /^Approve/)).first().click()
  await expect(main(theo).getByText("Nothing waits.")).toBeVisible()
  await lena.reload()
  await expect(main(lena).getByRole("region", { name: /Yours/ })).toContainText("Has it")

  // Another asks; the Owner unticks the trainer, whose page is still open. The next press is refused.
  const hugo = await request.newContext({ baseURL: app })
  await hugo.post("/api/login", { data: { email: "hugo@example.com", password: "learner horse battery" } })
  expect((await hugo.post(`/api/learn/roles/${id.host}/ask`, { data: { reason: "", revision: 0 } })).ok()).toBe(true)
  await hugo.dispose()
  await theo.goto(`/org/qualifications/${id.host}`)
  await expect(button(theo, /^Approve/)).toBeVisible()
  await theo.route("**/api/events*", (r) => r.abort())
  await main(olive).getByRole("checkbox", { name: "Theo Marsh is a trainer" }).click()
  await box(olive).getByRole("button", { name: "Untick" }).click()
  await expect(main(olive).getByRole("checkbox", { name: "Theo Marsh is a trainer" })).not.toBeChecked()
  const refused = theo.waitForResponse((r) => r.url().includes("/approve")).catch(() => undefined)
  await button(theo, /^Approve/).click({ timeout: 3000 }).catch(() => {}) // the page may have gone already
  expect((await Promise.race([refused, new Promise<undefined>((r) => setTimeout(() => r(undefined), 4000))]))?.status() ?? 403).toBeGreaterThanOrEqual(403)
  await expect(main(theo).getByRole("button", { name: /^Approve/ })).toHaveCount(0)
  await theo.unroute("**/api/events*")
  const p = (await (await page.request.get(`/api/work-roles/${id.host}`)).json()) as { people: { id: number; state: string }[] }
  expect(p.people.find((x) => x.id === id.hugo)!.state).toBe("requested")
})

test("an Owner sees everybody's place, and nothing of another Organization", async () => {
  await to(olive, "Org", "Home")
  await expect(main(olive).getByRole("row", { name: /Night Watch/ })).toContainText("5")
  await expect(main(olive).getByRole("group", { name: /^Teams of/ }).locator(".react-flow__edge-path")).toHaveCount(6) // an arrow leads to each team
  expect(await main(olive).getByRole("group", { name: /^Teams of/ }).locator(".react-flow__edge-path").evaluateAll((all) => all.every((e) => /^url\(/.test(e.getAttribute("marker-end") ?? "")))).toBe(true)
  // Who is where, and how far: in the drawing and in the table.
  await expect(main(olive).getByRole("list", { name: "Right in Day Watch" }).getByRole("listitem").filter({ hasText: "Amara Diallo" })).toContainText("Host AnalystBasic")
  await expect(main(olive).getByRole("row", { name: /Red Team/ })).toContainText("Host AnalystBasicCertifications: Team Lead")
  await expect(main(olive).getByRole("region", { name: /Waiting/ })).toHaveCount(0)
  await expect(main(olive).getByRole("button", { name: /team|Edit|Retire/i }).filter({ hasNotText: /people|person/ })).toHaveCount(0) // to look at: what changes it is under Management
  await checkAll(olive, "an Owner's Home")
  await shots(olive, "org-home")
  await main(olive).getByRole("group", { name: /^Teams of/ }).getByRole("button", { name: /Red Team/ }).click()
  await expect(main(olive).getByRole("group", { name: /^Teams of/ }).getByRole("button", { name: /Red Team/ })).toHaveAttribute("aria-pressed", "true")
  await expect(main(olive).getByRole("group", { name: /^Teams of/ }).getByRole("list", { name: "Right in Red Team" })).toContainText("Elif Aydin")
  await shots(olive, "org-home-chosen")
  // It can be dragged and zoomed, and put back.
  const view = main(olive).locator(".react-flow__viewport")
  await expect(view).not.toHaveAttribute("style", /translate\(0px, 0px\)/) // it stands where it starts, after the pictures' sizes
  const start = await view.getAttribute("style")
  await button(olive, "Zoom out").click()
  await expect(view).not.toHaveAttribute("style", start!)
  await button(olive, "Show it as it was").click()
  await expect(view).toHaveAttribute("style", start!)
  const pane = (await main(olive).locator(".react-flow__pane").boundingBox())!
  await olive.mouse.move(pane.x + 20, pane.y + 60)
  await olive.mouse.down()
  await olive.mouse.move(pane.x + 120, pane.y + 90, { steps: 4 })
  await olive.mouse.up()
  await expect(view).not.toHaveAttribute("style", start!)
  await expect(olive.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /^Management/ })).toContainText("1 waiting")
  await main(olive).getByRole("link", { name: "Answer" }).click()
  await olive.getByLabel("Organization or team").selectOption({ label: "Harbor Security Operations" })
  await expect(main(olive).getByRole("region", { name: /Waiting for you/ })).toContainText("Hugo Laurent")
  await expect(main(olive).getByRole("region", { name: "Owners" })).toContainText("Olive Hart")
  await checkAll(olive, "Management")
  await shots(olive, "org-management")
  await to(olive, "Org", "Qualifications")
  await expect(main(olive).getByRole("article").filter({ hasText: "Team Lead" })).toContainText("people2")
  // A number opens who is in it at that level.
  await expect(main(olive).getByRole("link", { name: /^Host Analyst, Basic: 5 people, 1 asking/ })).toHaveAttribute("href", `/org/qualifications/${id.host}`)
  await expect(main(olive).getByRole("link", { name: "Host Analyst", exact: true })).toHaveAttribute("href", `/org/qualifications/${id.host}?levels=all`)
  await checkAll(olive, "the qualifications")
  await shots(olive, "org-qualifications")
  await main(olive).getByRole("button", { name: /^Certifications/ }).click()
  await expect(main(olive).getByText("Host Analyst", { exact: true })).toHaveCount(0)
  await main(olive).getByRole("button", { name: /^All/ }).click()
  await main(olive).getByLabel("Category").selectOption({ label: "Cybersecurity Blue Team" })
  await expect(main(olive).getByRole("article")).toHaveCount(1)
  await main(olive).getByLabel("Category").selectOption({ label: "Every category" })
  await manage(olive, "Teams")
  await checkAll(olive, "the teams to manage")
  await shots(olive, "org-teams")
  await manage(olive, "People")
  await main(olive).getByRole("checkbox", { name: /^Select Grace Obi/ }).check()
  await checkAll(olive, "the people of an Organization")
  await shots(olive, "org-people")
  await olive.goto(`/org/qualifications/${id.tide}`)
  await expect(main(olive).getByText("This qualification is not yours to see")).toBeVisible()
  await olive.goto("/admin")
  await expect(olive.getByRole("heading", { name: "You cannot open Admin" })).toBeVisible()
  await expect(main(olive).getByText("Pier Nine")).toHaveCount(0)
})

test("everybody in an Organization looks at it, and changes nothing", async () => {
  await lena.goto("/")
  await to(lena, "Org", "Home")
  await expect(lena.getByRole("navigation", { name: "Main" }).getByRole("link")).toHaveText([/Home/, /Qualifications/, /Readiness/])
  await expect(main(lena).getByRole("list", { name: "Right in Red Team" }).getByRole("listitem").filter({ hasText: "Elif Aydin" })).toContainText("Team Lead")
  await expect(main(lena).getByRole("link", { name: /^People/ })).toHaveCount(0)
  await checkAll(lena, "Org as somebody in it")
  await shots(lena, "org-member")
  await to(lena, "Org", "Qualifications")
  await expect(main(lena).getByRole("article").filter({ hasText: "Team Lead" })).toContainText("Certification")
  await expect(button(lena, "New qualification")).toHaveCount(0)
  await expect(main(lena).getByText(/No trainer|asking/)).toHaveCount(0)
  await shots(lena, "org-member-qualifications")
  // A press anywhere on a card opens everybody who has it, and a number the level it is of.
  const card = main(lena).getByRole("article").filter({ hasText: "Host Analyst" })
  await card.click({ position: { x: 40, y: 30 } }) // on its picture
  await expect(lena).toHaveURL(new RegExp(`/org/qualifications/${id.host}\\?levels=all$`))
  const people = main(lena).getByRole("region", { name: "People with this qualification" })
  await expect(people.getByRole("row").filter({ hasText: "Elif Aydin" })).toContainText("Red Team")
  await expect(people.getByRole("row").filter({ hasText: "Elif Aydin" })).toContainText("Team Lead")
  await expect(people.getByRole("rowheader", { name: /^Basic/ })).toContainText("5 people")
  await expect(main(lena).getByText("Hugo Laurent")).toHaveCount(0) // who asks is not theirs to read
  await expect(main(lena).getByRole("button", { name: /History|End|Edit|Archive/ })).toHaveCount(0)
  await expect(main(lena).getByRole("region", { name: /Trainers/ })).toHaveCount(0)
  await checkAll(lena, "who has a qualification")
  await shots(lena, "org-member-qualification")
  await main(lena).getByLabel("Team").selectOption({ label: "Red Team" })
  await expect(people.getByRole("row").filter({ hasText: "@example.com" })).toHaveCount(1)
  await main(lena).getByLabel("Team").selectOption({ label: "Every team" })
  await main(lena).getByRole("textbox", { name: "Search people" }).or(main(lena).getByRole("searchbox")).first().fill("nobody here")
  await expect(main(lena).getByText("No people match this filter")).toBeVisible()
  await button(lena, "Clear filter").click()
  await main(lena).getByRole("navigation", { name: "Proficiency levels" }).getByRole("link", { name: /^Senior/ }).click()
  await expect(main(lena).getByText("Nobody has it at this level yet.")).toBeVisible()
  await shots(lena, "org-member-qualification-empty")
  await button(lena, "Ask for it").click() // from here too
  await box(lena).getByRole("button", { name: "Ask for it" }).click()
  await expect(main(lena).getByText("You asked for it")).toBeVisible()
  await to(lena, "Org", "Qualifications")
  await main(lena).getByRole("link", { name: "Team Lead" }).press("Enter")
  await expect(people.getByRole("row").filter({ hasText: "Elif Aydin" })).toContainText("Host AnalystBasic")
  await shots(lena, "org-member-certification")
  // One of another Organization is not theirs to see.
  await lena.goto(`/org/qualifications/${id.tide}`)
  await expect(main(lena).getByText("This qualification is not yours to see")).toBeVisible()
  await lena.goto("/org/people")
  await expect(lena.getByRole("heading", { level: 1, name: "Harbor Security Operations" })).toBeVisible()
})

test("View as Owner and Trainer takes rights away only", async () => {
  await page.goto("/org")
  await page.getByLabel("View as").selectOption({ label: "Trainer" })
  await page.getByRole("button", { name: "Switch" }).click()
  await expect(page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /Management/ })).toHaveCount(0)
  await expect(page.getByRole("navigation", { name: "Sites" }).getByRole("link", { name: /^Admin/ })).toHaveCount(0)
  await page.getByLabel("View as").selectOption({ label: "All my roles" })
  await page.getByRole("button", { name: "Switch" }).click()
  await expect(page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /Management/ })).toBeVisible()
})
