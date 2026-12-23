import type { CoursePackage, OutlineItem } from "@/api/types"

/** How each cmi5 moveOn rule reads in review. */
export const MOVE_ON: Record<string, string> = {
  Completed: "done once completed", Passed: "done once passed", CompletedAndPassed: "done once completed and passed",
  CompletedOrPassed: "done once completed or passed", NotApplicable: "nothing to do",
}

/** A mastery score as a percentage, exact to a hundredth of a percent, so 0.675 and 0.68 read apart. */
export const masteryPct = (m?: number) => (m === undefined || m === null ? "none" : `${+(m * 100).toFixed(2)}%`)

/** A rule in words, with the mastery score it passes at: "done once passed at 80%". */
export function ruleWords(moveOn: string, mastery?: number) {
  const pass = mastery !== undefined && mastery !== null && moveOn.includes("Passed") ? ` at ${masteryPct(mastery)}` : ""
  return `${MOVE_ON[moveOn] ?? moveOn}${pass}`
}

/** An AU's rule as review reads it: what counts in this Course first, then the publisher's own rule and threshold when
 * this Course changed it (an Exam or a CTF makes it nothing to do), so the original Passed at 80% stays in sight. */
export function auRule(i: Pick<OutlineItem, "moveOn" | "effectiveMoveOn" | "masteryScore">) {
  const e = i.effectiveMoveOn || i.moveOn || ""
  const w = i.moveOn || e
  const words = e === w ? ruleWords(e, i.masteryScore) : `${ruleWords(e)} in this Course; written ${ruleWords(w, i.masteryScore)}`
  const mono = [e, e !== w ? `written ${w}` : "", i.masteryScore !== undefined && i.masteryScore !== null ? `mastery ${i.masteryScore}` : ""].filter(Boolean).join(", ")
  return { words, mono }
}

/** The rule a unit was written with and, where it differs, the one its package carries: a supplementary activity in
 * an Exam or a CTF counts for nothing (NotApplicable), whatever it was written with. */
export function ruleText(p: CoursePackage | undefined, key?: string, written?: string) {
  const w = MOVE_ON[written ?? ""] ?? written ?? ""
  const aus = (p?.manifest as { aus?: { key?: string; effective_move_on?: string }[] } | undefined)?.aus ?? []
  const e = aus.find((a) => a.key === key)?.effective_move_on
  // What counts first, in words; then the rule as it was written.
  return e && e !== written ? `counts as ${MOVE_ON[e] ?? e} in this Course (${e}); written ${w} (${written})` : w
}
