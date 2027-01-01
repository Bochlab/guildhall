import { renderToStaticMarkup } from "react-dom/server"
import { expect, test } from "vitest"
import type { ReadyLine, ReadyTeam } from "@/api/types"
import { Places, State, type Sum, sumOf, teamsWith, worst } from "./ready"

const line = (l: Partial<ReadyLine>): ReadyLine => ({ roleId: 1, role: 0, training: 0, qualified: 0, signing: 0, submitted: 0, certified: 0, ready: 0, own: 0, needs: 0, missing: 0, coming: 0, ...l })
const team = (id: number, parentId: number, l: Partial<ReadyLine>) => ({ id, parentId, name: `Team ${id}`, within: [], owner: false, counts: [line(l)] }) as unknown as ReadyTeam
const html = (s: Sum) => renderToStaticMarkup(<><Places s={s} label="Night Watch" /><State s={s} /></>)

test("somebody too many in one qualification fills no place of another", () => {
  // Three of two are ready in the first, and nobody is there for the second.
  const s = sumOf([line({ needs: 2, ready: 3, certified: 3, signing: 1 }), line({ needs: 2, missing: 2 })])
  expect(s).toEqual({ needs: 4, filled: 2, coming: 0, open: 2, ready: 3, way: 1 })
  expect(html(s)).toContain("Night Watch: 2 of 4 ready, 2 nobody yet, 2 more than needed")
  expect(html(s)).toContain("2 nobody yet</span>")
})

test("a place is ready, on the way or open, each with its own block, and a large number is one bar in parts", () => {
  const blocks = (s: Sum) => html(s).match(/<i /g)?.length
  expect(blocks(sumOf([line({ needs: 6, missing: 4, coming: 2, certified: 2, ready: 2, signing: 2 })]))).toBe(6)
  expect(blocks(sumOf([line({ needs: 600, missing: 400, coming: 200, certified: 200, ready: 200, signing: 200 })]))).toBe(3)
  expect(html(sumOf([line({ certified: 1, ready: 1 })]))).toContain("No number set")
  expect(html(sumOf([line({ needs: 1, certified: 1, ready: 1 })]))).toContain("Enough")
})

test("a team stands with a qualification of its own, not with what the teams in it add up to", () => {
  const sum = [team(1, 0, { needs: 3, missing: 3 }), team(2, 1, { needs: 3, own: 3, missing: 3 })]
  expect(teamsWith(sum, 0).map((t) => t.id)).toEqual([2])
  // Somebody who belongs to the upper one alone is in neither of those below.
  const more = [team(1, 0, { needs: 3, missing: 2, certified: 1, ready: 1 }), team(2, 1, { needs: 3, own: 3, missing: 3 })]
  expect(teamsWith(more, 0).map((t) => t.id)).toEqual([1, 2])
})

test("what nobody fills yet comes before what somebody is on the way to", () => {
  const way = sumOf([line({ needs: 9, missing: 9, coming: 9 })]), open = sumOf([line({ needs: 1, missing: 1 })]), none = sumOf([line({})]), enough = sumOf([line({ needs: 1 })])
  expect([none, enough, way, open].sort(worst)).toEqual([open, way, enough, none])
})
