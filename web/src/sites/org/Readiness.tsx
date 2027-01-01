import { useMutation } from "@tanstack/react-query"
import { Award, Download, IdCard, Pencil } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { PersonStanding, Readiness as Ready, ReadyLine, ReadyRole, ReadyTeam, TargetRequest } from "@/api/types"
import { Badge, Button, EmptyState, Input, Label, PageHeader, ReadState } from "@/components/ui"
import { FormWindow } from "@/components/Window"
import { plural } from "@/lib/course"
import { day } from "@/lib/format"
import { titleOf } from "@/lib/roles"
import { useAgain } from "@/shared/again"
import { Cell, Listing, paged, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { usePage } from "@/shared/page"
import { useKept } from "@/shared/place"
import { HowFar, STAGE } from "@/shared/Standing"
import { Level, Num, Person, qualificationPath, Switch, wayPath, WithChart } from "./parts"

/** Whether each team has the people it needs: how many are ready in each qualification, on the way and missing. Everybody in
 * the Organization reads the sums. Its Owners also set what each team needs, and see who is how far. */
export function Readiness() {
  return <WithChart>{(one, all, go) => (
    <>
      <PageHeader title="Readiness" line={`Does ${one.name} have the people it needs? What a team needs blocks nothing: it is there to look at.`}><Switch all={all} one={one} go={go} /></PageHeader>
      <Of key={one.id} id={one.id} owner={one.owner} levels={one.levels.length} />
    </>
  )}</WithChart>
}

/** Who fills a place, and who is on the way to one. */
const onTheWay = (l: ReadyLine) => l.role + l.training + l.qualified + l.signing + l.submitted + l.certified - l.ready

function Of({ id, owner, levels }: { id: number; owner: boolean; levels: number }) {
  const r = useLive<Ready>(["readiness", id], `/api/org/${id}/readiness`)
  const [picked, pick] = useKept("role", 0)
  const roles = r.data?.roles ?? [], role = roles.find((x) => x.id === picked) ?? roles[0], top = r.data?.teams[0]
  return (
    <>
      <ReadState query={r} what="readiness" />
      {r.data && (!role || !top ? <EmptyState title="Nothing to count yet">{owner ? "Put people in a qualification, and it shows here who is ready. Then say how many each team needs." : "Once people have a qualification, it shows here how many are ready."}</EmptyState> : (
        <div className="grid gap-7">
          <div className="grid items-start gap-5 xl:grid-cols-[minmax(17rem,2fr)_minmax(0,5fr)]">
            <section aria-labelledby="whole">
              <h2 id="whole" className="section-title mb-3">At a glance</h2>
              <ul className="rows">{roles.map((x, i) => <li key={x.id}><button type="button" className="way" aria-pressed={x.id === role.id} onClick={() => pick(x.id)}><Glance x={x} l={top.counts[i]} levels={levels} /></button></li>)}</ul>
              <Legend />
            </section>
            <Teams teams={r.data.teams} role={role} at={roles.indexOf(role)} />
          </div>
          {owner && <Who id={id} roles={roles} teams={r.data.teams.slice(1)} levels={levels} />}
        </div>
      ))}
    </>
  )
}

/** Ready, on the way and missing beside each other, as parts of what is needed or there, whichever is more. */
export function Stack({ l, label }: { l: ReadyLine; label: string }) {
  const way = onTheWay(l), all = Math.max(1, l.needs, l.ready + way), missing = Math.max(0, l.needs - l.ready - way)
  return (
    <span role="img" aria-label={`${label}: ${l.ready} ready, ${way} on the way${l.needs ? `, ${l.needs} needed` : ""}`} className="flex h-3 w-full gap-px overflow-hidden rounded-sm bg-control">
      {[[l.ready, "bg-green"], [way, "bg-gold"], [missing, "border border-dashed border-danger"]].map(([n, look]) => Number(n) > 0 && <i key={String(look)} className={`h-full ${look}`} style={{ width: `${(100 * Number(n)) / all}%` }} />)}
    </span>
  )
}
export const Legend = () => (
  <p className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1 text-small text-muted">
    {[["Ready", "bg-green"], ["On the way", "bg-gold"], ["Nobody yet", "border border-dashed border-danger"]].map(([word, look]) => <span key={word} className="inline-flex items-center gap-1.5"><i aria-hidden className={`size-3 rounded-sm ${look}`} />{word}</span>)}
  </p>
)

/** What is missing, in a word. */
function Missing({ l }: { l: ReadyLine }) {
  if (!l.needs) return <span className="text-small text-muted">No number set</span>
  if (!l.missing) return <Badge tone="ok">Enough</Badge>
  return onTheWay(l) >= l.missing ? <Badge tone="warn">{l.missing} missing, enough on the way</Badge> : <Badge tone="bad">{l.missing} missing</Badge>
}

function Glance({ x, l, levels }: { x: ReadyRole; l: ReadyLine; levels: number }) {
  const Icon = x.kind === "certification" ? Award : IdCard
  return (
    <span className="grid w-full min-w-0 gap-1.5">
      <span className="flex flex-wrap items-center gap-x-2.5 gap-y-1"><Icon aria-hidden className={`size-4 flex-none ${x.kind === "certification" ? "text-gold" : "text-accent"}`} /><b className="min-w-0 [overflow-wrap:anywhere]">{x.name}</b>{x.level && <Level name={x.level} rank={x.rank} of={levels} />}<span className="ml-auto"><Missing l={l} /></span></span>
      <Stack l={l} label={titleOf(x)} />
      <span className="text-small text-muted">{l.ready} ready, {onTheWay(l)} on the way{l.needs > 0 && `, ${l.needs} needed`}</span>
    </span>
  )
}

/** One qualification in each team: a team counts everybody in it, and needs what it and the teams in it need. */
function Teams({ teams, role, at }: { teams: ReadyTeam[]; role: ReadyRole; at: number }) {
  const [setting, setSetting] = useState<ReadyTeam>(), base = teams[0].within.length, owner = teams.some((t) => t.owner), name = titleOf(role)
  return (
    <section aria-labelledby="teams" className="min-w-0">
      <h2 id="teams" className="section-title mb-3"><Link to={qualificationPath(role.id)} className="hover:text-accent">{name}</Link></h2>
      <Table label={`${name} in each team`} head={["Team", "Ready", "On the way", "Needed", "How it stands", ...(owner ? [null] : [])]} nums={["Ready", "On the way", "Needed"]}>
        {teams.map((t) => {
          const l = t.counts[at], deep = t.within.length - base
          return (
            <tr key={t.id}>
              <td><span className="flex min-w-40 gap-2.5 [overflow-wrap:anywhere]" style={{ paddingLeft: `${Math.max(0, deep - 1) * 1.5}rem` }}>{deep > 0 && <span aria-hidden className="mb-1.5 h-4 w-4 flex-none rounded-bl-md border-b-2 border-l-2 border-green" />}<b className="name">{t.name}</b></span></td>
              <Cell label="Ready" num><Num n={l.ready} tone="text-green" /></Cell>
              <Cell label="On the way" num><Num n={onTheWay(l)} tone="text-gold" /></Cell>
              <Cell label="Needed" num><Num n={l.needs} tone="text-blue" />{l.own !== l.needs && l.own > 0 && <span className="block text-small text-muted">{l.own} of them here</span>}</Cell>
              <Cell label="How it stands"><span className="grid min-w-40 gap-1.5"><Stack l={l} label={t.name} /><span><Missing l={l} /></span></span></Cell>
              {owner && <td>{t.owner && <span className="flex justify-end max-sm:justify-start"><Button type="button" variant="edit" size="sm" onClick={() => setSetting(t)}><Pencil aria-hidden /> Change<span className="sr-only"> how many {t.name} needs</span></Button></span>}</td>}
            </tr>
          )
        })}
      </Table>
      <p className="mt-2.5 text-small text-muted">Ready means certified, or for a qualification without a Skillbook, done with its training. A level counts for itself.</p>
      {setting && <Target key={setting.id} t={setting} role={role} l={setting.counts[at]} inside={teams.some((t) => t.parentId === setting.id)} onClose={() => setSetting(undefined)} />}
    </section>
  )
}

function Target({ t, role, l, inside, onClose }: { t: ReadyTeam; role: ReadyRole; l: ReadyLine; inside: boolean; onClose: () => void }) {
  const again = useAgain()
  const m = useMutation({ mutationFn: (needs: number) => api(`/api/org/${t.id}/targets`, { roleId: role.id, needs, was: l.own } satisfies TargetRequest), onSuccess: onClose, onSettled: again })
  return (
    <FormWindow title={`How many does ${t.name} need?`} line={<>In {titleOf(role)}.{inside && " Count only whom it needs beside its teams: what those need is added by itself."}</>} action="Save" busy={m.isPending} error={m.error} onSubmit={(v) => m.mutate(Number(v.needs))} onCancel={onClose}>
      <Label htmlFor="needs" className="mt-3 mb-1.5 text-small font-semibold">People</Label>
      <Input id="needs" name="needs" type="number" min={0} max={10000} step={1} required defaultValue={l.own} className="max-w-32" />
      <p className="mt-1 text-small text-muted">0 takes the number away.</p>
    </FormWindow>
  )
}

const QUIET = [14, 30, 90]

/** Who is how far, whoever waits longest first, for the Owners. */
function Who({ id, roles, teams, levels }: { id: number; roles: ReadyRole[]; teams: ReadyTeam[]; levels: number }) {
  const [stage, setStage] = useKept("stage", ""), [role, setRole] = useKept("who-role", 0), [team, setTeam] = useKept("who-team", 0), [quiet, setQuiet] = useKept("quiet", 0)
  const only = [stage && `stage:${stage}`, role && `role:${role}`, team && `team:${team}`, quiet && `quiet:${quiet}`].filter(Boolean).join(",")
  const page = usePage<PersonStanding>(["readiness", String(id), "who"], `/api/org/${id}/standings/page`, { only })
  const now = new Date(), file = `/api/org/${id}/standings/file?${new URLSearchParams({ ...(page.search.trim() && { search: page.search.trim() }), ...(only && { only }) })}`
  const pick = (label: string, value: number | string, set: (v: string) => void, options: [number | string, string][]) => (
    <select aria-label={label} className="input w-auto max-w-full" value={value} onChange={(e) => { set(e.target.value); page.top() }}>{options.map(([v, name]) => <option key={v} value={v}>{name}</option>)}</select>
  )
  return (
    <section aria-labelledby="who">
      <h2 id="who" className="section-title mb-3">Who is how far</h2>
      <Listing what="people" {...paged(page)} onClear={() => { setStage(""); setRole(0); setTeam(0); setQuiet(0) }} empty={<p className="panel none">Nobody has a qualification yet.</p>}
        filters={<>
          {pick("Stage", stage, setStage, [["", "Every stage"], ...Object.entries(STAGE).map(([k, [, word]]): [string, string] => [k, `${word} (${page.data?.counts?.[`stage:${k}`] ?? 0})`])])}
          {roles.length > 1 && pick("Qualification", role, (v) => setRole(Number(v)), [[0, "Every qualification"], ...roles.map((r): [number, string] => [r.id, titleOf(r)])])}
          {teams.length > 0 && pick("Team", team, (v) => setTeam(Number(v)), [[0, "Every team"], ...teams.map((t): [number, string] => [t.id, t.name])])}
          {pick("Nothing happened for", quiet, (v) => setQuiet(Number(v)), [[0, "However long"], ...QUIET.map((n): [number, string] => [n, `Nothing for ${n} days`])])}
        </>}
        after={<Button asChild variant="normal"><a href={file} download><Download aria-hidden /> Export</a></Button>}>
        <Table label="Who is how far" head={["Person", "Qualification", "Team", "How far", "Nothing new for", null]}>
          {page.data?.items.map((p) => (
            <tr key={`${p.role.id} ${p.id}`}>
              <td className="sm:min-w-56"><Person p={p} opens /></td>
              <Cell label="Qualification"><span className="flex flex-wrap items-center gap-x-2">{p.role.name}{p.role.level && <Level name={p.role.level} rank={p.role.rank} of={levels} />}</span></Cell>
              <Cell label="Team">{p.teams.length ? p.teams.map((t) => <span key={t.id} className="block">{t.name}</span>) : <span className="text-muted">-</span>}</Cell>
              <Cell label="How far"><HowFar s={p.standing} of={p.name || p.email} /></Cell>
              <Cell label="Nothing new for">{p.standing.stage === "certified" ? <span className="text-muted">Done</span> : <>{plural(Math.max(0, Math.floor((now.getTime() - Date.parse(p.since)) / 864e5)), "day")}<span className="block text-small text-muted">since {day(p.since)}</span></>}</Cell>
              <td><span className="flex justify-end max-sm:justify-start"><Button asChild variant="normal" size="sm"><Link to={wayPath(p.role.id, p.id)}>Open<span className="sr-only"> {p.name || p.email}, {titleOf(p.role)}</span></Link></Button></span></td>
            </tr>
          ))}
        </Table>
      </Listing>
    </section>
  )
}
