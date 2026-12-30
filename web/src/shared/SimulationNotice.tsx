import { useEffect } from "react"
import { Link, useLocation } from "react-router"
import type { Simulation } from "@/api/types"
import { Button } from "@/components/ui"
import { ready, runHref, runState } from "@/lib/learning"
import { until } from "@/lib/format"
import { useLive } from "./live"

export const useSimulations = (enabled = true) => useLive<Simulation[]>(["my-simulations"], "/api/learn/simulations", { enabled })

export function SimulationNotice({ directory = false }: { directory?: boolean }) {
  const location = useLocation()
  const list = useSimulations()
  useEffect(() => {
    if (directory && list.isSuccess && /^#simulation-\d+$/.test(location.hash)) {
      document.getElementById(location.hash.slice(1))?.focus()
    }
  }, [directory, list.isSuccess, location.hash])
  if (!list.isSuccess) return null
  const sims = [...list.data].sort((a,b) => Number(b.state === "live") - Number(a.state === "live") || a.startsAt.localeCompare(b.startsAt) || a.id - b.id)
  if (!directory) {
    const live = sims.filter(s => s.state === "live")
    if (!live.length) return null
    const blocked = live.filter(s => !ready(s))
    const first = blocked[0]
    const here = location.pathname === "/"
    return <div className={here ? "grid gap-1" : "mb-3"} aria-live="polite">
      <Link className="w-fit font-semibold text-accent hover:underline" to="/simulations">{live.length} live · {live.length - blocked.length} ready · {blocked.length} need help</Link>
      {here && first && <p className="text-small [overflow-wrap:anywhere]"><Link className="font-semibold text-gold underline" to={`/simulations/${first.id}`}>{first.name} · {runState(first)}</Link> · Check with your instructor.</p>}
    </div>
  }
  if (!sims.length) return null
  return <section aria-label="Your Simulations" className="mb-4 grid gap-3" aria-live="polite">
    {(["Live","Upcoming","Cancelled"] as const).map(group=>{
      const rows=sims.filter(s=>(s.cancelled ? "Cancelled" : s.state==="live" ? "Live" : "Upcoming")===group)
      if(!rows.length) return null
      return <div key={group} className="grid gap-3">
      <h2 className="section-title">{group} · {rows.length}</h2>
      {rows.map(s => {      if (s.cancelled) return <p tabIndex={-1} key={s.id} id={`simulation-${s.id}`} className="rounded-md border border-line bg-panel p-3 [overflow-wrap:anywhere]">
        <b>Cancelled · {s.name}</b> <span className="text-small text-muted">Previously scheduled for {until(s.startsAt)}</span>
      </p>
      const live = s.state === "live"
      const seat = s.seats[0]
      const canJoin = ready(s)
      const href = runHref(s)
      return <article tabIndex={-1} key={s.id} id={`simulation-${s.id}`} className="panel flex scroll-mt-20 flex-wrap items-center gap-3 border-accent!">
        <div className="min-w-0 flex-1 basis-52 [overflow-wrap:anywhere]">
          <p className="text-small font-semibold text-accent">{live ? "Your Simulation has begun" : "Scheduled Simulation"} · {until(s.startsAt)} · Run {s.id}</p>
          <h2 className="mt-1 text-lead">{s.name}</h2>
          {!live && s.previousStart && <p className="text-small">Rescheduled from {until(s.previousStart)} to {until(s.startsAt)}.</p>}
          {directory && <p className="my-2 whitespace-pre-wrap">{s.description}</p>}
          {!live ? <p className="text-small text-muted">Your instructor will open access here. This Simulation is untimed.</p> : !canJoin &&
            <p className="text-small">{seat?.state === "failed" || !seat?.rangeId ? "Waiting for your instructor to prepare your Range." : "Preparing your Range. Join will appear here when it’s ready."}</p>}
        </div>
        {!canJoin && <Link className="text-accent underline" to={href}>View briefing</Link>}
        {canJoin && <Button asChild variant={sims.length > 1 ? "normal" : "primary"}><Link to={href}>Join Simulation</Link></Button>}
      </article>
    })}</div>})}
  </section>
}
