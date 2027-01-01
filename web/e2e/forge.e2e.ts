import type { Imported, Source } from "../src/api/types"
import { execFileSync } from "node:child_process"
import { mkdirSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approveAlone, editContent, nav, onAdminPage, page, post, part, person, publish, shots, stands, upload, openPerson } from "./staff"

// The Forge: a project from its first draft to a release, the second person who approves it, a Range Unit's test run,
// who gets a newer release, a linked repository, and API keys. catalog.e2e.ts publishes a Range design.

let slugPage = "" // the project's page

const outline = (name: string | RegExp) => page.getByRole("navigation", { name: "Units" }).getByRole("button", { name })
const text = () => page.getByRole("textbox", { name: "Page" })
const save = () => page.getByRole("button", { name: "Save", exact: true })
const start = "courses/linux-triage/start.md"

onAdminPage(async () => {
  await publish(page.request, "blueprints/kali-desktop", "E")
  const s = await (await page.request.get("/api/settings")).json()
  await post("/api/settings", { ...s, secondPerson: true }) // as on a fresh install
})

test("a new project is drafted, checked, compared and restored", async () => {
  test.setTimeout(300_000)
  await nav(page, "Forge", /^Courses/)
  await page.getByRole("button", { name: "New Course" }).click()
  await checkAll(page, "New Course window")
  await page.getByLabel("Title").fill("Linux triage")
  await page.getByLabel("Short name").fill("linux-triage")
  await page.getByRole("button", { name: "Create draft" }).click()
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/linux.triage/i)
  slugPage = new URL(page.url()).pathname
  await expect(text()).toContainText("Write the first page.")
  await checkAll(page, "a draft")
  await shots(page, "forge-draft")
  await page.getByRole("button", { name: "Markdown", exact: true }).click()
  await text().fill("# Start here\n\nLook at the logs.\n")
  await page.getByRole("button", { name: "As a learner" }).click()
  await expect(page.getByRole("region", { name: "What the learner reads" })).toContainText("Look at the logs.")
  await page.getByLabel("What changed").fill("A first page")
  // Another part of the page keeps what is not saved, and says so.
  await part(page, "Test runs").click()
  await expect(stands()).toContainText("Next: save your changes.")
  await part(page, "Edit").click()
  await expect(text()).toHaveText("# Start hereLook at the logs.")
  await save().click()
  await expect(page.getByText("Saved as revision 2.")).toBeVisible()
  await outline("Revisions").click()
  await expect(page.getByRole("list", { name: "Revisions" })).toContainText("A first page")
  await page.getByRole("button", { name: "Changes in revision 2" }).click()
  await expect(page.getByRole("region", { name: `Changes to ${start}` })).toContainText("+ Look at the logs.")
  await checkAll(page, "two revisions compared")

  // Someone saved meanwhile: both versions show, and nothing of theirs is overwritten unasked.
  const id = Number(slugPage.split("/").pop())
  await outline("Files").click()
  await page.getByRole("button", { name: start }).first().click()
  const file = page.getByRole("textbox", { name: start })
  await file.fill("mine")
  await checkAll(page, "a file as text")
  await post(`/api/forge/projects/${id}/save`, { base: 2, note: "Meanwhile", files: { [start]: btoa("# Start here\n\nLook at the logs first.\n") }, deleted: [] })
  await save().click()
  const both = page.getByRole("dialog", { name: "You changed start.md too" })
  await expect(both.getByRole("region", { name: `Changes to ${start}` })).toContainText("- Look at the logs first.")
  await checkAll(page, "a save that came second")
  await both.getByRole("button", { name: "Keep editing" }).click()
  await expect(file).toHaveText("mine")
  await save().click()
  await both.getByRole("button", { name: /^Use saved revision \d+$/ }).click()
  await expect(file).toHaveText(/Look at the logs first\./)

  // Check names the file, and a restore brings the last good revision back.
  await page.getByRole("button", { name: "courses/linux-triage/course.yml" }).first().click()
  const yaml = page.getByRole("textbox", { name: "courses/linux-triage/course.yml" })
  await yaml.fill(`${(await yaml.locator(".cm-line").allTextContents()).join("\n")}bogus: 1\n`)
  await outline("Revisions").click()
  await expect(page.getByText("Save or discard your changes before restoring a revision.")).toBeVisible()
  await expect(page.getByRole("button", { name: "Restore revision 2" })).toBeDisabled()
  await shots(page, "forge-dirty-revisions")
  await save().click()
  await expect(page.getByText("Saved as revision 4.")).toBeVisible()
  await expect(page.getByRole("list", { name: "Problems" })).toContainText("bogus")
  await checkAll(page, "a draft with a problem")
  await shots(page, "forge-problem")
  await stands().getByRole("button", { name: "Fix 1 problem" }).click()
  await expect(yaml).toBeVisible()
  await outline("Revisions").click()
  await page.getByRole("button", { name: "Restore revision 3" }).click()
  await page.getByRole("dialog").getByRole("button", { name: "Restore" }).click()
  await expect(page.getByRole("dialog")).toBeHidden()
  await expect(page.getByRole("list", { name: "Problems" })).toHaveCount(0)

  // Clearing the old ones asks first, and leaves the newest and the first of its maker, each with what it changed.
  await outline("Revisions").click()
  const list = page.getByRole("list", { name: "Revisions" })
  await expect(list.getByRole("listitem")).toHaveCount(5)
  await shots(page, "forge-revisions")
  await page.getByRole("button", { name: "Clear old revisions" }).click()
  const ask = page.getByRole("dialog", { name: "Clear old revisions?" })
  await expect(ask).toContainText("They go for good")
  await checkAll(page, "Clear old revisions window")
  await shots(page, "forge-clear")
  await page.keyboard.press("Enter") // on Cancel
  await expect(ask).toBeHidden()
  await expect(list.getByRole("listitem")).toHaveCount(5)
  await page.getByRole("button", { name: "Clear old revisions" }).click()
  await ask.getByRole("button", { name: "Clear old revisions" }).click()
  await expect(page.getByRole("status").filter({ hasText: /^Cleared 3 revisions, \d+ kB\.$/ })).toBeVisible()
  await expect(list.getByRole("listitem")).toHaveCount(2)
  await page.getByRole("button", { name: "Changes in revision 5" }).click()
  await expect(page.getByRole("region", { name: `Changes to ${start}` })).toContainText("+ Look at the logs first.")
  await checkAll(page, "revisions after a clearing")
})

