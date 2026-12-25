import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { renderToStaticMarkup } from "react-dom/server"
import { MemoryRouter } from "react-router"
import { expect, test } from "vitest"
import type { Attempt, LearnUnit } from "@/api/types"
import { RangeUnit, useLearnCourse } from "./RangeUnit"

function Page() {
  const course = useLearnCourse("files")
  return course.data ? <RangeUnit course={{ ...course, data: course.data }} u={course.data.units[0]} /> : null
}

const at = "2026-12-20T12:00:00Z"
const pass: Attempt = { id: 2, createdAt: at, gradedAt: at, points: 10, total: 10, passed: true, results: [] }

function rangeUnit(attempts: Attempt[], style = "course", earlierAttempts: Attempt[] = [], more: Partial<LearnUnit> = {}) {
  const client = new QueryClient()
  client.setQueryData(["learn", "files"], {
    id: 1, slug: "files", title: "Files", style,
    units: [{ kind: "range", key: "share", title: "Share", attempts, earlierAttempts, ...more }],
  })
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={["/courses/files/share"]}>
        <Page />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

test("returning to a graded Range Unit shows the debrief with the saved result", () => {
  const html = rangeUnit([pass])
  expect(html).toContain("What did you expect?")
  expect(html).toContain("Which evidence confirmed or changed your view?")
  expect(html).toContain("What will you check first next time?")
})

test("there is no debrief before the latest Attempt on this version is graded", () => {
  expect(rangeUnit([], "course", [pass])).not.toContain("Debrief")
  expect(rangeUnit([{ ...pass, id: 3, gradedAt: undefined }, pass])).not.toContain("Debrief")
})

test("a Submit that waits says why, and one given back in an Exam does not count", () => {
  expect(rangeUnit([{ ...pass, id: 3, gradedAt: undefined, note: "no connection yet" }, pass])).toContain("no connection yet")
  const html = rangeUnit([{ ...pass, gradedAt: undefined, passed: false, givenBack: true, note: "it does not count" }], "exam")
  expect(html).toContain("Not counted")
  expect(html).toContain("it does not count")
})

test("a Submit given back shows why and no result, and Submit is there again", () => {
  const html = rangeUnit([{ ...pass, id: 3, points: 0, passed: false, givenBack: true, note: "The Range was gone" }])
  expect(html).toContain("Not counted")
  expect(html).toContain("The Range was gone")
  for (const no of ["not passed", "Not passed", "0 / 10 pts", "Debrief", "Grading"]) expect(html).not.toContain(no)
})

test.each(["exam", "ctf"])("a graded %s never shows a debrief, even to staff", (style) => {
  expect(rangeUnit([pass], style)).not.toContain("Debrief")
})

test("a failed retry after a pass still shows one debrief after the grade, even without a Range", () => {
  const html = rangeUnit([{ ...pass, id: 3, points: 0, passed: false }, pass])
  expect(html).toContain("Last Attempt: 0 of 10 points, not passed.")
  expect(html.indexOf("Last Attempt")).toBeLessThan(html.indexOf("Debrief"))
  expect(html.match(/What did you expect\?/g)).toHaveLength(1)
  expect(html).not.toMatch(/<input|<textarea/)
})

test("what an Author wrote takes the place of the three questions, in a CTF too", () => {
  for (const style of ["course", "ctf"]) {
    const html = rangeUnit([pass], style, [], { debrief: "It worked **because** of sudo." })
    expect(html).toContain("<strong>because</strong>")
    expect(html).not.toContain("What did you expect?")
  }
})

test("the hints that were opened stand under their Check, with the way to the next", () => {
  const checks = [{ key: "k", kind: "flag", description: "The flag", points: 5, required: false, hints: ["Look closer"], moreHints: 2 }]
  const html = rangeUnit([{ ...pass, passed: false }], "course", [], { checks })
  expect(html).toMatch(/Hint 1:<\/span> Look closer/)
  expect(html).toContain("Next hint")
  expect(html).toContain("2 left, no points lost")
  expect(rangeUnit([], "course", [], { checks: [{ ...checks[0], hints: undefined, moreHints: undefined }] })).not.toContain("hint")
})
