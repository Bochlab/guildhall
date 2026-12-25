import { describe, expect, it } from "vitest"
import { anyOf, nextOf, unitsOf } from "./next"

describe("nextOf", () => {
  type D = Parameters<typeof nextOf>[0]
  const sam = "sam@example.com", kim = "kim@example.com"
  const release = (x: object) => ({ kind: "course", state: "testing", revision: 2, code: [], codeBy: "", tests: [], untested: "", whyNot: "", approvers: [], submittedBy: sam, ...x }) as unknown as D["releases"][0]
  const next = (x: Partial<D>, project: object = {}, dirty = false, isAdmin = true) => {
    const { step, unit, who } = nextOf({ releases: [], problems: [], testUnits: 1, secondPerson: false, approvers: [sam], project: { state: "", revision: 2, releaseRevision: 0, ...project } as D["project"], ...x }, { email: sam, isAdmin }, dirty)
    return [step, ...(unit ? [unit] : []), ...who].join(" ")
  }
  const missing = "These Range Units have no passed test run: web"

  it("leads someone who works alone from the draft to published", () => {
    expect(next({}, {}, true)).toBe("save")
    expect(next({ problems: [{}] as D["problems"] })).toBe("fix")
    expect(next({})).toBe("test")
    expect(next({ testUnits: 0 })).toBe("publish")
    expect(next({ releases: [release({ untested: missing })] })).toBe("test web")
    const run = (x: object) => release({ untested: missing, tests: [{ unit: "web", mine: true, ...x }] })
    expect(next({ releases: [run({ state: "launching" })] })).toBe("running web")
    expect(next({ releases: [run({ state: "solve" })] })).toBe("solve web")
    expect(next({ releases: [run({ state: "solve", mine: false })] })).toBe("running web")
    expect(next({ releases: [run({ state: "failed" })] })).toBe("test web")
    expect(next({ releases: [release({ tests: [{ unit: "web", state: "passed", counts: true }] })] })).toBe("publish")
    expect(next({ releases: [release({ state: "approved" })] })).toBe("approved")
    expect(next({}, { state: "published", releaseRevision: 2 })).toBe("done")
    expect(next({}, { state: "published", releaseRevision: 1 })).toBe("test")
  })
  it("tests a Range design as one", () => {
    expect(next({ releases: [release({ kind: "design" })] })).toBe("test")
    expect(next({ releases: [release({ kind: "design", tests: [{ unit: "", state: "passed", counts: true }] })] })).toBe("publish")
  })
  it("goes on with the newest revision, whatever became of an older release", () => {
    expect(next({ releases: [release({ revision: 1, tests: [{ unit: "web", state: "passed", counts: true }] })] })).toBe("test")
  })
  it("names who approves for a team, and says when nobody can", () => {
    const team = { secondPerson: true, approvers: [kim], testUnits: 0 }
    expect(next(team)).toBe("send " + kim)
    expect(next({ ...team, approvers: [] })).toBe("nobody")
    expect(next({ ...team, approvers: [sam] })).toBe("publish") // ready-made content, by an Admin
    expect(next({ ...team, approvers: [sam] }, {}, false, false)).toBe("nobody") // who works as an Author switches back
    expect(next({ ...team, approvers: [sam, kim] }, {}, false, false)).toBe("send " + kim)
    expect(next({ ...team, releases: [release({ state: "review", whyNot: "you made it", approvers: [kim] })] })).toBe("others " + kim)
    expect(next({ ...team, releases: [release({ state: "review", whyNot: "you made it" })] })).toBe("nobody")
    expect(next({ ...team, releases: [release({ state: "review", submittedBy: kim })] })).toBe("approve")
  })
  it("lets who made a release send it, so that the other one can approve it", () => {
    const team = { secondPerson: true, approvers: [kim], testUnits: 0 }
    expect(next({ ...team, releases: [release({ submittedBy: kim, approvers: [sam] })] })).toBe("theirs " + kim)
    expect(next({ ...team, releases: [release({ submittedBy: kim, whyNot: "you helped", approvers: [] })] })).toBe("nobody")
  })
  it("names nobody to themselves: an Admin who works as an Author switches", () => {
    expect(next({ releases: [release({ state: "review", whyNot: "an Admin approves it", approvers: [sam] })] })).toBe("others")
    expect(next({ releases: [release({ kind: "design", code: ["role x"], whyNot: "an Admin approves it", approvers: [sam, kim] })] })).toBe("code " + kim)
  })
  it("leaves code for the Ludus host to an Admin", () => {
    const code = { kind: "design", code: ["role x"] }
    expect(next({ releases: [release({ ...code, whyNot: "an Admin approves it", approvers: [kim] })] })).toBe("code " + kim)
    expect(next({ releases: [release(code)] })).toBe("test") // asks in the same window
    const passed = { tests: [{ unit: "", state: "passed", counts: true }], codeBy: kim }
    expect(next({ releases: [release({ ...code, ...passed, whyNot: "an Admin approves it", approvers: [kim] })] })).toBe("send " + kim)
    expect(next({ releases: [release({ ...code, submittedBy: kim })] })).toBe("let")
  })
})

describe("anyOf", () => {
  it("names people, a few of them", () => {
    expect(anyOf(["kim@example.com"])).toBe("kim")
    expect(anyOf(["kim@example.com", "lee@example.com"])).toBe("kim or lee")
    expect(anyOf(["a@x", "b@x", "c@x", "d@x", "e@x"])).toBe("a, b or 3 more")
  })
})

describe("unitsOf", () => {
  it("lists the Range Units with a test run and those still without a passed one, once each", () => {
    const tests = [{ unit: "web" }, { unit: "ad" }] as Parameters<typeof unitsOf>[0]["tests"]
    expect(unitsOf({ tests, untested: "These Range Units have no passed test run: dns, web" })).toEqual(["ad", "dns", "web"])
    expect(unitsOf({ tests: [], untested: "" })).toEqual([])
  })
})
