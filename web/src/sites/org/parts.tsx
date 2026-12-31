import { useMutation, useQuery } from "@tanstack/react-query"
import { Check, X } from "lucide-react"
import { type ReactNode, useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Organization, OrgFace, OrgPerson, RoleName, OrgSite, PickPerson, RoleBrief, RoleDecision, RoleRequest } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, Input, Label, Loading, nameOf, Note, ReadError } from "@/components/ui"
import { FormWindow } from "@/components/Window"
import { people } from "@/lib/course"
import { day } from "@/lib/format"
import { useLive } from "@/shared/live"
import { useAgain } from "@/shared/again"
import { useMe } from "@/shared/me"

export const useOrg = () => useLive<OrgSite>(["org"], "/api/org")

/** The Organization or team last looked at, for the next page of the menu. */
let chosen = 0

/** The Organization or team the page is about: the one in the address, else the last one, else the first of theirs. */
export function useChosen(all: Organization[] = []) {
  const [params, set] = useSearchParams()
  const asked = Number(params.get("org")) || chosen
  const one = all.find((o) => o.id === asked) ?? all.find((o) => o.owner) ?? all[0]
  if (one) chosen = one.id
  return [one, (id: number) => { chosen = id; set((p) => { p.set("org", String(id)); return p }, { replace: true }) }] as const
}

/** The Organization a team is in, or itself. */
export const topOf = (all: Organization[], o: Organization): Organization => { const up = all.find((x) => x.id === o.parentId); return up ? topOf(all, up) : o }
/** An Organization or team and all teams in it, as the list has them: each before those in it. */
export function below(all: Organization[], o: Organization): Organization[] {
  const ids = new Set([o.id])
  return all.filter((x) => { if (x.id !== o.id && !ids.has(x.parentId)) return false; ids.add(x.id); return true })
}
/** Who is right in each Organization and team, its Owners first: in it, and in no team of it. */
export function whoIsWhere(all: Organization[], root: number, list: OrgPerson[]) {
  const out = new Map(all.map((o) => [o.id, [] as OrgPerson[]]))
  for (const p of list) {
    const ids = new Set([root, ...p.teams.map((t) => t.id)])
    for (const o of all) if (ids.has(o.id) && !all.some((x) => x.parentId === o.id && ids.has(x.id))) out.get(o.id)!.push(p)
  }
  for (const o of all) {
    const owns = new Set(o.owners?.map((p) => p.id))
    out.get(o.id)!.sort((a, b) => Number(owns.has(b.id)) - Number(owns.has(a.id)))
  }
  return out
}
/** The Work Roles somebody is in, each with its proficiency level and how far up that is, the highest first. */
export const standing = (p: OrgPerson, levels: RoleName[]) => p.roles.filter((r) => r.state === "active")
  .map((r) => ({ id: r.id, name: r.level ? r.name.slice(0, -r.level.length - 2) : r.name, level: r.level, rank: levels.findIndex((l) => l.name === r.level) + 1 }))
  .sort((a, b) => b.rank - a.rank)

/** A proficiency level: its name, and how far up it is as steps. */
export function Level({ name, rank, of }: { name: string; rank: number; of: number }) {
  return (
    <span className="inline-flex flex-none items-center gap-1.5 text-count font-semibold text-violet">
      {of > 1 && of <= 6 && <span aria-hidden className="flex items-end gap-0.5">{Array.from({ length: of }, (_, i) => <span key={i} style={{ height: `${0.25 + (0.5 * (i + 1)) / of}rem` }} className={`w-1 rounded-[1px] ${i < rank ? "bg-violet" : "bg-line"}`} />)}</span>}
      {name}
    </span>
  )
}

/** Work Roles under their category, which without one of its own is the Organization or team that has them. */
export function byCategory(all: Organization[], old: boolean) {
  const by = new Map<string, { title: string; roles: { o: Organization; levels: RoleBrief[] }[] }>()
  for (const o of all) for (const levels of together(o.roles.filter((r) => old || !r.archived))) {
    const title = levels[0].category || o.name, key = title.toLowerCase()
    const part = by.get(key) ?? { title, roles: [] }
    part.roles.push({ o, levels })
    by.set(key, part)
  }
  return [...by.values()].sort((a, b) => a.title.localeCompare(b.title))
}
/** The categories in use, each once. */
export const categoriesOf = (all: Organization[]) => {
  const by = new Map<string, string>()
  for (const r of all.flatMap((o) => o.roles)) if (r.category && !by.has(r.category.toLowerCase())) by.set(r.category.toLowerCase(), r.category)
  return [...by.values()].sort((a, b) => a.localeCompare(b))
}

