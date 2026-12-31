import { CircleCheck, CircleDashed, ChevronDown } from "lucide-react"
import { useDeferredValue } from "react"
import { Link, useLocation } from "react-router"
import type { LearningHistory, LearningResult } from "@/api/types"
import { Button, EmptyState, Loading, ReadError } from "@/components/ui"
import { resultDate } from "@/lib/learning"
import { useLive } from "@/shared/live"
import { useKept } from "@/shared/place"
import { SearchBox } from "@/shared/SearchBox"

const kinds: Record<string, string> = {
  course: "Course", ctf: "CTF", exam: "Exam", campaign: "Campaign receipt", quiz: "Quiz",
  portfolio: "Campaign submission", simulation: "Simulation", attempt: "Range Attempt",
}
export const outcomes: Record<string, string> = {
  pending: "Pending", returned: "Returned · no score", technical: "Technical issue · incomplete comparison",
  unavailable: "Evidence unavailable", ungraded: "Ungraded", unsuccessful: "Not passed", failed: "Not passed",
  passed: "Passed", completed: "Completed", graded: "Graded",
}
const size = 5

export function Results() {
  const params = new URLSearchParams(useLocation().search)
  const [filters, set] = useKept("results", { only: params.get("only") ?? "", earned: params.get("earned") === "true", search: "", offset: 0 })
  const [open, expand] = useKept("evidence", params.get("record") ?? "")
  const query = useDeferredValue(new URLSearchParams({ ...filters, earned: String(filters.earned), offset: String(filters.offset), limit: String(size) }).toString())
  const list = useLive<LearningHistory>(["history", query], "/api/learn/history/page?" + query)
  const change = (values: Partial<typeof filters>) => { set({ ...filters, offset: 0, ...values }); expand("") }
  const page = list.isSuccess ? list.data : undefined
  return <>
    {(page?.total || filters.only || filters.search || filters.earned || list.isPending) ? <div className="mb-3 flex flex-wrap items-center gap-2">
      <select className="input w-auto max-w-full" aria-label="Activity type" value={filters.only} onChange={e => change({ only: e.target.value })}>
        <option value="">All activities</option>
        {Object.entries(kinds).map(([k,v]) => <option key={k} value={k}>{v}</option>)}
      </select>
      <button className="chip" aria-pressed={filters.earned} onClick={() => change({ earned: !filters.earned })}>Earned milestones</button>
      <SearchBox className="min-w-0 max-w-full sm:ml-auto" label="Search results" value={filters.search} onChange={search => change({ search })} />
    </div> : null}
    {list.isPending && <Loading what="results" />}
    {list.isError && <ReadError what="Results" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} />}
    {page && <>
      {!page.items.length && <EmptyState small title={page.total ? "No matching results" : "No results yet"}>
        {page.total ? <button className="underline" onClick={() => change({ only: "", earned: false, search: "" })}>Clear filters</button> :
          <>Finish a Course or submit an activity to see your score, feedback and earned XP here.</>}
      </EmptyState>}
      <ul className="divide-y divide-line">{page.items.map(x => <li key={x.key} className="[overflow-wrap:anywhere]">
        <button className="record-row group" aria-expanded={open === x.key} onClick={() => expand(open === x.key ? "" : x.key)}>
          {x.outcome === "passed" || x.outcome === "completed" ?
            <CircleCheck className="text-green" aria-hidden /> : <CircleDashed className="text-violet" aria-hidden />}
          <span className="min-w-0">
            <span className="block text-small text-muted">{kinds[x.kind]} · {x.kind === "simulation" && "Scheduled "}{resultDate(x.at)}{x.version && ` · v${x.version}`}</span>
            <strong className="font-display text-lead group-hover:text-accent">{x.title}</strong>
          </span>
          <span className="record-score">{outcomes[x.outcome] ?? x.outcome}{!!x.total && ` · ${x.points}/${x.total}`}{x.grade !== undefined && ` · ${x.grade}%`}
            {!!x.xp && <span className="text-gold"> +{x.xp} XP</span>}</span>
          <ChevronDown aria-hidden className="size-4 text-muted group-aria-expanded:rotate-180" />
        </button>
        {open === x.key && <Evidence record={x.key} />}
      </li>)}</ul>
      {(page.found > size || filters.offset > 0) && <div className="mt-4 flex items-center justify-between">
        <Button variant="normal" disabled={!filters.offset} onClick={() => change({ offset: filters.offset - size })}>Previous</Button>
        <span>{filters.offset + 1}–{filters.offset + page.items.length} of {page.found}</span>
        <Button variant="normal" disabled={filters.offset + size >= page.found} onClick={() => change({ offset: filters.offset + size })}>Next</Button>
      </div>}
    </>}
  </>
}

function Evidence({ record }: { record: string }) {
  const detail = useLive<LearningHistory>(["history", record], "/api/learn/history/page?record=" + encodeURIComponent(record))
  if (detail.isPending) return <Loading what="evidence" />
  if (detail.isError) return <ReadError what="This record" error={detail.error} onRetry={() => detail.refetch()} retrying={detail.isFetching} />
  const x: LearningResult = detail.data.items[0]
  return <div className="mb-3 grid gap-2 rounded-md bg-control p-3 text-ui">
    <p className="text-muted">Record {x.key}{x.release && ` · Release #${x.release}`}{x.activity && ` · ${x.kind === "simulation" || x.kind === "attempt" ? "Run" : "Assignment"} #${x.activity}`}</p>
    {x.attempt && <p>Attempt #{x.attempt}{x.counted && ` · Counted ${x.activity && (x.kind==="simulation" || x.kind==="attempt") ? "attempt" : "pass"} #${x.counted}`}{x.latest && ` · Latest #${x.latest}`}</p>}
    {x.activity && (x.kind==="simulation" || x.kind==="attempt") && <Link className="text-accent underline" to={"/simulations/"+x.activity}>Open Simulation</Link>}
    {x.kind === "campaign" && <p>{x.versions?.map((v,i) => `Course ${i+1} · ${v ? "v"+v : "version unavailable"}`).join(", ") || "Course versions unavailable"}</p>}
    {x.feedback && <p className="whitespace-pre-wrap">{x.feedback}</p>}
    {x.kind === "portfolio" && <Link className="text-accent underline" to={`/campaigns/${x.activity}#campaign-assessment`}>Released grade</Link>}
  </div>
}
