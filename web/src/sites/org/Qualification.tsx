import { useMutation, useQuery } from "@tanstack/react-query"
import { Archive, ChevronDown, Pencil, UserPlus } from "lucide-react"
import { useState } from "react"
import { Link, useNavigate, useParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Organization, OrgFace, OrgSite, RoleBrief, RoleEvent, RolePerson, TrainerRequest, WorkRole, WorkRoleRequest } from "@/api/types"
import { ShowToo } from "@/components/more"
import { Badge, Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError, ReadState } from "@/components/ui"
import { ConfirmWindow, FormWindow } from "@/components/Window"
import { day } from "@/lib/format"
import { Cell, NoCell, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { useKept } from "@/shared/place"
import { PersonFinder } from "@/shared/Picker"
import { useTrail } from "@/shared/trail"
import { useAgain } from "@/shared/again"
import { Asking, CategoryField, KIND, Person, ReasonWindow, useDecide, useOrg, useRoleChoices } from "./parts"
import { Event } from "@/shared/RoleEvent"
import { RoleRuns } from "./RoleRuns"

/** One qualification, a Work Role at one of its levels: who asks for it, who is in it, and its trainers. */
export function Qualification() {
  const id = Number(useParams().id)
  const role = useLive<WorkRole>(["work-role", String(id)], `/api/work-roles/${id}`)
  const site = useOrg()
  useTrail(role.data ? role.data.name : undefined)
  const gone = role.error instanceof ApiError && role.error.status === 404
  if (gone) return <><h1 className="mb-4.5">Qualification</h1><EmptyState title="This qualification is not yours to see" action={<Button asChild variant="normal"><Link to="/org/qualifications">Qualifications</Link></Button>}>You may be no Owner or trainer of it any more, or there is no such qualification.</EmptyState></>
  return (
    <>
      {role.isPending && <Loading what="the qualification" />}
      {role.isError && <ReadError what="The qualification" error={role.error} onRetry={() => role.refetch()} retrying={role.isFetching} stale={!!role.data} className="mb-4" />}
      {role.data && <One key={id} w={role.data} site={site.data} />}
    </>
  )
}

const brief = (site: OrgSite | undefined, id: number): RoleBrief | undefined => site?.organizations.flatMap((o) => o.roles).find((r) => r.id === id)

function One({ w, site }: { w: WorkRole; site?: OrgSite }) {
  const [doing, setDoing] = useState<"edit" | "archive" | "back">()
  const cert = w.kind === "certification"
  const [past, setPast] = useKept("past", false)
  const asking = w.people.filter((p) => p.state === "requested"), active = w.people.filter((p) => p.state === "active"), left = w.people.filter((p) => p.state !== "requested" && p.state !== "active")
  return (
    <>
      <PageHeader title={w.name} line={<>{w.description && <span className="block">{w.description}</span>}<span className="block text-small">{KIND[w.kind]}. {w.category && `${w.category}. Of `}{w.organization}{w.level && `, level ${w.level}`}</span></>}>
        {w.archived && <Badge tone="dim">Archived</Badge>}
        {w.owner && !w.archived && <Button asChild><Link to={`/org/people?org=${w.organizationId}&for=${w.id}`}><UserPlus aria-hidden /> {cert ? "Give it to people" : "Put people in it"}</Link></Button>}
        {w.owner && <Button type="button" variant="edit" onClick={() => setDoing("edit")}><Pencil aria-hidden /> Edit</Button>}
        {w.owner && <Button type="button" variant={w.archived ? "add" : "danger"} onClick={() => setDoing(w.archived ? "back" : "archive")}>{w.archived ? "Bring back" : <><Archive aria-hidden /> Archive</>}</Button>}
      </PageHeader>
      {w.levels.length > 1 && (
        <nav aria-label="Proficiency levels" className="mb-5 flex flex-wrap gap-1.5">
          {w.levels.map((l) => <Link key={l.id} to={`/org/qualifications/${l.id}`} className="chip" aria-current={l.id === w.id ? "page" : undefined}>{l.name}{brief(site, l.id) && <span className="n">{brief(site, l.id)!.people}</span>}</Link>)}
        </nav>
      )}
      {w.archived && <Note tone="info" className="mb-5">Nobody can ask for it or be put in it. Everybody in it stays, with the whole record.</Note>}
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,26rem)]">
        <div className="grid min-w-0 gap-6">
          {asking.length > 0 && (
            <section aria-labelledby="asking">
              <h2 id="asking" className="section-title mb-3">Asking for it <span className="count">{asking.length}</span></h2>
              <ul className="rows">{asking.map((p) => <Asking key={p.id} a={{ person: p, roleId: w.id, role: w.level ? `${w.name}, ${w.level}` : w.name, organizationId: w.organizationId, organization: w.organization, at: p.last.at, reason: p.last.reason, revision: p.revision }} />)}</ul>
            </section>
          )}
          <section aria-labelledby="people">
            <h2 id="people" className="section-title mb-3">People</h2>
            {left.length > 0 && <div className="mb-2"><ShowToo on={past} set={setPast}>Show who left or was declined ({left.length})</ShowToo></div>}
            {active.length + (past ? left.length : 0) === 0 ? <p className="panel none">Nobody has it{w.level && " at this level"} yet.</p> : (
              <Table label="People with this qualification" head={["Person", "State", "Since", "Last decision", null]}>
                {[...active, ...(past ? left : [])].map((p) => <PersonRow key={p.id} w={w} p={p} />)}
              </Table>
            )}
          </section>
          {!cert && <RoleRuns of={w.id} />}
        </div>
        <Trainers w={w} />
      </div>
      {doing === "edit" && <Edit w={w} all={site?.organizations ?? []} onClose={() => setDoing(undefined)} />}
      {(doing === "archive" || doing === "back") && <ArchiveRole w={w} onClose={() => setDoing(undefined)} />}
    </>
  )
}

