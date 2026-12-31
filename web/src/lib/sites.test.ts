import { describe, expect, it } from "vitest"
import { siteOf, within } from "./sites"

describe("siteOf", () => {
  it("names the site of an address, and Learn for every other", () => {
    expect(["/arena/first-flag", "/teach", "/teach/classes/3", "/org/roles/3", "/forge/preview/x", "/admin/ludus"].map(siteOf)).toEqual(["arena", "teach", "teach", "org", "forge", "admin"])
    expect(["/", "/courses/arena", "/teaching", "/organizations", "/administration", "/ranges"].map(siteOf)).toEqual(["learn", "learn", "learn", "learn", "learn", "learn"])
  })
})

describe("within", () => {
  it("counts the pages below an address, not its namesakes", () => {
    expect(within("/admin/ludus", "/admin/ludus/content")).toBe(true)
    expect(within("/admin/ludus", "/admin/ludus2")).toBe(false)
    expect(within("/", "/courses")).toBe(true)
  })
})
