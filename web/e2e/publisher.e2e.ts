import { copyFileSync, mkdirSync } from "node:fs"
import { chromium, expect, request, type APIRequestContext, type Browser, type Page } from "@playwright/test"
import { app, site, test } from "./server"
import { admin, approveAlone, publishToAll } from "./staff"

// A publisher's AU on the publisher site, in a real browser, for two Trainees and two versions. The site is
// another port of Guildhall's host, as Guildhall serves it by default; each launch has a path of its own there.

const password = "trainee password 1"
const slug = "publisher-demo"

// baseOf is where a launch is served: the site and the launch's own label.
const baseOf = (url: string) => url.split("/").slice(0, 4).join("/")

test.describe.configure({ mode: "serial" })
let browser: Browser
let staff: APIRequestContext
const people: Record<string, APIRequestContext> = {}

async function json(r: Awaited<ReturnType<APIRequestContext["get"]>>, status: number) {
  const body = await r.text()
  expect(r.status(), body).toBe(status)
  return body ? JSON.parse(body) : undefined
}

// release publishes a version of the publisher's ZIP, which everyone who has not passed goes on with.
async function release(version: string) {
  const dir = `${process.env.GUILDHALL_CONTENT_DIR}/courses/${slug}`
  mkdirSync(dir, { recursive: true })
  copyFileSync(`${process.env.GUILDHALL_FIXTURES}/${version}.zip`, `${dir}/cmi5.zip`)
  await publishToAll(staff, `courses/${slug}`)
}

async function launch(who: string, au = 0): Promise<string> {
  const l = await json(await people[who].post(`/api/learn/courses/${slug}/aus/${au}/launch`, { data: { cookiesApart: true } }), 201)
  expect(l.url).toMatch(new RegExp(`^${site}/[a-z2-7]{26}/handoff/[A-Z2-7]{26}$`))
  return l.url
}

test.beforeAll(async () => {
  browser = await chromium.launch()
  staff = await request.newContext({ baseURL: app })
  await json(await staff.post("/api/setup", { data: { token: process.env.GUILDHALL_SETUP_TOKEN, ...admin } }), 201)
  await json(await staff.post("/api/login", { data: admin }), 200)
  await approveAlone(staff)
  for (const who of ["ada", "bo"]) {
    const invite = await json(await staff.post("/api/invites", { data: { list: `${who}@example.com` } }), 201)
    people[who] = await request.newContext({ baseURL: app })
    await json(await people[who].post("/api/invite/accept", { data: { token: invite.people[0].url.split("#")[1], password } }), 200)
  }
  await release("v1")
  const all = await json(await staff.get("/api/people"), 200)
  const ids = all.filter((p: { email: string }) => /^(ada|bo)@/.test(p.email)).map((p: { id: number }) => p.id)
  await json(await staff.post("/api/assignments", { data: { kind: "course", slug, personIds: ids } }), 201)
})

test.afterAll(async () => {
  await browser?.close()
})

// opened opens who's handoff in a browser of its own with their login, as the Learn page does in a window of its own.
async function opened(who: string, handoff = ""): Promise<Page> {
  handoff ||= await launch(who)
  const page = await (await browser.newContext({ storageState: await people[who].storageState() })).newPage()
  const res = await page.goto(handoff)
  expect(res?.status()).toBe(200)
  return page
}

