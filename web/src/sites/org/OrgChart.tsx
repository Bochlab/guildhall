import { Background, ConnectionMode, type Edge, MarkerType, type Node, type NodeProps, Panel, Position, ReactFlow, useReactFlow, type Viewport } from "@xyflow/react"
import "@xyflow/react/dist/base.css"
import { BadgeCheck, Crown, Maximize, ZoomIn, ZoomOut } from "lucide-react"
import { useLayoutEffect, useMemo, useRef, useState } from "react"
import { Link } from "react-router"
import type { ChartPerson, ChartTeam, Organization } from "@/api/types"
import { Avatar, Badge, Button, nameOf } from "@/components/ui"
import { people, plural } from "@/lib/course"
import { End } from "@/shared/MapHandles"
import { Certified, Level, rolesIn, standing } from "./parts"

// In rem, as the letters in the boxes: on a very wide window both are larger.
const W = 18, GAP = 1.5, DROP = 3.75, ROOM = 1.75
const LEAST = 0.6 // a wider drawing than this can show starts at its left, to be dragged
const SHOWN = 5 // how many people a box names; the rest are a number, and one press away
const HEAD = 3.875, ROW = 1.875, UNDER = 1.125, FOOT = 2.375

type Team = { o: ChartTeam; on: boolean; pick: (id: number) => void }
/** Somebody in a Work Role has a second line, which says it with their level, and another for their certifications. */
const rowOf = (p: ChartPerson) => { const { roles, certifications } = standing(p); return ROW + UNDER * (Number(roles.length > 0) + Number(certifications.length > 0)) }
const tall = ({ right }: ChartTeam) => HEAD + right.slice(0, SHOWN).reduce((n, p) => n + rowOf(p), 0) + (right.length > SHOWN || !right.length ? ROW : 0) + 0.875 + FOOT

/** A team with who is right there. Its name chooses it, and its foot opens its people. */
function TeamNode({ data: { o, on, pick } }: NodeProps<Node<Team>>) {
  const owners = new Set(o.owners.map((p) => p.id)), roles = rolesIn(o), who = o.right
  return (
    <>
      <div className={`flex h-full flex-col overflow-hidden rounded-lg border ${on ? "border-accent bg-active shadow-(--next-glow)" : "border-border bg-panel"}`}>
        <button type="button" aria-pressed={on} onClick={() => pick(o.id)} style={{ height: `${HEAD}rem` }} className={`nopan flex w-full flex-none items-center gap-2 border-b border-line px-3 text-left hover:bg-hover ${o.parentId ? "bg-(--window-bar)" : "bg-(image:--here)"}`}>
          <b className="line-clamp-2 min-w-0 flex-1 font-display text-ui leading-tight">{o.name}</b>
          <Badge tone={o.people ? "info" : "dim"}>{people(o.people)}</Badge>
        </button>
        <ul className="min-h-0 flex-1 px-3 py-[0.4375rem]" aria-label={`Right in ${o.name}`}>
          {who.slice(0, SHOWN).map((p) => (
            <li key={p.id} className="flex items-center gap-2" style={{ height: `${rowOf(p)}rem` }}>
              <Avatar email={p.email} avatar={p.avatar} size={26} />
              <span className="min-w-0 flex-1 text-small leading-5"><span className="block truncate">{nameOf(p.email, p.name)}</span><Under p={p} of={o.levels.length} /></span>
              {owners.has(p.id) ? <span className="flex flex-none items-center gap-1 text-count text-gold"><Crown className="size-3.5" aria-hidden />Owner</span> : p.invited && <span className="flex-none text-count text-muted">Invited</span>}
            </li>
          ))}
          {who.length > SHOWN && <li className="flex items-center text-small text-muted" style={{ height: `${ROW}rem` }}>and {who.length - SHOWN} more</li>}
          {!who.length && <li className="flex items-center text-small text-muted" style={{ height: `${ROW}rem` }}>{o.people ? "Everybody is in a team below" : "Nobody yet"}</li>}
        </ul>
        <div className="flex flex-none items-center gap-2 border-t border-line px-3 text-small text-muted" style={{ height: `${FOOT}rem` }}>
          {roles > 0 && <><BadgeCheck className="size-4 flex-none" aria-hidden /><span className="whitespace-nowrap">{plural(roles, "qualification")}</span></>}
          {o.owner && <Link to={`/org/people?org=${o.id}`} className="nopan ml-auto text-accent hover:underline">People<span className="sr-only"> of {o.name}</span></Link>}
        </div>
      </div>
      <End id="top" position={Position.Top} /><End id="bottom" position={Position.Bottom} />
    </>
  )
}
/** Under a name: the Work Role they are furthest in, with their level there and how many more, and what they are certified in. */
function Under({ p, of }: { p: ChartPerson; of: number }) {
  const { roles: [first, ...more], certifications } = standing(p)
  return <>
    {first && <span className="flex items-center gap-2 text-count text-muted" title={[first, ...more].map((r) => (r.level ? `${r.name}, ${r.level}` : r.name)).join("\n")}>
      <span className="min-w-0 truncate">{first.name}</span>{first.level && <Level name={first.level} rank={first.rank} of={of} />}{more.length > 0 && <span className="flex-none">+{more.length}</span>}
    </span>}
    {certifications.length > 0 && <Certified list={certifications} />}
  </>
}
const nodeTypes = { team: TeamNode }