test("whoever made a release cannot approve it, and an install with nobody else is told where to change that", async () => {
  test.setTimeout(240_000)
  await expect(stands()).toContainText("Someone else has to approve it, and nobody else here can.")
  await expect(stands().getByRole("link")).toHaveText(["Let me publish on my own", "Invite someone"])
  // A release that waits already says the same.
  const at = `/api${slugPage}`
  const r = await (await post(`${at}/release`, { base: 5 })).json()
  await post(`/api/forge/releases/${r.id}/review/submit`, { note: "Played it in Preview." })
  await expect(stands().getByText("Waiting for review")).toBeVisible({ timeout: 15_000 })
  await expect(stands()).toContainText("nobody else here can")
  await expect(page.getByRole("button", { name: "Approve and publish" })).toHaveCount(0)
  await checkAll(page, "a review nobody can approve")
  await shots(page, "forge-nobody")
  await stands().getByRole("link", { name: "Let me publish on my own" }).click()
  await expect(page.getByLabel("A second person approves every release")).toBeChecked()
  await checkAll(page, "Settings with the second person")
})

test("an Author who is no staff works in the Forge, and approves what someone else made", async ({ browser }) => {
  test.setTimeout(240_000)
  const { people: [{ url }] } = (await (await post("/api/invites", { list: "ann@example.com" })).json()) as { people: { url: string }[] }
  const ann: Page = await (await browser.newContext()).newPage()
  const password = "author horse battery"
  expect((await ann.request.post("/api/invite/accept", { data: { token: url.split("#")[1], password } })).ok()).toBe(true)
  await openPerson(page, "ann@example.com")
  await page.getByLabel("Role of ann@example.com").selectOption("Author")
  await expect(page.getByLabel("Role of ann@example.com")).toHaveValue("Author")
  await ann.goto("/")
  await nav(ann, "Forge", /^Releases/)
  await expect(ann.getByRole("navigation", { name: "Sites" }).getByRole("link")).toHaveText([/^Learn/, /^Arena/, /^Forge/])
  await ann.getByRole("link", { name: /^Linux triage/ }).click()
  await expect(ann.getByText("Played it in Preview.")).toBeVisible()
  await expect(ann.getByRole("region", { name: `Changes to ${start}` })).toContainText("+ Look at the logs first.")
  await checkAll(ann, "a review by the second person")
  await shots(ann, "forge-review")
  // Sent back, it needs a reason, which its maker reads; the next release is approved.
  await ann.getByRole("button", { name: "Send it back" }).click()
  const back = ann.getByRole("dialog", { name: "Send it back?" })
  await expect(back.getByRole("button", { name: "Send it back" })).toBeDisabled()
  await back.getByLabel("What has to change").fill("Say which logs.")
  await checkAll(ann, "Send it back window")
  await back.getByRole("button", { name: "Send it back" }).click()
  await expect(back).toBeHidden()
  await page.goto(slugPage)
  await expect(stands()).toContainText("It was sent back: Say which logs.")
  await expect(stands()).toContainText("Next: ann approves it.")
  await stands().getByRole("button", { name: "Send to review" }).click()
  const send = page.getByRole("dialog", { name: "Send it to review?" })
  await send.getByLabel("Note for the reviewer").fill("It says so now.")
  await checkAll(page, "the window that sends to review")
  await send.getByRole("button", { name: "Send to review" }).click()
  await expect(stands().getByText("Waiting for review")).toBeVisible()
  await expect(stands()).toContainText("Next: ann approves it. You made it, so you cannot.")
  await expect(stands().getByRole("button")).toHaveText(["Take it back"])
  await checkAll(page, "a review someone else decides on")
  await shots(page, "forge-others")
  await ann.goto(slugPage)
  // Whether everyone can take it is an Admin's to say.
  await expect(ann.getByText("Only people it is assigned to can take it, until an Admin opens it to everyone.")).toBeVisible()
  await expect(ann.getByRole("radio")).toHaveCount(0)
  await ann.getByRole("button", { name: "Approve and publish" }).click()
  await expect(stands(ann).getByText("Published", { exact: true })).toBeVisible()
  await expect(stands(ann)).toContainText("Learners take release 1.")
  await part(ann, "Releases").click()
  // The release that was sent back gave its number to the one that is live.
  await expect(ann.getByRole("list", { name: "Releases" }).getByRole("listitem").locator("b:first-child")).toHaveText(["Release 1", "Unreleased"])
  await checkAll(ann, "a published project")
  // The Library shows an Author what is live, to read and download, and who may do more.
  await ann.getByRole("link", { name: "View published release" }).click()
  await expect(ann.getByRole("region", { name: /^Page:/ }).first()).toContainText("Look at the logs first.")
  await expect(ann.getByText("Only an Admin can retire a Course.")).toBeVisible()
  await expect(ann.getByRole("button", { name: "Retire" })).toHaveCount(0)
  await expect(ann.getByRole("link", { name: "cmi5 package" })).toHaveAttribute("download", "")
  await expect(ann.getByRole("link", { name: "Open editor" })).toHaveAttribute("href", slugPage)
  await checkAll(ann, "a Course in the Library, as an Author")
  await ann.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "All versions" }).click()
  await ann.getByRole("navigation", { name: "Courses" }).getByRole("link", { name: "Range designs" }).click()
  await ann.getByRole("link", { name: /^Kali desktop/ }).click()
  await expect(ann.getByText("Only an Instructor or an Admin can retire a Range design.")).toBeVisible()
  await checkAll(ann, "a Range design in the Library, as an Author")
  // An Instructor alone has no Forge.
  await openPerson(page, "ann@example.com")
  await page.getByLabel("Role of ann@example.com").selectOption("Instructor")
  await expect(page.getByLabel("Role of ann@example.com")).toHaveValue("Instructor")
  await ann.goto("/forge/projects")
  await expect(ann.getByRole("heading", { level: 1, name: "You cannot open Forge" })).toBeVisible()
  await ann.context().close()
})

