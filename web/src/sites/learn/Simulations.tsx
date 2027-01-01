import { ArrowRight, CalendarClock, CircleCheck, Hammer, Pause, Server, TriangleAlert } from "lucide-react"
import { useEffect } from "react"
import { Link, useLocation } from "react-router"
import type { LearningHistory, LearningResult, Simulation } from "@/api/types"
import { Badge, Bar, Button, EmptyState, Loading, Note, PageHeader, ReadError, type Tone } from "@/components/ui"
import { inDays, isoDay, minute } from "@/lib/format"
import { paused, ready, runHref } from "@/lib/learning"
import { CARDS, Hero, runArt } from "@/shared/Art"
import { useLive } from "@/shared/live"
import { FaceOf } from "@/shared/Picker"
import { useSimulations } from "@/shared/SimulationNotice"
import { outcomes } from "./Results"

const KIND: Record<string, string> = { ctf: "CTF", course: "Lab" }
const kind = (s: { style?: string }) => KIND[s.style ?? ""] ?? "Practice"
const long = (s: Simulation) => (s.minutes ? `About ${s.minutes} min` : "Untimed")

/** The Simulations somebody is invited to: the one to join now on top, then what is coming, and what is over. */
export function Simulations() {
  const list = useSimulations()
  const { hash } = useLocation()
  useEffect(() => {
    if (list.isSuccess && /^#simulation-\d+$/.test(hash)) document.getElementById(hash.slice(1))?.focus()
  }, [list.isSuccess, hash])
  const soonest = (a: Simulation, b: Simulation) => a.startsAt.localeCompare(b.startsAt) || a.id - b.id
  const all = list.data ?? []
  const live = all.filter((s) => s.state === "live" && !s.cancelled).sort((a, b) => Number(ready(b)) - Number(ready(a)) || soonest(a, b))
  const coming = all.filter((s) => s.state !== "live" && !s.cancelled).sort(soonest)
  const cancelled = all.filter((s) => s.cancelled).sort(soonest)
  const first = live.find(ready)
  return (
    <>
      <PageHeader title="Simulations" line="Sessions your instructor plans and leads, on machines of your own." />
      {list.isPending && <Loading what="your invitations" />}
      {list.isError && <ReadError what="Simulations" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
        {list.isSuccess && all.length === 0 && (
          <EmptyState art="/art/empty-ranges.png" title="No invitations yet" action={<Button asChild variant="normal"><Link to="/courses">Open Courses</Link></Button>}>
            <p>In a Simulation your instructor gives you a task and machines of your own, at a set time, and helps while you work.</p>
            <p className="mt-2">They choose who takes part. An invitation shows here and in your calendar.</p>
          </EmptyState>
        )}
        {live.length > 0 && <section aria-label="Live now" aria-live="polite" className="grid gap-4">{live.map((s) => <Live key={s.id} s={s} main={s === first} />)}</section>}
        {coming.length > 0 && (
          <section aria-labelledby="coming" className="min-w-0">
            <h2 id="coming" className="section-title mb-3">Coming up <span className="count">{coming.length}</span></h2>
            <ul className={CARDS}>{coming.map((s) => <Coming key={s.id} s={s} />)}</ul>
          </section>
        )}
        {cancelled.length > 0 && (
          <section aria-labelledby="cancelled" className="min-w-0">
            <h2 id="cancelled" className="section-title mb-3">Cancelled</h2>
            <ul className="rows">{cancelled.map((s) => (
              <li key={s.id} id={`simulation-${s.id}`} tabIndex={-1} className="way scroll-mt-20">
                <img src={runArt(s)} alt="" className="h-12 w-20 flex-none rounded-sm object-cover object-right opacity-60 [image-rendering:pixelated]" />
                <span className="min-w-0 flex-[1_1_12rem] [overflow-wrap:anywhere]"><b className="name">{s.name}</b><span className="block text-small text-muted">Was planned for {minute(s.startsAt)}. There is nothing to do.</span></span>
                <Badge tone="dim">Cancelled</Badge>
              </li>
            ))}</ul>
          </section>
        )}
        <Past quiet={all.length === 0} />
      </div>
    </>
  )
}

/** One that is on now, with the one thing to press. */
function Live({ s, main }: { s: Simulation; main: boolean }) {
  const seat = s.seats[0], can = ready(s), held = paused(s)
  return (
    <article id={`simulation-${s.id}`} tabIndex={-1} aria-label={s.name} className="scroll-mt-20">
      <Hero src={runArt(s)} className={can ? "border-accent!" : ""}>
        <div className="flex flex-wrap items-center gap-2"><Badge tone="ok">Live</Badge><span className="text-small text-muted">{kind(s)} · {long(s)}{Date.parse(s.startsAt) < Date.now() && ` · since ${minute(s.startsAt)}`}</span></div>
        <h2 className="name text-title!">{s.name}</h2>
        <p className="line-clamp-3 max-w-prose whitespace-pre-wrap">{s.description}</p>
        {s.lead && <FaceOf p={s.lead} line="Leads it" />}
        {!!seat?.total && <div className="grid max-w-xs gap-1 text-small"><Bar label={`Your best in ${s.name}`} value={seat.points ?? 0} max={seat.total} /><span className="text-muted">Best so far: {seat.points} of {seat.total} points</span></div>}
        {held ? <Note tone="warn">Your place is paused. Your instructor can open it again, and your results stay.</Note> :
          !can && <Note tone="warn">{seat?.state === "failed" || !seat?.rangeId ? "Your machines are not there yet. Your instructor sees that and has to prepare them." : "Your machines are being prepared. Join shows here once they are ready."}</Note>}
        <div className="flex flex-wrap items-center gap-3">
          <Button asChild variant={can && main ? "primary" : "normal"}><Link to={runHref(s)}>{can ? "Join Simulation" : held ? "Open" : "View briefing"}<ArrowRight aria-hidden /></Link></Button>
        </div>
      </Hero>
    </article>
  )
}

const MACHINES: Record<string, [typeof Server, string, string]> = {
  ready: [CircleCheck, "Your machines are ready", "text-green"], preparing: [Hammer, "Your machines are being prepared", "text-gold"],
  failed: [TriangleAlert, "Your instructor is looking after your machines", "text-gold"],
}

/** One that is planned: when, how long until then, who leads it, and how far the machines are. */
function Coming({ s }: { s: Simulation }) {
  const [Icon, says, color] = paused(s) ? [Pause, "Your place is paused for now", "text-gold"] as const : MACHINES[s.seats[0]?.readiness ?? ""] ?? [Server, "Your machines are prepared before the start", "text-muted"]
  const late = Date.parse(s.startsAt) < Date.now()
  return (
    <li id={`simulation-${s.id}`} tabIndex={-1} className="flex scroll-mt-20">
      <article className="bp">
        <div className="art hue-blue"><img src={runArt(s)} alt="" /><span className="cat">{kind(s)}</span></div>
        <div className="flex flex-1 flex-col gap-2.5 px-3.5 pt-3 pb-3.5 [overflow-wrap:anywhere]">
          <h3 className="name">{s.name}</h3>
          <p className="flex flex-wrap items-center gap-2"><CalendarClock className="size-4 text-accent" aria-hidden /><b>{minute(s.startsAt)}</b><Badge tone={late ? "warn" : "info"}>{late ? "Starts soon" : inDays(isoDay(s.startsAt), isoDay(new Date()))}</Badge></p>
          {s.previousStart && <p className="text-small text-gold">Moved from {minute(s.previousStart)}</p>}
          {s.lead ? <FaceOf p={s.lead} line={`Leads it · ${long(s)}`} /> : <p className="text-small text-muted">{long(s)}</p>}
          <p className={`flex items-center gap-2 text-small ${color}`}><Icon className="size-4 flex-none" aria-hidden />{says}</p>
          <Button asChild variant="normal" size="sm" className="mt-auto w-fit"><Link to={runHref(s)}>View briefing<span className="sr-only"> of {s.name}</span></Link></Button>
        </div>
      </article>
    </li>
  )
}

const TONE: Record<string, Tone> = { passed: "ok", completed: "ok", graded: "ok", unsuccessful: "bad", failed: "bad", pending: "warn" }

/** What is over, with how it went. quiet: nothing else is on the page, so without results it says nothing. */
function Past({ quiet }: { quiet: boolean }) {
  const list = useLive<LearningHistory>(["history", "recent-runs"], "/api/learn/history/page?only=simulation&limit=6")
  const items = list.data?.items ?? []
  if (list.isSuccess && !items.length && quiet) return null
  return (
    <section aria-labelledby="past" className="min-w-0">
      <h2 id="past" className="section-title mb-3">Past Simulations</h2>
      {list.isPending && <Loading what="results" />}
      {list.isError && <ReadError what="Results" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} />}
      {list.isSuccess && !items.length && <EmptyState small title="No results yet">They show here once a Simulation is over.</EmptyState>}
      {items.length > 0 && <ul className={CARDS}>{items.map((x) => <PastRun key={x.key} x={x} />)}</ul>}
      {(list.data?.total ?? 0) > items.length && <Link to="/learning/results?only=simulation" className="mt-3 inline-block text-small font-semibold text-accent hover:underline">All {list.data!.total} results</Link>}
    </section>
  )
}

function PastRun({ x }: { x: LearningResult }) {
  return (
    <li className="flex">
      <article className="bp">
        <div className="art small hue-blue"><img src={runArt(x)} alt="" /><span className="cat">{kind(x)}</span></div>
        <div className="flex flex-1 flex-col gap-2 p-3.5 [overflow-wrap:anywhere]">
          <span className="flex flex-wrap items-start justify-between gap-2"><h3 className="name"><Link className="opens" to={"/simulations/" + x.activity}>{x.title}</Link></h3>
            <Badge tone={TONE[x.outcome] ?? "dim"}>{outcomes[x.outcome] ?? x.outcome}</Badge></span>
          <span className="text-small text-muted">{minute(x.at)}</span>
          {x.feedback && <span className="line-clamp-2 border-l-2 border-line pl-2.5 text-small text-muted">{x.feedback}</span>}
          {!!x.total && <span className="mt-auto grid gap-1 text-small"><Bar label={`Result of ${x.title}`} value={x.points} max={x.total} /><span className="text-muted">{x.points} of {x.total} points</span></span>}
        </div>
      </article>
    </li>
  )
}
