import { readdirSync, readFileSync } from "node:fs"
import { availableParallelism } from "node:os"
import { defineConfig } from "@playwright/test"

// The flows drive the built UI on a real Guildhall against the fake Ludus. Each file is a group with a server of its own
// (e2e/server.ts), so files run side by side and a file's tests run in order.

/** About how long a file takes: as long as its text, and a page's check as long as 2000 characters of it. A page that a
 * pages-<role>.e2e.ts lists is a check too. Judge it by the time of each file at the end of a CI run. */
function weight(f: string) {
  const text = readFileSync(new URL(`e2e/${f}`, import.meta.url), "utf8")
  return text.length + 2000 * (text.match(/\bcheckAll\(|"\/[^"]*": \d/g) ?? []).length
}
const everyPageOfARole = (f: string) => f.startsWith("pages-")

const groups = readdirSync(new URL("e2e", import.meta.url))
  .filter((f) => f.endsWith(".e2e.ts")) // not *.test.ts, which Vitest runs
  .map((f) => ({ f, weight: weight(f) }))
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
  projects: selected().map(({ f }) => ({ name: f.replace(".e2e.ts", ""), testMatch: f })),
  globalSetup: "./e2e/setup.ts",
  // A group keeps a browser and a server busy: one for every two cores, and at least two at a time.
  workers: Math.max(2, Math.floor(availableParallelism() / 2)),
  timeout: 120_000, // each check runs at three widths and tabs through every control
  forbidOnly: !!process.env.CI,
  ...(process.env.CI && { reporter: "list" as const }), // show how long each test took
  // A trace costs more than the flows themselves; ask for one with --trace retain-on-failure.
  use: { screenshot: "only-on-failure" },
})