test("people stay on the release they have until an Instructor gives them the newer one", async () => {
  test.setTimeout(240_000)
  await approveAlone(page.request)
  const me = ((await (await page.request.get("/api/people")).json()) as { id: number; email: string }[]).find((p) => p.email === "admin@example.com")!
  await post("/api/assignments", { kind: "course", slug: "linux-triage", personIds: [me.id] })
  const at = `/api/forge/projects/${slugPage.split("/").pop()}`
  const { project } = (await (await page.request.get(at)).json()) as { project: { revision: number } }
  await post(`${at}/save`, { base: project.revision, note: "More", files: { [start]: btoa("# Start here\n\nLook at the journal.\n") }, deleted: [] })
  const r = await (await post(`${at}/release`, { base: project.revision + 1 })).json()
  await post(`/api/forge/releases/${r.id}/review/submit`, { note: "" })
  await post(`/api/forge/releases/${r.id}/review/approve`, { digest: r.digest })
  await page.goto("/teach/assignments")
  await expect(page.getByText("Newer release out")).toBeVisible()
  await page.getByRole("link", { name: "Linux triage", exact: true }).click()
  await page.getByRole("button", { name: "See what changed" }).click()
  await expect(page.getByRole("list", { name: "Changed files" })).toContainText("+ Look at the journal.")
  await checkAll(page, "an Assignment with a newer release")
  await shots(page, "assignment-newer")
  await page.getByRole("button", { name: /^Give people release / }).click()
  const ask = page.getByRole("dialog", { name: /^Who gets release \d+ of Linux triage/ })
  await expect(ask).toContainText("a started Exam never moves")
  await checkAll(page, "the window of who gets it")
  await shots(page, "move-window")
  await ask.getByLabel(/Everyone who has not passed/).check()
  await ask.getByRole("button", { name: /^Give release / }).click()
  await expect(ask).toBeHidden()
  await expect(page.getByRole("status").filter({ hasText: "Whoever starts from now on gets" })).toBeVisible()
  await expect(page.getByText("A newer release is out")).toHaveCount(0)
})

