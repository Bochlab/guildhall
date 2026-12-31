import { expect, test } from "vitest"
import { inLines, languageOf } from "./language"

test("each line of a text keeps the colors it has in the whole of it", () => {
  const got = inLines('a: "one\n  two"\n\nb', [{ from: 5, to: 7, class: "in" }, { from: 0, to: 2, class: "key" }, { from: 3, to: 14, class: "text" }])
  expect(got).toEqual([
    [{ text: "a:", class: "key" }, { text: " ", class: "" }, { text: '"o', class: "text" }, { text: "ne", class: "in" }],
    [{ text: '  two"', class: "text" }], [], [{ text: "b", class: "" }],
  ])
})

test("a file's name says its language, and one nobody knows says none", () => {
  expect(["tasks/main.yml", "a/start.md", "constructor", "notes.txt"].map(languageOf)).toEqual(["yaml", "markdown", "", ""])
})
