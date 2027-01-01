// Makes the public site in dist/site from the README, the guides and the API reference in docs/ and the pages here: node site/build.mjs
// Plain files. Every link is relative, so they work at any address and below any path. SITE_URL, when the address is known,
// adds the picture that a link to the site shows elsewhere. SITE_REF is where its links to files of the repository lead.
import { copyFileSync, globSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { createRequire } from "node:module"
import { basename, dirname, join, relative } from "node:path"
import { sections, commands, fields, label as typeLabel, reference } from "./reference.mjs"
import { operationExamples, toolExamples, formats } from "./examples.mjs"
import { doors, people, readiness, runs, steps } from "./how-it-works.mjs"
import { picture, sites } from "./pictures.mjs"
import { slug } from "./slug.mjs"

process.chdir(join(import.meta.dirname, ".."))
const web = createRequire(join(process.cwd(), "web/package.json")) // the packages the app has, and no others
const { createElement: h } = web("react")
const { renderToStaticMarkup } = web("react-dom/server")
const { default: Markdown } = web("react-markdown")
const { default: gfm } = web("remark-gfm")
const { default: hljs } = web("highlight.js")
const { build } = web("vite")
const { parse } = web("yaml")
const icons = web("lucide-react")
const icon = name => renderToStaticMarkup(h(icons[name], { size: 17, "aria-hidden": true }))

const REPO = "https://github.com/Bochlab/guildhall"
const SITE = "https://guildhall.bochlab.dev/"
const REF = encodeURI(process.env.SITE_REF || "main").replace(/[?#'&]/g, encodeURIComponent) // the commit, branch or tag this is made from, as an address holds it
const out = "dist/site"
const read = (path) => readFileSync(path, "utf8")

/** The guides, by group: the file in docs/ and its name in the menu. The first one is made from the README. */
const groups = {
  Start: [["", "Try it", "Rocket"], ["tour", "Visual tour", "Images"], ["api", "API and MCP", "Cable"]],
  Install: [["install-docker", "Docker", "Container"], ["install-kubernetes", "Kubernetes", "Boxes"], ["install-linux", "Linux", "Terminal"], ["install-proxmox", "Proxmox VE", "Server"]],
  Organize: [["organizations", "Run an Organization", "Building2"], ["sign-off", "Train and sign off", "BadgeCheck"]],
  Run: [["ludus", "Connect Ludus", "Network"], ["single-sign-on", "Single sign-on", "KeyRound"], ["database", "The database", "Database"], ["proxy", "Behind your own proxy", "Globe"], ["packages", "Publisher packages", "Package"], ["records", "Audit and records", "ScrollText"], ["troubleshooting", "Troubleshooting", "Wrench"]],
  Content: [["first-ctf", "Your first CTF", "Flag"], ["authoring", "Write content", "PenLine"], ["ai-agents", "AI agents and CI", "Bot"], ["windows-checks", "Windows classes", "Monitor"]],
}
const guides = Object.values(groups).flat()

/** Where a link in a file of the repository leads from a page of the site. */
function link(href, from, root) {
  if (href.startsWith(SITE)) return root + href.slice(SITE.length) // a page that only the site has
  if (from === "docs/api.md" && href.startsWith("#")) return root + destination(href.slice(1))
  if (/^(https?:|#)/.test(href)) return href
  const [path, anchor] = join(dirname(from), href).split("#")
  const to = anchor ? "#" + anchor : ""
  const guide = path.match(/^docs\/([\w-]+)\.md$/)?.[1]
  if (guide === "api") return root + (anchor ? destination(anchor) : "api/")
  if (guides.some(([name]) => name && name === guide)) return root + "docs/" + guide + "/" + to
  return REPO + "/blob/" + REF + "/" + path + to
}

const text = (node) => (Array.isArray(node) ? node.map(text).join("") : node?.props ? text(node.props.children) : String(node ?? ""))
const LANGUAGES = { env: "Environment", http: "HTTP", sh: "Shell", bash: "Shell", yaml: "YAML", sql: "SQL", md: "Markdown", console: "Console", json: "JSON", js: "JavaScript", text: "Text" }

/** A block of code with its language and a Copy button, which site.js shows. */
function Code({ source, language = "", action = "" }) {
  const grammar = language === "env" ? "ini" : language
  const known = hljs.getLanguage(grammar)
  const code = known ? { dangerouslySetInnerHTML: { __html: hljs.highlight(source, { language: grammar }).value } } : { children: source }
  return h("div", { className: "code" },
    h("div", null, h("span", null, LANGUAGES[language] ?? (language || "Text")), h("button", { type: "button", hidden: true }, "Copy" + action)),
    h("pre", { tabIndex: 0 }, h("code", code)))
}

/** A picture of the program in a frame of its site's color. Pressing it shows the whole of it. */
function Shot({ name, alt, root }) {
  const { site, width, height } = picture(name), file = name + ".webp"
  copyFileSync("docs/assets/" + file, join(out, file))
  return h("a", { className: "shot " + site, href: root + file }, h("img", { src: root + file, width, height, alt, loading: "lazy" }), h("span", null, "Enlarge"))
}
const shot = (name, alt, root) => renderToStaticMarkup(h(Shot, { name, alt, root }))
/** The views of Readiness, one picture at a time, chosen as in the app. style.css shows the chosen one, without a script. */
const views = (root) => renderToStaticMarkup(h("div", { className: "looks org" },
  h("fieldset", { "aria-label": "Show as" }, readiness.map(({ name, line }, i) =>
    h("label", { key: name }, h("input", { type: "radio", name: "view", defaultChecked: i === 0 }), h("span", null, h("b", null, name), h("span", null, line))))),
  readiness.map(({ name, picture, alt }) => h(Shot, { key: name, name: picture, alt, root }))))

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
        return h(Shot, { name: basename(src, ".webp"), alt, root })
      },
      pre: ({ children }) => h(Code, { source: text(children).trimEnd(), language: children.props.className?.replace("language-", "") }),
      table: ({ children }) => h("div", { className: "table", tabIndex: 0, role: "region", "aria-label": "Table" }, h("table", null, children)),
    },
  }))
  return { body, headings }
}

