import { describe, expect, it } from "vitest"
import type { MyAssignment } from "@/api/types"
import { day, kindOf } from "./format"
import { asOne, campaignAt, campaignNext, campaignOf, comingUp, completedText, byCourse, hrefOf, soonestFirst, unlocks } from "./home"

const asg = (o: Partial<MyAssignment>): MyAssignment =>
  ({ id: 1, kind: "course", slug: "c", title: "C", style: "course", units: [], opensOn: "", closesOn: "", dueOn: "", open: true, createdBy: "", unitsPassed: 0, unitsTotal: 0, pastDue: false, ...o })

describe("soonestFirst", () => {
  it("orders what is assigned by the first day that still counts: missed, due, closing, opening, none", () => {
    const groups = [
      [asg({ id: 1, opensOn: "2026-11-28", closesOn: "2026-12-05" })],
      [asg({ id: 2, opensOn: "2026-11-20", closesOn: "2026-11-27" }), asg({ id: 6, dueOn: "2026-11-26" })],
      [asg({ id: 3 })],
      [asg({ id: 4, dueOn: "2026-11-24", kind: "blueprint", pastDue: true })],
      [asg({ id: 5, dueOn: "2026-11-20", kind: "blueprint" })],
    ]
    expect(soonestFirst(groups, "2026-11-25").map((g) => g[0].id)).toEqual([4, 2, 1, 3, 5])
  })
})

describe("comingUp", () => {
  it("says a title once a day, with all that happens to it then", () => {
    const groups = [
      [asg({ title: "Flags", dueOn: "2026-11-28", closesOn: "2026-11-28" }), asg({ title: "Flags", closesOn: "2026-11-28" }), asg({ title: "Flags", closesOn: "2026-11-30" })],
      [asg({ title: "Logs", dueOn: "2026-11-27" })],
    ]
    expect(comingUp(groups, "2026-11-25")).toEqual([
      { day: "2026-11-27", title: "Logs", what: "due" }, { day: "2026-11-28", title: "Flags", what: "due and closes" }, { day: "2026-11-30", title: "Flags", what: "closes" },
    ])
  })
})

describe("a Course that two Classes ask for", () => {
  const red = asg({ id: 1, title: "Flags", closesOn: "2026-11-28", dueOn: "2026-11-24", pastDue: true })
  const blue = asg({ id: 2, title: "Flags", closesOn: "2026-12-05", dueOn: "2026-12-01" })
  const says = (g: MyAssignment[], today: string) => asOne(g, today).map((a) => [a.id, a.dueOn, a.pastDue])
  it("has one due date, the first that is still ahead", () => {
    expect(says([red, blue], "2026-11-25")).toEqual([[1, "", false], [2, "2026-12-01", false]])
    expect(says([{ ...red, dueOn: "2026-11-30", pastDue: false }, blue], "2026-11-25")).toEqual([[1, "2026-11-30", false], [2, "", false]])
    expect(comingUp([[red, blue]], "2026-11-25")).toEqual([
      { day: "2026-11-28", title: "Flags", what: "closes" }, { day: "2026-12-01", title: "Flags", what: "due" }, { day: "2026-12-05", title: "Flags", what: "closes" },
    ])
  })
  it("is past due once none is ahead, by the last of them", () => {
    expect(says([red, { ...blue, pastDue: true }], "2026-12-02")).toEqual([[1, "", false], [2, "2026-12-01", true]])
  })
  it("says nothing of a window that closed while another holds or is to come", () => {
    const closed = { ...red, open: false }
    expect(says([closed, blue], "2026-11-30")).toEqual([[2, "2026-12-01", false]])
    expect(says([closed, { ...blue, open: false, opensOn: "2026-12-01" }], "2026-11-30")).toEqual([[2, "2026-12-01", false]])
    expect(says([closed], "2026-11-30")).toEqual([[1, "2026-11-24", true]])
  })
})

describe("kindOf", () => {
  it("names what an Assignment gives", () => {
    expect([asg({}), asg({ style: "ctf" }), asg({ style: "exam" }), asg({ kind: "blueprint", style: "" })].map(kindOf)).toEqual(["Course", "CTF", "Exam", "Range design"])
    expect(kindOf(asg({ kind: "campaign", slug: "", style: "" }))).toBe("Campaign")
  })
})

