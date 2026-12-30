import type { CampaignStep, HomeCourse } from "@/api/types"

export type StudyPath = { title: string; courses: HomeCourse[]; key: string }

// An author can include several paths in one Course package. Never infer the missing
// steps of an incomplete set, or sort a tied position by the learner’s catalog order.
export function studyPaths(courses: HomeCourse[] = []): StudyPath[] {
  const groups = new Map<string, { course: HomeCourse; position: number; count: number }[]>()
  for (const course of courses) {
    for (const tag of course.pathTags ?? []) {
      const match = /^path:([1-9]\d*)\/([1-9]\d*):(.+)$/.exec(tag)
      if (!match) continue
      const title = match[3].trim()
      const group = groups.get(title) ?? []
      group.push({ course, position: Number(match[1]), count: Number(match[2]) })
      groups.set(title, group)
    }
  }
  const paths = new Map<string, StudyPath>()
  for (const [title, group] of groups) {
    if (!title || group.length < 2) continue
    group.sort((a, b) => a.position - b.position)
    if (!group.every((step, i) => step.count === group.length && step.position === i + 1)) continue
    const ids = group.map((step) => step.course.id)
    if (new Set(ids).size !== ids.length) continue
    const key = ids.join("-")
    paths.set(key, { title, key, courses: group.map((step) => step.course) })
  }
  return [...paths.values()].sort((a, b) => a.title.localeCompare(b.title))
}

export function sameSequence(path: StudyPath, steps: CampaignStep[] = []) {
  return steps.length === path.courses.length && steps.every((s, i) => {
    const c = path.courses[i]
    return c.slug === s.slug && (!s.version || !c.version || s.version === c.version)
  })
}

/** Describe only steps that the learner can open. A Course can have a
 * hands-on estimate without an estimate for its readings or quizzes. */
export function pathInfo(courses: HomeCourse[], total = courses.length) {
  const tags = [...new Set(courses.flatMap(c => c.topics ?? []))]
  const values = (prefix: string) => tags.filter(t => t.startsWith(prefix)).map(t => t.slice(prefix.length).trim()).filter(Boolean)
  const roles = values("role:")
  const topics = tags.filter(t => !/^(role|entry):/.test(t)).map(t => t.replaceAll("-", " "))
  const entry = courses[0]?.topics?.filter(t => t.startsWith("entry:")).map(t => t.slice(6).trim()).filter(Boolean).join(", ")
  const minutes = courses.reduce((n,c) => n + (c.minutes ?? 0), 0)
  const partial = courses.length !== total || courses.some(c => !c.equipment)
  const equipment = courses.some(c => c.equipment === "required") ? "Range required" :
    partial ? "Equipment details incomplete" : courses.some(c => c.equipment === "optional") ? "Optional Range" : "No Range required"
  const terms = [...topics, ...roles, ...courses.flatMap(c => [c.title, c.goal])].join(" ")
  return { roles, topics, entry, minutes, equipment, partial, terms }
}
