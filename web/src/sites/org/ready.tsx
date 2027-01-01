import { Award, IdCard, Pencil, UserPlus } from "lucide-react"
import { useMutation } from "@tanstack/react-query"
import { type ReactNode, useState } from "react"
import { api } from "@/api/client"
import type { Page, PersonStanding, Readiness, ReadyLine, ReadyRole, ReadyTeam, TargetRequest } from "@/api/types"
import { Avatar, Badge, Button, Input, Label } from "@/components/ui"
import { FormWindow } from "@/components/Window"
import { titleOf } from "@/lib/roles"
import { useAgain } from "@/shared/again"
import { useLive } from "@/shared/live"
import { STAGE } from "@/shared/Standing"
import { GiveWindow, roleIn } from "./change"
import { Level, PersonLink, useOrg } from "./parts"

// What the three views of Readiness share: how places are counted and drawn, and who is in them.

/** Places that are needed: filled, with somebody on the way, and open, for which there is nobody yet. Ready and way are
 * everybody, also beyond what is needed. */
export type Sum = { needs: number; filled: number; coming: number; open: number; ready: number; way: number }
export const sumOf = (lines: ReadyLine[]) => lines.reduce<Sum>((s, l) => ({
  needs: s.needs + l.needs, filled: s.filled + l.needs - l.missing, coming: s.coming + l.coming, open: s.open + l.missing - l.coming,
  ready: s.ready + l.ready, way: s.way + l.role + l.training + l.qualified + l.signing + l.submitted + l.certified - l.ready,
}), { needs: 0, filled: 0, coming: 0, open: 0, ready: 0, way: 0 })

/** What every view draws. owner: whoever looks reads who it is. */
export type View = { data: Readiness; levels: number; owner: boolean }
const any = (l: ReadyLine) => l.needs > 0 || sumOf([l]).ready + sumOf([l]).way > 0
/** Whether a qualification belongs to this team itself, and is not only the sum of the teams in it. */
export function itself(teams: ReadyTeam[], t: ReadyTeam, i: number) {
  const own = sumOf([t.counts[i]]), under = sumOf(teams.filter((x) => x.parentId === t.id).map((x) => x.counts[i]))
  return any(t.counts[i]) && (t.counts[i].own > 0 || own.ready + own.way > under.ready + under.way)
}
export const teamsWith = (teams: ReadyTeam[], i: number) => teams.filter((t) => itself(teams, t, i))
/** What is missing comes first: nobody yet, then somebody on the way. */
export const worst = (a: Sum, b: Sum) => b.open - a.open || b.coming - a.coming || Number(b.needs > 0) - Number(a.needs > 0)

const MOST = 24 // more places than that are one bar in parts
const LOOK = { filled: "bg-green", coming: "bg-gold", open: "border border-dashed border-danger bg-danger/8" }
const PARTS = ["filled", "coming", "open"] as const

/** One block for each place that is needed: ready, on the way, and a dashed one for nobody yet. Who is there beyond that is
 * a dot behind them. */
