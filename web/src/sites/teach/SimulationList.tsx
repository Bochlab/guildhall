import { ArrowRight, CalendarClock, CalendarDays, Radio, UserX, Users } from "lucide-react"
import { useEffect } from "react"
import { Link, useNavigationType, useSearchParams } from "react-router"
import type { Page, SimulationRow } from "@/api/types"
import { Avatar, Badge, Bar, EmptyState, Loading, nameOf, ReadError } from "@/components/ui"
import { plural } from "@/lib/course"
import { inDays, isoDay, minute } from "@/lib/format"
import { CARDS, Hero, runArt } from "@/shared/Art"
import { Listing, paged } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { usePage } from "@/shared/page"
import { useOpened } from "@/shared/place"

export const base = "/api/teach/simulations"
export const directory = "/teach/simulations"
export const labels: Record<string, string> = { scheduled: "Scheduled", preparing: "Preparing", live: "Live", ended: "Ended" }
const KIND: Record<string, string> = { ctf: "CTF", course: "Lab" }
const groups = ["live", "upcoming", "history"]
const filters: Record<string, string> = { live: "Live", upcoming: "Upcoming", history: "History", attention: "Needs attention" }

/** What a run asks of whoever runs it, and how far its machines are. */
function told(run: SimulationRow) {
  const { state, participants, ready, nobody } = run, ended = state === "ended"
  const issues = run.issues - Number(!!nobody) // that nobody is left says itself
  const action = nobody && !ended ? "Name somebody" : ended ? issues ? "Track cleanup" : run.cancelled ? "View cancellation" : "View results" : issues ? "Review seats" :
    state === "scheduled" ? "Review setup" : state === "preparing" && ready === participants ? "Review release" : "Open roster"
  return { ended, issues, action }
}

const State = ({ run }: { run: SimulationRow }) => <Badge tone={run.state === "live" ? "ok" : run.state === "preparing" ? "warn" : "dim"}>{run.cancelled ? "Cancelled" : labels[run.state]}</Badge>
const Issues = ({ run }: { run: SimulationRow }) => {
  const { ended, issues } = told(run)
  return <>
    {run.nobody && <Badge tone="warn"><UserX aria-hidden /> Nobody to run it</Badge>}
    {issues > 0 && <Badge tone="warn">{issues} {ended ? "pending removal" : issues === 1 ? "needs attention" : "need attention"}</Badge>}
  </>
}
const Leads = ({ run: { lead }, size = 20 }: { run: SimulationRow; size?: number }) => lead && <span className="flex items-center gap-1.5"><Avatar email={lead.email} avatar={lead.avatar} size={size} /><span title={lead.email}>{nameOf(lead.email, lead.name)} leads</span></span>

type Shown = { run: SimulationRow; only?: string; selected?: boolean }
const opens = ({ run, only, selected }: Shown) => ({ "aria-current": selected || undefined, to: directory + "?id=" + run.id + (only ? "&only=" + only : "") })

/** One run in a line: on Home, and what is over. */
function Row(x: Shown) {
  const { run } = x, { ended, issues, action } = told(run)
  return <li>
    <Link className={`way ${x.selected ? "main" : ""}`} {...opens(x)}>
      <img src={runArt(run)} alt="" className="h-12 w-20 flex-none rounded-sm object-cover object-right [image-rendering:pixelated] max-sm:hidden" />
      <span className="grid min-w-0 flex-1 basis-56 gap-1">
        <span className="flex flex-wrap items-center gap-2"><State run={run} /><b className="text-lead [overflow-wrap:anywhere]">{run.name}</b></span>
        <span className="flex flex-wrap items-center gap-x-2 text-small text-muted">
          <CalendarDays size={15} aria-hidden />{minute(run.startsAt)}
          <Users size={15} aria-hidden />{plural(run.participants, "participant")}
          <Leads run={run} />
        </span>
      </span>
      <span className="acts">
        <Issues run={run} />
        {!issues && !ended && run.state !== "scheduled" && <span className="text-small">{run.ready} ready</span>}
        <b className="flex items-center gap-2 text-green">{action}<ArrowRight size={17} aria-hidden /></b>
      </span>
    </Link>
  </li>
}

