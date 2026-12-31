import type { ActiveCourse } from "@/api/types"
import { inDays, isoDay } from "./format"

/** From how many misses of one unit, and from how many days without any activity, somebody may need their instructor: a first
 * and a second miss are how people learn, and a weekend is no silence. */
export const TRIES = 3
export const QUIET_DAYS = 5

/** Why a learner may need somebody, or nothing. Tries on the unit they are at come before silence. */
export function stuck(r: Pick<ActiveCourse, "tries" | "nextUnit" | "lastActivity">, now = new Date()): { kind: "tries" | "quiet"; says: string } | undefined {
  if ((r.tries ?? 0) >= TRIES) return { kind: "tries", says: `${r.tries} tries at ${r.nextUnit}, not passed yet` }
  if (!r.lastActivity) return undefined
  const today = isoDay(now), last = isoDay(r.lastActivity)
  if (Date.parse(today) - Date.parse(last) >= QUIET_DAYS * 864e5) return { kind: "quiet", says: `Last active ${inDays(last, today)}${r.nextUnit ? `. Next is ${r.nextUnit}` : ""}` }
}
