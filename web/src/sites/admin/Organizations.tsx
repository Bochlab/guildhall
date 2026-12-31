import { useMutation, useQuery } from "@tanstack/react-query"
import { Archive, Pencil, Plus } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Organization, OrganizationRequest, OrgFace, OwnerRequest } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { ConfirmWindow, FormWindow, Window } from "@/components/Window"
import { people, plural } from "@/lib/course"
import { Cell, NoCell, Table } from "@/shared/Listing"
import { PersonFinder, usePickable } from "@/shared/Picker"
import { useAgain } from "@/shared/again"

type Doing = { change?: Organization } | { retire: Organization } | { owners: number }

const useOrganizations = () => useQuery({ queryKey: ["org", "all"], queryFn: () => api<Organization[]>("/api/organizations") })

/** Every Organization: an Admin makes and retires one and names its Owners, who do the rest. */
export function Organizations() {
  const list = useOrganizations()
  const [doing, setDoing] = useState<Doing>()
  const close = () => setDoing(undefined)
  const tops = (list.data ?? []).filter((o) => !o.parentId)
  const teams = (o: Organization) => list.data!.filter((x) => !x.retired && x.within[0] === o.name && x.id !== o.id && root(list.data!, x) === o.id).length
  return (
    <>
      <PageHeader title="Organizations" line="Name the first Owner. Owners then make its teams and qualifications, invite its people and name more Owners.">
        <Button type="button" onClick={() => setDoing({})}><Plus aria-hidden /> New Organization</Button>
      </PageHeader>
      {list.isError && <ReadError what="The Organizations" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="the Organizations" />}
      {list.data && (tops.length ? (
        <Table label="Organizations" head={["Organization", "Owners", "People", "Teams", "Qualifications", null]} nums={["People", "Teams", "Qualifications"]}>
          {tops.map((o) => (
            <tr key={o.id}>
              <td>
                <span className="block [overflow-wrap:anywhere]">{o.retired ? <b className="name">{o.name}</b> : <Link to={`/org?org=${o.id}`} className="name hover:text-accent">{o.name}</Link>}{o.retired && <span className="ml-2"><Badge tone="dim">Retired</Badge></span>}
                  {o.description && <span className="block text-small text-muted">{o.description}</span>}</span>
              </td>
              {o.owners.length ? <Cell label="Owners">{o.owners.map((p) => nameOf(p.email, p.name)).join(", ")}</Cell> : o.retired ? <NoCell /> : <Cell label="Owners"><Badge tone="warn">No Owner</Badge></Cell>}
              <Cell label="People" num>{o.people}</Cell>
              <Cell label="Teams" num>{teams(o)}</Cell>
              <Cell label="Qualifications" num>{new Set(o.roles.filter((r) => !r.archived).map((r) => r.name)).size}</Cell>
              <td>
                <span className="flex flex-wrap justify-end gap-1.5 max-sm:justify-start">
                  {o.retired ? <Back o={o} /> : <>
                    <Button type="button" variant="normal" size="sm" onClick={() => setDoing({ owners: o.id })}>Owners<span className="sr-only"> of {o.name}</span></Button>
                    <Button type="button" variant="edit" size="sm" onClick={() => setDoing({ change: o })}><Pencil aria-hidden /> Edit<span className="sr-only"> {o.name}</span></Button>
                    <Button type="button" variant="danger" size="sm" onClick={() => setDoing({ retire: o })}><Archive aria-hidden /> Retire<span className="sr-only"> {o.name}</span></Button>
                  </>}
                </span>
              </td>
            </tr>
          ))}
        </Table>
      ) : <EmptyState title="No Organization yet">Guildhall works without one. Make one when somebody besides you should look after a group of people, their qualifications and who trains them.</EmptyState>)}
      {doing && "owners" in doing && <Owners o={list.data?.find((o) => o.id === doing.owners)} onClose={close} />}
      {doing && "retire" in doing && <Retire o={doing.retire} teams={teams(doing.retire)} onClose={close} />}
      {doing && !("owners" in doing) && !("retire" in doing) && <Form o={doing.change} onClose={close} onMade={(id) => setDoing({ owners: id })} />}
    </>
  )
}

const root = (all: Organization[], o: Organization): number => { const up = all.find((x) => x.id === o.parentId); return up ? root(all, up) : o.id }

function useChange(o: Organization | undefined, done?: (id?: number) => void) {
  const again = useAgain()
  return useMutation({
    mutationFn: (req: OrganizationRequest) => api<{ id: number } | undefined>(o ? `/api/organizations/${o.id}` : "/api/organizations", req),
    onSuccess: (made) => { again(); done?.(made?.id) },
  })
}

