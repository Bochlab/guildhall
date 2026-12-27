import { CalendarDays, FileText, ListChecks, Network } from "lucide-react"
import type { ReactNode } from "react"
import { Link } from "react-router"
import type { LearnCourse, Me } from "@/api/types"
import { Badge, Button, EmptyState, RankGem } from "@/components/ui"
import { courseHref, duration, examState, plural, rangeUnits, STANDING, topRank } from "@/lib/course"
import { mayEnter } from "@/lib/sites"
import { days } from "@/lib/format"
import { themeForTags, themeOf } from "@/lib/theme"
import { CourseArt } from "@/shared/Art"
import { Passed } from "@/shared/Outline"
import { useKept } from "@/shared/place"
import { SearchBox } from "./SearchBox"

/** An empty personal list says nothing about what is already in the Catalog. */
export function EmptyCourses({ me, arena = false }: { me?: Me; arena?: boolean }) {
  const author = mayEnter(me, "forge")
  const instructor = mayEnter(me, "teach")
  const item = arena ? "CTF" : "Course"
  return (
    <EmptyState art={arena ? "/art/empty-ranges.png" : "/art/empty-blueprints.png"} title={arena ? "No CTFs yet" : "No Courses yet"}
      action={(author || instructor) && <>
        {author && <Button asChild><Link to="/forge/projects">Open Projects in the Forge</Link></Button>}
        {instructor && <Button asChild variant={author ? "normal" : "primary"}><Link to="/teach/courses">Open Courses in Teach</Link></Button>}
      </>}>
      {author && <p className="mb-2">{arena
        ? "Create a CTF in the Forge with at least one graded Range Unit, then send it for review."
        : "Preview a draft in the Forge, upload an archive or link a Git repository. Send the Course for review when it is ready."}</p>}
      A published {item} appears here when an Instructor assigns it to you or an Admin makes it Public.
    </EmptyState>
  )
}

function standing(c: LearnCourse) {
  if (c.exam) return examState(c.exam.state)
  return STANDING[c.progress?.status ?? ""] ?? STANDING.not_started
}

function rangeNeed(c: LearnCourse) {
  const labs = rangeUnits(c.units)
  if (c.exam && !c.units.length) return "" // A scheduled Exam can withhold its outline.
  if (!labs.length) return "No Range"
  return labs.every((u) => u.moveOn === "NotApplicable") ? "Optional only" : "Required"
}

function matches(c: LearnCourse, q: string) {
  const first = c.units.find((u) => u.blueprint)?.blueprint
  const category = c.style === "course" && c.tags ? themeForTags(c.tags)?.label : undefined
  return [c.title, c.description, category ?? (first && themeOf(first).label), ...c.tags ?? [],
    ...c.units.flatMap((u) => [u.title, u.blueprint?.name, ...u.blueprint?.tags ?? []])]
    .some((text) => text?.toLowerCase().includes(q))
}

/** Keep the filters with this history entry when the learner opens a Course and goes Back. */
export function CourseCards({ all, noun, children }: { all: LearnCourse[]; noun: string; children: (shown: LearnCourse[]) => ReactNode }) {
  const [search, setSearch] = useKept("search", "")
  const [progress, setProgress] = useKept("progress", "")
  const [range, setRange] = useKept("range", "")
  const many = all.length > 6
  const filters = many && noun === "Courses"
  const states = [...new Set([...all.map((c) => standing(c)[0]), progress].filter(Boolean))]
  const needs = [...new Set([...all.map(rangeNeed), range].filter(Boolean))]
  const q = many ? search.trim().toLowerCase() : ""
  const shown = all.filter((c) => (!q || matches(c, q))
    && (!filters || !progress || standing(c)[0] === progress)
    && (!filters || !range || rangeNeed(c) === range))
  const clear = () => { setSearch(""); setProgress(""); setRange("") }
  return (
    <>
      {many && <div className="mb-4 flex flex-wrap items-center gap-2">
        {filters && (states.length > 1 || progress) && (
          <select aria-label="Course progress" className="input w-auto max-w-full" value={progress} onChange={(e) => setProgress(e.target.value)}>
            <option value="">All progress</option>
            {states.map((s) => <option key={s}>{s}</option>)}
          </select>
        )}
        {filters && (needs.length > 1 || range) && (
          <select aria-label="Range requirement" className="input w-auto max-w-full" value={range} onChange={(e) => setRange(e.target.value)}>
            <option value="">Any Range</option>
            {needs.map((s) => <option key={s}>{s}</option>)}
          </select>
        )}
        {(q || progress || range) && <span role="status" className="text-small text-muted">Showing {shown.length} of {all.length}</span>}
        <span className="flex-1 max-sm:hidden" />
        <SearchBox label={`Filter ${noun}`} placeholder={filters ? "Search Courses and tags" : undefined} className="min-w-40 flex-[0_1_16rem] max-sm:flex-1" value={search} onChange={setSearch} />
      </div>}
      {shown.length === 0 ? (
        <EmptyState small title={`No ${noun} match this filter`} action={<Button variant="normal" size="sm" onClick={clear}>Clear filter</Button>} />
      ) : children(shown)}
      {all.some((c) => rangeUnits(c.units).some((u) => u.blueprint?.rank)) && <p className="mt-4 text-small text-muted">Ranks run from E, the easiest, to S+, the hardest.</p>}
    </>
  )
}

