import test from "node:test"
import assert from "node:assert/strict"
import { globSync, readFileSync } from "node:fs"
import { commands } from "./reference.mjs"
import { contract } from "./contract.mjs"
import { steps } from "./organizations.mjs"

const read = path => readFileSync("dist/site/" + path, "utf8")
const index = JSON.parse(read("search.json"))

test("guides have a persistent search field, chapter art, groups and outline", () => {
  const page = read("docs/index.html")
  for (const item of ["<form", "data-group", "banner-", "API and MCP", "On this page"]) assert.ok(page.includes(item), item)
  assert.ok(!page.includes("<dialog"))
})
test("every operation and tool has a distinct searchable page with examples", () => {
  const urls = new Set()
  for (const name of [...Object.keys(contract), ...commands.map(t => t.name)]) {
    const hits = index.filter(([section, , , body]) => ["REST API", "MCP tools"].includes(section) && body.split("\n")[0] === name)
    assert.equal(hits.length, 1, name)
    const url = hits[0][1].split("#")[0]
    assert.ok(!urls.has(url), url)
    urls.add(url)
    const page = read(url + "index.html")
    for (const text of ["REST API", "MCP tools", "Copy request", "Jump to examples", "Result"]) assert.ok(page.includes(text), url + text)
  }
})

test("the transport example pairs a call with its own result", () => {
  const page = read("api/call-a-tool/index.html")
  const [request, result] = [...page.matchAll(/<pre[^>]*><code>([\s\S]*?)<\/code>/g)].map(m =>
    m[1].replace(/<[^>]+>/g, "").replaceAll("&quot;", '"'))
  const message = JSON.parse(request.split("\n\n")[1])
  const reply = JSON.parse(result)
  assert.equal(message.method, "tools/call")
  assert.equal(message.params.name, "list_projects")
  assert.equal(reply.id, message.id)
  assert.equal(reply.result.content[0].text, "No project.")
})

test("the guides separate setup steps, warnings and copyable examples", () => {
  for (const platform of ["docker", "kubernetes", "linux", "proxmox"]) {
    const html = read("docs/install-" + platform + "/index.html")
    assert.ok(html.includes('id="finish-setup"'), platform)
    assert.match(html, /id="finish-setup"[\s\S]*?<ol>[\s\S]*?Publish selected[\s\S]*?Go to Guildhall[\s\S]*?<\/ol>/)
  }
  const docker = read("docs/install-docker/index.html")
  assert.match(docker, /<blockquote>[\s\S]*?down -v[\s\S]*?<\/blockquote>/)
  assert.match(docker, /Environment[\s\S]*?<span class="hljs-attr">COMPOSE_PROFILES<\/span>/)
  const author = read("docs/authoring/index.html")
  assert.match(author, /<pre[^>]*><code>tar czf file-permissions\.tar\.gz <span class="hljs-attr">-C<\/span>/)
  assert.ok(author.includes("learner-view.webp"))
})

test("every picture of the program has the frame of its site and its size", () => {
  let found = 0
  for (const path of globSync("**/*.html", { cwd: "dist/site" })) {
    for (const [img, name] of read(path).matchAll(/<img[^>]*src="[^"]*?([\w-]+)\.webp"[^>]*>/g)) {
      if (name === "banner") continue
      found++
      assert.match(img, / width="\d+" height="\d+"/, path + " " + name)
      assert.match(read(path), new RegExp('<a class="shot (learn|arena|teach|org|forge|admin)" href="[^"]*' + name + '\\.webp"><img'), path + " " + name)
    }
  }
  assert.ok(found > 50, String(found))
})

test("the way through a role is in the page itself, and its drawing loads there alone", () => {
  const html = read("organizations/index.html")
  for (const step of steps) assert.match(html, new RegExp('<li id="' + step.id + '" class="' + step.site + '">[\\s\\S]*?' + step.title + "[\\s\\S]*?" + step.who + "[\\s\\S]*?" + step.picture + "\\.webp"))
  for (const team of ["Blue Team", "Help Desk", "Networking Team", "Red Team", "SOC"]) assert.ok(html.includes("<h3>" + team + "</h3>"), team)
  const loads = globSync("**/*.html", { cwd: "dist/site" }).filter(path => /drawing/.test(read(path).split("</head>")[0]))
  assert.deepEqual(loads, ["organizations/index.html"])
})
