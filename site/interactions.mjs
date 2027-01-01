import assert from "node:assert/strict"
import { commands } from "./reference.mjs"

// All requests go through check.mjs's subpath-only fixture.
export async function interactions(context, base, width) {
  const page = await context.newPage()
  page.setDefaultTimeout(5000)
  await page.setViewportSize({ width, height: 900 })
  const phone = width === 390
  const field = page.getByRole("searchbox")
  const menu = page.locator(".menu > summary")
  const selected = page.locator('.menu a[aria-current="page"]')
  const toggle = async () => { if (phone) await menu.press("Enter") }
  const key = k => page.keyboard.press(k)
  const visit = path => page.goto(base + path)
  const first = page.locator("#search li a").first()

  await visit("")
  // The whole way, in its order. The text comes first on a phone, and beside or above its picture where there is room.
  const doors = page.locator("#features .door")
  assert.deepEqual(await doors.evaluateAll(all => all.map(x => x.querySelector("img").getAttribute("src"))),
    ["goad-design.webp", "console.webp", "help.webp", "skillbook.webp", "readiness.webp", "org-home.webp", "scoreboard.webp", "editor.webp"])
  for (const [index, row] of (await doors.all()).slice(0, 6).entries()) {
    const copy = await row.locator("h3").boundingBox()
    const shot = await row.locator("img").first().boundingBox()
    assert.ok(copy.y + copy.height < shot.y || !phone && (copy.x + copy.width <= shot.x || shot.x + shot.width <= copy.x),
      "Home screenshot " + index + " at " + width)
  }
  // The whole way in one row, where there is room. A step leads to the same one of how-it-works/.
  await visit("")
  assert.equal(await page.locator(".route").isVisible(), !phone)
  assert.equal(await page.locator(".strip").isVisible(), phone)
  if (!phone) {
    assert.equal(await page.locator(".route li").count(), 9)
    await page.getByRole("link", { name: /Certify.*, Owner, in Org$/ }).press("Enter")
    await page.waitForURL(base + "how-it-works/#certify")
    await page.getByRole("button", { name: /^Step 8 of 9/, pressed: true }).waitFor()
  }
  await looks()
  await drawing()

  // Readiness is shown in one picture at a time, chosen above it, on both pages and without a script.
  async function looks() {
    for (const path of ["", "how-it-works/"]) {
      await visit(path)
      const choice = page.getByRole("group", { name: "Show as" }), shots = choice.locator("xpath=..").locator("img:visible")
      for (const [name, file] of [["Cards", "readiness.webp"], ["Board", "readiness-board.webp"], ["Team map", "readiness-map.webp"]]) {
        if (name !== "Cards") await key("ArrowRight")
        else await choice.getByRole("radio").first().focus()
        assert.ok(await choice.getByRole("radio", { name }).isChecked(), name)
        assert.deepEqual(await shots.evaluateAll(all => all.map(x => x.getAttribute("src").split("/").at(-1))), [file])
        const above = await choice.boundingBox(), shot = await shots.boundingBox()
        assert.ok(above.y + above.height <= shot.y, "The choice stands over its picture: " + path + " at " + width)
      }
    }
  }

  async function drawing() {
    const asked = []
    const note = request => asked.push(new URL(request.url()).pathname.split("/").at(-1))
    page.on("request", note)
    await visit("how-it-works/")
    const shown = () => page.locator("#steps > li:visible h3").allInnerTexts()
    const all = await page.locator("#steps > li h3").allTextContents()
    assert.equal(all.length, 9)
    if (phone) { // the list alone, and nothing of the drawing
      assert.deepEqual(await shown(), all)
      assert.ok(!asked.includes("drawing.js"))
    } else {
      const step = name => page.getByRole("button", { name })
      await step(/^Step 1 of 9/).waitFor()
      assert.deepEqual(await shown(), all.slice(0, 1))
      await step(/^Step 1 of 9/).focus()
      for (let i = 0; i < 6; i++) await key("Tab")
      await key("Enter")
      assert.deepEqual(await shown(), ["Sign what they show"])
      assert.equal(await step(/^Step 7 of 9.*Trainer, in Org$/).getAttribute("aria-pressed"), "true")
      await step("Next: Certify").press("Enter")
      assert.deepEqual(await shown(), ["Certify"])
      assert.ok(page.url().endsWith("#certify"))
      await step("List").press("Enter")
      assert.deepEqual(await shown(), all)
      await visit("")
      await visit("how-it-works/#ready") // a link to one step
      await step(/^Step 9 of 9/).waitFor()
      assert.deepEqual(await shown(), ["See who is ready"])
    }
    page.off("request", note)
  }

  for (const path of ["", "docs/tour/"]) {
    await visit(path)
    const link = page.locator('main a[href$=".webp"]').first()
    await link.focus()
    const before = page.url()
    await key("Enter")
    const viewer = page.getByRole("dialog", { name: "Screenshot" })
    await viewer.waitFor()
    assert.equal(await viewer.locator("img").getAttribute("src"), await link.getAttribute("href"))
    await viewer.getByRole("button", { name: "Zoom in" }).click()
    assert.ok(await viewer.locator(".stage").evaluate(el => el.scrollWidth > el.clientWidth))
    await viewer.getByRole("button", { name: "Fit to screen" }).click()
    await key("Escape")
    await viewer.waitFor({ state: "hidden" })
    assert.ok(await link.evaluate(el => el === document.activeElement))
    await link.click()
    await viewer.waitFor()
    await page.mouse.click(2, 2)
    await viewer.waitFor({ state: "hidden" })
    assert.equal(page.url(), before)
  }

  await visit("docs/troubleshooting/")
  if (phone) await page.locator(".contents > summary").press("Enter")
  const symptoms = page.locator(".contents details").filter({ hasText: "Someone forgot their password" })
  await symptoms.locator("summary").press("Enter")
  await symptoms.getByRole("link", { name: "Someone forgot their password" }).press("Enter")
  await page.waitForURL(base + "docs/troubleshooting/#someone-forgot-their-password")
  await visit("docs/ludus/")
  await toggle()
  const group = page.locator('[data-group="Install"]')
  await group.locator("summary").press("Enter")
  await page.reload()
  await toggle()
  assert.equal(await group.getAttribute("open"), null)
  await group.locator("summary").press("Enter")
  assert.equal(await selected.innerText(), "Connect Ludus")
  if (phone) {
    await key("Escape")
    assert.ok(await menu.evaluate(el => el === document.activeElement))
    await page.locator(".contents summary").press("Enter")
  }
  const section = page.locator(".contents a").first()
  const hash = await section.getAttribute("href")
  await section.press("Enter")
  await page.waitForURL(base + "docs/ludus/" + hash)
  const active = hash => page.locator('.contents a[aria-current="location"][href="' + hash + '"]').waitFor({ state: "attached" })
  await active(hash)
  const last = "#state-of-the-project"
  await visit("docs/" + last)
  await active(last)
  await page.reload()
  await active(last)
  await page.locator(".pager a").last().press("Enter")
  await page.waitForURL(base + "docs/tour/")
  await page.goBack()
  await active(last)
  await key("/")
  await field.fill("dockerr")
  await first.waitFor()
  await key("ArrowDown")
  assert.ok(await first.evaluate(el => el === document.activeElement))
  await key("ArrowUp")
  await key("Escape")
  assert.ok(await first.isHidden())

  // Delay the response until after submit. Retry a failure in the same page.
  await visit("docs/api/")
  await page.route("**/search.json", route => route.fulfill({ status: 503 }), { times: 1 })
  await key("/")
  await page.getByText(/could not load/).waitFor()
  let resume
  const pending = new Promise(resolve => { resume = resolve })
  await page.route("**/search.json", async route => { await pending; await route.fulfill({ path: "dist/site/search.json" }) }, { times: 1 })
  await field.fill("save_files")
  await key("Enter")
  resume()
  await page.waitForURL(base + "api/mcp/save-files/")
  await page.reload()
  await toggle()
  assert.match(await selected.innerText(), /Save files/)
  if (phone) {
    await menu.press("Escape")
    await page.locator(".jump").press("Enter")
    await page.waitForURL(base + "api/mcp/save-files/#examples")
  }
  for (const action of ["request", "result"]) {
    const button = page.getByRole("button", { name: "Copy " + action })
    const code = await button.locator("xpath=ancestor::div[@class='code']").locator("code").textContent()
    await page.evaluate(fail => Object.defineProperty(navigator, "clipboard", {
      configurable: true, value: { writeText(text) { if (fail) throw Error(); window.copied = text } },
    }) && true, action === "result")
    await button.press("Enter")
    const fallback = action === "result"
    await page.getByRole("button", { name: fallback ? "Selected" : "Copied" }).waitFor()
    assert.equal(await page.evaluate(fail => fail ? getSelection().toString() : window.copied, fallback), code)
  }
  const switchTo = async (name, path) => {
    const link = page.locator(".switch").getByText(name)
    assert.ok(await link.isVisible())
    await link.press("Enter")
    await page.waitForURL(base + path)
  }
  await switchTo("REST API", "api/")
  await switchTo("MCP tools", "api/mcp/")
  await page.goBack()
  assert.equal(page.url(), base + "api/")
  for (const [id, url] of [["mcp", "mcp/"], ["tools", "mcp/"], ["upload-an-archive", "upload-an-archive/"]]) {
    await visit("api/#" + id)
    await page.waitForURL(base + "api/" + url)
  }
  for (const tool of commands) {
    await key("/")
    await field.fill(tool.name)
    await first.waitFor()
    await key("ArrowDown")
    await key("Enter")
    await page.locator(".path code").getByText(tool.name, { exact: true }).waitFor()
  }
  await page.close()
  console.log("Navigation, legacy links, search, copy and " + commands.length + " tools at " + width + " px passed")
}
