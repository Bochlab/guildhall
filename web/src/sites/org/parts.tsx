import { useMutation, useQuery } from "@tanstack/react-query"
import { Award, Check, IdCard, X } from "lucide-react"
import { Fragment, type ReactNode, useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { ChartPerson, ChartRole, ChartTeam, Me, Organization, OrgChart, OrgFace, OrgSite, PickPerson, RoleBrief, RoleDecision, RoleRequest } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, Input, Label, Loading, nameOf, Note, ReadError } from "@/components/ui"
import { Stats } from "@/components/more"
import { FormWindow } from "@/components/Window"
import { people } from "@/lib/course"
import { day } from "@/lib/format"
import { QualificationArt } from "@/shared/Art"
import { useLive } from "@/shared/live"
import { useAgain } from "@/shared/again"
import { useMe } from "@/shared/me"

/** Whether they work as an Owner now, or as an Admin, who runs every Organization. */
export const runsOne = (me?: Me) => !!me && (me.viewAs ? me.viewAs === "owner" || me.viewAs === "admin" : me.roles.includes("owner"))

export const useOrg = (enabled = true) => useLive<OrgSite>(["org"], "/api/org", { enabled })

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
/** What the kinds of a qualification are called. */
export const KIND: Record<string, string> = { role: "Work Role", certification: "Certification" }

/** The qualifications of somebody in the chart: the Work Role they are furthest in first, and their certifications. */
export const standing = (p: ChartPerson) => ({ roles: p.roles.filter((r) => r.kind === "role"), certifications: p.roles.filter((r) => r.kind === "certification") })

/** The certifications somebody has, by name. */
export const Certified = ({ list, className = "" }: { list: ChartRole[]; className?: string }) => (
  <span className={`flex min-w-0 items-center gap-1 text-count text-gold ${className}`}><Award aria-hidden className="size-3.5 flex-none" /><span className="sr-only">Certifications: </span><span className="min-w-0 truncate" title={list.map((r) => r.name).join("\n")}>{list.map((r) => r.name).join(", ")}</span></span>
)

/** A proficiency level: its name, and how far up it is as steps. */
export function Level({ name, rank, of }: { name: string; rank: number; of: number }) {
  return (
    <span className="inline-flex flex-none items-center gap-1.5 text-count font-semibold text-violet">
      {of > 1 && of <= 6 && <span aria-hidden className="flex items-end gap-0.5">{Array.from({ length: of }, (_, i) => <span key={i} style={{ height: `${0.25 + (0.5 * (i + 1)) / of}rem` }} className={`w-1 rounded-[1px] ${i < rank ? "bg-violet" : "bg-line"}`} />)}</span>}
      {name}
    </span>
  )
}

/** Qualifications under their category. One without is under the Organization or team that has it, a certification under its kind. */
export function byCategory<O extends Organization>(all: O[], old: boolean) {
  const by = new Map<string, { title: string; roles: { o: O; levels: RoleBrief[] }[] }>()
  for (const o of all) for (const levels of together(o.roles.filter((r) => old || !r.archived))) {
    const [r] = levels, title = r.category || (r.kind === "certification" ? "Certifications" : o.name), key = title.toLowerCase()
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

/** What a qualification is listed under: one of the categories in use, a new one, or none. */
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
      <p className="mt-1 text-small text-muted">Qualifications are listed under it.</p>
    </>
  )
}

/** How many qualifications are in use there, whatever levels each has. */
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
      {site.data && (one ? children(one, site.data, go) : <><h1 className="mb-4.5">Org</h1><EmptyState title="Nothing here for you now">An Admin makes an Organization and names its first Owner. An Owner marks trainers of a qualification.</EmptyState></>)}
    </>
  )
}

/** The Organizations whoever looks belongs to, or works in, with who is where. */
export function WithChart({ children }: { children: (one: ChartTeam, all: ChartTeam[], go: (id: number) => void) => ReactNode }) {
  const chart = useLive<OrgChart>(["org-chart"], "/api/org/chart")
  const [one, go] = useChosen(chart.data?.teams)
  return (
    <>
      {chart.isError && <ReadError what="The Organization" error={chart.error} onRetry={() => chart.refetch()} retrying={chart.isFetching} stale={!!chart.data} className="mb-4" />}
      {chart.isPending && <Loading what="the Organization" />}
      {chart.data && (one ? children(one as ChartTeam, chart.data.teams, go) : <><h1 className="mb-4.5">Org</h1><EmptyState title="You are in no Organization">An Admin makes one and names its first Owner. An Owner invites its people.</EmptyState></>)}
    </>
  )
}

/** A team in a table, under what it is in: a green corner leads to it. Its name opens it for whoever runs it. row:
 * and so does the whole row. */
