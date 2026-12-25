import { spawn, type ChildProcess } from "node:child_process"
import { mkdirSync } from "node:fs"
import { join } from "node:path"
import { createInterface } from "node:readline"
import { test as base } from "@playwright/test"

// Each spec file is a group: its tests run in order, against a server of their own (internal/server/e2e_test.go) with
// its own database, fake Ludus and content folder. The groups run side by side, so none may count on another.

/** This group's server, set before its first hook. The publisher site is another port of the same host, as Guildhall
 * serves it by default; the fake Range VM's files are where a flow does a Trainee's work (vmFiles in e2e_test.go). */
export let app = ""
export let site = ""
export let vmFilesURL = ""

export const test = base.extend<object, { server: void }>({
  server: [async ({}, use, { project }) => {
    if (process.env.CI) mkdirSync(project.outputDir, { recursive: true })
    // globalSetup built the binary; it finds the run's folder in the environment.
    const p = spawn(process.env.GUILDHALL_E2E_BINARY!, ["-test.run=^TestE2EServer$", "-test.v", "-test.timeout=0"], {
      cwd: new URL("../../internal/server", import.meta.url).pathname,
      env: { ...process.env, GUILDHALL_E2E_LISTEN: "localhost:0", GUILDHALL_E2E_VM_LISTEN: "localhost:0", GUILDHALL_E2E_DELIVERY_LISTEN: "localhost:0",
        ...(process.env.CI && { GUILDHALL_E2E_LOG: join(project.outputDir, `server-${project.name}.log`) }) },
      stdio: ["ignore", "pipe", "inherit"],
    })
    const at = await serving(p)
    app = at.app
    site = at.site
    vmFilesURL = `${at.vm}/file`
    // The first-Admin setup token, the folder of content a flow edits as an author would and uploads, and the publisher ZIPs.
    process.env.GUILDHALL_SETUP_TOKEN = at.token
    process.env.GUILDHALL_CONTENT_DIR = at.content
    process.env.GUILDHALL_FIXTURES = at.fixtures
    await use()
    const ended = new Promise<number | null>((done) => p.once("exit", done))
    p.kill("SIGTERM")
    const code = await ended
    if (code) throw new Error(`the test server ended with ${code}`)
  }, { scope: "worker", auto: true, timeout: 120_000 }],
  baseURL: async ({}, use) => { await use(app) },
})

/** Waits for the line the server prints once it serves, and reads its addresses. */
function serving(p: ChildProcess) {
  return new Promise<Record<string, string>>((ready, fail) => {
    const seen: string[] = []
    const lines = createInterface({ input: p.stdout! })
    lines.on("line", (line) => {
      seen.push(line)
      if (line.startsWith("Guildhall e2e serving ")) ready(JSON.parse(line.slice("Guildhall e2e serving ".length)))
    })
    p.once("error", fail)
    p.once("exit", (code) => fail(new Error(`the test server ended with ${code}:\n${seen.join("\n")}`)))
  })
}