/** Fills {{name}} in a template, and fails on a name nobody gave. */
const fill = (template, values) => template.replace(/\{\{icon (\w+)\}\}/g, (_, name) => icon(name)).replace(/\{\{(\w+)\}\}/g, (_, key) => {
  if (!(key in values)) throw new Error("the template names " + key + ", which nothing fills")
  return values[key]
})
const escape = (s) => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll('"', "&quot;")
const layout = read("site/layout.html")
const social = process.env.SITE_URL ? '<meta property="og:image" content="' + new URL("banner.webp", process.env.SITE_URL.replace(/\/*$/, "/")) + '">' : ""

const here = (is) => is ? ' aria-current="page"' : ""

function page(path, { title, description, body, head = "" }) {
  const folder = join(out, path)
  mkdirSync(folder, { recursive: true })
  const root = path ? relative(path, "") + "/" : "./"
  writeFileSync(join(folder, "index.html"), fill(layout, { title: escape(title), description: escape(description), body, head, root, social, repo: REPO, ref: REF, how: here(path === "how-it-works"), docs: here(path.startsWith("docs")), api: here(path.startsWith("api")) }))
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
/** The whole way in one row, for the front page: who acts, the steps and the site of each. A step leads to how-it-works/, which
 * has the same as a drawing. It is plain HTML, so the front page loads nothing for it. A small screen has the strip instead. */
function route() {
  const bands = (key, name, sign) => runs(0, steps.length - 1, key).map(([value, a, b]) =>
    '<div aria-hidden="true" class="band ' + key + (key === "site" ? " " + value : "") + '" style="grid-column:' + (a + 1) + " / " + (b + 2) + '">' + icon(sign(value)) + name(value) + "</div>").join("")
  return '<div class="route"><p>Nine steps, from the first team to people who work alone. Press one to see it.</p><div>' + bands("who", (who) => who, (who) => people[who]) +
    "<ol>" + steps.map(({ id, title, who, site, gets }, i) => '<li style="grid-column:' + (i + 1) + '"><a class="stop" href="how-it-works/#' + id + '"><small aria-hidden="true">' + (i + 1) + "</small><b>" + escape(title) + "</b>" +
      (gets ? "<em>" + gets + "</em>" : "") + '<span class="said">, ' + who + ", in " + sites[site] + "</span></a></li>").join("") + "</ol>" +
    bands("site", (site) => sites[site], (site) => doors[site]) + "</div></div>"
}
const home = fill(read("site/home.html").replace(/<img src="([\w-]+)\.webp" alt="([^"]+)">/g, (_, name, alt) => shot(name, alt, "")), {
  quick: shell(quick),
  views: views(""),
  route: route(),
  proxmox: shell(read("docs/install-proxmox.md").split("\n## Quick install\n")[1]),
})
for (const [, file] of home.matchAll(/src(?:set)?="(?:art\/)?(banner[\w-]*\.(?:webp|png))"/g)) {
  const art = file.endsWith(".png")
  mkdirSync(join(out, "art"), { recursive: true })
  copyFileSync((art ? "web/public/art/" : "docs/assets/") + file, join(out, art ? "art" : "", file))
}
page("", { title: "Guildhall - Self-hosted security training", description: "A self-hosted training platform: people learn by doing, on real virtual machines that Ludus builds.", body: home })