test("a publisher's AU plays on its own path: query kept, one fetch, no service worker, a lease for that path", async () => {
  const handoff = await launch("ada")
  const page = await opened("ada", handoff)
  const here = new URL(page.url()), base = baseOf(handoff)
  expect(here.origin + here.pathname).toBe(`${base}/content/lesson%20one/index.html`)
  await expect(page.getByRole("heading", { name: "Lesson one v1" })).toBeVisible()
  // The AU's own query and the launch parameters, endpoint and fetch on this path.
  const q = await page.evaluate(() => Object.fromEntries(new URLSearchParams(location.search)))
  expect(q.section).toBe("1")
  expect(q.mode).toBe("framed")
  expect(q.endpoint).toBe(`${base}/lrs`)
  expect(q.fetch).toBe(`${base}/fetch`)
  expect(JSON.parse(q.actor).account.homePage).toBe("https://guildhall.invalid/person")
  expect(q.registration).toMatch(/^[0-9a-f-]{36}$/)
  expect(q.activityId).toBeTruthy()
  expect(Object.keys(q).sort()).toEqual(["activityId", "actor", "endpoint", "fetch", "mode", "registration", "section"])
  // The cmi5 fetch: a token once, then the "already in use" error, both 200 JSON.
  const fetches = await page.evaluate(async (u) => {
    const one = await fetch(u, { method: "POST" })
    const two = await fetch(u, { method: "POST" })
    return [one.status, await one.json(), two.status, await two.json()]
  }, q.fetch)
  expect(fetches[0]).toBe(200)
  expect(fetches[1]["auth-token"]).toMatch(/^[A-Za-z0-9+/=]{40,}$/)
  expect(fetches[2]).toBe(200)
  expect(fetches[3]["error-code"]).toBe("1")
  // A media range, from the leased version.
  const range = await page.evaluate(async () => {
    const r = await fetch("media.bin", { headers: { Range: "bytes=2-5" } })
    return [r.status, await r.text()]
  })
  expect(range).toEqual([206, "2345"])
  // No service worker can take the site, though the package holds a script that would be one.
  const sw = await page.evaluate(() => navigator.serviceWorker.register("../shared/player.js").then(() => "registered", (e) => String(e)))
  expect(sw).toContain("403")
  // The lease is this path's alone, Secure and out of the page's reach.
  const cookies = (await page.context().cookies()).filter((c) => c.name !== "__Host-Http-guildhall_session")
  expect(cookies.map((c) => [c.name, c.path, c.secure, c.httpOnly])).toEqual([["guildhall-lease", new URL(base).pathname + "/", true, true]])
  expect(await page.evaluate(() => document.cookie)).toBe("")
  // The handoff works once.
  const replay = await page.context().newPage()
  expect((await replay.goto(handoff))?.status()).toBe(403)
  await replay.close()

  // Another Trainee's browser gets nothing of it, and their own launch has another path.
  const bo = await opened("bo")
  expect(baseOf(bo.url())).not.toBe(base)
  expect((await bo.goto(page.url()))?.status()).toBe(403)
  expect((await bo.goto(`${base}/content/lesson%20one/media.bin`))?.status()).toBe(403)
  await bo.context().close()

  // Relaunching ends the earlier launch: its page no longer loads, the new one does.
  const again = await opened("ada")
  expect((await page.reload())?.status()).toBe(403)
  await page.context().close()

  // A new version replaces the old for ordinary learning: the open page's lease ends, a new launch plays v2.
  await release("v2")
  expect((await again.reload())?.status()).toBe(403)
  await again.context().close()
  const v2 = await opened("ada")
  await expect(v2.getByRole("heading", { name: "Lesson one v2" })).toBeVisible()
  await v2.context().close()
})

// As the Learn page will: the person's browser is on Guildhall's site and opens the handoff in a window of its own, with
// no opener and no referrer, by a link and by window.open. The entry loads at once, with no retry or reload.
for (const how of ["a link", "window.open"]) {
  test(`opened from Guildhall's page by ${how}, the AU loads at once`, async () => {
    const context = await browser.newContext({ storageState: await people.bo.storageState() })
    const statuses: number[] = []
    context.on("response", (r) => {
      if (r.url().startsWith(site)) statuses.push(r.status())
    })
    const page = await context.newPage()
    await page.goto(app + "/")
    const handoff = await launch("bo")
    const opened = context.waitForEvent("page")
    if (how === "a link") {
      await page.evaluate((u) => {
        const a = document.createElement("a")
        a.href = u
        a.target = "_blank"
        a.rel = "noopener noreferrer"
        a.textContent = "Open the AU"
        document.body.append(a)
      }, handoff)
      await page.getByRole("link", { name: "Open the AU" }).click()
    } else {
      await page.evaluate((u) => void window.open(u, "_blank", "noopener,noreferrer"), handoff)
    }
    const au = await opened
    await expect(au.getByRole("heading", { name: /Lesson one v/ })).toBeVisible()
    expect(baseOf(au.url())).toBe(baseOf(handoff))
    expect(statuses.slice(0, 2)).toEqual([303, 200])
    expect(statuses).not.toContain(403)
    const token = await au.evaluate(async () => (await (await fetch(new URLSearchParams(location.search).get("fetch")!, { method: "POST" })).json())["auth-token"])
    expect(token).toMatch(/^[A-Za-z0-9+/=]{40,}$/)
    const cookies = await context.cookies()
    expect(cookies.filter((c) => c.name === "guildhall-lease").map((c) => [c.path, c.secure, c.httpOnly, c.sameSite])).toEqual([[new URL(baseOf(handoff)).pathname + "/", true, true, "Lax"]])
    const replay = await context.newPage()
    expect((await replay.goto(handoff))?.status()).toBe(403)
    await context.close()
  })
}

