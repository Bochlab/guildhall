import { useMutation } from "@tanstack/react-query"
import { Archive, Crown, Pencil, Plus, UserPlus } from "lucide-react"
import { useState } from "react"
import { useNavigate } from "react-router"
import { api } from "@/api/client"
import type { Organization, OrganizationRequest, OrgPage, RetiredTeam } from "@/api/types"
import { Button, Input, Label, nameOf, Note, PageHeader } from "@/components/ui"
import { ConfirmWindow, FormWindow } from "@/components/Window"
import { people, plural } from "@/lib/course"
import { Cell, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { useAgain } from "@/shared/again"
import { AddPeople, useSaid } from "./change"
import { below, Num, OrgSelect, Switch, TeamCell, teamPath, topOf, WithOrg } from "./parts"

type Doing = { add: Organization } | { make: Organization } | { change: Organization } | { retire: Organization }

/** The teams, to open, make, rename, retire and bring back. How it all looks is on Home. */
export function Teams() {
  return <WithOrg owned>{(one, site, go) => <Hierarchy one={one} all={site.organizations.filter((o) => o.owner)} go={go} />}</WithOrg>
}

function Hierarchy({ one, all, go }: { one: Organization; all: Organization[]; go: (id: number) => void }) {
  const [doing, setDoing] = useState<Doing>(), [said, say] = useSaid()
  const navigate = useNavigate(), close = () => setDoing(undefined), top = topOf(all, one)
  const page = useLive<OrgPage>(["org-page", top.id], `/api/org/${top.id}`)
  return (
    <>
      <PageHeader title="Teams" line="Open a team to see who is in it, add people and give them a qualification. Whoever is in a team also belongs to everything it is in.">
        <Switch all={all} one={one} go={go} />
        <Button type="button" onClick={() => setDoing({ make: one })}><Plus aria-hidden /> New team</Button>
      </PageHeader>
      {said}
      <Table label="Teams" head={["Team", "People here", "With teams below", null]} nums={["People here", "With teams below"]}>
        {below(all, top).map((o) => (
          <tr key={o.id} className="relative">
            <td><TeamCell t={o} top={top} row>{o.owners.length > 0 && <span className="mt-0.5 flex items-start gap-1.5 text-small"><Crown className="mt-0.5 size-3.5 flex-none text-gold" aria-hidden /><span><span className="text-gold">{o.owners.length === 1 ? "Owner" : "Owners"}</span> {o.owners.map((p) => nameOf(p.email, p.name)).join(", ")}</span></span>}</TeamCell></td>
            <Cell label="People here" num><Num n={o.here} tone="text-green" /></Cell>
            <Cell label="With teams below" num><Num n={o.people} tone="text-blue" /></Cell>
            <td>
              <span className="flex justify-end gap-1.5 whitespace-nowrap max-sm:justify-start">
                <Button type="button" variant="add" size="sm" onClick={() => setDoing({ add: o })}><UserPlus aria-hidden /> Add people<span className="sr-only"> to {o.name}</span></Button>
                {o.edits && <Button type="button" variant="edit" size="sm" onClick={() => setDoing({ change: o })}><Pencil aria-hidden /> Edit<span className="sr-only"> {o.name}</span></Button>}
                {o.edits && o.parentId > 0 && <Button type="button" variant="danger" size="sm" onClick={() => setDoing({ retire: o })}><Archive aria-hidden /> Retire<span className="sr-only"> {o.name}</span></Button>}
              </span>
            </td>
          </tr>
        ))}
      </Table>
      {!!page.data?.retired.length && (
        <section className="mt-6" aria-labelledby="retired">
          <h2 id="retired" className="section-title mb-3">Retired teams</h2>
          <ul className="panel chk">{page.data.retired.map((t) => <BringBack key={t.id} t={t} />)}</ul>
        </section>
      )}
      {doing && "add" in doing && <AddPeople all={all} into={doing.add} onDone={say} onClose={close} />}
      {doing && "make" in doing && <TeamForm all={all} parent={doing.make} onClose={close} onMade={(id) => void navigate(teamPath(id))} />}
      {doing && "change" in doing && <TeamForm all={all} team={doing.change} onClose={close} />}
      {doing && "retire" in doing && <Retire team={doing.retire} inside={below(all, doing.retire).length - 1} onClose={close} onDone={() => go(doing.retire.parentId)} />}
    </>
  )
}

function useChange(id: number, done: () => void) {
  const again = useAgain()
  return useMutation({ mutationFn: (req: OrganizationRequest) => api(`/api/org/${id}`, req), onSuccess: () => { again(); done() } })
}

/** Makes a team, or changes what it is called. */
export function TeamForm({ all, parent, team, onClose, onMade }: { all: Organization[]; parent?: Organization; team?: Organization; onClose: () => void; onMade?: (id: number) => void }) {
  const [into, setInto] = useState(parent?.id ?? 0)
  const change = useChange(team?.id ?? 0, onClose), again = useAgain()
  const make = useMutation({ mutationFn: (req: OrganizationRequest) => api<{ id: number }>(`/api/org/${into}/teams`, req), onSuccess: ({ id }) => { again(); onClose(); onMade?.(id) } })
  const m = team ? change : make
  return (
    <FormWindow title={team ? `Edit ${team.name}` : "New team"} line={team ? "People, qualifications and records stay as they are." : "It opens next, and there you add its people."} action={team ? "Save" : "Make team"} busy={m.isPending} error={m.error}
      onSubmit={(v) => m.mutate({ name: v.name, description: v.description, retired: false })} onCancel={onClose}>
      <Label htmlFor="team-name" className="mt-3 mb-1.5 text-small font-semibold">Name</Label>
      <Input id="team-name" name="name" required maxLength={80} autoComplete="off" defaultValue={team?.name} />
      <Label htmlFor="team-about" className="mt-3 mb-1.5 text-small font-semibold">Description</Label>
      <textarea id="team-about" name="description" rows={2} maxLength={500} className="input" defaultValue={team?.description} />
      {!team && <>
        <Label htmlFor="team-in" className="mt-3 mb-1.5 text-small font-semibold">In</Label>
        <OrgSelect id="team-in" all={all} value={into} onChange={setInto} />
      </>}
    </FormWindow>
  )
}

export function Retire({ team, inside, onClose, onDone }: { team: Organization; inside: number; onClose: () => void; onDone: () => void }) {
  const m = useChange(team.id, () => { onClose(); onDone() })
  return (
    <ConfirmWindow title={`Retire ${team.name}?`} action="Retire team" busy={m.isPending} onConfirm={() => m.mutate({ name: team.name, description: team.description, retired: true })} onCancel={onClose}>
      {inside > 0 && `${plural(inside, "team")} in it ${inside === 1 ? "is" : "are"} retired too. `}Its Owners and trainers stop working in it, and its qualifications cannot be asked for. {people(team.people)} stay in everything it is in, every record is kept, and you can bring it back.
      {m.isError && <p role="alert" className="mt-2 text-danger">{m.error.message}</p>}
    </ConfirmWindow>
  )
}

function BringBack({ t }: { t: RetiredTeam }) {
  const m = useChange(t.id, () => {})
  return (
    <li className="flex-wrap">
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><b>{t.name}</b><span className="block text-small text-muted">In {t.in}</span></span>
      <Button type="button" variant="add" size="sm" disabled={m.isPending} onClick={() => m.mutate({ name: t.name, description: t.description, retired: false })}>Bring back<span className="sr-only"> {t.name}</span></Button>
      {m.isError && <Note tone="bad" role="alert" className="w-full">{m.error.message}</Note>}
    </li>
  )
}
