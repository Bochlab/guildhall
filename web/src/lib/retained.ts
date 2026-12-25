import type { PersonImpact } from "@/api/types"

// heldNames names the tables that keep a person in words, for those the counts do not cover.
const heldNames: Record<string, string> = {
  exam_takes: "Exam sittings", course_launches: "Course launches", course_version_launches: "Course launches",
  blueprint_launches: "Range launches", unit_passes: "unit passes", registrations: "Course registrations",
  player_actors: "Course statements", campaign_opens: "Campaign progress", campaign_receipts: "Campaign completion receipts",
}
const counted = ["attempts", "exam_records", "player_registrations"]

// retainedText says what learning records keep a person, and how to offboard them instead; for someone
// already disabled, only that their records stay.
export function retainedText(n: PersonImpact, disabled = false): string {
  const counts: [number, string, string][] = [
    [n.attempts, "Attempt", "Attempts"], [n.examRecords, "signed Exam result", "signed Exam results"], [n.reviews, "Review", "Reviews"],
    [n.registrations, "Course registration", "Course registrations"],
    [n.launches, "Course launch", "Course launches"],
  ]
  const parts = counts.filter(([c]) => c > 0).map(([c, one, many]) => `${c} ${c === 1 ? one : many}`)
  for (const t of n.held ?? []) {
    const name = counted.includes(t) ? "" : (heldNames[t] ?? "other history")
    if (name && !parts.some((p) => p.endsWith(name)) && !parts.includes(name) && !(name === "Course launches" && n.launches > 0)) parts.push(name)
  }
  const held = parts.length ? parts.join(", ") : "Course statements"
  const kept = `They have learning records (${held}), which Delete does not take, so they stay. Erase takes the person with their records.`
  return disabled ? `${kept} They are already disabled: nothing more is needed to offboard them.` : `${kept} Disable them to offboard: they can no longer sign in, and their records stay.`
}

const several = (rows: [number, string, string][]) => rows.filter(([n]) => n > 0).map(([n, one, many]) => `${n} ${n === 1 ? one : many}`)

/** What of a person others still use, so that it stays when they are erased, without their name. */
export const staysText = (n: PersonImpact) => several([
  [n.revisions, "save in the Forge", "saves in the Forge"], [n.releases, "release they made or approved", "releases they made or approved"],
  [n.assignments, "Assignment", "Assignments"], [n.signOffs, "Exam sign-off", "Exam sign-offs"],
])

/** The learning records that go with them. */
export const goesText = (n: PersonImpact) => several([
  [n.attempts, "Attempt", "Attempts"], [n.examRecords, "signed Exam result", "signed Exam results"], [n.registrations, "Course registration", "Course registrations"],
])
