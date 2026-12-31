import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { CalendarClock, UserPlus } from "lucide-react"
import { type ReactNode, useEffect, useState, useSyncExternalStore } from "react"
import { Link, useSearchParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { InstructorGuide, Scenario, Simulation, SimulationSeat, Status, VM } from "@/api/types"
import { Stats } from "@/components/more"
import { Badge, Bar, Button, Loading, Note, ReadError } from "@/components/ui"
import { ConfirmWindow, Window } from "@/components/Window"
import { plural } from "@/lib/course"
import { inDays, isoDay, minute, until } from "@/lib/format"
import { isStaff } from "@/lib/sites"
import { Hero, runArt } from "@/shared/Art"
import { useMe } from "@/shared/me"
import { FaceOf } from "@/shared/Picker"
import { SearchBox } from "@/shared/SearchBox"
import { WhoRuns } from "@/shared/WhoRuns"
import { ChangeSchedule, type ScheduleReview } from "./ChangeSchedule"
import { Capacity } from "./ScheduleSimulation"
import { base, labels } from "./SimulationList"
import { estimate } from "./schedule"
import { AddPeople, cleanupLabels, needsHelp, open, Seats, who } from "./SimulationSeats"

const actions = { partial: "Release ready seats", replace: "Replace Range", retry: "Retry deployment", first: "Deploy Range", deploy: "Prepare Ranges", launch: "Deploy and start now", release: "Release Simulation", end: "End Simulation" }
type Action = keyof typeof actions
type Decision = { op: Action; review?: string; seat?: SimulationSeat }

const names = (seats: SimulationSeat[]) => seats.map((s) => s.email).join(", ")

function Allocation({ sim, scenario, seats }: { sim: Simulation; scenario: Scenario; seats: SimulationSeat[] }) {
  const limits = sim.limits
  const count = seats.length
  const caps = [
    limits?.budget && `${limits.budget} GB server budget`,
    limits?.perPerson && `${limits.perPerson} per person`,
    limits?.concurrent && `${limits.concurrent} starting at once`,
    limits?.hours && `${limits.hours} h lifetime`,
  ].filter(Boolean)
  return <>
    <Capacity scenario={scenario} seats={count} />
    <p>{count} new {count === 1 ? "Range" : "Ranges"} for {names(seats)}.</p>
    <p>{caps.length ? caps.join(" · ") + ". Seats may queue or exceed a limit." : "No configured Range limits."}</p>
    {!!limits?.budget && scenario.ram * count > limits.budget && <Note tone="warn">These Ranges cannot all fit within the server budget.</Note>}
  </>
}

/** One Simulation for whoever runs it: where it stands and the next step on top, who takes part, and beside them who runs it. */
export function Run({ sim, scenario }: { sim: Simulation; scenario?: Scenario }) {
  const me = useMe()
  const [ask, setAsk] = useState<Decision>()
  const [change, setChange] = useState<ScheduleReview>()
  const [adding, setAdding] = useState(false)
  const cache = useQueryClient()
  const action = useMutation({
    mutationFn: ({ op, review, seat }: Decision) => {
      const path = seat ? "deploy" : op === "release" || op === "partial" ? "launch" : op
      return api<{ failed: number }>(`${base}/${sim.id}/${path}`, { review, personId: seat?.personId, partial: op === "partial" })
    },
    onSettled: () => cache.invalidateQueries({ queryKey: ["simulations"] }),
  })
  const seats = sim.seats.filter(open) // whoever is suspended or was taken out holds nobody up
  const ready = seats.filter((s) => s.readiness === "ready").length
  const scheduled = sim.state === "scheduled", ended = sim.state === "ended", live = sim.state === "live"
  const available = !!scenario?.vms
  const release = sim.state === "preparing" && ready > 0 && ready === seats.length
  const partial = sim.state === "preparing" && !scenario?.courseId && ready > 0 && !release &&
    seats.every((s) => ["ready", "removed", "failed", "unallocated"].includes(s.readiness ?? ""))
  const prompt = (op: Action, seat?: SimulationSeat) => {
    action.reset()
    const decision = { op, review: sim.review, seat }
    if (op === "release" && Date.now() >= Date.parse(sim.startsAt)) action.mutate(decision)
    else setAsk(decision)
  }
  const stale = ask && ask.review !== sim.review
  const summary = release ? `All Ranges are ready. Release gives ${ready} participant${ready === 1 ? "" : "s"} access now and notifies them in Learn.` :
    scheduled ? "Prepare Ranges to keep access closed until release." :
    live ? "Participants can join from Learn as their Ranges become ready." :
    sim.cancelled ? "Invitations cancelled. Access was never released." : ended ? "Access closed. Results stay here after cleanup." : "Access is closed. Release when every Range is ready."
  const lead = sim.runners?.lead
  return <div className="grid min-w-0 gap-5 [overflow-wrap:anywhere]">
    <Hero src={runArt(sim)}>
      <div className="flex flex-wrap items-center gap-2"><Badge tone={live ? "ok" : sim.state === "preparing" ? "warn" : "dim"}>{sim.cancelled ? "Cancelled" : labels[sim.state]}</Badge>
        <span className="text-small text-muted">{sim.style === "course" ? "Course Lab" : sim.unit ? "Untimed CTF" : "Untimed practice"}{scenario && ` · ${scenario.target}`}</span></div>
      <h1>{sim.name}</h1>
      <p className="flex flex-wrap items-center gap-x-2 gap-y-1"><CalendarClock className="size-4 text-green" aria-hidden /><b>{until(sim.startsAt)}</b>
        {!ended && !live && <span className="text-muted">{inDays(isoDay(sim.startsAt), isoDay(new Date()))}</span>}
        {sim.previousStart && !ended && <span className="text-small text-muted">Rescheduled from {until(sim.previousStart)}</span>}</p>
      {lead ? <FaceOf p={lead} line="Leads it" /> : <Note tone="warn">Nobody leads it. Choose who does, under Who runs it.</Note>}
      <p>{summary}</p>
      <div className="flex flex-wrap gap-2">
        {scheduled && <Button disabled={!available || action.isPending || !seats.length} onClick={() => prompt("deploy")}>{actions.deploy}</Button>}
        {scheduled && !scenario?.courseId && <Button disabled={!available || action.isPending || !seats.length} variant="normal" onClick={() => prompt("launch")}>{actions.launch}</Button>}
        {partial && <Button disabled={!available || action.isPending} variant="normal" onClick={() => prompt("partial")}>{actions.partial}</Button>}
        {release && <Button disabled={!available || action.isPending} onClick={() => prompt("release")}>{actions.release}</Button>}
        {!ended && <Button disabled={!available || action.isPending} variant="add" onClick={() => setAdding(true)}><UserPlus aria-hidden /> Add participants</Button>}
        {!ended && !live && <>
          <Button variant="edit" disabled={action.isPending} onClick={() => setChange({ op: "reschedule", review: sim.review })}>Reschedule</Button>
          <Button variant="danger" disabled={action.isPending} onClick={() => setChange({ op: "cancel", review: sim.review })}>Cancel Simulation</Button>
        </>}
        {live && <Button disabled={action.isPending} variant="danger" onClick={() => prompt("end")}>{actions.end}</Button>}
      </div>
    </Hero>
    {!ended && !available && <Note tone="warn">This release is unavailable. Choose another published Scenario for a new Simulation.</Note>}
    {action.isPending && <p role="status">{action.variables.op === "end" ? "Closing access…" : action.variables.op === "release" ? "Opening access…" : "Preparing seats. Watch each participant below."}</p>}
    {action.isError && <Note tone="bad" role="alert">{action.error.message} Check the roster before retrying.</Note>}
    {!!action.data?.failed && <Note tone="warn" role="status">Some seats need attention. Check the roster before retrying.</Note>}
    <div className="grid min-w-0 items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(17rem,21rem)]">
      <Roster key={ended ? "cleanup" : "running"} sim={sim} scenario={scenario} ready={ready} busy={!available || action.isPending} repair={(seat) =>
        prompt(seat.readiness === "removed" ? "replace" : seat.problem ? "retry" : "first", seat)}>
        {sim.runners && <WhoRuns id={sim.id} name={sim.name} runners={sim.runners} staff={isStaff(me)} />}
        {!ended && scenario && available && <InUse sim={sim} scenario={scenario} seats={seats.length} />}
        <section className="panel grid gap-2">
          <h2 className="section-title">Briefing</h2>
          <details open={scheduled || undefined}><summary>What participants read</summary><p className="mt-2 whitespace-pre-wrap">{sim.description}</p></details>
          {sim.unit && <Guide key={sim.id} id={sim.id} />}
        </section>
      </Roster>
    </div>
    {adding && <AddPeople sim={sim} scenario={scenario} close={() => setAdding(false)} />}
    {change && <ChangeSchedule sim={sim} decision={change} close={() => setChange(undefined)} />}
    {ask && <ConfirmWindow safeFirst title={actions[ask.op] + "?"} action={actions[ask.op]} busy={action.isPending} disabled={stale} tone={ask.op === "end" ? "danger" : "primary"} onCancel={() => setAsk(undefined)} onConfirm={() => { setAsk(undefined); action.mutate(ask) }}>
      <div className="grid gap-3 [overflow-wrap:anywhere]"><b>{sim.name}</b>
        {stale ? <Note tone="warn" role="alert">The roster changed. Cancel and review the current seats.</Note> :
          ask.op === "end" ? <p>Close live access for {names(sim.seats.filter((s) => s.access !== "removed"))} now and destroy this Simulation’s Ranges. Unsaved VM changes will be lost. Graded attempts stay recorded. Guildhall closes browser sessions. External VPN or desktop connections may still work until the machines are removed.</p> :
          ask.op === "partial" ? <>
            <p>Start practice now, before everyone is ready? Only {names(seats.filter((s) => s.readiness === "ready"))} can join now.</p>
            <p>Still waiting for repair: {names(seats.filter((s) => s.readiness !== "ready"))}. Their access opens as each new Range becomes ready.</p>
          </> : ask.op === "release" ? <>
            <p>Open access before the scheduled start at {minute(sim.startsAt)}?</p>
            <p>Notify {names(seats)} in Learn. Everyone keeps their prepared machines.</p>
          </> : <>
            {scenario && <Allocation sim={sim} scenario={scenario} seats={ask.seat ? [ask.seat] : seats} />}
            {ask.seat && <p>Other participants keep their machines. Graded attempts stay recorded. A new Range starts with a clean disk.</p>}
            {ask.op === "launch" ? <p>Start untimed practice now. Each participant can join as their Range becomes ready.</p> :
              !live && <Note tone="warn">Access stays closed in Guildhall. An existing Ludus or WireGuard connection may still reach prepared machines. Timed runs are unavailable.</Note>}
          </>}
      </div>
    </ConfirmWindow>}
  </div>
}

/** What the Ranges of this Simulation hold now, and what the whole server does. */
function InUse({ sim, scenario, seats }: { sim: Simulation; scenario: Scenario; seats: number }) {
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") })
  const u = status.data?.usage
  const ranges = sim.seats.filter((s) => s.rangeId).length
  const { vms, ram } = estimate(ranges, scenario.vms, scenario.ram), all = estimate(seats, scenario.vms, scenario.ram)
  return <section className="panel grid gap-2.5">
    <h2 className="section-title">In use</h2>
    <Stats of={[[ranges, ranges === 1 ? "Range" : "Ranges"], [vms ?? "Unknown", "VMs"], [ram === undefined ? "Unknown" : Number(ram.toFixed(1)) + " GB", "RAM"]]} />
    {ranges < seats && <p className="text-small text-muted">All {plural(seats, "seat")} together take {all.vms ?? "an unknown number of"} VMs{all.ram !== undefined && ` and ${Number(all.ram.toFixed(1))} GB`}.</p>}
    {!!u?.serverBudgetGB && <div className="grid gap-1 text-small"><Bar kind="load" label="RAM in use on the server" value={u.ramUsedGB} max={u.serverBudgetGB} /><span className="text-muted">{u.ramUsedGB} of {u.serverBudgetGB} GB in use on the server</span></div>}
  </section>
}

function Cleanup({ seats }: { seats: SimulationSeat[] }) {
  const allocated = seats.filter(s => s.cleanup !== "unallocated" && s.cleanup !== "cancelled")
  const done = allocated.filter(s => s.cleanup === "removed" || s.cleanup === "absent").length
  const total = allocated.length
  if (!total) return <p role="status">No Ranges to remove.</p>
  return <div className="grid gap-2">
    <b role="status">{done} of {total} {total === 1 ? "Range" : "Ranges"} removed</b>
    <Bar kind="steps" className="h-3" label="Ranges removed" value={done} max={total} />
    <p className="text-small text-muted">{done === total ? "Cleanup complete. All allocated Ranges are confirmed gone." :
      "Capacity may still be in use. Check each outstanding Range below."}</p>
  </div>
}

function CleanupJob({ sim, seat, close }: { sim: Simulation; seat: SimulationSeat; close: () => void }) {
  const cache = useQueryClient()
  const retry = useMutation({
    mutationFn: () => api(`${base}/${sim.id}/ranges/${seat.cleanupId}/retry`, {}),
    onSettled: () => cache.invalidateQueries({ queryKey: ["simulations"] }),
  })
  const stopped = seat.cleanup === "stalled"
  return <ConfirmWindow title={`Removal job · Range ${seat.cleanupId}`} safeFirst
    action={stopped && !retry.isSuccess ? "Retry removal" : undefined}
    busy={retry.isPending} onConfirm={() => retry.mutate()} onCancel={close}>
    <div className="grid gap-3 [overflow-wrap:anywhere]">
      <b>{sim.name} · {seat.email}</b>
      <p role="status">{cleanupLabels[seat.cleanup ?? ""]}</p>
      {seat.retryAt && <p>Automatic retry scheduled for {until(seat.retryAt)}.</p>}
      {stopped && <p>Check the audit and restore the Ludus connection before retrying. This removes only this participant’s original Range and discards its machine changes. Access stays closed.</p>}
      {seat.cleanup === "replaced" && <p>Guildhall cannot verify the original machines. Check the inventory before counting this capacity as free.</p>}
      <Link className="underline" to={`/admin/audit?target=range:${seat.cleanupId}&simulation=${sim.id}`}>Range audit</Link>
      {retry.isError && <Note tone="bad" role="alert">{retry.error.message}</Note>}
    </div>
  </ConfirmWindow>
}

function Roster({ sim, scenario, ready, busy, repair, children }: { sim: Simulation; scenario?: Scenario; ready: number; busy: boolean; repair: (seat: SimulationSeat) => void; children: ReactNode }) {
  const [params, go] = useSearchParams()
  const job = sim.seats.find(s => s.cleanupId && s.cleanupId === Number(params.get("cleanup")))
  const [inspect, setInspect] = useState<number>()
  const [attention, setAttention] = useState(false)
  const [search, setSearch] = useState("")
  const ended = sim.state === "ended"
  const seats = sim.seats.filter(open)
  const preparing = seats.filter(s => s.readiness === "preparing").length
  const issues = sim.seats.filter(s => needsHelp(sim, s)).length
  const q = search.toLowerCase().trim()
  // Whoever waits for something comes first, and who is out of it last.
  const place = (s: SimulationSeat) => (needsHelp(sim, s) ? 0 : open(s) ? 1 : s.access === "suspended" ? 2 : 3)
  const visible = sim.seats.filter(s => (!attention || needsHelp(sim, s)) && [s.email, s.name].some(x => x?.toLowerCase().includes(q))).sort((a, b) => place(a) - place(b))
  const selected = !ended && inspect ? visible.find(s => s.rangeId === inspect && s.readiness === "ready") : undefined
  const close = () => {
    setInspect(undefined)
    document.getElementById("inspect-" + inspect)?.focus()
  }
  return <>
    <section className="grid min-w-0 gap-3" aria-label="Participants">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <h2 className="section-title min-w-0 flex-1">{ended ? "Cleanup and results" : sim.state === "live" ? "Live roster" : "Participants"}</h2>
        <b role="status" className="text-small">{ended ? plural(sim.seats.length, "participant") : `${ready} of ${seats.length} ready`}</b>
      </div>
      {ended && <Cleanup seats={sim.seats} />}
      {job && <CleanupJob key={job.cleanupId} sim={sim} seat={job} close={() => go(old => { old.delete("cleanup"); return old }, { replace: true })} />}
      {!ended && <Bar kind="steps" className="h-3" label="Ranges ready" value={ready} max={seats.length} />}
      {!ended && <p className="text-small text-muted">{preparing > 0 && `${preparing} preparing · `}Ready means deployment finished. Desktop access is unverified.</p>}
      {(sim.seats.length > 5 || issues > 0 || attention) && <div className="flex flex-wrap items-center gap-2">
        <SearchBox className="min-w-0 max-w-sm flex-1" label="Find a participant" value={search} onChange={setSearch} />
        <button className="chip" aria-pressed={attention} onClick={() => setAttention(!attention)}>Needs attention ({issues})</button>
      </div>}
      {!visible.length && <p>No matches. <button className="underline" onClick={() => { setAttention(false); setSearch("") }}>Show everyone</button></p>}
      <Seats sim={sim} scenario={scenario} seats={visible} busy={busy} shown={selected?.rangeId} show={setInspect} repair={repair} />
    </section>
    <div className="grid min-w-0 gap-4">
      {selected && <Machines key={inspect} path={`${base}/${sim.id}/ranges/${inspect}`} name={who(selected)} email={selected.email!} close={close} />}
      {children}
    </div>
  </>
}

function Machines({ path, name, email, close }: { path: string; name: string; email: string; close: () => void }) {
  const query = useQuery({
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
  const failure = query.error ?? query.data?.refusal
  const vms = query.data?.vms
  const narrow = useSyncExternalStore(watchWidth, () => matchMedia(narrowView).matches, () => false)
  useEffect(() => {
    if (!narrow) document.getElementById("close-range")?.focus({ preventScroll: true })
  }, [narrow])
  const content = <section onKeyDown={e => { if (e.key === "Escape" && !narrow) close() }} aria-label={`Machines for ${email}`} className="grid gap-3 [overflow-wrap:anywhere]">
    <div className="flex flex-wrap items-start justify-between gap-2">
      <div><h3 className="name">{name}</h3><p className="text-small text-muted">{email}</p></div>
      {!narrow && <Button id="close-range" variant="plain" size="sm" onClick={close}>Close Range</Button>}
    </div>
    <div className="flex flex-wrap items-center justify-between gap-2 text-small">
      {vms && <span className={query.isError ? "text-gold" : "text-muted"}>{query.isError && "Out of date · "}Checked {minute(new Date(query.dataUpdatedAt).toISOString())}</span>}
      {!failure && <Button variant="normal" size="sm" disabled={query.isFetching} onClick={() => query.refetch()}>{query.isFetching ? "Checking…" : "Refresh"}</Button>}
    </div>
    {query.isPending && <Loading what="machines" />}
    {failure && <ReadError what="Machine status" error={failure} stale={!!vms} onRetry={() => query.refetch()} retrying={query.isFetching} />}
    {vms && !vms.length && <p>Ludus has not reported any machines. Refresh to check again.</p>}
    {vms && <ul className="grid gap-2">{vms.toSorted((a,b) => Number(b.workstation) - Number(a.workstation)).map(vm => <li className="grid gap-2 rounded-md border border-line bg-control p-3" key={vm.name}>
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
  </section>
  return narrow ? <Window side title="Range details" onClose={close}>{content}</Window> :
    <aside className="panel max-h-[calc(100dvh-var(--top)-2rem)] overflow-y-auto">{content}</aside>
}

const narrowView = "(width < 1280px)"
function watchWidth(change: () => void) {
  const media = matchMedia(narrowView)
  media.addEventListener("change", change)
  return () => media.removeEventListener("change", change)
}

function Guide({ id }: { id: number }) {
  const [open, setOpen] = useState(false)
  const query = useQuery({
    queryKey: ["simulation-guide", id],
    queryFn: () => api<InstructorGuide>(base + "/" + id + "/guide"),
    enabled: open,
    gcTime: 0,
  })
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>Instructor guide</summary>
      {open &&
        (query.isError ? (
          <ReadError what="Guide" error={query.error} onRetry={() => query.refetch()} retrying={query.isFetching} />
        ) : query.isPending ? (
          <Loading what="guide" />
        ) : (
          <>
            {query.data.notes && <p className="my-3 whitespace-pre-wrap">{query.data.notes}</p>}
            {query.data.items.map((k) => (
              <div className="my-2 grid gap-1 rounded-md bg-control p-3 text-ui" key={k.key}>
                <b>{k.prompt}</b>
                <p>{k.ask}</p>
                {k.hints.map((hint, i) => (
                  <p key={i}>{hint}</p>
                ))}
                {k.solution && <p className="whitespace-pre-wrap text-accent">{k.solution}</p>}
                <p>{k.verify}</p>
              </div>
            ))}
          </>
        ))}
    </details>
  )
}