test("a Range Unit's test run fails on the untouched Range, and passes after the solution", async () => {
  test.setTimeout(240_000)
  const { projectId } = await upload(page.request, "courses/first-flag")
  await page.goto(`/forge/projects/${projectId}`)
  const runs = page.getByRole("list", { name: "Test runs" })
  const next = (name: string | RegExp) => expect(page.locator(".btn.primary")).toHaveAccessibleName(name) // one step leads
  await next("Start a test run")
  await expect(stands()).toContainText("GB of RAM")
  await stands().getByRole("button", { name: "Start a test run" }).click()
  await expect(stands().getByText("Being tested")).toBeVisible()
  await expect(runs.getByText("Waiting for your solution")).toBeVisible({ timeout: 45_000 })
  await expect(runs.getByText("Failed, as it must")).toBeVisible()
  await expect(runs.getByRole("link", { name: "Open its Range for flag" })).toHaveAttribute("href", /\/ranges\?range=\d+$/)
  await next("Grade my solution")
  await stands().getByRole("button", { name: "Grade my solution" }).click() // which asks for an answer first
  await expect(runs.getByLabel("Answer to answer")).toBeFocused()
  await runs.getByLabel("Answer to answer").fill("guildhall")
  await checkAll(page, "a test run that waits for the solution")
  await shots(page, "forge-test-run")
  await runs.getByRole("button", { name: "Grade flag" }).click()
  await expect(page.locator(".btn.primary")).toHaveAccessibleName(/^Publish$/, { timeout: 30_000 })
  await expect(runs.getByText("Passed", { exact: true })).toHaveCount(2, { timeout: 30_000 }) // the run, and its Check
  await runs.getByRole("button", { name: /^Destroy it now/ }).click()
  await expect(runs.getByRole("link", { name: "Open its Range for flag" })).toHaveCount(0)
  await stands().getByRole("button", { name: "Publish" }).click()
  const ask = page.getByRole("dialog", { name: /^Publish / })
  await expect(ask).toContainText("Exactly what you tested goes live")
  await expect(ask.getByLabel(/^Why publish it/)).toHaveCount(0)
  await checkAll(page, "the window that publishes")
  await shots(page, "forge-publish-course")
  await ask.getByRole("button", { name: "Publish" }).click()
  await expect(stands().getByText("Published", { exact: true })).toBeVisible()
  await shots(page, "forge-published")
})