const NEW = "\n" // no category can have this name

/** What a Work Role is listed under: one of the categories in use, a new one, or none. */
export function CategoryField({ all, none, value, onChange }: { all: Organization[]; none: string; value: string; onChange: (v: string) => void }) {
  const list = categoriesOf(all), [fresh, setFresh] = useState(false)
  return (
    <>
      <Label htmlFor="role-category" className="mt-3 mb-1.5 text-small font-semibold">Category</Label>
      <select id="role-category" className="input" value={fresh ? NEW : value} onChange={(e) => { const own = e.target.value === NEW; setFresh(own); onChange(own ? "" : e.target.value) }}>
        <option value="">None: under {none}</option>
        {list.map((c) => <option key={c}>{c}</option>)}
        <option value={NEW}>New category...</option>
      </select>
      {fresh && <>
        <Label htmlFor="role-new-category" className="mt-3 mb-1.5 text-small font-semibold">Name of the new category</Label>
        <Input id="role-new-category" required autoFocus maxLength={80} autoComplete="off" placeholder="Red Team" value={value} onChange={(e) => onChange(e.target.value)} />
      </>}
      <p className="mt-1 text-small text-muted">Work Roles are listed under it.</p>
    </>
  )
}

/** How many Work Roles are in use there, whatever levels each has. */
export const rolesIn = (o: Organization) => new Set(o.roles.filter((r) => !r.archived).map((r) => r.name)).size
/** The names of all a team is in, and its own. */
export const pathOf = (o: Organization) => [...o.within, o.name].join(" / ")

/** Picks among Organizations and teams, each under what it is in. */
export function OrgSelect({ id, all, value, onChange, none }: { id: string; all: Organization[]; value: number; onChange: (id: number) => void; none?: string }) {
  return (
    <select id={id} className="input" value={value} onChange={(e) => onChange(Number(e.target.value))}>
      {none !== undefined && <option value={0}>{none}</option>}
      {all.map((o) => <option key={o.id} value={o.id}>{"\u2003".repeat(o.within.length)}{o.name}</option>)}
    </select>
  )
}

/** Goes to another Organization or team, where there is more than one. */
export function Switch({ all, one, go }: { all: Organization[]; one: Organization; go: (id: number) => void }) {
  if (all.length < 2) return null
  return (
    <div className="min-w-[min(100%,15rem)] flex-[0_1_20rem]">
      <Label htmlFor="org" className="mb-1.5 text-small font-semibold">Organization or team</Label>
      <OrgSelect id="org" all={all} value={one.id} onChange={go} />
    </div>
  )
}

/** The page of one Organization, once it is read: that it is on its way, or that there is none. owned: only those they run. */
export function WithOrg({ owned, children }: { owned?: boolean; children: (one: Organization, site: OrgSite, go: (id: number) => void) => ReactNode }) {
  const site = useOrg()
  const [one, go] = useChosen(site.data?.organizations.filter((o) => o.owner || !owned))
  return (
    <>
      {site.isError && <ReadError what="The Organizations" error={site.error} onRetry={() => site.refetch()} retrying={site.isFetching} stale={!!site.data} className="mb-4" />}
      {site.isPending && <Loading what="the Organizations" />}
      {site.data && (one ? children(one, site.data, go) : <><h1 className="mb-4.5">Org</h1><EmptyState title="Nothing here for you now">An Admin makes an Organization and names its first Owner. An Owner marks trainers of a Work Role.</EmptyState></>)}
    </>
  )
}

/** The levels of one Work Role, which are its rows with the same name, together. */
export function together(roles: RoleBrief[]) {
  const by = new Map<string, RoleBrief[]>()
  for (const r of roles) by.set(r.name, [...by.get(r.name) ?? [], r])
  return [...by.values()]
}

/** Where to open a Work Role, and its level where it has some. */
export function LevelLink({ r }: { r: RoleBrief }) {
  return (
    <Link to={`/org/roles/${r.id}`} className="way flex-nowrap gap-2 px-3 py-2 hover:border-accent hover:bg-hover">
      <b className="min-w-0 flex-1 [overflow-wrap:anywhere]">{r.level || "Everybody in it"}<span className="sr-only">, {r.name}</span></b>
      {r.asking > 0 && <Badge tone="warn">{r.asking} asking</Badge>}
      <Badge tone={r.people ? "info" : "dim"}>{people(r.people)}</Badge>
    </Link>
  )
}

