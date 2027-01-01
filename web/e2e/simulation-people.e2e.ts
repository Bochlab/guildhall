import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedSeed, onAdminPage, page, pauseDelete, person, post, shots } from "./staff"

// Who takes part in a Simulation and who runs it, while it goes on: what each sees and presses. Who may do what is proved
// request by request in internal/server/simulation_access_test.go and simulation_seat_test.go.

const PEOPLE: [string, string, string][] = [
  ["ines", "Ines Moreau", "knight"], ["ravi", "Ravi Menon", "samurai"], ["olive", "Olive Hart", "witch"], ["theo", "Theo Marsh", "wizard"],
  ["lena", "Lena Fischer", "elf-ranger"], ["maya", "Maya Lindholm", "ninja"], ["omar", "Omar Haddad", "pirate"],
]
const p: Record<string, Page> = {}, id: Record<string, number> = {}
const main = (x: Page) => x.getByRole("main")
const box = (x: Page) => x.getByRole("dialog").last()
const seat = (x: Page, who: string) => x.getByRole("listitem", { name: `${who}@example.com`, exact: true })
const made = async (path: string, data: object) => ((await (await post(path, data)).json()) as { id: number }).id
const api = async <T>(x: Page, path: string) => (await (await x.request.get(path)).json()) as T
/** Whose Range is which now. */
const ranges = async () => Object.fromEntries((await api<{ seats: { email: string; rangeId?: number }[] }[]>(p.ines, `/api/teach/simulations/${id.sim}`))[0].seats.map((s) => [s.email.split("@")[0], s.rangeId]))
const inDays = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString()

/** Checks a page or window and saves its pictures. */
async function look(x: Page, name: string) {
  await checkAll(x, name)
  await shots(x, name)
}
async function more(x: Page, who: string) {
  await seat(x, who).locator("summary").filter({ hasText: "More" }).click()
}
async function change(org: number, what: string, targetId: number, ids: number[]) {
  const seen = (await (await post(`/api/org/${org}/people`, { do: what, targetId, check: true, people: ids.map((id) => ({ id })) })).json()) as { id: number; seen: string }[]
  await post(`/api/org/${org}/people`, { do: what, targetId, people: seen.map(({ id, seen }) => ({ id, seen })) })
}

onAdminPage(async () => {
  await approvedSeed()
  for (const [who, name, avatar] of PEOPLE) {
    p[who] = await person(`${who}@example.com`, { isInstructor: who === "ines" || who === "ravi" })
    expect((await p[who].request.post("/api/me/avatar", { data: { avatar } })).ok()).toBe(true)
    id[who] = (await api<{ id: number }>(p[who], "/api/me")).id
    await post(`/api/people/${id[who]}/name`, { name })
  }
  id.org = await made("/api/organizations", { name: "Harbor Security Operations", description: "Watches the harbor's networks", retired: false })
  await post(`/api/organizations/${id.org}/owners`, { personId: id.olive, owner: true })
  await post(`/api/org/${id.org}/invites`, { list: ["theo", "lena", "maya"].map((x) => `${x}@example.com`).join("\n") })
  id.role = await made(`/api/org/${id.org}/roles`, { name: "Host Analyst", description: "Reads what happens on a computer.", levelIds: [] })
  await change(id.org, "assign", id.role, [id.lena, id.maya])
  await post(`/api/work-roles/${id.role}/trainers`, { personId: id.theo, trains: true })
  const kali = (await api<{ blueprintId: number; target: string }[]>(page, "/api/forge/scenarios/choices")).find((c) => /Kali desktop/i.test(c.target))!
  id.scenario = await made("/api/forge/scenarios", { name: "First hour on the desk", description: "A workstation behaves oddly.\nFind out what runs on it, and write down what you saw.", blueprintId: kali.blueprintId, minutes: 45 })
})
test.afterAll(async () => { for (const x of Object.values(p)) await x.context().close() })
test.use({ actionTimeout: 10_000 })

