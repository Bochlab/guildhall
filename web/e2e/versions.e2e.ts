import { mkdirSync, writeFileSync } from "node:fs"
import { expect, type Locator } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { approvedSeed, editContent, failLudusOnce, finishBuild, inReview, nav, onAdminPage, page, post, shots } from "./staff"

// Several versions of one Range design, Course or Dependency, and a template whose replacement failed.

onAdminPage(async () => {
  const linux = await approvedSeed()
  await post(`/api/courses/${linux}/retire`) // so that its next version is the one the Courses table names
  for (const other of ["first-flag", "final-exam"]) await inReview(page.request, `courses/${other}`) // more than one row in it
})

/** The entries a list shows, by their identity (slug, or kind and name), not their text: each must be there once,
 * and there must be as many as the API has things. */
async function once(entries: Locator, keys: Promise<string[]>, where: string) {
  const shown = await entries.evaluateAll((els) => els.map((e) => (e as HTMLElement).dataset.key ?? ""))
  expect(shown.length, `${where} lists something`).toBeGreaterThan(0)
  expect(shown.filter((k, i) => !k || shown.indexOf(k) !== i), `${where} shows the same thing twice`).toEqual([])
  expect(shown.toSorted(), `${where} shows each thing`).toEqual([...new Set(await keys)].toSorted())
}

/** The identities of every version the API lists at path. */
const keysOf = async (path: string, key: (x: { slug: string; kind: string; name: string }) => string) =>
  ((await (await page.request.get(path)).json()) as { slug: string; kind: string; name: string }[]).map(key)

