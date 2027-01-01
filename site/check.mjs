// Checks the README, the docs and the built site: node site/build.mjs && node site/check.mjs
// Every link, anchor and picture exists, no id is there twice, every file names the same version, docs/api.md names what the
// server has, the search finds, and axe finds nothing at 390, 1024 and 1440 px. The site is opened under a path of a made-up
// host, where a request to anywhere else fails.
import { execFileSync } from "node:child_process"
import { existsSync, globSync, readFileSync, statSync } from "node:fs"
import { createRequire } from "node:module"
import { dirname, join } from "node:path"
import { interactions } from "./interactions.mjs"
import { reference } from "./reference.mjs"
import { slug } from "./slug.mjs"

process.chdir(join(import.meta.dirname, ".."))
execFileSync(process.execPath, ["--test", "site/reference.test.mjs", "site/pages.test.mjs"], { stdio: "inherit" })
const read = (path) => readFileSync(path, "utf8")
const problems = []
const wrong = (where, what) => problems.push(where + ": " + what)

// The Markdown, as GitHub shows it.
const files = execFileSync("git", ["ls-files", "--cached", "--others", "--exclude-standard", "*.md"], { encoding: "utf8" }).split("\n")
  .filter((f) => existsSync(f) && !/^(internal|\.agents|\.claude|web|starter\/\.agents)\/|(^|\/)courses\//.test(f)) // a Course's pages are Check's
const anchors = new Map()
const prose = (path) => read(path).replace(/^( *)(```+)[^\n]*\n[\s\S]*?^\1\2 *$/gm, "").replace(/`[^`\n]+`/g, (code) => code.replace(/[[\]()<>]/g, " "))
function anchorsOf(path) {
  if (!anchors.has(path)) {
    const seen = {}
    const text = read(path).replace(/^( *)(```+)[^\n]*\n[\s\S]*?^\1\2 *$/gm, "")
    const headings = [...text.matchAll(/^#{1,6} (.+)$/gm)].map(([, title]) => {
      const id = slug(title.replace(/\[([^\]]+)\]\([^)]+\)/g, "$1"))
      const n = seen[id] = (seen[id] ?? -1) + 1
      return n ? id + "-" + n : id
    })
    anchors.set(path, new Set([...headings, ...[...text.matchAll(/<a id="([^"]+)"/g)].map((m) => m[1])]))
  }
  return anchors.get(path)
}
const key = (name) => name.trim().toLowerCase().replace(/\s+/g, " ")
for (const file of files) {
  const text = prose(file)
  // [words](target), and [words][name] with its line [name]: target
  const named = new Map([...text.matchAll(/^ {0,3}\[(?!\^)([^\]]+)\]: *<?([^\s>]+)/gm)].map(([, name, target]) => [key(name), target]))
  for (const [, words, name] of text.matchAll(/\[([^\]]+)\]\[([^\]]*)\]/g)) if (!named.has(key(name || words))) wrong(file, "no link is named " + (name || words))
  for (const target of [...[...text.matchAll(/(?:\]\(|(?:href|src)=")([^)"\s]+)/g)].map((m) => m[1]), ...named.values()]) {
    if (/^(https?|mailto):/.test(target)) continue
    const [path, anchor] = target.split("#")
    const to = path ? join(dirname(file), path) : file
    if (!existsSync(to)) wrong(file, "no file " + target)
    else if (anchor && !(statSync(to).isFile() && anchorsOf(to).has(anchor))) wrong(file, "no heading " + target)
  }
}

// The site.
const site = "dist/site/"
const pages = new Map(globSync("**/*.html", { cwd: site }).map((path) => [path, read(site + path)]))
const ids = (html) => [...html.matchAll(/\sid="([^"]+)"/g)].map((m) => m[1])
const base = "https://example.org/guildhall/"
for (const [path, html] of pages) {
  const own = ids(html)
  for (const id of new Set(own.filter((id, i) => own.indexOf(id) !== i))) wrong(path, "two elements have the id " + id)
  for (const [, tag, href] of html.matchAll(/<(\w+)[^>]*?\s(?:href|src)="([^"]*)"/g)) {
    const url = new URL(href, base + path)
    if (!url.href.startsWith(base)) {
      if (tag !== "a") wrong(path, "loads " + href + " from elsewhere")
      const files = `https://github.com/Bochlab/guildhall/blob/${process.env.SITE_REF || "main"}/`
      if (url.href.startsWith(files) && !existsSync(url.href.slice(files.length).split("#")[0])) wrong(path, "no file " + href)
      continue
    }
    const to = url.href.slice(base.length).split("#")[0].replace(/(^|\/)$/, "$1index.html")
    if (!existsSync(site + to)) wrong(path, "no page " + href)
    else if (url.hash && !ids(pages.get(to) ?? "").includes(url.hash.slice(1))) wrong(path, "no heading " + href)
  }
}

// One version: what compose.yaml pulls.
const version = read("compose.yaml").match(/ghcr\.io\/bochlab\/guildhall:v([^\s}]+)/)[1]
const chart = read("charts/guildhall/Chart.yaml")
if (!chart.includes("\nversion: " + version + "\n") || !chart.includes("\nappVersion: v" + version + "\n")) wrong("charts/guildhall/Chart.yaml", "is not " + version)
for (const file of ["README.md", "site/home.html", ...globSync("docs/*.md")]) {
  for (const [, named] of read(file).matchAll(/(?:\bv|guildhall-|guildhall:v)(\d+\.\d+\.\d+(?:-rc\.\d+)?)(?!\d|-dev)/g)) { // a build of a checkout is -dev
    if (named !== version) wrong(file, "names " + named + ", and compose.yaml " + version)
  }
}

for (const problem of reference(read("docs/api.md"))) wrong("docs/api.md", problem)

// What the search leads to.
for (const [, address] of JSON.parse(read(site + "search.json"))) {
  const [path, id] = address.split("#")
  if (!pages.has(path + "index.html")) wrong("search.json", "no page " + address)
  else if (id && !ids(pages.get(path + "index.html")).includes(id)) wrong("search.json", "no heading " + address)
}

// What only a browser sees.
const web = createRequire(join(process.cwd(), "web/package.json"))
const { chromium } = web("@playwright/test")
const { default: Axe } = web("@axe-core/playwright")
const browser = await chromium.launch()
const context = await browser.newContext()
await context.route("**/*", (route) => {
  const url = route.request().url().split("#")[0]
  if (url.startsWith(base)) return route.fulfill({ path: site + url.slice(base.length).replace(/(^|\/)$/, "$1index.html") })
  wrong("the site", "asks for " + url)
  return route.abort()
})
for (const width of [390, 1440]) await interactions(context, base, width)
{ // Without JavaScript: every step is there to read, and every picture has a whole frame in the color of its site.
  const plain = await browser.newContext({ javaScriptEnabled: false })
  await plain.route(base + "**", (route) => route.fulfill({ path: site + route.request().url().split("#")[0].slice(base.length).replace(/(^|\/)$/, "$1index.html") }))
  const page = await plain.newPage()
  await page.goto(base + "organizations/")
  const steps = await page.locator("#steps > li:visible").count()
  if (steps !== 9) wrong("organizations/ without JavaScript", "shows " + steps + " of 9 steps")
  for (const path of ["", "organizations/", "docs/tour/"]) {
    await page.goto(base + path)
    for (const shot of await page.locator(".shot").all()) {
      const { lines, color } = await shot.evaluate((a) => {
        const s = getComputedStyle(a)
        const probe = document.createElement("i")
        probe.style.color = s.getPropertyValue("--site")
        a.append(probe)
        const color = getComputedStyle(probe).color
        probe.remove()
        return { color, lines: ["Top", "Right", "Bottom", "Left"].map((x) => s["border" + x + "Style"] + " " + s["border" + x + "Color"]) }
      })
      if (lines.some((line) => line !== "solid " + color)) wrong(path || "the front page", "a picture has no whole frame: " + await shot.getAttribute("href"))
    }
  }
  await plain.close()
}
await Promise.all([390, 1024, 1440].map(async (width) => {
  const page = await context.newPage()
  page.on("console", (m) => m.type() === "error" && wrong(page.url(), m.text()))
  page.on("pageerror", (e) => wrong(page.url(), e.message))
  await page.setViewportSize({ width, height: 900 })
  for (const path of pages.keys()) {
    const where = path + " at " + width + " px"
    await page.goto(base + path.replace("index.html", ""))
    if (path === "index.html") {
      const hall = await page.locator(".hall").evaluate((img) => ({
        alt: img.alt,
        loaded: img.naturalWidth > 0,
        cropped: getComputedStyle(img).objectFit === "cover",
      }))
      if (!hall.loaded || hall.cropped || !/Ludus.*Proxmox/.test(hall.alt)) wrong(where, "the hall must show and describe both platform credits")
    }
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
    if (wide > 0) wrong(where, "is " + wide + " px too wide")
    // axe cannot measure text over a gradient, so it goes and the page's own color below it stays. A folded menu is
    // measured open.
    await page.addStyleTag({ content: "html, .panel, .btn.primary, a[aria-current] { background-image: none !important }" })
    await page.evaluate(() => document.querySelectorAll("details").forEach((d) => { d.open = true }))
    const axe = async (where) => {
      const { violations } = await new Axe({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze()
      for (const v of violations) wrong(where, v.help + ": " + v.nodes.map((n) => n.target.join(" ")).slice(0, 3).join(", "))
    }
    await axe(where)
    if (path !== "docs/ludus/index.html") continue
    // The search, by the keyboard alone, from two folders down to the archive operation.
    const search = "The search at " + width + " px"
    await page.keyboard.press("/")
    await page.keyboard.type("<b> nothing has this")
    await page.getByRole("status").filter({ hasText: "Nothing found" }).waitFor()
    await page.getByRole("searchbox").fill("upload archive")
    await page.locator("#search li a").first().waitFor()
    await axe(search)
    await page.keyboard.press("Enter")
    await page.waitForURL(base + "api/upload-an-archive/", { timeout: 5000 }).catch(() => wrong(search, "leads to " + page.url()))
  }
}))
await browser.close()

if (problems.length) {
  console.error(problems.join("\n"))
  process.exit(1)
}
console.log("Checked " + files.length + " Markdown files and " + pages.size + " pages, all at " + version)