const Ready = ({ run }: { run: SimulationRow }) => <span className="grid gap-1.5 text-small">
  {run.state !== "scheduled" && <Bar label={`Machines ready for ${run.name}`} value={run.ready} max={run.participants} />}
  <span className="flex items-center gap-1.5 text-muted"><Users size={15} aria-hidden />{run.state === "scheduled" ? plural(run.participants, "participant") : `${run.ready} of ${run.participants} ready`}</span>
</span>

/** One that is on now: as large as in Learn, since somebody works in it. */
function Live(x: Shown) {
  const { run } = x, { issues, action } = told(run)
  return <li className="flex">
    <Link className="group w-full rounded-md" {...opens(x)}>
      <Hero src={runArt(run)} className={`h-full group-hover:border-accent! ${issues || run.nobody ? "border-gold!" : x.selected ? "border-accent!" : ""}`}>
        <span className="flex flex-wrap items-center gap-2"><State run={run} /><Issues run={run} /><span className="text-small text-muted">{KIND[run.style] ?? "Practice"}, since {minute(run.startsAt)}</span></span>
        <b className="name text-title!">{run.name}</b>
        <span className="max-w-sm"><Ready run={run} /></span>
        <span className="text-small text-muted"><Leads run={run} size={24} /></span>
        <b className="flex items-center gap-2 text-green">{action}<ArrowRight size={17} aria-hidden /></b>
      </Hero>
    </Link>
  </li>
}

/** One that is planned or being prepared: its picture, when, who, and how many machines are ready. */
function Upcoming(x: Shown) {
  const { run } = x, { issues, action } = told(run)
  return <li className="flex">
    <Link className={`bp ${issues || run.nobody ? "waits" : ""} ${x.selected ? "on" : ""}`} {...opens(x)}>
      <div className={`art flex-none hue-${run.style === "ctf" ? "hot" : "blue"}`}><img src={runArt(run)} alt="" /><span className="cat">{KIND[run.style] ?? "Practice"}</span></div>
      <span className="flex flex-1 flex-col gap-2.5 px-3.5 pt-3 pb-3.5 [overflow-wrap:anywhere]">
        <span className="flex flex-wrap items-center gap-2"><State run={run} /><Issues run={run} /></span>
        <b className="name">{run.name}</b>
        <span className="flex flex-wrap items-center gap-2 text-small"><CalendarClock className="size-4 text-accent" aria-hidden /><b>{minute(run.startsAt)}</b><span className="text-muted">{Date.parse(run.startsAt) < Date.now() ? "start time is over" : inDays(isoDay(run.startsAt), isoDay(new Date()))}</span></span>
        <Ready run={run} />
        <span className="mt-auto flex flex-wrap items-center justify-between gap-2 border-t border-line pt-2.5 text-small text-muted">
          <span className="min-w-0"><Leads run={run} size={24} /></span>
          <b className="flex items-center gap-2 text-green">{action}<ArrowRight size={17} aria-hidden /></b>
        </span>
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
    const row = selected ? document.querySelector<HTMLElement>("main li > a[aria-current]") : back && opened()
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
      return rows.length > 0 && <section key={group} className="mb-6">
        <h2 className="section-title mb-3">{filters[group]}</h2>
        {group === "history" ? <ul className="rows">{rows.map(run => <Row key={run.id} run={run} only={only} selected={selected === run.id} />)}</ul>
          : group === "live" ? <ul className="grid grid-cols-[repeat(auto-fit,minmax(min(30rem,100%),1fr))] gap-4">{rows.map(run => <Live key={run.id} run={run} only={only} selected={selected === run.id} />)}</ul>
          : <ul className={CARDS}>{rows.map(run => <Upcoming key={run.id} run={run} only={only} selected={selected === run.id} />)}</ul>}
      </section>
    })}
  </Listing>
}
