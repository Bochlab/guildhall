import { Link } from "react-router"
import type { Home, Range } from "@/api/types"
import { Badge, Button, EmptyState, Loading, ReadError } from "@/components/ui"
import { plural } from "@/lib/course"
import { until, windowText } from "@/lib/format"
import { currentWork, type Work } from "@/lib/learning"
import { useLive } from "@/shared/live"
import { useKept } from "@/shared/place"
import { useSimulations } from "@/shared/SimulationNotice"

export function Current({ home }: { home: Home }) {
  const sims = useSimulations()
  const ranges = useLive<Range[]>(["ranges"], "/api/ranges")
  const all = currentWork(home, sims.isSuccess ? sims.data : [], ranges.isSuccess ? ranges.data : [])
  const [filters, set] = useKept("current", { kind: "", state: "", source: "", group: "", limit: 25 })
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
    <div className="mb-4 flex flex-wrap gap-2">
      <button className="chip" aria-pressed={source === "Assigned"} onClick={() => set({ ...filters, source: source === "Assigned" ? "" : "Assigned", limit: 25 })}>Assigned</button>
      {select("kind", "types", all.map(w => w.kind))}
      {select("source", "sources", ["Assigned", "Independent"])}
      {select("group", "Classes", [...classes.keys()])}
      {select("state", "states", all.map(w => w.state))}
    </div>
    {sims.isError && <ReadError what="Simulations" error={sims.error} onRetry={() => sims.refetch()} retrying={sims.isFetching} />}
    {ranges.isError && <ReadError what="Ranges" error={ranges.error} onRetry={() => ranges.refetch()} retrying={ranges.isFetching} />}
    {(sims.isPending || ranges.isPending) && <Loading what="practice and invitations" />}
    {rows.length > 0 ? <>
      <h2 className="section-title mb-3">Current ({rows.length})</h2>
      <ul className="rows">{rows.slice(0, limit).map(w => <CurrentRow key={w.key} work={w} />)}</ul>
      {rows.length > limit && <Button variant="normal" onClick={() => set({ ...filters, limit: limit + 25 })}>Show more</Button>}
    </> : sims.isSuccess && ranges.isSuccess && <EmptyState small title={all.length ? "No matches" : "No current work"}>
      {all.length ? <button className="text-accent underline" onClick={() => set({ kind: "", state: "", source: "", group: "", limit: 25 })}>Clear filters</button> :
        <Link className="text-accent underline" to="/courses">Browse Courses</Link>}
    </EmptyState>}
  </>
}

function CurrentRow({ work: w }: { work: Work }) {
  return <li className="way flex-wrap [overflow-wrap:anywhere]">
    <div className="min-w-0 flex-1 basis-64">
      <p className="text-small text-muted">{w.kind}{w.run && ` · Run ${w.run.id} · ${until(w.run.startsAt)}`}{w.kind === "Exam" && ` · Sitting ${w.grants[0].id}`}{w.course?.version && ` · v${w.course.version}`}{w.independent && " · Independent"}</p>
      <Link className="font-display text-read font-bold text-accent hover:underline" to={w.href}>{w.title}{w.next && ` · ${w.next.title}`}</Link>
      {w.cards && <p>{w.cards.courseTitle} · {plural(w.cards.count, "card")}</p>}
      {w.range && <p className="text-small">Range {w.range.number || w.range.id} · {w.range.state}</p>}
      {w.grants.map(a => <p key={a.id} className="text-small text-muted">
        {a.sources?.map(s => s.name || "Direct assignment").join(", ") || "Assigned"} · #{a.id} {windowText(a)}
      </p>)}
    </div>
    <Badge tone="dim">{w.state}</Badge>
  </li>
}
