import { Plus } from "lucide-react"
import { useEffect, useRef } from "react"
import type { ReadyTeam } from "@/api/types"
import { Window } from "@/components/Window"
import { titleOf } from "@/lib/roles"
import { useKept } from "@/shared/place"
import { Block, itself, Legend, Places, RoleName, sumOf, useFaces, type View, worst } from "./ready"

/** Readiness as a board: each team beside each qualification. A cell opens who fills its places: below, or on a small screen
 * over the page. */
export function ReadyBoard({ v, wide }: { v: View; wide: boolean }) {
  const { roles, teams, id } = v.data, [top, ...rest] = teams
  const [worstRole] = roles.map((_, i) => i).sort((a, b) => worst(sumOf([top.counts[a]]), sumOf([top.counts[b]])))
  const [on, setOn] = useKept<{ role: number; team: number } | undefined>("cell", undefined), pressed = useRef(false), below = useRef<HTMLDivElement>(null)
  const i = roles.findIndex((r) => r.id === on?.role), role = i < 0 ? worstRole : i, t = teams.find((x) => x.id === on?.team) ?? teams.find((x) => itself(teams, x, role)) ?? top
  const faces = useFaces(id, v.owner, `role:${roles[role].id}`)
  useEffect(() => { if (pressed.current) below.current?.scrollIntoView({ block: "nearest" }) }, [on])
  const cell = (i: number, x: ReadyTeam) => {
    const s = sumOf([x.counts[i]]), here = wide && i === role && x.id === t.id, name = `${titleOf(roles[i])}, ${x.name}`, none = !s.needs && !s.ready && !s.way
    if (none && !x.owner) return <span className="block text-center text-muted"><span aria-hidden>·</span><span className="sr-only">Nothing</span></span>
    const look = !s.needs ? "border-line" : s.open ? "border-danger/60 bg-danger/10" : s.coming ? "border-gold/50 bg-gold/8" : "border-green/50 bg-green/10"
    return (
      <button type="button" aria-pressed={wide ? here : undefined} onClick={() => { pressed.current = true; setOn({ role: roles[i].id, team: x.id }) }}
        className={none ? `group grid h-13 w-full place-items-center rounded-md border border-transparent text-muted hover:border-accent hover:text-accent focus-visible:text-accent ${here ? "border-accent!" : ""}` : `grid w-full gap-1.5 rounded-md border px-2 py-1.5 text-left hover:border-accent ${look} ${here ? "border-accent! shadow-(--next-glow)" : ""}`}>
        {none ? <><span aria-hidden className="group-hover:hidden group-focus-visible:hidden">·</span><Plus aria-hidden className="hidden size-4 group-hover:block group-focus-visible:block" /><span className="sr-only">{name}: nothing</span></>
          : <><span className="flex items-baseline gap-1 font-display leading-none"><b className={`text-lead ${s.ready ? "text-green" : "text-muted"}`}>{s.needs ? s.filled : s.ready}</b>{s.needs > 0 && <span className="text-small text-muted">/ {s.needs}</span>}{s.open > 0 && <span aria-hidden className="ml-auto text-count font-semibold text-danger">-{s.open}</span>}</span><Places s={{ ...s, ready: s.needs ? s.filled : s.ready, way: s.needs ? s.coming : s.way }} label={name} /></>}
      </button>
    )
  }
  const detail = <Block title={<span className="flex min-w-0 flex-wrap items-center gap-x-3"><RoleName r={roles[role]} levels={v.levels} big /><span className="text-muted">in {t.name}</span></span>} r={roles[role]} t={t} l={t.counts[role]} top={id} teams={teams} faces={faces} />
  return (
    <>
      <div className="mb-3 flex flex-wrap items-center gap-x-6 gap-y-2"><h2 className="section-title inline">{rest.length ? "Every team, every qualification" : "Every qualification"}</h2><Legend className="lg:ml-auto" /></div>
      {wide ? (
        <div className="rows mb-5"><div className="relative overflow-x-auto" role="region" aria-label="Every team beside every qualification" tabIndex={0}>
          <table className="w-full border-separate border-spacing-0 text-left text-ui">
            <thead><tr>
              <th scope="col" className="sticky left-0 z-10 min-w-44 bg-panel px-3 py-2.5 align-bottom">Qualification</th>
              <th scope="col" className="min-w-36 px-2 py-2.5 align-bottom">{rest.length ? "All of it" : top.name}</th>
              {rest.map((x) => { const deep = x.within.length - top.within.length > 1; return <th key={x.id} scope="col" className={`min-w-24 px-2 py-2.5 align-bottom leading-tight ${deep ? "border-t-2 border-green/60" : ""}`}>{x.name}{deep && <span className="block text-count font-normal">in {x.within.at(-1)}</span>}</th> })}
            </tr></thead>
            <tbody>{roles.map((r, i) => <tr key={r.id}><th scope="row" className="sticky left-0 z-10 border-t border-line bg-panel px-3 py-1.5 text-ink"><RoleName r={r} levels={v.levels} /></th>{teams.map((x) => <td key={x.id} className="px-1.5 py-1.5">{cell(i, x)}</td>)}</tr>)}</tbody>
          </table>
        </div></div>
      ) : (
        <ul aria-label="Teams" className="rows mb-5">{teams.map((x) => ({ x, its: roles.flatMap((_, i) => (itself(teams, x, i) ? [i] : [])) })).filter(({ its }) => its.length).map(({ x, its }) => (
          <li key={x.id} className="grid gap-2.5 p-3.5"><b className="name">{x.name}</b>{its.map((i) => <div key={i} className="grid grid-cols-[minmax(0,1fr)_8.5rem] items-center gap-3"><RoleName r={roles[i]} levels={v.levels} />{cell(i, x)}</div>)}</li>
        ))}</ul>
      )}
      {wide ? <div ref={below} className="scroll-mb-6">{detail}</div> : on && <Window side className="wide" title={titleOf(roles[role])} line={`In ${t.name}.`} onClose={() => setOn(undefined)}><div className="mt-4">{detail}</div></Window>}
    </>
  )
}
