import { expect, test } from "vitest"
import type { Blueprint } from "@/api/types"
import { filterByRank } from "./blueprintFilter"

let id = 0
const bp = (slug: string, status: string, tags: string[] = []) => ({ id: ++id, slug, name: slug.toUpperCase(), description: "", status, tags }) as unknown as Blueprint

test("what can be launched filters by Rank and searches", () => {
  const ranked = [{ ...bp("ad-basic", "approved", ["windows"]), rank: "C" }, { ...bp("kali", "approved", ["linux"]), rank: "S+" }] as Blueprint[]
  expect(filterByRank(ranked, "all", "").map((b) => b.slug)).toEqual(["ad-basic", "kali"])
  expect(filterByRank(ranked, "S+", "").map((b) => b.slug)).toEqual(["kali"])
  expect(filterByRank(ranked, "C", "linux")).toEqual([])
  expect(filterByRank(ranked, "all", "WINDOWS").map((b) => b.slug)).toEqual(["ad-basic"])
})
