import { expect, test } from "vitest"
import type { MyAssignment } from "@/api/types"
import { assignmentDates, calendarAgenda, monthDays, shiftMonth } from "./home"

const assignment = (changes: Partial<MyAssignment> = {}): MyAssignment => ({
  id: 1, kind: "course", slug: "practice", title: "Practice", style: "course", units: [],
  opensOn: "2026-12-31", dueOn: "2027-01-04", closesOn: "2027-01-04", open: false,
  createdBy: "", unitsPassed: 0, unitsTotal: 0, pastDue: false, ...changes,
})

test("the calendar lays out Monday first and navigates across leap months and years", () => {
  expect(shiftMonth("2026-12", 1)).toBe("2027-01")
  expect(shiftMonth("2027-01", -1)).toBe("2026-12")
  expect(monthDays("2028-02")).toEqual([null, ...Array.from({ length: 29 }, (_, i) => `2028-02-${String(i + 1).padStart(2, "0")}`), null, null, null, null, null])
  expect(monthDays("2026-02")).not.toContain("2026-02-29")
})

test("the calendar carries all dated milestones and groups the same Course's grants by day", () => {
  const dates = assignmentDates([
    [assignment(), assignment({ id: 2, dueOn: "2027-01-05" })],
    [assignment({ id: 3, kind: "campaign", opensOn: "", dueOn: "", closesOn: "" })],
    [assignment({ id: 4, kind: "campaign", opensOn: "", dueOn: "2027-01-04", closesOn: "" })],
  ])
  expect(dates.map(({ day, assignment, kinds }) => [day, assignment.id, kinds])).toEqual([
    ["2026-12-31", 1, ["opens"]],
    ["2027-01-04", 1, ["due", "closes"]],
    ["2027-01-04", 4, ["due"]],
    ["2027-01-05", 1, ["due"]],
  ])
})

test("upcoming dates start today, while browsing a month or choosing a date can show past milestones", () => {
  const dates = assignmentDates([
    [assignment()],
    [assignment({ id: 2, slug: "finished", opensOn: "", dueOn: "2027-01-01", closesOn: "", status: "passed" })],
    [assignment({ id: 3, slug: "exam", opensOn: "", dueOn: "2027-01-01", closesOn: "", examState: "review" })],
  ])
  const today = "2027-01-04"
  expect(calendarAgenda(dates, today, "2027-01").map(({ day }) => day)).toEqual(["2027-01-04"])
  expect(calendarAgenda(dates, today, "2026-12").map(({ day }) => day)).toEqual(["2026-12-31"])
  expect(calendarAgenda(dates, today, "2027-01", "2027-01-01").map(({ assignment }) => assignment.id)).toEqual([2, 3])
  expect(calendarAgenda([], today, "2027-01")).toEqual([])
})
