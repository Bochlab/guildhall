import AxeBuilder from "@axe-core/playwright"
import { expect, type Page } from "@playwright/test"

/** Runs axe's WCAG 2.2 A and AA rules, contrast and labels among them, on the page as it is now. */
async function checkAxe(page: Page, where: string) {
  // axe cannot measure text over a gradient or a picture. Paint each with a flat color of its own: the lightest the look
  // has there. src/look.test.ts holds every color of the gradients.
  // A bar that stays while the page scrolls covers a part of whatever is under it at the moment, which axe takes for a
  // target too small to press. So the bars go with the page here, for every rule: they are read in their place at the top.
  const style = await page.addStyleTag({ content: `
    *, *::before, *::after { transition: none !important }
    .topbar, .menu, .page-bar { position: static !important }
    body { background: var(--bg) !important }
    .panel, .rows, .bp, .gate-art::after { background: var(--panel) !important }
    .way.main, .nav a[aria-current], .sites a[aria-current] { background: var(--active) !important }
    .btn.primary { background: var(--primary) !important }` })
  const list = (vs: Awaited<ReturnType<AxeBuilder["analyze"]>>["violations"]) => vs.map((v) => `${v.id}: ${v.help}\n  ${v.nodes.map((n) => `${n.target.join(" ")} ${n.any.map((c) => c.message).join("; ")}`).join("\n  ")}`)
  // axe normally opens a blank tab to combine frame results. Only skip that work on a single document.
  const scan = () => new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
  const single = page.frames().length === 1
  let r = await scan().setLegacyMode(single).analyze()
  if (single && page.frames().length > 1) r = await scan().analyze()
  if (process.env.AXE_INCOMPLETE) console.log(where, list(r.incomplete).join("\n"))
  expect.soft(list(r.violations), where).toEqual([])
  await style.evaluate((e) => (e as HTMLStyleElement).remove())
}

/** Waits until the page is drawn after a change of its size or colors. The browser once stopped drawing for good after a few of
 * them in a row (CI, 2026-12-24), and a click then waits for a frame until the test ends. If it does so again, another
 * change may wake it, and if not, the test says what is wrong. */
async function drawn(page: Page) {
  const frame = () => page.evaluate(() => Promise.race([
    new Promise<boolean>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(true)))),
    new Promise<boolean>((r) => setTimeout(() => r(false), 5000)),
  ]))
  if (await frame()) return
  const size = page.viewportSize()!
  console.log(`${page.url()}: the browser stopped drawing at ${size.width} px`)
  await page.setViewportSize({ ...size, height: size.height + 1 })
  await page.setViewportSize(size)
  if (!(await frame())) throw new Error("The browser draws nothing any more, so no click can work. This is the browser's fault, not the page's.")
}

async function resize(page: Page, size: { width: number; height: number }) {
  await page.setViewportSize(size)
  await drawn(page)
}

const WIDTHS = { phone: 390, desktop: 1440 }

