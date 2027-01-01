import { readFileSync } from "node:fs"
import { contract } from "./contract.mjs"
import { slug } from "./slug.mjs"

const read = path => readFileSync(new URL("../" + path, import.meta.url), "utf8")
const all = (text, re) => [...text.matchAll(re)]
const deployTime = read("internal/catalog/instructions.go").match(/const DeployTime = "(.+)"/)[1]
const orgTools = read("internal/mcp/org.go") + read("internal/mcp/skillbook.go")
const settingsTools = read("internal/mcp/settings.go")
const tools = (read("internal/mcp/tools.go") + orgTools + settingsTools).replace('"+catalog.DeployTime+"', deployTime)
const types = {}

// Read wire names and types together. A tag on an unrelated response cannot
// justify a field on this one. Examples may elide parts of a response.
for (const [, name, body] of all(read("internal/api/api.go") + tools, /^(?:type |\t)(\w+) struct \{\n([\s\S]*?)^\t?\}/gm)) {
  types[name] = Object.fromEntries(all(body, /^\s*\w+\s+(\S+)\s+`json:"(\w+)(,omitempty)?"(.*)`/gm)
    .map(([, type, key, optional, tags]) => [key, { type, optional: !!optional, about: tags.match(/about:"([^"]*)"/)?.[1], values: tags.match(/enum:"([^"]*)"/)?.[1].split(",") }]))
}
// A type written into another one lends it its fields.
for (const [, name, body] of all(read("internal/api/api.go"), /^type (\w+) struct \{\n([\s\S]*?)^\}/gm)) {
  for (const [, from] of all(body, /^\t(\w+)\s+`tstype:",extends"`/gm)) Object.assign(types[name], types[from])
}
for (const [name, fields] of Object.entries({
  OrgPeople: { items: "[]OrgPerson", total: "int", found: "int", counts: "map[string]int" },
  Created: { id: "int" }, Health: { status: "string" }, About: { version: "[]string" },
  Statements: { statements: "[]Statement", more: "string" },
  Statement: { id: "string", actor: "Agent", verb: "Verb", object: "Activity", result: "Outcome", stored: "string" },
  Agent: { objectType: "string", account: "XAPIAgent" }, Verb: { id: "string", display: "map[string]string" },
  Activity: { objectType: "string", id: "string" }, Outcome: { completion: "bool", duration: "string" },
  PersonResult: { objectType: "string", account: "[]XAPIAgent" },
  RPC: { jsonrpc: "string", id: "int", result: "ToolResult" },
  ToolResult: { resultType: "string", _meta: "map[string]ServerInfo", content: "[]ContentBlock", isError: "bool" },
  ContentBlock: { type: "string", text: "string" }, ServerInfo: { name: "string", version: "string" },
})) types[name] = Object.fromEntries(Object.entries(fields).map(([key, type]) => [key, { type }]))

export function label(type) {
  if (type.startsWith("*")) return label(type.slice(1))
  if (/^int/.test(type)) return "number"
  if (type === "bool") return "boolean"
  if (type === "string" || type === "time.Time" || type === "[]byte") return "string"
  if (type.startsWith("[]")) return "list of " + label(type.slice(2)) + "s"
  return type === "float64" ? "number" : "object"
}

export function fields(op) {
  return Object.entries(types[op.input] ?? {}).filter(([key]) => !op.omit?.includes(key))
    .map(([key, field]) => ({ ...field, key, required: !field.optional && !op.optional?.includes(key) }))
}

function matches(type, value) {
  if (type.startsWith("*")) return value === null || matches(type.slice(1), value)
  if (type === "json.RawMessage") return matches("ResultRow", value)
  if (type.startsWith("[]") && type !== "[]byte") return Array.isArray(value) && value.every(v => matches(type.slice(2), v))
  const page = type.match(/^Page\[(\w+)\]$/)?.[1]
  if (page) return matches("[]" + page, value.items) && matches("map[string]int", value.counts) && [value.total, value.found].every(Number.isSafeInteger)
  if (/^int/.test(type)) return Number.isSafeInteger(value)
  if (label(type) !== "object") return typeof value === label(type)
  if (!value || Array.isArray(value) || typeof value !== "object") return false
  if (type.startsWith("map[string]")) return Object.values(value).every(v => matches(type.slice(11), v))
  return types[type] && Object.entries(value).every(([k, v]) => types[type][k]?.type && matches(types[type][k].type, v))
}

