import { readdirSync } from "node:fs"
import { availableParallelism } from "node:os"
import { defineConfig } from "@playwright/test"

// The flows drive the built UI on a real Guildhall against the fake Ludus. Each file is a group with a server of its own
// (e2e/server.ts), so files run side by side and a file's tests run in order.

// Approximate seconds per file on CI, summed from the Playwright list reporter and rounded to ten seconds.
// Discovery below includes new files immediately. Budget a minute for one until its first run.
const seconds: Record<string, number> = {
  admin: 30,
  campaign: 40,
  "campaign-plan": 10,
  catalog: 50,
  comments: 20,
  connection: 30,
  "course-range": 20,
  "course-tags": 10,
  courses: 80,
  "domain-readiness": 20,
  editor: 160,
  events: 20,
  examples: 20,
  "failed-range": 10,
  forge: 60,
  invites: 10,
  launch: 20,
  learn: 60,
  "learner-view": 10,
  lifetime: 10,
  ludus: 20,
  notebook: 20,
  org: 40,
  "pages-admin": 40,
  "pages-author": 50,
  "pages-instructor": 40,
  "pages-learner": 20,
  "pages-owner": 20,
  password: 20,
  place: 30,
  picker: 20,
  player: 60,
  portfolio: 20,
  presses: 10,
  publisher: 10,
  records: 10,
  recovery: 60,
  review: 10,
  signoff: 10,
  "setup-courses": 10,
  sites: 50,
  starter: 20,
  trainee: 70,
  versions: 20,
}
const everyPageOfARole = (f: string) => f.startsWith("pages-")

const groups = readdirSync(new URL("e2e", import.meta.url))
  .filter((f) => f.endsWith(".e2e.ts")) // not *.test.ts, which Vitest runs
  .map((f) => ({ f, name: f.slice(0, -".e2e.ts".length) }))
  .map(({ f, name }) => ({ f, name, weight: Object.hasOwn(seconds, name) ? seconds[name] : 60 }))
  // The roles, then the long ones first, so that none starts last and runs on alone.
  .sort((a, b) => Number(everyPageOfARole(b.f)) - Number(everyPageOfARole(a.f)) || b.weight - a.weight || (a.f < b.f ? -1 : 1))

/** The files of one part of CI, GUILDHALL_E2E_SHARD=2/4, or all. Each file goes to the part with the least so far, so
 * the four roles are in four parts and a new file finds its own. Playwright's --shard counts tests, not time. */
function selected() {
  const shard = process.env.GUILDHALL_E2E_SHARD
  if (shard === undefined) return groups
  const [, part, of] = (/^([1-9]\d*)\/([1-9]\d*)$/.exec(shard) ?? []).map(Number)
  if (!part || part > of) throw new Error(`GUILDHALL_E2E_SHARD is "${shard}", not <part>/<parts> such as 2/4`)
  if (of > groups.length) throw new Error(`GUILDHALL_E2E_SHARD=${shard} leaves parts empty: there are ${groups.length} files`)
  if (process.argv.some((a) => /^--shard(=|$)/.test(a))) throw new Error("GUILDHALL_E2E_SHARD and --shard would each leave tests out: use one")
  const parts = Array.from({ length: of }, () => ({ weight: 0, groups: [] as typeof groups }))
  for (const g of groups) {
    const least = parts.reduce((a, b) => (b.weight < a.weight ? b : a))
    least.weight += g.weight
    least.groups.push(g)
  }
  return parts[part - 1].groups
}

export default defineConfig({
  testDir: "e2e",
  // A project each, so that two files never share a worker, whose server is the group's.
  projects: selected().map(({ f, name }) => ({ name, testMatch: f })),
  globalSetup: "./e2e/setup.ts",
  // A group keeps a browser and a server busy: one for every two cores, and at least two at a time.
  workers: Math.max(2, Math.floor(availableParallelism() / 2)),
  timeout: 120_000, // each check runs at two widths and tabs through every control
  forbidOnly: !!process.env.CI,
  ...(process.env.CI && { reporter: "list" as const }), // show how long each test took
  // CI uploads test-results when a test fails: its steps, a picture and the server's log. A trace with a picture of the page at
  // each step makes the tests take 40% longer, so ask for that one here, with --trace retain-on-failure.
  use: { screenshot: "only-on-failure", trace: process.env.CI ? { mode: "retain-on-failure", screenshots: false, snapshots: false, sources: false } : "off" },
})