/** Where each team stands: its teams side by side below it, and it over the middle of them. In units of a box. */
export function placed(all: Organization[], root: number) {
  const at = new Map<number, { x: number; y: number }>()
  let next = 0
  const go = (id: number, y: number): number => {
    const under = all.filter((o) => o.parentId === id).map((o) => go(o.id, y + 1))
    const x = under.length ? (under[0] + under[under.length - 1]) / 2 : next++
    at.set(id, { x, y })
    return x
  }
  go(root, 0)
  return at
}

/** Nearer, farther, and all of it again. With a wheel it takes Ctrl, so that the page still scrolls past the drawing. */
function Zoom({ start }: { start: Viewport }) {
  const flow = useReactFlow(), quick = { duration: 200 }
  return (
    <Panel position="top-right" className="flex gap-1.5">
      <Button type="button" variant="normal" size="icon-sm" title="Zoom in" onClick={() => void flow.zoomIn(quick)}><ZoomIn aria-hidden /><span className="sr-only">Zoom in</span></Button>
      <Button type="button" variant="normal" size="icon-sm" title="Zoom out" onClick={() => void flow.zoomOut(quick)}><ZoomOut aria-hidden /><span className="sr-only">Zoom out</span></Button>
      <Button type="button" variant="normal" size="icon-sm" title="Show it as it was" onClick={() => void flow.setViewport(start, quick)}><Maximize aria-hidden /><span className="sr-only">Show it as it was</span></Button>
    </Panel>
  )
}

/** The Organization as a drawing: an arrow leads from what a team is in to the team, and those down to the chosen one light
 * up. It can be dragged and zoomed. The table below it says the same in words. */
export default function OrgChart({ all, root, on, pick }: { all: ChartTeam[]; root: ChartTeam; on: number; pick: (id: number) => void }) {
  const box = useRef<HTMLDivElement>(null), [{ width, rem }, setRoom] = useState({ width: 0, rem: 16 })
  useLayoutEffect(() => {
    const measure = () => setRoom({ width: box.current!.clientWidth, rem: parseFloat(getComputedStyle(document.documentElement).fontSize) })
    const o = new ResizeObserver(measure)
    o.observe(box.current!)
    measure()
    return () => o.disconnect()
  }, [])
  const { nodes, edges, wide, high } = useMemo(() => {
    const at = placed(all, root.id), list = all.filter((o) => at.has(o.id))
    // A row is as tall as its tallest box, so that the arrows to a row all end at one height.
    const row: number[] = []
    for (const o of list) row[at.get(o.id)!.y] = Math.max(row[at.get(o.id)!.y] ?? 0, tall(o))
    const top = row.map((_, i) => row.slice(0, i).reduce((n, h) => n + h + DROP, 0))
    const lit = new Set<number>()
    for (let o = list.find((x) => x.id === on); o; o = list.find((x) => x.id === o!.parentId)) lit.add(o.id)
    const nodes = list.map((o): Node => ({ id: String(o.id), type: "team", position: { x: at.get(o.id)!.x * (W + GAP) * rem, y: top[at.get(o.id)!.y] * rem }, width: W * rem, height: tall(o) * rem, data: { o, on: o.id === on, pick }, focusable: false }))
    const edges = list.filter((o) => at.has(o.parentId)).map((o): Edge => {
      const color = lit.has(o.id) ? "var(--accent)" : "var(--border)"
      return { id: `e${o.id}`, source: String(o.parentId), target: String(o.id), sourceHandle: "bottom", targetHandle: "top", type: "smoothstep", pathOptions: { borderRadius: 12 }, focusable: false, zIndex: lit.has(o.id) ? 1 : 0, style: { stroke: color, strokeWidth: 2 }, markerEnd: { type: MarkerType.ArrowClosed, color, width: 16, height: 16 } } as Edge
    })
    const last = row.length - 1
    return { nodes, edges, wide: (Math.max(...[...at.values()].map((p) => p.x)) * (W + GAP) + W + 2 * ROOM) * rem, high: (top[last] + row[last] + 2 * ROOM) * rem }
  }, [all, root, on, pick, rem])
  const zoom = Math.max(Math.min(1, width / wide), LEAST), fits = width >= wide * LEAST
  const start = { x: fits ? (width - (wide - 2 * ROOM * rem) * zoom) / 2 : ROOM * rem, y: ROOM * rem * zoom, zoom }
  return (
    <div ref={box} role="group" aria-label={`Teams of ${root.name}`} className="map rounded-md border border-border bg-bg" style={{ height: high * zoom }}>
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
