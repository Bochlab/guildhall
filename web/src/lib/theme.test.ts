import { describe, expect, it } from "vitest"
import type { Blueprint, Usage } from "@/api/types"
import { launchBlock, launchWait, shortHost, themeOf, themeOfQualification } from "./theme"

const bp = (tags: string[], templates: string[] = [], ramGB = 8) =>
  ({ tags, ramGB, vms: templates.map((template) => ({ template })) }) as unknown as Blueprint

describe("themeOf", () => {
  it("picks Active Directory over the Kali and Windows tags beside it", () => {
    expect(themeOf(bp(["windows", "active-directory", "kali"]))).toMatchObject({ banner: "/art/banner-domain.png", label: "Active Directory" })
  })
  it("picks Kali for a Linux desktop with Kali", () => {
    expect(themeOf(bp(["linux", "desktop", "kali"]))).toMatchObject({ banner: "/art/banner-kali.png", label: "Kali" })
  })
  it("reads tags without regard to case", () => {
    expect(themeOf(bp(["Web"])).label).toBe("Web")
  })
  it("falls back on the templates when no tag matches", () => {
    expect(themeOf(bp(["lab"], ["debian-12-x64-server-template", "win2022-server-x64-template"])).label).toBe("Windows")
  })
  it("is generic when nothing matches", () => {
    expect(themeOf(bp([], ["debian-12-x64-server-template"]))).toMatchObject({ banner: "/art/banner-generic.png", label: "Range" })
  })
})

describe("shortHost", () => {
  it("drops the Ludus range_id prefix", () => {
    expect(shortHost("{{ range_id }}-DC01-2022")).toBe("DC01-2022")
  })
  it("leaves other names alone", () => {
    expect(shortHost("kali")).toBe("kali")
  })
})

const usage = (u: Partial<Usage>): Usage => ({ ramUsedGB: 0, serverBudgetGB: 64, rangesUsed: 0, rangeLimit: 2, rangeExtension: true, rangeLifetimeHours: 0, outsideTracked: false, ...u })

describe("launchWait", () => {
  it("says a launch waits when the server has no room now", () => {
    expect(launchWait(bp([], [], 26), usage({ ramUsedGB: 50 }))).toBe("The server is full: this needs 26 GB and 14 GB is free, so it waits in the Launch Queue and starts by itself.")
  })
  it("says nothing when it fits, or while the budget is off", () => {
    expect(launchWait(bp([], [], 26), usage({ ramUsedGB: 30 }))).toBe("")
    expect(launchWait(bp([], [], 26), usage({ serverBudgetGB: 0, ramUsedGB: 500 }))).toBe("")
  })
})

describe("launchBlock", () => {
  it("allows a launch with a free slot and room", () => {
    expect(launchBlock(bp([], [], 26), usage({ ramUsedGB: 30 }))).toBe("")
  })
  it("refuses when every slot is used", () => {
    expect(launchBlock(bp([]), usage({ rangesUsed: 2 }))).toBe("No free slot: destroy one of your Ranges first.")
  })
  it("lets a launch wait in the Launch Queue when the server has no room now", () => {
    expect(launchBlock(bp([], [], 26), usage({ ramUsedGB: 50 }))).toBe("")
  })
  it("refuses a launch bigger than the whole Server Budget", () => {
    expect(launchBlock(bp([], [], 26), usage({ serverBudgetGB: 20 }))).toBe("This needs 26 GB, more than the whole Server Budget of 20 GB, so it could never start.")
  })
  it("has no RAM or slot limit while those limits are off", () => {
    expect(launchBlock(bp([], [], 26), usage({ serverBudgetGB: 0, rangeLimit: 0, rangesUsed: 5, ramUsedGB: 500 }))).toBe("")
  })
  it("knows nothing while usage is loading", () => {
    expect(launchBlock(bp([]), undefined)).toBe("")
  })
})

describe("themeOfQualification", () => {
  const art = (name: string, category = "", kind = "role") => themeOfQualification({ name, category, kind }).banner
  it("goes by the name before the category", () => {
    expect(art("Host Analyst", "Red Team")).toBe("/art/banner-host.png")
    expect(art("Reporter", "Red Team")).toBe("/art/banner-red.png")
  })
  it("has a picture for what it does not know", () => {
    expect([art("Clerk"), art("Safety Officer", "", "certification")]).toEqual(["/art/banner-role.png", "/art/banner-certified.png"])
  })
  it("shows a certification as one, whatever job it stands beside", () => {
    expect(art("Team Lead", "Red Team", "certification")).toBe("/art/banner-lead.png")
  })
  it("does not see red in a word such as shared", () => {
    expect(art("Shared Services Clerk")).toBe("/art/banner-role.png")
  })
})
