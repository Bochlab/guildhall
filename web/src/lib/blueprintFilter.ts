import type { Blueprint } from "@/api/types"

export const STATUSES = ["all", "candidate", "approved", "retired"] as const
export type StatusFilter = (typeof STATUSES)[number]

export { RANKS } from "./course"

const matches = (b: Blueprint, search: string) => {
  const q = search.trim().toLowerCase()
  return !q || [b.name, b.slug, b.description, ...b.tags].some((t) => t.toLowerCase().includes(q))
}

/** The Blueprints that have this Rank ("all" for any) and match the search. */
export const filterByRank = (all: Blueprint[], rank: string, search: string) => all.filter((b) => (rank === "all" || b.rank === rank) && matches(b, search))