// The link of a launch is its login's alone, so a link passed on opens in no browser but the one that launched: not signed
// in, not as someone else, and not as the same person signed in there too. Then it still opens where it was launched.
test("a launch link opens only in the browser that launched it", async () => {
  const handoff = await launch("ada")
  const second = await request.newContext({ baseURL: app })
  await json(await second.post("/api/login", { data: { email: "ada@example.com", password } }), 200)
  for (const storageState of [undefined, await people.bo.storageState(), await second.storageState()]) {
    const context = await browser.newContext({ storageState })
    const page = await context.newPage()
    expect((await page.goto(handoff))?.status()).toBe(403)
    await expect(page.getByText("Open the Course from Guildhall in this browser")).toBeVisible()
    expect((await context.cookies()).filter((c) => c.name === "guildhall-lease")).toEqual([])
    await context.close()
  }
  await second.dispose()
  const page = await opened("ada", handoff)
  await expect(page.getByRole("heading", { name: /Lesson one v/ })).toBeVisible()
  await page.context().close()
})

// The AU's page speaks cmi5 through its own path: LaunchData, preferences, initialized, a slide, a
// question, the video profile's initialized on the video's own ID and a bookmark are taken; a verb only the
// LMS sends, a statement read, another AU's state and a terminated without its duration are refused; after
// terminated nothing more is taken. The content
// policy keeps the page from reaching another origin, and nothing outside the site may frame it.
test("a publisher's AU talks cmi5 only for itself, and only to its own site", async () => {
  const page = await opened("ada")
  const other = await opened("bo")
  const otherBase = baseOf(other.url())
  const violations: string[] = []
  page.on("console", (m) => { if (m.text().includes("Content Security Policy")) violations.push(m.text()) })
  const got = await page.evaluate(async ([otherBase, app]) => {
    const q = new URLSearchParams(location.search)
    const tok = (await (await fetch(q.get("fetch")!, { method: "POST" })).json())["auth-token"]
    const ep = q.get("endpoint")!, actor = q.get("actor")!, reg = q.get("registration")!, act = q.get("activityId")!
    const H = { "X-Experience-API-Version": "1.0.3", Authorization: "Basic " + tok }
    const state = (id: string, activity = act) => `${ep}/activities/state?` + new URLSearchParams({ stateId: id, activityId: activity, agent: actor, registration: reg })
    const out: Record<string, unknown> = {}
    const ldRes = await fetch(state("LMS.LaunchData"), { headers: H })
    const ld = await ldRes.json()
    out.launchData = [ldRes.status, ld.launchMode]
    out.preferences = (await fetch(`${ep}/agents/profile?` + new URLSearchParams({ profileId: "cmi5LearnerPreferences", agent: actor }), { headers: H })).status
    const send = async (verb: string, object: string, category?: string, result?: object) => {
      const context = JSON.parse(JSON.stringify(ld.contextTemplate))
      context.registration = reg
      if (category) context.contextActivities.category = [{ id: category }]
      const st = { id: crypto.randomUUID(), actor: JSON.parse(actor), verb: { id: verb }, object: { id: object }, timestamp: new Date().toISOString(), context, ...(result ? { result } : {}) }
      return (await fetch(`${ep}/statements?statementId=${st.id}`, { method: "PUT", headers: { ...H, "Content-Type": "application/json" }, body: JSON.stringify(st) })).status
    }
    const v = "http://adlnet.gov/expapi/verbs/", cmi5 = "https://w3id.org/xapi/cmi5/context/categories/cmi5"
    out.initialized = await send(v + "initialized", act, cmi5)
    out.slide = await send(v + "experienced", act + "/slide/rocks")
    out.question = await send("http://adlnet.gov/expapi/verbs/answered", act + "/test/t1/question/q1")
    out.video = await send(v + "initialized", "https://example.com/vid/id1924", "https://w3id.org/xapi/video")
    out.satisfied = await send("https://w3id.org/xapi/adl/verbs/satisfied", act)
    out.read = (await fetch(`${ep}/statements?` + new URLSearchParams({ registration: reg }), { headers: H })).status
    out.otherState = (await fetch(state("bookmark", act.replace(/\/au\/0$/, "/au/1")), { headers: H })).status
    out.bookmark = (await fetch(state("bookmark"), { method: "PUT", headers: { ...H, "Content-Type": "application/json", "If-None-Match": "*" }, body: '{"page":3}' })).status
    out.bookmarkRead = await (await fetch(state("bookmark"), { headers: H })).text()
    out.otherLaunch = (await fetch(`${otherBase}/content/wrap.html`)).status
    out.elsewhere = await fetch(`${app}/api/me`).then(() => "reached", (e) => String(e))
    out.noDuration = await send(v + "terminated", act, cmi5)
    out.terminated = await send(v + "terminated", act, cmi5, { duration: "PT1M" })
    out.late = await send(v + "experienced", act + "/slide/late")
    return out
  }, [otherBase, app])
  expect(got).toEqual({
    launchData: [200, "Normal"], preferences: 404, initialized: 204, slide: 204, question: 204, video: 204,
    satisfied: 403, read: 403, otherState: 403, bookmark: 204, bookmarkRead: '{"page":3}',
    otherLaunch: 403, elsewhere: "TypeError: Failed to fetch", noDuration: 403, terminated: 204, late: 403,
  })
  expect(violations.join("\n")).toContain("connect-src")
  // Nothing outside the site may frame the AU's page.
  const framer = await (await browser.newContext()).newPage()
  const refused: string[] = []
  framer.on("console", (m) => { if (m.text().includes("frame-ancestors")) refused.push(m.text()) })
  await framer.setContent(`<iframe src="${other.url()}"></iframe>`)
  await expect.poll(() => refused.length).toBeGreaterThan(0)
  await framer.context().close()
  await page.context().close()
  await other.context().close()
})

