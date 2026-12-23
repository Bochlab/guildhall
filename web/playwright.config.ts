import { readdirSync, statSync } from "node:fs"
import { availableParallelism } from "node:os"
import { defineConfig } from "@playwright/test"

// The flows drive the built UI on a real Guildhall against the fake Ludus. Each file is a group with a server of its own
// (e2e/server.ts), so files run side by side and a file's tests run in order.
const size = (f: string) => statSync(new URL(`e2e/${f}`, import.meta.url)).size
const groups = readdirSync(new URL("e2e", import.meta.url))
  .filter((f) => f.endsWith(".e2e.ts")) // not *.test.ts, which Vitest runs
  .sort((a, b) => size(b) - size(a)) // the long ones first, so that none starts last and runs on alone

export default defineConfig({
  testDir: "e2e",
  // A project each, so that two files never share a worker, whose server is the group's.
  projects: groups.map((f) => ({ name: f.replace(".e2e.ts", ""), testMatch: f })),
  globalSetup: "./e2e/setup.ts",
  // A group keeps a browser and a server busy: one for every two cores, and at least two at a time.
  workers: Math.max(2, Math.floor(availableParallelism() / 2)),
  timeout: 120_000, // each check runs at three widths and tabs through every control
  forbidOnly: !!process.env.CI,
  // A trace costs more than the flows themselves; ask for one with --trace retain-on-failure.
  use: { screenshot: "only-on-failure" },
})
