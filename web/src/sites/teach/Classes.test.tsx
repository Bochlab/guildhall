import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { renderToStaticMarkup } from "react-dom/server"
import { MemoryRouter, Route, Routes } from "react-router"
import { expect, test } from "vitest"
import type { Class, ClassProgress, Course, CourseMisses } from "@/api/types"
import { ClassPage } from "./Classes"
import { ClassMissedItems } from "./Progress"

const courses = [
  { slug: "linux", title: "Linux permissions", units: 0, assigned: true },
  { slug: "windows", title: "Windows permissions", units: 1, assigned: true },
]
const classProgress: ClassProgress = {
  id: 10, name: "Morning", yours: true, courses, campaigns: [], instructors: [],
  members: [{
    id: 5, email: "ana@example.com", avatar: "", xp: 0, campaigns: [], ranges: [],
    courses: { linux: { units: 4, unitsPassed: 2, status: "in_progress", pastDue: true } },
  }],
}
const classes: Class[] = [
  { id: 10, name: "Morning", yours: true, instructors: [], members: [], assigned: [], organizationId: 0, organization: "" },
  { id: 20, name: "Evening", yours: false, instructors: [], members: [], assigned: [], organizationId: 0, organization: "" },
]

function classPage(search = "", progress = classProgress) {
  const client = new QueryClient()
  client.setQueryData(["class-progress", 10], progress)
  client.setQueryData(["classes"], classes)
  client.setQueryData(["people"], [])
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[`/teach/classes/10${search}`]}>
        <Routes><Route path="/teach/classes/:id" element={<ClassPage />} /></Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

test("defaults to a single Course with an evidence action and explicit Class navigation", () => {
  const html = classPage()
  expect(html).toContain('for="switch-class">Switch Class')
  expect(html).toMatch(/type="submit" disabled="">Open</)
  expect(html).toContain("Evening")
  expect(html).toContain("Compare all")
  expect(html).toContain("Next step")
  expect(html).toContain("Check the next required Unit")
  expect(html).toContain("/teach/courses/linux/people/5")
  expect(html).not.toContain("/teach/courses/windows/people")
  expect(html).not.toContain("Add learners")
})

test("opens the People tab directly and applies the existing Class membership permission", () => {
  const html = classPage("?tab=people")
  expect(html).toContain("Add learners")
  expect(html).not.toContain("Next step")
  expect(classPage("?tab=people", { ...classProgress, yours: false })).not.toContain("Add learners")
})

test("missed items use only the selected Class and published version", () => {
  const client = new QueryClient()
  const versions: Pick<Course, "id" | "slug" | "version" | "status" | "wasLive" | "style">[] = [
    { id: 101, slug: "linux", version: 1, status: "replaced", wasLive: true, style: "course" },
    { id: 102, slug: "linux", version: 2, status: "approved", wasLive: true, style: "course" },
    { id: 103, slug: "linux", version: 3, status: "candidate", wasLive: false, style: "course" },
  ]
  client.setQueryData(["courses"], versions)
  const misses = (text: string): CourseMisses => ({
    classes: [],
    rows: [{ unit: "quiz", unitTitle: "Quiz", key: "question", text, check: false, missing: 1, tried: 2 }],
  })
  client.setQueryData(["course-misses", 101, "10"], misses("Older version prompt"))
  client.setQueryData(["course-misses", 102, "20"], misses("Evening Class prompt"))
  client.setQueryData(["course-misses", 102, ""], misses("Everyone prompt"))
  const render = (id: number) => renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <MemoryRouter><ClassMissedItems slug="linux" classId={id} /></MemoryRouter>
    </QueryClientProvider>,
  )
  const missing = render(10)
  expect(missing).not.toContain("Class for missed items")
  expect(missing).not.toContain("Older version prompt")
  expect(missing).not.toContain("Evening Class prompt")
  expect(missing).not.toContain("Everyone prompt")
  expect(missing).not.toContain("v3")
  const evening = render(20)
  expect(evening).toContain("Evening Class prompt")
  expect(evening).toContain("?release=102#unit-quiz")
  expect(evening).not.toContain("Download")
})
