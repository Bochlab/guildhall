import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Check, Play } from "lucide-react"
import { useEffect, useState } from "react"
import { api } from "@/api/client"
import type { Blueprint, Status, Usage } from "@/api/types"
import { Button, Note } from "@/components/ui"
import { freeGB, launchBlock, launchWait } from "@/lib/theme"
import { BlueprintArt } from "./Art"
import { usualTime } from "./Coming"
import { Resources } from "./Design"
import { NetworkMap } from "./NetworkMap"
import { ConfirmWindow } from "@/components/Window"

/** What a launch deploys, how to get in, what it costs, and the one Launch button. choose: the person picks the
 * Workstation. big: it fills a big window, with the map beside it. */
export function LaunchPreview({ b, usage, blocked: held, stale, launch, busy, error, choose, big, compact }: {
  b: Blueprint
  usage?: Usage
  /** Why it may not launch, apart from the person's own limits. */
  blocked?: string
  /** What shows is as it was last read. */
  stale?: boolean
  /** Launches, and says when it is over, well or not. */
  launch: (workstation: string, done: () => void) => void
  busy: boolean
  error: Error | null
  choose?: boolean
  big?: boolean
  compact?: boolean
}) {
  const [asking, setAsking] = useState(false)
  const [workstation, setWorkstation] = useState(b.workstation?.default ?? "")
  // As the page read it: while Ludus is away nothing launches. The server refuses it too, and then this is read again.
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status"), enabled: false })
  const qc = useQueryClient()
  useEffect(() => { if (error) qc.invalidateQueries({ queryKey: ["status"] }) }, [error, qc])
  const away = !held && !!status.data && !status.data.ludusVersion
  const blocked = held || (away ? "Ludus does not answer, so no Range can launch now." : launchBlock(b, usage))
  const waits = blocked ? "" : launchWait(b, usage)
  // Taking the last slot is the one launch with a consequence past this Range: say so first.
  // With a limit of one every launch is the last, and asking each time says nothing.
  const lastSlot = !!usage && usage.rangeLimit > 1 && usage.rangesUsed + 1 === usage.rangeLimit
  const go = () => launch(workstation, () => setAsking(false))
  // A read that fails, or brings another version, closes the last-slot window: the person confirms what they see.
  useEffect(() => setAsking(false), [stale, b.id])
  const allowed = choose ? b.workstation?.allowed ?? [] : []
  const labels = templateLabels(allowed)
  const about = (
    <>
      <p className="mb-2.5 text-small text-muted">{b.description}</p>
      <Resources b={b} />
      <h3 className="mt-4 mb-1 text-small font-semibold">How you get in</h3>
      <p className="text-small text-muted">
        {b.workstation ? "In your browser, or over WireGuard with your own remote desktop client." : "Over WireGuard, with your own tools."}
      </p>
      {allowed.length > 1 && <h3 className="mt-4 mb-1.5 text-small font-semibold">Workstation</h3>}
      {allowed.length === 1 ? (
        <p className="mt-1 text-small">{allowed[0]}</p>
      ) : allowed.length > 0 && (allowed.length <= 3 ? (
        <div role="group" aria-label="Workstation" className="flex overflow-hidden rounded-[5px] border">
          {allowed.map((t) => (
            <button key={t} type="button" aria-pressed={workstation === t} onClick={() => setWorkstation(t)} title={t}
              className={`flex min-w-0 flex-1 items-center justify-center gap-1.5 px-2.5 py-1.5 text-small ${workstation === t ? "bg-active text-accent" : "bg-control text-muted hover:text-ink"}`}>
              {workstation === t && <Check className="size-3.5 flex-none" aria-hidden />}<span className="truncate">{labels[t]}</span>
            </button>
          ))}
        </div>
      ) : (
        <select aria-label="Workstation" value={workstation} onChange={(e) => setWorkstation(e.target.value)}
          className="input">
          {allowed.map((t) => <option key={t} value={t}>{t}{t === b.workstation?.default ? " (default)" : ""}</option>)}
        </select>
      ))}
      {allowed.length > 1 && allowed.length <= 3 && workstation && <p className="mt-1.5 text-small text-muted [overflow-wrap:anywhere]">Template · {workstation}</p>}
    </>
  )
  const costs = (
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 text-small [&>dd]:text-right [&>dt]:text-muted">
        <dt>Uses</dt><dd>{usage?.rangeLimit ? (usage.rangesUsed < usage.rangeLimit ? `slot ${usage.rangesUsed + 1} of ${usage.rangeLimit}` : `all ${usage.rangeLimit} slots in use`) : "one Range slot"}</dd>
        <dt>RAM</dt><dd>{b.ramGB} GB{usage?.serverBudgetGB ? ` of ${freeGB(usage)} GB free` : ""}</dd>
        <dt>Lives</dt><dd>{usage?.rangeLifetimeHours ? `${usage.rangeLifetimeHours} h${usage.rangeExtension ? ", and you can extend it" : ""}` : "until you destroy it"}</dd>
        <dt>Deploy</dt><dd>{b.usualSeconds ? usualTime(b.usualSeconds) : "a few minutes, longer for Windows"}</dd>
      </dl>
  )
  return (
    <>
      {big ? (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-x-6 gap-y-4 lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)]">
          <div className="min-w-0"><BlueprintArt b={b} className="mb-3.5 rounded-md" />{about}<div className="my-4 border-t" />{costs}</div>
          <div className="min-w-0 *:first:mt-0"><NetworkMap vms={b.vms} network={b.network} /></div>
        </div>
      ) : compact ? <>
        {costs}
        <details className="mt-2 text-small">
          <summary className="cursor-pointer py-1 font-semibold">Range details and map</summary>
          {about}
          <NetworkMap vms={b.vms} network={b.network} />
        </details>
      </> : <>
        {about}
        <details className="mt-3 rounded-md border bg-control px-3 py-2">
          <summary className="cursor-pointer text-small font-semibold">Network map</summary>
          <NetworkMap vms={b.vms} network={b.network} />
        </details>
        <div className="mt-4">{costs}</div>
      </>}
      {/* -bottom-px: a sticky foot would else leave a line of what scrolls behind it. */}
      <div className={big ? "sticky -bottom-px -mx-4.5 mt-4.5 -mb-4.5 flex flex-wrap items-center justify-end gap-3 border-t bg-panel px-4.5 py-3 *:min-w-0"
        : compact ? "sticky bottom-0 z-10 bg-panel py-2" : "mt-3"}>
        {(blocked || waits) && <Note tone="warn" className={big ? "flex-1 basis-80" : "mb-3"}>
          {blocked || waits}
          {away && <Button variant="normal" size="sm" className="mt-2 flex" disabled={status.isFetching} onClick={() => status.refetch()}>{status.isFetching ? "Checking..." : "Check again"}</Button>}
        </Note>}
        {big && error && <Note tone="bad" role="alert" className="flex-1 basis-80">{error.message}</Note>}
        <Button className={"h-auto w-full py-2.5" + (big ? " sm:w-64" : "")} onClick={() => (lastSlot ? setAsking(true) : go())} disabled={busy || !!blocked}>
          <Play aria-hidden /> {busy ? "Launching..." : "Launch Range"}
        </Button>
        {!big && error && <Note tone="bad" role="alert" className="mt-2">{error.message}</Note>}
      </div>
      {asking && (
        <ConfirmWindow title="Use your last Range slot?" action={busy ? "Launching..." : "Launch"} tone="primary" busy={busy} onConfirm={() => !blocked && go()} onCancel={() => setAsking(false)}>
          <p>This Range takes your last free slot, so you cannot launch another until you destroy one.</p>
        </ConfirmWindow>
      )}
    </>
  )
}

/** Short names for the Workstation toggle, win11-22h2-x64-enterprise-template reading Win11 22h2; the full names if two would match. */
function templateLabels(templates: string[]) {
  const short = templates.map(templateName)
  const unique = new Set(short).size === short.length
  return Object.fromEntries(templates.map((t, i) => [t, unique ? short[i] : t]))
}

function templateName(t: string) {
  const parts = t.replace(/-template$/, "").split("-").filter((p) => !/^(x64|x86|arm64|desktop|server|enterprise)$/.test(p))
  return parts.map((p, i) => (i === 0 ? p[0].toUpperCase() + p.slice(1) : p)).join(" ")
}
