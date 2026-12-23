import { describe, expect, it } from "vitest"
import { draftKey, dropDraft, keepDraft, readDraft, sameAnswers } from "./draft"

/** A session storage of its own for each test. */
function store() {
  const m = new Map<string, string>()
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k), m }
}

describe("quiz drafts", () => {
  const key = draftKey("alex@example.com", "basics", 7, 2)
  it("are one person's, of one activity in one version", () => {
    expect(key).toBe("guildhall-draft:alex@example.com:basics:7:2")
    expect(draftKey("sam@example.com", "basics", 7, 2)).not.toBe(key)
  })
  it("compare answers by choice, whatever the key order", () => {
    expect(sameAnswers({ a: "1", b: "2" }, { b: "2", a: "1" })).toBe(true)
    expect(sameAnswers({ a: "1" }, { a: "1", b: "2" })).toBe(false)
  })
  it("bring back unsaved answers over the saved copy they were picked from", () => {
    const s = store()
    keepDraft(key, { a: "1" }, { a: "1", b: "3" }, s)
    expect(readDraft(key, { a: "1" }, s)).toEqual({ a: "1", b: "3" })
  })
  it("never replace newer work: a draft over another saved copy goes", () => {
    const s = store()
    keepDraft(key, { a: "1" }, { a: "2" }, s)
    expect(readDraft(key, { a: "4" }, s)).toBeUndefined()
    expect(s.m.has(key)).toBe(false)
  })
  it("go once they are what is saved, or are dropped on purpose", () => {
    const s = store()
    keepDraft(key, { a: "1" }, { a: "2" }, s)
    keepDraft(key, { a: "2" }, { a: "2" }, s)
    expect(s.m.has(key)).toBe(false)
    keepDraft(key, { a: "1" }, { a: "2" }, s)
    dropDraft(key, s)
    expect(readDraft(key, { a: "1" }, s)).toBeUndefined()
  })
  it("read nothing from an unreadable draft", () => {
    const s = store()
    s.setItem(key, "{not json")
    expect(readDraft(key, {}, s)).toBeUndefined()
  })
})
