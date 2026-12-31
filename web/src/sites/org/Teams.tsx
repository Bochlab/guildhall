import { useMutation } from "@tanstack/react-query"
import { Archive, ArrowDown, ArrowUp, Crown, Pencil, Plus, Trash2 } from "lucide-react"
import { lazy, Suspense, useCallback, useMemo, useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { LevelsRequest, Organization, OrganizationRequest, OrgPage, OrgPerson, Page, RetiredTeam } from "@/api/types"
import { Avatar, Badge, Button, Input, Label, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { ConfirmWindow, FormWindow, Window } from "@/components/Window"
import { people, plural } from "@/lib/course"
import { Cell, NoCell, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { useAgain } from "@/shared/again"
import { below, OrgSelect, rolesIn, Switch, topOf, whoIsWhere, WithOrg } from "./parts"

const OrgChart = lazy(() => import("./OrgChart"))

type Doing = { make: Organization } | { change: Organization } | { retire: Organization } | { levels: Organization }

const MANY = 2000 // more people than a drawing can say anything about; the numbers stay right beyond it

/** The Organization with its teams, to any depth: who runs each, who is right there, and how many people it has. */
export function Teams() {
  return <WithOrg>{(one, site, go) => <Hierarchy key={topOf(site.organizations.filter((o) => o.owner), one).id} one={one} all={site.organizations} go={go} />}</WithOrg>
}

function Hierarchy({ one, all: every, go }: { one: Organization; all: Organization[]; go: (id: number) => void }) {
  const [doing, setDoing] = useState<Doing>()
  const close = () => setDoing(undefined)
  const all = useMemo(() => every.filter((o) => o.owner), [every]), top = topOf(all, one)
  const tree = useMemo(() => below(all, top), [all, top])
  const list = useLive<Page<OrgPerson>>(["org-people", top.id, "where"], `/api/org/${top.id}/people/page?limit=${MANY}`)
  const who = useMemo(() => whoIsWhere(tree, top.id, list.data?.items ?? []), [tree, top.id, list.data])
  return (
    <>
      <PageHeader title="Teams" line="Teams nest as deep as you need. Whoever is in a team also belongs to everything it is in, and people can be at any level.">
        <Switch all={all} one={one} go={go} />
        <Button type="button" onClick={() => setDoing({ make: one })}><Plus aria-hidden /> New team</Button>
      </PageHeader>
      <div className="grid gap-5">
        {tree.length > 1 && <section aria-labelledby="chart" className="max-lg:hidden"><h2 id="chart" className="section-title mb-3">At a glance</h2>{list.isError ? <ReadError what="The people" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} /> : list.isPending ? <Loading what="the drawing" /> : <Chart all={tree} root={top} on={one.id} go={go} who={who} />}</section>}
        <section aria-labelledby="teams">
          <h2 id="teams" className="section-title mb-3">Who is where</h2>
          <Table label="Teams" head={["Team", "People here", "With teams below", "Work Roles", "Who is right there", null]} nums={["People here", "With teams below", "Work Roles"]}>
            {tree.map((o) => (
              <tr key={o.id}>
                <td>
                  <span className="flex min-w-52 gap-2.5 [overflow-wrap:anywhere]" style={{ paddingLeft: `${Math.max(0, o.within.length - top.within.length - 1) * 1.75}rem` }}>
                    {o.within.length > top.within.length && <span aria-hidden className="mb-2 h-4 w-4 flex-none rounded-bl-md border-b-2 border-l-2 border-green" />}
                    <span className="min-w-0">
                      <Link to={`/org/people?org=${o.id}`} className="name hover:text-accent">{o.name}</Link>
                      {o.description && <span className="block text-small text-muted">{o.description}</span>}
                      {o.owners.length > 0 && <span className="mt-0.5 flex items-start gap-1.5 text-small"><Crown className="mt-0.5 size-3.5 flex-none text-gold" aria-hidden /><span><span className="text-gold">{o.owners.length === 1 ? "Owner" : "Owners"}</span> {o.owners.map((p) => nameOf(p.email, p.name)).join(", ")}</span></span>}
                    </span>
                  </span>
                </td>
                <Cell label="People here" num><Num n={o.here} tone="text-green" /></Cell>
                <Cell label="With teams below" num><Num n={o.people} tone="text-blue" /></Cell>
                <Cell label="Work Roles" num><Num n={rolesIn(o)} tone="text-violet" /></Cell>
                {who.get(o.id)?.length ? <Cell label="Right there"><Faces list={who.get(o.id)} /></Cell> : <NoCell />}
                <td>
                  <span className="flex justify-end gap-1.5 whitespace-nowrap max-sm:justify-start">
                    <Button type="button" variant="add" size="sm" onClick={() => setDoing({ make: o })}><Plus aria-hidden /> Team<span className="sr-only"> in {o.name}</span></Button>
                    {o.edits && <Button type="button" variant="edit" size="sm" onClick={() => setDoing({ change: o })}><Pencil aria-hidden /> Edit<span className="sr-only"> {o.name}</span></Button>}
                    {o.edits && o.parentId > 0 && <Button type="button" variant="danger" size="sm" onClick={() => setDoing({ retire: o })}><Archive aria-hidden /> Retire<span className="sr-only"> {o.name}</span></Button>}
                  </span>
                </td>
              </tr>
            ))}
          </Table>
        </section>
        <div className="grid items-start gap-5 lg:grid-cols-2">
          <section className="panel" aria-labelledby="levels">
            <h2 id="levels" className="section-title">Proficiency levels</h2>
            <p className="mb-3 text-small text-muted">A Work Role can have several of them, or none. Every team uses those of {top.name}.</p>
            <ol className="flex flex-wrap items-center gap-2" aria-label="Levels, the lowest first">{top.levels.map((l, i) => <li key={l.id} className="flex items-center gap-2">{i > 0 && <span aria-hidden className="text-muted">→</span>}<Badge tone="info">{l.name}</Badge></li>)}</ol>
            {top.owner && !top.parentId && <Button type="button" variant="edit" size="sm" className="mt-3.5" onClick={() => setDoing({ levels: top })}><Pencil aria-hidden /> Change the levels</Button>}
          </section>
          <Retired top={top} />
        </div>
      </div>
      {doing && "make" in doing && <TeamForm all={all} parent={doing.make} onClose={close} onMade={go} />}
      {doing && "change" in doing && <TeamForm all={all} team={doing.change} onClose={close} />}
      {doing && "retire" in doing && <Retire team={doing.retire} inside={below(all, doing.retire).length - 1} onClose={close} onDone={() => go(doing.retire.parentId)} />}
      {doing && "levels" in doing && <Levels top={doing.levels} onClose={close} />}
    </>
  )
}

/** A number of its column's color. None is gray. */
const Num = ({ n, tone }: { n: number; tone: string }) => <b className={`font-display text-lead leading-6.5 ${n ? tone : "font-normal text-muted"}`}>{n}</b>

/** Who that is: a few faces with their names, and how many more. */
function Faces({ list = [] }: { list?: OrgPerson[] }) {
  return (
    <span className="flex min-w-0 flex-wrap items-center gap-x-3.5 gap-y-1.5 text-small">
      {list.slice(0, 6).map((p) => <span key={p.id} className="flex items-center gap-1.5"><Avatar email={p.email} avatar={p.avatar} size={26} />{nameOf(p.email, p.name)}</span>)}
      {list.length > 6 && <span className="text-muted">and {list.length - 6} more</span>}
    </span>
  )
}

function Chart({ all, root, on, go, who }: { all: Organization[]; root: Organization; on: number; go: (id: number) => void; who: Map<number, OrgPerson[]> }) {
  const pick = useCallback((id: number) => go(id), []) // go only sets the address
  return <Suspense fallback={<Loading what="the drawing" />}><OrgChart all={all} root={root} on={on} pick={pick} who={who} /></Suspense>
}

function useChange(id: number, done: () => void) {
  const again = useAgain()
  return useMutation({ mutationFn: (req: OrganizationRequest) => api(`/api/org/${id}`, req), onSuccess: () => { again(); done() } })
}

/** Makes a team, or changes what it is called. */
function TeamForm({ all, parent, team, onClose, onMade }: { all: Organization[]; parent?: Organization; team?: Organization; onClose: () => void; onMade?: (id: number) => void }) {
  const [into, setInto] = useState(parent?.id ?? 0)
  const change = useChange(team?.id ?? 0, onClose), again = useAgain()
  const make = useMutation({ mutationFn: (req: OrganizationRequest) => api<{ id: number }>(`/api/org/${into}/teams`, req), onSuccess: ({ id }) => { again(); onClose(); onMade?.(id) } })
  const m = team ? change : make
  return (
    <FormWindow title={team ? `Edit ${team.name}` : "New team"} line={team ? "People, Work Roles and records stay as they are." : "Add people to it afterwards, on People."} action={team ? "Save" : "Make team"} busy={m.isPending} error={m.error}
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

function Retire({ team, inside, onClose, onDone }: { team: Organization; inside: number; onClose: () => void; onDone: () => void }) {
  const m = useChange(team.id, () => { onClose(); onDone() })
  return (
    <ConfirmWindow title={`Retire ${team.name}?`} action="Retire team" busy={m.isPending} onConfirm={() => m.mutate({ name: team.name, description: team.description, retired: true })} onCancel={onClose}>
      {inside > 0 && `${plural(inside, "team")} in it ${inside === 1 ? "is" : "are"} retired too. `}Its Owners and trainers stop working in it, and its Work Roles cannot be asked for. {people(team.people)} stay in everything it is in, every record is kept, and you can bring it back.
      {m.isError && <p role="alert" className="mt-2 text-danger">{m.error.message}</p>}
    </ConfirmWindow>
  )
}

/** The teams that were retired, to bring back. */
function Retired({ top }: { top: Organization }) {
  const page = useLive<OrgPage>(["org-page", top.id], `/api/org/${top.id}`)
  if (!page.data?.retired.length) return null
  return (
    <section className="panel" aria-labelledby="retired">
      <h2 id="retired" className="section-title">Retired teams</h2>
      <ul className="chk">{page.data.retired.map((t) => <BringBack key={t.id} t={t} />)}</ul>
    </section>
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

/** The proficiency levels of an Organization, in their order, with names of its own. */
function Levels({ top, onClose }: { top: Organization; onClose: () => void }) {
  const again = useAgain()
  const [list, setList] = useState(() => top.levels.map((l) => ({ ...l, key: `l${l.id}` })))
  const save = useMutation({ mutationFn: () => api(`/api/org/${top.id}/levels`, { levels: list.map(({ id, name }) => ({ id, name })) } satisfies LevelsRequest), onSuccess: () => { again(); onClose() } })
  const move = (i: number, by: number) => setList((l) => { const x = [...l]; [x[i], x[i + by]] = [x[i + by], x[i]]; return x })
  return (
    <Window title="Proficiency levels" line="The lowest first. A new name shows in every Work Role that has the level. A level that a Work Role has cannot be taken out." busy={save.isPending} onClose={onClose}>
      <form className="mt-3 grid gap-3" onSubmit={(e) => { e.preventDefault(); save.mutate() }}>
        <ol className="grid gap-2">
          {list.map((l, i) => (
            <li key={l.key} className="flex items-center gap-1.5">
              <span className="w-5 text-right text-small text-muted" aria-hidden>{i + 1}</span>
              <Input required maxLength={40} autoComplete="off" aria-label={`Level ${i + 1}`} value={l.name} onChange={(e) => setList(list.map((x) => (x.key === l.key ? { ...x, name: e.target.value } : x)))} />
              <Button type="button" variant="plain" size="icon-sm" disabled={i === 0} onClick={() => move(i, -1)}><ArrowUp aria-hidden /><span className="sr-only">Move {l.name || "it"} up</span></Button>
              <Button type="button" variant="plain" size="icon-sm" disabled={i === list.length - 1} onClick={() => move(i, 1)}><ArrowDown aria-hidden /><span className="sr-only">Move {l.name || "it"} down</span></Button>
              <Button type="button" variant="danger" size="icon-sm" onClick={() => setList(list.filter((x) => x.key !== l.key))}><Trash2 aria-hidden /><span className="sr-only">Take out {l.name || "it"}</span></Button>
            </li>
          ))}
        </ol>
        {list.length < 12 && <Button type="button" variant="add" size="sm" className="w-fit" onClick={() => setList([...list, { id: 0, name: "", key: `n${Date.now()}` }])}><Plus aria-hidden /> Add a level</Button>}
        {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
        <div className="flex justify-end gap-2"><Button type="button" variant="plain" disabled={save.isPending} onClick={onClose}>Cancel</Button><Button type="submit" disabled={save.isPending}>Save</Button></div>
      </form>
    </Window>
  )
}
