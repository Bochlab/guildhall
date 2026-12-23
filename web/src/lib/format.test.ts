import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { day, days, inDays, isoDay, local, minute, waited, windowText } from "./format"

beforeEach(() => { vi.useFakeTimers({ now: new Date(2026, 11, 22, 12) }) })
afterEach(() => { vi.useRealTimers() })

describe("local", () => {
  it("shows the server's instants as every page does", () => {
    const at = "2026-12-22T03:04:05Z"
    expect(local(`up at ${at}, then down at ${at}.`)).toBe(`up at ${minute(at)}, then down at ${minute(at)}.`)
    expect(local("up")).toBe("up")
  })
})

describe("inDays", () => {
  it("says a day as people do", () => {
    expect(["2026-11-23", "2026-11-24", "2026-11-25", "2026-11-26", "2026-11-30"].map((d) => inDays(d, "2026-11-25")))
      .toEqual(["2 days ago", "yesterday", "today", "tomorrow", "in 5 days"])
  })
})

describe("waited", () => {
  it("says a wait as people say it", () => {
    expect(waited(0)).toBe("0 s")
    expect(waited(59)).toBe("59 s")
    expect(waited(60)).toBe("about 1 min")
    expect(waited(25 * 60 + 20)).toBe("about 25 min")
    expect(waited(24 * 3600)).toBe("24 h")
    expect(waited(3 * 3600 + 10 * 60 + 5)).toBe("3 h 10 min")
  })
})

describe("windowText", () => {
  it("says one day once, and counts more", () => {
    const today = isoDay(new Date())
    expect(windowText({ opensOn: today, closesOn: today, dueOn: "" })).toBe("Today only")
    expect(windowText({ opensOn: "2020-12-11", closesOn: "2020-12-11", dueOn: "" })).toBe("11 Dec 2020 only")
    expect(windowText({ opensOn: "2026-12-11", closesOn: "2026-12-13", dueOn: "2026-12-12" })).toBe("11 Dec to 13 Dec (3 days), due 12 Dec")
  })
  it("gives an open-ended window", () => {
    expect(windowText({ opensOn: "2026-12-11", closesOn: "", dueOn: "" })).toBe("from 11 Dec")
    expect(windowText({ opensOn: "", closesOn: "", dueOn: "" })).toBe("")
  })
})

describe("days", () => {
  it("writes one day once", () => {
    expect(days({ opensOn: "2026-12-11", closesOn: "2026-12-11" })).toBe("11 Dec")
    expect(days({ opensOn: "2026-12-11", closesOn: "2026-12-12" })).toBe("11 Dec to 12 Dec")
  })
})

describe("day", () => {
  it("is a timestamp's local day, the same for every view, never the UTC date of its text", () => {
    // Late evening in the browser's zone: the local day, whatever the UTC date is.
    const late = new Date(2026, 11, 18, 23, 30)
    expect([isoDay(late.toISOString()), day(late.toISOString())]).toEqual(["2026-12-18", "18 Dec"])
    expect([isoDay(new Date(2026, 0, 2, 0, 5)), day(new Date(2026, 0, 2, 0, 5))]).toEqual(["2026-01-02", "2 Jan"])
    expect(minute(late.toISOString())).toBe("18 Dec 23:30")
  })
  it("names the year when it is another one, and a window's own day is that day in every zone", () => {
    expect(["2026-12-01", "2027-01-03", "2025-12-31"].map(day)).toEqual(["1 Dec", "3 Jan 2027", "31 Dec 2025"])
  })
})
