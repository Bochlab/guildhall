import { describe, expect, it } from "vitest"
import { isoLasted, lasted, linkStep } from "./timeline"

describe("linkStep", () => {
  it("shows a loaded event", () => expect(linkStep("attempt/3", ["launch/1", "attempt/3"], true)).toBe("show"))
  it("loads older pages while the event may be on one", () => expect(linkStep("attempt/3", ["launch/9"], true)).toBe("load"))
  it("says the event is not on the Timeline once every page is loaded", () => expect(linkStep("attempt/3", ["launch/9"], false)).toBe("absent"))
  it("stops on a failed page, though older pages are left", () => expect(linkStep("attempt/3", ["launch/9"], true, true)).toBe("stop"))
  it("still shows an event loaded before a page failed", () => expect(linkStep("launch/9", ["launch/9"], true, true)).toBe("show"))
})

describe("isoLasted", () => {
  it("says an xAPI duration as staff read a session's length", () => {
    expect(isoLasted("PT1.75S")).toBe("2 s")
    expect(isoLasted("PT3M20S")).toBe("3 min 20 s")
    expect(isoLasted("PT1H2M")).toBe(lasted(3720))
  })
  it("keeps anything else as written", () => {
    expect(isoLasted("P1D")).toBe("P1D")
    expect(isoLasted("PT")).toBe("PT")
  })
})