/** One Course as a card, every part in its place whatever the Course has: its art, Rank and title, what it is about, its
 * facts, how far the person is, and its tags. when is how long it is still open. */
export function CourseCard({ c, when }: { c: LearnCourse; when?: string }) {
  return (
    <li>
      <Link to={courseHref(c.slug, c.style)} className="bp">
        <CourseCardFace c={c} when={when} />
      </Link>
    </li>
  )
}

/** The same face on a learner link or a Forge draft, without the link to the live Course. */
export function CourseCardFace({ c, when, src }: { c: LearnCourse; when?: string; src?: string }) {
  const units = rangeUnits(c.units)
  const practice = units.every((u) => u.moveOn === "NotApplicable")
  const pages = c.units.filter((u) => u.kind === "page").length
  // An activity is known by its kind: a knowledge check, a quiz, or a publisher's AU.
  const activities = c.units.filter((u) => ["quiz", "knowledge_check", "flashcards", "publisher"].includes(u.kind)).length
  const rank = topRank(units.map((u) => u.blueprint?.rank))
  const [state, tone] = standing(c)
  return (
    <>
      <CourseArt c={c} src={src} showCourseTag={c.style === "course"} />
      <div className="flex flex-1 flex-col gap-2 px-3.5 pt-3 pb-3.5">
        <div className="flex min-h-9 items-center gap-2">
          <RankGem rank={rank} decorative />
          <h2 className="text-lead">{c.title}</h2>
        </div>
        {c.description && <p className="line-clamp-2 text-small text-muted" title={c.description}>{c.description}</p>}
        {c.style === "course" && [false, true].map((optional) => {
          const names = [...new Set(units.filter((u) => (u.moveOn === "NotApplicable") === optional).map((u) => u.blueprint?.name).filter(Boolean))]
          return names.length > 0 && <p key={String(optional)} className="text-small [overflow-wrap:anywhere]">
            <b className="text-accent">{optional ? "Optional" : "Required"}</b> · {names.join(", ")}
          </p>
        })}
        <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1 pt-1 text-small text-muted">
          {units.length > 0 && <span className="inline-flex items-center gap-1"><Network className="size-3.5" aria-hidden />{units.length} {practice && "optional "}Range {units.length === 1 ? "Unit" : "Units"}</span>}
          {units.length === 0 && activities > 0 && <span className="inline-flex items-center gap-1"><ListChecks className="size-3.5" aria-hidden />{plural(activities, "activity").replace(/activitys$/, "activities")}</span>}
          {units.length === 0 && pages > 0 && <span className="inline-flex items-center gap-1"><FileText className="size-3.5" aria-hidden />{pages} {pages === 1 ? "page" : "pages"}</span>}
          {c.minutes > 0 && <span><span className="sr-only">about </span>{duration(c.minutes)} hands-on</span>}
          {!practice && <span className="xpt ml-auto">{c.xp} XP</span>}
        </div>
        <div className="flex min-h-5 items-center gap-2 text-small text-muted">
          {c.exam ? <span className="inline-flex items-center gap-1"><CalendarDays className="size-3.5" aria-hidden />{days(c.exam)}</span> : c.progress?.units ? (
            <>
              <div className="prog flex-1" role="progressbar" aria-label="Units done" aria-valuenow={c.progress.unitsPassed} aria-valuemin={0} aria-valuemax={c.progress.units}>
                <i style={{ width: `${(100 * c.progress.unitsPassed) / c.progress.units}%` }} />
              </div>
              <span>{c.progress.unitsPassed}/{c.progress.units} required</span>
            </>
          ) : <span>{units.length > 0 ? "Nothing in it counts toward passing" : activities > 0 ? "No Range to launch: its activities play here" : "Reading only: no Range to launch"}</span>}
        </div>
        <div className="flex flex-wrap items-center gap-2 empty:hidden">
          {c.passedAt ? <Passed at={c.passedAt} />
            : (c.exam || c.progress?.status === "in_progress") && <Badge tone={tone}>{state}</Badge>}
          {c.style === "exam" && <Badge tone="warn">Exam</Badge>}
          {when && <span className="ml-auto text-small text-muted">{when}</span>}
        </div>
      </div>
      {rank && <span className="sr-only">, Rank {rank}</span>}
    </>
  )
}
