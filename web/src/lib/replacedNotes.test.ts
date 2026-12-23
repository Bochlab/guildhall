import { describe, expect, it } from "vitest"
import type { Dependency } from "@/api/types"
import { historyText, replacedNotes } from "./replacedNotes"

const dep = (id: number, x: Partial<Dependency> = {}) => ({ id, status: "replaced", installed: false, unsure: false, historical: true, restores: false, build: "", ...x }) as Dependency

describe("replacedNotes", () => {
  it("claims another version installed only when one is", () => {
    const d = dep(3)
    expect(replacedNotes(d, [d, dep(4, { status: "approved", installed: true, historical: false })]).map((n) => n.text)).toEqual([
      "Guildhall has since installed another version",
      "History: a later version was installed, so Guildhall never installs this one again",
    ])
  })

  // After an upgrade that lost the record, Ludus may still list a built copy: nothing here contradicts the Build badge
  // or claims an order Guildhall does not know.
  for (const build of ["built", "", "not built"]) {
    it(`says only what Guildhall recorded for an entry that is all history, with build "${build}"`, () => {
      const d = dep(3, { build })
      const all = [d, dep(2, { build }), dep(1, { build })]
      expect(replacedNotes(d, all).map((n) => n.text)).toEqual([
        "Guildhall has no recorded installation for this name",
        "History: Guildhall never installs this version again",
      ])
      expect(historyText(all[1], all)).toBe("History: Guildhall never installs this version again")
    })
  }

  it("offers the restore of a removed template", () => {
    const d = dep(3, { historical: false, restores: true })
    expect(replacedNotes(d, [d, dep(4)]).map((n) => n.text)).toEqual(["Removed from Ludus by a replacement that failed: restore it"])
  })

  it("says nothing of a version not replaced", () => {
    expect(replacedNotes(dep(1, { status: "approved" }), [])).toEqual([])
  })
})
