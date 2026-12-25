import { describe, expect, it } from "vitest"
import { fileOf, reviewOrder, statesOf, textOf, withEndings } from "./forge"

const bytes = (b64: string) => Uint8Array.from(atob(b64), (c) => c.charCodeAt(0)).buffer

describe("statesOf", () => {
  const at = (x: Partial<Parameters<typeof statesOf>[0]>) => statesOf({ state: "", revision: 2, releaseRevision: 2, live: 0, testing: false, ...x })
  it("gives one state to what is not published", () => {
    expect(at({})).toEqual(["draft"])
    expect(at({ state: "testing" })).toEqual(["draft"]) // made and not being tested: for the person still a draft
    expect(at({ state: "testing", testing: true })).toEqual(["testing"])
    expect(at({ state: "review" })).toEqual(["review"])
    expect(at({ state: "approved" })).toEqual(["approved"])
    expect(at({ state: "returned" })).toEqual(["draft"])
    expect(at({ state: "retired" })).toEqual(["retired"])
  })
  it("says of what is published also what is newer", () => {
    expect(at({ state: "published", live: 1 })).toEqual(["published"])
    expect(at({ state: "published", live: 1, revision: 3 })).toEqual(["published", "changes"])
    expect(at({ state: "review", live: 1 })).toEqual(["published", "review"])
    expect(at({ state: "returned", live: 1 })).toEqual(["published", "changes"])
  })
})

describe("reviewOrder", () => {
  const paths = (kind: string, ...p: string[]) => reviewOrder(kind, p.map((path) => ({ path }))).map((c) => c.path)
  it("puts a Range design's code for the Ludus host first", () => {
    expect(paths("design", "blueprints/ad/blueprint.yml", "templates/kali/kali.pkr.hcl", "ansible/roles/web/tasks/main.yml", "ansible/requirements.yml"))
      .toEqual(["ansible/requirements.yml", "ansible/roles/web/tasks/main.yml", "templates/kali/kali.pkr.hcl", "blueprints/ad/blueprint.yml"])
  })
  it("knows no such code in a Course", () => {
    expect(paths("course", "courses/x/templates/a.md", "courses/x/a.md")).toEqual(["courses/x/a.md", "courses/x/templates/a.md"])
  })
})

describe("a file saved from the page", () => {
  it("keeps its characters, byte order mark and line ends", () => {
    expect(textOf(bytes(fileOf("caf\u00e9\n")))).toBe("caf\u00e9\n")
    expect(textOf(bytes(fileOf(withEndings("\ufeffa\nb\n", "\ufeffa\r\n"))))).toBe("\ufeffa\r\nb\r\n")
  })
  it("keeps mixed line endings across edits, inserted lines and removals", () => {
    const was = "a: 1\r\nb: 2\nc: 3\r\nd: 4"
    expect(withEndings("a: 3\nb: 2\nc: 3\nd: 4", was)).toBe("a: 3\r\nb: 2\nc: 3\r\nd: 4")
    const extra = withEndings("a: 1\nb: 2\n# note\nc: 3\nd: 4", was)
    expect(extra).toBe("a: 1\r\nb: 2\n# note\nc: 3\r\nd: 4")
    expect(withEndings("a: 1\nb: 2\nc: 3\nd: 4", extra)).toBe(was)
    expect(withEndings("b: 2\nc: 3\nd: 4", was)).toBe("b: 2\nc: 3\r\nd: 4")
    expect(withEndings("a: 1\nb: 2\nc: 3\nd: 4\n", was)).toBe(was + "\r\n")
  })
  it("gives a line that moves its own line end again", () => {
    const was = "a: 1\r\nb: 2\nc: 3\r\n\n"
    // A line removed at the top and another added at the end: as many lines as before, none of them in its old place.
    expect(withEndings("b: 2\nc: 3\n\nz: 9\n", was)).toBe("b: 2\nc: 3\r\n\nz: 9\n")
    expect(withEndings("b: 2\na: 1\nc: 3\n\n", was)).toBe("b: 2\na: 1\r\nc: 3\r\n\n")
  })
  it("is not text with a zero byte or broken UTF-8", () => {
    expect(textOf(new Uint8Array([97, 0]).buffer)).toBeUndefined()
    expect(textOf(new Uint8Array([0xff, 0xfe]).buffer)).toBeUndefined()
  })
})
