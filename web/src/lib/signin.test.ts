import { describe, expect, it } from "vitest"
import { loginPath, returnTo } from "./signin"

describe("returnTo", () => {
  it("keeps a page of this site with its query and hash", () => {
    expect(returnTo("/courses/basics/final?v=7")).toBe("/courses/basics/final?v=7")
    expect(returnTo("/courses/geo#au-1")).toBe("/courses/geo#au-1")
  })
  it("refuses another origin, a scheme and nothing at all", () => {
    for (const bad of ["//evil.example/x", "/\\evil.example", "https://evil.example/", "javascript:alert(1)", "courses/x", "/\t/evil.example", "/\n/evil.example", "", null, undefined]) {
      expect(returnTo(bad)).toBeUndefined()
    }
  })
  it("does not come back to the login or setup page, or Home", () => {
    for (const plain of ["/", "/login", "/login?next=%2Fcourses", "/?x=1", "/#x", "/setup"]) expect(returnTo(plain)).toBeUndefined()
    expect(returnTo("/teach")).toBe("/teach")
  })
})

describe("loginPath", () => {
  it("names the page to come back to", () => {
    expect(loginPath("/courses/basics/final?v=7")).toBe("/login?next=%2Fcourses%2Fbasics%2Ffinal%3Fv%3D7")
    expect(new URLSearchParams(loginPath("/a?b=1#c").split("?")[1]).get("next")).toBe("/a?b=1#c")
  })
  it("is the plain login page when there is nothing to come back to", () => {
    expect(loginPath("/")).toBe("/login")
    expect(loginPath("/login")).toBe("/login")
  })
})
