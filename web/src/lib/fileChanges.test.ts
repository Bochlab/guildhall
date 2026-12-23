import { expect, it } from "vitest"
import type { ContentFile } from "@/api/types"
import { fileChanges } from "./fileChanges"

const f = (path: string, text: string, digest = text, binary = false): ContentFile => ({ path, text, digest, binary, size: text.length })

it("lists added, removed, and changed files, and skips unchanged ones", () => {
  const got = fileChanges(
    [f("a.md", "x\n"), f("b.md", "one\n"), f("old.md", "gone\n"), f("logo.png", "", "d1", true)],
    [f("a.md", "x\n"), f("b.md", "two\n"), f("new.md", "hi\n"), f("logo.png", "", "d2", true)])
  expect(got.map((c) => [c.path, c.before?.text, c.after?.text])).toEqual([
    ["b.md", "one\n", "two\n"], ["logo.png", "", ""], ["new.md", undefined, "hi\n"], ["old.md", "gone\n", undefined]])
  expect(got[1].after?.hidden).toBe("not text")
})
