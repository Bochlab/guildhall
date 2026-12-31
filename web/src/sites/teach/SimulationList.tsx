import { ArrowRight, CalendarDays, Radio, UserX, Users } from "lucide-react"
import { useEffect } from "react"
import { Link, useNavigationType, useSearchParams } from "react-router"
import type { Page, SimulationRow } from "@/api/types"
import { Avatar, Badge, EmptyState, Loading, nameOf, ReadError } from "@/components/ui"
import { minute } from "@/lib/format"
import { Listing, paged } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { usePage } from "@/shared/page"
import { useOpened } from "@/shared/place"

export const base = "/api/teach/simulations"
export const directory = "/teach/simulations"
export const labels: Record<string, string> = { scheduled: "Scheduled", preparing: "Preparing", live: "Live", ended: "Ended" }
const groups = ["live", "upcoming", "history"]
const filters: Record<string, string> = { live: "Live", upcoming: "Upcoming", history: "History", attention: "Needs attention" }

function Row({ run, only = "", selected = false }: { run: SimulationRow; only?: string; selected?: boolean }) {
  const { id, name, state, startsAt, participants, ready, lead, nobody } = run
  const issues = run.issues - Number(!!nobody) // that nobody is left says itself
  const ended = state === "ended"
  const action = nobody && !ended ? "Name somebody" : ended ? issues ? "Track cleanup" : run.cancelled ? "View cancellation" : "View results" : issues ? "Review seats" :
    state === "scheduled" ? "Review setup" : state === "preparing" && ready === participants ? "Review release" : "Open roster"
  return <li>
    <Link className={`way ${selected ? "main" : ""}`} aria-current={selected || undefined} to={directory + "?id=" + id + (only ? "&only=" + only : "")}>
      <span className="grid min-w-0 flex-1 basis-56 gap-1">
        <span className="flex flex-wrap items-center gap-2">
          <Badge tone={state === "live" ? "ok" : state === "preparing" ? "warn" : "dim"}>{run.cancelled ? "Cancelled" : labels[state]}</Badge>
          <b className="text-lead [overflow-wrap:anywhere]">{name}</b>
        </span>
        <span className="flex flex-wrap items-center gap-x-2 text-small text-muted">
          <CalendarDays size={15} aria-hidden />{minute(startsAt)}
          <Users size={15} aria-hidden />{participants} participant{participants !== 1 && "s"}
          {lead && <span className="flex items-center gap-1.5"><Avatar email={lead.email} avatar={lead.avatar} size={20} /><span title={lead.email}>{nameOf(lead.email, lead.name)} leads</span></span>}
        </span>
      </span>
      <span className="acts">
        {nobody && <Badge tone="warn"><UserX aria-hidden /> Nobody to run it</Badge>}
        {issues > 0 ? <Badge tone="warn">{issues} {ended ? "pending removal" : issues === 1 ? "needs attention" : "need attention"}</Badge> :
          state !== "scheduled" && !ended && <span className="text-small">{ready} ready</span>}
        <b className="flex items-center gap-2 text-green">{action}<ArrowRight size={17} aria-hidden /></b>
      </span>
    </Link>
  </li>
}

export function SimulationOverview() {
  const list = useLive<Page<SimulationRow>>(["simulations", "home"], base + "/page?only=home&limit=3")
  if (list.isError) return <ReadError what="Simulations" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} />
  if (list.isPending) return <Loading what="Simulations" />
  const { items, counts } = list.data
  return <section className="mb-5" aria-label="Simulations">
    <div className="mb-2 flex flex-wrap items-center gap-3">
      <h2 className="section-title"><Radio size={20} className="text-green" aria-hidden />Simulations</h2>
      {counts.attention > 0 && <Link className="text-small font-semibold text-gold underline" to={directory + "?only=attention"}>Needs attention ({counts.attention})</Link>}
      <Link className="ml-auto text-small font-semibold text-accent hover:underline" to={directory}>All Simulations</Link>
    </div>
    {items.length ? <ul className="rows">{items.map(run => <Row key={run.id} run={run} />)}</ul> :
      <p className="text-small text-muted">No live or upcoming runs. <Link className="text-accent underline" to={directory + "?scenario="}>Schedule a Simulation</Link></p>}
  </section>
}

export function SimulationList() {
  const [params] = useSearchParams()
  const only = params.get("only") ?? ""
  const selected = Number(params.get("selected"))
  const page = usePage<SimulationRow>("simulations", base + "/page", { only })
  const { items = [], counts = {} } = page.data ?? {}
  const opened = useOpened()
  const back = useNavigationType() === "POP"
  useEffect(() => {
    if (!page.list.isSuccess || document.activeElement !== document.body) return
    const row = selected ? document.querySelector<HTMLElement>("main .way[aria-current]") : back && opened()
    if (row) row.focus()
    else if (selected) document.querySelector<HTMLElement>("main .chip[aria-current]")?.focus()
  }, [back, opened, page.list.isSuccess, selected])
  return <Listing what="Simulations" {...paged(page)} empty={<EmptyState art="/art/empty-blueprints.png" title="No Simulations yet">
    <p>A Simulation gives chosen people a task and machines of their own at a set time, while you watch and help.</p>
    <p className="mt-2">It starts from a Scenario of the Forge. Nothing deploys until you say so.</p></EmptyState>}
    filters={<div className="flex flex-wrap gap-2">
      {Object.entries(filters).map(([key, label]) => <Link key={key} className="chip" aria-current={only === key ? "page" : undefined} to={only === key ? directory : "?only=" + key}>
        {label} ({counts[key] ?? 0})
      </Link>)}
    </div>}
    none={<EmptyState small title="No matching Simulations" action={<Link className="text-accent underline" to={directory} onClick={() => page.setSearch("")}>Show all Simulations</Link>} />}>
    {groups.map(group => {
      const rows = items.filter(r => (r.state === "ended" ? "history" : r.state === "live" ? "live" : "upcoming") === group)
      return rows.length > 0 && <section key={group} className="mb-5">
        <h2 className="section-title mb-2">{filters[group]}</h2>
        <ul className="rows">{rows.map(run => <Row key={run.id} run={run} only={only} selected={selected === run.id} />)}</ul>
      </section>
    })}
  </Listing>
}
