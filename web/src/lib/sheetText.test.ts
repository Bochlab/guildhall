import { expect, test } from "vitest"
import { sheetText } from "./sheetText"

test("a sheet as text can be pasted from: commands as typed, tables in columns, and no marks around words", () => {
  const page = [
    "## Files", "", "| To do this | Type |", "| --- | --- |", "| Count *lines* | `grep WORD FILE \\| wc -l` |", "| List | `ls -la` |", "",
    "Mind the `space`.", "", "> [!WARNING]", "> It is **gone** then.", "", "```console", "$ cat a \\", "    b", "```", "", "1. One", "2. Two", "", "- [x] Done", "- Not `yet`",
  ].join("\n")
  expect(sheetText("Linux on one page", "Linux basics, version 1", page)).toBe([
    "# Linux on one page", "Linux basics, version 1", "",
    "## Files", "",
    "To do this   Type", "-----------  ----------------------", "Count lines  grep WORD FILE | wc -l", "List         ls -la", "",
    "Mind the space.", "", "Warning: It is gone then.", "", "$ cat a \\", "    b", "", "1. One", "2. Two", "", "[x] Done", "- Not yet", "",
  ].join("\n"))
})
