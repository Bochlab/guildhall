import { Background, ConnectionMode, type Edge, MarkerType, type Node, type NodeProps, Position, ReactFlow } from "@xyflow/react"
import "@xyflow/react/dist/base.css"
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react"
import type { ReadyTeam } from "@/api/types"
import { Window } from "@/components/Window"
import { End } from "@/shared/MapHandles"
import { Zoom } from "@/shared/MapZoom"
import { useKept } from "@/shared/place"
import { itself, Legend, Places, Ring, State, sumOf, TeamDetail, type View, worst } from "./ready"

// In rem, as the letters in the boxes. A box is as wide as the page allows, between these two.
const LEAST = 13, MOST = 20, GAP = 1, DROP = 3, IN = 1.5, ROOM = 1
const HEAD = 5.5, ROW = 3.125, PAD = 0.875
const SHOWN = 6 // how many qualifications a box names; the rest are a number, and one press away

type Lines = { i: number; name: string; level: string }[]
type Team = { t: ReadyTeam; lines: Lines; on: boolean; pick: (id: number) => void }
const tall = (lines: Lines) => HEAD + (lines.length ? Math.min(lines.length, SHOWN + 1) * ROW + PAD : 0)

/** How a team stands: a ring for all of its places, and the blocks of each qualification that is its own. */
function TeamNode({ data: { t, lines, on, pick } }: NodeProps<Node<Team>>) {
  const s = sumOf(t.counts)
  return (
    <>
      <button type="button" aria-pressed={on} onClick={() => pick(t.id)} className={`nopan block h-full w-full overflow-hidden rounded-lg border text-left hover:border-accent ${on ? "border-accent bg-active shadow-(--next-glow)" : s.open ? "border-danger/60 bg-panel" : "border-border bg-panel"}`}>
        <span className={`flex items-center gap-2.5 px-3 ${lines.length ? "border-b border-line bg-(--window-bar)" : ""}`} style={{ height: `${HEAD}rem` }}>
          <Ring s={s} size={3.125}><b className="font-display text-ui">{s.needs ? s.filled : s.ready}</b></Ring>
          <span className="min-w-0 flex-1"><b className="line-clamp-2 font-display text-ui leading-tight">{t.name}</b><span className="block text-count text-muted">{s.needs ? `${s.filled} of ${s.needs} ready` : "No number set"}</span>{s.open > 0 && <span className="block text-count font-semibold text-danger">{s.open} nobody yet</span>}</span>
        </span>
        {lines.length > 0 && <span className="block py-1.5">
          {lines.slice(0, SHOWN).map(({ i, name, level }) => <span key={i} className="grid content-center gap-1.5 px-3 text-small" style={{ height: `${ROW}rem` }}><span className="flex min-w-0 items-baseline gap-1.5 leading-tight"><span className="truncate">{name}</span><span className="ml-auto flex-none text-count text-violet">{level}</span></span><Places s={sumOf([t.counts[i]])} label={level ? `${name}, ${level}` : name} /></span>)}
          {lines.length > SHOWN && <span className="flex items-center px-3 text-small text-muted" style={{ height: `${ROW}rem` }}>and {lines.length - SHOWN} more</span>}
        </span>}
      </button>
      <End id="top" position={Position.Top} /><End id="left" position={Position.Left} /><End id="bottom" position={Position.Bottom} /><End id="rail" position={Position.Bottom} style={{ left: `${IN / 2}rem` }} />
    </>
  )
}
const nodeTypes = { team: TeamNode }

/** Readiness as the drawing of the teams: a line to a team is dashed while there is nobody for a place in it. */
export default function ReadyMap({ v, wide }: { v: View; wide: boolean }) {
  const { teams } = v.data, top = teams[0], first = [...teams.slice(1)].sort((a, b) => worst(sumOf(a.counts), sumOf(b.counts)))[0] ?? top
  const [on, setOn] = useKept("team", 0), pressed = useRef(false), below = useRef<HTMLElement>(null), t = teams.find((x) => x.id === on) ?? first
  const pick = useMemo(() => (id: number) => { pressed.current = true; setOn(id) }, [setOn])
  useEffect(() => { if (pressed.current) below.current?.scrollIntoView({ block: "nearest" }) }, [on])
  return (
    <>
      <div className="mb-3 flex flex-wrap items-center gap-x-6 gap-y-2"><h2 className="section-title inline">Team by team</h2><Legend className="lg:ml-auto" /></div>
      {wide ? <Drawing v={v} on={t.id} pick={pick} /> : (
        <ul aria-label="Teams" className="rows mb-5">{teams.map((x) => {
          const s = sumOf(x.counts)
          return <li key={x.id}><button type="button" className="way" onClick={() => pick(x.id)}><span className="flex w-full items-center gap-3" style={{ paddingLeft: `${Math.max(0, x.within.length - top.within.length - 1) * 1.25}rem` }}><Ring s={s} size={2.875}><b className="font-display text-ui">{s.needs ? s.filled : s.ready}</b></Ring><span className="min-w-0 flex-1"><b className="name block [overflow-wrap:anywhere]">{x.name}</b><span className="text-small text-muted">{s.needs ? `${s.filled} of ${s.needs} ready` : `${s.ready} ready`}</span></span><State s={s} /></span></button></li>
        })}</ul>
      )}
      {wide ? <section ref={below} aria-labelledby="ready-team" className="scroll-mb-6"><h2 id="ready-team" className="section-title mb-3">{t.name}</h2><TeamDetail key={t.id} v={v} t={t} /></section>
        : on > 0 && <Window side className="wide" title={t.name} line={v.owner ? "Who fills its places." : "Its places."} onClose={() => setOn(0)}><div className="mt-4"><TeamDetail v={v} t={t} /></div></Window>}
    </>
  )
}

