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

/** The qualifications of a learner with what needs them most first: one sent back, one to submit, one to ask on for, those on the way. */
export const byNeed = (list: LearnRole[]) => {
  const rank = (x: LearnRole) => (x.returned ? 0 : x.submit ? 1 : todo(x) ? 2 : x.standing?.stage === "signing" ? 3 : x.standing?.stage === "training" ? 4 : 5)
  return [...list].sort((a, b) => rank(a) - rank(b))
}

/** The first line of a line item without its Markdown, for where there is room for one line only. */
export const inBrief = (text: string) => (text.trim().split("\n")[0] ?? "").replace(/^(#+|[-*+>]|\d+[.)])\s+/, "").replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1").replace(/(\*\*|__|~~|`)(.+?)\1/g, "$2").replace(/(^|[^\w*])[*_](\S[^*_]*?)[*_](?!\w)/g, "$1$2")
