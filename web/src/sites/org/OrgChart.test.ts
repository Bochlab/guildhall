import { expect, test } from "vitest"
import type { ChartPerson, Organization } from "@/api/types"
import { below, byCategory, categoriesOf, standing, topOf } from "./parts"
import { placed } from "./OrgChart"

const at = (id: number, parentId: number) => ({ id, parentId, name: `T${id}` }) as Organization
//        1
//     2     5
//   3   4
//   6
const all = [at(1, 0), at(2, 1), at(3, 2), at(6, 3), at(4, 2), at(5, 1), at(9, 0)]

test("a team stands over the middle of its own, and no two in one place", () => {
  const p = placed(all, 1)
  expect(Object.fromEntries(p)).toEqual({ 6: { x: 0, y: 3 }, 3: { x: 0, y: 2 }, 4: { x: 1, y: 2 }, 2: { x: 0.5, y: 1 }, 5: { x: 2, y: 1 }, 1: { x: 1.25, y: 0 } })
  expect(new Set([...p.values()].map((x) => `${x.x} ${x.y}`)).size).toBe(6)
})

test("below holds a team with everything in it, and topOf finds the Organization", () => {
  expect(below(all, all[1]).map((o) => o.id)).toEqual([2, 3, 6, 4])
  expect([topOf(all, all[3]).id, topOf(all, all[6]).id]).toEqual([1, 9])
})

test("a Work Role is under its category, or under what has it, and a category is one whatever its capitals", () => {
  const role = (id: number, name: string, category = "", level = "", archived = false, kind = "role") => ({ id, name, category, level, archived, kind })
  const list = [{ ...all[0], roles: [role(1, "Hunter", "Red Team", "Basic"), role(2, "Hunter", "Red Team", "Senior"), role(3, "Clerk"), role(6, "Old", "Gone", "", true)] }, { ...all[1], roles: [role(4, "Breaker", "red team"), role(5, "Hunter"), role(7, "Team Lead", "", "", false, "certification")] }] as Organization[]
  const got = (old: boolean) => Object.fromEntries(byCategory(list, old).map((c) => [c.title, c.roles.map((r) => r.levels.map((l) => l.id))]))
  expect(got(false)).toEqual({ "Red Team": [[1, 2], [4]], T1: [[3]], T2: [[5]], Certifications: [[7]] })
  expect(Object.keys(got(true))).toEqual(["Certifications", "Gone", "Red Team", "T1", "T2"])
  expect(categoriesOf(list)).toEqual(["Gone", "Red Team"])
})

test("a certification stands apart from the Work Roles of somebody", () => {
  const p = { roles: [{ id: 3, name: "Pentester", kind: "role", level: "Senior", rank: 2 }, { id: 1, name: "Team Lead", kind: "certification", level: "", rank: 0 }, { id: 4, name: "Clerk", kind: "role", level: "", rank: 0 }] } as ChartPerson
  const { roles, certifications } = standing(p)
  expect([roles.map((r) => r.id), certifications.map((r) => r.id)]).toEqual([[3, 4], [1]])
})
