import { useQueryClient } from "@tanstack/react-query"
import { ArrowRight } from "lucide-react"
import { useState } from "react"
import { Link, Navigate, useParams, useSearchParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Launch, LearnUnit } from "@/api/types"
import { Button, Loading, Note, PageHeader } from "@/components/ui"
import { courseHref, outlineUnits, practiceLine, unitHref } from "@/lib/course"
import type { Around } from "@/shared/Activity"
import { CourseRanges } from "@/shared/CourseRanges"
import { Player, type PlayTarget } from "@/shared/Player"
import { ReportProblem, takesReports } from "@/shared/Report"
import { NoCourse, RangeUnit, resultWord, useLearnCourse, useOwnSite } from "@/shared/RangeUnit"
import { leftOut, readingLinks } from "@/shared/ToUnit"
import { useSimulations } from "./SimulationNotice"
import { onOpen } from "./Frame"
import { useTrail } from "@/shared/trail"

/** One unit of a Course: a lesson, a quiz or a Range Unit, each at the address its key gives it. */
const SimulationPage = onOpen(() => import("./SimulationPage"), "SimulationPage")

export function Activity() {
  const [params] = useSearchParams()
  if (params.has("simulation")) return <SimulationPage />
  return <CourseActivity />
}

// Unqualified private Arena bookmarks may refer to a single active invitation.
// An ordinary Course grant always keeps its own player.
function PrivateChallenge({ course, slug, unit }: { course: ReturnType<typeof useLearnCourse>; slug: string; unit: string }) {
  const runs = useSimulations()
  const matches = runs.data?.filter((r) => r.state === "live" && r.slug === slug && r.unit === unit)
  if (runs.isPending) return <Loading what="invitations" />
  if (matches?.length === 1) return <Navigate replace to={"?simulation=" + matches[0].id} />
  if (matches?.length)
    return (
      <Link className="underline" to="/simulations">
        Choose your Simulation
      </Link>
    )
  return <NoCourse course={course} />
}

function CourseActivity() {
  const { slug = "", unit = "" } = useParams()
  const [params] = useSearchParams()
  const course = useLearnCourse(slug)
  const qc = useQueryClient()
  const c = course.data
  const [ranges, setRanges] = useState("") // the unit whose Range panel is open
  const outline = outlineUnits(c?.units ?? [])
  const u = outline.find((x) => x.key === unit)
  const elsewhere = useOwnSite(c)
  const home = courseHref(slug, c?.style)
  useTrail(c && { name: c.title, to: home }, u?.title ?? (c && "Activity"))
  if (!c) return <><PageHeader title="Activity" />{course.error instanceof ApiError && course.error.status===404 && location.pathname.startsWith("/arena/") ? <PrivateChallenge course={course} slug={slug} unit={unit}/> : course.isError ? <NoCourse course={course} /> : <Loading what="the activity" />}</>
  if (elsewhere) return elsewhere
  // A link names the version it was made for: one made for another than the Course has now launches nothing here, so no
  // session ends and nothing else opens until the learner picks from the current outline.
  const v = params.get("v")
  if (!u || (v && Number(v) !== c.id)) {
    return (
      <div className="mx-auto grid max-w-xl gap-3 py-8">
        <h1>{v ? "This Course changed" : "There is no such unit"}</h1>
        <Note tone="warn" role="alert">{v ? "This Course changed since the link you followed was made, so nothing was opened. Read it again and pick the activity from its current outline." : "Nothing in this Course has this address. Pick a unit from its outline."}</Note>
        <div><Button asChild variant="normal"><Link to={home}>{v ? `Read ${c.title} again` : `Open ${c.title}`} <ArrowRight aria-hidden /></Link></Button></div>
      </div>
    )
  }
  if (u.kind === "publisher") return <Navigate to={unitHref(c, u, false, c.id)} replace />
  const to = (x: LearnUnit) => unitHref(c, x, false, c.id)
  // A Course read that failed again opens no other unit from what was last read (an activity would launch).
  const around: Around = { back: home, label: c.title, pages: readingLinks(c, course.isError), here: unit, units: outline.map((x) => ({ key: x.key!, kind: x.kind, title: x.title, to: course.isError ? undefined : to(x), done: x.satisfied || !!x.passedAt })) }
  const next = c.next && c.next.unit !== unit ? c.next : undefined
  if (u.kind === "range") return <RangeUnit course={{ ...course, data: c }} u={u} around={around} />
  // Continue's unit when the Course offers one; else the next unit in the outline not yet done (a Course taken without
  // Continue, such as a Public one); else, passed, the Course's result.
  const later = outline.slice(outline.indexOf(u) + 1).find((x) => x.satisfied !== true && !x.passedAt && !x.blocked && (x.kind !== "range" || x.moveOn !== "NotApplicable"))
  const after = next ? { title: next.title, to: unitHref(c, next) }
    : c.passedAt ? { title: resultWord(c), to: home, result: true }
    : later && { title: later.title, to: to(later) }
  const review = params.get("mode") === "Review"
  // One player per version, activity and mode: a reply that lands after the learner moved on stays with the one it was
  // for, and never replaces the activity now shown.
  const target: PlayTarget = {
    key: slug, notebook: course.isError ? undefined : c, around, after, also: next || c.passedAt ? leftOut(c, u) : undefined, onward: later && { title: later.title, to: to(later) }, course: c.title, edition: `version ${c.version}`,
    practice: u.satisfied === undefined ? practiceLine(c.style, c.units) : undefined,
    report: takesReports(c) && <ReportProblem slug={slug} version={c.id} unit={unit} title={u.title} />,
    // What to go through again before the next try of a quiz: the practice that comes before it.
    drill: u.kind === "quiz" && !c.exam ? outline.slice(0, outline.indexOf(u)).filter((x) => ["knowledge_check", "flashcards"].includes(x.kind) && !x.blocked).map((x) => ({ title: x.title, to: to(x) })) : undefined,
    refresh: () => { void qc.invalidateQueries({ queryKey: ["home"], refetchType: "none" }); void qc.invalidateQueries({ queryKey: ["learn", slug] }) },
    // The version and unit this page shows: a launch of anything else is refused, and launches nothing.
    launch: async (r) => `/api/learn/launches/${(await api<Launch>(`/api/learn/courses/${encodeURIComponent(slug)}/aus/${u.au}/launch`, { mode: r ? "Review" : "Normal", version: c.id, unit })).id}`,
    path: (r) => unitHref(c, u, r, c.id),
  }
  return <Player key={`${c.id}/${unit}/${review}`} review={review} target={target}
    rangeShortcut={(locked) => <CourseRanges course={{ ...course, data: c }} locked={locked} panel={[ranges === unit, (open) => setRanges(open ? unit : "")]} />} />
}
