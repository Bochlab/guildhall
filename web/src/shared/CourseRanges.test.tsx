import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { renderToStaticMarkup } from "react-dom/server"
import { MemoryRouter } from "react-router"
import { expect, test } from "vitest"
import type { LearnUnit, Range } from "@/api/types"
import { CourseRanges } from "./CourseRanges"
import { useLearnCourse } from "./RangeUnit"

function Dock() {
  const course = useLearnCourse("files")
  return course.data ? <CourseRanges course={{ ...course, data: course.data }} /> : null
}

function dock(range?: Partial<Range>) {
  const client = new QueryClient()
  const unit: Partial<LearnUnit> = { kind: "range", key: "share", title: "Share" }
  client.setQueryData(["learn", "files"], {
    id: 1, slug: "files", style: "course", units: [{ ...unit, range }],
  })
  return renderToStaticMarkup(<QueryClientProvider client={client}><MemoryRouter><Dock /></MemoryRouter></QueryClientProvider>)
}

test("the Range dock reports deployment steps from the Course", () => {
  expect(dock({ state: "deploying", progress: { says: "Deploying", step: 6, steps: 12 } })).toContain("Deploying · 6/12")
})

test("the dock reports a queue position and distinguishes deployment from guest readiness", () => {
  expect(dock({ state: "queued", position: 2 })).toContain("Queued · #2")
  expect(dock({ state: "deployed" })).toContain("Deployed")
  expect(dock({ state: "deployed" })).not.toContain("Ready")
})
