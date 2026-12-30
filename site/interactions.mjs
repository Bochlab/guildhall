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
  const tour = page.locator("#features .door")
  assert.deepEqual(await tour.locator("img").evaluateAll(images => images.slice(0, 2).map(img => img.getAttribute("src"))),
    ["path.webp", "goad-design.webp"])
  for (const [index, row] of (await tour.all()).entries()) {
    const copy = await row.locator("h3").boundingBox()
    const shot = await row.locator("img").boundingBox()
    assert.ok(phone ? copy.y + copy.height < shot.y : (index % 2 ? copy.x + copy.width <= shot.x : shot.x + shot.width <= copy.x),
      "Home screenshot " + index + " at " + width)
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
