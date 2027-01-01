import { useMutation, useQuery } from "@tanstack/react-query"
import { Archive, BookOpen, ChevronDown, Pencil, UserPlus } from "lucide-react"
import { Fragment, useState } from "react"
import { Link, useNavigate, useParams, useSearchParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { ChartRole, Holder, HolderLevel, Holders, LearnRoles, Organization, OrgFace, OrgSite, RoleBrief, RoleEvent, RolePerson, TrainerRequest, WorkRole, WorkRoleRequest } from "@/api/types"
import { ShowToo } from "@/components/more"
import { Badge, Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError, ReadState } from "@/components/ui"
import { ConfirmWindow, FormWindow } from "@/components/Window"
import { people } from "@/lib/course"
import { day } from "@/lib/format"
import { Cell, Listing, NoCell, paged, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { usePage } from "@/shared/page"
import { useKept } from "@/shared/place"
import { PersonFinder } from "@/shared/Picker"
import { useTrail } from "@/shared/trail"
import { useAgain } from "@/shared/again"
import { Asking, bookPath, CategoryField, Certified, KIND, Level, Person, qualificationPath, ReasonWindow, useDecide, useOrg, useRoleChoices, wayPath } from "./parts"
import { AskWindow } from "@/shared/asking"
import { titleOf } from "@/lib/roles"
import { GiveWindow, useSaid } from "./change"
import { Event } from "@/shared/RoleEvent"
import { HowFar } from "@/shared/Standing"
import { RoleRuns } from "./RoleRuns"
import { WayThrough } from "./WayThrough"

/** One qualification: everybody who has it, at all its levels or at one, for whoever is in the Organization. Who decides in
 * that level also reads who asks and who had it, and works with its trainers. */
export function Qualification() {
  const id = Number(useParams().id), all = useSearchParams()[0].get("levels") === "all"
  const [team, setTeam] = useKept("team", 0)
  const only = [!all && `level:${id}`, team && `team:${team}`].filter(Boolean).join(",")
  const page = usePage<Holder, Holders>(["work-role", String(id), "holders"], `/api/work-roles/${id}/holders/page`, { only, of: (a) => a.people })
  const h = page.list.data?.id === id ? page.list.data : undefined, error = page.list.error
  const role = useLive<WorkRole>(["work-role", String(id)], `/api/work-roles/${id}`, { enabled: !!h?.answers })
  const site = useOrg(!!h?.answers)
  useTrail(h?.name)
  if (error instanceof ApiError && error.status === 404) return <><h1 className="mb-4.5">Qualification</h1><EmptyState title="This qualification is not yours to see" action={<Button asChild variant="normal"><Link to="/org/qualifications">Qualifications</Link></Button>}>It belongs to an Organization you are not in, or there is no such qualification.</EmptyState></>
  return (
    <>
      {!h && !error && <Loading what="the qualification" />}
      {page.list.isError && <ReadError what="The qualification" error={error} onRetry={() => page.list.refetch()} retrying={page.list.isFetching} stale={!!h} className="mb-4" />}
      {role.isError && <ReadError what="Its requests and trainers" error={role.error} onRetry={() => role.refetch()} retrying={role.isFetching} stale={!!role.data} className="mb-4" />}
      {h && (!h.answers || !role.isPending) && <One key={id} h={h} page={page} all={all && h.levels.length > 1} w={h.answers ? role.data : undefined} site={site.data} team={h.teams.some((t) => t.id === team) ? team : 0} setTeam={setTeam} />}
    </>
  )
}

const brief = (site: OrgSite | undefined, id: number): RoleBrief | undefined => site?.organizations.flatMap((o) => o.roles).find((r) => r.id === id)

function One({ h, page, all, w, site, team, setTeam }: { h: Holders; page: ReturnType<typeof usePage<Holder, Holders>>; all: boolean; w?: WorkRole; site?: OrgSite; team: number; setTeam: (id: number) => void }) {
  const [doing, setDoing] = useState<"edit" | "archive" | "back" | "give" | "ask">(), [said, say] = useSaid()
  const learns = useLive<LearnRoles>(["learn-roles"], "/api/learn/roles", { enabled: !all && !w?.owner }).data?.roles.find((r) => r.id === h.id)
  const cert = h.kind === "certification", level = all ? undefined : h.levels.find((l) => l.id === h.id)
  const asking = w && !all ? w.people.filter((p) => p.state === "requested") : []
  const books = w && !all ? w.people.filter((p) => p.state === "active" && (p.standing.skillbook === "requested" || p.standing.stage === "submitted" && w.certifies)) : []
  return (
    <>
      <PageHeader title={h.name} line={<>{h.description && <span className="block">{h.description}</span>}<span className="block text-small">{KIND[h.kind]}. {h.category && `${h.category}. Of `}{h.organization}{level?.name && `, level ${level.name}`}</span></>}>
        {h.archived && !all && <Badge tone="dim">Archived</Badge>}
        {h.book > 0 && !all && !w && <Button asChild variant="normal"><Link to={bookPath(h.id)}><BookOpen aria-hidden /> Skillbook</Link></Button>}
        {w?.owner && !all && !w.archived && <Button type="button" onClick={() => setDoing("give")}><UserPlus aria-hidden /> Give to people</Button>}
        {learns?.open && !w?.owner && <Button type="button" onClick={() => setDoing("ask")}>Ask for it</Button>}
        {learns?.state === "requested" && <Badge tone="warn">You asked for it</Badge>}
        {learns?.state === "active" && <Button asChild variant="normal"><Link to={`/qualifications/${h.id}`}>Your way through it</Link></Button>}
        {w?.owner && <Button type="button" variant="edit" onClick={() => setDoing("edit")}><Pencil aria-hidden /> Edit</Button>}
        {w?.owner && !all && <Button type="button" variant={w.archived ? "add" : "danger"} onClick={() => setDoing(w.archived ? "back" : "archive")}>{w.archived ? "Bring back" : <><Archive aria-hidden /> Archive</>}</Button>}
      </PageHeader>
      {said}
      {h.levels.length > 1 && (
        <nav aria-label="Proficiency levels" className="mb-5 flex flex-wrap gap-1.5">
          <Link to={qualificationPath(h.id, true)} className="chip" aria-current={all ? "page" : undefined}>Every level<span className="n">{h.levels.reduce((n, l) => n + l.people, 0)}</span></Link>
          {h.levels.map((l) => {
            const waits = brief(site, l.id)?.asking ?? 0
            return <Link key={l.id} to={qualificationPath(l.id)} className="chip" aria-current={l.id === h.id && !all ? "page" : undefined}>{l.name}<span className="n">{l.people}</span>{waits > 0 && <span className="text-gold">{waits} asking</span>}</Link>
          })}
        </nav>
      )}
      {h.archived && !all && <Note tone="info" className="mb-5">Nobody can ask for it or be put in it. Everybody in it stays, with the whole record.</Note>}
      <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
        {w && asking.length > 0 && (
          <section aria-labelledby="asking">
            <h2 id="asking" className="section-title mb-3">Asking for it <span className="count">{asking.length}</span></h2>
            <ul className="rows">{asking.map((p) => <Asking key={p.id} a={{ person: p, roleId: w.id, role: w.level ? `${w.name}, ${w.level}` : w.name, organizationId: w.organizationId, organization: w.organization, at: p.last.at, reason: p.last.reason, revision: p.revision, kind: "role" }} />)}</ul>
          </section>
        )}
        {w && !all && books.length > 0 && (
          <section aria-labelledby="asking-book">
            <h2 id="asking-book" className="section-title mb-3">Skillbooks to answer <span className="count">{books.length}</span></h2>
            <ul className="rows">{books.map((p) => <Asking key={p.id} a={{ person: p, roleId: w.id, role: w.level ? `${w.name}, ${w.level}` : w.name, organizationId: w.organizationId, organization: w.organization, at: p.last.at, reason: p.last.reason, revision: p.revision, kind: p.standing.stage === "submitted" ? "certify" : "skillbook" }} />)}</ul>
          </section>
        )}
        {w && !all && (
          <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(17rem,24rem)]">
            <WayThrough w={w} />
            <Trainers w={w} />
          </div>
        )}
        <Who h={h} page={page} level={level} w={all ? undefined : w} team={team} setTeam={setTeam} />
        {w && !all && <Left w={w} />}
        {w && !all && !cert && <RoleRuns of={w.id} />}
      </div>
      {w && doing === "give" && <GiveWindow role={w.id} name={titleOf(w)} org={w.organizationId} onDone={say} onClose={() => setDoing(undefined)} />}
      {learns && doing === "ask" && <AskWindow x={learns} step="ask" onClose={() => setDoing(undefined)} />}
      {w && doing === "edit" && <Edit w={w} all={site?.organizations ?? []} onClose={() => setDoing(undefined)} />}
      {w && (doing === "archive" || doing === "back") && <ArchiveRole w={w} onClose={() => setDoing(undefined)} />}
    </>
  )
}

/** Everybody who has it, under their level, with their team and what else they have. level: the one it shows, or none for
 * all. w: what whoever decides in that level reads besides. */
function Who({ h, page, level, w, team, setTeam }: { h: Holders; page: ReturnType<typeof usePage<Holder, Holders>>; level?: HolderLevel; w?: WorkRole; team: number; setTeam: (id: number) => void }) {
  const cert = h.kind === "certification", beside = cert ? "Work Role" : "Also has"
  const total = level ? level.people : h.levels.reduce((n, l) => n + l.people, 0), narrowed = team > 0 || page.search !== ""
  const head = ["Person", "Team", beside, ...(w ? ["How far", "Since", null] : [])]
  const list = page.data?.items ?? []
  return (
    <section aria-labelledby="people">
      <h2 id="people" className="section-title mb-3">Who has it</h2>
      <Listing what="people" {...paged(page)} total={total} onClear={() => setTeam(0)}
        empty={<p className="panel none">Nobody has it{level?.name && " at this level"} yet.</p>}
        filters={h.teams.length > 0 && (
          <select aria-label="Team" className="input w-auto max-w-full" value={team} onChange={(e) => { setTeam(Number(e.target.value)); page.top() }}>
            <option value={0}>Every team</option>
            {h.teams.map((t) => <option key={t.id} value={t.id}>{"\u2003".repeat(Math.max(0, t.within.length - 1))}{t.name}</option>)}
          </select>
        )}>
        <Table label="People with this qualification" head={head}>
          {list.map((p, i) => {
            const at = !level && p.role.id !== list[i - 1]?.role.id && h.levels.find((l) => l.id === p.role.id)
            return (
              <Fragment key={`${p.role.id} ${p.id}`}>
                {at && <tr className="part"><th colSpan={head.length} scope="rowgroup"><Link to={qualificationPath(at.id)} className="inline-flex items-center gap-2 hover:text-accent"><Level name={at.name} rank={at.rank} of={h.steps} />{!narrowed && <span className="text-small font-normal text-muted">{people(at.people)}</span>}</Link></th></tr>}
                <HolderRow p={p} beside={beside} list={cert ? p.others.filter((r) => r.kind === "role") : p.others} steps={h.steps} w={w} is={w?.people.find((x) => x.id === p.id)} />
              </Fragment>
            )
          })}
        </Table>
      </Listing>
    </section>
  )
}

function HolderRow({ p, beside, list, steps, w, is }: { p: Holder; beside: string; list: ChartRole[]; steps: number; w?: WorkRole; is?: RolePerson }) {
  const [open, setOpen] = useState(false)
  const roles = list.filter((r) => r.kind === "role"), certifications = list.filter((r) => r.kind === "certification")
  return (
    <>
      <tr>
        <td className="sm:min-w-56"><Person p={p} opens line={<>{p.email}{p.disabled && <> <Badge tone="bad">Disabled</Badge></>}</>} /></td>
        {p.teams.length ? <Cell label="Team">{p.teams.map((t) => <span key={t.id} className="block">{t.name}</span>)}</Cell> : <NoCell />}
        {list.length ? <Cell label={beside}>{roles.map((r) => <span key={r.id} className="flex flex-wrap items-center gap-x-2">{r.name}{r.level && <Level name={r.level} rank={r.rank} of={steps} />}</span>)}{certifications.length > 0 && <Certified list={certifications} />}</Cell> : <NoCell />}
        {w && (is ? <><Cell label="How far"><HowFar s={is.standing} returned={is.last.kind === "returned"} of={nameOf(is.email, is.name)} /></Cell><Since p={is} /><td><Acts w={w} p={is} open={open} setOpen={setOpen} /></td></> : <><NoCell /><NoCell /><td /></>)}
      </tr>
      {w && is && open && <History w={w} p={is} span={6} />}
    </>
  )
}

/** Who had it once, or was declined, for whoever decides in it. */
function Left({ w }: { w: WorkRole }) {
  const [past, setPast] = useKept("past", false)
  const left = w.people.filter((p) => p.state !== "requested" && p.state !== "active")
  if (!left.length) return null
  return (
    <section aria-label="Who left or was declined">
      <ShowToo on={past} set={setPast}>Show who left or was declined ({left.length})</ShowToo>
      {past && <div className="mt-3"><Table label="Who left or was declined" head={["Person", "State", "Since", null]}>{left.map((p) => <LeftRow key={p.id} w={w} p={p} />)}</Table></div>}
    </section>
  )
}

const STATE: Record<string, string> = { ended: "Ended", declined: "Declined", withdrawn: "Took it back" }

function LeftRow({ w, p }: { w: WorkRole; p: RolePerson }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <tr>
        <td><Person p={p} opens /></td>
        <Cell label="State"><Badge tone="dim">{STATE[p.state] ?? p.state}</Badge></Cell>
        <Since p={p} />
        <td><Acts w={w} p={p} open={open} setOpen={setOpen} /></td>
      </tr>
      {open && <History w={w} p={p} span={4} />}
    </>
  )
}

