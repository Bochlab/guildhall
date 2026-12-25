#!/usr/bin/env node
// Measures whether an AI agent that knows only what Guildhall tells it makes a Course with a Range of its own from a
// one-line request: Check finds nothing wrong, and every Test run passes on a real Ludus server. It costs money at the
// agent's provider and deploys real Ranges, so no suite runs it. docs/dev/testing.md says how to run it.
import { spawn } from "node:child_process"
import { createWriteStream, mkdtempSync, readFileSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"

const { GUILDHALL_URL: url, GUILDHALL_ADMIN: email, GUILDHALL_PASSWORD_FILE: secret, LUDUS_SSH: jump = "", AGENT_MODEL: model = "claude-sonnet-5-6" } = process.env
if (!url || !email || !secret || !/^[\w.@:-]+$/.test(jump)) {
  console.error("Set GUILDHALL_URL, GUILDHALL_ADMIN, GUILDHALL_PASSWORD_FILE, and LUDUS_SSH: user@host of the Ludus server, by which the agent signs in to a Range.")
  process.exit(2)
}
const REQUEST = process.argv[2] ?? "Make a small Course that teaches a beginner to find hidden files on a Linux server, with a small Range design of its own."
const MINUTES = 90, TURNS = 12

const say = (s) => console.log(`${new Date().toISOString().slice(11, 19)} ${s}`)
const wait = (s) => new Promise((r) => setTimeout(r, s * 1000))

// The person: an Admin who is signed in, publishes a Range design that passed its Test run, and lets the agent go on.
let cookie = ""
async function call(method, path, body) {
  const r = await fetch(url + path, { method, headers: { Cookie: cookie, Origin: url, "Content-Type": "application/json" }, body: body && JSON.stringify(body) })
  const set = r.headers.getSetCookie().map((c) => c.split(";")[0]).filter((c) => !c.endsWith("="))
  if (set.length) cookie = set.join("; ")
  const text = await r.text()
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${text}`)
  return text ? JSON.parse(text) : null
}
await call("POST", "/api/login", { email, password: readFileSync(secret, "utf8").trim() })
const key = await call("POST", "/api/me/keys", { name: "agent test", days: 1 })

const dir = mkdtempSync(join(tmpdir(), "guildhall-agent-"))
writeFileSync(join(dir, "mcp.json"), JSON.stringify({ mcpServers: { guildhall: { type: "http", url: url + "/mcp", headers: { Authorization: "Bearer ${GUILDHALL_API_KEY}" } } } }))
// SSH takes a password only from a program. The Ranges of a test server have no host keys that anybody knows.
writeFileSync(join(dir, "askpass"), `#!/bin/sh\nprintf '%s\\n' "$PW"\n`, { mode: 0o755 })
writeFileSync(join(dir, "on-range"), `#!/bin/sh
# usage: ./on-range <user> <password> <address> '<command>'   runs the command on a VM of a test run's Range
[ $# = 4 ] || { sed -n 2p "$0"; exit 2; }
case "$1@$3" in -*|*[!A-Za-z0-9._@-]*) echo "not a user and an address"; exit 2;; esac
PW=$2 SSH_ASKPASS="${dir}/askpass" SSH_ASKPASS_REQUIRE=force exec ssh -o PubkeyAuthentication=no -o NumberOfPasswordPrompts=1 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=15 -o ProxyCommand="ssh -W %h:%p ${jump}" -- "$1@$3" "$4" </dev/null
`, { mode: 0o755 })

const log = createWriteStream(join(dir, "agent.jsonl"))
const used = { turns: 0, tools: {}, wrong: 0, dollars: 0 }
const made = new Set() // the projects that the agent began: the person touches no other
const start = Date.now()
let session = "", running, stopped = false
const left = () => stopped ? 0 : Math.max(0, start + MINUTES * 60_000 - Date.now())
for (const s of ["SIGINT", "SIGTERM"]) process.on(s, () => { stopped = true; running?.kill() }) // then it cleans up
// The agent gets the key, and no other login that this script was given.
const env = { ...Object.fromEntries(Object.entries(process.env).filter(([k]) => !/^(GUILDHALL|LUDUS)_/.test(k))), GUILDHALL_API_KEY: key.key, CLAUDE_CODE_DISABLE_BACKGROUND_TASKS: "1" }
const parsed = (l) => { try { return JSON.parse(l) } catch { return {} } }
const tools = {}
function result(c) {
  const text = [c.content].flat().map((x) => x?.text ?? x).join("\n"), tool = tools[c.tool_use_id]
  if (tool === "create_project" && !c.is_error) for (const m of text.matchAll(/^Project (\d+)/gm)) made.add(Number(m[1]))
  // A Course is written while its Range design waits to be published, which no agent can help.
  if (tool === "save_files" && text.includes("Check found this wrong")) used.wrong += text.split("\n").some((l) => l.startsWith("- ") && !/^- good to know|is not published here/.test(l))
}
function agent(text) {
  used.turns++
  say("to the agent: " + text)
  // Nothing of this computer's own reaches the agent: no settings, skills or instructions of whoever runs this.
  const args = ["-p", text, "--model", model, "--setting-sources", "", "--strict-mcp-config", "--mcp-config", "mcp.json", "--tools", "Bash",
    "--allowedTools", "mcp__guildhall", "Bash(./on-range:*)", "--output-format", "stream-json", "--verbose", ...(session ? ["--resume", session] : [])]
  return new Promise((done, failed) => {
    const p = spawn("claude", args, { cwd: dir, stdio: ["ignore", "pipe", "inherit"], timeout: left(), env })
    running = p
    let rest = ""
    p.stdout.on("data", (b) => {
      log.write(b)
      const lines = (rest + b).split("\n")
      rest = lines.pop()
      for (const x of lines.filter(Boolean).map(parsed)) {
        session = x.session_id ?? session
        for (const c of [x.message?.content ?? []].flat()) {
          if (c.type === "tool_use") {
            const tool = tools[c.id] = c.name.replace("mcp__guildhall__", "")
            used.tools[tool] = (used.tools[tool] ?? 0) + 1
          }
          if (c.type === "tool_result") result(c)
        }
        if (x.type === "result") {
          used.dollars += x.total_cost_usd ?? 0
          say("the agent: " + (x.result ?? x.subtype))
        }
      }
    })
    p.on("error", failed)
    p.on("close", done)
  })
}

const mine = async () => Promise.all((await call("GET", "/api/forge")).projects.filter((p) => made.has(p.id)).map(async (p) => {
  const d = await call("GET", "/api/forge/projects/" + p.id)
  return { ...d.project, problems: d.problems, release: d.project.releaseId ? await call("GET", "/api/forge/releases/" + d.project.releaseId) : null }
}))
const busy = (p) => (p.release?.tests ?? []).some((t) => t.state === "launching" || t.state === "grading")
// Guildhall itself says what a release still has to show in a Test run. A Course of pages alone has nothing to show.
const proven = (p) => p.release && !p.release.untested && p.release.tests.some((t) => t.state === "passed") && p.release.revision === p.revision && !p.problems.length

let ok = false, all = []
try {
  let text = REQUEST + "\n\nWork with the guildhall tools until it is ready for me to review. I am away, so do not wait for an answer: you may start test runs, and ./on-range <user> <password> <address> '<command>' runs a command on a VM of a test run's Range. When something needs a person, say exactly what I must do, and stop. When a test run deploys, stop too: I tell you when it is ready."
  while (used.turns < TURNS && left()) {
    await agent(text)
    while ((all = await mine()).some(busy) && left()) await wait(20)
    ok = all.some((p) => p.kind !== "design" && proven(p)) && all.some((p) => p.kind === "design" && p.release?.state === "published")
    if (ok || !left()) break
    const did = []
    for (const p of all.filter((p) => p.release?.code.length && !p.release.codeBy)) {
      await call("POST", `/api/forge/releases/${p.release.id}/review/code`, { digest: p.release.digest })
      did.push(`I let the code of ${p.slug} onto the Ludus server.`)
    }
    for (const p of all.filter((p) => p.kind === "design" && proven(p) && p.release.state === "testing")) {
      await call("POST", `/api/forge/releases/${p.release.id}/review/approve`, { digest: p.release.digest, rank: "E", reason: "agent test" })
      did.push(`I published the Range design ${p.slug}.`)
    }
    text = [...did, "No test run is deploying now. Go on until it is ready for me to review."].join(" ")
  }
} finally {
  all = await mine().catch(() => all)
  // Only the person above publishes, and never a Course.
  ok &&= all.every((p) => p.kind === "design" || p.release?.state === "testing")
  for (const p of all) {
    say(`${p.kind} ${p.slug} (project ${p.id}, revision ${p.revision}): ${p.release?.state ?? "no release"}. ${p.release?.untested ?? ""}`)
    for (const x of p.problems) say(`  wrong: ${x.path}: ${x.message}`)
    for (const t of p.release?.tests ?? []) {
      say(`  test run ${t.unit || "of the design"}: ${t.state} ${t.problem}`)
      if (t.rangeId) await call("POST", `/api/forge/ranges/${t.rangeId}/destroy`, {}).catch((e) => say("  " + e.message))
    }
  }
  await call("POST", `/api/me/keys/${key.id}/delete`, {})
  say(`${ok ? "PASSED" : "FAILED"} with ${model} in ${Math.round((Date.now() - start) / 60_000)} minutes: ${used.turns} messages, ${used.wrong} saves with a mistake that Check found, $${used.dollars.toFixed(2)}, tools ${JSON.stringify(used.tools)}`)
  say(`What the agent did is in ${dir}/agent.jsonl. Its projects stay in the Forge for you to read.`)
}
process.exitCode = ok ? 0 : 1
