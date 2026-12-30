import { Link } from "react-router"
import type { Home, Range } from "@/api/types"
import { Badge, Button, EmptyState, Loading, ReadError } from "@/components/ui"
import { plural } from "@/lib/course"
import { until, windowText } from "@/lib/format"
import { currentWork, type Work } from "@/lib/learning"
import { useLive } from "@/shared/live"
import { useKept } from "@/shared/place"
import type { useSimulations } from "@/shared/SimulationNotice"

export function Current({ home, sims }: { home: Home; sims: ReturnType<typeof useSimulations> }) {
  const ranges = useLive<Range[]>(["ranges"], "/api/ranges")
  const all = currentWork(home, sims.isSuccess ? sims.data : [], ranges.isSuccess ? ranges.data : [])
  const [filters, set] = useKept("current", { kind: "", state: "", source: "", group: "", limit: 25 })
  const [showFilters, toggleFilters] = useKept("work-filters", false)
  const { kind, state, source, group, limit } = filters
  const classes = new Map(home.assigned.flatMap(a => (a.sources ?? []).filter(s => s.classId).map(s => [String(s.classId), s.name!] as const)))
  const rows = all.filter(w => (!kind || w.kind === kind) && (!state || w.state === state)
    && (!source || (source === "Assigned" ? w.grants.length || w.run : w.independent))
    && (!group || w.grants.some(a => a.sources?.some(s => String(s.classId) === group))))
  const select = (key: "kind" | "state" | "source" | "group", name: string, options: string[]) =>
    <select className="input w-auto max-w-full" aria-label={name} value={filters[key]} onChange={e => set({ ...filters, [key]: e.target.value, limit: 25 })}>
      <option value="">All {name}</option>{[...new Set(options)].map(k => <option key={k} value={k}>{classes.get(k) ?? k}</option>)}
    </select>
  return <>
    {!!(all.length || kind || state || source || group) && <details className="work-filters" open={showFilters} onToggle={e => toggleFilters(e.currentTarget.open)}>
      <summary>Filter work{(kind || state || source || group) && " · " + rows.length + (rows.length === 1 ? " match" : " matches")}</summary>
      <div className="mt-3 flex flex-wrap gap-2">
        <button className="chip" aria-pressed={source === "Assigned"} onClick={() => set({ ...filters, source: source === "Assigned" ? "" : "Assigned", limit: 25 })}>Assigned</button>
        {select("kind", "types", all.map(w => w.kind))}
        {select("source", "sources", ["Assigned", "Independent"])}
        {select("group", "Classes", [...classes.keys()])}
        {select("state", "states", all.map(w => w.state))}
      </div>
    </details>}
    {ranges.isError && <ReadError what="Ranges" error={ranges.error} onRetry={() => ranges.refetch()} retrying={ranges.isFetching} />}
    {(sims.isPending || ranges.isPending) && <Loading what="practice and invitations" />}
    {rows.length > 0 ? <>
      <ul className="divide-y divide-line">{rows.slice(0, limit).map(w => <CurrentRow key={w.key} work={w} />)}</ul>
      {rows.length > limit && <Button variant="normal" onClick={() => set({ ...filters, limit: limit + 25 })}>Show more ({rows.length - limit})</Button>}
    </> : sims.isSuccess && ranges.isSuccess && <EmptyState small title={all.length ? "No matches" : "No current work"}>
      {all.length ? <button className="text-accent underline" onClick={() => set({ kind: "", state: "", source: "", group: "", limit: 25 })}>Clear filters</button> :
        <Link className="text-accent underline" to="/courses">Browse Courses</Link>}
    </EmptyState>}
  </>
}

function CurrentRow({ work: w }: { work: Work }) {
  const grant = w.grants[0]
  const total = w.next?.units ?? (grant?.kind === "course" ? grant.unitsTotal : undefined)
  const done = w.next?.unitsPassed ?? grant?.unitsPassed
  const tone = ["Failed", "Unavailable", "Missing Range"].includes(w.state) ? "bad" :
    w.state === "Ready" ? "ok" : w.state === "In progress" ? "info" : "dim"
  const image = w.course?.banner ? "/api/courses/" + w.course.id + "/files/banner.png" :
    "/art/banner-" + (w.run ? "network" : w.kind === "Exam" ? "blue" : w.kind === "CTF" ? "red" : "generic") + ".png"
  return <li className="relative flex items-start gap-3 py-4 [overflow-wrap:anywhere]">
    <img alt="" src={image} loading="lazy" className="mt-1 h-14 w-24 rounded-md object-cover object-right max-sm:hidden" />
    <div className="min-w-0 flex-1">
      <div className="flex flex-wrap items-center justify-between gap-1 text-small text-muted">
        <span>{w.kind}{w.run && ` · Run ${w.run.id} · ${until(w.run.startsAt)}`}{w.kind === "Exam" && ` · Sitting ${w.grants[0].id}`}{w.course?.version && ` · v${w.course.version}`}{w.independent && " · Independent"}</span>
        <Badge tone={tone}>{w.state}</Badge>
      </div>
      <Link className="font-display text-lead font-bold hover:text-accent hover:underline after:absolute after:inset-0" to={w.href}>{w.title}</Link>
      {w.next && <p className="text-ui text-accent">{w.next.title}</p>}
      {!!total && done !== undefined && <div className="mt-1 flex items-center gap-2 text-small">
        <progress className="prog max-w-32" value={done} max={total} aria-label="Required work completed" />
        {done} of {total} required
      </div>}
      {w.cards && <p>{w.cards.courseTitle} · {plural(w.cards.count, "card")}</p>}
      {w.range && <p className="text-small">Range {w.range.number || w.range.id} · {w.range.state}</p>}
      {w.grants.map(a => <p key={a.id} className="mt-1 text-small text-muted">
        {a.sources?.map(s => s.name || "Direct assignment").join(", ") || "Assigned"} · #{a.id} {windowText(a)}
      </p>)}
    </div>
  </li>
}
