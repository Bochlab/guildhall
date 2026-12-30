import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Download as DownloadIcon, Hourglass, Monitor, Power, RotateCcw, Trash2 } from "lucide-react"
import { useEffect, useRef, useState, type ReactNode } from "react"
import { Link, useLocation } from "react-router"
import { api, ApiError } from "@/api/client"
import type { DestroyRequest, LogLines, PowerRequest, Range, Status, Topology } from "@/api/types"
import { CopyButton } from "@/components/more"
import { Button, Note, RankGem } from "@/components/ui"
import { Coming } from "./Coming"
import { NetworkMap } from "./NetworkMap"
import { useShown } from "./live"
import { busy, Countdown, QueuePlace, rangeName, StateBadge, useRankOf } from "./RangeState"
import { TellMe } from "./Ready"
import { ConfirmWindow } from "@/components/Window"
import { useMe } from "./me"

/** One Range: how to get in, then what else can be done with it. compact: one column for a side panel, as on a Range Unit's page, with the rest folded away. art: a banner across its top.
 * lead: the way in is the step to take now, so its button is the primary one. onOpen says it was taken. */
export function Detail({ r, showOwner, canExtend, compact, art, lead = true, onOpen, stale, showInstructions = true }: { r: Range; stale?: ReactNode; showOwner: boolean; canExtend: boolean; compact?: boolean; art?: ReactNode; lead?: boolean; onOpen?: () => void; showInstructions?: boolean }) {
  const locked = !!stale
  const qc = useQueryClient()
  const { pathname } = useLocation()
  const me = useMe()
  const later = useLater()
  const at = `/${r.course}/${r.unit}`
  const rankOf = useRankOf()
  const [asking, setAsking] = useState(false)
  const [askingReset, setAskingReset] = useState(false)
  const extend = useMutation({
    mutationFn: () => api<Range>(`/api/ranges/${r.id}/extend`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ranges"] }),
  })
  const deployed = r.state === "deployed"
  const queued = r.state === "queued"
  const failed = r.state === "failed"
  // A deploy log prints flags and logins, so the server's readsLog lets few read it. Beside a lesson it would give the
  // answers away to an Admin or Instructor who takes the Course: they read it on the page of Ranges.
  const reads = !!me?.isAdmin || !!me?.isInstructor || (!!me?.isAuthor && !r.course)
  // Read from Ludus, which tells of no change: again with each state of the Range, often while VMs come up or a power
  // change is on its way, and now and then for one made elsewhere.
  const [wanted, setWanted] = useState<boolean>()
  const isOn = (t?: Topology) => t?.vms.some((vm) => !vm.router && vm.poweredOn) ?? false
  const topology = useQuery({
    queryKey: ["topology", r.id, r.state],
    queryFn: () => api<Topology>(`/api/ranges/${r.id}/topology`),
    placeholderData: keepPreviousData,
    refetchInterval: (q) => ((busy(r.state) && r.state !== "queued") || (wanted !== undefined && isOn(q.state.data) !== wanted) ? 10_000 : 60_000),
    enabled: r.state !== "destroying",
  })
  const on = isOn(topology.data)
  const asleep = deployed && !!topology.data?.vms.some((vm) => vm.workstation && !vm.poweredOn)
  const power = useMutation({
    mutationFn: (body: PowerRequest) => api(`/api/ranges/${r.id}/power`, body),
    onSuccess: (_, { on }) => { setWanted(on); qc.invalidateQueries({ queryKey: ["topology", r.id] }) },
  })
  const reset = useMutation({
    mutationFn: () => api(`/api/ranges/${r.id}/reset`, {}),
    onSuccess: () => { setAskingReset(false); qc.invalidateQueries({ queryKey: ["ranges"] }) },
  })

  const others = (
    <>
      <p className="text-small text-muted">
        {r.login ? "Bring the tunnel up, then open the .rdp file with your own client." : "This Range has no Workstation. Bring the tunnel up and reach its VMs with your own tools."}
      </p>
      <div className="mt-2 flex flex-wrap gap-2">
        <Download href={!locked && deployed ? `/api/ranges/${r.id}/wireguard` : undefined} label="WireGuard config" onTake={onOpen} />
        {r.login && <Download href={!locked && deployed ? `/api/ranges/${r.id}/rdp` : undefined} label="Remote desktop file (.rdp)" onTake={onOpen} />}
      </div>
      {!deployed && <p className="mt-2 text-small text-muted">{r.login ? "The browser console, .rdp and WireGuard config open" : "The WireGuard config opens"} once the Range is deployed.</p>}
    </>
  )
  return (
    <section className="panel" aria-labelledby="range-title">
      {art}
      <div className="mb-3">
        <div className="mb-1.5 flex items-center gap-3">
          <h2 id="range-title" className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 text-lead font-bold"><RankGem rank={rankOf(r)} />{r.blueprint} <span className="text-small font-normal text-muted">v{r.blueprintVersion}</span></h2>
          <StateBadge state={r.state} />
        </div>
        <p className="text-small text-muted">
          {r.number ? <>Range {r.number} · network <code>10.{r.number}.0.0/16</code></> : "Range number not chosen yet"}
          {showOwner && ` · ${r.owner}`}
          {topology.data && ` · ${resources(topology.data)}`}
        </p>
        {showInstructions && r.simulationId && r.owner === me?.email && <Link className="text-accent underline" to={"/simulations/"+r.simulationId}>Open Simulation</Link>}
        {showInstructions && !r.simulation && r.course && !r.courseClosed && !pathname.endsWith(at) && (
          <p className="text-small text-muted">
            {r.unitTitle ?? "Range Unit"} of {r.courseTitle || r.course}: <Link to={`/courses${at}`} className="text-accent hover:underline">open its instructions</Link>
          </p>
        )}
        <div className="mt-2 flex flex-wrap items-center gap-3 empty:hidden">
          <QueuePlace r={r} />
          {r.state !== "destroying" && r.endsAt && <Countdown endsAt={r.endsAt} />}
          {r.state !== "destroying" && r.endsAt && canExtend && (
            <Button variant="plain" size="sm" onClick={() => extend.mutate()} disabled={locked || extend.isPending}>
              <Hourglass aria-hidden /> Extend
            </Button>
          )}
        </div>
      </div>
      {!compact && busy(r.state) && <div className="mb-3 max-w-xl empty:hidden"><Coming r={r} /></div>}
      {!showOwner && busy(r.state) && <div className="mb-3"><TellMe /></div>}
      {queued && (
        <Note tone="warn" className="mb-3">
          Waiting for room on the server: this Range starts by itself once it fits, in the order Launch was pressed, though a smaller launch behind it may start first when only that one fits. It counts toward your Range Limit meanwhile.
        </Note>
      )}
      {r.warning && (
        <Note tone="warn" role="alert" className="mb-3">
          This Range ends within the hour and Guildhall then destroys it. Save your work{canExtend ? ", or extend it." : "."}
        </Note>
      )}
      {extend.isError && <Note tone="bad" role="alert" className="mb-3">{extend.error.message}</Note>}
      {(r.error || failed) && (
        <Note tone="bad" role="alert" className="mb-3">
          {r.error}
          {r.why && <span className="my-1 block font-mono [overflow-wrap:anywhere]">{r.why}</span>}
          {failed && <>
            {reads && r.error && (compact ? " The deploy log under Ranges says more." : " The deploy log below says more.")} Destroy this Range and launch it again. {me?.isAdmin || me?.isInstructor ? "If it fails again, its Range design needs a look." : "If it fails again, tell your Instructor."}
            <Button variant="normal" size="sm" className="mt-2 flex w-fit enabled:text-danger" disabled={locked} onClick={() => setAsking(true)}><Trash2 aria-hidden /> Destroy</Button>
          </>}
        </Note>
      )}
      {power.isError && <Note tone="bad" role="alert" className="mb-3">{power.error.message}</Note>}
      {!failed && <div className={`grid grid-cols-[minmax(0,1fr)] items-start gap-5 ${compact ? "" : "xl:grid-cols-[minmax(0,1fr)_minmax(340px,0.4fr)]"}`}>
      <div className="min-w-0">
      {r.login && (
        <div className="grid gap-1.5">
          <Button variant={lead && deployed ? "primary" : "normal"} className={compact ? "w-full" : "w-full sm:w-fit"} disabled={locked || !deployed || asleep} aria-describedby={asleep ? "asleep" : undefined} onClick={() => { window.open(`/console/${r.id}`, "_blank"); onOpen?.() }}>
            <Monitor aria-hidden /> Open in browser
          </Button>
          {asleep && <p id="asleep" className="text-small text-gold">The Workstation is powered off. Power the Range on below to open it.</p>}
          <p className="text-small text-muted">It fills a tab of its own{r.course && me?.email === r.owner && ", with the instructions and your answers beside it"}.</p>
        </div>
      )}
      {r.login && compact ? <Fold title="Other ways in">{others}</Fold> : <div className={r.login ? "mt-4" : ""}><h3 className="section-title mb-1.5">{r.login ? "WireGuard and remote desktop" : "WireGuard"}</h3>{others}</div>}
      </div>
      {r.login && (
        <aside aria-labelledby="login-title">
          <h3 id="login-title" className="section-title mb-2">Workstation login</h3>
          <dl className="grid grid-cols-[auto_1fr_auto] items-center gap-x-3 gap-y-2 text-small">
            <dt className="text-muted">Username</dt><dd className="font-mono [overflow-wrap:anywhere]">{r.login.username}</dd><dd><CopyButton text={r.login.username} label="Copy" /></dd>
            <dt className="text-muted">Password</dt><dd className="font-mono [overflow-wrap:anywhere]">{r.login.password}</dd><dd><CopyButton text={r.login.password} label="Copy" /></dd>
          </dl>
        </aside>
      )}
      </div>}
      {topology.data && (compact ? (
        <Fold title="Network map">
          <NetworkMap vms={topology.data.vms} network={topology.data.network} live={deployed} />
        </Fold>
      ) : <NetworkMap vms={topology.data.vms} network={topology.data.network} live={deployed} />)}
      {topology.isError && <Note tone="bad" role="alert" className="mb-3">{topology.error.message}</Note>}
      {/* What went well is there for who looks for it. */}
      {reads && !compact && (deployed ? <FoldedLog id={r.id} /> : <><h3 className="section-title mt-5 mb-2">Deploy log</h3><Log id={r.id} /></>)}
      {!failed && !(compact && r.simulation) && <div className="mt-4 flex flex-wrap items-center gap-1 border-t pt-3">
        {deployed && topology.isSuccess && (
          <Button variant="plain" size="sm" onClick={() => power.mutate({ on: !on })} disabled={locked || power.isPending}>
            <Power aria-hidden /> {on ? "Power off" : "Power on"}
          </Button>
        )}
        {/* Only a Range Unit's Range has a snapshot, and only its owner resets it. */}
        {deployed && r.course && me?.email === r.owner && (
          <Button variant="plain" size="sm" disabled={locked} onClick={() => { reset.reset(); setAskingReset(true) }}>
            <RotateCcw aria-hidden /> Reset
          </Button>
        )}
        <Button variant="plain" size="sm" className="ml-auto enabled:text-danger" disabled={locked} onClick={() => setAsking(true)}>
          <Trash2 aria-hidden /> {queued ? (showOwner ? "Take out of the Launch Queue" : "Leave the Launch Queue") : "Destroy"}
        </Button>
      </div>}
      {askingReset && (
        <ConfirmWindow disabled={locked} extra={stale} title="Reset this Range?" action={reset.isPending ? "Resetting..." : "Reset"} busy={reset.isPending}
          onConfirm={() => reset.mutate()} onCancel={() => setAskingReset(false)}>
          <p>Guildhall puts every VM of <b>{rangeName(r)}</b> back as it was right after deploy and starts them again. Anything you changed in the Range is lost; your Attempts and passes stay.</p>
          {later}
          {reset.isError && <p role="alert" className="mt-2 text-danger">{reset.error.message}</p>}
        </ConfirmWindow>
      )}
      {asking && <DestroyWindow r={r} other={showOwner} locked={locked} extra={stale} onClose={() => setAsking(false)} />}
    </section>
  )
}

/** What is said while Ludus does not answer: a Reset or a Destroy is kept, and done once it does. */
function useLater() {
  const me = useMe()
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status"), enabled: !!me && !me.launched }).data
  return status && !status.ludusVersion && <p className="mt-2 text-gold">Ludus does not answer now, so this waits and is done once Ludus is back.</p>
}

/** Asks before a Range is destroyed, or leaves the Launch Queue. other: it is somebody else's, whom that costs no Submit. */
export function DestroyWindow({ r, other, locked, extra, onClose }: { r: Range; other?: boolean; locked?: boolean; extra?: ReactNode; onClose: (done?: boolean) => void }) {
  const qc = useQueryClient()
  const later = useLater()
  const queued = r.state === "queued"
  const leave = other ? "Take out of the Launch Queue" : "Leave the Launch Queue"
  const destroy = useMutation({
    mutationFn: (body: DestroyRequest) => api(`/api/ranges/${r.id}/destroy`, body),
    onSuccess: () => { onClose(true); for (const k of ["ranges", "range"]) qc.invalidateQueries({ queryKey: [k] }) },
  })
  // Asked once more when the person's own Exam Submit still waits on the Range, as destroying it uses that Submit up.
  const submitWaits = (destroy.error instanceof ApiError && destroy.error.code === "submit_waits") || !!destroy.variables?.useSubmit
  return submitWaits ? (
    <ConfirmWindow disabled={locked} extra={extra} key="submit" title="Use up your Exam Submit?" action={destroy.isPending ? "Destroying..." : "Destroy and use the Submit"} safeFirst
      busy={destroy.isPending} onConfirm={() => destroy.mutate({ useSubmit: true })} onCancel={() => onClose()}>
      <p>Your Submit on <b>{rangeName(r)}</b> still waits to be graded. Destroy the Range now and that Submit counts as used, with every Check on a VM failed. Keep the Range and Guildhall grades it by itself.</p>
      {later}
      {destroy.variables?.useSubmit && destroy.isError && <p role="alert" className="mt-2 text-danger">{destroy.error.message}</p>}
    </ConfirmWindow>
  ) : (
    <ConfirmWindow disabled={locked} extra={extra} title={queued ? `${leave}?` : "Destroy this Range?"} action={destroy.isPending ? (queued ? "Leaving..." : "Destroying...") : queued ? leave : "Destroy"}
      busy={destroy.isPending} onConfirm={() => destroy.mutate({})} onCancel={() => onClose()}>
      <p>{queued ? <>Guildhall drops this launch of <b>{rangeName(r)}</b>; nothing of it was deployed. {other ? `${r.owner} can launch again, at the back of the Launch Queue.` : "Launch again to rejoin at the back of the Launch Queue."}</> : <>Guildhall removes <b>{rangeName(r)}</b>{other && `, held by ${r.owner},`} and every VM in it from Ludus. This cannot be undone.{other && " A Submit that still waits on its VMs is given back, so this costs them none."}</>}</p>
      {!queued && later}
      {destroy.isError && <p role="alert" className="mt-2 text-danger">{destroy.error.message}</p>}
    </ConfirmWindow>
  )
}

/** A file download styled as a button; without href it is shown disabled. */
function Download({ href, label, onTake }: { href?: string; label: string; onTake?: () => void }) {
  if (!href) {
    return <Button variant="normal" size="sm" disabled><DownloadIcon aria-hidden /> {label}</Button>
  }
  return (
    <Button variant="normal" size="sm" asChild>
      <a href={href} download onClick={onTake}><DownloadIcon aria-hidden /> {label}</a>
    </Button>
  )
}

/** A part of the Range's panel that is there for who needs it. */
function Fold({ title, children, onToggle }: { title: string; children: ReactNode; onToggle?: (open: boolean) => void }) {
  return (
    <details className="mt-3 border-t pt-3" onToggle={(e) => onToggle?.(e.currentTarget.open)}>
      <summary className="text-small font-semibold">{title}</summary>
      <div className="mt-2">{children}</div>
    </details>
  )
}

/** The deploy log folded away, read only while it is open. */
function FoldedLog({ id }: { id: number }) {
  const [open, setOpen] = useState(false)
  return (
    <Fold title="Deploy log" onToggle={setOpen}>{open && <Log id={id} />}</Fold>
  )
}

/** The deploy log, streamed from the server and kept scrolled to the end. */
export function Log({ id }: { id: number }) {
  const shown = useShown()
  const over = useRef(false)
  const [text, setText] = useState("")
  const box = useRef<HTMLPreElement>(null)
  useEffect(() => {
    if (!shown || over.current) return
    const es = new EventSource(`/api/ranges/${id}/log`)
    es.onopen = () => setText("") // each (re)connection sends the whole log again
    es.onmessage = (e) => setText((t) => t + (JSON.parse(e.data) as LogLines).text)
    es.addEventListener("end", () => { over.current = true; es.close() }) // the deploy is over: nothing more will come, so no reconnecting
    return () => es.close()
  }, [id, shown])
  useEffect(() => { box.current?.scrollTo(0, box.current.scrollHeight) }, [text])
  return (
    <pre ref={box} tabIndex={0} role="region" aria-label="Deploy log"
      className="max-h-80 overflow-auto rounded border bg-control p-2.5 font-mono text-small whitespace-pre-wrap text-muted">
      {text || "No deploy log yet."}
    </pre>
  )
}

/** The resource strip: how many VMs, CPUs, and GB of RAM a Range holds, its router counted as on its Blueprint's card. */
function resources(t: Topology) {
  const n = t.vms.length
  return `${n} ${n === 1 ? "VM" : "VMs"} · ${t.vms.reduce((s, v) => s + v.cpus, 0)} CPU · ${t.vms.reduce((s, v) => s + v.ramGB, 0)} GB`
}
