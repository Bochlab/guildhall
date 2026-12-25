import { describe, expect, it } from "vitest"
import type { LearnUnit } from "@/api/types"
import { duration, examState, passAt, plural, practiceLine, rangeUnits, styleBadge, submitsLeft, summaryOf, listOf, outlineUnits, requirements, segments, topRank, unitHref } from "./course"

describe("passAt", () => {
  it("takes the points that reach the mark as the grader does, without float error", () => {
    expect(passAt(0.7, 10)).toBe(7)
    expect(passAt(0.1, 30)).toBe(3)
    expect(passAt(0.5, 15)).toBe(8)
    expect(passAt(undefined, 30)).toBe(30)
    expect(passAt(0.63, 8)).toBe(5)
    expect(passAt(0.64, 8)).toBe(6)
    expect(passAt(0.67, 3)).toBe(2)
    expect(passAt(0.624, 100)).toBe(63)
    expect(passAt(1, 300)).toBe(300)
    expect(passAt(0.99, 300)).toBe(296)
  })
})

const unit = (u: Partial<LearnUnit>): LearnUnit => ({ title: "T", kind: "range", ...u })

describe("rangeUnits", () => {
  it("takes the units of kind range, never a page or quiz that has a key", () => {
    const us = [unit({ kind: "page", key: "page:intro.md", page: "intro.md" }), unit({ key: "one" }), unit({ kind: "quiz", key: "final" }), unit({ key: "two" })]
    expect(rangeUnits(us).map((u) => u.key)).toEqual(["one", "two"])
  })
})

describe("summaryOf", () => {
  it("prefers the unit's own summary", () => {
    expect(summaryOf(unit({ summary: "Do it.", text: "Other." }))).toBe("Do it.")
  })
  it("takes the first plain paragraph, skipping headings and lists, and keeps underscores in names", () => {
    const text = "# Title\n\n1. step\n\n> quote\n\nRead `/etc/os_release` and **see** the [docs](http://x).\n\nMore."
    expect(summaryOf(unit({ text }))).toBe("Read /etc/os_release and see the docs.")
  })
  it("falls back to a fixed line when nothing else is there", () => {
    expect(summaryOf(unit({ text: "# Only\n\n- a list" }))).toBe("Launch the Range and follow the instructions.")
  })
  it("caps a long paragraph", () => {
    expect(summaryOf(unit({ text: "x".repeat(300) }))).toHaveLength(200)
  })
})

describe("duration and plural", () => {
  it("say time and counts as people do", () => {
    expect(duration(45)).toBe("45 min")
    expect(duration(90)).toBe("1 h 30 min")
    expect(duration(120)).toBe("2 h")
    expect(plural(1, "Check")).toBe("1 Check")
    expect(plural(2, "VM")).toBe("2 VMs")
  })
})

describe("styleBadge", () => {
  it("names each style with its tone", () => {
    expect(styleBadge("course")).toEqual(["Course", "dim"])
    expect(styleBadge("ctf")).toEqual(["CTF", "ok"])
    expect(styleBadge("exam")).toEqual(["Exam", "warn"])
  })
})

describe("examState", () => {
  it("says where a sitting stands in words", () => {
    expect(examState("scheduled")).toEqual(["Scheduled", "dim"])
    expect(examState("open")).toEqual(["Open", "info"])
    expect(examState("review")).toEqual(["Waiting for review", "warn"])
    expect(examState("passed")).toEqual(["Passed", "ok"])
    expect(examState("failed")).toEqual(["Failed", "bad"])
  })
})

describe("submitsLeft", () => {
  it("counts the Submits a unit of an Exam has left, never below 0", () => {
    expect(submitsLeft(unit({ submits: 2 }))).toBe(2)
    expect(submitsLeft(unit({ submits: 2, submitsUsed: 1 }))).toBe(1)
    expect(submitsLeft(unit({ submits: 1, submitsUsed: 3 }))).toBe(0)
  })
})

