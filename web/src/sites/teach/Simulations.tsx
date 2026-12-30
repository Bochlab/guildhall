import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowRight, Check, Plus } from "lucide-react"
import { Fragment, useEffect, useState, useSyncExternalStore } from "react"
import { Link, useSearchParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Scenario, Simulation, SimulationPerson, SimulationSeat, VM } from "@/api/types"
import { Badge, nameOf, Button, EmptyState, Input, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { Cell, Table } from "@/shared/Listing"
import { ConfirmWindow, Window } from "@/components/Window"
import { mayEnter } from "@/lib/sites"
import { minute, until } from "@/lib/format"
import { useLive } from "@/shared/live"
import { useReturn } from "@/shared/place"
import { useMe } from "@/shared/me"
import { SearchBox } from "@/shared/SearchBox"

import { base, directory, labels, SimulationList } from "./SimulationList"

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
        <option value="?only=live">Live</option><option value="?only=upcoming">Upcoming</option>
        <option value="?only=history">History</option><option value="?only=attention">Needs attention</option>
      </select>
    </div>}
    <PageHeader title={making ? "New Simulation" : sim?.name ?? "Simulation"} />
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

function Capacity({ scenario, seats }: { scenario: Scenario; seats: number }) {
  return <div className="grid grid-cols-3 gap-2">
    {[`${seats} seat${seats === 1 ? "" : "s"}`, `${scenario.vms * seats} VMs`, `${Number((scenario.ram * seats).toFixed(2))} GB`].map((value, i) =>
      <div key={i} className="grid content-start gap-1 rounded-md border border-line bg-control p-2 sm:p-3">
        <strong className="text-body text-accent">{value}</strong>
        <span className="text-small text-muted">{["Participants", "Including routers", "Total RAM"][i]}</span>
      </div>)}
  </div>
}