export function Places({ s, label, tall }: { s: Sum; label: string; tall?: boolean }) {
  const more = [[s.ready - s.filled, "bg-green"], [s.way - s.coming, "bg-gold"]] as const, beyond = more[0][0] + more[1][0]
  const words = [s.needs ? `${s.filled} of ${s.needs} ready` : `${s.ready} ready`, s.needs ? s.coming > 0 && `${s.coming} on the way` : s.way > 0 && `${s.way} on the way`, s.open > 0 && `${s.open} nobody yet`, s.needs > 0 && beyond > 0 && `${beyond} more than needed`]
  return (
    <span role="img" aria-label={`${label}: ${words.filter(Boolean).join(", ")}`} className={`flex w-full min-w-0 items-center gap-2 ${tall ? "h-5" : "h-3.5"}`}>
      {s.needs > 0 && <span className="flex h-full min-w-0 gap-[3px]" style={{ flex: `0 1 ${Math.min(s.needs, MOST) * 2.9375}rem` }}>
        {PARTS.flatMap((k) => s.needs > MOST ? (s[k] > 0 ? [<i key={k} className={`h-full rounded-[3px] ${LOOK[k]}`} style={{ flexGrow: s[k] }} />] : [])
          : Array.from({ length: s[k] }, (_, i) => <i key={k + i} className={`h-full min-w-0 max-w-11 flex-1 rounded-[3px] ${LOOK[k]}`} />))}
      </span>}
      {beyond > 0 && <span className="flex flex-none items-center gap-[3px]">
        {s.needs > 0 && <span className="text-count text-muted">+</span>}
        {beyond > 5 ? <span className="text-count text-muted">{beyond}</span> : more.flatMap(([n, look]) => Array.from({ length: n }, (_, i) => <i key={look + i} className={`size-2 rounded-full ${look}`} />))}
      </span>}
    </span>
  )
}
export const Legend = ({ className = "" }: { className?: string }) => (
  <p className={`flex flex-wrap gap-x-4 gap-y-1 text-small text-muted ${className}`}>
    {[["Ready", `size-3 rounded-[3px] ${LOOK.filled}`], ["On the way", `size-3 rounded-[3px] ${LOOK.coming}`], ["Nobody yet", `size-3 rounded-[3px] ${LOOK.open}`], ["More than needed", "size-2 rounded-full bg-gold"]].map(([word, look]) => <span key={word} className="inline-flex items-center gap-1.5"><i aria-hidden className={look} />{word}</span>)}
  </p>
)

/** How it stands, in a word. */
export function State({ s }: { s: Sum }) {
  if (!s.needs) return <Badge tone="dim">No number set</Badge>
  if (s.open) return <Badge tone="bad">{s.open} nobody yet</Badge>
  return s.coming ? <Badge tone="warn">{s.coming} on the way</Badge> : <Badge tone="ok">Enough</Badge>
}

/** Places as a ring, with a number in the middle. size in rem. What it says stands beside it in words. */
export function Ring({ s, size, children }: { s: Sum; size: number; children: ReactNode }) {
  const R = 43, WIDE = 12, round = 2 * Math.PI * R, all = Math.max(1, s.needs), gap = PARTS.filter((k) => s[k]).length > 1 ? 4 : 0
  let from = 0
  return (
    <span className="relative grid flex-none place-items-center" style={{ width: `${size}rem`, height: `${size}rem` }}>
      <svg viewBox="0 0 100 100" className="absolute inset-0 size-full -rotate-90" aria-hidden>
        <circle cx="50" cy="50" r={R} fill="none" stroke="var(--line)" strokeWidth={WIDE} opacity="0.5" />
        {PARTS.map((k) => {
          const long = (s[k] / all) * round, at = from
          from += long
          if (!s[k]) return null
          const open = k === "open", part = Math.max(1, long - gap)
          return <circle key={k} cx="50" cy="50" r={R} fill="none" stroke={open ? "var(--danger)" : k === "filled" ? "var(--green)" : "var(--gold)"} strokeWidth={open ? 7 : WIDE} strokeDasharray={open ? dashed(part, round) : `${part} ${round}`} strokeDashoffset={-at} />
        })}
      </svg>
      <span className="relative text-center">{children}</span>
    </span>
  )
}
/** A dashed line of one length, and nothing behind it. */
function dashed(long: number, round: number) {
  const out: number[] = []
  for (let left = long; left > 0; left -= 7) out.push(Math.min(4, left), 3)
  out[out.length - 1] += round
  return out.join(" ")
}

export function RoleName({ r, levels, big }: { r: ReadyRole; levels?: number; big?: boolean }) {
  const Icon = r.kind === "certification" ? Award : IdCard
  return (
    <span className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-0.5">
      <span className="flex min-w-0 items-center gap-2"><Icon aria-hidden className={`size-4 flex-none ${r.kind === "certification" ? "text-gold" : "text-accent"}`} /><b className={`min-w-0 [overflow-wrap:anywhere] ${big ? "name" : ""}`}>{r.name}</b></span>
      {levels && r.level && <Level name={r.level} rank={r.rank} of={levels} />}
    </span>
  )
}

