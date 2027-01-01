import type { AuditEvent } from "@/api/types"

/** The kinds of event the audit keeps, by what their actions begin with, each with the words for one and for its filter. */
export const GROUPS: [prefix: string, one: string, all: string][] = [
  ["login", "Sign-in", "Sign-ins"], ["logout", "Sign-out", "Sign-outs"], ["sessions", "Sign-ins", "Signing everyone out"], ["setup", "Setup", "Setup"],
  ["person", "Person", "People"], ["class", "Class", "Classes"], ["assignment", "Assignment", "Assignments"], ["exam", "Exam", "Exams"],
  ["organization", "Organization", "Organizations"], ["role", "Qualification", "Qualifications"], ["skillbook", "Skillbook", "Skillbooks"],
  ["campaign", "Campaign", "Campaign assessments"],
  ["scenario", "Scenario", "Scenarios"], ["simulation", "Simulation", "Simulations"],
  ["path", "Path", "Paths"], ["guide", "Instructor guide", "Instructor guides"],
  ["course", "Course", "Course launches"], ["forge", "Forge", "The Forge"], ["key", "API key", "API keys"], ["catalog", "Content", "Content and what Ludus holds"],
  ["range", "Range", "Ranges destroyed"], ["ludus", "Ludus", "The Ludus connection"], ["settings", "Settings", "Settings"], ["records", "Learning records", "Learning records"],
  ["lms", "Other LMS", "Other LMSs"], ["health", "Health", "Health"], ["access", "Access", "Pages refused"], ["audit", "Audit", "Reads of the audit"],
]

const NAMES: Record<string, string> = { ludus: "Ludus", sso: "SSO", oidc: "single sign-on", id: "ID" }

/** What happened, in words made from the action's own name, so that a new action reads well without a list of them. */
export function whatHappened({ action }: Pick<AuditEvent, "action">) {
  const [group, ...rest] = action.split(".")
  const one = GROUPS.find(([p]) => p === group)?.[1] ?? group
  const words = rest.join(" ").split(/[_ ]/).filter(Boolean).map((w) => NAMES[w] ?? w).join(" ")
  return words ? `${one}: ${words}` : one
}

/** What it was done to: "person:sam@example.com" as "person sam@example.com", or nothing where the kind says no more than what happened. */
export function doneTo(target: string) {
  const i = target.indexOf(":")
  return i < 0 ? "" : `${target.slice(0, i).replace(/_/g, " ")} ${target.slice(i + 1)}`
}

/** Why, or what about it: a Class by its name, a word of the server's in plain letters, and else as it is kept. */
export function reasonOf(reason: string, classes: { id: number; name: string }[] = []) {
  const org = /^(organization|role|simulation):(\d+)$/.exec(reason)
  if (org) return `${GROUPS.find(([p]) => p === org[1])![1]} ${org[2]}`
  const id = /^class:(\d+)$/.exec(reason)?.[1]
  if (id) return `Class ${classes.find((c) => c.id === Number(id))?.name ?? id}`
  return /^[a-z_]+$/.test(reason) ? reason.replace(/_/g, " ") : reason
}
