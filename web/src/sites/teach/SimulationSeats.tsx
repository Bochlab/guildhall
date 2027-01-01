import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Ban, Monitor, Play, RefreshCw, Trash2, Undo2, UserMinus } from "lucide-react"
import { useEffect, useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { AddParticipants, RunItem, Scenario, SeatChange, Simulation, SimulationSeat, Status } from "@/api/types"
import { Choice, More, Stats } from "@/components/more"
import { Badge, Bar, Button, Label, Loading, nameOf, Note, type Tone } from "@/components/ui"
import { ConfirmWindow, Window } from "@/components/Window"
import { minute, until } from "@/lib/format"
import { useMe } from "@/shared/me"
import { FaceOf, PeoplePicker, usePickable, useSelection } from "@/shared/Picker"
import { Evidence } from "@/shared/SimulationWork"
import { useRunnerChoices } from "@/shared/WhoRuns"
import { Approval, useRunItems } from "./SeatApproval"
import { base } from "./SimulationList"
import { estimate } from "./schedule"

const stages: Record<string, string> = {
  unallocated: "No Range yet", removed: "Range gone", queued: "In launch queue", launching: "Creating Range", deploying: "Deploying VMs",
  snapshotting: "Saving snapshot", deployed: "Ready", resetting: "Resetting", destroying: "Removing Range", failed: "Failed",
}

export const cleanupLabels: Record<string, string> = {
  removing: "Removing Range", removed: "Removed", absent: "Confirmed absent", stalled: "Needs an Admin",
  retrying: "Retry scheduled", replaced: "Different Range left untouched", unknown: "Removal unverified",
  unallocated: "No Range allocated", cancelled: "Cancelled before allocation",
}

export const who = (s: SimulationSeat) => nameOf(s.email!, s.name)
export const open = (s: SimulationSeat) => s.access === "open"
const face = (s: SimulationSeat) => ({ id: s.personId!, email: s.email!, name: s.name!, avatar: s.avatar! })
const gone = (s: SimulationSeat) => s.cleanup === "removed" || s.cleanup === "absent"

/** Whether whoever runs it has something to do about a participant. */
export function needsHelp(sim: Simulation, s: SimulationSeat) {
  if (sim.state === "ended") return ["stalled", "unknown", "replaced", "retrying", "removing"].includes(s.cleanup ?? "")
  if (s.cleanup === "stalled") return true
  if (!open(s)) return false
  return !!s.help && !s.help.resolved || ["failed", "unknown", "removed", "removing"].includes(s.readiness ?? "") || s.readiness === "unallocated" && sim.state !== "scheduled"
}

function standing(sim: Simulation, s: SimulationSeat): [Tone, string] {
  if (sim.state === "ended") return [gone(s) ? "ok" : needsHelp(sim, s) ? "warn" : "dim", cleanupLabels[s.cleanup ?? ""] ?? "Unverified"]
  if (s.access === "removed") return ["dim", "Taken out"]
  if (s.access === "suspended") return ["warn", "Suspended"]
  if (s.readiness === "failed") return ["bad", "Failed"]
  const word = s.readiness === "unknown" ? "Unverified" : stages[s.state] ?? stages[s.readiness ?? ""] ?? "Unknown"
  return [s.readiness === "ready" ? "ok" : needsHelp(sim, s) || s.readiness === "preparing" ? "warn" : "dim", word]
}

export type Change = "suspend" | "remove" | "restore" | "readmit" | "destroy" | "clear"
type Ask = { op: Change; seat: SimulationSeat; review?: string }

/** One participant: who they are, how their Range is, how far they are, and what can be done for them. */
function Seat({ sim, seat, items, busy, shown, show, repair, ask }: {
  sim: Simulation; seat: SimulationSeat; items: RunItem[]; busy: boolean; shown: boolean; show: () => void; repair: () => void; ask: (op: Change) => void
}) {
  const [params] = useSearchParams()
  const ended = sim.state === "ended", isOpen = open(seat), ready = seat.readiness === "ready"
  const [tone, word] = standing(sim, seat)
  const stage = ended ? undefined : seat.progress
  const waits = needsHelp(sim, seat)
  const failed = !ended && seat.state === "failed", removing = !ended && seat.state === "destroying"
  const graded = !!sim.unit
  const of = <span className="sr-only"> for {seat.email}</span>
  return (
    <li aria-label={seat.email} className={`panel flex min-w-0 flex-col gap-3 ${waits ? "waits" : ""} ${!ended && !isOpen ? "off" : ""} ${shown ? "border-accent!" : ""}`}>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <FaceOf p={face(seat)} size={38} />
        <Badge tone={tone}>{word}</Badge>
      </div>
      {!ended && isOpen && !(sim.state === "scheduled" && !seat.rangeId) && <div className="grid gap-1.5">
        <Bar kind="steps" label={`Launch for ${seat.email}`} text={stage ? word + " · " + stage.says : word}
          value={ready ? 1 : stage ? stage.step / (stage.steps + 1) : seat.readiness === "unallocated" || seat.readiness === "removed" ? 0 : undefined} max={1} />
        <p className="flex flex-wrap justify-between gap-x-3 text-small text-muted">
          <span>{stage ? <>Step {stage.step} of {stage.steps} · <span className="text-ink">{stage.says}</span></> : ready ? "Every machine is deployed" : removing ? "Deploy again once it is gone" : seat.readiness === "removed" ? "Ready to deploy again" : ""}</span>
          {seat.stateSince && <time dateTime={seat.stateSince}>since {minute(seat.stateSince)}</time>}
        </p>
      </div>}
      {!ended && seat.access === "suspended" && <p className="text-small text-muted">They cannot work in it until you give access again.{seat.rangeId ? " Their Range runs on." : ""}</p>}
      {!ended && seat.access === "removed" && <p className="text-small text-muted">Their results stay.{seat.rangeId ? " Their Range still runs, and holds its memory until you destroy it or end the Simulation." : ""}</p>}
      {ended && !isOpen && <p className="text-small text-muted">{seat.access === "removed" ? "Taken out before the end. Their results stay." : "Suspended when it ended."}</p>}
      {ended && seat.cleanup === "removing" && <Bar kind="steps" label={`Removing Range for ${seat.email}`} max={1} />}
      {!ended && isOpen && <SeatHelp sim={sim} seat={seat} />}
      {graded && (sim.state === "live" || ended) && <div className="grid gap-1.5">
        <Evidence seat={seat} />
        {ended && !sim.cancelled && <Review sim={sim} seat={seat} />}
      </div>}
      {(sim.state === "live" || ended) && !sim.cancelled && <Approval sim={sim} seat={seat} items={items} />}
      {(seat.cleanup === "retrying" || seat.retryAt) && <p className="text-small">Automatic retry scheduled for {until(seat.retryAt!)}. {ended ? "Access stays closed." : "A new Range has to wait for it."}</p>}
      {seat.cleanup === "stalled" && <Note tone="warn">{seat.cleanupId ? "Automatic removal stopped. Open the cleanup job to review and retry." : "Automatic removal stopped. Ask an Admin to review this participant’s cleanup job."}</Note>}
      {seat.cleanup === "replaced" && <Note tone="warn">The original Range could not be verified. Ask an Admin to check the inventory.</Note>}
      {failed && isOpen && <Note tone="warn">
        {stage?.says === "Waiting for the VMs to start" ? "Check VM startup and network connectivity with your Admin." :
          "Ask an Admin to check the failed step in Ludus and confirm that this design’s templates and roles are available."}
        {" "}Clear this Range when ready to retry.
      </Note>}
      {seat.problem && !ended && isOpen && <Note tone="warn">{seat.problem}</Note>}
      <div className="mt-auto flex flex-wrap items-center gap-1.5">
        {!!seat.cleanupId && <Link className="text-small underline" to={"?" + new URLSearchParams({ ...Object.fromEntries(params), cleanup: String(seat.cleanupId) })}>Cleanup job{of}</Link>}
        {!ended && ready && <Button variant="normal" size="sm" id={"inspect-" + seat.rangeId} aria-expanded={shown} onClick={show}><Monitor aria-hidden /> {shown ? "Hide Range" : "View Range"}{of}</Button>}
        {!ended && isOpen && sim.state !== "scheduled" && !seat.rangeId && seat.readiness !== "unknown" && (seat.readiness === "removed" ?
          <Button size="sm" variant="edit" disabled={busy} onClick={repair}><RefreshCw aria-hidden /> Replace Range{of}</Button> :
          <Button size="sm" variant="add" disabled={busy} onClick={repair}><Play aria-hidden /> {seat.problem ? "Retry deployment" : "Deploy Range"}{of}</Button>)}
        {failed && <Button size="sm" variant="danger" onClick={() => ask("clear")}><Trash2 aria-hidden /> Clear failed Range{of}</Button>}
        {!ended && seat.access === "suspended" && <Button size="sm" variant="add" onClick={() => ask("restore")}><Undo2 aria-hidden /> Give access again<span className="sr-only"> to {seat.email}</span></Button>}
        {!ended && seat.access === "removed" && <Button size="sm" variant="add" onClick={() => ask("readmit")}><Undo2 aria-hidden /> Bring back<span className="sr-only"> {seat.email}</span></Button>}
        {!ended && (seat.access !== "removed" || !!seat.rangeId && !failed && !removing) && <More small label={<>More{of}</>}>
          {isOpen && <Button size="sm" variant="edit" onClick={() => ask("suspend")}><Ban aria-hidden /> Suspend<span className="sr-only"> {seat.email}</span></Button>}
          {!!seat.rangeId && !failed && !removing && <Button size="sm" variant="danger" onClick={() => ask("destroy")}><Trash2 aria-hidden /> Destroy Range{of}</Button>}
          {seat.access !== "removed" && <Button size="sm" variant="danger" onClick={() => ask("remove")}><UserMinus aria-hidden /> Remove<span className="sr-only"> {seat.email}</span></Button>}
        </More>}
      </div>
    </li>
  )
}

const TITLES: Record<Change, (n: string) => string> = {
  suspend: (n) => `Suspend ${n}?`, remove: (n) => `Remove ${n} from this Simulation?`, restore: (n) => `Give ${n} access again?`,
  readmit: (n) => `Bring ${n} back?`, destroy: (n) => `Destroy the Range of ${n}?`, clear: () => "Clear failed Range?",
}
const DOES: Record<Change, string> = { suspend: "Suspend", remove: "Remove", restore: "Give access again", readmit: "Bring back", destroy: "Destroy Range", clear: "Clear failed Range" }

/** Asks before a change to one participant, and says what it does to their machines, their calendar and their way back. */
function SeatWindow({ sim, scenario, ask, close }: { sim: Simulation; scenario?: Scenario; ask: Ask; close: () => void }) {
  const { op, seat } = ask
  const cache = useQueryClient()
  const [destroy, setDestroy] = useState(false)
  const now = sim.seats.find((s) => s.personId === seat.personId)
  const machines = op === "destroy" || op === "clear"
  // Machines are asked about by their exact Range, and a person by the roster as it was shown.
  const stale = machines ? now?.rangeId !== seat.rangeId || now?.state === "destroying" : ask.review !== sim.review
  const save = useMutation({
    mutationFn: () => machines ? api(`${base}/${sim.id}/ranges/${seat.rangeId}/${op}`, {}) :
      api(`${base}/${sim.id}/seat`, { personId: seat.personId!, access: op === "suspend" ? "suspended" : op === "remove" ? "removed" : "open", destroy, review: ask.review! } satisfies SeatChange),
    onSuccess: close,
    onSettled: () => cache.invalidateQueries({ queryKey: ["simulations"] }),
  })
  const name = who(seat), one = scenario && { vms: scenario.vms, ram: scenario.ram }
  const lost = <p>What is on its machines and was not submitted is lost for good. Results, attempts and everybody else’s Ranges stay.</p>
  const red = op === "remove" || machines
  return (
    <ConfirmWindow safeFirst title={TITLES[op](name)} action={op === "remove" && destroy ? "Remove and destroy Range" : DOES[op]} tone={red ? "danger" : "primary"}
      busy={save.isPending} disabled={stale} onCancel={close} onConfirm={() => save.mutate()}
      extra={op === "remove" && !!seat.rangeId && seat.state !== "destroying" && !stale && <Label className="mt-3 items-start rounded-md border border-line bg-control p-3 font-normal!">
        <input type="checkbox" className="mt-0.5 size-4 flex-none" checked={destroy} onChange={(e) => setDestroy(e.target.checked)} />
        <span><b>Also destroy their Range{one && `: ${one.vms} VMs, ${one.ram} GB`}</b><span className="block text-small text-muted">What is on the machines is lost for good. Without this the Range runs on until you destroy it or end the Simulation.</span></span>
      </Label>}>
      <div className="grid gap-3 [overflow-wrap:anywhere]">
        <FaceOf p={face(seat)} />
        {stale && !save.isPending ? <Note tone="warn" role="alert">{machines ? "This Range changed or is gone already." : "The roster changed."} Close this window and look again.</Note> : <>
          {op === "suspend" && <>
            <p>Their Range, desktop, instructions and Submit close now, also where they are open. An outside connection they set up before, over a VPN, may still reach the machines.</p>
            <p>The Range runs on and keeps their work. The Simulation stays in their calendar, and says that it is paused for them. You can give access again at any time.</p>
          </>}
          {op === "restore" && <p>They work on from where they were{seat.rangeId ? ", in the same Range" : ". They have no Range now: deploy one for them after this"}.</p>}
          {op === "remove" && <>
            <p>They lose access now, and the Simulation leaves their list and calendar. <b>Their attempts and results stay</b>, here and in their Portfolio.</p>
            <p>You can bring them back while it goes on, with the results they had.</p>
          </>}
          {op === "readmit" && <p>The Simulation is in their list and calendar again, with the results they had. {seat.rangeId ? "They get the same Range back." : sim.state === "scheduled" ? "They get a Range with everybody else." : "They have no Range: deploy one for them after this."}</p>}
          {op === "destroy" && <>
            <p>Range {seat.rangeId}{one && `, with ${one.vms} VMs and ${one.ram} GB of memory`}, is destroyed now, and their desktop closes.</p>
            {lost}
            {open(seat) && <p>Once Ludus says that it is gone, <b>Replace Range</b> deploys a clean one{one && `, which takes ${one.vms} VMs and ${one.ram} GB again`}. Until then no other can start for them.</p>}
          </>}
          {op === "clear" && <>
            <p>Remove the failed machines of Range {seat.rangeId}. Any unsaved changes will be lost. Other participants keep their Ranges.</p>
            <p>When removal finishes, choose Replace Range for this participant.</p>
          </>}
        </>}
        {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
      </div>
    </ConfirmWindow>
  )
}

/** Every participant as a card. */
export function Seats({ sim, scenario, seats, busy, shown, show, repair }: {
  sim: Simulation; scenario?: Scenario; seats: SimulationSeat[]; busy: boolean; shown?: number; show: (range?: number) => void; repair: (s: SimulationSeat) => void
}) {
  const [ask, setAsk] = useState<Ask>(), items = useRunItems(sim)
  return <>
    <ul aria-label="Participants" className="grid min-w-0 grid-cols-[repeat(auto-fill,minmax(min(19rem,100%),1fr))] gap-3.5">
      {seats.map((s) => <Seat key={s.personId} sim={sim} seat={s} items={items.filter((x) => x.person.id === s.personId)} busy={busy} shown={!!s.rangeId && s.rangeId === shown} show={() => show(s.rangeId === shown ? undefined : s.rangeId)}
        repair={() => repair(s)} ask={(op) => setAsk({ op, seat: s, review: sim.review })} />)}
    </ul>
    {ask && <SeatWindow key={ask.op + ask.seat.personId} sim={sim} scenario={scenario} ask={ask} close={() => setAsk(undefined)} />}
  </>
}

/** Adds people to a Simulation that is scheduled, being prepared or live, with their Ranges or without. */
export function AddPeople({ sim, scenario, close }: { sim: Simulation; scenario?: Scenario; close: () => void }) {
  const me = useMe(), cache = useQueryClient()
  const role = sim.runners?.by === "role" ? sim.runners.roleId : undefined
  const everybody = usePickable(!role), choices = useRunnerChoices(!!role)
  const [review] = useState(sim.review!)
  const of = useSelection("late")
  const [deploy, setDeploy] = useState(false)
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") })
  const add = useMutation({
    mutationFn: () => api<{ failed: number }>(`${base}/${sim.id}/people`, { people: of.ids, deploy, review } satisfies AddParticipants),
    onSuccess: () => { of.done(); close() },
    onSettled: () => { for (const key of ["simulations", "status"]) void cache.invalidateQueries({ queryKey: [key] }) },
    onError: () => { void (role ? choices : everybody).refetch() },
  })
  const query = role ? choices : everybody
  const list = (role ? choices.data?.roles.find((r) => r.id === role)?.people : everybody.data)?.map((p) => {
    const seat = sim.seats.find((s) => s.personId === p.id)
    return { ...p, why: p.why || (seat && seat.access !== "removed" ? "Takes part already" : undefined) }
  })
  const n = of.ids.length, stale = review !== sim.review && !add.isPending
  const usage = status.data?.usage
  const more = scenario && estimate(n, scenario.vms, scenario.ram, usage?.serverBudgetGB, usage?.ramUsedGB)
  const all = scenario && estimate(sim.seats.filter(open).length + n, scenario.vms, scenario.ram)
  const later = sim.state === "scheduled"
  return (
    <Window big title="Add participants" line={<>To <b className="text-ink">{sim.name}</b>{later ? `, on ${minute(sim.startsAt)}` : ""}. {role ? `It is for the people in ${sim.runners?.role}.` : "Each gets a seat of their own, and sees nothing of the others."}</>} busy={add.isPending} onClose={close}>
      <div className="mt-4 grid gap-5">
        <PeoplePicker query={{ ...query, data: list } as typeof everybody} selection={of} />
        <div className="grid items-start gap-4 lg:grid-cols-2">
          {later ? <Note tone="info">They see it in Learn and in their calendar at once. Their Ranges are prepared with everybody else’s, so nothing starts now.</Note> :
            <fieldset className="grid gap-2">
              <legend className="mb-1.5 text-ui font-semibold">Their Ranges</legend>
              <Choice name="deploy" title="Add only" checked={!deploy} onPick={() => setDeploy(false)}>They see the Simulation in Learn. No machine starts. You deploy each Range when you want.</Choice>
              <Choice name="deploy" title="Add and deploy" checked={deploy} disabled={!scenario?.vms} onPick={() => setDeploy(true)}>{n ? `${n} more ${n === 1 ? "Range starts" : "Ranges start"} now` : "Their Ranges start now"}{sim.state === "live" ? ", and each can work as soon as theirs is ready." : ". Access stays closed until you release it."}</Choice>
            </fieldset>}
          {more && all && <div className="grid gap-2">
            <h3 className="part">{deploy || later ? "What they add" : "What they add once deployed"}</h3>
            <Stats live of={[[n, n === 1 ? "more Range" : "more Ranges"], [more.vms ?? "Unknown", "more VMs"], [more.ram === undefined ? "Unknown" : Number(more.ram.toFixed(1)) + " GB", "more RAM"]]} />
            <p className="text-small text-muted">{sim.seats.filter(open).length + n} seats then take {all.vms ?? "an unknown number of"} VMs and {all.ram === undefined ? "unknown" : Number(all.ram.toFixed(1)) + " GB of"} RAM.{usage?.serverBudgetGB ? ` ${usage.ramUsedGB} of ${usage.serverBudgetGB} GB is in use on the server now.` : ""}</p>
            {!!more.short && <Note tone="warn">There is not enough room now: {Number(more.short.toFixed(1))} GB is missing. {deploy ? "Some Ranges wait in the Launch Queue or are refused." : "Free some before you deploy."}</Note>}
          </div>}
        </div>
        {add.isError && <Note tone="bad" role="alert">{add.error.message}</Note>}
        {stale && <Note tone="warn" role="alert">The roster changed meanwhile. Close this window and look again.</Note>}
        <div className="flex flex-wrap items-center justify-end gap-2">
          {add.isPending && <Loading what="the new seats" />}
          <Button type="button" variant="plain" disabled={add.isPending} onClick={() => { of.done(); close() }}>Cancel</Button>
          <Button type="button" disabled={!n || add.isPending || stale || !me} onClick={() => add.mutate()}>{deploy ? "Add and deploy" : "Add"}{n > 0 && ` ${n}`}</Button>
        </div>
      </div>
    </Window>
  )
}

type Participant = { sim: Simulation; seat: SimulationSeat }
function useResponse({ sim, seat }: Participant) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ action, feedback }: { action: string; feedback?: string }) =>
      api(base + "/" + sim.id + "/help", { action, personId: seat.personId, requested: seat.help?.requested, feedback, previous: seat.feedback }),
    onSettled: () => qc.invalidateQueries({ queryKey: ["simulations", sim.id] }),
  })
}

