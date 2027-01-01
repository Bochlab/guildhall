import { useMutation, useQuery } from "@tanstack/react-query"
import { type ReactNode, useEffect, useState } from "react"
import { api } from "@/api/client"
import type { Change, ChangeRequest, Organization, OrgPage, PickPerson, RoleBrief, WorkRole } from "@/api/types"
import { Choice } from "@/components/more"
import { Button, Label, nameOf, Note } from "@/components/ui"
import { FormWindow, Window } from "@/components/Window"
import { people } from "@/lib/course"
import { titleOf } from "@/lib/roles"
import { useAgain } from "@/shared/again"
import { InviteForm } from "@/shared/InviteForm"
import { useLive } from "@/shared/live"
import { PeoplePicker, useSelection } from "@/shared/Picker"
import { below, OrgSelect, topOf, useRoleChoices } from "./parts"

// What whoever runs an Organization does to its people in one press: what it takes back as easily. What costs somebody
// something is looked at first, in Review.

type One = Pick<ChangeRequest, "do"> & { org: number; targetId?: number; people: number[] }

/** Does one thing to people at once. Whoever it cannot be done for comes back with why, and the others are done. */
export function useSeveral() {
  const again = useAgain()
  return useMutation({
    mutationFn: async ({ org, people, do: what, targetId = 0 }: One) => {
      const send = (check: boolean, list: ChangeRequest["people"]) => api<Change[]>(`/api/org/${org}/people`, { do: what, targetId, check, people: list } satisfies ChangeRequest)
      const plan = await send(true, people.map((id) => ({ id }))), ready = plan.filter((c) => c.changes && !c.refused)
      const done = ready.length ? await send(false, ready.map(({ id, seen }) => ({ id, seen }))) : []
      return plan.map((c) => done.find((d) => d.id === c.id) ?? c)
    },
    onSettled: again,
  })
}

/** What came of it: who it was done for, who had it already, and who not, each with why. did: what happened, after their names. */
export function Outcome({ list, did }: { list: Change[]; did: string }) {
  const done = list.filter((c) => c.done), not = list.filter((c) => c.refused || c.failed), same = list.filter((c) => !done.includes(c) && !not.includes(c))
  const who = (l: Change[]) => (l.length < 3 ? l.map((c) => nameOf(c.email, c.name)).join(" and ") : people(l.length))
  return (
    <Note tone={not.length ? "warn" : "ok"} role="status" className="[overflow-wrap:anywhere]">
      {done.length > 0 && <b className="block">{who(done)}: {did}.</b>}
      {same.length > 0 && <span className="block">{who(same)}: nothing to change.</span>}
      {not.map((c) => <span key={c.id} className="block"><b>{c.email ? nameOf(c.email, c.name) : "Somebody"}</b>: not done. {c.why && c.why[0].toUpperCase() + c.why.slice(1)}</span>)}
    </Note>
  )
}

/** Every qualification in use of an Organization, under the team that has it. */
export function RoleSelect({ id, all, value, onChange, none, not = [] }: { id: string; all: Organization[]; value: number; onChange: (id: number) => void; none: string; not?: number[] }) {
  const open = (r: RoleBrief) => !r.archived && !not.includes(r.id), list = all.filter((o) => o.roles.some(open))
  return (
    <select id={id} className="input" value={value} onChange={(e) => onChange(Number(e.target.value))}>
      <option value={0}>{none}</option>
      {list.map((o) => <optgroup key={o.id} label={o.name}>{o.roles.filter(open).map((r) => <option key={r.id} value={r.id}>{titleOf(r)}</option>)}</optgroup>)}
    </select>
  )
}
/** The qualification with this ID, and what has it. */
export function roleIn(all: Organization[], id: number) {
  for (const o of all) for (const r of o.roles) if (r.id === id) return { o, r }
}

/** Picks one thing and adds it, in a line. */
export function AddOne({ action, value, busy, onAdd, children }: { action: string; value: number; busy: boolean; onAdd: () => void; children: ReactNode }) {
  return (
    <form className="mt-3.5 flex items-end gap-2 border-t border-line pt-3.5" onSubmit={(e) => { e.preventDefault(); onAdd() }}>
      <div className="min-w-0 flex-1">{children}</div>
      <Button type="submit" variant="add" disabled={!value || busy}>{action}</Button>
    </form>
  )
}

/** Those who can be chosen before those who cannot. */
const freeFirst = (list: PickPerson[]) => [...list].sort((a, b) => Number(!!a.why) - Number(!!b.why))

/** Adds people to an Organization or team: those who have an account by name, and others by a link. A team and a
 * qualification go with it. onDone: what came of it, for the page below. */