test("a repository on an unknown SSH host is linked once its key is confirmed", async () => {
  // Reading Git is the server's, which its own tests cover: this is what the page does with its answers.
  await page.goto("/forge/projects")
  const hostKey = "SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
  const sent: { hostKey: string; url: string; ref: string }[] = []
  await page.route("**/api/forge/sources", async (r) => {
    sent.push(r.request().postDataJSON())
    await r.fulfill(sent.at(-1)!.hostKey ? { status: 200, json: [{ projectId: 1, kind: "course", slug: "linux-triage", revision: 9, new: true }] satisfies Imported[] }
      : { status: 409, json: { error: "git.example.com shows a key nobody confirmed", code: "host_key", hostKey } })
  })
  await page.getByRole("button", { name: "Bring in files" }).click()
  await page.getByRole("button", { name: /^Link a Git repository/ }).click()
  await page.getByLabel("URL").fill("ssh://git@git.example.com/team/courses.git")
  const commit = "0123456789abcdef0123456789abcdef01234567"
  await page.getByLabel("Branch, tag or full commit ID").fill(commit)
  await page.getByLabel("SSH private key").fill("a key")
  await shots(page, "link-repository")
  await checkAll(page, "Link a Git repository window")
  await page.getByRole("button", { name: "Link repository" }).click()
  const ask = page.getByRole("dialog", { name: "Is this the right server?" })
  await expect(ask).toContainText(hostKey)
  await checkAll(page, "host key confirmation")
  await ask.getByRole("button", { name: "Trust it and link" }).click()
  await expect(page.getByRole("dialog")).toHaveCount(0)
  await expect(page.getByText("brought a new revision to 1 project")).toBeVisible()
  expect(sent.map((s) => s.hostKey)).toEqual(["", hostKey])
  expect(sent.map((s) => s.ref)).toEqual([commit, commit])
  await page.unrouteAll({ behavior: "wait" })
  const source = { id: 1, url: "ssh://git@git.example.com/team/courses.git", ref: "main", private: true, hasCredential: true, hostKey, commit: "0123456789abcdef0123456789abcdef01234567", commitAuthor: "Ann <ann@example.com>", commitMessage: "Add the AD lab", pulledAt: "2026-12-20T10:00:00Z", problem: "the host did not answer", linkedBy: "admin@example.com" } satisfies Source
  await page.route("**/api/forge", async (r) => { const res = await r.fetch(); await r.fulfill({ json: { ...(await res.json()), sources: [source] } }) })
  await page.reload()
  await expect(page.getByRole("list", { name: "Linked repositories" })).toContainText("the host did not answer")
  await expect(page.getByText("A commit's author is only what the commit says.")).toBeVisible()
  await checkAll(page, "the Forge with a linked repository")
  await shots(page, "forge")
  await page.unrouteAll({ behavior: "wait" })
})

