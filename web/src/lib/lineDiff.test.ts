import { expect, test } from "vitest"
import { lineDiff, withContext } from "./lineDiff"

test("marks removed and added lines and keeps the rest", () => {
  expect(lineDiff("a\nb\nc\n", "a\nB\nc\nd\n")).toEqual([
    { op: " ", text: "a" },
    { op: "-", text: "b" },
    { op: "+", text: "B" },
    { op: " ", text: "c" },
    { op: "+", text: "d" },
  ])
})

test("an unchanged text has no changes", () => {
  expect(lineDiff("x\ny", "x\ny").every((l) => l.op === " ")).toBe(true)
})

test("withContext keeps n unchanged lines around each change and folds the rest", () => {
  const before = ["a", "b", "c", "d", "e", "f", "g", "h"].join("\n")
  const after = ["a", "b", "c", "d", "e", "f", "G", "h"].join("\n")
  expect(withContext(lineDiff(before, after), 2)).toEqual([
    { op: "@", text: "4 unchanged lines" },
    { op: " ", text: "e" }, { op: " ", text: "f" },
    { op: "-", text: "g" }, { op: "+", text: "G" },
    { op: " ", text: "h" },
  ])
})

test("two very long texts still diff, whole, between their first and last change", () => {
  const lines = (p: string) => Array.from({ length: 3000 }, (_, i) => p + i).join("\n")
  const got = lineDiff(`top\n${lines("a")}\nend`, `top\n${lines("b")}\nend`)
  expect(got).toHaveLength(6002)
  expect([got[0], got[1], got[3001], got[6001]]).toEqual([{ op: " ", text: "top" }, { op: "-", text: "a0" }, { op: "+", text: "b0" }, { op: " ", text: "end" }])
})