test("empty pages say what a Simulation is and where one comes from", async () => {
  await p.lena.goto("/simulations")
  await expect(main(p.lena).getByText("No invitations yet")).toBeVisible()
  await look(p.lena, "learn-runs-empty")
  await p.ines.goto("/teach/active")
  await expect(main(p.ines).getByText("No Courses in progress")).toBeVisible()
  await look(p.ines, "active-empty")
  await page.route("**/api/forge", async (r) => { const a = await r.fetch(); await r.fulfill({ response: a, json: { ...((await a.json()) as object), projects: [] } }) })
  await page.goto("/forge/ranges")
  await expect(main(page).getByRole("button", { name: "New Range design" }).first()).toBeVisible()
  await look(page, "forge-ranges-empty")
  await page.unroute("**/api/forge")
  await p.olive.goto(`/org/qualifications/${id.role}`)
  await expect(main(p.olive).getByText(/None is planned for this role/)).toBeVisible()
  await p.theo.goto("/teach")
  await expect(p.theo).toHaveURL(/\/teach\/simulations$/)
  await expect(p.theo.getByRole("navigation", { name: "Main" }).getByRole("link")).toHaveText([/Simulations/]) // Classes, grades and Courses are not a trainer's
  await look(p.theo, "teach-runs-empty")
})

test("an Instructor plans a run with a colleague, and nobody else in Teach sees it", async () => {
  await p.ines.goto("/teach/simulations?scenario=" + id.scenario)
  await p.ines.getByLabel("Start time").fill("2099-03-04T09:00")
  await expect(p.ines.getByRole("radio", { name: /Only people I name/ })).toBeChecked()
  await p.ines.getByRole("searchbox", { name: "Name an Instructor" }).fill("ravi")
  await p.ines.getByRole("button", { name: /^Name ravi/ }).click()
  await expect(p.ines.getByRole("list", { name: "Named to run it" })).toContainText("Ravi Menon")
  await look(p.ines, "plan-who")
  await p.ines.getByRole("button", { name: "Choose participants" }).click()
  await p.ines.getByRole("checkbox", { name: /Lena Fischer/ }).check()
  await p.ines.getByRole("checkbox", { name: /Maya Lindholm/ }).check()
  await p.ines.getByRole("button", { name: "Review capacity" }).click()
  await expect(p.ines.getByText("Only the people named. You lead it.")).toBeVisible()
  await look(p.ines, "plan-review")
  await p.ines.getByRole("button", { name: "Schedule Simulation" }).click()
  const runs = p.ines.getByRole("region", { name: "Who runs First hour on the desk" })
  await expect(runs).toContainText("Ines Moreau")
  await expect(runs).toContainText("Ravi Menon")
  id.sim = Number(new URL(p.ines.url()).searchParams.get("id"))
  expect(await api(p.ines, `/api/teach/simulations/${id.sim}`)).toHaveLength(1)
  expect(await api(p.theo, `/api/teach/simulations/${id.sim}`)).toEqual([])
  await p.theo.goto("/teach/simulations?id=" + id.sim)
  await expect(p.theo.getByText("First hour on the desk")).toHaveCount(0)
  await look(p.ines, "run-planned")
})

test("somebody comes late: added alone, then with a Range of their own", async () => {
  await p.ines.getByRole("button", { name: "Deploy and start now" }).click()
  await box(p.ines).getByRole("button", { name: "Deploy and start now" }).click()
  await expect(p.ines.getByText("2 of 2 ready")).toBeVisible({ timeout: 30_000 })
  await p.ines.getByRole("button", { name: "Add participants" }).click()
  await expect(box(p.ines).getByRole("checkbox", { name: /Lena Fischer/ })).toBeDisabled()
  await box(p.ines).getByRole("checkbox", { name: /Omar Haddad/ }).check()
  await expect(box(p.ines).getByRole("radio", { name: /Add only/ })).toBeChecked() // no machine starts unless somebody says so
  await box(p.ines).getByRole("radio", { name: /Add and deploy/ }).check()
  await expect(box(p.ines)).toContainText("3 seats then take 6 VMs and 18 GB of RAM")
  await look(p.ines, "add-late")
  await box(p.ines).getByRole("radio", { name: /Add only/ }).check()
  await box(p.ines).getByRole("button", { name: "Add 1" }).click()
  await expect(seat(p.ines, "omar")).toContainText("No Range yet")
  await p.omar.goto("/simulations")
  await expect(main(p.omar).getByText(/Your machines are not there yet/)).toBeVisible()
  await seat(p.ines, "omar").getByRole("button", { name: /Deploy Range/ }).click()
  await box(p.ines).getByRole("button", { name: "Deploy Range" }).click()
  await expect(p.ines.getByText("3 of 3 ready")).toBeVisible({ timeout: 30_000 })
  await expect(main(p.omar).getByRole("link", { name: "Join Simulation" })).toBeVisible({ timeout: 15_000 })
  await look(p.omar, "learn-runs-live")
  await look(p.ines, "run-live")
})

