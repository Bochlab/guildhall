import { describe, expect, it } from "vitest"
import { bySlug, hasStatus, oneEach } from "./versions"

type Row = { id: number; slug: string; status: string }
const rows = (...r: [number, string, string][]): Row[] => r.map(([id, slug, status]) => ({ id, slug, status }))
const shown = (rs: Row[]) => oneEach(rs, (r) => r.slug).map((e) => [e.key, e.shown.id, e.newer?.id, e.versions.map((v) => v.id)])

describe("oneEach", () => {
  it("shows one entry per thing: the Approved version, else the newest Candidate, else the newest of the rest", () => {
    // The owner's AD with two DCs: two old Candidates, then 0.1.2 retired and 0.1.2 approved.
    expect(shown(rows([1, "ad", "candidate"], [2, "ad", "candidate"], [3, "ad", "retired"], [4, "ad", "approved"],
      [5, "kali", "replaced"], [6, "kali", "candidate"], [7, "old", "retired"], [9, "old", "replaced"])))
      .toEqual([["ad", 4, undefined, [4, 3, 2, 1]], ["kali", 6, undefined, [6, 5]], ["old", 9, undefined, [9, 7]]])
  })

  it("names a newer Candidate waiting beside the Approved version", () => {
    expect(shown(rows([1, "lab", "replaced"], [2, "lab", "approved"], [3, "lab", "candidate"])))
      .toEqual([["lab", 2, 3, [3, 2, 1]]])
  })

  it("shows the newest of several Approved versions, as a Dependency's not yet installed", () => {
    expect(shown(rows([1, "xrdp", "approved"], [2, "xrdp", "approved"]))).toEqual([["xrdp", 2, undefined, [2, 1]]])
  })
})

describe("bySlug", () => {
  it("names each Blueprint once by its slug, with its latest name and each version once", () => {
    const ref = (id: number, slug: string, name: string, version: string) => ({ id, slug, name, version, status: "approved" })
    expect(bySlug([ref(1, "ad", "AD one", "0.1.2"), ref(5, "kali", "Kali desktop", "1.0.0"), ref(3, "ad", "AD two", "0.1.4"), ref(4, "ad", "AD two", "0.1.4"), ref(6, "other", "AD two", "1.0.0")]))
      .toEqual(["AD two v0.1.2, v0.1.4", "Kali desktop v1.0.0", "AD two v1.0.0"])
  })
})

describe("hasStatus", () => {
  it("counts a Dependency as a Candidate while any revision waits, whichever of two Blueprints was approved first", () => {
    // Kali desktop brought role revision 1, Kali two revision 4; either may be approved first.
    const onlyNewerApproved = oneEach(rows([1, "xrdp", "candidate"], [4, "xrdp", "approved"]), (r) => r.slug)
    const onlyOlderApproved = oneEach(rows([1, "xrdp", "approved"], [4, "xrdp", "candidate"]), (r) => r.slug)
    expect(onlyNewerApproved.map((e) => [e.shown.id, e.newer?.id, hasStatus(e, "candidate"), hasStatus(e, "approved")])).toEqual([[4, undefined, true, true]])
    expect(onlyOlderApproved.map((e) => [e.shown.id, e.newer?.id, hasStatus(e, "candidate"), hasStatus(e, "approved")])).toEqual([[1, 4, true, true]])
  })

  it("counts an entry once, under its shown status, and under Candidate while a newer one waits", () => {
    const es = oneEach(rows([1, "lab", "approved"], [2, "lab", "candidate"], [3, "ad", "retired"]), (r) => r.slug)
    expect(["all", "candidate", "approved", "retired", "replaced"].map((s) => es.filter((e) => hasStatus(e, s)).length)).toEqual([2, 1, 1, 1, 0])
  })
})