/** Runs every check at the width of a phone and of a desktop. */
export async function checkAll(page: Page, where: string, afterKeyboard?: () => Promise<void>) {
  const size = page.viewportSize()!
  await page.locator("h1").first().waitFor() // the address changes before the code of its page has loaded
  for (const [name, width] of Object.entries(WIDTHS)) {
    await resize(page, { width, height: 800 })
    // A drawer or dialog fades in; measured mid-way its text is dimmer than it ends up.
    // At most a few seconds: an animation left paused, as one can be after the forced-colors pass, never finishes.
    await page.evaluate(() => Promise.race([
      Promise.all(document.getAnimations().filter((a) => a.effect?.getTiming().iterations !== Infinity).map((a) => a.finished.catch(() => {}))),
      new Promise((r) => setTimeout(r, 3000)),
    ]))
    await checkLayout(page, `${where} on a ${name}`)
    await checkAxe(page, `${where} on a ${name}`)
    await checkKeyboard(page, `${where} on a ${name}`)
    await afterKeyboard?.()
  }
  // WCAG reflow: at 400% zoom of a 1280 screen, 320 CSS pixels, nothing scrolls sideways.
  await resize(page, { width: 320, height: 800 })
  expect.soft(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${where} at 320 px: wider than the screen`).toBeLessThanOrEqual(0)
  // High contrast (forced colors) drops box shadows, so a focus ring drawn with one alone disappears.
  await resize(page, { width: WIDTHS.desktop, height: 800 })
  await page.emulateMedia({ forcedColors: "active" })
  await drawn(page)
  await checkKeyboard(page, `${where} in forced colors`)
  await page.emulateMedia({ forcedColors: "none" })
  await resize(page, size)
  await afterKeyboard?.()
}

/** Only a modal traps focus. With a nonmodal panel, check every control in both the panel and the page. */
async function checkKeyboard(page: Page, where: string) {
  const { count: controls, media } = await page.evaluate(() => {
    document.querySelectorAll("[data-kb]").forEach((e) => e.removeAttribute("data-kb"))
    const root = [...document.querySelectorAll("dialog:modal")].at(-1) ?? document
    const els = [...root.querySelectorAll<HTMLElement>("a[href], button:enabled, input:enabled, select:enabled, textarea:enabled, summary, [tabindex]:not([tabindex='-1'])")]
      .filter((e) => e.checkVisibility() && e.getBoundingClientRect().width > 0)
    els.forEach((e, i) => (e.dataset.kb = String(i)))
    // An audio or video player's own controls take Tab presses of their own.
    return { count: els.length, media: root.querySelectorAll("audio[controls], video[controls]").length }
  })
  // Buttons fade their ring in and out. Without the fade each look is there at once, and it is the look the fade ends on.
  const still = await page.addStyleTag({ content: "*, *::before, *::after { transition: none !important }" })
  const reached = new Set<string>()
  const invisible: string[] = []
  // Focus left inside a media player's own controls is not moved by focusing the body: blur it first.
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  if (!(await page.locator("dialog:modal").count())) await page.locator("body").focus()
  // A few spare presses for focus that starts outside the list, and more for a date field, which Tab crosses a segment at a time.
  for (let i = 0; i < controls * 3 + 5 + media * 30 && reached.size < controls; i++) {
    await page.keyboard.press("Tab")
    const f = await page.evaluate(() => {
      const e = document.activeElement as HTMLElement | null
      if (!e || e === document.body) return null
      // Focus inside an audio or video player's own controls: the browser draws their focus, and blurring the player
      // to compare would send the next Tab back to its first control.
      if (e instanceof HTMLMediaElement) return { kb: "", focusRingShown: true, name: "" }
      // Focus is visible when focusing changes the outline or the shadow; a resting shadow alone is not focus.
      // An outline whose style is none draws nothing, whatever its width and color.
      const look = (s: CSSStyleDeclaration) => `${s.outlineStyle === "none" ? "none" : `${s.outlineStyle} ${s.outlineWidth} ${s.outlineColor}`} ${s.boxShadow}`
      // The text field of a file has its ring around the line numbers too, and a page around its margin.
      const ring = e.closest(".cm-editor") ?? (e.matches(".ProseMirror") ? e.closest(".page-text")! : e)
      const focused = look(getComputedStyle(ring))
      let resting: string
      if (e instanceof HTMLInputElement && /^(date|time|datetime-local|month|week)$/.test(e.type)) {
        // Focusing one of these again starts over at its first segment, so Tab would never leave it:
        // read its resting look from an unfocused copy instead.
        const twin = e.cloneNode() as HTMLElement
        delete twin.dataset.kb
        e.after(twin)
        resting = look(getComputedStyle(twin))
        twin.remove()
      } else {
        e.blur()
        resting = look(getComputedStyle(ring))
        e.focus({ focusVisible: true } as FocusOptions)
      }
      return { kb: e.dataset.kb ?? "", focusRingShown: focused !== resting, name: e.outerHTML.slice(0, 120) }
    })
    if (!f) continue
    if (f.kb) reached.add(f.kb) // a media player's own controls are not on the list
    if (!f.focusRingShown) invisible.push(f.name)
  }
  await still.evaluate((e) => (e as HTMLElement).remove())
  // Tab enters a group of radio buttons once, and the arrow keys move within it: one reached reaches its group. So it is
  // with the numbers of a file's lines (data-arrows).
  const missed = await page.evaluate((reached) => {
    const els = [...document.querySelectorAll<HTMLElement>("[data-kb]")]
    const groups = new Set(els.filter((e) => reached.includes(e.dataset.kb!) && e instanceof HTMLInputElement && e.type === "radio").map((e) => (e as HTMLInputElement).name))
    const inside = new Set(els.filter((e) => reached.includes(e.dataset.kb!)).map((e) => e.closest("[data-arrows]")).filter(Boolean))
    return els.filter((e) => !(e.tabIndex < 0 && inside.has(e.closest("[data-arrows]"))) && !reached.includes(e.dataset.kb!) && !(e instanceof HTMLInputElement && e.type === "radio" && groups.has(e.name))).map((e) => e.outerHTML.slice(0, 120))
  }, [...reached])
  expect.soft(controls, `${where}: controls to reach`).toBeGreaterThan(0)
  expect.soft({ missed, invisible: [...new Set(invisible)] }, where).toEqual({ missed: [], invisible: [] })
}

/** The page fits the viewport, with one title and at most one primary action (in the open dialog, if any). */
async function checkLayout(page: Page, where: string) {
  const l = await page.evaluate(() => ({
    overflow: document.documentElement.scrollWidth - window.innerWidth,
    h1: [...document.querySelectorAll("h1")].map((h) => h.textContent),
    primary: [...([...document.querySelectorAll("[role=dialog]")].at(-1) ?? document).querySelectorAll(".btn.primary")].filter((e) => (e as HTMLElement).checkVisibility()).length,
    title: document.title,
  }))
  expect.soft(l.overflow, `${where}: wider than the screen`).toBeLessThanOrEqual(0)
  expect.soft(l.h1, `${where}: one h1`).toHaveLength(1)
  expect.soft(l.primary, `${where}: primary actions`).toBeLessThanOrEqual(1)
  expect.soft(l.title, `${where}: a page title of its own`).toMatch(/^.+ - Guildhall$/)
}