function Form({ o, onClose, onMade }: { o?: Organization; onClose: () => void; onMade: (id: number) => void }) {
  const m = useChange(o, (id) => { onClose(); if (!o && id) onMade(id) })
  return (
    <FormWindow title={o ? `Edit ${o.name}` : "New Organization"} line={o ? "People, qualifications and records stay as they are." : "Next you name its first Owner."} action={o ? "Save" : "Make Organization"} busy={m.isPending} error={m.error}
      onSubmit={(v) => m.mutate({ name: v.name, description: v.description, retired: false })} onCancel={onClose}>
      <Label htmlFor="org-name" className="mt-3 mb-1.5 text-small font-semibold">Name</Label>
      <Input id="org-name" name="name" required maxLength={80} autoComplete="off" defaultValue={o?.name} />
      <Label htmlFor="org-about" className="mt-3 mb-1.5 text-small font-semibold">Description</Label>
      <textarea id="org-about" name="description" rows={2} maxLength={500} className="input" defaultValue={o?.description} />
    </FormWindow>
  )
}

function Retire({ o, teams, onClose }: { o: Organization; teams: number; onClose: () => void }) {
  const m = useChange(o, onClose)
  return (
    <ConfirmWindow title={`Retire ${o.name}?`} action="Retire Organization" busy={m.isPending} onConfirm={() => m.mutate({ name: o.name, description: o.description, retired: true })} onCancel={onClose}>
      Its Owners and trainers stop working in it at once{teams > 0 && `, in its ${plural(teams, "team")} too`}, and its qualifications cannot be asked for. Accounts, Classes and grades of its {people(o.people)} do not change, every record is kept, and you can bring it back.
      {m.isError && <p role="alert" className="mt-2 text-danger">{m.error.message}</p>}
    </ConfirmWindow>
  )
}

function Back({ o }: { o: Organization }) {
  const m = useChange(o)
  return <>
    <Button type="button" variant="add" size="sm" disabled={m.isPending} onClick={() => m.mutate({ name: o.name, description: o.description, retired: false })}>Bring back<span className="sr-only"> {o.name}</span></Button>
    {m.isError && <Note tone="bad" role="alert" className="w-full">{m.error.message}</Note>}
  </>
}

/** Who may run an Organization: an Admin names anybody with an account. */
function Owners({ o, onClose }: { o?: Organization; onClose: () => void }) {
  const again = useAgain(), found = usePickable()
  const [ending, setEnding] = useState<OrgFace>()
  const set = useMutation({ mutationFn: (req: OwnerRequest) => api(`/api/organizations/${o!.id}/owners`, req), onSuccess: () => { setEnding(undefined); again() } })
  if (!o) return null
  return (
    <Window title={`Owners of ${o.name}`} line="An Owner sees and manages this Organization and its teams alone, and no server setting." onClose={onClose}>
      <div className="mt-4 grid gap-5">
        {o.owners.length ? (
          <ul aria-label="Owners" className="rows">
            {o.owners.map((p) => (
              <li key={p.id} className="flex items-center gap-2.5 px-3 py-2">
                <Avatar email={p.email} avatar={p.avatar} size={30} />
                <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><b className="block">{nameOf(p.email, p.name)}</b><span className="block text-small text-muted">{p.email}</span></span>
                <Button type="button" variant="danger" size="sm" onClick={() => { set.reset(); setEnding(p) }}>Remove<span className="sr-only"> {p.email} as Owner</span></Button>
              </li>
            ))}
          </ul>
        ) : <Note tone="warn">Nobody owns it yet. Until somebody does, only an Admin can work in it.</Note>}
        <PersonFinder query={{ ...found, data: found.data?.filter((p) => !o.owners.some((x) => x.id === p.id)).map((p) => (p.invited ? { ...p, why: undefined } : p)) } as typeof found} label="Name an Owner" action="Make Owner" busy={set.isPending} onPick={(p) => set.mutate({ personId: p.id, owner: true })} />
        {set.isError && !ending && <Note tone="bad" role="alert">{set.error.message}</Note>}
        <div className="flex justify-end"><Button type="button" variant="normal" onClick={onClose}>Done</Button></div>
      </div>
      {ending && (
        <ConfirmWindow title={`Remove ${nameOf(ending.email, ending.name)} as Owner?`} action="Remove Owner" busy={set.isPending} onConfirm={() => set.mutate({ personId: ending.id, owner: false })} onCancel={() => setEnding(undefined)}>
          What they have open in {o.name} stops at once, and the API keys they made for their Organizations with it, unless they own another. They stay a member.
          {o.owners.length === 1 && " Nobody owns it then: only an Admin can work in it until you name another."}
          {set.isError && <p role="alert" className="mt-2 text-danger">{set.error.message}</p>}
        </ConfirmWindow>
      )}
    </Window>
  )
}
