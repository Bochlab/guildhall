import { expect, test } from "vitest"
import type { RoleEvent } from "@/api/types"
import { folded } from "./Lately"

const at = (kind: string, person: number, role: number, more: Partial<RoleEvent> = {}) => ({ kind, at: "2027-01-01T12:00:00Z", reason: "", byEmail: "", byName: "", person: { id: person, email: `p${person}@example.com` }, role: { id: role }, ...more }) as RoleEvent
const seen = (...events: RoleEvent[]) => folded(events).map((l) => l.map((e) => `${e.person?.id}/${e.role?.id}`).join(" "))

test("the same about several people or several Work Roles on one day is one line", () => {
  expect(seen(at("requested", 1, 1), at("book_opened", 1, 1), at("requested", 2, 1), at("requested", 3, 1))).toEqual(["1/1 2/1 3/1", "1/1"])
  expect(seen(at("requested", 1, 1, { byEmail: "p1@example.com" }), at("requested", 2, 1, { byEmail: "p2@example.com" }))).toEqual(["1/1 2/1"]) // each asked for themself
  expect(seen(at("assigned", 1, 1), at("assigned", 1, 2), at("assigned", 1, 3))).toEqual(["1/1 1/2 1/3"])
})

test("another day, reason or decider, or another person in another Work Role, stands alone", () => {
  expect(seen(at("requested", 1, 1), at("requested", 2, 1, { at: "2026-12-29T12:00:00Z" }))).toHaveLength(2)
  expect(seen(at("declined", 1, 1, { reason: "Too early." }), at("declined", 2, 1, { reason: "No room." }))).toHaveLength(2)
  expect(seen(at("approved", 1, 1, { byEmail: "a@example.com" }), at("approved", 2, 1, { byEmail: "b@example.com" }))).toHaveLength(2)
  expect(seen(at("requested", 1, 1), at("requested", 2, 2))).toHaveLength(2)
  // Lines of several people are not mixed with each other, as nobody could tell who has which.
  expect(seen(at("requested", 1, 1), at("requested", 2, 1), at("requested", 1, 2), at("requested", 2, 2))).toEqual(["1/1 2/1", "1/2 2/2"])
  // Whoever asked twice did so twice.
  expect(seen(at("requested", 1, 1), at("requested", 1, 1))).toHaveLength(2)
})
