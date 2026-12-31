import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Pencil, X } from "lucide-react"
import { useState } from "react"
import { api, ApiError } from "@/api/client"
import type { PickPerson, RunnerChoices, RunnersRequest, SimulationRunners } from "@/api/types"
import { Choice } from "@/components/more"
import { Badge, Button, Label, Loading, nameOf, Note, ReadError } from "@/components/ui"
import { Window } from "@/components/Window"
import { useMe } from "./me"
import { type Face, FaceOf, PersonFinder } from "./Picker"

// Who may run a Simulation: the one place that says it and changes it, for the schedule, the page of the run and Org.

/** What whoever asks may choose from: Classes, Work Roles with their people, and Instructors. */
export const useRunnerChoices = (enabled = true) => useQuery({ queryKey: ["runner-choices"], queryFn: () => api<RunnerChoices>("/api/teach/runners"), enabled })

/** What was chosen. people are those named besides what by says. */
export type Who = { by: string; classId?: number; roleId?: number; people: Face[]; leadId?: number }

export const whoRequest = (w: Who): RunnersRequest => ({ by: w.by, classId: w.classId, roleId: w.roleId, people: w.people.map((p) => p.id), leadId: w.leadId })

const HOW: Record<string, string> = { named: "Named", class: "Instructor of the Class", role: "Trainer of the Work Role", instructors: "Instructor" }

/** Whom a choice lets in, in words. */
export function whoSays(w: Pick<SimulationRunners, "by" | "class" | "role" | "organization">) {
  if (w.by === "class") return `The Instructors of ${w.class || "the Class"}, as the Class has them`
  if (w.by === "role") return `The trainers of ${w.role || "the Work Role"}${w.organization ? ` in ${w.organization}` : ""}, as the role has them`
  return w.by === "instructors" ? "Every Instructor" : "Only the people named"
}

/** Chooses who may run a Simulation. fixed: whoever asks names people, and what it is for stays as it is. */
export function ChooseRunners({ who, set, choices, fixed, me }: { who: Who; set: (w: Who) => void; choices: RunnerChoices; fixed?: boolean; me?: string }) {
  const roles = choices.roles, classes = choices.classes
  const pick = (by: string) => set({ ...who, by, classId: by === "class" ? who.classId ?? classes[0]?.id : undefined, roleId: by === "role" ? who.roleId ?? roles[0]?.id : undefined })
  const others = choices.instructors.map((p): PickPerson => ({ ...p, why: p.email === me ? "You run it already" : who.people.some((x) => x.id === p.id) ? "Named already" : undefined }))
  return (
    <div className="grid min-w-0 gap-3">
      {!fixed && (
        <fieldset className="grid min-w-0 gap-2 sm:grid-cols-2">
          <legend className="mb-1.5 text-ui font-semibold">Who can run it</legend>
          {choices.staff && <Choice name="runs" title="Only people I name" checked={who.by === "named"} onPick={() => pick("named")}>You, and the Instructors you add by name.</Choice>}
          {(classes.length > 0 || who.by === "class") && <Choice name="runs" title="Instructors of a Class" checked={who.by === "class"} onPick={() => pick("class")}>Changes with who teaches the Class.</Choice>}
          {(roles.length > 0 || who.by === "role") && <Choice name="runs" title="Trainers of a Work Role" checked={who.by === "role"} onPick={() => pick("role")}>For the people in the role. Changes with its trainers.</Choice>}
          {choices.staff && <Choice name="runs" title="Every Instructor" checked={who.by === "instructors"} onPick={() => pick("instructors")}>Everybody who teaches here.</Choice>}
        </fieldset>
      )}
      {!fixed && who.by === "class" && (
        <div><Label htmlFor="runs-class" className="mb-1.5">Class</Label>
          <select id="runs-class" className="input" value={who.classId} onChange={(e) => set({ ...who, classId: Number(e.target.value) })}>{classes.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}</select></div>
      )}
      {!fixed && who.by === "role" && (
        <div><Label htmlFor="runs-role" className="mb-1.5">Work Role</Label>
          <select id="runs-role" className="input" value={who.roleId} onChange={(e) => set({ ...who, roleId: Number(e.target.value) })}>{roles.map((r) => <option key={r.id} value={r.id}>{r.name} · {r.organization}</option>)}</select></div>
      )}
      {who.by !== "instructors" && (
        <div className="grid gap-2">
          {who.people.length > 0 && (
            <ul aria-label="Named to run it" className="grid gap-1.5">{who.people.map((p) => (
              <li key={p.id} className="flex items-center gap-2 rounded-md border border-line bg-control px-2.5 py-1.5"><FaceOf p={p} />
                <Button type="button" variant="danger" size="icon-sm" onClick={() => set({ ...who, people: who.people.filter((x) => x.id !== p.id), leadId: who.leadId === p.id ? undefined : who.leadId })}><X aria-hidden /><span className="sr-only">Take out {nameOf(p.email, p.name)}</span></Button></li>
            ))}</ul>
          )}
          {!choices.staff && (choices.instructors.length ? <p className="text-small text-muted">You can name the Instructors of your Organization.</p> :
            fixed && <Note tone="info">No Instructor is in your Organization yet. An Owner can invite one, or make somebody a trainer of the Work Role. An Admin can name anybody who teaches.</Note>)}
          {(choices.staff || choices.instructors.length > 0) && <PersonFinder query={{ data: others } as never} label={who.by === "named" ? "Name an Instructor" : "Name an Instructor, too"} action="Name" onPick={(p) => set({ ...who, people: [...who.people, p] })} />}
        </div>
      )}
    </div>
  )
}