/** The test server's machines answer no screen protocol, so this is a VNC server that shows 640 by 400 empty pixels (RFC 6143). */
async function plainScreen(page: Page) {
  const start = Buffer.alloc(24)
  start.writeUInt16BE(640, 0); start.writeUInt16BE(400, 2)
  start.set([32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0], 4)
  await page.routeWebSocket(/\/console\/view/, (ws) => {
    const answers = [Buffer.from([1, 1]), Buffer.alloc(4), start] // no password, let in, the size and the colors of the screen
    ws.onMessage(() => { const next = answers.shift(); if (next) ws.send(next) })
    ws.send(Buffer.from("RFB 003.008\n"))
  })
  // noVNC looks for what a socket can do one class below the object, and Playwright's stand-in has it two below.
  await page.addInitScript(() => {
    window.WebSocket = new Proxy(window.WebSocket, { construct: (W, a: [string]) => { const s = new W(...a); return Object.setPrototypeOf(s, Object.getPrototypeOf(Object.getPrototypeOf(s) as object) as object) as WebSocket } })
  })
}

test("whoever runs it watches a participant's screen, helps on it, and the participant reads who does", async () => {
  // The test server's machines draw no desktop, so the participant's page stands in for its console: it sends a drawn one when
  // it is asked, and keeps what is done on it. What a real console does with that is in web/src/shared/console.
  const range = (await ranges()).lena!
  await p.lena.goto(`/simulations/${id.sim}`)
  await seat(p.ines, "lena").getByRole("button", { name: /View Range/ }).click()
  const beside = p.ines.getByRole("region", { name: "Machines for lena@example.com" })
  await expect(beside.getByText(/Lena Fischer does not have the Workstation open/)).toBeVisible()
  await expect(main(p.lena).getByText("Ines Moreau watches your screen.")).toBeVisible({ timeout: 15_000 })
  await look(p.ines, "watch-nobody")
  await p.lena.evaluate((range) => {
    const w = window as unknown as { did: string[]; ws: WebSocket }
    const c = document.createElement("canvas"), g = c.getContext("2d")!
    c.width = 1280; c.height = 720
    g.fillStyle = "#1d2556"; g.fillRect(0, 0, 1280, 720)
    g.fillStyle = "#0d1128"; g.fillRect(120, 90, 760, 460)
    g.fillStyle = "#5ee7ff"; g.font = "26px monospace"
    for (const [i, line] of ["$ ss -tlnp", "LISTEN 0.0.0.0:22    sshd", "LISTEN 0.0.0.0:4444  nc", "$ _"].entries()) g.fillText(line, 150, 150 + i * 44)
    w.did = []
    w.ws = new WebSocket(`ws://${location.host}/api/ranges/${range}/share`)
    w.ws.onmessage = (e: MessageEvent<string>) => {
      const m = JSON.parse(e.data) as { next?: boolean; whole?: boolean; release?: boolean; input?: { do: string; code?: string; x?: number; y?: number } }
      if (m.next && m.whole) c.toBlob((b) => w.ws.send(b!), "image/webp")
      if (m.release) w.did.push("release")
      if (m.input && m.input.do !== "move") w.did.push([m.input.do, m.input.code, m.input.x?.toFixed(1), m.input.y?.toFixed(1)].filter(Boolean).join(" "))
    }
  }, range)
  const did = () => p.lena.evaluate(() => (window as unknown as { did: string[] }).did)
  await expect(beside.getByRole("img", { name: "Screen of Lena Fischer" })).toBeVisible()
  await look(p.ines, "watch-beside")
  const [all] = await Promise.all([p.ines.waitForEvent("popup"), beside.getByRole("link", { name: "Open in console" }).click()])
  await expect(all.getByRole("img", { name: "Screen of Lena Fischer" })).toBeVisible()
  await expect(all.getByRole("button", { name: "Connect to it" })).toHaveCount(0) // it would take the screen from them
  await look(all, "watch")
  // An Admin turns it off that participants see who watches: it goes from the pages that are open, and help is still shown.
  await page.goto("/admin/settings/simulations")
  const told = page.getByRole("switch", { name: "Participants see who watches their screen" })
  await expect(told).toBeChecked()
  await told.press("Space")
  await expect(told).not.toBeChecked()
  await look(page, "settings-simulations")
  await expect(all.getByText(/Lena Fischer is not told that you watch/)).toBeVisible()
  await expect(beside.getByText(/They are not told that you watch/)).toBeVisible()
  await expect(main(p.lena).getByText("Ines Moreau watches your screen.")).toHaveCount(0, { timeout: 15_000 })
  await expect(main(p.lena).getByText(/they can watch its screen and help on it\. You are told who helps or connects, and not who only watches/)).toBeVisible()
  await look(all, "watch-untold")
  await look(p.lena, "learner-untold")
  await all.getByRole("button", { name: "Take control" }).click()
  await expect(all.getByRole("application", { name: "Screen of Lena Fischer" })).toBeFocused()
  const box_ = (await all.getByRole("application").boundingBox())!
  await all.mouse.click(box_.x + box_.width / 2, box_.y + box_.height / 2)
  await all.keyboard.press("Shift+A")
  await all.getByRole("button", { name: "Ctrl+Alt+Del" }).click()
  await expect.poll(did).toEqual(["down 0.5 0.5", "up 0.5 0.5", "key ShiftLeft", "key KeyA", "keyup KeyA", "keyup ShiftLeft",
    "key ControlLeft", "key AltLeft", "key Delete", "keyup Delete", "keyup AltLeft", "keyup ControlLeft"])
  await look(all, "watch-control")
  await expect(main(p.lena).getByText(/Ines Moreau helps on your screen/)).toBeVisible({ timeout: 15_000 })
  await look(p.lena, "learner-watched")
  await all.getByRole("button", { name: "Stop helping" }).click()
  await expect.poll(async () => (await did()).at(-1)).toBe("release")
  await expect(main(p.lena).getByText(/Ines Moreau (watches|helps)/)).toHaveCount(0, { timeout: 15_000 })
  await told.press("Space")
  await expect(told).toBeChecked()
  await expect(main(p.lena).getByText("Ines Moreau watches your screen.")).toBeVisible({ timeout: 15_000 })
  // Lena leaves, and Ines may connect: said first, as it signs in on their machine.
  await p.lena.evaluate(() => (window as unknown as { ws: WebSocket }).ws.close())
  await all.getByRole("button", { name: "Connect to it" }).click()
  await expect(box(all)).toContainText("They read that you are connected")
  await look(all, "watch-connect")
  await box(all).getByRole("button", { name: "Cancel" }).click()
  // On the machine's plain screen, which says why it is that, they read both: neither lies over the other.
  await plainScreen(p.lena)
  await p.lena.goto(`/console/${range}`)
  const why = p.lena.getByRole("status").filter({ hasText: "this is its plain screen" }), notice = p.lena.getByRole("status").filter({ hasText: "Ines Moreau watches your screen" })
  await expect(why).toBeVisible({ timeout: 30_000 })
  await expect(notice).toBeVisible({ timeout: 15_000 })
  await expect(beside.getByRole("img", { name: "Screen of Lena Fischer" })).toBeVisible() // their real page sends it
  await look(p.lena, "learner-plain-watched")
  for (const width of [1440, 390]) {
    await p.lena.setViewportSize({ width, height: 900 })
    const [a, b] = [(await notice.boundingBox())!, (await why.boundingBox())!]
    expect(a.y + a.height <= b.y || b.y + b.height <= a.y, `at ${width}: ${JSON.stringify([a, b])}`).toBe(true)
  }
  await p.lena.setViewportSize({ width: 1440, height: 900 })
  await p.lena.goto(`/simulations/${id.sim}`)
  await all.close()
  await beside.getByRole("button", { name: "Close Range" }).click()
  await p.lena.reload()
  await expect(main(p.lena).getByText(/your screen\.$/)).toHaveCount(0)
})

