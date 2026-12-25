import { describe, expect, it } from "vitest"
import { retainedText } from "./retained"

const none = { held: [] as string[], attempts: 0, examRecords: 0, reviews: 0, registrations: 0, launches: 0, deliveries: 0, actor: false, retained: false, revisions: 0, releases: 0, assignments: 0, signOffs: 0, eraseWaits: "" }

describe("retainedText", () => {
  it("names each kind of record a person has, singular or plural, and how to offboard them", () => {
    const t = retainedText({ ...none, attempts: 2, examRecords: 1, launches: 3, retained: true })
    expect(t).toContain("(2 Attempts, 1 signed Exam result, 3 Course launches)")
    expect(t).toContain("Disable them to offboard")
  })
  it("names history the counts do not cover, such as a sitting ended before any launch", () => {
    const t = retainedText({ ...none, held: ["exam_takes", "course_launches"], retained: true })
    expect(t).toContain("(Exam sittings, Course launches)")
    expect(retainedText({ ...none, held: ["campaign_receipts"], retained: true })).toContain("(Campaign completion receipts)")
  })
  it("names the statements when only statements keep them", () => {
    expect(retainedText({ ...none, actor: true, retained: true })).toContain("(Course statements)")
  })
  it("tells someone already disabled that nothing more is needed, not to disable them", () => {
    const t = retainedText({ ...none, attempts: 1, retained: true }, true)
    expect(t).toContain("already disabled")
    expect(t).not.toContain("Disable them")
  })
})