const FACES = 200
/** Who is in the places of a qualification or a team, for the Owners. */
export function useFaces(id: number, owner: boolean, only: string) {
  return useLive<Page<PersonStanding>>(["readiness", String(id), "faces", only], `/api/org/${id}/standings/page?${new URLSearchParams({ ...(only && { only }), limit: String(FACES) })}`, { enabled: owner, keep: true }).data?.items
}
/** As the server counts it: certified or, without a Skillbook, with nothing more to do. */
const fills = ({ standing: s }: PersonStanding) => s.stage === "certified" || (!s.version && (s.stage === "role" || s.stage === "qualified"))

/** One qualification in one team: its places, who is in them for an Owner, and what an Owner does about it. */
export function Block({ title, r, t, l, top, teams, faces }: { title: ReactNode; r: ReadyRole; t: ReadyTeam; l: ReadyLine; top: number; teams: ReadyTeam[]; faces?: PersonStanding[] }) {
  const [doing, setDoing] = useState<"set" | "give">(), s = sumOf([l]), site = useOrg(t.owner).data, its = site && roleIn(site.organizations, r.id)
  const who = faces?.filter((p) => p.role.id === r.id && (t.id === top || p.teams.some((x) => x.id === t.id))).sort((a, b) => Number(fills(b)) - Number(fills(a)))
  return (
    <section aria-label={`${titleOf(r)} in ${t.name}`} className="grid content-start gap-2.5 rounded-md border border-line bg-control p-3.5">
      <div className="flex flex-wrap items-center gap-2">{title}<span className="ml-auto"><State s={s} /></span></div>
      <Places s={s} label={`${titleOf(r)} in ${t.name}`} />
      <p className="text-small text-muted">{s.needs ? `${s.filled} of ${s.needs} ready` : `${s.ready} ready`}{s.way > 0 && `, ${s.way} on the way`}{l.own > 0 && l.own !== l.needs && `. ${l.own} of ${l.needs} are needed in ${t.name} itself`}</p>
      {who && who.length + s.open > 0 && (
        <ul aria-label="Who is in it" className="grid grid-cols-[repeat(auto-fill,minmax(min(9.5rem,100%),1fr))] gap-2">
          {who.map((p) => (
            <li key={p.id} className={`flex min-w-0 items-center gap-2 rounded-md border px-2 py-1.5 ${fills(p) ? "border-green/60 bg-green/8" : "border-gold/60 bg-gold/8"}`}>
              <Avatar email={p.email} avatar={p.avatar} size={28} />
              <span className="min-w-0 text-small leading-tight"><span className="block truncate"><PersonLink p={p} /></span><span className="block truncate text-count text-muted">{STAGE[p.standing.stage]?.[1] ?? p.standing.stage}</span></span>
            </li>
          ))}
          {Array.from({ length: Math.min(6, s.open) }, (_, i) => <li key={i} className="flex min-h-12 items-center gap-2 rounded-md border border-dashed border-danger px-2 py-1.5 text-small text-danger"><UserPlus className="size-4 flex-none" aria-hidden />{i === 5 && s.open > 6 ? `${s.open - 5} more: nobody yet` : "Nobody yet"}</li>)}
        </ul>
      )}
      {t.owner && <p className="flex flex-wrap gap-2">
        <Button type="button" variant="edit" size="sm" onClick={() => setDoing("set")}><Pencil aria-hidden /> Change<span className="sr-only"> how many {t.name} needs</span></Button>
        {its?.o.owner && s.open > 0 && <Button type="button" variant="add" size="sm" onClick={() => setDoing("give")}><UserPlus aria-hidden /> Give it to people</Button>}
      </p>}
      {doing === "set" && <Target role={r} at={t.counts.indexOf(l)} teams={teams} first={t} onClose={() => setDoing(undefined)} />}
      {doing === "give" && its && <GiveWindow role={r.id} name={titleOf(r)} org={its.o.id} onDone={() => {}} onClose={() => setDoing(undefined)} />}
    </section>
  )
}