test("a pull of a linked repository says what it brought, and the project shows what changed", async () => {
  // The repository is the content folder's courses/pulled (folderAsRepository in e2e_test.go).
  const folder = `${process.env.GUILDHALL_CONTENT_DIR}/courses/pulled`
  mkdirSync(folder, { recursive: true })
  writeFileSync(`${folder}/course.yml`, "title: Pulled along\ndescription: From Git.\nunits:\n  - {key: start, title: Start here, page: start.md}\n")
  writeFileSync(`${folder}/start.md`, "# Start\n\nLook at the logs.\n")
  const url = "https://git.example.com/courses/pulled.git"
  await page.goto("/forge/projects")
  await page.getByRole("button", { name: "Bring in files" }).click()
  await page.getByRole("button", { name: /^Link a Git repository/ }).click()
  await page.getByLabel("URL").fill(url)
  await page.getByRole("button", { name: "Link repository" }).click()
  await expect(page.getByText(`${url} brought a new revision to 1 project.`)).toBeVisible()

  const row = page.getByRole("list", { name: "Linked repositories" }).getByRole("listitem").filter({ hasText: url })
  const pull = row.getByRole("button", { name: `Pull ${url}` })
  const commit = row.getByRole("button", { name: /, the commit$/ })
  const whole = row.getByText(/^[0-9a-f]{40}\s*$/)
  await expect(commit).toHaveText(/^[0-9a-f]{12}\.\.\., the commit$/)
  await commit.press("Enter")
  await expect(commit).toBeFocused()
  const first = (await whole.textContent())!
  await pull.click()
  await expect(page.getByText(`${url} holds nothing new.`)).toBeVisible()

  editContent("courses/pulled/start.md", (s) => s.replace("the logs", "the audit log"))
  await pull.click()
  const brought = page.getByRole("link", { name: "pulled", exact: true })
  await expect(page.getByText(`${url} brought a new revision to 1 project.`)).toBeVisible()
  await expect(page.getByText("Course, revision 2")).toBeVisible()
  await expect(whole).not.toHaveText(first)
  const second = (await whole.textContent())!.trim()
  await shots(page, "linked-commit")
  await checkAll(page, "what a pull brought")

  // The project has the commit as its revision, and says line by line what is new in it.
  await brought.click()
  await expect(page.getByText("so it is read-only here")).toBeVisible()
  await expect(page.getByRole("region", { name: "What the learner reads" })).toContainText("Look at the audit log.")
  await outline("Revisions").click()
  const newest = page.getByRole("list", { name: "Revisions" }).getByRole("listitem").first()
  await expect(newest).toContainText(`commit ${second.slice(0, 12)}...`)
  await newest.getByRole("button", { name: /the commit of revision 2$/ }).click()
  await expect(newest).toContainText(`commit ${second}`)
  await shots(page, "linked-revision")
  await newest.getByRole("button", { name: "Changes in revision 2" }).click()
  const changes = page.getByRole("region", { name: "Changes to courses/pulled/start.md" })
  await expect(changes).toContainText("- Look at the logs.")
  await expect(changes).toContainText("+ Look at the audit log.")
  await expect(page.getByRole("region", { name: "Changes to courses/pulled/course.yml" })).toHaveCount(0)
  await checkAll(page, "what a pull changed")
})