// How it works: the steps and the example teams in the page, and the drawing of the steps, which only this page loads.
const teams = globSync("starter/organizations/*.yml").sort().map(file => parse(read(file)))
const levels = ["Basic", "Senior", "Master"] // as a new Organization has them (internal/org)
const pictures = { "Blue Team": "blue", "Help Desk": "windows", "Networking Team": "network", "Red Team": "red", SOC: "generic" }
page("how-it-works", {
  title: "How it works - Guildhall",
  description: "How a person goes from a first Course to working alone: teams, Work Roles, Skillbooks and readiness in Guildhall.",
  head: '<link rel="stylesheet" href="../drawing.css">\n  <script type="module" src="../drawing-start.js"></script>',
  body: fill(read("site/how-it-works.html"), {
    views: views("../"),
    steps: steps.map(({ id, title, who, site, picture, alt, text, gets }) => {
      index.push(["How it works", "how-it-works/#" + id, title, text])
      return '<li id="' + id + '" class="' + site + '"><div><h3>' + escape(title) + '</h3><p class="who"><span>' + icon(people[who]) + who + '</span><span class="area">' + sites[site] + "</span></p><p>" +
        escape(text) + "</p>" + (gets ? '<p class="gets">' + icon("BadgeCheck") + gets + "</p>" : "") + "</div>" + shot(picture, alt, "../") + "</li>"
    }).join("\n"),
    examples: teams.map(({ name, description, qualifications }) =>
      '<li class="panel"><img loading="lazy" src="../art/banner-' + pictures[name] + '.png" width="384" height="128" alt=""><h3>' + escape(name) + "</h3><p>" + escape(description) + "</p><ul>" +
      qualifications.map(q => "<li>" + escape(q.name) + " <span>" + (q.kind === "certification" ? "certification" : levels[q.level - 1]) + "</span></li>").join("") + "</ul></li>").join("\n"),
  }),
})
await build({
  configFile: false, logLevel: "error", root: "web", publicDir: false,
  resolve: { dedupe: ["react", "react-dom", "@xyflow/react", "lucide-react"] }, // the packages are in web/
  oxc: { jsx: { runtime: "automatic", importSource: "react" } },
  define: { "process.env.NODE_ENV": '"production"' },
  build: { outDir: join(process.cwd(), out), emptyOutDir: false, rolldownOptions: { output: { minify: true } }, lib: { entry: join(process.cwd(), "site/drawing.jsx"), formats: ["es"], fileName: () => "drawing.js" } },
})
copyFileSync("site/drawing-start.js", join(out, "drawing-start.js"))
writeFileSync(join(out, "drawing.css"), readFileSync(web.resolve("@xyflow/react/dist/base.css"), "utf8") + read("site/drawing.css"))