/** A Work Role as a card: what it is, and who is in it at each level. */
export function RoleCard({ levels, of }: { levels: RoleBrief[]; of?: string }) {
  const [first] = levels, untrained = levels.filter((r) => !r.trainers && !r.archived)
  return (
    <article className="panel flex flex-col gap-3">
      <h3 className="part">{first.name}{levels.every((r) => r.archived) && <span className="ml-2"><Badge tone="dim">Archived</Badge></span>}</h3>
      {of && <p className="-mt-2 text-small text-muted">Of {of}</p>}
      {first.description && <p className="flex-1 text-small text-muted">{first.description}</p>}
      <div className="grid gap-1.5">{levels.map((r) => <LevelLink key={r.id} r={r} />)}</div>
      {untrained.length > 0 && <p className="text-small text-gold">No trainer{levels.length > 1 && `: ${untrained.map((r) => r.level).join(", ")}`}</p>}
    </article>
  )
}

/** Approves or declines a request, or ends a Work Role. */
export function useDecide() {
  const again = useAgain()
  return useMutation({
    mutationFn: ({ role, person, decision, ...req }: RoleDecision & { role: number; person: number; decision: "approve" | "decline" | "end" }) => api(`/api/work-roles/${role}/people/${person}/${decision}`, req satisfies RoleDecision),
    onSettled: again,
  })
}

/** Somebody who asks for a Work Role, with the two answers. more: name the Organization too. */
export function Asking({ a, role, more }: { a: RoleRequest; role?: boolean; more?: boolean }) {
  const decide = useDecide(), own = useMe()?.email === a.person.email
  const [declining, setDeclining] = useState(false)
  const name = nameOf(a.person.email, a.person.name)
  return (
    <li className="way">
      <Person p={a.person} line={<>{role && <>asks for <Link to={`/org/roles/${a.roleId}`} className="font-semibold text-ink hover:text-accent">{a.role}</Link>{more && ` in ${a.organization}`}, </>}{day(a.at)}</>} />
      {a.reason && <q className="min-w-0 flex-[1_1_16rem] border-l-2 border-border pl-3 text-muted [overflow-wrap:anywhere] [quotes:none]">{a.reason}</q>}
      {own ? <span className="text-small text-muted">Yours: somebody else answers it.</span> : <span className="acts">
        <Button type="button" variant="add" size="sm" disabled={decide.isPending} onClick={() => decide.mutate({ role: a.roleId, person: a.person.id, decision: "approve", reason: "", revision: a.revision })}><Check aria-hidden /> Approve<span className="sr-only"> {name} for {a.role}</span></Button>
        <Button type="button" variant="danger" size="sm" disabled={decide.isPending} onClick={() => { decide.reset(); setDeclining(true) }}><X aria-hidden /> Decline<span className="sr-only"> {name} for {a.role}</span></Button>
      </span>}
      {decide.isError && !declining && <Note tone="bad" role="alert" className="w-full">{decide.error.message}</Note>}
      {declining && (
        <ReasonWindow title={`Decline ${name}?`} line={`They stay out of ${a.role}, read your reason and can ask again.`} action="Decline" busy={decide.isPending} error={decide.error}
          onGo={(reason) => decide.mutate({ role: a.roleId, person: a.person.id, decision: "decline", reason, revision: a.revision }, { onSuccess: () => setDeclining(false) })} onCancel={() => setDeclining(false)} />
      )}
    </li>
  )
}

/** Asks why, which the person reads and the record keeps. */
export function ReasonWindow({ title, line, action, busy, error, onGo, onCancel }: { title: string; line: ReactNode; action: string; busy: boolean; error: Error | null; onGo: (reason: string) => void; onCancel: () => void }) {
  return (
    <FormWindow title={title} line={line} action={action} busy={busy} error={error} onSubmit={(v) => onGo(v.reason)} onCancel={onCancel}>
      <Label htmlFor="reason" className="mt-3 mb-1.5 text-small font-semibold">Reason</Label>
      <textarea id="reason" name="reason" required maxLength={500} rows={3} className="input" />
    </FormWindow>
  )
}

/** Someone, with one line below their name. */
export function Person({ p, line = p.email }: { p: OrgFace; line?: ReactNode }) {
  return (
    <span className="flex min-w-0 flex-[1_1_15rem] items-center gap-2.5">
      <Avatar email={p.email} avatar={p.avatar} size={30} />
      <span className="min-w-0 [overflow-wrap:anywhere]"><b className="block" title={p.email}>{nameOf(p.email, p.name)}</b><span className="block text-small text-muted">{line}</span></span>
    </span>
  )
}

/** Who may be chosen as a trainer of a Work Role. */
export const useRoleChoices = (id: number, enabled: boolean) => useQuery({ queryKey: ["work-role-choices", id], queryFn: () => api<PickPerson[]>(`/api/work-roles/${id}/choices`), enabled })
