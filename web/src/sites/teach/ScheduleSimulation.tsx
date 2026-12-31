import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowRight, CalendarDays, Check, Users } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { useNavigate, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Scenario, Status } from "@/api/types"
import { Stats } from "@/components/more"
import { Badge, Button, Input, Loading, Note, ReadError } from "@/components/ui"
import { until } from "@/lib/format"
import { isStaff } from "@/lib/sites"
import { useMe } from "@/shared/me"
import { FaceOf, PeoplePicker, usePickable, useSelection } from "@/shared/Picker"
import { ChooseRunners, useRunnerChoices, type Who, whoRequest, whoSays } from "@/shared/WhoRuns"
import { base } from "./SimulationList"
import { estimate, localStart } from "./schedule"

export function Capacity({ scenario, seats }: { scenario: Scenario; seats: number }) {
  const { vms, ram } = estimate(seats, scenario.vms, scenario.ram)
  return <Stats live of={[[`${seats} seat${seats === 1 ? "" : "s"}`, "Participants"], [vms === undefined ? "Unknown" : vms + " VMs", "Including routers"], [ram === undefined ? "Unknown" : Number(ram.toFixed(2)) + " GB", "Total RAM"]]} />
}

function Plan({ scenario, seats, startsAt }: { scenario: Scenario; seats: number; startsAt?: string }) {
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") })
  const usage = status.isSuccess ? status.data.usage : undefined
  const { short, ram, vms } = estimate(seats, scenario.vms, scenario.ram, usage?.serverBudgetGB, usage?.ramUsedGB)
  return <aside aria-label="Simulation plan" className="panel grid min-w-0 gap-3 max-sm:gap-1.5 max-sm:p-3 lg:sticky lg:top-[calc(var(--top)+1rem)]">
    <div>
      <h2 className="section-title mb-2 max-sm:sr-only">Simulation plan</h2>
      <div className="flex flex-wrap items-center gap-2"><b className="font-display text-lead">{scenario.name}</b><Badge tone="dim">{scenario.style === "course" ? "Course Lab" : scenario.courseId ? "Untimed CTF" : "Untimed practice"}</Badge></div>
      <p className="text-small text-muted">{scenario.target}</p>
    </div>
    <div className="flex items-start gap-2"><CalendarDays className="mt-1 size-4 shrink-0 text-green" aria-hidden />
      <div>{startsAt ? until(startsAt) : "Choose a start time"}<div className="text-small text-muted">{Intl.DateTimeFormat().resolvedOptions().timeZone}</div></div>
    </div>
    <Capacity scenario={scenario} seats={seats} />
    {vms === undefined || ram === undefined ? <Note tone="warn">Resource cost is unknown. Check the Scenario before preparing Ranges.</Note> :
      short && seats ? <Note tone="warn">Insufficient capacity. This group needs {Number(short.toFixed(2))} GB more than the remaining budget.</Note> :
        <p className="text-small text-muted">{!usage ? "Current capacity unknown." : usage.serverBudgetGB ?
          `${usage.ramUsedGB} of ${usage.serverBudgetGB} GB in use. Capacity can change.` : "No RAM budget set. Available capacity is unknown."}</p>}
    {status.isError && <ReadError what="Range budget" error={status.error} onRetry={() => status.refetch()} retrying={status.isFetching} />}
  </aside>
}

const steps = ["Details", "People", "Review"]
const headings = ["Set the schedule", "Choose participants", "Review invitations"]