test("an agent is set up from the Forge with lines that work, and what it saves shows at once on the open page", async ({ playwright }) => {
  await page.goto("/forge")
  await page.getByRole("button", { name: "Set it up" }).click()
  const ask = page.getByRole("dialog", { name: "Let an AI agent help" })
  await expect(ask).toBeVisible()
  await checkAll(page, "the window that makes an agent's key")
  await ask.getByLabel("Key name").fill("Writer")
  await ask.getByRole("button", { name: "Make a key" }).click()
  const win = page.getByRole("dialog", { name: "Connect your agent" })
  await expect(win.getByRole("status")).toContainText("Writer works now.")
  const key = (await win.getByRole("status").locator("code").textContent())!
  const at = new URL(page.url()).origin
  await expect(win.getByRole("region", { name: "MCP address" }).locator("code")).toHaveText(`${at}/mcp`)
  const skills = await page.request.get((await win.getByRole("link", { name: "Download the guides as skills" }).getAttribute("href"))!)
  expect((await skills.body()).subarray(0, 2).toString()).toBe("PK") // a zip
  await expect(win.getByRole("group", { name: "Your agent" })).toBeHidden()
  await checkAll(page, "an agent's address and key")
  await shots(page, "forge-agent")
  await win.getByText("Show me the commands").click()
  await checkAll(page, "an agent's lines for a terminal")
  await shots(page, "forge-agent-commands")
  // The lines run in a home of their own, with programs in the agents' names that say what they were given. The shell reads
  // them as a terminal without bracketed paste sends them, and the programs swallow all that is typed ahead, as Claude Code does.
  const home = mkdtempSync(join(tmpdir(), "guildhall-agent-"))
  try {
    for (const name of ["claude", "codex", "opencode", "agy"]) writeFileSync(join(home, name), `#!/bin/sh\ncat > /dev/null\necho ${name} "$@"\necho "key ${"$"}{GUILDHALL_API_KEY:-none}"\n`, { mode: 0o755 })
    const run = (typed: string) => execFileSync("bash", [], { input: typed + "\n", encoding: "utf8", env: { HOME: home, PATH: `${home}:${process.env.PATH}` } })
    for (const [agent, added, started] of [
      ["Claude Code", `claude mcp add --scope user --transport http guildhall ${at}/mcp --header Authorization: Bearer \${GUILDHALL_API_KEY}`, `claude\nkey ${key}`],
      ["Codex", `codex mcp add guildhall --url ${at}/mcp --bearer-token-env-var GUILDHALL_API_KEY`, `codex\nkey ${key}`],
      ["Antigravity", `agy mcp add --type http -H Authorization: Bearer ${key} guildhall ${at}/mcp`, "agy"],
      ["opencode", `opencode mcp add guildhall --global --url ${at}/mcp --header Authorization=Bearer {file:~/.config/guildhall/key}`, "opencode"],
    ]) {
      await win.getByRole("button", { name: agent }).click()
      const lines = await Promise.all(["1. Run this once", "2. Start the agent"].map((name) => win.getByRole("group", { name }).textContent()))
      expect(lines.join()).not.toContain(key)
      if (agent !== "Claude Code") writeFileSync(join(home, ".config/guildhall/key"), "an old key", { mode: 0o644 }) // its rights go with it
      expect(run(`${lines[0]}\n${key}`)).toContain(added + "\n")
      if (agent !== "Antigravity") {
        expect(readFileSync(join(home, ".config/guildhall/key"), "utf8")).toBe(key)
        expect(statSync(join(home, ".config/guildhall/key")).mode & 0o777).toBe(0o600)
      }
      expect(run(lines[1]!)).toContain(started)
    }
  } finally {
    rmSync(home, { recursive: true, force: true })
  }
  await win.getByRole("button", { name: "Done" }).click()
  await expect(page.getByText(key)).toHaveCount(0)

  // The agent speaks, and the person's open page follows without a reload.
  const agent = await playwright.request.newContext({ baseURL: at, extraHTTPHeaders: { Authorization: `Bearer ${key}`, "MCP-Protocol-Version": "2025-11-25" } })
  const call = async (name: string, args: object) => {
    const { result } = await (await agent.post("/mcp", { data: { jsonrpc: "2.0", id: 1, method: "tools/call", params: { name, arguments: args } } })).json() as { result: { isError: boolean; content: { text: string }[] } }
    expect(result.isError, result.content[0].text).toBe(false)
    return result.content[0].text
  }
  const project = Number(/^Project (\d+)/.exec(await call("create_project", { kind: "course", name: "by-agent", title: "By an agent" }))![1])
  await page.goto(`/forge/projects/${project}`)
  await expect(page.getByText(/saved by admin with an API key/)).toBeVisible()
  await call("save_files", { project, revision: 1, files: [{ path: "courses/by-agent/start.md", text: "# Start here\n\nRead this.\n" }], note: "The first page" })
  await expect(text()).toContainText("Read this.")
  await outline("Revisions").click()
  await expect(page.getByRole("list", { name: "Revisions" })).toContainText(/The first page.*admin@example.com with an API key/)
  await shots(page, "forge-agent-saved")
  await agent.dispose()

  await page.goto("/profile")
  await page.getByRole("button", { name: "Revoke Writer" }).click()
  await page.getByRole("dialog", { name: "Revoke Writer?" }).getByRole("button", { name: "Revoke key" }).click()
  await expect(page.getByRole("list", { name: "API keys" })).toHaveCount(0)
})

