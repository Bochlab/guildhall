// Makes the public site in dist/site from the README, the guides and the API reference in docs/ and the pages here: node site/build.mjs
// Plain files. Every link is relative, so they work at any address and below any path. SITE_URL, when the address is known,
// adds the picture that a link to the site shows elsewhere. SITE_REF is where its links to files of the repository lead.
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
const REF = encodeURI(process.env.SITE_REF || "main").replace(/[?#'&]/g, encodeURIComponent) // the commit, branch or tag this is made from, as an address holds it
const out = "dist/site"
const read = (path) => readFileSync(path, "utf8")

/** The guides, by group: the file in docs/ and its name in the menu. The first one is made from the README. */
const groups = {
  Start: [["", "Try it"], ["tour", "Visual tour"]],
  Install: [["install-docker", "Docker"], ["install-kubernetes", "Kubernetes"], ["install-linux", "Linux"], ["install-proxmox", "Proxmox VE"]],
  Run: [["ludus", "Connect Ludus"], ["single-sign-on", "Single sign-on"], ["database", "The database"], ["proxy", "Behind your own proxy"], ["packages", "Publisher packages"], ["records", "Audit and records"], ["troubleshooting", "Troubleshooting"]],
  Content: [["first-ctf", "Your first CTF"], ["authoring", "Write content"], ["ai-agents", "AI agents and CI"], ["windows-checks", "Windows classes"]],
}
const guides = Object.values(groups).flat()

/** Where a link in a file of the repository leads from a page of the site. */
function link(href, from, root) {
  if (/^(https?:|#)/.test(href)) return href
  const [path, anchor] = join(dirname(from), href).split("#")
  const to = anchor ? "#" + anchor : ""
  const guide = path.match(/^docs\/([\w-]+)\.md$/)?.[1]
  if (guide === "api") return root + "api/" + to
  if (guides.some(([name]) => name && name === guide)) return root + "docs/" + guide + "/" + to
  return REPO + "/blob/" + REF + "/" + path + to
}

const text = (node) => (Array.isArray(node) ? node.map(text).join("") : node?.props ? text(node.props.children) : String(node ?? ""))
const LANGUAGES = { sh: "Shell", bash: "Shell", yaml: "YAML", sql: "SQL", md: "Markdown", console: "Console", json: "JSON", js: "JavaScript", text: "Text" }

/** A block of code with its language and a Copy button, which site.js shows. */
function Code({ source, language = "" }) {
  const known = hljs.getLanguage(language)
  const code = known ? { dangerouslySetInnerHTML: { __html: hljs.highlight(source, { language }).value } } : { children: source }
  return h("div", { className: "code" },
    h("div", null, h("span", null, LANGUAGES[language] ?? (language || "Text")), h("button", { type: "button", hidden: true }, "Copy")),
    h("pre", { tabIndex: 0 }, h("code", code)))
}

/** What the search finds, one entry for each heading: the page, the address from the top of the site, the heading, the text. */
const index = []
const words = (node) => node.value ?? (node.children ?? []).map(words).join(/^(tr|table|thead|tbody|ul|ol|li)$/.test(node.tagName) ? " " : "")

/** Puts what is on a page in the index. */
const indexed = (title, url) => () => (tree) => {
  let entry = [title, url, "", ""]
  index.push(entry)
  for (const node of tree.children) {
    if (/^h[23]$/.test(node.tagName)) index.push(entry = [title, url + "#" + slug(words(node)), words(node), ""])
    else entry[3] = (entry[3] + " " + words(node)).replace(/\s+/g, " ").trim()
  }
}

/** Makes a section of each address of the reference, the h3 followed by `METHOD /path`: what it is, and the examples beside it. */
const addresses = () => (tree) => {
  const element = (tagName, className, children) => ({ type: "element", tagName, properties: { className }, children })
  const out = []
  let into = out
  for (const node of tree.children) {
    const [, method, path] = node.tagName === "p" && node.children.length === 1 && node.children[0].tagName === "code" && words(node).match(/^(GET|POST) (\/\S+)$/) || []
    if (method) {
      const title = out.pop() // the h3, or white space after it
      const h3 = title.tagName ? title : out.pop()
      h3.properties.verb = method
      const about = element("div", ["about"], [])
      const samples = element("div", ["samples"], [])
      out.push(element("section", ["address"], [h3, element("p", ["path"], [element("b", [method.toLowerCase()], [{ type: "text", value: method }]),
        { type: "text", value: " " }, element("code", [], [{ type: "text", value: path }])]), about, samples]))
      into = { push: (x) => (x.tagName === "pre" ? samples : about).children.push(x) }
      continue
    }
    if (/^h[23]$/.test(node.tagName)) into = out
    into.push(node)
  }
  tree.children = out
}

/** One guide as HTML, with the headings its page lists. */
function render(markdown, from, root, ...plugins) {
  const headings = []
  const heading = (Tag) => function Heading({ children, verb }) {
    const name = text(children)
    const id = slug(name)
    headings.push({ id, name, verb, sub: Tag === "h3" })
    return h(Tag, { id }, h("a", { href: "#" + id }, children))
  }
  const body = renderToStaticMarkup(h(Markdown, {
    remarkPlugins: [gfm],
    rehypePlugins: plugins,
    children: markdown.replace(/^# .+\n/, ""),
    components: {
      h2: heading("h2"),
      h3: heading("h3"),
      a: ({ href, children }) => h("a", { href: link(href, from, root) }, children),
      img: ({ src, alt }) => {
        if (!/^assets\/[\w-]+\.webp$/.test(src)) throw new Error("Unknown guide image: " + src)
        const file = basename(src)
        copyFileSync(join("docs/assets", file), join(out, file))
        return h("a", { href: root + file }, h("img", { src: root + file, alt, loading: "lazy" }))
      },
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

const here = (is) => is ? ' aria-current="page"' : ""

function page(path, { title, description, body }) {
  const folder = join(out, path)
  mkdirSync(folder, { recursive: true })
  const root = path ? relative(path, "") + "/" : "./"
  writeFileSync(join(folder, "index.html"), fill(layout, { title: escape(title), description: escape(description), body, root, social, repo: REPO, ref: REF, docs: here(path.startsWith("docs")), api: here(path === "api") }))
}

rmSync(out, { recursive: true, force: true })
mkdirSync(join(out, "fonts"), { recursive: true })
const fonts = ["inter", "chakra-petch-600", "chakra-petch-700", "jetbrains-mono", "press-start-2p-400", "silkscreen-700"]
for (const font of fonts) copyFileSync("web/src/fonts/" + font + ".woff2", join(out, "fonts", font + ".woff2"))
for (const file of ["site/style.css", "site/site.js", "web/public/favicon.svg", "web/public/licenses.txt"]) copyFileSync(file, join(out, basename(file)))

const readme = read("README.md")
const part = (title) => readme.match(new RegExp("^## " + title + "\\n[\\s\\S]*?(?=^## |$(?![\\s\\S]))", "m"))[0]
const quick = part("Try it")

const shell = (text) => renderToStaticMarkup(h(Code, { source: text.match(/```sh\n([\s\S]+?)\n```/)[1], language: "sh" }))
const home = fill(read("site/home.html"), {
  quick: shell(quick),
  proxmox: shell(read("docs/install-proxmox.md").split("\n## Quick install\n")[1]),
})
for (const [, file] of home.matchAll(/src(?:set)?="(?:art\/)?([\w-]+\.(?:webp|png))"/g)) {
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
  const title = name ? source.match(/^# (.+)$/m)[1] : "Try it"
  // The page has that title already.
  const { body, headings } = render(name ? source : source.replace("## Try it\n", ""), from, root, indexed(title, path + "/"))
  const menu = Object.entries(groups).map(([group, entries]) => "<p>" + group + '</p><ul aria-label="' + group + '">' + entries.map(([n, l]) =>
    '<li><a href="' + root + "docs/" + (n && n + "/") + '"' + here(n === name) + ">" + l + "</a></li>").join("") + "</ul>").join("")
  // The sections, each with its own parts folded below it.
  const sections = []
  for (const x of headings) if (x.sub && sections.length) sections.at(-1).parts.push(x); else sections.push({ ...x, parts: [] })
  const entry = (x, below = "") => '<li><a href="#' + x.id + '">' + escape(x.name) + "</a>" + below + "</li>"
  const contents = sections.map((x) => entry(x, x.parts.length ? "<details><summary>" + x.parts.length + (x.parts.length > 1 ? " parts" : " part") + '<span class="said"> of ' + escape(x.name) + "</span></summary><ul>" + x.parts.map((y) => entry(y)).join("") + "</ul></details>" : "")).join("")
  const near = (entry, word) => entry ? '<a href="' + root + "docs/" + (entry[0] && entry[0] + "/") + '"><small>' + word + "</small>" + entry[1] + "</a>" : "<span></span>"
  const first = source.replace(/^#.+\n+/, "").split("\n\n")[0].replace(/\[([^\]]+)\]\([^)]+\)/g, "$1").replace(/[`*]/g, "")
  page(path, {
    title: title + " - Guildhall",
    description: name ? first : "Start Guildhall with Docker, connect your Ludus server, and find the guides.",
    body: fill(read("site/guide.html"), { title: escape(title), body, menu, contents, label, pager: near(guides[i - 1], "Before") + near(guides[i + 1], "Next") }),
  })
})

const { body: reference, headings } = render(read("docs/api.md"), "docs/api.md", "../", indexed("API reference", "api/"), addresses)
page("api", {
  title: "API reference - Guildhall",
  description: "What programs, AI agents and other systems may use of Guildhall: the Forge API, MCP, xAPI records, the audit and cmi5 launches.",
  body: fill(read("site/api.html"), {
    body: reference,
    menu: headings.map((x, i) => (x.sub ? "" : (i ? "</ul>" : "") + '<p><a href="#' + x.id + '">' + escape(x.name) + '</a></p><ul aria-label="' + escape(x.name) + '">') +
      (x.sub ? '<li><a href="#' + x.id + '">' + escape(x.name) + (x.verb ? ' <b class="' + x.verb.toLowerCase() + '">' + x.verb + "</b>" : "") + "</a></li>" : "")).join("") + "</ul>",
  }),
})
writeFileSync(join(out, "search.json"), JSON.stringify(index.filter(([, , heading, words]) => heading || words)))
console.log("Made " + (guides.length + 2) + " pages in " + out)