export function Schedule({ scenarios, initial, close }: { scenarios: Scenario[]; initial: number; close: (id?: number) => void }) {
  const [params, go] = useSearchParams()
  const navigate = useNavigate()
  const [scenarioId, setScenario] = useState(initial || scenarios.find(s => s.vms)!.id)
  const sc = scenarios.find(s => s.id === scenarioId)
  const [name, setName] = useState(sc?.name ?? "")
  const [description, setDescription] = useState(sc?.description ?? "")
  const [when, setWhen] = useState("")
  const startsAt = localStart(when)
  const of = useSelection("participants"), selected = of.ids
  const me = useMe(), staff = isStaff(me)
  const choices = useRunnerChoices()
  const [picked, setWho] = useState<Who>()
  // A trainer schedules for a Work Role they train, which is what they start with.
  const who: Who = picked ?? (staff ? { by: "named", people: [] } : { by: "role", roleId: choices.data?.roles[0]?.id, people: [] })
  const role = who.by === "role" ? choices.data?.roles.find((r) => r.id === who.roleId) : undefined
  // Browser Back changes the step. A reload starts fresh without saving account details in history.
  const details = sc?.vms && startsAt && name.trim() && description.trim() && (who.by !== "role" || role) && (who.by !== "class" || who.classId)
  const step = !details ? 0 : params.get("step") === "review" && selected.length ? 2 : params.get("step") === "people" ? 1 : 0
  useEffect(() => {
    if (!step && params.has("step")) go({ scenario: String(scenarioId) }, { replace: true })
  }, [step, params, go, scenarioId])
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => { heading.current?.focus() }, [step])
  const everybody = usePickable(step > 0 && staff && who.by !== "role")
  const people = who.by === "role" ? { ...choices, data: role?.people } as typeof everybody : everybody
  const rows = people.data ?? []
  const chosen = new Set(selected)
  const roster = rows.filter(p => chosen.has(p.id) && !p.why)
  const cache = useQueryClient()
  const create = useMutation({
    mutationFn: () => api<{ id: number }>(base, { name: name.trim(), description: description.trim(), startsAt, scenarioId, people: selected, who: whoRequest(who) }),
    onSuccess: async result => { await cache.invalidateQueries({ queryKey: ["simulations"] }); close(result.id) },
    onError: () => people.refetch(),
  })
  const choose = (id: number) => {
    const next = scenarios.find(s => s.id === id)!
    setScenario(id)
    if (!name || name === sc?.name) setName(next.name)
    if (!description || description === sc?.description) setDescription(next.description)
  }
  const outside = people.isSuccess && role ? of.list.filter(p => !rows.some(x => x.id === p.id)) : []
  const missing = people.isSuccess && roster.length !== chosen.size
  return <div className="mx-auto grid max-w-6xl gap-4 [overflow-wrap:anywhere] lg:grid-cols-[minmax(0,1.55fr)_minmax(21rem,1fr)] lg:items-start">
    <ol className="flex items-center justify-between gap-2 lg:col-span-2" aria-label="Scheduling steps">{steps.map((text, i) =>
      <li key={text} className={`flex flex-1 items-center justify-center gap-2 border-b-2 pb-3 text-small font-bold ${step === i ? "border-green text-green" : "border-line text-muted"}`} aria-current={step === i ? "step" : undefined}>
        <span className={`grid size-7 place-items-center rounded-full border border-current ${step === i ? "bg-green text-control" : ""}`}>{i < step ? <Check size={16} aria-hidden /> : i + 1}</span>{text}
      </li>)}</ol>
    {sc && <Plan scenario={sc} seats={chosen.size} startsAt={startsAt} />}
    <section className="panel grid min-w-0 gap-4 max-sm:gap-2 max-sm:p-3 lg:col-start-1 lg:row-start-2">
      <h2 ref={heading} tabIndex={-1} className="section-title">{headings[step]}</h2>
      {step === 0 ? <>
        {!sc?.vms && <Note tone="warn">This Scenario is unavailable. Choose another published release.</Note>}
        <label className="grid min-w-0 gap-1">Scenario<select className="input min-w-0" value={sc?.id ?? ""} onChange={e => choose(Number(e.target.value))}>
          {!sc && <option disabled value="">Select a Scenario</option>}
          {scenarios.map(s => <option key={s.id} value={s.id} disabled={!s.vms}>{s.name} · {s.target}</option>)}
        </select></label>
        <label className="grid gap-1">Simulation name<Input value={name} maxLength={160} onChange={e => setName(e.target.value)} /></label>
        <label className="grid gap-1">Start time<Input type="datetime-local" value={when} onChange={e => setWhen(e.target.value)} /></label>
        {when && !startsAt && <Note tone="warn">Choose a valid local time. Check for a clock change on this date.</Note>}
        <p className="text-small text-muted">Participants see their local time. You open access. Timed runs are unavailable because existing connections may reach prepared machines.</p>
        <label className="grid gap-1">Description and instructions<textarea className="input min-h-28" value={description} maxLength={8000} onChange={e => setDescription(e.target.value)} /></label>
        {choices.isPending && <Loading what="who can run it" />}
        {choices.isError && <ReadError what="Who can run it" error={choices.error} onRetry={() => choices.refetch()} retrying={choices.isFetching} />}
        {choices.data && (!staff && !choices.data.roles.length ? <Note tone="warn">You train no Work Role now, so there is nobody to schedule a Simulation for.</Note> :
          <ChooseRunners who={who} set={setWho} choices={choices.data} me={me?.email} />)}
      </> : <>
        {step === 2 && people.isPending && <Loading what="accounts" />}
        {step === 2 && people.isError && <ReadError what="Participants" error={people.error} onRetry={() => people.refetch()} retrying={people.isFetching} />}
        {outside.length > 0 ? <Note tone="warn">{outside.map(p => p.email).join(", ")} {outside.length === 1 ? "is" : "are"} not in {role!.name}, which this Simulation is for. <button type="button" className="font-semibold underline" onClick={() => of.drop(outside.map(p => p.id))}>Take them out</button></Note> : missing && <Note tone="warn">An account is no longer available. Clear the selection and choose active participants again.</Note>}
        {step === 1 ? <>
          <PeoplePicker query={people} selection={of} line={role ? `The people in ${role.name}. Whoever you pick gets a seat; you can add others later, also while it runs.` : "These people get a seat, and nobody else: whoever joins or leaves a Class later changes nothing here. You can add others later, also while it runs."} />
        </> : <>
          <div><h3 className="name">{name}</h3><p className="mt-1 whitespace-pre-wrap">{description}</p></div>
          <div>
            <h3 className="part mb-2 flex items-center gap-2"><Users className="size-4 text-green" aria-hidden />Participants ({roster.length})</h3>
            <ul className="grid max-h-56 gap-2 overflow-auto">{roster.map(p => <li key={p.id}><FaceOf p={p} /></li>)}</ul>
          </div>
          <div>
            <h3 className="part mb-2">Who runs it</h3>
            <p className="text-ui">{whoSays({ by: who.by, class: choices.data?.classes.find(c => c.id === who.classId)?.name, role: role?.name, organization: role?.organization })}. {me && "You lead it."}</p>
            {who.people.length > 0 && <ul className="mt-2 grid gap-2">{who.people.map(p => <li key={p.id}><FaceOf p={p} /></li>)}</ul>}
          </div>
          <Note tone="info">Schedule Simulation sends a Learn invitation and adds one calendar entry per person. No Ranges start or reserve capacity until you prepare or launch.</Note>
          {create.isError && <Note tone="bad" role="alert">{create.error.message}</Note>}
        </>}
      </>}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Button variant="plain" disabled={create.isPending} onClick={() => step ? navigate(-1) : close()}>{step ? "Back" : "Cancel"}</Button>
        <Button key={step} type="button" disabled={!details || step > 0 && (!people.isSuccess || !selected.length || missing || create.isPending)}
          onClick={() => step === 2 ? create.mutate() : go({ scenario: String(scenarioId), step: step ? "review" : "people" })}>
          {["Choose participants", "Review capacity", "Schedule Simulation"][step]}<ArrowRight aria-hidden />
        </Button>
      </div>
    </section>
  </div>
}
