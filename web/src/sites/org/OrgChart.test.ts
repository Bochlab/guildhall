import { expect, test } from "vitest"
import type { Organization, OrgPerson } from "@/api/types"
import { below, byCategory, categoriesOf, standing, topOf, whoIsWhere } from "./parts"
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

test("an Owner is the first of who is there", () => {
  const one = { ...all[0], owners: [{ id: 2 }] } as Organization
  expect(whoIsWhere([one], 1, [{ id: 1, teams: [] }, { id: 2, teams: [] }] as unknown as OrgPerson[]).get(1)!.map((x) => x.id)).toEqual([2, 1])
})

test("a person stands in the lowest team they are in, and in each where they are in several", () => {
  const p = (id: number, ...teams: number[]) => ({ id, teams: teams.map((t) => ({ id: t, name: "" })) }) as OrgPerson
  const got = whoIsWhere(below(all, all[0]), 1, [p(1), p(2, 2, 3, 6), p(3, 2), p(4, 2, 4, 5)])
  expect(Object.fromEntries([...got].map(([id, l]) => [id, l.map((x) => x.id)]))).toEqual({ 1: [1], 2: [3], 3: [], 6: [2], 4: [4], 5: [4] })
})

test("a Work Role is under its category, or under what has it, and a category is one whatever its capitals", () => {
  const role = (id: number, name: string, category = "", level = "", archived = false) => ({ id, name, category, level, archived })
  const list = [{ ...all[0], roles: [role(1, "Hunter", "Red Team", "Basic"), role(2, "Hunter", "Red Team", "Senior"), role(3, "Clerk"), role(6, "Old", "Gone", "", true)] }, { ...all[1], roles: [role(4, "Breaker", "red team"), role(5, "Hunter")] }] as Organization[]
  const got = (old: boolean) => Object.fromEntries(byCategory(list, old).map((c) => [c.title, c.roles.map((r) => r.levels.map((l) => l.id))]))
  expect(got(false)).toEqual({ "Red Team": [[1, 2], [4]], T1: [[3]], T2: [[5]] })
  expect(Object.keys(got(true))).toEqual(["Gone", "Red Team", "T1", "T2"])
  expect(categoriesOf(list)).toEqual(["Gone", "Red Team"])
})

test("somebody shows with the Work Roles they are in, the highest level first", () => {
  const p = { roles: [{ id: 1, name: "Clerk", level: "", state: "active" }, { id: 2, name: "Hunter, Basic", level: "Basic", state: "active" }, { id: 3, name: "Breaker, Master", level: "Master", state: "active" }, { id: 4, name: "Asked, Master", level: "Master", state: "requested" }] } as OrgPerson
  expect(standing(p, ["Basic", "Senior", "Master"].map((name, id) => ({ id, name })))).toEqual([{ id: 3, name: "Breaker", level: "Master", rank: 3 }, { id: 2, name: "Hunter", level: "Basic", rank: 1 }, { id: 1, name: "Clerk", level: "", rank: 0 }])
})