test("a pause closes what is open and keeps the Range, a removal keeps the results", async () => {
  await p.lena.goto(`/simulations/${id.sim}`)
  await expect(p.lena.getByRole("button", { name: "Open in browser" }).first()).toBeVisible()
  await more(p.ines, "lena")
  await shots(p.ines, "seat-more")
  await seat(p.ines, "lena").getByRole("button", { name: /^Suspend/ }).click()
  await expect(box(p.ines)).toContainText("Suspend Lena Fischer?")
  await expect(box(p.ines).getByRole("button", { name: "Cancel" })).toBeFocused()
  await look(p.ines, "suspend")
  await box(p.ines).getByRole("button", { name: "Suspend" }).click()
  await expect(p.lena.getByRole("button", { name: "Open in browser" })).toHaveCount(0, { timeout: 15_000 })
  await expect(main(p.lena).getByText(/paused/i).first()).toBeVisible()
  await look(p.lena, "learner-paused")
  await p.lena.goto("/simulations")
  await expect(main(p.lena).getByText(/Your place is paused/)).toBeVisible()
  await look(p.lena, "learn-runs-paused")
  await expect(p.ines.getByText("2 of 2 ready")).toBeVisible()
  await seat(p.ines, "lena").getByRole("button", { name: /Give access again/ }).click()
  await look(p.ines, "restore")
  await box(p.ines).getByRole("button", { name: "Give access again" }).click()
  await expect(main(p.lena).getByRole("link", { name: "Join Simulation" })).toBeVisible({ timeout: 15_000 })

  const kept = (await ranges()).maya
  await more(p.ines, "maya")
  await seat(p.ines, "maya").getByRole("button", { name: /^Remove/ }).click()
  await expect(box(p.ines).getByRole("checkbox", { name: /Also destroy their Range/ })).not.toBeChecked()
  await look(p.ines, "remove")
  await box(p.ines).getByRole("button", { name: "Remove", exact: true }).click()
  await expect(seat(p.ines, "maya")).toContainText("Taken out")
  await expect(seat(p.ines, "maya")).toContainText("Their Range still runs")
  await p.maya.goto(`/simulations/${id.sim}`)
  await expect(p.maya.getByRole("button", { name: "Open in browser" })).toHaveCount(0)
  await expect(main(p.maya).getByText("Invitation unavailable")).toBeVisible()
  await look(p.maya, "learner-removed")
  await shots(p.ines, "run-taken-out")
  await seat(p.ines, "maya").getByRole("button", { name: /Bring back/ }).click()
  await box(p.ines).getByRole("button", { name: "Bring back" }).click()
  await expect(p.ines.getByText("3 of 3 ready")).toBeVisible({ timeout: 15_000 })
  expect((await ranges()).maya).toBe(kept) // the same Range, not another
})