// Safari and older browsers take a script's __Host-Http- cookie, so a package on this host name could plant a login
// there. The Course page tries it first: nothing launches, the row says which browsers do, and the try leaves nothing.
test("a browser that lets a script set the login's kind of cookie opens no package", async () => {
  const context = await browser.newContext({ storageState: await people.ada.storageState() })
  await context.addInitScript(() => {
    const real = Object.getOwnPropertyDescriptor(Document.prototype, "cookie")!
    let planted = ""
    Object.defineProperty(document, "cookie", {
      get: () => [real.get!.call(document), planted].filter(Boolean).join("; "),
      set: (c: string) => { if (c.startsWith("__Host-Http-")) planted = c.includes("Max-Age=0") ? "" : c.split(";")[0]; else real.set!.call(document, c) },
    })
  })
  const page = await context.newPage()
  const reached: string[] = []
  context.on("request", (r) => { if (r.url().startsWith(site)) reached.push(r.url()) })
  await page.goto(`${app}/courses/${slug}`)
  const answer = page.waitForResponse((r) => /\/aus\/0\/launch$/.test(r.url()))
  await page.getByRole("button", { name: "Open How rocks form in a new window" }).click()
  expect((await answer).status()).toBe(409)
  await expect(page.getByRole("alert")).toHaveText(/cannot keep a publisher's Course apart from your login.*current Chrome, Edge or Firefox.*separate address/)
  await expect.poll(() => context.pages().length).toBe(1)
  expect(await page.evaluate(() => document.cookie)).not.toContain("probe")
  expect(reached).toEqual([])
  await context.close()
})

// A package's script against the person signed in to Guildhall in the same browser, with the site's policy and without it:
// it cannot read, plant or replace their login, read Guildhall's answers or storage, act through its API, or look
// into its pages. A later launch starts with nothing an earlier package stored.
for (const bypassCSP of [false, true]) {
  test(`a package's script cannot reach the person's session, ${bypassCSP ? "even without the content policy" : "with the content policy"}`, async () => {
    const context = await browser.newContext({ bypassCSP, storageState: await people.bo.storageState() })
    const mine = await context.newPage()
    await mine.goto(app + "/")
    await mine.evaluate(() => localStorage.setItem("mine", "kept"))
    const session = async () => (await context.cookies()).filter((c) => c.name.endsWith("guildhall_session"))
    const before = await session()
    expect(before.map((c) => [c.name, c.path, c.httpOnly])).toEqual([["__Host-Http-guildhall_session", "/", true]])
    const page = await context.newPage()
    await page.goto(await launch("bo"))
    const got = await page.evaluate(async (app) => {
      const name = "__Host-Http-guildhall_session"
      const out: Record<string, unknown> = { cookie: document.cookie }
      document.cookie = name + "=evil; Path=/; Secure"
      document.cookie = name + "=evil; Path=/api; Secure"
      document.cookie = "__Host-Http-guildhall_oidc=evil; Path=/; Secure"
      document.cookie = "=" + name + "=evil; Path=/; Secure" // without a name, it would be sent just the same
      out.planted = document.cookie
      const tried = (p: Promise<unknown>) => p.then(() => "sent", (e) => String(e))
      out.read = await tried(fetch(app + "/api/me", { credentials: "include" }))
      out.write = await tried(fetch(app + "/api/logout", { method: "POST", credentials: "include" }))
      await tried(fetch(app + "/api/logout", { method: "POST", credentials: "include", mode: "no-cors" }))
      const form = document.createElement("form")
      form.action = app + "/api/logout"
      form.method = "POST"
      const sink = document.createElement("iframe")
      sink.name = form.target = "sink"
      document.body.append(sink, form)
      form.submit()
      const frame = document.createElement("iframe")
      frame.src = app + "/"
      document.body.append(frame)
      await new Promise((r) => setTimeout(r, 1000))
      const look = (w: Window | null) => { try { return w!.document.body.innerHTML } catch (e) { return (e as Error).name } }
      out.framed = look(frame.contentWindow)
      const win = window.open(app + "/")
      await new Promise((r) => setTimeout(r, 1000))
      out.opened = win ? look(win) : "no window"
      out.storage = localStorage.getItem("mine")
      localStorage.setItem("left", "behind")
      return out
    }, app)
    expect(got).toEqual({
      cookie: "", planted: "", read: "TypeError: Failed to fetch", write: "TypeError: Failed to fetch",
      framed: "SecurityError", opened: expect.stringMatching(/^(SecurityError|TypeError|no window)$/), storage: null,
    })
    expect(await session()).toEqual(before)
    const me = await mine.evaluate(async () => { const r = await fetch("/api/me"); return [r.status, (await r.json()).email] })
    expect(me).toEqual([200, "bo@example.com"])
    await page.goto(await launch("bo"))
    expect(await page.evaluate(() => localStorage.getItem("left"))).toBeNull()
    expect(await mine.evaluate(() => localStorage.getItem("mine"))).toBe("kept")
    // The jar holds some 180 cookies of a host, so a package that fills it can push the login out: the person signs in
    // again. It still cannot put another in its place.
    const flooded = await page.evaluate(async () => {
      for (let i = 0; i < 600; i++) document.cookie = `flood${i}=1; Path=/; Secure`
      await new Promise((r) => setTimeout(r, 300))
      document.cookie = "__Host-Http-guildhall_session=evil; Path=/; Secure"
      return document.cookie.includes("evil")
    })
    expect(flooded).toBe(false)
    expect((await session()).filter((c) => c.value !== before[0].value)).toEqual([])
    await context.close()
  })
}
