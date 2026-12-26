import { renderToStaticMarkup } from "react-dom/server"
import { MemoryRouter } from "react-router"
import { expect, test, vi } from "vitest"
import type { LearnCourse, LearnUnit } from "@/api/types"
import { CourseCard, CourseCards } from "./CourseCard"

const filters = new Map<string, string>()
vi.mock("./place", () => ({ useKept: (key: string) => [filters.get(key) ?? "", vi.fn()] }))

const lab = (name: string, optional = false) => ({
  kind: "range", title: "Practice", moveOn: optional ? "NotApplicable" : "Passed",
  blueprint: { name, tags: ["windows"], vms: [] },
}) as unknown as LearnUnit
const course = (title: string, ...units: LearnUnit[]) => ({
  title, slug: title, description: "A lesson", style: "course", tags: ["active-directory", "audit"], units,
  progress: { status: "in_progress", units: 2, unitsPassed: 1 },
}) as LearnCourse
const optional = course("Permissions", lab("North", true), lab("South", true))
const mixed = course("Policy", lab("West"), lab("East", true))
const reading = { ...course("Introduction"), progress: undefined }
const all = [optional, mixed, reading, ...Array.from({ length: 4 }, (_, i) => ({ ...reading, title: "Reading " + i, tags: [] }))]
function shown(values: Record<string, string>) {
  filters.clear()
  for (const [k, v] of Object.entries(values)) filters.set(k, v)
  let titles: string[] = []
  renderToStaticMarkup(<CourseCards noun="Courses" all={all}>{(list) => { titles = list.map((c) => c.title); return null }}</CourseCards>)
  return titles
}

test("search matches category, tag and lab name alongside progress and Range requirements", () => {
  expect(shown({ search: " Active Directory ", progress: "In progress" })).toEqual(["Permissions", "Policy"])
  expect(shown({ search: "AUDIT", range: "Optional only" })).toEqual(["Permissions"])
  expect(shown({ search: "south" })).toEqual(["Permissions"])
  expect(shown({ search: "audit", range: "No Range" })).toEqual(["Introduction"])
  expect(shown({ range: "Required" })).toEqual(["Policy"])
  expect(shown({ range: "Required", progress: "Not started" })).toEqual([])
})

test("a learner can distinguish multiple optional labs and mixed requirements by name", () => {
  const render = (c: LearnCourse) => renderToStaticMarkup(<MemoryRouter><CourseCard c={c} /></MemoryRouter>)
  expect(render(optional)).toContain("North")
  expect(render(optional)).toContain("South")
  expect(render(optional)).toContain("2 optional Range Units")
  expect(render(mixed)).toContain("Required")
  expect(render(mixed)).toContain("Optional")
})
