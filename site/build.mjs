// Makes the public site in dist/site from the README, the guides in docs/ and the pages here: node site/build.mjs
// Plain files. Every link is relative, so they work at any address and below any path. SITE_URL, when the address is known,
// adds the picture that a link to the site shows elsewhere.
import { copyFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { createRequire } from "node:module"
import { basename, dirname, join, relative } from "node:path"
import { slug } from "./slug.mjs"

process.chdir(join(import.meta.dirname, ".."))
const web = createRequire(join(process.cwd(), "web/package.json")) // the packages the app has, and no others
const { createElement: h } = web("react")
const { renderToStaticMarkup } = web("react-dom/server")
const { default: Markdown } = web("react-markdown")
const { default: gfm } = web("remark-gfm")
const { default: hljs } = web("highlight.js")

const REPO = "https://github.com/Bochlab/guildhall"
const out = "dist/site"
const read = (path) => readFileSync(path, "utf8")

/** The guides, by group: the file in docs/ and its name in the menu. The first one is made from the README. */
const groups = {
  Start: [["", "Try it"]],
  Install: [["install-docker", "Docker"], ["install-kubernetes", "Kubernetes"], ["install-linux", "Linux"], ["install-proxmox", "Proxmox VE"]],
  Run: [["ludus", "Connect Ludus"], ["database", "The database"], ["proxy", "Behind your own proxy"], ["packages", "Publisher packages"], ["records", "Audit and records"], ["troubleshooting", "Troubleshooting"]],
  Content: [["authoring", "Write content"], ["ai-agents", "AI agents and CI"], ["windows-checks", "Windows classes"]],
}
const guides = Object.values(groups).flat()

/** Where a link in a file of the repository leads from a page of the site. */
function link(href, from, root) {
  if (/^(https?:|#)/.test(href)) return href
  const [path, anchor] = join(dirname(from), href).split("#")
  const to = anchor ? "#" + anchor : ""
  const guide = path.match(/^docs\/([\w-]+)\.md$/)?.[1]
  if (guides.some(([name]) => name && name === guide)) return root + "docs/" + guide + "/" + to
  return REPO + "/blob/main/" + path + to
}

const text = (node) => (Array.isArray(node) ? node.map(text).join("") : node?.props ? text(node.props.children) : String(node ?? ""))
const LANGUAGES = { sh: "Shell", bash: "Shell", yaml: "YAML", sql: "SQL", md: "Markdown", console: "Console" }

/** A block of code with its language and a Copy button, which site.js shows. */
function Code({ source, language = "" }) {
  const known = hljs.getLanguage(language)
  const code = known ? { dangerouslySetInnerHTML: { __html: hljs.highlight(source, { language }).value } } : { children: source }
  return h("div", { className: "code" },
    h("div", null, h("span", null, LANGUAGES[language] ?? (language || "Text")), h("button", { type: "button", hidden: true }, "Copy")),
    h("pre", { tabIndex: 0 }, h("code", code)))
}

/** One guide as HTML, with the headings its page lists. */
function render(markdown, from, root) {
  const headings = []
  const heading = (Tag) => function Heading({ children }) {
    const name = text(children)
    const id = slug(name)
    headings.push({ id, name, sub: Tag === "h3" })
    return h(Tag, { id }, h("a", { href: "#" + id }, children))
  }
  const body = renderToStaticMarkup(h(Markdown, {
    remarkPlugins: [gfm],
    children: markdown.replace(/^# .+\n/, ""),
    components: {
      h2: heading("h2"),
      h3: heading("h3"),
      a: ({ href, children }) => h("a", { href: link(href, from, root) }, children),
      pre: ({ children }) => h(Code, { source: text(children).trimEnd(), language: children.props.className?.replace("language-", "") }),
      table: ({ children }) => h("div", { className: "table", tabIndex: 0, role: "region", "aria-label": "Table" }, h("table", null, children)),
    },
  }))
  return { body, headings }
}

/** Fills {{name}} in a template, and fails on a name nobody gave. */
const fill = (template, values) => template.replace(/\{\{(\w+)\}\}/g, (_, key) => {
  if (!(key in values)) throw new Error("the template names " + key + ", which nothing fills")
  return values[key]
})
const escape = (s) => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll('"', "&quot;")
const layout = read("site/layout.html")
const social = process.env.SITE_URL ? '<meta property="og:image" content="' + new URL("banner.webp", process.env.SITE_URL.replace(/\/*$/, "/")) + '">' : ""

function page(path, { title, description, body, docs }) {
  const folder = join(out, path)
  mkdirSync(folder, { recursive: true })
  const root = path ? relative(path, "") + "/" : "./"
  writeFileSync(join(folder, "index.html"), fill(layout, { title: escape(title), description: escape(description), body, root, social, repo: REPO, docs: docs ? ' aria-current="page"' : "" }))
}

rmSync(out, { recursive: true, force: true })
mkdirSync(join(out, "fonts"), { recursive: true })
const fonts = ["inter", "chakra-petch-600", "chakra-petch-700", "jetbrains-mono", "press-start-2p-400", "silkscreen-700"]
for (const font of fonts) copyFileSync("web/src/fonts/" + font + ".woff2", join(out, "fonts", font + ".woff2"))
for (const file of ["site/style.css", "site/site.js", "web/public/favicon.svg", "web/public/licenses.txt"]) copyFileSync(file, join(out, basename(file)))

const readme = read("README.md")
const part = (title) => readme.match(new RegExp("^## " + title + "\\n[\\s\\S]*?(?=^## |$(?![\\s\\S]))", "m"))[0]
const quick = part("Try the development version")

const home = fill(read("site/home.html"), {
  quick: renderToStaticMarkup(h(Code, { source: quick.match(/```sh\n([\s\S]+?)\n```/)[1], language: "sh" })),
})
for (const [, file] of home.matchAll(/src="(?:art\/)?([\w-]+\.(?:webp|png))"/g)) {
  const art = file.endsWith(".png")
  mkdirSync(join(out, "art"), { recursive: true })
  copyFileSync((art ? "web/public/art/" : "docs/assets/") + file, join(out, art ? "art" : "", file))
}
page("", { title: "Guildhall - a cyber university in a box", description: "A self-hosted training platform: people learn by doing, on real virtual machines that Ludus builds.", body: home })

guides.forEach(([name, label], i) => {
  const path = name ? "docs/" + name : "docs"
  const root = name ? "../../" : "../"
  const from = name ? path + ".md" : "README.md"
  const source = name ? read(from) : [quick, part("Install"), part("Guides"), part("State of the project")].join("\n")
  const title = name ? source.match(/^# (.+)$/m)[1] : "Try the development version"
  // The page has that title already.
  const { body, headings } = render(name ? source : source.replace("## Try the development version\n", ""), from, root)
  const menu = Object.entries(groups).map(([group, entries]) => "<p>" + group + '</p><ul aria-label="' + group + '">' + entries.map(([n, l]) =>
    '<li><a href="' + root + "docs/" + (n && n + "/") + '"' + (n === name ? ' aria-current="page"' : "") + ">" + l + "</a></li>").join("") + "</ul>").join("")
  // The sections, each with its own parts folded below it.
  const sections = []
  for (const x of headings) if (x.sub && sections.length) sections.at(-1).parts.push(x); else sections.push({ ...x, parts: [] })
  const entry = (x, below = "") => '<li><a href="#' + x.id + '">' + escape(x.name) + "</a>" + below + "</li>"
  const contents = sections.map((x) => entry(x, x.parts.length ? "<details><summary>" + x.parts.length + (x.parts.length > 1 ? " parts" : " part") + '<span class="said"> of ' + escape(x.name) + "</span></summary><ul>" + x.parts.map((y) => entry(y)).join("") + "</ul></details>" : "")).join("")
  const near = (entry, word) => entry ? '<a href="' + root + "docs/" + (entry[0] && entry[0] + "/") + '"><small>' + word + "</small>" + entry[1] + "</a>" : "<span></span>"
  const first = source.replace(/^#.+\n+/, "").split("\n\n")[0].replace(/\[([^\]]+)\]\([^)]+\)/g, "$1").replace(/[`*]/g, "")
  page(path, {
    title: title + " - Guildhall",
    description: name ? first : "Build and start Guildhall with Docker, connect your Ludus server, and find the guides.",
    docs: true,
    body: fill(read("site/guide.html"), { title: escape(title), body, menu, contents, label, pager: near(guides[i - 1], "Before") + near(guides[i + 1], "Next") }),
  })
})
console.log("Made " + (guides.length + 1) + " pages in " + out)