describe("unitHref", () => {
  it("leads a Range Unit to its page, an activity into the player and a publisher's AU to its row", () => {
    expect(unitHref("c", { kind: "range", unit: "one" })).toBe("/courses/c/one")
    expect(unitHref("c", { kind: "quiz", au: 2, unit: "final" })).toBe("/courses/c/final")
    expect(unitHref({ slug: "c", style: "ctf" }, { kind: "range", unit: "one" })).toBe("/arena/c/one")
    expect(unitHref({ slug: "c", style: "exam" }, { kind: "range", unit: "one" })).toBe("/courses/c/one")
    expect(unitHref("c", { kind: "publisher", au: 1 })).toBe("/courses/c#au-1")
    expect(unitHref("c", { kind: "quiz", au: 2, unit: "final", version: 7 })).toBe("/courses/c/final?v=7")
    expect(unitHref("c", { kind: "page", key: "p", au: 0 }, true, 7)).toBe("/courses/c/p?mode=Review&v=7")
    expect(unitHref("c", { kind: "publisher", au: 1, key: "https://x/au/1" }, true, 7)).toBe("/courses/c?v=7&unit=https%3A%2F%2Fx%2Fau%2F1#au-1-review")
  })
})

describe("outlineUnits and segments", () => {
  const u = (kind: string, key: string, au?: number, block?: string, blockId?: string) => ({ kind, key, title: key, au, block, blockId })
  it("keeps what launches, in order, grouped by consecutive blocks by their IDs", () => {
    const us = [u("publisher", "a", 0, "Intro", "b1"), u("publisher", "b", 1, "Intro / Deeper", "b1 b2"), u("publisher", "c", 2, "Intro", "b3"), u("range", "flag")]
    expect(outlineUnits([u("page", "read"), ...us]).map((x) => x.key)).toEqual(["a", "b", "c", "flag"])
    expect(segments(us).map((g) => ("units" in g ? [g.block, g.units.map((x) => x.key)] : ["page"]))).toEqual([["Intro", ["a"]], ["Intro / Deeper", ["b"]], ["Intro", ["c"]], ["", ["flag"]]])
  })
  it("keeps a page to read where it was written", () => {
    const us = [u("range", "one"), u("page", "read"), u("quiz", "q", 1), u("range", "two")]
    expect(segments(us).map((g) => ("page" in g ? `page ${g.page.key}` : g.units.map((x) => x.key).join(",")))).toEqual(["one", "page read", "q,two"])
  })
})

describe("requirements", () => {
  const u = (kind: string, title: string, moveOn?: string, counted = true, au?: number) => ({ kind, title, moveOn, au, satisfied: counted ? false : undefined })
  it("says what each counted unit takes, from its rule", () => {
    expect(requirements([u("range", "First"), u("page", "Read", "NotApplicable", false), u("quiz", "Quiz", "Passed", true, 2), u("range", "Second")], "ctf"))
      .toBe("To pass this CTF, pass First, Quiz and Second.")
    expect(requirements([u("knowledge_check", "Practice", "Completed", true, 0), u("quiz", "Quiz", "Passed", true, 1)], "course"))
      .toBe("To pass this Course: complete Practice and pass Quiz.")
    expect(requirements([u("publisher", "Wrap", "NotApplicable", false, 0)], "exam")).toBe("")
    expect(listOf(["a"])).toBe("a")
  })
})

describe("practiceLine", () => {
  it("says only the Range Units count in an Exam whose counted units are all Range Units", () => {
    const us = [unit({ key: "lab", satisfied: false }), unit({ kind: "quiz", key: "intro", au: 0 })]
    expect(practiceLine("exam", us)).toBe("It counts toward nothing in this Exam: only its Range Unit counts.")
    expect(practiceLine("ctf", [...us, unit({ key: "two", satisfied: true })])).toBe("It counts toward nothing in this CTF: only its Range Units count.")
  })
  it("says only that it counts for nothing when activities count too", () => {
    const us = [unit({ kind: "quiz", key: "final", au: 1, satisfied: false }), unit({ kind: "knowledge_check", key: "kc", au: 0 })]
    expect(practiceLine("course", us)).toBe("It counts toward nothing in this Course.")
  })
})

describe("topRank", () => {
  it("is the hardest, which stands for several", () => {
    expect(topRank(["D", undefined, "S+", "S", "E"])).toBe("S+")
    expect(topRank([undefined, ""])).toBe("")
  })
})