export function TeamCell({ t, top, row, children }: { t: Organization; top: Organization; row?: boolean; children?: ReactNode }) {
  return (
    <span className="flex min-w-52 gap-2.5 [overflow-wrap:anywhere]" style={{ paddingLeft: `${Math.max(0, t.within.length - top.within.length - 1) * 1.75}rem` }}>
      {t.within.length > top.within.length && <span aria-hidden className="mb-2 h-4 w-4 flex-none rounded-bl-md border-b-2 border-l-2 border-green" />}
      <span className="min-w-0">
        {t.owner ? <Link to={teamPath(t.id)} className={`name hover:text-accent ${row ? "opens" : ""}`}>{t.name}</Link> : <b className="name">{t.name}</b>}
        {t.description && <span className="block text-small text-muted">{t.description}</span>}
        {children}
      </span>
    </span>
  )
}
/** A number of its column's color. None is gray. */
export const Num = ({ n, tone }: { n: number; tone: string }) => <b className={`font-display text-lead leading-6.5 ${n ? tone : "font-normal text-muted"}`}>{n}</b>

/** The levels of one Work Role, which are its rows with the same name, together. */
export function together(roles: RoleBrief[]) {
  const by = new Map<string, RoleBrief[]>()
  for (const r of roles) by.set(r.name, [...by.get(r.name) ?? [], r])
  return [...by.values()]
}

/** Where a qualification opens: at one of its levels, or with everybody who has it at any. */
export const qualificationPath = (id: number, all?: boolean) => `/org/qualifications/${id}${all ? "?levels=all" : ""}`

/** A qualification as a card, which opens everybody who has it: what it is, and how many are in it at each level, which
 * opens that level. under: its category. answers: whoever looks decides who gets it, and is told what it lacks. */
export function RoleCard({ levels, under, of, answers = true }: { levels: RoleBrief[]; under: string; of?: string; answers?: boolean }) {
  const [first] = levels, several = levels.length > 1, cert = first.kind === "certification", Icon = cert ? Award : IdCard
  const untrained = answers ? levels.filter((r) => !r.trainers && !r.archived) : [], asking = levels.reduce((n, r) => n + r.asking, 0)
  const word = (r: RoleBrief) => r.level || (r.people === 1 ? "person" : "people")
  return (
    <li className="flex">
      <article className="bp">
        <QualificationArt q={first} under={under} />
        <div className="flex flex-1 flex-col gap-2 p-3 [overflow-wrap:anywhere]">
          <h2 className="name"><Link to={qualificationPath(first.id, several)} className="opens">{first.name}</Link></h2>
          <p className="-mt-1.5 flex items-center gap-1.5 text-count text-muted"><Icon aria-hidden className={`size-3.5 flex-none ${cert ? "text-gold" : ""}`} /><span className="min-w-0 truncate" title={of}>{KIND[first.kind]}{of && ` of ${of}`}</span></p>
          {first.description && <p className="line-clamp-2 text-small text-muted" title={first.description}>{first.description}</p>}
          {(asking > 0 || untrained.length > 0 || levels.every((r) => r.archived)) && (
            <p className="flex flex-wrap gap-1.5">
              {asking > 0 && <Badge tone="warn">{asking} asking</Badge>}
              {untrained.length > 0 && <Badge tone="dim">No trainer{untrained.length < levels.length && `: ${untrained.map((r) => r.level).join(", ")}`}</Badge>}
              {levels.every((r) => r.archived) && <Badge tone="dim">Archived</Badge>}
            </p>
          )}
          <div className="mt-auto"><Stats of={levels.map((r) => [r.people, word(r), several ? { to: qualificationPath(r.id), says: `${first.name}, ${r.level}: ${people(r.people)}${r.asking ? `, ${r.asking} asking` : ""}` } : undefined])} /></div>
        </div>
      </article>
    </li>
  )
}

/** What whoever decides can do about somebody in a Work Role. */
export type Deciding = "approve" | "decline" | "end" | "qualify" | "open-skillbook" | "decline-skillbook" | "certify" | "return"
export function useDecide() {
  const again = useAgain()
  return useMutation({
    mutationFn: ({ role, person, decision, ...req }: RoleDecision & { role: number; person: number; decision: Deciding }) => api(`/api/work-roles/${role}/people/${person}/${decision}`, req satisfies RoleDecision),
    onSettled: again,
  })
}

/** Where one person's way through a Work Role opens, and its Skillbook. */
export const wayPath = (role: number, person: number) => `/org/qualifications/${role}/people/${person}`
export const bookPath = (role: number, version?: number) => `/org/qualifications/${role}/skillbook${version ? `?version=${version}` : ""}`

/** What somebody waits for: a Work Role, its Skillbook, to be certified, or that a new version of a Skillbook is approved. The
 * first two are answered here, the others after a look at all of it. more: name the Organization too. */
