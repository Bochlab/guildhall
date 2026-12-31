import { ArrowRight, Clock, Repeat } from "lucide-react"
import { Link } from "react-router"
import type { ActiveCourse } from "@/api/types"
import { Badge, Button, EmptyState, Loading, nameOf, PageHeader, ReadError } from "@/components/ui"
import { plural } from "@/lib/course"
import { inDays, isoDay, minute } from "@/lib/format"
import { stuck } from "@/lib/stuck"
import { CARDS } from "@/shared/Art"
import { useLive } from "@/shared/live"
import { FaceOf } from "@/shared/Picker"
import { SearchBox } from "@/shared/SearchBox"
import { useKept } from "@/shared/place"
import { UnitsBar } from "./Progress"

const FILTERS: [string, string][] = [["", "All"], ["stuck", "May need you"], ["assigned", "Assigned"], ["independent", "Self-started"]]
const matches = (r: ActiveCourse, filter: string) => !filter || (filter === "stuck" ? !!stuck(r) : r.assigned === (filter === "assigned"))

/** Everybody with a Course under way: who may need somebody first, then the rest, the latest activity first. */
export function Active() {
  const list = useLive<ActiveCourse[]>(["teaching-active"], "/api/teaching/active")
  const [search, setSearch] = useKept("search", "")
  const [filter, setFilter] = useKept("source", "")
  const all = list.data ?? []
  const q = search.trim().toLowerCase()
  const rows = all.filter((r) => matches(r, filter) && [r.title, r.email, nameOf(r.email, r.name), ...r.classes].some((s) => s.toLowerCase().includes(q)))
  const waits = rows.filter((r) => stuck(r)), others = rows.filter((r) => !stuck(r))
  return <>
    <PageHeader title="In progress" line="Open a learner’s work to see their attempts and coach them on the same Course version.">
      <Button asChild variant="normal"><Link to="/teach/courses">Browse instructor guides</Link></Button>
    </PageHeader>
    {all.length > 0 && <div className="mb-4 flex flex-wrap items-center gap-2">
      <SearchBox label="Find a learner, Course or Class" value={search} onChange={setSearch} className="w-full sm:w-80" />
      {FILTERS.map(([key, label]) => <button className="chip" key={key} aria-pressed={filter === key} onClick={() => setFilter(key)}>{label}<span className="n">{all.filter((r) => matches(r, key)).length}</span></button>)}
    </div>}
    {list.isPending && <Loading what="active learners" />}
    {list.isError && <ReadError what="Active learners" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
    {list.isSuccess && !all.length && <EmptyState art="/art/empty-people.png" title="No Courses in progress">When someone starts a Course, their work appears here, even without an Assignment.</EmptyState>}
    {all.length > 0 && !rows.length && <EmptyState small title="No matching learners" action={<Button variant="normal" size="sm" onClick={() => { setSearch(""); setFilter("") }}>Clear filters</Button>}>Clear the filters to see all learners.</EmptyState>}
    <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
      {waits.length > 0 && <Group title="May need you" rows={waits} />}
      {others.length > 0 && <Group title={waits.length ? "Under way" : "Learners"} rows={others} />}
    </div>
  </>
}

function Group({ title, rows }: { title: string; rows: ActiveCourse[] }) {
  return (
    <section aria-label={title}>
      <h2 className="section-title mb-3">{title} <span className="count">{rows.length}</span></h2>
      <ul className={CARDS}>{rows.map((r) => <Learner key={r.id + "-" + r.courseId} r={r} />)}</ul>
    </section>
  )
}

function Learner({ r }: { r: ActiveCourse }) {
  const why = stuck(r)
  return (
    <li data-key={r.id + "-" + r.courseId} className="flex">
      <Link className={`panel ${why ? "waits" : ""} flex w-full flex-col gap-2.5 [overflow-wrap:anywhere] hover:border-accent`} to={`/teach/courses/${encodeURIComponent(r.slug)}/people/${r.id}?release=${r.courseId}`}>
        <span className="flex items-start justify-between gap-2"><FaceOf p={r} size={38} />{why && <Badge tone="warn">{why.kind === "tries" ? <Repeat aria-hidden /> : <Clock aria-hidden />} {why.kind === "tries" ? `${r.tries} tries` : "Quiet"}</Badge>}</span>
        <span><b>{r.title}</b> <span className="text-small text-muted">v{r.version} · {r.assigned ? "Assigned" : "Self-started"}{r.classes.length ? " · " + r.classes.join(", ") : ""}</span></span>
        <UnitsBar s={r} who={r.email} />
        {why ? <span className="text-small text-gold">{why.says}</span> : r.nextUnit && <span className="text-small">Next · {r.nextUnit}</span>}
        <span className="mt-auto flex flex-wrap items-center justify-between gap-2 border-t border-line pt-2 text-small text-muted">
          <span>{r.rangeState ? "Range " + r.rangeState : r.attempts ? plural(r.attempts, "Range attempt") : "No Range attempts"}{r.lastActivity && <> · <span title={minute(r.lastActivity)}>{isoDay(r.lastActivity) === isoDay(new Date()) ? "active today" : "last active " + inDays(isoDay(r.lastActivity), isoDay(new Date()))}</span></>}</span>
          <ArrowRight className="size-4" aria-hidden />
        </span>
      </Link>
    </li>
  )
}
