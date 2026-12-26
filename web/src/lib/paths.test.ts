import { expect, it } from "vitest"
import { studyPaths } from "./paths"

const one = { id: 21, slug: "first", title: "DNS", status: "passed", pathTags: ["path:1/2:Admin"] }
const two = { id: 12, slug: "last", title: "Domains", status: "not_started", pathTags: ["path:2/2:Admin"] }

it("uses the author’s order, even when the catalog is sorted by title", () => {
  expect(studyPaths([two, one])).toEqual([{ title: "Admin", courses: [one, two], key: "21-12" }])
})

it("hides partial, ambiguous and inconsistent paths without allocating by a supplied count", () => {
  expect(studyPaths([one])).toEqual([])
  expect(studyPaths([one, two, { ...two, id: 33 }])).toEqual([])
  expect(studyPaths([one, { ...two, pathTags: ["path:2/3:Admin"] }])).toEqual([])
  expect(studyPaths([{ ...one, pathTags: ["path:1/2:Admin", "path:2/2:Admin"] }])).toEqual([])
  expect(studyPaths([{ ...one, pathTags: ["path:1/99999999:Admin"] }])).toEqual([])
})