function Drawing({ v, on, pick }: { v: View; on: number; pick: (id: number) => void }) {
  const { roles, teams } = v.data, box = useRef<HTMLDivElement>(null), [{ width, rem }, setRoom] = useState({ width: 0, rem: 16 })
  useLayoutEffect(() => {
    const measure = () => setRoom({ width: box.current!.clientWidth, rem: parseFloat(getComputedStyle(document.documentElement).fontSize) })
    const o = new ResizeObserver(measure)
    o.observe(box.current!)
    measure()
    return () => o.disconnect()
  }, [])
  const { nodes, edges, wide, high } = useMemo(() => {
    const top = teams[0], under = (id: number) => teams.filter((t) => t.parentId === id), columns = under(top.id), n = Math.max(1, columns.length)
    const w = Math.max(LEAST, Math.min(MOST, (width / rem - 2 * ROOM - GAP * (n - 1)) / n)), wide = n * (w + GAP) - GAP
    const nodes: Node[] = []
    const lines = new Map(teams.map((t) => [t.id, roles.flatMap((r, i) => (itself(teams, t, i) ? [{ i, name: r.name, level: r.level }] : []))]))
    const put = (t: ReadyTeam, x: number, y: number, w: number) => {
      const its = lines.get(t.id)!, h = tall(its)
      nodes.push({ id: String(t.id), type: "team", position: { x: x * rem, y: y * rem }, width: w * rem, height: h * rem, data: { t, lines: its, on: t.id === on, pick }, focusable: false })
      return y + h
    }
    // A column for each team, and the teams in it below it, each a step to the right.
    const column = (t: ReadyTeam, x: number, y: number, deep: number): number => under(t.id).reduce((y, u) => column(u, x, y + GAP, deep + 1), put(t, x + Math.min(deep, 3) * IN, y, w - Math.min(deep, 3) * IN))
    const head = Math.max(w, 18), start = put(top, (wide - head) / 2, 0, head) + DROP
    const high = Math.max(start - DROP, ...columns.map((t, i) => column(t, i * (w + GAP), start, 0)))
    const edges = teams.filter((t) => t.id !== top.id).map((t): Edge => {
      const s = sumOf(t.counts), color = s.open ? "var(--danger)" : s.coming ? "var(--gold)" : s.needs ? "var(--green)" : "var(--border)", first = t.parentId === top.id
      return { id: `e${t.id}`, source: String(t.parentId), target: String(t.id), sourceHandle: first ? "bottom" : "rail", targetHandle: first ? "top" : "left", type: "smoothstep", pathOptions: { borderRadius: first ? 12 : 6, offset: first ? 20 : 8 }, focusable: false, zIndex: s.open ? 1 : 0, style: { stroke: color, strokeWidth: 2, strokeDasharray: s.open ? "5 5" : undefined }, markerEnd: { type: MarkerType.ArrowClosed, color, width: 14, height: 14 } } as Edge
    })
    return { nodes, edges, wide, high }
  }, [teams, roles, on, pick, width, rem])
  const start = { x: Math.max(ROOM * rem, (width - wide * rem) / 2), y: ROOM * rem, zoom: 1 }
  return (
    <div ref={box} role="group" aria-label={`Teams of ${teams[0].name}`} className="map mb-5 rounded-md border border-border bg-bg" style={{ height: `${high + 2 * ROOM + 1}rem` }}>
      {width > 0 && (
        <ReactFlow key={`${width} ${nodes.length}`} nodes={nodes} edges={edges} nodeTypes={nodeTypes} connectionMode={ConnectionMode.Loose} className="dark" defaultViewport={start} minZoom={0.3} maxZoom={2}
          nodesDraggable={false} nodesConnectable={false} elementsSelectable={false} nodesFocusable={false} edgesFocusable={false} deleteKeyCode={null} selectionKeyCode={null} multiSelectionKeyCode={null} zoomOnScroll={false} zoomOnDoubleClick={false} preventScrolling={false}>
          <Background color="var(--line)" gap={24} />
          <Zoom start={start} />
        </ReactFlow>
      )}
    </div>
  )
}
