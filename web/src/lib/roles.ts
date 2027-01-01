import type { LearnRole } from "@/api/types"

/** A Work Role or certification with its level, as people say it. */
export const titleOf = (x: { name: string; level: string }) => (x.level ? `${x.name}, ${x.level}` : x.name)

/** What a learner can do now for a qualification of theirs, in a sentence. */
export function todo(x: LearnRole) {
  if (x.returned) return "An Owner sent it back: read what is missing."
  if (x.submit) return "Everything is signed. Submit it."
  if (x.standing?.stage === "qualified" && x.askBook) return "Ask for the Skillbook to go on."
  return ""
}