export function validInput(op, value) {
  return matches(op.input, value) && fields(op).every(f => (!f.required || Object.hasOwn(value, f.key))
    && (!f.values || !Object.hasOwn(value, f.key) || f.values.includes(value[f.key]))) && !op.omit?.some(k => Object.hasOwn(value, k))
}

export const commands = tools.split('newTool("').slice(1).map(part => {
  const [, name, title, hint, description] = part.match(/^(\w+)", "([^"]+)", (\w+), "([^"]+)"/)
  const own = part.match(/^[^\n]*, (\w+)\),?\n/)?.[1]
  const input = own ? tools.match(new RegExp("func " + own + "\\(ask Ask, in (\\w+)\\)"))[1] : part.match(/func\(ask Ask, in (\w+)\)/)[1]
  return { name, title, hint, description, input, org: orgTools.includes(`newTool("${name}"`), settings: settingsTools.includes(`newTool("${name}"`) }
})

// Scan address lines independently of heading recognition, then require a
// one-to-one match. Preserve non-operation sections for setup and old links.
export function sections(markdown) {
  let group
  return markdown.split(/(?=^##?#{0,1} )/m).map(part => {
    const [, level, title] = part.match(/^(#+) (.+)/) ?? []
    if (level === "##") group = title
    const address = part.match(/^### .+\n+\x60([A-Z]+ \/\S+)\x60\n/)?.[1]
    const body = part.slice(part.indexOf("\n") + 1).trim()
    return { group, title, id: slug(title ?? ""), address, ...contract[address], body: address ? body.slice(address.length + 2).trim() : body }
  })
}

function compare(errors, where, actual, expected) {
  for (const x of new Set([...actual, ...expected])) {
    if (actual.filter(v => v === x).length !== expected.filter(v => v === x).length) errors.push(where + ": unexpected count for " + x)
  }
}

function table(body, name) {
  return all(body, new RegExp("^\\| " + name + " \\|.*\\n\\|[-|]+\\n((?:\\|.*(?:\\n|$))+)", "gm"))
    .flatMap(([, rows]) => all(rows, /^\| (.*?) \| (.*?) \|/gm).flatMap(([, cell, type]) => all(cell, /`(\w+)`/g).map(([, key]) => key + ": " + type)))
}

const routes = read("internal/server/routes.go")
const forge = read("internal/server/forge.go")
const listed = (name) => all(forge.split(new RegExp("\\b" + name + " += \\[\\]string\\{"))[1].split(/\n\t?\}/)[0], /"(?:(\w+) )?(\/[^"]+)"/g).map(([, m, path]) => (m ?? "POST") + " " + path)
const keys = [...new Set(["keyRoutes", "orgLookRoutes", "orgKeyRoutes", "orgEditRoutes", "settingsRoutes"].flatMap(listed))]
const xapi = read("internal/cmi5/lrs.go").split("\nfunc Serve(")[1]
const launch = read("web/src/App.tsx").replace(/:(\w+)/g, "{$1}")
const handlers = new Map()
for (const file of ["forge", "health", "notebook", "portfolio", "records_export", "audit", "ludus", "ranges", "classes", "server", "mcp", "org", "simulation"]) {
  for (const [, name, code] of all(read("internal/server/" + file + ".go"), /^func (?:\(s \*Server\) )?(\w+)([^\n]*\{\n[\s\S]*?^\})/gm)) handlers.set(name, code)
}
const apiRoutes = all(routes, /^\s*\{"([^"]+)", (\w+), (.*)\},(\s*\/\/ reference)?$/gm)
const shared = apiRoutes.filter(m => m[4]).map(m => m[1])
const launchRoutes = all(launch, /path="(\/launch\/[^"]+)"/g).map(m => "GET " + m[1])
const resources = all(xapi.split("\n}")[0].split("switch {")[0], /(?:req.Resource == |^\s*case |, )"([a-z]+)"/gm).map(m => "GET /xapi/" + m[1])
const statusNames = { Created: 201, Accepted: 202, NoContent: 204, OK: 200 }