/** Sets how many people a team needs in one qualification. Without first, the team is chosen too. */
export function Target({ role, at, teams, first, onClose }: { role: ReadyRole; at: number; teams: ReadyTeam[]; first?: ReadyTeam; onClose: () => void }) {
  const again = useAgain(), mine = teams.filter((t) => t.owner), [id, setId] = useState(first?.id ?? mine[0].id)
  const t = mine.find((x) => x.id === id) ?? mine[0], own = t.counts[at].own, inside = teams.some((x) => x.parentId === t.id)
  const m = useMutation({ mutationFn: (needs: number) => api(`/api/org/${t.id}/targets`, { roleId: role.id, needs, was: own } satisfies TargetRequest), onSuccess: onClose, onSettled: again })
  return (
    <FormWindow title={first ? `How many does ${t.name} need?` : "How many does a team need?"} line={<>In {titleOf(role)}.{inside && " Count only whom it needs beside its teams: what those need is added by itself."}</>} action="Save" busy={m.isPending} error={m.error} onSubmit={(v) => m.mutate(Number(v.needs))} onCancel={onClose}>
      {!first && <><Label htmlFor="target-team" className="mt-3 mb-1.5 text-small font-semibold">Team</Label><select id="target-team" className="input" value={id} onChange={(e) => setId(Number(e.target.value))}>{mine.map((x) => <option key={x.id} value={x.id}>{[...x.within.slice(1), x.name].join(" / ")}</option>)}</select></>}
      <Label htmlFor="needs" className="mt-3 mb-1.5 text-small font-semibold">People</Label>
      <Input key={t.id} id="needs" name="needs" type="number" min={0} max={10000} step={1} required defaultValue={own} className="max-w-32" />
      <p className="mt-1 text-small text-muted">0 takes the number away.</p>
    </FormWindow>
  )
}

/** One qualification, team by team. */
export function RoleDetail({ v, i }: { v: View; i: number }) {
  const { roles, teams, id } = v.data, r = roles[i], list = teamsWith(teams, i), faces = useFaces(id, v.owner, `role:${r.id}`), [setting, setSetting] = useState(false)
  return (
    <div className="grid gap-4">
      {list.map((t) => <Block key={t.id} title={<b className="name">{t.name}</b>} r={r} t={t} l={t.counts[i]} top={id} teams={teams} faces={faces} />)}
      {teams.some((t) => t.owner && !list.includes(t)) && <p><Button type="button" variant="edit" size="sm" onClick={() => setSetting(true)}><Pencil aria-hidden /> Set it for another team</Button></p>}
      {setting && <Target role={r} at={i} teams={teams.filter((t) => !list.includes(t))} onClose={() => setSetting(false)} />}
    </div>
  )
}

/** One team, qualification by qualification. */
export function TeamDetail({ v, t }: { v: View; t: ReadyTeam }) {
  const { roles, teams, id } = v.data, faces = useFaces(id, v.owner, t.id === id ? "" : `team:${t.id}`)
  const list = roles.map((r, i) => ({ r, l: t.counts[i] })).filter(({ l }) => any(l)).sort((a, b) => worst(sumOf([a.l]), sumOf([b.l])))
  if (!list.length) return <p className="panel none">Nobody here has a qualification, and no number is set.</p>
  return <div className="grid grid-cols-[repeat(auto-fit,minmax(min(24rem,100%),1fr))] gap-4">{list.map(({ r, l }) => <Block key={r.id} title={<RoleName r={r} levels={v.levels} big />} r={r} t={t} l={l} top={id} teams={teams} faces={faces} />)}</div>
}
