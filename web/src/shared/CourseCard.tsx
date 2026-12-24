import { CalendarDays, FileText, ListChecks, Network, Search } from "lucide-react"
import { type ReactNode, useState } from "react"
import { Link } from "react-router"
import type { LearnCourse, Me } from "@/api/types"
import { Badge, Button, EmptyState, Input, RankGem } from "@/components/ui"
import { courseHref, duration, examState, plural, rangeUnits, STANDING, topRank } from "@/lib/course"
import { mayEnter } from "@/lib/sites"
import { day, days } from "@/lib/format"
import { BlueprintArt } from "@/shared/Design"
import { Passed } from "@/shared/Outline"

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

/** Courses as cards, with a filter once there are enough to look through. children draws those that match. */
export function CourseCards({ all, noun, children }: { all: LearnCourse[]; noun: string; children: (shown: LearnCourse[]) => ReactNode }) {
  const [search, setSearch] = useState("")
  const q = search.trim().toLowerCase()
  const shown = all.filter((c) => [c.title, c.description, ...c.units.map((u) => u.title)].some((s) => s.toLowerCase().includes(q)))
  return (
    <>
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <span className="text-small text-muted">Showing {shown.length} of {all.length}</span>
        {all.some((c) => c.units.some((u) => u.blueprint?.rank)) && <span className="text-small text-muted max-sm:hidden">· Rank runs from E, the easiest, to S+, the hardest</span>}
        <span className="flex-1 max-sm:hidden" />
        <div className="relative min-w-40 flex-[0_1_16rem] max-sm:flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted" aria-hidden />
          <Input type="search" aria-label={`Filter ${noun}`} placeholder={`Filter ${noun}`} className="pl-8" value={search} onChange={(e) => setSearch(e.target.value)} />
        </div>
      </div>
      {shown.length === 0 ? (
        <EmptyState small title={`No ${noun} match this filter`} action={<Button variant="normal" size="sm" onClick={() => setSearch("")}>Clear filter</Button>} />
      ) : children(shown)}
    </>
  )
}

/** One Course as a card, every part in its place whatever the Course has: its art, Rank and title, what it is about, its
 * facts, how far the person is, and its tags. when is how long it is still open. */
export function CourseCard({ c, staff, when }: { c: LearnCourse; staff: boolean; when?: string }) {
  const units = rangeUnits(c.units)
  const pages = c.units.filter((u) => u.kind === "page").length
  // An activity is known by its kind: a knowledge check, a quiz, or a publisher's AU.
  const activities = c.units.filter((u) => u.kind === "quiz" || u.kind === "knowledge_check" || u.kind === "publisher").length
  const first = units.find((u) => u.blueprint)?.blueprint
  const rank = topRank(units.map((u) => u.blueprint?.rank))
  const banner = c.banner ? `/api/courses/${c.id}/files/banner.png` : undefined
  const [state, tone] = c.exam ? examState(c.exam.state) : STANDING[c.progress?.status ?? ""] ?? STANDING.not_started
  return (
    <li>
      <Link to={courseHref(c.slug, c.style)} className="bp">
        {first ? <BlueprintArt b={first} src={banner} /> : <div className="art hue-gray flex-none" aria-hidden><img src={banner ?? "/art/banner-generic.png"} alt="" /></div>}
        <div className="flex flex-1 flex-col gap-2 px-3.5 pt-3 pb-3.5">
          <div className="flex min-h-9 items-center gap-2">
            <RankGem rank={rank} decorative />
            <h2 className="text-lead">{c.title}</h2>
          </div>
          {c.description && <p className="line-clamp-2 text-small text-muted" title={c.description}>{c.description}</p>}
          <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1 pt-1 text-small text-muted">
            {units.length > 0 && <span className="inline-flex items-center gap-1"><Network className="size-3.5" aria-hidden />{units.length} Range {units.length === 1 ? "Unit" : "Units"}</span>}
            {units.length === 0 && activities > 0 && <span className="inline-flex items-center gap-1"><ListChecks className="size-3.5" aria-hidden />{plural(activities, "activity").replace(/activitys$/, "activities")}</span>}
            {units.length === 0 && pages > 0 && <span className="inline-flex items-center gap-1"><FileText className="size-3.5" aria-hidden />{pages} {pages === 1 ? "page" : "pages"}</span>}
            {c.minutes > 0 && <span><span className="sr-only">about </span>{duration(c.minutes)}</span>}
            {units.length > 0 && <span className="xpt ml-auto">{c.xp} XP</span>}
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
          <div className="flex flex-wrap items-center gap-2">
            {c.passedAt ? <><Passed at={c.passedAt} /><span className="text-small text-muted">{day(c.passedAt)}</span></>
              : (c.exam || !!c.progress?.units) && <Badge tone={tone}>{state}</Badge>}
            {c.style === "exam" && <Badge tone="warn">Exam</Badge>}
            {staff && <span className={`bdg ${c.public ? "info" : "dim"}`}>{c.public ? "Public" : "Private"}</span>}
            {staff && <span className="text-small text-muted">v{c.version}</span>}
            {when && <span className="ml-auto text-small text-muted">{when}</span>}
          </div>
        </div>
        {rank && <span className="sr-only">, Rank {rank}</span>}
      </Link>
    </li>
  )
}