function checkHandler(op, bad) {
  const path = op.address.split(" ")[1]
  let source
  if (path.startsWith("/launch/")) source = read("web/src/start/Launch.tsx")
  else if (path.startsWith("/xapi/")) {
    const fn = { statements: "asked", activities: "activity", agents: "person" }[path.slice(6)]
    source = fn ? xapi.split(" " + fn + "(").at(-1).split("\n}")[0] : ""
  } else {
    const route = apiRoutes.find(m => m[1] === (path === "/mcp" ? path : op.address))
    if (!route) return bad("no handler")
    const name = all(route[3], /s\.(\w+)/g).at(-1)[1]
    source = handlers.get(name)
    if (!source) return bad("unknown handler " + name)
    if (name === "exportActors") source += handlers.get("recordFilters")
    if (name === "destroyTestRange") source += handlers.get("destroyRange")
    if (source.includes("s.replyRelease(")) source += handlers.get("replyRelease")
    if (source.includes("s.newOrganization(")) source += handlers.get("newOrganization")
    if (source.includes("s.changed(")) source += handlers.get("changed")
    if (source.includes("standingsPage(")) source += handlers.get("standingsPage")
    if (source.includes("s.auditFilter(")) source += handlers.get("auditFilter")
    if (source.includes("pageOf(")) source += read("internal/server/lists.go")
    const status = source.match(/http\.Status(Created|Accepted|NoContent|OK)\b/)?.[1]
    if ((statusNames[status] ?? 200) !== op.status) bad("handler status")
    const input = source.match(/(?:req|in|rubric) api\.(\w+)/)?.[1]
    if (input && op.input && input !== op.input) bad("handler input " + input)
  }
  for (const key of Object.keys(op.query ?? {})) if (!source.includes('"' + key + '"')) bad("handler does not read " + key)
}