const STATE: Record<string, ["ok" | "dim", string]> = { active: ["ok", "Has it"], ended: ["dim", "Ended"], declined: ["dim", "Declined"], withdrawn: ["dim", "Took it back"] }

function PersonRow({ w, p }: { w: WorkRole; p: RolePerson }) {
  const me = useMe(), decide = useDecide()
  const [ending, setEnding] = useState(false), [open, setOpen] = useState(false)
  const history = useQuery({ queryKey: ["work-role", String(w.id), "history", p.id, p.revision], queryFn: () => api<RoleEvent[]>(`/api/work-roles/${w.id}/people/${p.id}`), enabled: open })
  const [tone, word] = STATE[p.state] ?? ["dim", p.state]
  return (
    <>
      <tr>
        <td><Person p={p} /></td>
        <Cell label="State"><Badge tone={tone}>{word}</Badge></Cell>
        <Cell label="Since" className="whitespace-nowrap">{day(p.last.at)}</Cell>
        {p.last.byEmail ? <Cell label="Last decision"><span title={p.last.byEmail}>By {nameOf(p.last.byEmail, p.last.byName)}</span>{p.last.reason && <span className="block text-small text-muted [overflow-wrap:anywhere]">“{p.last.reason}”</span>}</Cell> : <NoCell />}
        <td>
          <span className="flex flex-wrap justify-end gap-1.5 max-sm:justify-start">
            <Button type="button" variant="plain" size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>History<ChevronDown aria-hidden className={open ? "rotate-180" : ""} /><span className="sr-only"> of {nameOf(p.email, p.name)}</span></Button>
            {w.owner && p.state === "active" && p.email !== me?.email && <Button type="button" variant="danger" size="sm" onClick={() => { decide.reset(); setEnding(true) }}>End<span className="sr-only"> for {nameOf(p.email, p.name)}</span></Button>}
          </span>
          {ending && (
            <ReasonWindow title={`End ${w.name} for ${nameOf(p.email, p.name)}?`} line="They no longer have it. The record of it stays, and they can ask again." action="End" busy={decide.isPending} error={decide.error}
              onGo={(reason) => decide.mutate({ role: w.id, person: p.id, decision: "end", reason, revision: p.revision }, { onSuccess: () => setEnding(false) })} onCancel={() => setEnding(false)} />
          )}
        </td>
      </tr>
      {open && (
        <tr><td colSpan={5}>
          <ReadState query={history} what={`history of ${nameOf(p.email, p.name)}`} />
          {history.data && <ol className="chk pl-3" aria-label={`History of ${nameOf(p.email, p.name)}`}>{history.data.map((e, i) => <li key={i}><Event e={e} alone /></li>)}</ol>}
        </td></tr>
      )}
    </>
  )
}