/** Changes who may run a Simulation, and who leads it. staff: whether whoever asks chooses what it is for, too. */
export function WhoWindow({ id, name, runners, staff, onClose }: { id: number; name: string; runners: SimulationRunners; staff: boolean; onClose: () => void }) {
  const me = useMe(), qc = useQueryClient()
  const choices = useRunnerChoices()
  const [review] = useState(runners.review)
  const [who, set] = useState<Who>({ by: runners.by, classId: runners.classId, roleId: runners.roleId, people: runners.people.filter((p) => p.how.includes("named")), leadId: runners.lead?.id })
  const [leave, setLeave] = useState(false)
  const save = useMutation({
    mutationFn: () => api(`/api/teach/simulations/${id}/who`, { ...whoRequest(who), leave, review } satisfies RunnersRequest),
    onSuccess: onClose,
    onSettled: () => { for (const key of ["simulations", "role-runs", "waiting"]) void qc.invalidateQueries({ queryKey: [key] }) },
  })
  const same = who.by === runners.by && who.classId === runners.classId && who.roleId === runners.roleId
  // Who can lead: whoever can run it now and still would, and whoever is named here. Another Class or role brings its own.
  const lead: Face[] = [...new Map([...who.people, ...(same ? runners.people.filter((p) => p.how.some((h) => h !== "named")) : []), ...(runners.lead ? [runners.lead] : [])].map((p) => [p.id, p])).values()]
  const asksLeave = save.error instanceof ApiError && save.error.code === "leave"
  const stale = review !== runners.review
  return (
    <Window title="Who runs it" line={<><b className="text-ink">{name}</b>. Whoever can run it sees who takes part, helps them, adds people and ends it. Nobody else in Teach sees it. Admins always can.</>} busy={save.isPending} onClose={onClose} className="max-w-xl">
      <div className="mt-4 grid gap-4">
        {choices.isPending && <Loading what="who can be chosen" />}
        {choices.isError && <ReadError what="Who can be chosen" error={choices.error} onRetry={() => choices.refetch()} retrying={choices.isFetching} />}
        {choices.data && <>
          {!staff && <p className="text-ui">{whoSays(runners)}.</p>}
          <ChooseRunners who={who} set={(w) => { save.reset(); set(w) }} choices={choices.data} fixed={!staff} />
          {lead.length > 0 && (
            <div>
              <Label htmlFor="runs-lead" className="mb-1.5">Leads it</Label>
              <select id="runs-lead" className="input" value={who.leadId ?? ""} onChange={(e) => set({ ...who, leadId: Number(e.target.value) || undefined })}>
                {!who.leadId && <option value="">Choose who leads</option>}
                {lead.map((p) => <option key={p.id} value={p.id}>{nameOf(p.email, p.name)}{p.email === me?.email ? " (you)" : ""}</option>)}
              </select>
              <p className="mt-1.5 text-small text-muted">Participants see who leads. Open requests for help and the cleanup go with the lead. Grades and results stay.</p>
            </div>
          )}
        </>}
        {asksLeave && <Label className="items-start"><input type="checkbox" className="mt-1 size-4" checked={leave} onChange={(e) => setLeave(e.target.checked)} /> I mean to leave it to them. I lose access at once.</Label>}
        {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
        {stale && !save.isPending && <Note tone="warn" role="alert">Who runs it changed meanwhile. Close this window and look again.</Note>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="plain" disabled={save.isPending} onClick={onClose}>Cancel</Button>
          <Button type="button" disabled={save.isPending || !choices.data || stale} onClick={() => save.mutate()}>Save</Button>
        </div>
      </div>
    </Window>
  )
}

const FEW = 6

/** Who runs a Simulation, with their faces, and the button to change it for whoever may. */
export function WhoRuns({ id, name, runners, staff, className = "panel" }: { id: number; name: string; runners: SimulationRunners; staff: boolean; className?: string }) {
  const [open, setOpen] = useState(false), [all, setAll] = useState(false)
  const people = runners.people.toSorted((a, b) => Number(b.id === runners.lead?.id) - Number(a.id === runners.lead?.id))
  // An Admin may lead one that nobody named them for.
  const led = runners.lead && !people.some((p) => p.id === runners.lead!.id) ? [{ ...runners.lead, how: [] as string[] }, ...people] : people
  return (
    <section className={`${className} grid min-w-0 content-start gap-3`} aria-label={`Who runs ${name}`}>
      <h2 className="section-title">Who runs it</h2>
      {runners.people.length === 0 && <Note tone="warn">Nobody is left who can run it. It goes on as it is until somebody is named.</Note>}
      {runners.left && <p className="text-small text-gold">{nameOf(runners.left.email, runners.left.name)} led it and cannot run it any more.</p>}
      <ul className="grid gap-2.5">{(all ? led : led.slice(0, FEW)).map((p) => (
        <li key={p.id} className="flex items-center gap-2"><FaceOf p={p} line={p.how.length ? p.how.map((h) => HOW[h]).join(" · ") : "Admin"} />{p.id === runners.lead?.id && <Badge tone="info">Leads</Badge>}</li>
      ))}</ul>
      {led.length > FEW && <button type="button" className="w-fit text-small font-semibold text-accent underline" aria-expanded={all} onClick={() => setAll(!all)}>{all ? "Fewer" : `and ${led.length - FEW} more`}</button>}
      <p className="text-small text-muted">{whoSays(runners)}.</p>
      <Button type="button" size="sm" variant="edit" className="w-fit" onClick={() => setOpen(true)}><Pencil aria-hidden /> Change<span className="sr-only"> who runs {name}</span></Button>
      {open && <WhoWindow id={id} name={name} runners={runners} staff={staff} onClose={() => setOpen(false)} />}
    </section>
  )
}