describe("a Campaign on Home", () => {
  const campaign = (id: number, steps: MyAssignment["steps"]) => asg({ id, kind: "campaign", slug: "", style: "", title: `Campaign ${id}`, goal: "Learn.", steps })
  it("is its own row, apart from every other Campaign and from its Courses' own Assignments", () => {
    const rows = byCourse([campaign(1, []), campaign(2, []), asg({ id: 3, slug: "file-basics" })])
    expect(rows.map((g) => g.map((a) => a.id))).toEqual([[1], [2], [3]])
  })
  const at = (position: number, status?: string, locked = false) => ({ position, slug: `c${position}`, title: `C ${position}`, status, locked })
  it("opens its own page, which leads to the first open Course that is not passed, else to the last one", () => {
    expect(hrefOf(campaign(7, []))).toBe("/campaigns/7")
    expect(campaignAt(campaign(1, [at(1, "passed"), at(2, "not_started"), { position: 3, locked: true }]))?.position).toBe(2)
    expect(campaignAt(campaign(1, [at(1, "passed"), at(2, "passed")]))?.position).toBe(2)
    expect(campaignAt(campaign(1, [{ position: 1, locked: true }, at(2, "not_started", true)]))).toBeUndefined()
  })
  it("says what opens a locked Course", () => {
    const steps = [at(1, "passed"), at(2, "in_progress"), { position: 3, locked: true }, { position: 4, locked: true }]
    expect([3, 4].map((p) => unlocks(steps, p))).toEqual(["Opens once you pass Course 2", "Opens once you pass Courses 2 to 3"])
  })
  it("names itself beside a Course that it opens, until it is completed or closed", () => {
    const c = { ...campaign(1, [at(1, "passed"), at(2, "in_progress"), at(3, "not_started", true)]) }
    expect(campaignOf([asg({ slug: "c2" }), c], "c2")).toEqual({ id: 1, title: "Campaign 1", place: "Course 2 of 3" })
    expect(campaignOf([c], "c3")).toBeUndefined()
    expect(campaignOf([{ ...c, open: false }], "c2")).toBeUndefined()
    expect(campaignOf([{ ...c, receipt: { completedAt: "2026-11-24T10:00:00Z", versions: [1, 1, 1] } }], "c2")).toBeUndefined()
  })
})

describe("byCourse", () => {
  const a = (id: number, slug: string, open: boolean, style = "course") => ({ id, kind: "course", slug, open, style }) as unknown as MyAssignment
  it("puts every grant of one Course together, the open ones first, and keeps Exam sittings apart", () => {
    const got = byCourse([a(1, "geo", false), a(2, "acts", true), a(3, "geo", true), a(4, "final", true, "exam"), a(5, "final", true, "exam")])
    expect(got.map((g) => g.map((x) => x.id))).toEqual([[3, 1], [2], [4], [5]])
  })
})

describe("campaignNext", () => {
  const open = { open: true, opensOn: "", closesOn: "" }
  const steps = [
    { position: 1, slug: "a", title: "File basics", locked: false, status: "passed", version: 2 },
    { position: 2, slug: "b", title: "Shared folders", locked: false, status: "in_progress", version: 1 },
  ]
  it("says the Course a member opens next, as their Home does, with its version", () => {
    const n = campaignNext({ stepsDone: 1, steps }, open)
    expect([n.label, n.text, n.at?.slug, n.at?.version]).toEqual(["In progress", "Next: open Shared folders (Course 2, v1)", "b", 1])
    expect(campaignNext({ stepsDone: 0, steps: [{ ...steps[0], status: "not_started" }, { ...steps[1], locked: true, status: "not_started" }] }, open).label).toBe("Not started")
  })
  it("tells a finished Campaign, a closed window, one not open yet and a wait apart", () => {
    expect(campaignNext({ stepsDone: 2, status: "passed", steps }, { ...open, open: false, closesOn: "2026-12-01" }).label).toBe("Finished")
    // A kept receipt stays finished, with its day and versions, whatever its Courses read since.
    const receipt = { completedAt: "2026-12-20T10:00:00Z", versions: [1, 3] }
    const kept = campaignNext({ stepsDone: 1, steps, receipt, waiting: "Course 1 has a new version since it counted for you." }, { ...open, open: false, closesOn: "2026-12-01" })
    expect([kept.label, kept.tone, kept.text]).toEqual(["Finished", "ok", `${completedText(receipt)}.`])
    expect(completedText(receipt)).toBe(`Completed ${day(receipt.completedAt)} on Course 1 v1, Course 2 v3`)
    const closed = campaignNext({ stepsDone: 1, steps }, { open: false, opensOn: "", closesOn: "2026-12-01" })
    expect([closed.label, closed.tone, closed.text]).toEqual(["Window closed", "bad", `Closed on ${day("2026-12-01")} with 1 of 2 Courses left. This Campaign no longer allows launches.`])
    const pending = { stepsDone: 0, steps, waiting: "Course 1 needs staff." }
    const future = campaignNext({ ...pending, opensLater: true }, { open: false, opensOn: "2026-12-21", closesOn: "" })
    expect(future.label).toBe(`Opens ${day("2026-12-21")}`)
    expect(future.text).toContain(pending.waiting)
    expect(campaignNext(pending, { open: false, opensOn: "", closesOn: "2026-12-01" }).text).toContain(pending.waiting)
    const waiting = campaignNext({ stepsDone: 0, waiting: "Course 1's latest results are not confirmed yet.", steps }, open)
    expect([waiting.label, waiting.text]).toEqual(["Waiting", "Course 1's latest results are not confirmed yet."])
  })
})