test("an API key is shown once, works on drafts only, and stops when revoked", async ({ playwright }) => {
  await page.goto("/profile")
  await page.getByLabel("Key name").fill("Laptop agent")
  await page.getByRole("button", { name: "Make a key" }).click()
  const made = page.getByRole("status").filter({ hasText: "Laptop agent works now." })
  const key = (await made.locator("code").textContent())!
  const agent = await playwright.request.newContext({ baseURL: new URL(page.url()).origin, extraHTTPHeaders: { Authorization: `Bearer ${key}` } })
  expect((await agent.get("/api/forge")).status()).toBe(200)
  expect((await agent.post("/api/forge/releases/1/review/approve", { data: {} })).status()).toBeGreaterThanOrEqual(401)
  await page.reload()
  await expect(page.getByRole("list", { name: "API keys" })).toContainText("last used")
  await expect(page.getByText(key)).toHaveCount(0)
  await checkAll(page, "Profile with an API key")
  await page.getByRole("button", { name: "Revoke Laptop agent" }).click()
  await page.getByRole("dialog", { name: "Revoke Laptop agent?" }).getByRole("button", { name: "Revoke key" }).click()
  await expect(page.getByRole("list", { name: "API keys" })).toHaveCount(0)
  expect((await agent.get("/api/forge")).status()).toBe(401)
  await agent.dispose()
})

test("a team can publish now or ask one eligible peer", async () => {
  await approveAlone(page.request)
  const reviewer = await person("peer@example.com", { isAuthor: true, isInstructor: true })
  await nav(page, "Forge", /^Courses/)
  await page.getByRole("button", { name: "New Course" }).click()
  await page.getByLabel("Title").fill("Peer review")
  await page.getByLabel("Short name").fill("peer-review")
  await page.getByRole("button", { name: "Create draft" }).click()
  await stands().getByRole("button", { name: "Publish" }).click()
  const dialog = page.getByRole("dialog")
  await expect(dialog.getByRole("button", { name: "Publish now" })).toBeVisible()
  await shots(page, "publish-choice")
  await dialog.getByRole("button", { name: "Request peer review" }).click()
  await dialog.getByLabel("Reviewer", { exact: true }).selectOption("peer@example.com")
  await dialog.getByLabel("Note for the reviewer").fill("Please check the opening.")
  await checkAll(page, "request peer review")
  await shots(page, "choose-reviewer")
  await dialog.getByRole("button", { name: "Send to review" }).click()
  await expect(stands()).toContainText("Waiting for review")
  await reviewer.goto("/forge")
  await expect(reviewer.getByRole("region", { name: "Waiting for you" })).toContainText("Peer review")
  await reviewer.goto(page.url())
  await part(reviewer, "Review").click()
  await expect(reviewer.getByText("Please check the opening.")).toBeVisible()
  await expect(reviewer.getByText("peer@example.com", { exact: true }).first()).toBeVisible()
  await reviewer.context().close()
})

test("a new release of a Range design names the Scenarios that it stops", async () => {
  await approveAlone(page.request)
  const starts = (await (await page.request.get("/api/forge/scenarios/choices")).json()) as { blueprintId: number; courseId?: number }[]
  const start = starts.find((x) => !x.courseId)!
  editContent("blueprints/kali-desktop/range-config.yml", (s) => `${s}\n# One more line.\n`)
  const { projectId } = await upload(page.request, "blueprints/kali-desktop")
  const ask = async () => {
    await page.goto(`/forge/projects/${projectId}`)
    await stands().getByRole("button", { name: "Publish without a test run" }).click()
    await expect(page.getByRole("dialog").getByRole("button", { name: "Publish now" })).toBeVisible()
  }
  await ask()
  await expect(page.getByText(/being available/)).toHaveCount(0) // nothing uses it
  await post("/api/forge/scenarios", { ...start, name: "First look around the harbor office", description: "Look around." })
  await ask()
  await expect(page.getByRole("dialog").getByText("A Scenario stops being available.")).toBeVisible()
  await expect(page.getByRole("list", { name: "Scenarios that stop" }).getByRole("listitem")).toHaveText(["First look around the harbor office"])
  await checkAll(page, "a release that stops a Scenario")
  await shots(page, "release-stops")
})