function checkRequest(op, bad) {
  const [verb, path] = op.address.split(" ")
  const pattern = path.replace(/\{path\.\.\.\}/, ".+").replace(/\{(id|revision|person)\}/g, "[0-9]+").replace(/\{\w+\}/g, "[^/]+")
  for (const [, , sample] of all(op.body, /^```(bash|js|text)\n([\s\S]*?)^```/gm)) {
    const route = sample.match(/(?:^hall '?|https:\/\/guildhall\.example\.com|^records |fetch\(")(\/[^\s'"]+)/m)?.[1]
    if (!route) return bad("no request address")
    const url = new URL((sample.startsWith("records ") ? "/xapi" : "") + route, "https://guildhall.example.com")
    if (!new RegExp("^" + pattern + "$").test(url.pathname)) bad("request path")
    const method = sample.match(/(?:-X |method: ")(\w+)/)?.[1] ?? (/ (-d |--data-binary )/.test(sample) && !sample.includes(" -G") ? "POST" : "GET")
    if (method !== verb) bad("request method")
    if (sample.includes(" -G")) for (const [, k, v] of all(sample, /(?:-d|--data-urlencode) (\w+)=(\S+)/g)) url.searchParams.set(k, v)
    for (const [k, v] of url.searchParams) {
      const type = op.query?.[k]
      if (!type || type.startsWith("number") && !/^\d+$/.test(v) || type.startsWith("`true`") && !["true", "false"].includes(v)) bad("query sample " + k)
    }
    for (const [k, type] of Object.entries(op.query ?? {})) if (type.endsWith(", required") && !url.searchParams.has(k)) bad("missing query " + k)
  }
}

function checkProtocol(body, bad) {
  for (const [, raw, json] of all(body, /^```http\nPOST \/mcp HTTP\/1\.1\n([\s\S]*?)\n\n([\s\S]*?)^```/gm)) {
    const headers = Object.fromEntries(raw.split("\n").map(line => line.split(": ")))
    const { method, params } = JSON.parse(json)
    if (headers.Authorization !== "Bearer <key>" || headers["Content-Type"] !== "application/json") bad("MCP credentials or content type")
    if (method === "tools/call" && params.name !== "list_projects") bad("expected a read-only example")
    const version = headers["MCP-Protocol-Version"]
    if (version === "2026-07-28" && (headers["Mcp-Method"] !== method || headers["Mcp-Name"] !== params.name ||
      params._meta["io.modelcontextprotocol/protocolVersion"] !== version || !params._meta["io.modelcontextprotocol/clientCapabilities"])) bad("MCP metadata")
  }
}

export function reference(markdown) {
  const problems = []
  if (!routes.includes('lrs.Base + "{resource...}", reader, public(s.readRecords)') ||
    !read("internal/lrs/readers.go").includes('const Base = "/xapi/"')) problems.push("missing record reader")
  const parts = sections(markdown)
  const ops = parts.filter(x => x.address)
  compare(problems, "headings", ops.map(x => x.address), all(markdown, /^\s*`([A-Z]+ \/\S+)`\s*$/gm).map(m => m[1]))
  compare(problems, "public contract", ops.map(x => x.address), Object.keys(contract))
  compare(problems, "key routes", ops.filter(x => x.access === "key").map(x => x.address), keys)
  compare(problems, "supported handlers", Object.keys(contract), [...keys, ...shared, ...resources, ...launchRoutes])
  compare(problems, "targets", parts.map(x => x.id), [...new Set(parts.map(x => x.id))])
  for (const op of ops) {
    const { address, body, result, query = {} } = op
    if (!result) continue
    const [, path] = address.split(" ")
    const bad = what => problems.push(address + ": " + what)
    checkHandler(op, bad)
    compare(problems, address, table(body, "Query"), Object.entries(query).map(([k, v]) => k + ": " + v))
    if (op.input && !types[op.input]) problems.push(address + " unknown input")
    if (!op.example || body.includes("| Body |") || op.input === "CourseNotebook") compare(problems, address, table(body, "Body"), fields(op).map(f => f.key + ": " + label(f.type) + (f.required ? ", required" : "")))
    for (const [, context, code] of all(body, /([^.!?\n]*?\b(?:answers|returns|receives|gives|with|else|return)) (?:\*\*)?([1-5]\d\d)\b/gi)) {
      const success = /successful|^answers/i.test(context.trim())
      const allowed = success ? [op.status] : [...op.errors, 401, 403, ...(path === "/mcp" ? [200, 202] : [])]
      if (!allowed.includes(Number(code))) bad("status " + code)
    }
    try {
      for (const [, json] of all(body, /^```json\n([\s\S]*?)^```/gm)) if (!matches(result, JSON.parse(json))) bad("result example for " + result)
      if (op.sample && !matches(result, op.sample)) bad("sample for " + result)
      if (op.input) {
        const request = op.example ?? JSON.parse(body.match(/ -d '(\{[^']+\})'/)?.[1] ?? body.match(/JSON\.stringify\((.*)\)/)?.[1])
        if (!validInput(op, request)) bad("request example")
      }
      checkRequest(op, bad)
      if (path === "/mcp") checkProtocol(body, bad)
    } catch { bad("malformed example") }
  }
  const rows = all(parts.find(x => x.id === "tools")?.body ?? "", /^\| `(\w+)` \| (.+?) \|/gm)
  compare(problems, "tools", rows.map(m => m[1]), commands.map(t => t.name))
  for (const [, name, args] of rows) {
    const tool = commands.find(t => t.name === name)
    if (!tool) continue
    const optional = args.indexOf("optional")
    compare(problems, name, all(args, /`(\w+)`/g).map(m => m[1] + (optional >= 0 && m.index > optional ? "?" : "")),
      fields(tool).map(f => f.key + (f.required ? "" : "?")))
  }
  return problems
}