/** When it became so, who decided it and why. */
const Since = ({ p }: { p: RolePerson }) => <Cell label="Since"><span className="whitespace-nowrap">{day(p.last.at)}</span>{p.last.byEmail && <span className="block text-small text-muted" title={p.last.byEmail}>by {nameOf(p.last.byEmail, p.last.byName)}</span>}{p.last.reason && <span className="block text-small text-muted [overflow-wrap:anywhere]">“{p.last.reason}”</span>}</Cell>

function Acts({ w, p, open, setOpen }: { w: WorkRole; p: RolePerson; open: boolean; setOpen: (on: boolean) => void }) {
  const decide = useDecide()
  const [ending, setEnding] = useState(false)
  return (
    <>
      <span className="flex flex-wrap justify-end gap-1.5 max-sm:justify-start">
        {p.state === "active" && <Button asChild variant="normal" size="sm"><Link to={wayPath(w.id, p.id)}>Open<span className="sr-only"> {nameOf(p.email, p.name)}</span></Link></Button>}
        <Button type="button" variant="plain" size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>History<ChevronDown aria-hidden className={open ? "rotate-180" : ""} /><span className="sr-only"> of {nameOf(p.email, p.name)}</span></Button>
        {w.owner && p.state === "active" && <Button type="button" variant="danger" size="sm" onClick={() => { decide.reset(); setEnding(true) }}>End<span className="sr-only"> for {nameOf(p.email, p.name)}</span></Button>}
      </span>
      {ending && (
        <ReasonWindow title={`End ${w.name} for ${nameOf(p.email, p.name)}?`} line="They no longer have it. The record of it stays, and they can ask again." action="End" busy={decide.isPending} error={decide.error}
          onGo={(reason) => decide.mutate({ role: w.id, person: p.id, decision: "end", reason, revision: p.revision }, { onSuccess: () => setEnding(false) })} onCancel={() => setEnding(false)} />
      )}
    </>
  )
}