/** Who approves requests for this role. A tick is all there is to it. */
function Trainers({ w }: { w: WorkRole }) {
  const me = useMe(), again = useAgain()
  const [adding, setAdding] = useState(false)
  const [off, setOff] = useState<OrgFace>()
  const set = useMutation({ mutationFn: (req: TrainerRequest) => api(`/api/work-roles/${w.id}/trainers`, req), onSuccess: () => { setAdding(false); setOff(undefined) }, onSettled: again })
  const choices = useRoleChoices(w.id, adding)
  const others = choices.data?.map((p) => ({ ...p, why: p.why || (p.email === me?.email ? "Nobody marks themself" : w.trainers.some((t) => t.id === p.id) ? "Trainer already" : undefined) }))
  const active = w.people.filter((p) => p.state === "active" && !w.trainers.some((t) => t.id === p.id) && p.email !== me?.email)
  return (
    <section className="panel" aria-labelledby="trainers">
      <h2 id="trainers" className="section-title">Trainers <span className="count">{w.trainers.length}</span></h2>
      <p className="mb-3 text-small text-muted">Whoever is ticked answers requests for it{w.level && ` at the level ${w.level}`}, and sees nothing else of the Organization's requests. A trainer can tick others. {w.owner ? "" : "Only an Owner or an Admin unticks one."}</p>
      <ul className="grid gap-2">
        {[...w.trainers.map((p) => ({ p, on: true })), ...active.map((p) => ({ p, on: false }))].map(({ p, on }) => (
          <li key={p.id}>
            <label className="way cursor-pointer flex-nowrap px-3 py-2 has-checked:bg-active has-disabled:cursor-default">
              <input type="checkbox" className="size-4.5 flex-none" checked={on || set.isPending && set.variables.trains && set.variables.personId === p.id} disabled={set.isPending || w.archived || on && !w.owner} aria-label={`${nameOf(p.email, p.name)} is a trainer`} onChange={() => { set.reset(); if (on) setOff(p); else set.mutate({ personId: p.id, trains: true }) }} />
              <Person p={p} line={p.email === me?.email ? "You" : p.email} />
            </label>
          </li>
        ))}
      </ul>
      {w.trainers.length + active.length === 0 && <p className="text-small text-muted">Nobody yet.</p>}
      {!w.archived && (adding ? (
        <div className="mt-3.5 border-t border-line pt-3.5">
          <PersonFinder query={{ ...choices, data: others } as typeof choices} label="Find somebody in the Organization" action="Make trainer" busy={set.isPending} onPick={(p) => set.mutate({ personId: p.id, trains: true })} />
          <Button type="button" variant="plain" size="sm" className="mt-2" onClick={() => setAdding(false)}>Close</Button>
        </div>
      ) : <Button type="button" variant="add" size="sm" className="mt-3.5" onClick={() => setAdding(true)}><UserPlus aria-hidden /> Somebody else</Button>)}
      {set.isError && !off && <Note tone="bad" role="alert" className="mt-3">{set.error.message}</Note>}
      {off && (
        <ConfirmWindow title={`${nameOf(off.email, off.name)} is no trainer any more?`} action="Untick" busy={set.isPending} onConfirm={() => set.mutate({ personId: off.id, trains: false })} onCancel={() => setOff(undefined)}>
          What they have open of it ends at once. What they decided stays in the record.
          {set.isError && <p role="alert" className="mt-2 text-danger">{set.error.message}</p>}
        </ConfirmWindow>
      )}
    </section>
  )
}

function useChange(w: WorkRole, onClose: () => void) {
  const again = useAgain()
  return useMutation({ mutationFn: (v: Partial<WorkRoleRequest>) => api(`/api/work-roles/${w.id}`, { name: w.name, description: w.description, archived: w.archived, revision: w.revision, levelIds: [], ...v } satisfies WorkRoleRequest), onSuccess: onClose, onSettled: again })
}

function Edit({ w, all, onClose }: { w: WorkRole; all: Organization[]; onClose: () => void }) {
  const m = useChange(w, onClose), [category, setCategory] = useState(w.category)
  return (
    <FormWindow title={`Edit ${w.name}`} line={w.levels.length > 1 ? "It changes at every level." : "People and records stay as they are."} action="Save" busy={m.isPending} error={m.error} onSubmit={(v) => m.mutate({ name: v.name, description: v.description, category })} onCancel={onClose}>
      <Label htmlFor="role-name" className="mt-3 mb-1.5 text-small font-semibold">Name</Label>
      <Input id="role-name" name="name" required maxLength={80} autoComplete="off" defaultValue={w.name} />
      <Label htmlFor="role-about" className="mt-3 mb-1.5 text-small font-semibold">What somebody with it does</Label>
      <textarea id="role-about" name="description" rows={4} maxLength={2000} className="input" defaultValue={w.description} />
      <CategoryField all={all} none={w.kind === "certification" ? "Certifications" : w.organization} value={category} onChange={setCategory} />
    </FormWindow>
  )
}

function ArchiveRole({ w, onClose }: { w: WorkRole; onClose: () => void }) {
  const navigate = useNavigate()
  const m = useChange(w, () => { onClose(); if (!w.archived) void navigate("/org/qualifications") })
  const what = w.level ? `${w.name}, ${w.level}` : w.name
  return (
    <ConfirmWindow title={w.archived ? `Bring back ${what}?` : `Archive ${what}?`} action={w.archived ? "Bring back" : "Archive"} tone={w.archived ? "primary" : "danger"} busy={m.isPending} onConfirm={() => m.mutate({ archived: !w.archived })} onCancel={onClose}>
      {w.archived ? "People can ask for it again, and its trainers answer." : "Nobody can ask for it or be put in it, and its trainers stop working in it. Everybody in it stays, every record is kept, and you can bring it back."}
      {m.isError && <p role="alert" className="mt-2 text-danger">{m.error.message}</p>}
    </ConfirmWindow>
  )
}
