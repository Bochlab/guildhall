import { expect, test } from "vitest"
import { whereNow } from "./comments"

test("a comment stays on its line, follows it, and says when it is gone", () => {
  expect(whereNow("a\nb\nc\n", 2, "b")).toBe(2)
  expect(whereNow("new\nnew\na\nb\r\nc\n", 2, "b")).toBe(4)
  expect(whereNow("b\nx\nx\nx\nb", 4, "b")).toBe(5) // the nearest one
  expect(whereNow("a\nB\nc\n", 2, "b")).toBe(0)
  expect(whereNow("b", 9, "b")).toBe(1) // the file got shorter
  expect(whereNow("a\n\nc", 2, "")).toBe(2)
  expect(whereNow("a\nx\nc\n\n", 2, "")).toBe(0)
  const long = "é".repeat(250) // 500 bytes, as the server cut it
  expect(whereNow("a\n" + long + " and more", 1, long)).toBe(2)
})