test("one broken Range is replaced, and the others stay", async () => {
  const was = await ranges()
  await pauseDelete(true)
  try {
    await more(p.ines, "omar")
    await seat(p.ines, "omar").getByRole("button", { name: /Destroy Range/ }).click()
    await expect(box(p.ines)).toContainText(`Range ${was.omar}, with 2 VMs and 6 GB of memory`)
    await look(p.ines, "destroy-one")
    await box(p.ines).getByRole("button", { name: "Destroy Range" }).click()
    await expect(seat(p.ines, "omar")).toContainText("Removing Range")
    await expect(seat(p.ines, "omar").getByRole("button", { name: /Replace Range|Deploy Range/ })).toHaveCount(0) // not while the old one may still be there
    await shots(p.ines, "run-replacing")
  } finally { await pauseDelete(false) }
  await seat(p.ines, "omar").getByRole("button", { name: /Replace Range/ }).click({ timeout: 30_000 })
  await box(p.ines).getByRole("button", { name: "Replace Range" }).click()
  await expect(p.ines.getByText("3 of 3 ready")).toBeVisible({ timeout: 30_000 })
  const now = await ranges()
  expect([now.lena, now.maya]).toEqual([was.lena, was.maya])
  expect(now.omar).not.toBe(was.omar)
})

