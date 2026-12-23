import { describe, expect, it } from "vitest"
import { cookiesApart } from "./cookies"

/** A browser's cookies as a page sees them; rule is whether it refuses a script's __Host-Http- cookie. */
function browser(rule: boolean) {
  const jar = new Map([["theme", "dark"]])
  return {
    get cookie() { return [...jar].map(([k, v]) => `${k}=${v}`).join("; ") },
    set cookie(c: string) {
      const [name, value] = c.split(";")[0].split("=")
      if (rule && name.startsWith("__Host-Http-")) return
      if (/Max-Age=0/.test(c)) jar.delete(name)
      else jar.set(name, value)
    },
  }
}

describe("cookiesApart", () => {
  it("holds in a browser that refuses a script's __Host-Http- cookie", () => {
    expect(cookiesApart(browser(true))).toBe(true)
  })
  it("fails where the cookie sticks, and leaves nothing behind", () => {
    const old = browser(false)
    expect(cookiesApart(old)).toBe(false)
    expect(old.cookie).toBe("theme=dark")
  })
})
