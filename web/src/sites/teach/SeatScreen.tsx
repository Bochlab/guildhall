import { useQuery } from "@tanstack/react-query"
import { ExternalLink } from "lucide-react"
import { api, ApiError } from "@/api/client"
import type { VM } from "@/api/types"
import { Badge, Button, Loading, ReadError } from "@/components/ui"
import { minute } from "@/lib/format"
import { useWatch, type Watch } from "@/shared/console/watch"

/** Why there is no picture of a participant's screen, or nothing while there is one. */
export const noPicture = ({ now, seen }: Watch, name: string) =>
  !now ? "Connecting..." : !now.on ? `${name} does not have the Workstation open in the browser. Once they do, you see it here.` : seen ? "" : "Waiting for the first picture..."

/** A participant's screen as it is now, small, with the way to all of it. */
export function LiveScreen({ at, open, name }: { at: string; open: string; name: string }) {
  const watch = useWatch(at), why = noPicture(watch, name)
  return (
    <div className="grid gap-2">
      <div className="relative aspect-video overflow-hidden rounded-md border border-line bg-art">
        <canvas ref={watch.canvas} className="watched" role="img" aria-label={`Screen of ${name}`} hidden={!!why} />
        {why && <p role="status" className="absolute inset-0 grid place-content-center p-4 text-center text-small text-muted">{why}</p>}
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Button asChild variant="normal" size="sm"><a href={open} target="_blank" rel="noopener"><ExternalLink aria-hidden /> Open in console</a></Button>
        {!why && <Badge tone="ok">Live</Badge>}
      </div>
      <p className="text-small text-muted">{watch.now && (watch.now.shown ? "They are told that you watch. " : "They are not told that you watch. ")}In the console you can take control{watch.now?.on ? "" : ", or connect to the machine yourself"}.</p>
    </div>
  )
}

/** What Ludus says of the machines of a participant's Range. Whoever draws it holds it, so that it outlives a list that moves. */
export const useMachines = (path: string) =>
  useQuery({
    queryKey: ["simulation-machines", path], gcTime: 0, staleTime: 0, retry: false, refetchOnWindowFocus: false,
    queryFn: async (): Promise<{ vms?: VM[]; refusal?: Error }> => {
      try { return await api<{ vms: VM[] }>(path) }
      catch (error) {
        // Replace the snapshot so a later network failure cannot bring back revoked details.
        if (error instanceof ApiError && [401, 403, 404, 409].includes(error.status ?? 0)) return { refusal: error }
        throw error
      }
    },
  })

/** Those machines, as they were at one moment. */
export function MachineList({ query }: { query: ReturnType<typeof useMachines> }) {
  const failure = query.error ?? query.data?.refusal
  const vms = query.data?.vms
  return <>
    <div className="flex flex-wrap items-center justify-between gap-2 text-small">
      {vms && <span className={query.isError ? "text-gold" : "text-muted"}>{query.isError && "Out of date · "}Checked {minute(new Date(query.dataUpdatedAt).toISOString())}</span>}
      {!failure && <Button variant="normal" size="sm" disabled={query.isFetching} onClick={() => query.refetch()}>{query.isFetching ? "Checking…" : "Refresh"}</Button>}
    </div>
    {query.isPending && <Loading what="machines" />}
    {failure && <ReadError what="Machine status" error={failure} stale={!!vms} onRetry={() => query.refetch()} retrying={query.isFetching} />}
    {vms && !vms.length && <p>Ludus has not reported any machines. Refresh to check again.</p>}
    {vms && <ul className="grid gap-2">{vms.toSorted((a, b) => Number(b.workstation) - Number(a.workstation)).map(vm => <li className="grid gap-2 rounded-md border border-line bg-control p-3" key={vm.name}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <b>{vm.router ? "Router" : vm.workstation ? "Workstation" : vm.domainRole || "Virtual machine"}</b>
        <Badge tone={!vm.reported ? "warn" : vm.poweredOn ? "ok" : "dim"}>{!vm.reported ? "Not reported" : vm.poweredOn ? "Running" : "Stopped"}</Badge>
      </div>
      <p className="text-small">{[vm.name, vm.hostname && vm.hostname !== vm.name && vm.hostname, vm.workstation && vm.domainRole].filter(Boolean).join(" · ")}</p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-small">
        <dt className="text-muted">Address</dt><dd className="font-mono">{vm.ip || "Not reported"}</dd>
        <dt className="text-muted">Network</dt><dd>{vm.vlan ? "VLAN " + vm.vlan : "Not reported"}</dd>
        <dt className="text-muted">CPU</dt><dd>{vm.cpus ? vm.cpus + " vCPU" : "Unknown"}</dd>
        <dt className="text-muted">Memory</dt><dd>{vm.ramGB ? vm.ramGB + " GB" : "Unknown"}</dd>
      </dl>
    </li>)}</ul>}
  </>
}