test("a colleague takes over, and whoever left sees it no more", async () => {
  await p.ravi.goto(`/teach/simulations?id=${id.sim}`)
  await expect(p.ravi.getByText("3 of 3 ready")).toBeVisible()
  await p.ines.getByRole("button", { name: /^Change who runs/ }).click()
  await box(p.ines).getByLabel("Leads it").selectOption({ label: "Ravi Menon" })
  await look(p.ines, "hand-over")
  await box(p.ines).getByRole("button", { name: "Take out Ines Moreau" }).click()
  await box(p.ines).getByRole("button", { name: "Save" }).click()
  await box(p.ines).getByRole("checkbox", { name: /I mean to leave it to them/ }).check()
  await shots(p.ines, "hand-over-leave")
  await box(p.ines).getByRole("button", { name: "Save" }).click()
  await expect(p.ines.getByText("3 of 3 ready")).toHaveCount(0, { timeout: 15_000 })
  await expect(p.ravi.getByRole("region", { name: /^Who runs/ })).not.toContainText("Ines Moreau", { timeout: 15_000 })
  await p.lena.goto("/simulations")
  await expect(main(p.lena).getByText("Ravi Menon")).toBeVisible()
  // Nobody is left once Ravi teaches no more: the Admin is told, and names somebody.
  await post(`/api/people/${id.ravi}`, { isAdmin: false, isInstructor: false, isAuthor: false, disabled: false })
  await page.goto("/teach/simulations")
  await expect(main(page).getByText("Nobody to run it")).toBeVisible()
  await look(page, "runs-nobody")
  await page.goto(`/teach/simulations?id=${id.sim}`)
  await expect(page.getByText("Nobody is left who can run it", { exact: false })).toBeVisible()
  await shots(page, "run-nobody")
  await page.getByRole("button", { name: /^Change who runs/ }).click()
  await box(page).getByRole("searchbox", { name: "Name an Instructor" }).fill("ines")
  await box(page).getByRole("button", { name: /^Name ines/ }).click()
  await box(page).getByLabel("Leads it").selectOption({ label: "Ines Moreau" })
  await box(page).getByRole("button", { name: "Save" }).click()
  await p.ines.goto(`/teach/simulations?id=${id.sim}`)
  await expect(p.ines.getByText("3 of 3 ready")).toBeVisible()
  // Whoever still watches a screen is told that it is over, and reads no machine as running.
  const watching = await p.ines.context().newPage()
  await watching.goto(`/console/simulations/${id.sim}/ranges/${(await ranges()).lena}`)
  await expect(watching.getByRole("heading", { name: "Machines" })).toBeVisible()
  await p.ines.getByRole("button", { name: "End Simulation" }).click()
  await box(p.ines).getByRole("button", { name: "End Simulation" }).click()
  await expect(watching.getByRole("heading", { name: "This Simulation has ended" })).toBeVisible({ timeout: 15_000 })
  await expect(watching.getByText("Running")).toHaveCount(0)
  await look(watching, "watch-ended")
  await expect(watching.getByRole("link", { name: "Open its results" })).toHaveAttribute("href", `/teach/simulations?id=${id.sim}`)
  await watching.close()
  await expect(p.ines.getByText("4 of 4 Ranges removed").or(p.ines.getByText("3 of 3 Ranges removed"))).toBeVisible({ timeout: 30_000 })
})

