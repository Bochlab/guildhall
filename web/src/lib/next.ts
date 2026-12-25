import type { Me, ProjectDetail, Release } from "@/api/types"
import { isOpen } from "./forge"

// What comes next on a project, for its page alone.

export type Step = "approved" | "approve" | "others" | "nobody" | "save" | "fix" | "retired" | "done" | "solve" | "running" | "let" | "code" | "test" | "send" | "theirs" | "publish"

/** The one thing to do now on a project, for the person who asks: unit is the Range Unit it is about, "" for a Range design,
 * and who the others who may do it when they may not: none when it is they themselves, but in another role. */
export function nextOf(d: Pick<ProjectDetail, "project" | "releases" | "problems" | "testUnits" | "secondPerson" | "approvers">, { email, isAdmin }: Pick<Me, "email" | "isAdmin">, dirty = false): { step: Step; unit?: string; who: string[] } {
  const p = d.project
  const open = d.releases.find(isOpen)
  const waitFor = (step: Step, who: string[]) => ({ step: who.length ? step : "nobody" as const, who: who.filter((x) => x !== email) })
  if (open?.state === "approved") return { step: "approved", who: [] }
  if (open?.state === "review") return open.whyNot ? waitFor("others", open.approvers) : { step: "approve", who: [] }
  if (dirty) return { step: "save", who: [] }
  if (d.problems.length) return { step: "fix", who: [] }
  if (!open && p.releaseRevision === p.revision && (p.state === "published" || p.state === "retired")) return { step: p.state === "retired" ? "retired" : "done", who: [] }
  // A release of an older revision is not what goes on: the next step makes one of the newest.
  const r = open?.revision === p.revision ? open : undefined
  const left = r ? leftOf(r) : []
  if (r && left.length) {
    if (r.code.length && !r.codeBy) {
      if (r.whyNot) return waitFor("code", r.approvers)
      if (r.submittedBy !== email) return { step: "let", who: [] }
    }
    const last = (u: string) => r.tests.find((t) => t.unit === u)
    const solve = left.find((u) => last(u)?.mine && last(u)!.state === "solve")
    if (solve !== undefined) return { step: "solve", unit: solve, who: [] }
    const free = left.find((u) => !["launching", "grading", "solve"].includes(last(u)?.state ?? ""))
    return free === undefined ? { step: "running", unit: left[0], who: [] } : { step: "test", unit: free, who: [] }
  }
  if (!r && d.testUnits) return { step: "test", who: [] }
  if (r?.whyNot) return waitFor("send", r.approvers)
  if (needsNobody(d, { email, isAdmin })) return { step: "publish", who: [] }
  // Whoever sends a release to review has a hand in it. So who could approve it leaves that to the one who made it.
  if (r && r.submittedBy !== email) return { step: "theirs", who: [r.submittedBy] }
  // An Admin who works as an Author publishes what comes with Guildhall in their own role alone.
  return waitFor("send", (r ?? d).approvers.filter((x) => x !== email))
}

/** Whether a person publishes what they make: with the second person on nobody does, but an Admin what comes with Guildhall. */
export const needsNobody = (d: Pick<ProjectDetail, "secondPerson" | "approvers">, me: Pick<Me, "email" | "isAdmin">) => !d.secondPerson || me.isAdmin && d.approvers.includes(me.email)

/** What a release still has to show on a real Range: Range Units by key, or "" for a Range design. */
export const leftOf = (r: Pick<Release, "kind" | "tests" | "untested">) =>
  (r.kind === "design" ? [""] : unitsOf(r)).filter((u) => !r.tests.some((t) => t.unit === u && t.counts && t.state === "passed"))

/** People by name, as in "kim, lee or 2 more". */
export function anyOf(who: string[]) {
  const names = who.map((x) => x.split("@")[0])
  if (names.length > 3) names.splice(2, names.length, `${names.length - 2} more`)
  return names.length > 1 ? `${names.slice(0, -1).join(", ")} or ${names.at(-1)}` : names[0] ?? ""
}

/** The Range Units of a Course's release: those with a test run, and those the server says have no passed one. */
export function unitsOf(r: Pick<Release, "tests" | "untested">): string[] {
  const missing = /have no passed test run: (.+)$/.exec(r.untested)?.[1].split(", ") ?? []
  return [...new Set([...r.tests.map((t) => t.unit), ...missing])].sort()
}
