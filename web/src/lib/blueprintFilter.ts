import type { Blueprint } from "@/api/types"
import { hasStatus, type Entry } from "./versions"

export const STATUSES = ["all", "candidate", "approved", "retired"] as const
export type StatusFilter = (typeof STATUSES)[number]

export { RANKS } from "./course"

const matches = (b: Blueprint, search: string) => {
  const q = search.trim().toLowerCase()
  return !q || [b.name, b.slug, b.description, ...b.tags].some((t) => t.toLowerCase().includes(q))
}

/** Counts of Blueprints per status filter, one per Blueprint whatever its versions, and those that match the filter
 * and the search, which reads the version each shows. */
export function filterBlueprints(all: Entry<Blueprint>[], status: StatusFilter, search: string) {
  const counts = Object.fromEntries(STATUSES.map((s) => [s, all.filter((e) => hasStatus(e, s)).length])) as Record<StatusFilter, number>
  const shown = all.filter((e) => hasStatus(e, status) && matches(e.shown, search))
  return { counts, shown }
}

/** The Blueprints that have this Rank ("all" for any) and match the search. */
export const filterByRank = (all: Blueprint[], rank: string, search: string) => all.filter((b) => (rank === "all" || b.rank === rank) && matches(b, search))