export function AddPeople({ all, into, onDone, onClose }: { all: Organization[]; into: Organization; onDone: (said: ReactNode) => void; onClose: () => void }) {
  const [fresh, setFresh] = useState(false)
  const [to, setTo] = useState(into.id)
  const [role, setRole] = useState(0)
  const [given, setGiven] = useState<Change[]>()
  const top = topOf(all, into), near = below(all, top), one = near.find((o) => o.id === to) ?? into
  const accounts = useQuery({ queryKey: ["accounts", one.id], queryFn: () => api<PickPerson[]>(`/api/org/${one.id}/accounts`), select: freeFirst })
  const page = useLive<OrgPage>(["org-page", one.id], `/api/org/${one.id}`)
  const of = useSelection(`adding ${one.id}`), several = useSeveral()
  const gives = roleIn(near, role)
  const give = (ids: number[]) => (gives && ids.length ? several.mutateAsync({ org: gives.o.id, do: "assign", targetId: role, people: ids }) : Promise.resolve(undefined))
  const add = useMutation({
    mutationFn: async () => {
      const added = await several.mutateAsync({ org: one.id, do: "add", people: of.ids })
      return { added, got: await give(added.filter((c) => !c.refused && !c.failed).map((c) => c.id)) }
    },
    onSuccess: ({ added, got }) => {
      of.done()
      onDone(<><Outcome list={added} did={`in ${one.name} now`} />{got && <Outcome list={got} did={`has ${titleOf(gives!.r)}`} />}</>)
      onClose()
    },
  })
  const close = () => { of.done(); onClose() }
  return (
    <Window big title={`Add people to ${one.name}`} busy={add.isPending} onClose={close}>
      <div className="grid gap-4">
        <fieldset className="grid gap-2.5 sm:grid-cols-2">
          <legend className="sr-only">Who they are</legend>
          <Choice name="who" title="They have an account" checked={!fresh} onPick={() => setFresh(false)}>Find them by name and tick them.</Choice>
          <Choice name="who" title="They are new here" checked={fresh} onPick={() => setFresh(true)}>Get an invite link for each, to hand over yourself. Guildhall sends no email.</Choice>
        </fieldset>
        <div className="grid gap-3 sm:grid-cols-2">
          {near.length > 1 && <div><Label htmlFor="add-to" className="mb-1.5 text-small font-semibold">Add them to</Label><OrgSelect id="add-to" all={near} value={one.id} onChange={setTo} /></div>}
          {near.some((o) => o.roles.some((r) => !r.archived)) && <div><Label htmlFor="add-role" className="mb-1.5 text-small font-semibold">And give them</Label><RoleSelect id="add-role" all={near} value={role} onChange={setRole} none="No qualification yet" /></div>}
        </div>
        {fresh ? <>
          <InviteForm key={one.id} bare org={{ id: one.id, name: one.name, classes: page.data?.classes ?? [] }} onClose={close} onInvited={(ids) => void give(ids).then(setGiven)} />
          {given && gives && <Outcome list={given} did={`has ${titleOf(gives.r)}`} />}
          {several.isError && <Note tone="bad" role="alert">{several.error.message}</Note>}
        </> : (
          <PeoplePicker query={accounts} selection={of}>
            {add.isError && <Note tone="bad" role="alert" className="mt-3">{add.error.message}</Note>}
            <Button type="button" className="mt-4 w-full" disabled={!of.list.length || add.isPending} onClick={() => add.mutate()}>{of.list.length ? `Add ${people(of.list.length)}` : "Add"}</Button>
          </PeoplePicker>
        )}
      </div>
    </Window>
  )
}

/** Gives one qualification to people of the Organization, who are chosen from all of it. */
export function GiveWindow({ role, name, org, onDone, onClose }: { role: number; name: string; org: number; onDone: (said: ReactNode) => void; onClose: () => void }) {
  const choices = useRoleChoices(role, true), several = useSeveral(), of = useSelection(`giving ${role}`)
  const w = useLive<WorkRole>(["work-role", String(role)], `/api/work-roles/${role}`).data
  const close = () => { of.done(); onClose() }
  const has = new Set(w?.people.filter((p) => p.state === "active").map((p) => p.id))
  return (
    <Window big title={`Give ${name}`} line="They have it at once and can begin its training. It gives no other right." busy={several.isPending} onClose={close}>
      <div className="mt-4">
        <PeoplePicker query={{ ...choices, data: choices.data && freeFirst(choices.data.map((p) => ({ ...p, organizations: [], why: p.why || (has.has(p.id) ? "Has it already" : undefined) }))) } as typeof choices} selection={of}>
          {several.isError && <Note tone="bad" role="alert" className="mt-3">{several.error.message}</Note>}
          <Button type="button" className="mt-4 w-full" disabled={!of.list.length || several.isPending} onClick={() => several.mutate({ org, do: "assign", targetId: role, people: of.ids }, { onSuccess: (list) => { onDone(<Outcome list={list} did={`has ${name}`} />); close() } })}>{of.list.length ? `Give it to ${people(of.list.length)}` : "Give it"}</Button>
        </PeoplePicker>
      </div>
    </Window>
  )
}

/** Gives one person a qualification, chosen from all of the Organization. not: those they have. */
export function GiveOne({ person, name, all, not, onDone, onClose }: { person: number; name: string; all: Organization[]; not: number[]; onDone: (said: ReactNode) => void; onClose: () => void }) {
  const [role, setRole] = useState(0), several = useSeveral(), got = roleIn(all, role)
  return (
    <FormWindow title={`Give ${name} a qualification`} line="They have it at once and can begin its training. It gives no other right." action="Give it" busy={several.isPending} error={several.error}
      onSubmit={() => got && several.mutate({ org: got.o.id, do: "assign", targetId: role, people: [person] }, { onSuccess: (list) => { onDone(<Outcome list={list} did={`has ${titleOf(got.r)}`} />); onClose() } })} onCancel={onClose}>
      <Label htmlFor="give-role" className="mt-3 mb-1.5 text-small font-semibold">Qualification</Label>
      <RoleSelect id="give-role" all={all} value={role} onChange={setRole} none="Choose one" not={not} />
      {got?.r.description && <p className="mt-2 text-small text-muted">{got.r.description}</p>}
    </FormWindow>
  )
}

/** What was just done, over the page, until something else is. */
export function useSaid() {
  const [said, say] = useState<ReactNode>()
  useEffect(() => { if (said) window.scrollTo({ top: 0 }) }, [said])
  return [said && <div className="mb-5 grid gap-2">{said}</div>, say] as const
}