function SeatHelp({ sim, seat }: Participant) {
  const reply = useResponse({ sim, seat })
  const h = seat.help
  const [now, tick] = useState(() => Date.now())
  useEffect(() => {
    if (!h || h.resolved) return
    const timer = window.setInterval(() => tick(Date.now()), 30000)
    return () => clearInterval(timer)
  }, [h])
  if (!h) return null
  if (h.resolved) return <p className="text-small text-muted">Help resolved · {minute(h.resolved)}</p>
  const minutes = Math.max(0, Math.floor((now - Date.parse(h.requested!)) / 60000))
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-md bg-control p-2.5 text-small">
      <span className="min-w-0"><b className="block text-gold">Asks for help: {h.task}</b>{h.acknowledged ? "Acknowledged" : "Waiting"} · {minutes ? minutes + " min" : "Just now"}</span>
      <Button size="sm" variant="normal" disabled={reply.isPending} onClick={() => reply.mutate({ action: h.acknowledged ? "resolve" : "acknowledge" })}>
        {h.acknowledged ? "Resolve request" : "Acknowledge"}
      </Button>
      {reply.isError && <p role="alert" className="basis-full">{reply.error.message}</p>}
    </div>
  )
}

function Review({ sim, seat }: Participant) {
  const reply = useResponse({ sim, seat })
  const [note, write] = useState(seat.feedback ?? "")
  return (
    <details className="mt-2">
      <summary>Review</summary>
      <label className="grid gap-1">
        Feedback for {who(seat)}
        <textarea className="input" maxLength={4000} value={note} onChange={(e) => write(e.target.value)} />
      </label>
      <Button size="sm" variant="normal" className="mt-2" disabled={!note.trim() || note === seat.feedback || reply.isPending} onClick={() => reply.mutate({ action: "feedback", feedback: note })}>
        Release feedback
      </Button>
      {reply.isError && <p role="alert">{reply.error.message}</p>}
    </details>
  )
}