function Schedule({ scenarios, initial, close }: { scenarios: Scenario[]; initial: number; close: (id?: number) => void }) {
  const [step, setStep] = useState(0)
  const [sc, setScenario] = useState(scenarios.find(s => s.id === initial && s.vms) ?? scenarios.find(s => s.vms)!)
  const [name, setName] = useState(sc.name)
  const [description, setDescription] = useState(sc.description)
  const [when, setWhen] = useState("")
  const [selected, select] = useState<number[]>([])
  const [search, setSearch] = useState("")
  const [group, setGroup] = useState("")
  const people = useQuery({ queryKey: ["simulation-people"], queryFn: () => api<SimulationPerson[]>(base + "/people") })
  const rows = people.data ?? []
  const classes = [...new Set(rows.flatMap(p => p.classes))].sort()
  const visible = rows.filter(p => (!group || p.classes.includes(group)) && p.email.toLowerCase().includes(search.toLowerCase().trim()))
  const roster = rows.filter(p => selected.includes(p.id))
  const cache = useQueryClient()
  const create = useMutation({
    mutationFn: () => api<{ id: number }>(base, { name: name.trim(), description: description.trim(), startsAt: new Date(when).toISOString(), scenarioId: sc.id, people: selected }),
    onSuccess: async result => { await cache.invalidateQueries({ queryKey: ["simulations"] }); close(result.id) },
  })
  const choose = (id: number) => {
    const next = scenarios.find(s => s.id === id)!
    setScenario(next)
    if (name === sc.name) setName(next.name)
    if (description === sc.description) setDescription(next.description)
  }
  return <div className="mx-auto grid max-w-3xl gap-4">
    <ol className="flex items-center justify-between gap-2" aria-label="Scheduling steps">{["Details", "People", "Review"].map((text, i) =>
      <li key={text} className="flex items-center gap-2 text-small font-bold text-muted aria-current:text-accent" aria-current={step === i ? "step" : undefined}>
        <span className="grid size-7 place-items-center rounded-full border border-current">{i < step ? <Check size={16} /> : i + 1}</span>{text}
      </li>)}</ol>
    <section className="panel grid min-w-0 gap-4 [overflow-wrap:anywhere]">
      {step === 0 ? <>
        <h2>What are you running?</h2>
        <label className="grid gap-1">Scenario<select className="input" value={sc.id} onChange={e => choose(Number(e.target.value))}>
          {scenarios.map(s => <option key={s.id} value={s.id} disabled={!s.vms}>{s.name} · {s.target}</option>)}
        </select></label>
        <label className="grid gap-1">Simulation name<Input value={name} maxLength={160} onChange={e => setName(e.target.value)} /></label>
        <label className="grid gap-1">Description and instructions<textarea className="input min-h-28" value={description} maxLength={8000} onChange={e => setDescription(e.target.value)} /></label>
        <label className="grid gap-1">Start time<Input type="datetime-local" value={when} onChange={e => setWhen(e.target.value)} /></label>
        <p className="text-small text-muted">Local time · {Intl.DateTimeFormat().resolvedOptions().timeZone}. Participants see their own time. You control when to release.</p>
      </> : step === 1 ? <>
        <h2>Who’s joining?</h2>
        <p>Choose people or filter by Class and add everyone shown. The roster stays fixed when Class membership changes.</p>
        <div className="flex flex-wrap gap-2">
          <SearchBox className="min-w-0 flex-1" label="Find people" value={search} onChange={setSearch} />
          <select className="input w-auto max-w-full" aria-label="Class" value={group} onChange={e => setGroup(e.target.value)}>
            <option value="">All Classes</option>{classes.map(c => <option key={c}>{c}</option>)}
          </select>
        </div>
        {people.isPending && <Loading what="accounts" />}
        {people.isError && <ReadError what="Participants" error={people.error} onRetry={() => people.refetch()} retrying={people.isFetching} />}
        <div className="flex flex-wrap items-center gap-2">
          <b className="mr-auto">{selected.length} selected</b>
          <Button variant="normal" size="sm" onClick={() => select([...new Set([...selected, ...visible.map(p => p.id)])])}>Add all shown ({visible.length})</Button>
          <Button variant="plain" size="sm" onClick={() => select([])}>Clear</Button>
        </div>
        <div className="max-h-72 divide-y divide-border overflow-auto">
          {visible.map(p => <label key={p.id} className="flex cursor-pointer items-center gap-3 py-3">
            <input className="size-5 shrink-0" type="checkbox" aria-label={p.email} checked={selected.includes(p.id)} onChange={e => select(e.target.checked ? [...selected, p.id] : selected.filter(id => id !== p.id))} />
            <span>{p.email}<span className="block text-small text-muted">{p.classes.join(", ")}</span></span>
          </label>)}
          {people.isSuccess && !visible.length && <p>No matching accounts.</p>}
        </div>
      </> : <>
        <h2>{name}</h2><p>{sc.target} · {minute(new Date(when).toISOString())}</p>
        <Capacity scenario={sc} seats={roster.length} />
        <p>{description}</p><details><summary>Review participants ({roster.length})</summary>{roster.map(p => <p key={p.id}>{p.email}</p>)}</details>
        <Note tone="info">Scheduling adds this Simulation to each participant’s calendar. It uses no capacity until you prepare or start.</Note>
        {create.isError && <Note tone="bad" role="alert">{create.error.message}</Note>}
      </>}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Button variant="plain" disabled={create.isPending} onClick={() => step ? setStep(step - 1) : close()}>{step ? "Back" : "Cancel"}</Button>
        <Button disabled={step === 0 ? !name.trim() || !description.trim() || !when : !people.isSuccess || !selected.length || roster.length !== selected.length || create.isPending} onClick={() => step === 2 ? create.mutate() : setStep(step + 1)}>
          {["Choose participants", "Review capacity", "Schedule Simulation"][step]}<ArrowRight aria-hidden />
        </Button>
      </div>
    </section>
  </div>
}

const actions = { partial: "Release ready seats", replace: "Replace Range", retry: "Retry deployment", first: "Deploy Range", deploy: "Prepare Ranges", launch: "Deploy and start now", release: "Release Simulation", end: "End Simulation" }
type Action = keyof typeof actions
type Decision = { op: Action; review?: string; seat?: SimulationSeat }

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
    <p>{count} new {count === 1 ? "Range" : "Ranges"} for {seats.map(s => s.email).join(", ")}.</p>
    <p>{caps.length ? caps.join(" · ") + ". Seats may queue or exceed a limit." : "No configured Range limits."}</p>
    {!!limits?.budget && scenario.ram * count > limits.budget && <Note tone="warn">These Ranges cannot all fit within the server budget.</Note>}
  </>
}