const api = read("docs/api.md")
const problems = reference(api)
if (problems.length) throw Error(problems.join("\n"))
const parts = sections(api)
const ops = parts.filter(x => x.address)
const transport = ops.find(x => x.address === "POST /mcp")
const restURL = op => op.address === "GET /api/me" ? "api/" : "api/" + op.id + "/"
const toolURL = tool => "api/mcp/" + (tool.name === "list_projects" ? "" : tool.name.replaceAll("_", "-") + "/")
function destination(id) {
  const op = ops.find(op => op.id === id)
  if (op) return restURL(op)
  if (id === "tools" || id === "mcp") return "api/mcp/"
  return "docs/api/#" + id
}

// Keep setup and background together, with a direct route to each operation.
const overview = ["# API and MCP", "For a home lab, try [a health check](#is-it-ready) or [set up an agent](ai-agents.md#connect-an-agent). For internal training, [check shared drafts in CI](ai-agents.md#check-a-folder-from-ci) or [read team records](#learning-records). Browse the [REST API](api.md) and [MCP tools](#tools).",
  ...parts.map(x => {
    if (x === transport) return "### Client protocol\n\n" + x.body
    if (x.address) return "- [" + x.title + "](#" + x.id + ")"
    return (x.title === x.group || !x.group ? "## " : "### ") + x.title + "\n\n" + x.body
  })].join("\n\n")
const bars = icon("Menu")
const art = { Start: "generic", Install: "network", Organize: "domain", Run: "blue", Content: "web" }
for (const name of [...Object.values(art), ...Object.values(pictures)]) {
  const file = "art/banner-" + name + ".png"
  copyFileSync("web/public/" + file, join(out, file))
}

// Keep symptom links reachable without making people scan every error in the guide.
function outline(headings, bySymptom) {
  const link = x => '<a class="' + (x.sub ? "sub" : "") + '" href="#' + x.id + '">' + escape(x.name) + "</a>"
  const rows = []
  for (const heading of headings) {
    if (bySymptom && heading.sub && rows.length) rows.at(-1).children.push(heading)
    else rows.push({ heading, children: [] })
  }
  return rows.map(({ heading, children }) => {
    const list = children.map(x => "<li>" + link(x) + "</li>").join("")
    const fold = list ? '<details><summary>' + children.length + (children.length === 1 ? " symptom" : " symptoms") +
      '<span class="said"> in ' + escape(heading.name) + '</span></summary><ul>' + list + '</ul></details>' : ""
    return "<li>" + link(heading) + fold + "</li>"
  }).join("")
}