test("a trainer runs one for their Work Role, and the Owner says who does", async () => {
  await p.theo.goto("/teach/simulations?scenario=" + id.scenario)
  await p.theo.getByLabel("Start time").fill("2099-05-06T09:00")
  await p.theo.getByLabel("Simulation name").fill("Host Analyst practice")
  await expect(p.theo.getByRole("radio", { name: /Trainers of a Work Role/ })).toBeChecked()
  await expect(p.theo.getByRole("radio", { name: /Every Instructor|Only people I name/ })).toHaveCount(0)
  await p.theo.getByRole("button", { name: "Choose participants" }).click()
  await expect(p.theo.getByRole("list", { name: "People to choose from" }).getByRole("listitem")).toHaveCount(2) // the role's people alone
  await p.theo.getByRole("checkbox", { name: /Lena Fischer/ }).check()
  await look(p.theo, "trainer-people")
  await p.theo.getByRole("button", { name: "Review capacity" }).click()
  await p.theo.getByRole("button", { name: "Schedule Simulation" }).click()
  await expect(p.theo.getByRole("region", { name: "Who runs Host Analyst practice" })).toContainText("Trainer of the Work Role")
  await look(p.theo, "trainer-run")
  await p.theo.goto("/teach/simulations")
  await look(p.theo, "trainer-runs")
  for (const [name, n] of [["Log reading", 3], ["Host triage", 12]] as const)
    await made("/api/teach/simulations", { name, description: "Bring a notebook.", scenarioId: id.scenario, startsAt: inDays(n), people: [id.lena] })
  await p.lena.goto("/simulations")
  await expect(main(p.lena).getByRole("heading", { name: /Coming up/ })).toContainText("3")
  await look(p.lena, "learn-runs-coming")

  const role = p.olive.getByRole("region", { name: /^Simulations/ })
  await p.olive.goto(`/org/qualifications/${id.role}`)
  await expect(role).toContainText("Host Analyst practice")
  await expect(role.getByRole("link", { name: /Open in Teach/ })).toHaveCount(0) // an Owner does not run it by being Owner
  await expect(role).not.toContainText("Lena")
  await look(p.olive, "org-role-runs")
  // Unticked, the trainer loses what is open, and the Owner is told that nobody is left.
  await p.theo.getByRole("link", { name: /Host Analyst practice/ }).click()
  await expect(p.theo.getByRole("button", { name: "Prepare Ranges" })).toBeVisible()
  await post(`/api/work-roles/${id.role}/trainers`, { personId: id.theo, trains: false })
  await expect(p.theo.getByRole("button", { name: "Prepare Ranges" })).toHaveCount(0, { timeout: 15_000 })
  await p.olive.goto("/org")
  await expect(p.olive.getByRole("navigation", { name: "Sites" }).getByRole("link", { name: /^Org/ })).toContainText("1 waiting")
  await main(p.olive).getByRole("link", { name: "Answer" }).click()
  await expect(main(p.olive).getByRole("region", { name: /Waiting for you/ })).toContainText("Host Analyst practice")
  await look(p.olive, "org-management-nobody")
  await main(p.olive).getByRole("button", { name: /Name somebody/ }).click()
  await expect(box(p.olive).getByText(/No Instructor is in your Organization yet/)).toBeVisible()
  await shots(p.olive, "org-name-none")
  await post(`/api/org/${id.org}/invites`, { list: "ines@example.com" })
  await p.olive.reload()
  await main(p.olive).getByRole("button", { name: /Name somebody/ }).click()
  await box(p.olive).getByRole("searchbox", { name: /Name an Instructor/ }).fill("ines")
  await box(p.olive).getByRole("button", { name: /^Name ines/ }).click()
  await box(p.olive).getByLabel("Leads it").selectOption({ label: "Ines Moreau" })
  await look(p.olive, "org-name-runner")
  await box(p.olive).getByRole("button", { name: "Save" }).click()
  await expect(main(p.olive).getByText("Host Analyst practice")).toHaveCount(0, { timeout: 15_000 })
  await p.ines.goto("/teach/simulations")
  await expect(main(p.ines).getByRole("link", { name: /Host Analyst practice/ })).toBeVisible()
})

test("who may need somebody stands out, and the Forge shows each design as a card", async () => {
  // Two learners work in a Course; the days pass, and one of them has gone quiet.
  await p.maya.goto("/courses/linux-first-steps")
  await p.maya.getByRole("link", { name: /Start Course/ }).click()
  await expect(p.maya).toHaveURL(/linux-first-steps\//)
  await p.omar.goto("/courses/linux-first-steps")
  await p.omar.getByRole("link", { name: /Start Course/ }).click()
  await expect(p.omar).toHaveURL(/linux-first-steps\//)
  await p.ines.route("**/api/teaching/active", async (r) => {
    const a = await r.fetch(), rows = (await a.json()) as { id: number; lastActivity: string; tries?: number }[]
    for (const x of rows) if (x.id === id.maya) x.lastActivity = inDays(-8)
    await r.fulfill({ response: a, json: rows })
  })
  await p.ines.goto("/teach/active")
  await expect(main(p.ines).getByRole("region", { name: "May need you" })).toContainText("Maya Lindholm")
  await expect(main(p.ines).getByRole("region", { name: "Under way" })).toContainText("Omar Haddad")
  await look(p.ines, "active")
  await page.goto("/forge/ranges")
  await expect(main(page).getByText("Kali desktop").first()).toBeVisible()
  await look(page, "forge-ranges")
  await main(page).locator("summary").filter({ hasText: "More" }).first().click()
  await shots(page, "forge-ranges-more", async () => { // it opens inside the page at every width
    const more = main(page).locator("details.more")
    await more.evaluate((e: HTMLDetailsElement) => { e.open = false })
    await more.locator("summary").click()
  })
})
