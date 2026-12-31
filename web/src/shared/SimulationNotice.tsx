import { Link, useLocation } from "react-router"
import type { Simulation } from "@/api/types"
import { paused, ready, runState } from "@/lib/learning"
import { useLive } from "./live"

export const useSimulations = (enabled = true) => useLive<Simulation[]>(["my-simulations"], "/api/learn/simulations", { enabled })

/** What is live now, on every page of Learn and the Arena but their own. */
export function SimulationNotice() {
  const location = useLocation()
  const list = useSimulations()
  const live = (list.data ?? []).filter(s => s.state === "live" && !s.cancelled).sort((a,b) => a.startsAt.localeCompare(b.startsAt) || a.id - b.id)
  if (!list.isSuccess || !live.length) return null
  const able = live.filter(ready).length
  const held = live.filter(paused).length
  const blocked = live.filter(s => !ready(s))
  const first = blocked[0]
  const here = location.pathname === "/"
  return <div className={here ? "grid gap-1" : "mb-3"} aria-live="polite">
    <Link className="w-fit font-semibold text-accent hover:underline" to="/simulations">{live.length} live · {able} ready · {blocked.length - held} need help{held > 0 && ` · ${held} paused`}</Link>
    {here && first && <p className="text-small [overflow-wrap:anywhere]"><Link className="font-semibold text-gold underline" to={`/simulations/${first.id}`}>{first.name} · {runState(first)}</Link> · Check with your instructor.</p>}
  </div>
}
