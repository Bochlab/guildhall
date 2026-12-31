import { useQuery } from "@tanstack/react-query"
import { Plus } from "lucide-react"
import { useEffect } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Scenario, Simulation } from "@/api/types"
import { Button, EmptyState, Loading, PageHeader, ReadError } from "@/components/ui"
import { mayEnter } from "@/lib/sites"
import { useLive } from "@/shared/live"
import { useReturn } from "@/shared/place"
import { useMe } from "@/shared/me"
import { Schedule } from "./ScheduleSimulation"
import { base, directory, SimulationList } from "./SimulationList"
import { Run } from "./SimulationRun"

export function Simulations() {
  const [params, go] = useSearchParams()
  const making = params.has("scenario")
  const id = Number(params.get("id"))
  const detail = !making && params.has("id")
  const me = useMe()
  const list = useLive<Simulation[]>(["simulations", id], base + "/" + id, { enabled: detail && id > 0 })
  const catalog = useQuery({ queryKey: ["scenarios", "teach"], queryFn: () => api<Scenario[]>("/api/teach/scenarios"), enabled: making || detail })
  const sim = list.data?.[0]
  const only = params.get("only")
  const goBack = useReturn()
  useEffect(() => {
    if (!sim?.id || document.activeElement !== document.body) return
    const title = document.querySelector<HTMLElement>("main h1")
    if (title) { title.tabIndex = -1; title.focus() }
  }, [sim?.id])
  const back = directory + "?selected=" + id + (only ? "&only=" + encodeURIComponent(only) : "")
  if (!making && !detail) return <>
    <PageHeader title="Simulations" line="Open a roster to check readiness, release Ranges or follow cleanup.">
      <Button onClick={() => go({ scenario: "" })}><Plus aria-hidden />New Simulation</Button>
    </PageHeader>
    <SimulationList />
  </>
  return <>
    {detail && <div className="mb-3 flex flex-wrap items-center gap-3">
      <Link className="text-small font-semibold text-accent hover:underline" to={back} onClick={e => goBack(e, directory + (only ? "?only=" + only : ""))}><span aria-hidden>← </span>{only === "attention" ? "Needs attention" : "Simulations"}</Link>
      <select aria-label="Simulation list" className="input min-w-0 flex-1 lg:hidden" value="" onChange={e => go(e.target.value)}>
        <option value="">{sim?.name ?? "Simulations"}</option>
        <option value={directory}>All Simulations</option>
        <option value="?only=live">Live Simulations</option><option value="?only=upcoming">Upcoming Simulations</option>
        <option value="?only=history">History</option><option value="?only=attention">Needs attention</option>
      </select>
    </div>}
    {!sim && <PageHeader title={making ? "New Simulation" : "Simulation"} />}
    {catalog.isError && <ReadError what="Scenarios" error={catalog.error} onRetry={() => catalog.refetch()} retrying={catalog.isFetching} />}
    {detail && list.isError && <ReadError what="Simulation" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} />}
    {(catalog.isPending || detail && id > 0 && list.isPending) && <Loading what="Simulation" />}
    {catalog.isSuccess && (making ? catalog.data.some(s => s.vms) ?
      <Schedule scenarios={catalog.data} initial={Number(params.get("scenario"))} close={id => go(id ? { id: String(id) } : {})} /> :
      <EmptyState title="No available Scenarios">{mayEnter(me, "forge") ? <Link className="underline" to="/forge/scenarios">Create a Scenario in Forge</Link> : "Ask an Author to create a Scenario in Forge."}</EmptyState>
      : list.isSuccess && sim ? <Run key={sim.id} sim={sim} scenario={catalog.data.find(s => s.id === sim.scenarioId)} /> :
        (list.isSuccess || !(id > 0)) && <EmptyState title="Simulation unavailable">Check the link or open another Simulation.</EmptyState>)}
  </>
}
