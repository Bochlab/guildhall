import { ArrowRight, TriangleAlert } from "lucide-react"
import { useState } from "react"
import { Window } from "@/components/Window"
import { plural } from "@/lib/course"
import { titleOf } from "@/lib/roles"
import { ShowMore } from "@/shared/Listing"
import { useKept } from "@/shared/place"
import { Level } from "./parts"
import { Places, Ring, RoleDetail, RoleName, State, type Sum, sumOf, teamsWith, type View, worst } from "./ready"

const KINDS = { all: "All", open: "Nobody yet", coming: "On the way", enough: "Enough", none: "No number set" }
const kindOf = (s: Sum) => (!s.needs ? "none" : s.open ? "open" : s.coming ? "coming" : "enough")
const SHOWN = 24

/** Readiness as cards: the sum, where to look first, and a card for each qualification. One opens who fills its places. */
export function ReadyCards({ v }: { v: View }) {
  const { roles, teams } = v.data, top = teams[0]
  const [only, setOnly] = useKept<keyof typeof KINDS>("only", "all"), [on, setOn] = useKept("open", 0), [max, setMax] = useKept("cards", SHOWN)
  const all = roles.map((r, i) => ({ r, i, s: sumOf([top.counts[i]]) })).sort((a, b) => worst(a.s, b.s) || a.i - b.i)
  const list = all.filter(({ s }) => only === "all" || kindOf(s) === only), open = roles.findIndex((r) => r.id === on)
  return (
    <>
      <Whole s={sumOf(top.counts)} roles={roles.length} first={all.filter(({ s }) => s.open).slice(0, 3)} onOpen={setOn} />
      <div className="mb-3.5 flex flex-wrap items-center gap-2">
        <h2 className="section-title inline mr-3">By qualification</h2>
        {(Object.keys(KINDS) as (keyof typeof KINDS)[]).map((k) => {
          const n = k === "all" ? all.length : all.filter(({ s }) => kindOf(s) === k).length
          return (n > 0 || k === only) && <button key={k} type="button" className="chip" aria-pressed={only === k} onClick={() => { setOnly(k); setMax(SHOWN) }}>{KINDS[k]}<span className="n">{n}</span></button>
        })}
      </div>
      <ul aria-label="Qualifications" className="grid grid-cols-[repeat(auto-fill,minmax(min(20rem,100%),1fr))] gap-3.5">
        {list.slice(0, max).map(({ r, i, s }) => (
          <li key={r.id}>
            <button type="button" onClick={() => setOn(r.id)} className={`panel grid h-full w-full content-start gap-3 text-left hover:bg-hover ${s.open ? "border-danger/60" : ""}`}>
              <span className="flex items-start gap-2"><RoleName r={r} big /><span className="ml-auto flex-none"><State s={s} /></span></span>
              <span className="flex items-center gap-3"><Count s={s} /><Places s={s} tall label={titleOf(r)} /></span>
              <span className="flex min-w-0 items-center gap-2 text-small text-muted">{r.level && <><Level name={r.level} rank={r.rank} of={v.levels} /><span aria-hidden>·</span></>}<span className="truncate">{teamsWith(teams, i).map((t) => t.name).join(", ")}</span></span>
            </button>
          </li>
        ))}
      </ul>
      <ShowMore shown={Math.min(max, list.length)} total={list.length} step={SHOWN} onMore={() => setMax(max + SHOWN)} />
      {open >= 0 && <Window side className="wide" title={titleOf(roles[open])} line={v.owner ? "Who fills its places, team by team." : "Its places, team by team."} onClose={() => setOn(0)}><div className="mt-4"><RoleDetail v={v} i={open} /></div></Window>}
    </>
  )
}
/** How many are ready, of how many. */
const Count = ({ s }: { s: Sum }) => <span className="flex-none font-display leading-none"><b className={`text-title ${s.needs && !s.filled ? "text-muted" : "text-green"}`}>{s.needs ? s.filled : s.ready}</b>{s.needs > 0 && <span className="text-lead text-muted"> / {s.needs}</span>}</span>

function Whole({ s, roles, first, onOpen }: { s: Sum; roles: number; first: { r: View["data"]["roles"][number]; s: Sum }[]; onOpen: (id: number) => void }) {
  const [parts] = useState([["filled", "ready", "text-green", "bg-green"], ["coming", "on the way", "text-gold", "bg-gold"], ["open", "nobody yet", "text-danger", "border border-dashed border-danger bg-danger/8"]] as const)
  if (!s.needs) return <p className="panel none mb-5"><span>No team says yet how many people it needs. Once one does, it shows here how many places are filled.</span></p>
  return (
    <section aria-label="All places" className="panel mb-5 grid items-center gap-x-8 gap-y-4 md:grid-cols-[auto_minmax(0,1fr)] xl:grid-cols-[auto_minmax(0,1fr)_minmax(18rem,24rem)]">
      <p className="flex items-center gap-4"><Ring s={s} size={7.25}><b className="block font-display text-title leading-none">{Math.floor((100 * s.filled) / s.needs)}%</b><span className="text-count text-muted">ready</span></Ring><span><b className="block font-display text-lead">{plural(s.needs, "place")}</b><span className="text-small text-muted">in {plural(roles, "qualification")}</span></span></p>
      <ul className="grid grid-cols-3 gap-4">{parts.map(([k, word, color, look]) => <li key={k} className="grid content-start justify-items-start gap-1 border-l border-line pl-4 first:border-0 max-sm:pl-2"><b className={`font-display text-title leading-none ${s[k] ? color : "text-muted"}`}>{s[k]}</b><span className="flex items-center gap-1.5 text-small text-muted"><i aria-hidden className={`size-3 flex-none rounded-[3px] ${look}`} />{word}</span></li>)}</ul>
      {first.length > 0 && (
        <div className="grid gap-2 md:max-xl:col-span-2">
          <h3 className="name flex items-center gap-2 text-danger"><TriangleAlert className="size-4" aria-hidden /> Look here first</h3>
          {first.map(({ r, s }) => <button key={r.id} type="button" onClick={() => onOpen(r.id)} className="flex items-center gap-2 rounded-md border border-danger/50 bg-danger/8 px-3 py-2 text-left text-small hover:border-danger"><b className="min-w-0 flex-1 [overflow-wrap:anywhere]">{titleOf(r)}</b><span className="text-danger">{s.open} nobody yet</span><ArrowRight className="size-4 flex-none text-danger" aria-hidden /></button>)}
        </div>
      )}
    </section>
  )
}