guides.forEach(([name, label], i) => {
  const path = name ? "docs/" + name : "docs"
  const root = name ? "../../" : "../"
  const from = name ? path + ".md" : "README.md"
  const source = name === "api" ? overview : name ? read(from) : [quick, part("Install"), part("Guides"), part("State of the project")].join("\n")
  const title = name ? source.match(/^# (.+)$/m)[1] : "Try it"
  // The page has that title already.
  const { body, headings } = render(name ? source : source.replace("## Try it\n", ""), from, root, indexed(title, path + "/"))
  const group = Object.keys(groups).find(g => groups[g].some(([n]) => n === name))
  const menu = Object.entries(groups).map(([group, entries]) =>
    '<details open data-group="' + group + '"><summary>' + group + '</summary><ul>' + entries.map(entry => {
      const [n, l, symbol] = entry
      return '<li><a href="' + root + "docs/" + (n && n + "/") + '"' + here(n === name) + ">" + icon(symbol) + l + "</a></li>"
    }).join("") + "</ul></details>").join("")
  const contents = outline(headings, name === "troubleshooting")
  const near = (entry, word) => entry ? '<a href="' + root + "docs/" + (entry[0] && entry[0] + "/") + '"><small>' + word + "</small>" + entry[1] + "</a>" : "<span></span>"
  const first = source.replace(/^#.+\n+/, "").split("\n\n")[0].replace(/\[([^\]]+)\]\([^)]+\)/g, "$1").replace(/[`*]/g, "")
  page(path, {
    title: title + " - Guildhall",
    description: name ? first : "Start Guildhall with Docker, connect your Ludus server, and find the guides.",
    body: fill(read("site/guide.html"), { title: escape(title), body, menu, contents, group, bars, art: "art/banner-" + art[group] + ".png", pager: near(guides[i - 1], "Before") + near(guides[i + 1], "Next") }),
  })
})

const protocol = "2026-07-28"
const errors = {
  400: "invalid request", 404: "unavailable or unknown resource", 405: "use POST", 408: "request timed out",
  409: "state changed or conflicts with this action", 413: "body too large", 422: "invalid archive",
  502: "Ludus failed to return the catalog", 503: "temporarily unavailable",
}
function permissions(op) {
  if (op.access === "public") return "Public. No credentials."
  if (op.access === "reader") return "Record reader using HTTP Basic and X-Experience-API-Version: 1.0.3. Use the records helper."
  if (op.access === "LMS") return "Browser launch from an LMS configured by an Admin."
  if (op.address === "GET /api/me") return "Bearer API key or signed-in session. The hall helper sends the key."
  if (["GET /api/org/chart", "GET /api/org/people/{id}/profile", "GET /api/work-roles/{id}/holders/page", "GET /api/org/{id}/readiness", "GET /api/work-roles/{id}/skillbook", "GET /api/work-roles/{id}/skillbook/{number}"].includes(op.address) || ["read_chart", "list_holders", "read_readiness", "read_skillbook"].includes(op.name)) return "Anybody in the Organization, or an Admin · Bearer API key for Organizations."
  if (op.org || op.group === "Organizations API") return "Owner of the Organization, or an Admin · Bearer API key for Organizations" + (op.hint === "adds" || /^(POST|PUT|DELETE)/.test(op.address) ? " that may change them." : ".")
  if (op.settings || op.group === "Settings API") return "Admin · Bearer API key for Guildhall's settings."
  if (op.access === "key" || op.name) return "Author or Admin · Bearer API key." + (op.name || op === transport ? "" : " Use the hall helper.")
  if (op.address.includes("/learn/")) return "Your own signed-in learner session."
  if (op.group === "Campaign portfolios") return "Admin or Class Instructor session. Reviewers must be outside the Class learner roster."
  return "Admin session on the installation."
}

function toolGroup(tool) {
  if (tool.hint === "reads") return "Read"
  if (tool.hint === "destroys") return "Destroy"
  if (tool.name === "start_test_run") return "Launch"
  return tool.name === "send_test_answers" ? "Grade" : "Edit"
}

function navigation(item, root) {
  const tools = !!item.name
  const groups = Object.groupBy(tools ? commands : ops, x => tools ? toolGroup(x) : x.group)
  return Object.entries(groups).map(([name, entries]) => "<p>" + escape(name) + "</p><ul>" + entries.map(x => {
    const method = tools ? "MCP" : x.address.split(" ")[0]
    return '<li><a href="' + root + (tools ? toolURL(x) : restURL(x)) + '"' + here(x === item) + ">" + escape(x.title) +
      ' <b class="' + method.toLowerCase() + '">' + method + "</b></a></li>"
  }).join("") + "</ul>").join("")
}

function argumentsTable(op) {
  const rows = fields(op).map(f => {
    const type = /^int/.test(f.type) ? "integer" : f.type === "[]file" ? "list of {path: string, text: string}" : f.type === "map[string]string" ? "string map" : typeLabel(f.type)
    return "| `" + f.key + "` | " + type + (f.required ? ", required" : ", optional") + " | " + (f.about ?? "") +
      (f.values ? " (" + f.values.join(", ") + ")" : "") + " |"
  })
  return "## Arguments\n\n| Name | Type | Use |\n|---|---|---|\n" + rows.join("\n")
}

function describe(op) {
  if (op.name) {
    const caution = ["Launch", "Destroy"].includes(toolGroup(op)) ? "\n\n**Ask for confirmation in your client first.** The server does not require a separate approval. Only use your own Test run." : ""
    const more = op.name === "save_files" ? "\n\n" + parts.find(x => x.id === "tools").body.split("\n\n").at(-1) : ""
    const continuation = fields(op).some(f => f.key === "from") ? "\n\nFor a long result, repeat the call with the byte offset shown at the end in `from`." : ""
    return op.description + continuation + caution + "\n\n" + argumentsTable(op) + more
  }
  if (op === transport) return "Send one JSON-RPC message to the installation. This example calls list_projects with the current protocol. [See discovery, initialization and all supported versions](#client-protocol)."
  const path = [...op.address.matchAll(/\{([^}]+)\}/g)].map(([, k]) => "`" + k + "` (" + (k === "release" ? "UUID" : ["slug", "name", "path...", "unit"].includes(k) ? "string" : "integer") + ", required)")
  return [op.body.replace(/^```\w+\n[\s\S]*?^```/gm, "").trim(), path.length && "**Path** " + path.join(", "),
    op.example && !op.body.includes("| Body |") && argumentsTable(op)].filter(Boolean).join("\n\n")
}

const legacy = '<nav hidden aria-label="Previous addresses">' + parts.map(x =>
  '<a id="' + x.id + '" href="../' + destination(x.id) + '">' + escape(x.title) + "</a>").join("") + "</nav>"
for (const op of [...ops, ...commands]) {
  const tool = !!op.name
  const section = tool ? "MCP tools" : "REST API"
  const url = tool ? toolURL(op) : restURL(op)
  const root = relative(url, "") + "/"
  const [method, endpoint] = tool ? ["MCP", op.name] : op.address.split(" ")
  const body = describe(op)
  const [request, response] = tool ? toolExamples(op, transport) : operationExamples(op)
  const code = (example, action) => renderToStaticMarkup(h(Code, { ...example, action: " " + action }))
  const group = tool ? toolGroup(op) : op.group
  const name = op.name ?? op.address
  const access = permissions(op)
  const result = tool ? "200 · JSON-RPC text in result.content. Check isError before using the text. Examples show fictional or shortened text."
    : op.status + " · " + (formats[op.result] ?? "JSON. Examples may show only part of the response.")
  const failures = tool || op === transport ? "401 for an invalid key, 403 for denied access. Check JSON-RPC error, then result.isError for a tool refusal. " +
    '<a href="' + root + 'docs/api/#client-protocol">Protocol errors and limits</a>'
    : [!["public", "LMS"].includes(op.access) && "401 missing or expired credentials", !op.access || op.access === "key" ? "403 insufficient permission" : "",
      ...op.errors.map(n => n + " " + errors[n])].filter(Boolean).join(". ") || (op.access === "LMS" ? "The browser reports a refused launch if the launch data does not match." : "If the service is unreachable, check the installation and proxy.")
  const setup = tool || op === transport ? "#mcp" : op.access === "reader" ? "#make-a-record-reader" : op.access === "key" ? "#make-an-api-key" : "#" + slug(group)
  index.push([section, url, tool ? name + " · " + op.title : op.title, name + "\n" + body.replace(/[#`|*]/g, "").replace(/\s+/g, " ")])
  page(url.slice(0, -1), {
    title: (tool ? name : op.title) + " - " + section + " - Guildhall",
    description: op.title + ". " + access,
    body: fill(read("site/api.html"), {
      section, group, root, bars, key: icon("KeyRound"), plug: icon("Plug"), setup, kind: tool ? "Tools" : "Endpoints",
      connect: tool ? "Connect an MCP client" : "API and MCP guide", rest: here(!tool), mcp: here(tool),
      menu: navigation(op, root), method, badge: method.toLowerCase(), path: escape(endpoint), title: escape(op.title),
      access: escape(access), body: render(body, "docs/api.md", root).body, result, errors: failures,
      samples: "<h2>Request" + (tool || op === transport ? " · " + protocol : "") + "</h2>" + code(request, "request") +
        "<h2>Result · " + (op.status ?? 200) + "</h2>" + (response ? code(response, "result") : "<p>" + result + "</p>"),
      legacy: url === "api/" ? legacy : "",
    }),
  })
}
writeFileSync(join(out, "search.json"), JSON.stringify(index.filter(([, , heading, words]) => heading || words)))
console.log("Made " + (guides.length + ops.length + commands.length + 2) + " pages in " + out)