function Run({ sim, scenario }: { sim: Simulation; scenario?: Scenario }) {
  const [ask, setAsk] = useState<Decision>()
  const cache = useQueryClient()
  const action = useMutation({
    mutationFn: ({ op, review, seat }: Decision) => {
      const path = seat ? "deploy" : op === "release" || op === "partial" ? "launch" : op
      return api<{ failed: number }>(`${base}/${sim.id}/${path}`, { review, personId: seat?.personId, partial: op === "partial" })
    },
    onSettled: () => cache.invalidateQueries({ queryKey: ["simulations"] }),
  })
  const ready = sim.seats.filter(s => s.readiness === "ready").length
  const scheduled = sim.state === "scheduled"
  const ended = sim.state === "ended"
  const live = sim.state === "live"
  const available = !!scenario?.vms
  const release = sim.state === "preparing" && ready === sim.seats.length
  const partial = sim.state === "preparing" && !scenario?.courseId && ready > 0 && !release &&
    sim.seats.every(s => ["ready", "removed", "failed", "unallocated"].includes(s.readiness ?? ""))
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
    ended ? "Access closed. Results stay here after cleanup." : "Access is closed. Release when every Range is ready."
  return <div className="grid min-w-0 gap-4 [overflow-wrap:anywhere]">
    <section className="panel grid gap-3">
      <div className="flex flex-wrap items-center gap-2"><Badge tone={live ? "ok" : "dim"}>{labels[sim.state]}</Badge><span className="text-small text-muted">{minute(sim.startsAt)}</span></div>
      <details open={scheduled}><summary>{scenario?.target ?? "Instructions"}</summary>
        <p className="my-2 whitespace-pre-wrap">{sim.description}</p>
        {scenario && available && <Capacity scenario={scenario} seats={sim.seats.length} />}
      </details>
      {!ended && !available && <Note tone="warn">This release is unavailable. Choose another published Scenario for a new Simulation.</Note>}
      <p>{summary}</p>
      <div className="flex flex-wrap gap-2">
        {scheduled && <Button disabled={!available || action.isPending} onClick={() => prompt("deploy")}>{actions.deploy}</Button>}
        {scheduled && !scenario?.courseId && <Button disabled={!available || action.isPending} variant="normal" onClick={() => prompt("launch")}>{actions.launch}</Button>}
        {partial && <Button disabled={!available || action.isPending} variant="normal" onClick={() => prompt("partial")}>{actions.partial}</Button>}
        {release && <Button disabled={!available || action.isPending} onClick={() => prompt("release")}>{actions.release}</Button>}
        {!ended && <Button disabled={action.isPending} variant="plain" className="text-danger" onClick={() => prompt("end")}>{actions.end}</Button>}
      </div>
      {action.isPending && <p role="status">{action.variables.op === "end" ? "Closing access…" : action.variables.op === "release" ? "Opening access…" : "Preparing seats. Watch each participant below."}</p>}
      {action.isError && <Note tone="bad" role="alert">{action.error.message} Check the roster before retrying.</Note>}
      {!!action.data?.failed && <Note tone="warn" role="status">Some seats need attention. Check the roster before retrying.</Note>}
    </section>
    <Roster key={ended ? "cleanup" : "running"} sim={sim} ready={ready} busy={!available || action.isPending} repair={seat =>
      prompt(seat.readiness === "removed" ? "replace" : seat.problem ? "retry" : "first", seat)} />
    {ask && <ConfirmWindow safeFirst title={actions[ask.op] + "?"} action={actions[ask.op]} busy={action.isPending} disabled={stale} tone={ask.op === "end" ? "danger" : "primary"} onCancel={() => setAsk(undefined)} onConfirm={() => { setAsk(undefined); action.mutate(ask) }}>
      <div className="grid gap-3 [overflow-wrap:anywhere]"><b>{sim.name}</b>
        {stale ? <Note tone="warn" role="alert">The roster changed. Cancel and review the current seats.</Note> :
          ask.op === "end" ? <p>Close access now and destroy this Simulation’s Ranges. Unsaved VM changes will be lost. Graded attempts stay recorded. Guildhall closes browser sessions. External VPN or desktop connections may still work until the machines are removed.</p> :
          ask.op === "partial" ? <>
            <p>Start practice now, before everyone is ready? Only {sim.seats.filter(s => s.readiness === "ready").map(s => s.email).join(", ")} can join now.</p>
            <p>Still waiting for repair: {sim.seats.filter(s => s.readiness !== "ready").map(s => s.email).join(", ")}. Their access opens as each new Range becomes ready.</p>
          </> : ask.op === "release" ? <>
            <p>Open access before the scheduled start at {minute(sim.startsAt)}?</p>
            <p>Notify {sim.seats.map(s => s.email).join(", ")} in Learn. Everyone keeps their prepared machines.</p>
          </> : <>
            {scenario && <Allocation sim={sim} scenario={scenario} seats={ask.seat ? [ask.seat] : sim.seats} />}
            {ask.seat && <p>Other participants keep their machines. Graded attempts stay recorded. A new Range starts with a clean disk.</p>}
            {ask.op === "launch" ? <p>Start untimed practice now. Each participant can join as their Range becomes ready.</p> :
              !live && <Note tone="warn">Access stays closed in Guildhall. An existing Ludus or WireGuard connection may still reach prepared machines. Verify isolation before a timed exercise.</Note>}
          </>}
      </div>
    </ConfirmWindow>}
  </div>
}

