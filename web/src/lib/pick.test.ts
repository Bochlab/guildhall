import { expect, test } from "vitest"
import { pick, together, type Pickable } from "./pick"

const person = (id: number, email: string, name = "", more: Partial<Pickable> = {}): Pickable => ({ id, email, name, avatar: "", ...more })
const people = [
  person(1, "webster@example.com", "Ana Marsh"),
  person(2, "jonas.weber@example.com", "Jonas Weber"),
  person(3, "cobweb@example.com", "Cora Webb"),
  person(4, "web@example.com"),
  person(5, "noah@example.com", "Noah Berg"),
]
const ids = (search: string) => pick(people, { search }).map((p) => p.id)

test("the whole email or name comes first, then what begins with it, then the rest", () => {
  expect(ids("web")).toEqual([4, 1, 2, 3])
  expect(ids("Jonas Weber")).toEqual([2])
  expect(ids(" NOAH ")).toEqual([5])
})

test("a slip of the finger still finds them, after everybody it finds as written", () => {
  expect(ids("jonaz")).toEqual([2])
  expect(ids("jweber")).toEqual([2])
  expect(ids("nohas")).toEqual([])
  expect(ids("xy")).toEqual([])
})

test("the two filters are apart from each other, and each person is there once", () => {
  const list = [
    person(1, "a@example.com", "", { classes: ["Red", "Blue"], organizations: ["Harbor"] }),
    person(1, "a@example.com", "", { classes: ["Red", "Blue"], organizations: ["Harbor"] }),
    person(2, "b@example.com", "", { classes: ["Red"], organizations: ["Finance"] }),
    person(3, "c@example.com", "", { classes: [], organizations: ["Harbor"] }),
  ]
  const find = (f: Parameters<typeof pick>[1]) => pick(list, f).map((p) => p.id)
  expect(find({})).toEqual([1, 2, 3])
  expect(find({ group: "Red" })).toEqual([1, 2])
  expect(find({ organization: "Harbor" })).toEqual([1, 3])
  expect(find({ group: "Red", organization: "Harbor" })).toEqual([1])
})

test("staff and who cannot be chosen are not taken with the rest", () => {
  expect(together([person(1, "a@example.com"), person(2, "b@example.com", "", { staff: true }), person(3, "c@example.com", "", { why: "Disabled" })]).map((p) => p.id)).toEqual([1])
})