test("a Range design, Course, or Dependency shows once, with its other versions inside it", async () => {
  test.setTimeout(300_000)
  // A newer Kali desktop, with its xrdp role changed too, beside the Approved one; then another, which replaces it.
  editContent("ansible/roles/guildhall_xrdp/tasks/main.yml", (s) => `${s}\n- name: One more step\n  ansible.builtin.debug: {}\n`)
  let kali = { id: 0, digest: "" }
  for (const v of ["1.0.2", "1.0.3"]) {
    editContent("blueprints/kali-desktop/blueprint.yml", (s) => s.replace(/^version: .*$/m, `version: ${v}`))
    kali = await inReview(page.request, "blueprints/kali-desktop")
  }
  await page.goto("/teach/designs")
  // One card, the Approved version's, saying a newer one is on its way; it opens the Approved one, which leads to the others.
  const card = page.getByRole("listitem").getByRole("link", { name: /^Kali desktop/ })
  await expect(card).toHaveCount(1)
  await expect(card.getByText("New release coming")).toBeVisible()
  await checkAll(page, "Range design cards with a newer release")
  await shots(page, "design-list")
  await once(page.locator("li[data-key]"), keysOf("/api/blueprints", (b) => b.slug), "the Range design cards")
  await page.getByRole("group", { name: "Status" }).getByRole("button", { name: /^Not published yet/ }).click()
  await expect(card).toHaveCount(1)
  await page.getByRole("group", { name: "Status" }).getByRole("button", { name: /^All/ }).click()
  await card.click()
  const drawer = page.getByRole("main")
  await expect(drawer.getByText("kali-desktop v1.0.1")).toBeVisible()
  const versions = drawer.getByRole("list", { name: "Versions" })
  await versions.getByRole("button", { name: "Open v1.0.3" }).click()
  await expect(drawer.getByText("kali-desktop v1.0.3")).toBeVisible()
  await expect(drawer.getByText("tested and reviewed in the Forge")).toBeVisible()
  await expect(drawer.getByRole("link", { name: "Open in the Forge" })).toHaveAttribute("href", /\/forge\/projects\/\d+$/)
  await expect(versions.getByRole("listitem")).toHaveCount(3)
  await expect(drawer.getByRole("group", { name: "Visibility" })).toBeVisible()
  await checkAll(page, "Range design drawer with its versions")
  await shots(page, "design-versions")
  // Any other version opens in the same drawer, as it was recorded. A replaced one changes nothing live.
  await versions.getByRole("button", { name: "Open v1.0.2" }).click()
  await expect(drawer.getByText("kali-desktop v1.0.2")).toBeVisible()
  await expect(drawer.getByText("These hold for every version")).toBeVisible()
  await expect(drawer.getByRole("group", { name: "Visibility" })).toHaveCount(0)
  await checkAll(page, "replaced Range design version")
  await versions.getByRole("button", { name: "Open v1.0.1" }).click()
  await expect(drawer.getByText("kali-desktop v1.0.1")).toBeVisible()
  await expect(drawer.getByRole("button", { name: "Retire" })).toBeVisible()
  await page.goto("/teach/designs")
  await page.getByRole("button", { name: "Table" }).click()
  await once(page.getByRole("region", { name: "Range designs" }).locator("tbody tr"), keysOf("/api/blueprints", (b) => b.slug), "the Range designs table")
  await page.getByRole("button", { name: "Cards" }).click()

  // Two more releases of a Course: the older one is replaced, and the Course shows once.
  for (const title of ["Linux first steps, again", "Linux first steps, once more"]) {
    editContent("courses/linux-first-steps/course.yml", (s) => s.replace(/^title: .*$/m, `title: ${title}`))
    await inReview(page.request, "courses/linux-first-steps")
  }
  // Nobody can be given one that was never published, so Teach leaves it out; the Forge's Library has it.
  await nav(page, "Teach", /^Courses/)
  await expect(page.getByText("No Courses yet")).toBeVisible()
  await nav(page, "Forge", /^Courses/, /^All versions/)
  const submitted = page.getByRole("list", { name: "Courses", exact: true })
  await expect(submitted.locator("li[data-key]").first()).toBeVisible()
  await once(submitted.locator("li[data-key]"), keysOf("/api/courses", (c) => c.slug), "the Courses list")
  const units = submitted.locator("summary").first()
  await units.press("Enter")
  await expect(submitted.locator("details[open] li").first()).toBeVisible()
  await checkAll(page, "Range Units on the Courses list")
  await shots(page, "course-list-units")
  await submitted.getByRole("link", { name: "Linux first steps, once more" }).click()
  const course = page.getByRole("main")
  const courseVersions = course.getByRole("list", { name: "Versions" })
  await expect(courseVersions.getByRole("listitem")).toHaveCount(3)
  await expect(courseVersions.getByRole("listitem").filter({ hasText: "v2" }).getByText("Replaced", { exact: true })).toBeVisible()
  await checkAll(page, "Course drawer with its versions")
  await shots(page, "course-versions")
  await courseVersions.getByRole("button", { name: "Open v2" }).click()
  const replacedCourse = page.getByRole("main")
  await expect(replacedCourse.getByText("These hold for every version")).toBeVisible()
  await expect(replacedCourse.getByRole("group", { name: "Visibility" })).toHaveCount(0)
  await page.keyboard.press("Escape")

  // The new xrdp version waits for its release in the role's one row.
  type Dep = { id: number; name: string; version: string; status: string }
  const xrdpVersions = async () => ((await (await page.request.get("/api/dependencies")).json()) as Dep[]).filter((d) => d.name === "guildhall_xrdp").sort((a, b) => a.id - b.id)
  const [v1, v2] = await xrdpVersions()
  const short = (d: Dep) => d.version.slice(0, 12)
  await page.goto("/admin/ludus/content")
  const xrdp = page.getByRole("row", { name: /guildhall_xrdp/ })
  await expect(xrdp).toHaveCount(1)
  await expect(xrdp.getByText("New version coming")).toBeVisible()
  await once(page.getByRole("region", { name: "Roles and templates" }).locator("tbody tr"), keysOf("/api/dependencies", (d) => `${d.kind} ${d.name}`), "the Dependencies table")
  await checkAll(page, "Dependencies with a newer version")
  await shots(page, "dependency-list")
  // The name opens the version waiting for review, with every version to move between.
  await xrdp.getByRole("button", { name: /, open version/ }).click()
  const revision = page.getByRole("dialog", { name: "role guildhall_xrdp" })
  await expect(revision).toContainText(v2.version)
  await revision.getByText("tasks/main.yml").click()
  await expect(revision.getByRole("region", { name: "tasks/main.yml" })).toContainText("One more step")
  await checkAll(page, "Dependency version drawer")
  await revision.getByRole("list", { name: "Versions" }).getByRole("button", { name: `Open version ${short(v1)}` }).click()
  await expect(revision).toContainText(v1.version)
  await revision.getByText("tasks/main.yml").click()
  await expect(revision.getByRole("region", { name: "tasks/main.yml" })).not.toContainText("One more step")
  await page.keyboard.press("Escape")
  // Its release is approved, and Ludus fails to take the role: the version is approved, and not installed.
  await failLudusOnce("PUT", "/api/v2/ansible/role/fromtar")
  const path = `/api/forge/releases/${kali.id}/review`
  expect((await page.request.post(`${path}/approve`, { data: { digest: kali.digest, rank: "E", reason: "Tested before." } })).ok()).toBe(false)
  await page.reload()
  // Approved and not installed, it is the version the row shows, with Install; the installed one stays listed.
  await expect(xrdp.getByText("Not installed on Ludus")).toBeVisible()
  // What Ludus reports of the installed v1 shows on v1 itself, in the row and its drawer.
  for (const [drift, text] of [["missing", "No longer on the Ludus server"], ["differs", "Ludus reports version 9.9.9"]]) {
    await page.route("**/api/dependencies", async (route) => {
      const res = await route.fetch()
      const list = (await res.json()) as Dep[]
      await route.fulfill({ response: res, json: list.map((d) => (d.id === v1.id ? { ...d, drift, ludusVersion: "9.9.9" } : d)) })
    })
    await page.reload()
    await expect(xrdp.getByRole("list", { name: "Other versions of guildhall_xrdp" }).getByText(text)).toBeVisible()
    await xrdp.getByRole("button", { name: `Open version ${short(v1)}` }).click()
    await expect(revision).toContainText(text)
    await page.keyboard.press("Escape")
    await page.unrouteAll({ behavior: "wait" }) // a refresh may be in flight
  }
  await page.reload()
  await xrdp.getByRole("button", { name: "Install on Ludus role guildhall_xrdp" }).click()
  const ask = page.getByRole("dialog", { name: "Install the role guildhall_xrdp on Ludus?" })
  await expect(ask).toContainText(v2.version)
  await expect(ask).toContainText("Future deployments that use the shared copy pick up the change")
  // Another Admin approves yet another version meanwhile, with the same impact: the row now shows that one, so the
  // confirmation opened for this version closes instead of installing the other.
  const installs: string[] = []
  page.on("request", (r) => { if (r.url().endsWith("/install")) installs.push(r.url()) })
  await page.route("**/api/dependencies", async (route) => {
    const res = await route.fetch()
    const list = (await res.json()) as Dep[]
    const other = list.find((d) => d.id === v2.id)!
    await route.fulfill({ response: res, json: [...list, { ...other, id: 999999, version: "f".repeat(64) }] })
  })
  await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await expect(ask).toBeHidden({ timeout: 20_000 })
  expect(installs).toEqual([])
  await page.unrouteAll({ behavior: "wait" }) // a refresh may be in flight
  await page.reload()
  await xrdp.getByRole("button", { name: "Install on Ludus role guildhall_xrdp" }).click()
  const sent = page.waitForRequest((r) => r.url().endsWith("/install"))
  await ask.getByRole("button", { name: "Install" }).click()
  expect((await sent).url()).toContain(`/api/dependencies/${v2.id}/install`)
  await expect(ask).toBeHidden()
  // With the role there, the release goes live.
  await post(`${path}/publish`)
  await page.reload()
  // The version replaced now is history: Guildhall never installs it over the current copy, so it offers no Install and
  // says why. The installed one still installs again.
  const others = xrdp.getByRole("list", { name: "Other versions of guildhall_xrdp" })
  // With no action among them, the other versions start folded.
  await expect(others).toBeHidden()
  await xrdp.getByText("1 other version").click()
  await expect(others.getByRole("listitem").filter({ hasText: short(v1) })).toContainText("History: a later version was installed")
  await expect(xrdp.getByRole("button", { name: `Install on Ludus role guildhall_xrdp version ${short(v1)}` })).toHaveCount(0)
  await expect(xrdp.getByRole("button", { name: /^Install .*version/ })).toHaveCount(0)
  // Each version opens read-only, with its files and who brought it when.
  await xrdp.getByRole("button", { name: /, open version/ }).click()
  await expect(revision).toContainText(v2.version)
  await expect(revision).toContainText("admin")
  await revision.getByText("tasks/main.yml").click()
  await expect(revision.getByRole("region", { name: "tasks/main.yml" })).toContainText("One more step")
  await page.keyboard.press("Escape")
  await xrdp.getByRole("button", { name: `Open version ${short(v1)}` }).click()
  await expect(revision).toContainText(v1.version)
  await revision.getByText("tasks/main.yml").click()
  await expect(revision.getByRole("region", { name: "tasks/main.yml" })).not.toContainText("One more step")
  await page.keyboard.press("Escape")
})

