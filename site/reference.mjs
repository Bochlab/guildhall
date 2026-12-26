// Holds docs/api.md to the server's code, for check.mjs: every address is one the server has, the Forge API and /api/me are
// exactly what an API key opens, the MCP tools are all there with their arguments, and the fields and query keys exist.
import { readFileSync } from "node:fs"

const read = (path) => readFileSync(path, "utf8")
const all = (text, re) => [...text.matchAll(re)]
/** What a must have, and has not or has too much, in words. */
const differ = (what, has, must) => [...must.filter((x) => !has.includes(x)).map((x) => "misses " + what + " " + x),
  ...has.filter((x) => !must.includes(x)).map((x) => "names " + what + " " + x + ", which the server has not")]

export function reference(markdown) {
  const forge = read("internal/server/forge.go")
  const tools = read("internal/mcp/tools.go")
  const types = read("internal/api/api.go")
  const xapi = read("internal/cmi5/lrs.go")
  const queries = ["forge", "audit", "records_export", "ludus"].map((f) => read("internal/server/" + f + ".go")).join() + xapi + read("web/src/start/Launch.tsx")
  const problems = []

  // The addresses.
  const byKey = all(forge.match(/var keyRoutes = \[\]string\{([\s\S]*?)\n\}/)[1], /"(?:(\w+) )?(\/[^"]+)"/g).map((m) => (m[1] ?? "POST") + " " + m[2])
  const served = [...byKey, ...all(read("internal/server/routes.go"), /\{"(GET|POST) (\/api\/[^"]+)", /g).map((m) => m[1] + " " + m[2]),
    ...all(xapi.slice(xapi.indexOf("\nfunc Serve(")), /"(about|statements|agents|activities)"/g).map((m) => "GET /xapi/" + m[1]),
    ...all(read("web/src/App.tsx"), /path="(\/launch\/[^"]+)"/g).map((m) => "GET " + m[1].replace(/:(\w+)/g, "{$1}"))]
  const parts = markdown.split(/^### .+\n+(?=`(?:GET|POST) \/)/m).slice(1).map((part) => ({ address: part.match(/^`(.+)`/)[1], part: part.split(/^#{2,3} /m)[0] }))
  for (const { address } of parts) if (!served.includes(address)) problems.push("names " + address + ", which the server has not")
  const section = (title) => markdown.split(/^## /m).find((x) => x.startsWith(title + "\n")) ?? ""
  const addressesIn = (text) => all(text, /^`((?:GET|POST) \/.+)`$/gm).map((m) => m[1])
  problems.push(...differ("the key's address", [...addressesIn(section("Forge API")), ...addressesIn(section("Before you begin")), ...addressesIn(section("MCP"))], byKey))

  // The tools and their arguments: each struct's fields, and the struct each tool takes.
  const fields = Object.fromEntries(all(tools, /^\t(\w+) struct \{\n([\s\S]*?)^\t\}/gm).map(([, name, body]) => [name, all(body, /json:"(\w+)/g).map((m) => m[1])]))
  const taken = Object.fromEntries(tools.split("newTool(\"").slice(1).map((x) => {
    const own = x.match(/^[^\n]*, (\w+)\),?\n/)?.[1] // a function of its own, else the one written here
    const takes = own ? tools.match(new RegExp("func " + own + "\\(ask Ask, in (\\w+)\\)"))[1] : x.match(/func\(ask Ask, in (\w+)\)/)[1]
    return [x.match(/^\w+/)[0], fields[takes]]
  }))
  const named = Object.fromEntries(all(section("MCP"), /^\| `(\w+)` \| (.+?) \|/gm).map(([, tool, args]) => [tool, all(args, /`(\w+)`/g).map((m) => m[1])]))
  problems.push(...differ("the tool", Object.keys(named), Object.keys(taken)))
  for (const tool of Object.keys(named)) if (taken[tool]) problems.push(...differ(tool + "'s argument", named[tool], taken[tool]))

  // The fields of bodies and answers, and what a query may hold. The keys of these objects are people's own.
  const tags = new Set([...all(types, /json:"(\w+)/g).map((m) => m[1]), "status"])
  const free = ["files", "answers", "counts"]
  const fieldsOf = (x) => Array.isArray(x) ? x.flatMap(fieldsOf) : x && typeof x === "object" ? Object.entries(x).flatMap(([k, v]) => [k, ...(free.includes(k) && !Array.isArray(v) ? [] : fieldsOf(v))]) : []
  for (const { address, part } of parts) {
    const names = all(part, /^\| Body \|[^\n]*\n\|[-|]+\n((?:\|.*\n)+)/gm).flatMap((t) => all(t[1], /^\| `(\w+)`/gm).map((m) => m[1]))
    for (const [, json] of all(part, /^```json\n([\s\S]*?)^```/gm)) {
      const example = JSON.parse(json)
      if (address.includes(" /api/")) names.push(...fieldsOf(example))
    }
    for (const name of new Set(names)) if (!tags.has(name)) problems.push(address + " names the field " + name + ", which internal/api has not")
    for (const [, rows] of all(part, /^\| Query \|[^\n]*\n\|[-|]+\n((?:\|.*\n)+)/gm)) {
      for (const [, cell] of all(rows, /^\| (.+?) \|/gm)) {
        for (const [, name] of all(cell, /`(\w+)`/g)) if (!queries.includes('"' + name + '"')) problems.push(address + " names the query " + name + ", which the server does not read")
      }
    }
  }
  return problems
}
