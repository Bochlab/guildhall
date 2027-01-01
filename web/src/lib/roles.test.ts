import { describe, expect, it } from "vitest"
import { inBrief } from "./roles"

describe("a line item in one line", () => {
  it("leaves the Markdown out and the words in", () => {
    expect(inBrief("List the **running processes** of `srv-1`, and *name* three.\n\n- one")).toBe("List the running processes of srv-1, and name three.")
    expect(inBrief("## Read [the log](https://example.com/a_b)\nmore")).toBe("Read the log")
    expect(inBrief("- take __care__ of it")).toBe("take care of it")
  })
  it("keeps what only looks like Markdown", () => {
    expect(inBrief("Run ls *.log in my_old_dir, 2 * 3 times")).toBe("Run ls *.log in my_old_dir, 2 * 3 times")
    expect(inBrief("")).toBe("")
  })
})
