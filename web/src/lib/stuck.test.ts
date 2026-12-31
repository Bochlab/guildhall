import { expect, it } from "vitest"
import { stuck } from "./stuck"

const now = new Date("2026-12-10T12:00:00Z")

it("three misses of the same unit, or five days of silence, say that somebody may need help", () => {
  expect(stuck({ tries: 2, nextUnit: "Find the user", lastActivity: "2026-12-10T08:00:00Z" }, now)).toBeUndefined()
  expect(stuck({ tries: 3, nextUnit: "Find the user", lastActivity: "2026-12-10T08:00:00Z" }, now)?.says).toBe("3 tries at Find the user, not passed yet")
  expect(stuck({ lastActivity: "2026-12-06T08:00:00Z" }, now)).toBeUndefined()
  expect(stuck({ nextUnit: "Read the log", lastActivity: "2026-12-05T08:00:00Z" }, now)).toEqual({ kind: "quiet", says: "Last active 5 days ago. Next is Read the log" })
  // Both at once: what they try and miss says more than the silence after it.
  expect(stuck({ tries: 4, nextUnit: "Find the user", lastActivity: "2026-12-01T08:00:00Z" }, now)?.kind).toBe("tries")
  expect(stuck({}, now)).toBeUndefined()
})
