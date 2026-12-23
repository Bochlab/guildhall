import { expect, test } from "vitest"
import type { Blueprint } from "@/api/types"
import { oneEach } from "./versions"
import { filterBlueprints, filterByRank } from "./blueprintFilter"

let id = 0
const bp = (slug: string, status: string, tags: string[] = []) => ({ id: ++id, slug, name: slug.toUpperCase(), description: "", status, tags }) as unknown as Blueprint

const all = oneEach([bp("ad-basic", "candidate", ["windows"]), bp("ubuntu-desktop", "candidate", ["linux"]), bp("old", "retired")], (b) => b.slug)

test("counts every status, whatever the search", () => {
  expect(filterBlueprints(all, "candidate", "zzz").counts).toEqual({ all: 3, candidate: 2, approved: 0, retired: 1 })
})

test("counts entries, not versions: one Blueprint with four versions is one", () => {
  const ad = oneEach([bp("ad", "replaced"), bp("ad", "replaced"), bp("ad", "retired"), bp("ad", "approved"), bp("ad", "candidate")], (b) => b.slug)
  expect(filterBlueprints(ad, "all", "").counts).toEqual({ all: 1, candidate: 1, approved: 1, retired: 0 })
  expect(filterBlueprints(ad, "candidate", "").shown.map((e) => e.shown.status)).toEqual(["approved"])
})

test("filters by status and searches name, slug, and tags", () => {
  expect(filterBlueprints(all, "candidate", "").shown.map((e) => e.key)).toEqual(["ad-basic", "ubuntu-desktop"])
  expect(filterBlueprints(all, "all", " Linux ").shown.map((e) => e.key)).toEqual(["ubuntu-desktop"])
  expect(filterBlueprints(all, "retired", "ad").shown).toEqual([])
})

test("what can be launched filters by Rank and searches", () => {
  const ranked = [{ ...bp("ad-basic", "approved", ["windows"]), rank: "C" }, { ...bp("kali", "approved", ["linux"]), rank: "S+" }] as Blueprint[]
  expect(filterByRank(ranked, "all", "").map((b) => b.slug)).toEqual(["ad-basic", "kali"])
  expect(filterByRank(ranked, "S+", "").map((b) => b.slug)).toEqual(["kali"])
  expect(filterByRank(ranked, "C", "linux")).toEqual([])
  expect(filterByRank(ranked, "all", "WINDOWS").map((b) => b.slug)).toEqual(["ad-basic"])
})