test("a template a failed replacement removed is restored, after asking", async () => {
  // A folder template, installed, then replaced by a version whose upload Ludus fails after deleting the old one.
  const dir = process.env.GUILDHALL_CONTENT_DIR!
  const preseed = `${dir}/templates/box/http/preseed.cfg`
  mkdirSync(`${dir}/templates/box/http`, { recursive: true })
  writeFileSync(`${dir}/templates/box/box.pkr.hcl`, 'variable "vm_name" {\n  type    = string\n  default = "box-x64-template"\n}\n\nsource "proxmox-iso" "vm" {\n  vm_name = var.vm_name\n  http_directory = "http"\n}\n\nbuild {\n  sources = ["source.proxmox-iso.vm"]\n}\n')
  writeFileSync(preseed, "v1\n")
  mkdirSync(`${dir}/blueprints/boxed`, { recursive: true })
  writeFileSync(`${dir}/blueprints/boxed/blueprint.yml`, "id: boxed\nname: Boxed\nversion: 1.0.0\nconfig: range-config.yml\ndescription: A test.\n")
  writeFileSync(`${dir}/blueprints/boxed/range-config.yml`, 'ludus:\n  - vm_name: "{{ range_id }}-box"\n    hostname: box\n    template: box-x64-template\n    vlan: 10\n    ip_last_octet: 10\n    ram_gb: 2\n    cpus: 2\n')
  type Dep = { id: number; name: string; version: string; status: string; replacing: number; affects: string[]; affectsIds: number[] }
  const boxes = async () => ((await (await page.request.get("/api/dependencies")).json()) as Dep[]).filter((d) => d.name === "box-x64-template").sort((a, b) => a.id - b.id)
  // A template is built once Ludus has it, and its release goes live then.
  const first = await inReview(page.request, "blueprints/boxed")
  const approve = { digest: first.digest, rank: "E", reason: "Tested before." }
  expect((await page.request.post(`/api/forge/releases/${first.id}/review/approve`, { data: approve })).ok()).toBe(false)
  await finishBuild("box-x64-template")
  await post(`/api/forge/releases/${first.id}/review/publish`)
  const [v1] = await boxes()
  writeFileSync(preseed, "v2\n")
  const second = await inReview(page.request, "blueprints/boxed")
    await failLudusOnce("PUT", "/api/v2/templates")
  expect((await page.request.post(`/api/forge/releases/${second.id}/review/approve`, { data: { ...approve, digest: second.digest } })).ok()).toBe(false)

  await page.goto("/admin/ludus/content")
  const row = page.getByRole("row", { name: /box-x64-template/ })
  const others = row.getByRole("list", { name: "Other versions of box-x64-template" })
  await expect(others.getByRole("listitem").filter({ hasText: v1.version.slice(0, 12) })).toContainText("Removed from Ludus by a replacement that failed")
  await checkAll(page, "Dependencies with a template to restore")
  await row.getByRole("button", { name: `Restore on Ludus template box-x64-template version ${v1.version.slice(0, 12)}` }).click()
  const ask = page.getByRole("dialog", { name: "Restore the template box-x64-template on Ludus?" })
  await expect(ask).toContainText(v1.version)
  await expect(ask).toContainText("only if Ludus still holds no template of this name")
  await checkAll(page, "restore confirmation")
  const seen = (await boxes())[0]
  const sent = page.waitForRequest((r) => r.url().endsWith("/install"))
  await ask.getByRole("button", { name: "Restore" }).click()
  const req = await sent
  expect(req.url()).toContain(`/api/dependencies/${v1.id}/install`)
  expect(req.postDataJSON()).toEqual({ replacing: seen.replacing, affects: seen.affects, affectsIds: seen.affectsIds, adopt: false, restore: true })
  await expect(ask).toBeHidden()
  // v1 is the installed copy again; the row still shows the newer approved v2, which can replace it.
  await expect.poll(async () => { const d = (await boxes())[0] as Dep & { installed: boolean }; return [d.status, d.installed] }).toEqual(["approved", true])
  await expect(row.getByRole("button", { name: "Install on Ludus template box-x64-template" })).toBeVisible()
})
