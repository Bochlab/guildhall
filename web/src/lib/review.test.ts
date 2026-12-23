import { describe, expect, it } from "vitest"
import type { CoursePackage } from "@/api/types"
import { auRule, ruleText, ruleWords } from "./review"

const pkg = (manifest: unknown): CoursePackage =>
  ({ courseId: 1, source: "folder", buildRevision: "r", fingerprint: "f", zipSha256: "z", zipSize: 1, outline: [], exports: false, manifest })

describe("ruleText", () => {
  // A generated CTF: its quiz was written CompletedAndPassed, and the package makes it NotApplicable beside a Range.
  const ctf = pkg({ aus: [{ key: "quiz", move_on: "CompletedAndPassed", effective_move_on: "NotApplicable" }, { key: "flag", move_on: "Passed", effective_move_on: "Passed" }] })
  it("leads with the effective rule, then the written one, where they differ", () => {
    expect(ruleText(ctf, "quiz", "CompletedAndPassed")).toBe("counts as nothing to do in this Course (NotApplicable); written done once completed and passed (CompletedAndPassed)")
  })
  it("shows the written rule alone where it is the effective one", () => {
    expect(ruleText(ctf, "flag", "Passed")).toBe("done once passed")
    expect(ruleText(undefined, "flag", "Passed")).toBe("done once passed")
  })
})

describe("ruleWords", () => {
  it("says a mastery score as the same percentage a pass mark uses", () => {
    expect(ruleWords("Passed", 0.8)).toBe("done once passed at 80%")
    expect(ruleWords("CompletedAndPassed", 0.675)).toBe("done once completed and passed at 67.5%")
    expect(ruleWords("CompletedAndPassed", 0.68)).toBe("done once completed and passed at 68%")
  })
  it("says a rule with no score to reach in words alone", () => {
    expect(ruleWords("Completed", 0.8)).toBe("done once completed")
    expect(ruleWords("NotApplicable")).toBe("nothing to do")
  })
})

describe("auRule", () => {
  it("leads with what counts, and keeps the publisher's Passed at 80% on an assessed import", () => {
    expect(auRule({ moveOn: "Passed", effectiveMoveOn: "NotApplicable", masteryScore: 0.8 })).toEqual({
      words: "nothing to do in this Course; written done once passed at 80%", mono: "NotApplicable, written Passed, mastery 0.8" })
  })
  it("reads one rule once where it is the effective one", () => {
    expect(auRule({ moveOn: "Passed", effectiveMoveOn: "Passed", masteryScore: 0.675 })).toEqual({ words: "done once passed at 67.5%", mono: "Passed, mastery 0.675" })
    expect(auRule({ moveOn: "Completed", effectiveMoveOn: "Completed" })).toEqual({ words: "done once completed", mono: "Completed" })
  })
})