function History({ w, p, span }: { w: WorkRole; p: RolePerson; span: number }) {
  const history = useQuery({ queryKey: ["work-role", String(w.id), "history", p.id, p.revision], queryFn: () => api<RoleEvent[]>(`/api/work-roles/${w.id}/people/${p.id}`) })
  return (
    <tr><td colSpan={span}>
      <ReadState query={history} what={`history of ${nameOf(p.email, p.name)}`} />
      {history.data && <ol className="chk pl-3" aria-label={`History of ${nameOf(p.email, p.name)}`}>{history.data.map((e, i) => <li key={i}><Event e={e} /></li>)}</ol>}
    </td></tr>
  )
}

/** Who approves requests for this role. A tick is all there is to it. */
function Trainers({ w }: { w: WorkRole }) {
  const me = useMe(), again = useAgain()
  const [adding, setAdding] = useState(false)
  const [off, setOff] = useState<OrgFace>()
  const set = useMutation({ mutationFn: (req: TrainerRequest) => api(`/api/work-roles/${w.id}/trainers`, req), onSuccess: () => { setAdding(false); setOff(undefined) }, onSettled: again })
  const choices = useRoleChoices(w.id, adding)
  const others = choices.data?.map((p) => ({ ...p, why: p.why || (p.email === me?.email && !w.owner ? "An Owner marks you" : w.trainers.some((t) => t.id === p.id) ? "Trainer already" : undefined) }))
  const active = w.people.filter((p) => p.state === "active" && !w.trainers.some((t) => t.id === p.id) && (w.owner || p.email !== me?.email))
  return (
    <section className="panel" aria-labelledby="trainers">
      <h2 id="trainers" className="section-title">Trainers <span className="count">{w.trainers.length}</span></h2>
      <p className="mb-3 text-small text-muted">Whoever is ticked answers requests for it{w.level && ` at the level ${w.level}`}, and sees nothing else of the Organization's requests. A trainer can tick others. {w.owner ? "" : "Only an Owner or an Admin unticks one."}</p>
      <ul className="-m-1 grid max-h-96 gap-2 overflow-y-auto p-1">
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
