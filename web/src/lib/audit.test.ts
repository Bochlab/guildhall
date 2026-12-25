import { describe, expect, it } from "vitest"
import go from "../../../internal/server/audit.go?raw"
import { doneTo, GROUPS, whatHappened } from "./audit"

describe("the audit in words", () => {
  it("says what an action did", () => {
    expect(whatHappened({ action: "person.delete_ludus_user" })).toBe("Person: delete Ludus user")
    expect(whatHappened({ action: "login.oidc_refused" })).toBe("Sign-in: single sign-on refused")
    expect(whatHappened({ action: "logout" })).toBe("Sign-out")
    expect(whatHappened({ action: "new.thing" })).toBe("new: thing")
  })
  it("says what it was done to", () => {
    expect(doneTo("person:sam@example.com")).toBe("person sam@example.com")
    expect(doneTo("route:POST /api/people/{id}")).toBe("route POST /api/people/{id}")
    expect(doneTo("settings")).toBe("")
  })
  it("has a filter for every action the server keeps", () => {
    const kept = [...go.slice(go.indexOf("var allowlist"), go.indexOf("var reasons")).matchAll(/"([a-z]+)(?:\.[a-z_]+)?":\s*\{/g)].map((m) => m[1])
    expect(kept.length).toBeGreaterThan(60)
    expect([...new Set(kept)].filter((g) => !GROUPS.some(([p]) => p === g))).toEqual([])
  })
})