export function Asking({ a, role, more }: { a: RoleRequest; role?: boolean; more?: boolean }) {
  const decide = useDecide(), me = useMe(), own = me?.email === a.person.email, book = a.kind === "skillbook"
  const [declining, setDeclining] = useState(false)
  const runs = useOrg(own).data?.organizations.some((o) => o.owner && o.id === a.organizationId) // who begins their own
  const name = nameOf(a.person.email, a.person.name)
  const link = <Link to={`/org/qualifications/${a.roleId}`} className="font-semibold text-ink hover:text-accent">{a.role}</Link>, where = more && ` in ${a.organization}`
  const does = ({ skillbook: "asks for the Skillbook of ", certify: "submitted the Skillbook of ", version: "changed the Skillbook of " } as Record<string, string>)[a.kind] ?? "asks for "
  const [yes, no] = book ? ["open-skillbook", "decline-skillbook"] as const : ["approve", "decline"] as const
  const look = a.kind === "certify" ? ["Look and certify", wayPath(a.roleId, a.person.id)] : a.kind === "version" ? ["Look and approve", bookPath(a.roleId)] : undefined
  return (
    <li className="way">
      <Person p={a.person} line={<>{role || a.kind !== "role" ? <>{does}{link}{where}, </> : null}{day(a.at)}</>} />
      {a.reason && <q className="min-w-0 flex-[1_1_16rem] border-l-2 border-border pl-3 text-muted [overflow-wrap:anywhere] [quotes:none]">{a.reason}</q>}
      {own && a.kind !== "version" && (a.kind === "certify" || !runs) ? <span className="text-small text-muted">Yours: somebody else answers it.</span>
        : look ? <span className="acts"><Button asChild variant="normal" size="sm"><Link to={look[1]}>{look[0]}<span className="sr-only">: {name}, {a.role}</span></Link></Button></span>
        : <span className="acts">
          {book && <Button asChild variant="plain" size="sm"><Link to={wayPath(a.roleId, a.person.id)}>How far they are<span className="sr-only">: {name}</span></Link></Button>}
          <Button type="button" variant="add" size="sm" disabled={decide.isPending} onClick={() => decide.mutate({ role: a.roleId, person: a.person.id, decision: yes, reason: "", revision: a.revision })}><Check aria-hidden /> Approve<span className="sr-only"> {name} for {book && "the Skillbook of "}{a.role}</span></Button>
          <Button type="button" variant="danger" size="sm" disabled={decide.isPending} onClick={() => { decide.reset(); setDeclining(true) }}><X aria-hidden /> Decline<span className="sr-only"> {name} for {book && "the Skillbook of "}{a.role}</span></Button>
        </span>}
      {decide.isError && !declining && <Note tone="bad" role="alert" className="w-full">{decide.error.message}</Note>}
      {declining && (
        <ReasonWindow title={`Decline ${name}?`} line={book ? "Their Skillbook stays closed. They read your reason and can ask again." : `They stay out of ${a.role}, read your reason and can ask again.`} action="Decline" busy={decide.isPending} error={decide.error}
          onGo={(reason) => decide.mutate({ role: a.roleId, person: a.person.id, decision: no, reason, revision: a.revision }, { onSuccess: () => setDeclining(false) })} onCancel={() => setDeclining(false)} />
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

/** Where a team opens, for whoever runs it. */
export const teamPath = (id: number) => `/org/teams/${id}`
/** Where somebody's profile opens, for everybody in the Organization. */
export const profilePath = (person: number) => `/org/people/${person}`
/** Somebody's name in a sentence, which opens their profile. */
export const PersonLink = ({ p }: { p: OrgFace }) => <Link to={profilePath(p.id)} className="font-semibold hover:text-accent" title={p.email}>{nameOf(p.email, p.name)}</Link>

/** Things in a sentence: one, another and a third. */
export const listed = (parts: ReactNode[]) => parts.map((x, i) => <Fragment key={i}>{i > 0 && (i === parts.length - 1 ? " and " : ", ")}{x}</Fragment>)
const NAMED = 6 // as many as a sentence still reads well with
/** People in a sentence, each leading to their profile, and how many more. */
export const Names = ({ who }: { who: OrgFace[] }) => <>{listed([...who.slice(0, NAMED).map((p) => <PersonLink key={p.id} p={p} />), ...(who.length > NAMED ? [`${who.length - NAMED} more`] : [])])}</>

/** Someone, with one line below their name. opens: the name leads to their profile, and so does their whole row. */
export function Person({ p, line = p.email, opens }: { p: OrgFace; line?: ReactNode; opens?: boolean }) {
  return (
    <span className="flex min-w-0 flex-[1_1_15rem] items-center gap-2.5">
      <Avatar email={p.email} avatar={p.avatar} size={30} />
      <span className="min-w-0 [overflow-wrap:anywhere]">{opens ? <Link to={profilePath(p.id)} className="opens block font-bold hover:text-accent" title={p.email}>{nameOf(p.email, p.name)}</Link> : <b className="block" title={p.email}>{nameOf(p.email, p.name)}</b>}<span className="block text-small text-muted">{line}</span></span>
    </span>
  )
}

/** Who may be chosen as a trainer of a Work Role. */
export const useRoleChoices = (id: number, enabled: boolean) => useQuery({ queryKey: ["work-role-choices", id], queryFn: () => api<PickPerson[]>(`/api/work-roles/${id}/choices`), enabled })
