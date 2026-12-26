import type { HomeCourse } from "@/api/types"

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
