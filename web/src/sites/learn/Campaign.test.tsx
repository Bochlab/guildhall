import { renderToStaticMarkup } from "react-dom/server"
import { MemoryRouter, Route, Routes } from "react-router"
import { expect, test, vi } from "vitest"
import type { Continue, LearnCourse, MyAssignment } from "@/api/types"
import { Campaign } from "./Campaign"

vi.mock("@/shared/live", () => ({ useLive: (_key: unknown, path: string, options?: { enabled: boolean }) => read(path, options) }))
vi.mock("@/shared/CampaignAssessment", () => ({ useCampaignPortfolio: () => ({}), assessmentAccessLost: () => false }))
vi.mock("@/lib/kept", () => ({ kept: () => preference, keep: vi.fn() }))
vi.mock("./CampaignAssessment", () => ({ LearnCampaignAssessment: () => null }))

const next: Continue = {
  course: "evidence", courseTitle: "Evidence", title: "Read the event", version: 73, kind: "page", unit: "event", au: 0, rank: "", xp: 0, started: false,
}
const course: LearnCourse = {
  id: 73, slug: "evidence", version: 4, title: "Evidence", description: "", style: "course", public: false, retired: false,
  xp: 0, units: [{ kind: "page", title: next.title, key: next.unit, au: 0, satisfied: false }],
  progress: { status: "in_progress", unitsPassed: 0, units: 1, pastDue: false },
  objectives: [], minutes: 0, banner: false, tags: ["Event logs"], scoreboard: false, state: "open", next,
}
const campaign: MyAssignment = {
  id: 1, kind: "campaign", slug: "", title: "Find the change", style: "", units: [],
  opensOn: "", closesOn: "", dueOn: "", open: true, createdBy: "trainer@example.com",
  unitsPassed: 0, unitsTotal: 0, pastDue: false, stepsDone: 1, goal: "Use an event as evidence.",
  steps: [
    { position: 1, slug: "intro", title: "Introduction", status: "passed", locked: false },
    { position: 2, slug: course.slug, title: course.title, status: "in_progress", locked: false },
    { position: 3, locked: true },
  ],
}

const read = vi.fn()
let preference: string | undefined
function render(a = campaign, way?: string) {
  preference = way
  read.mockReset().mockImplementation((path: string) => ({ data: path === "/api/home" ? { assigned: [a] } : course }))
  return renderToStaticMarkup(<MemoryRouter initialEntries={["/campaigns/1"]}>
    <Routes><Route path="/campaigns/:id" element={<Campaign />} /></Routes>
  </MemoryRouter>)
}

test("opens the current Campaign step with the server's next lesson and a folded Unit preview", () => {
  const html = render()
  expect(html).toContain("Campaign progress")
  expect(html).toContain("Learning goal")
  expect(html).toContain("Course 2 · Required Units")
  expect(html).toContain("Event logs")
  expect(html).toMatch(/<li[^>]*aria-current="step"[^>]*>.*?<details[^>]* open=""/)
  expect(html).toContain("Read the event")
  expect(html).toContain("Course overview")
  expect(html).toContain("1 Unit total")
  expect(html).toContain('href="/courses/evidence/event?v=73"')
  expect(html).toMatch(/<button[^>]*aria-expanded="false"[^>]*>.*?1 Unit/)
  expect(html).toContain('href="/courses/intro"')
  expect(html).toContain("Opens once you pass Course 2. Its title shows then")
  expect(read.mock.calls.map(([path]) => path)).toEqual(["/api/home", "/api/learn/courses/evidence"])
})

test("a closed Campaign offers review for completed Courses and no launch links", () => {
  const html = render({ ...campaign, open: false, closesOn: "2025-01-01" })
  expect(html).toContain('href="/courses/intro"')
  expect(html).not.toContain('href="/courses/evidence')
  expect(html).not.toContain("Open lesson")
  expect(read).toHaveBeenCalledWith("/api/learn/courses/evidence", { enabled: false })
})

test("the remembered Path keeps the current lesson and Unit preview available", () => {
  const html = render(campaign, "path")
  expect(html).toContain('class="campaign-path-preview"')
  expect(html).not.toContain('class="campaign-timeline"')
  expect(html).toContain("Read the event")
  expect(html).toContain("Open lesson")
  expect(html).toMatch(/<ol[^>]*aria-label="Units in Evidence"[^>]*hidden=""/)
})
