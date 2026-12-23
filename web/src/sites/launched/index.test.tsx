import { renderToStaticMarkup } from "react-dom/server"
import { expect, test } from "vitest"
import type { LMSSession } from "@/api/types"
import { Ended } from "./index"

const s: LMSSession = { lms: "Campus", slug: "files", unit: "share", courseId: 1, mode: "Normal", state: "ended", waiting: 0, stopped: false, returnUrl: "https://campus.example/c/1", returnHost: "campus.example", returnKnown: true }

test("a launch that ended leads back to its LMS", () => {
  const html = renderToStaticMarkup(<Ended s={s} />)
  expect(html).toContain('href="https://campus.example/c/1"')
  expect(html).toContain("Back to Campus")
})

test("a way back to a host no Admin listed for the LMS is named before the person follows it", () => {
  const html = renderToStaticMarkup(<Ended s={{ ...s, returnUrl: "https://elsewhere.example/", returnHost: "elsewhere.example", returnKnown: false }} />)
  expect(html).toContain("not the address the Admins here know Campus by")
  expect(html).toContain("Back to elsewhere.example")
  expect(html).not.toContain("Back to Campus")
})