const stages: Record<string, string> = {
  unallocated: "Unallocated", removed: "Removed", queued: "In launch queue", launching: "Creating Range", deploying: "Deploying VMs",
  snapshotting: "Saving snapshot", deployed: "Ready", resetting: "Resetting",
  destroying: "Removing Range", failed: "Failed",
}

const cleanupLabels: Record<string, string> = {
  removing: "Removing Range", removed: "Removed", absent: "Confirmed absent", stalled: "Needs an Admin",
  retrying: "Retry scheduled", replaced: "Different Range left untouched", unknown: "Removal unverified",
  unallocated: "No Range allocated", cancelled: "Cancelled before allocation",
}

function Cleanup({ seats }: { seats: SimulationSeat[] }) {
  const allocated = seats.filter(s => s.cleanup !== "unallocated" && s.cleanup !== "cancelled")
  const done = allocated.filter(s => s.cleanup === "removed" || s.cleanup === "absent").length
  const total = allocated.length
  if (!total) return <p role="status">No Ranges to remove.</p>
  return <div className="grid gap-2">
    <b role="status">{done} of {total} {total === 1 ? "Range" : "Ranges"} removed</b>
    <progress className="prog h-3 w-full" aria-label="Ranges removed" value={done} max={total} />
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

function Roster({ sim, ready, busy, repair }: { sim: Simulation; ready: number; busy: boolean; repair: (seat: SimulationSeat) => void }) {
  const [params, go] = useSearchParams()
  const job = sim.seats.find(s => s.cleanupId && s.cleanupId === Number(params.get("cleanup")))
  const [inspect, setInspect] = useState<number>()
  const [attention, setAttention] = useState(false)
  const [search, setSearch] = useState("")
  const ended = sim.state === "ended"
  const needsHelp = (s: SimulationSeat) => ended ? ["stalled", "unknown", "replaced", "retrying", "removing"].includes(s.cleanup ?? "") : (s.readiness === "failed" || s.readiness === "unknown" || s.readiness === "removed" ||
    s.readiness === "removing" || (s.readiness === "unallocated" && sim.state !== "scheduled"))
  const preparing = sim.seats.filter(s => s.readiness === "preparing").length
  const issues = sim.seats.filter(needsHelp).length
  const visible = sim.seats.filter(s => (!attention || needsHelp(s)) && s.email?.toLowerCase().includes(search.toLowerCase().trim()))
  const selected = !ended && inspect ? visible.find(s => s.rangeId === inspect && s.readiness === "ready") : undefined
  const close = () => {
    setInspect(undefined)
    document.getElementById("inspect-" + inspect)?.focus()
  }
  return <section className="grid min-w-0 gap-3" aria-label="Participants">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h3 className="section-title">{ended ? "Cleanup and results" : sim.state === "live" ? "Live roster" : "Launch progress"}</h3>
      <b role="status" className="text-small">{ended ? sim.seats.length + " participants" : `${ready} of ${sim.seats.length} ready`}</b>
    </div>
    {ended && <Cleanup seats={sim.seats} />}
    {job && <CleanupJob key={job.cleanupId} sim={sim} seat={job} close={() => go(old => { old.delete("cleanup"); return old }, { replace: true })} />}
    {!ended && <p className="text-small text-muted">{preparing > 0 && `${preparing} preparing · `}Ready means deployment finished. Desktop access is unverified. Last change tracks Range state. Help requests are not recorded.</p>}
    {!ended && <progress className="prog h-3 w-full" aria-label="Ranges ready" value={ready} max={sim.seats.length} />}
    {(sim.seats.length > 5 || issues > 0 || attention) && <div className="flex flex-wrap items-center gap-2">
      <SearchBox className="min-w-0 flex-1" label="Find a participant" value={search} onChange={setSearch} />
      <button className="chip" aria-pressed={attention} onClick={() => setAttention(!attention)}>Needs attention ({issues})</button>
    </div>}
    {!visible.length && <p>No matches. <button className="underline" onClick={() => { setAttention(false); setSearch("") }}>Show everyone</button></p>}
    <div className={`grid min-w-0 items-start gap-4 ${selected ? "xl:grid-cols-[minmax(0,1fr)_minmax(18rem,28%)]" : ""}`}>
      {visible.length > 0 && <Table label="Participant comparison" className="sim-seats" head={["Participant", ended ? "Cleanup" : "Readiness", "Progress", "Last change", ...(!ended ? ["Help age"] : []), "Result", null]}>
        {visible.map(seat => {
          const open = seat === selected
          const deployed = seat.readiness === "ready"
          const stage = ended ? undefined : seat.progress
          const status = ended ? cleanupLabels[seat.cleanup ?? ""] ?? "Unverified" : seat.readiness === "unknown" ? "Unverified" : stages[seat.state] ?? stages[seat.readiness ?? ""] ?? "Unknown"
          const path = `${base}/${sim.id}/ranges/${seat.rangeId}`
          const warning = seat.retryAt || ["stalled", "replaced"].includes(seat.cleanup ?? "") || !ended && (seat.state === "failed" || seat.problem)
          return <Fragment key={seat.personId}>
            <tr className={open ? "bg-active shadow-[inset_3px_0_var(--green)]" : ""}>
              <td>
                <b className="block text-body">{nameOf(seat.email!)}</b>
                <span className="text-small text-muted">{seat.email}</span>
              </td>
              <Cell label={ended ? "Cleanup" : "Readiness"}>
                <Badge tone={needsHelp(seat) ? "warn" : deployed || seat.cleanup === "removed" || seat.cleanup === "absent" ? "ok" : "dim"}>{status}</Badge>
              </Cell>
              <Cell label="Progress">
                {stage && <span className="text-small">Step {stage.step} of {stage.steps}</span>}
                {ended ? seat.cleanup === "removing" ? <progress className="prog w-full" aria-label={`Removing Range for ${seat.email}`} /> :
                  <span>{seat.cleanup === "removed" || seat.cleanup === "absent" ? "Confirmed" : needsHelp(seat) ? "Unconfirmed" : "No allocation"}</span> :
                  <progress className={`prog w-full ${needsHelp(seat) ? "hot" : ""}`} aria-label={`Launch for ${seat.email}`} aria-valuetext={stage ? status + " · " + stage.says : status}
                    value={deployed ? 1 : stage ? stage.step / (stage.steps + 1) : seat.readiness === "unallocated" ? 0 : undefined} max={1} />}
                {stage && <p className="text-small">{stage.says}</p>}
              </Cell>
              <Cell label="Last change">{seat.stateSince ? <time dateTime={seat.stateSince}>{minute(seat.stateSince)}</time> : "Unknown"}</Cell>
              {!ended && <Cell label="Help age"><span className="text-muted">Unavailable</span></Cell>}
              <Cell label="Result">{seat.total ? <b>{seat.points ?? 0} / {seat.total} points</b> : sim.unit ? "No grade" : "Practice"}</Cell>
              <td>
                {!!seat.cleanupId && <Link className="text-small underline" to={"?" + new URLSearchParams({ ...Object.fromEntries(params), cleanup: String(seat.cleanupId) })}>Cleanup job<span className="sr-only"> for {seat.email}</span></Link>}
                {!ended && deployed && <Button variant="normal" size="sm" id={"inspect-" + seat.rangeId} aria-expanded={open} onClick={() => setInspect(open ? undefined : seat.rangeId)}>
                  {open ? "Hide Range" : "View Range"}<span className="sr-only"> for {seat.email}</span>
                </Button>}
                {!ended && sim.state !== "scheduled" && !seat.rangeId && seat.readiness !== "unknown" &&
                  <Button size="sm" variant="normal" disabled={busy} onClick={() => repair(seat)}>
                    {seat.readiness === "removed" ? actions.replace : seat.problem ? actions.retry : actions.first}
                    <span className="sr-only"> for {seat.email}</span>
                  </Button>}
                {!ended && seat.state === "failed" && <ClearFailed key={path} path={path} seat={seat} />}
              </td>
            </tr>
            {warning && <tr><td colSpan={ended ? 6 : 7}>
              {seat.retryAt && <p className="text-small">Automatic retry scheduled for {until(seat.retryAt)}. Access stays closed.</p>}
              {seat.cleanup === "stalled" && <Note tone="warn">{seat.cleanupId ? "Automatic removal stopped. Open the cleanup job to review and retry." : "Automatic removal stopped. Ask an Admin to review this participant’s cleanup job."}</Note>}
              {seat.cleanup === "replaced" && <Note tone="warn">The original Range could not be verified. Ask an Admin to check the inventory.</Note>}
              {seat.state === "failed" && !ended && <Note tone="warn">
                {stage?.says === "Waiting for the VMs to start" ? "Check VM startup and network connectivity with your Admin." :
                  "Ask an Admin to check the failed step in Ludus and confirm that this design’s templates and roles are available."}
                {" "}Clear this Range when ready to retry.
              </Note>}
              {seat.problem && !ended && <Note tone="warn">{seat.problem}</Note>}
            </td></tr>}
          </Fragment>
        })}
      </Table>}
      {selected && <Machines key={inspect} path={`${base}/${sim.id}/ranges/${inspect}`} email={selected.email!} close={close} />}
    </div>
  </section>
}

function ClearFailed({ path, seat }: { path: string; seat: SimulationSeat }) {
  const [ask, setAsk] = useState(false)
  const cache = useQueryClient()
  const clear = useMutation({
    mutationFn: () => api(path + "/clear", {}),
    onSuccess: () => cache.invalidateQueries({ queryKey: ["simulations"] }),
  })
  return <>
    <Button variant="normal" size="sm" onClick={() => setAsk(true)}>Clear failed Range</Button>
    {ask && <ConfirmWindow safeFirst title="Clear failed Range?" action="Clear failed Range" tone="danger" busy={clear.isPending} onCancel={() => setAsk(false)} onConfirm={() => clear.mutate()}>
      <p>Remove the failed machines for {seat.email}. Any unsaved changes will be lost. Other participants keep their Ranges.</p>
      <p>When removal finishes, choose Replace Range for this participant.</p>
      {clear.isError && <Note role="alert" tone="bad">{clear.error.message}</Note>}
    </ConfirmWindow>}
  </>
}

function Machines({ path, email, close }: { path: string; email: string; close: () => void }) {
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
      <div><h3 className="text-lead font-bold text-green">{nameOf(email)}</h3><p className="text-small text-muted">{email}</p></div>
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
    <aside className="panel sticky top-[calc(var(--top)+1rem)] max-h-[calc(100dvh-var(--top)-2rem)] overflow-y-auto">{content}</aside>
}

const narrowView = "(width < 1280px)"
function watchWidth(change: () => void) {
  const media = matchMedia(narrowView)
  media.addEventListener("change", change)
  return () => media.removeEventListener("change", change)
}
