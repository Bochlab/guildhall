import { Background, BaseEdge, ConnectionMode, type Edge, type EdgeProps, getSmoothStepPath, type Node, type NodeProps, Position, ReactFlow } from "@xyflow/react"
import "@xyflow/react/dist/base.css"
import { Check, Lock } from "lucide-react"
import { useLayoutEffect, useMemo, useRef, useState } from "react"
import { Link } from "react-router"
import { End } from "./MapHandles"
import { KindSign } from "./Outline"

/** A stop on the way through a Course or a Campaign. */
export type Stop = { key: string; title: string; says: string; kind?: string; to?: string; state: "done" | "here" | "open" | "locked" }
type Place = { x: number; y: number }

/** Rows that turn at their end, so the way goes on without a jump: where each of n stops is, in columns and rows. */
export const winding = (n: number, columns: number): Place[] => Array.from({ length: n }, (_, i) => {
  const y = Math.floor(i / columns), k = i % columns
  return { x: y % 2 ? columns - 1 - k : k, y }
})

const SIDES: [string, Position][] = [["left", Position.Left], ["right", Position.Right], ["top", Position.Top], ["bottom", Position.Bottom]]
const LOOK = { done: "border-green", here: "path-here border-accent", open: "border-border", locked: "border-line border-dashed" }

function StopNode({ data: { stop: s, n, of } }: NodeProps<Node<{ stop: Stop; n: number; of: number }>>) {
  const word = { done: "Done", here: "You are here", open: "", locked: "Locked" }[s.state]
  const inside = (
    <>
      {s.kind && <KindSign kind={s.kind} />}
      <span className="min-w-0 flex-1">
        <span className="sr-only">{n} of {of}: </span><b className="line-clamp-2 leading-tight">{s.title}</b>
        <span className="line-clamp-2 text-small leading-tight text-muted">{s.says}</span>
        {s.state === "here" && <span className="block text-count font-semibold text-accent">{word}</span>}
      </span>
      {s.state === "done" ? <Check className="size-4 flex-none text-green" aria-label={word} /> : s.state === "locked" ? <Lock className="size-4 flex-none text-muted" aria-label={word} /> : <span className="flex-none font-mono text-count text-muted" aria-hidden>{n}</span>}
    </>
  )
  const box = `flex h-full w-full items-center gap-2.5 rounded-lg border bg-panel px-3 text-left ${LOOK[s.state]}`
  return (
    <>
      {s.to ? <Link to={s.to} aria-current={s.state === "here" ? "step" : undefined} className={box + " nopan hover:border-accent hover:bg-hover"}>{inside}</Link> : <div className={box}>{inside}</div>}
      {SIDES.map(([id, side]) => <End key={id} id={id} position={side} />)}
    </>
  )
}

function WayEdge(p: EdgeProps<Edge<{ state: Stop["state"] }>>) {
  const [path] = getSmoothStepPath({ ...p, borderRadius: 18 }), { state } = p.data!
  const color = state === "done" ? "var(--green)" : state === "here" ? "var(--accent)" : "var(--line)"
  return <BaseEdge path={path} className={state === "here" ? "path-now" : undefined} style={{ stroke: color, strokeWidth: 3, strokeLinecap: "round" }} />
}
const nodeTypes = { stop: StopNode }, edgeTypes = { way: WayEdge }

/** The way through, stop by stop. The list, which stands in its place, says the same, for whoever would rather read. */
export default function PathMap({ stops, label }: { stops: Stop[]; label: string }) {
  const box = useRef<HTMLDivElement>(null), [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const o = new ResizeObserver(([e]) => setWidth(Math.round(e.contentRect.width)))
    o.observe(box.current!)
    return () => o.disconnect()
  }, [])
  const { nodes, edges, height } = useMemo(() => {
    const unit = parseFloat(getComputedStyle(document.documentElement).fontSize) / 16
    const [W, H, gap, drop, room] = [232, 88, 44, 40, 24].map((x) => x * unit)
    const columns = Math.min(stops.length, Math.max(1, Math.floor((width - 2 * room + gap) / (W + gap))))
    // What is left over goes between the stops, and a single column takes the whole width.
    const w = columns === 1 ? Math.max(0, width - 2 * room) : W, between = columns === 1 ? 0 : (width - 2 * room - columns * w) / (columns - 1)
    const wide = Math.min(between, 2.5 * gap), left = (width - columns * w - (columns - 1) * wide) / 2
    const at = winding(stops.length, columns)
    const nodes = stops.map((stop, i): Node => ({ id: stop.key, type: "stop", position: { x: left + at[i].x * (w + wide), y: room + at[i].y * (H + drop) }, width: w, height: H, data: { stop, n: i + 1, of: stops.length }, focusable: false }))
    const edges = stops.slice(1).map((to, i): Edge => {
      const a = at[i], b = at[i + 1], [from, into] = a.y !== b.y ? ["bottom", "top"] : a.x < b.x ? ["right", "left"] : ["left", "right"]
      return { id: to.key, type: "way", source: stops[i].key, target: to.key, sourceHandle: from, targetHandle: into, data: { state: to.state === "here" ? "here" : stops[i].state === "done" && to.state === "done" ? "done" : "open" }, focusable: false }
    })
    return { nodes, edges, height: 2 * room + at[at.length - 1].y * (H + drop) + H }
  }, [stops, width])
  return (
    <div ref={box} role="group" aria-label={label} className="map path rounded-md border border-border bg-bg" style={{ height }}>
      {width > 0 && (
        <ReactFlow nodes={nodes} edges={edges} nodeTypes={nodeTypes} edgeTypes={edgeTypes} className="dark" connectionMode={ConnectionMode.Loose} nodesDraggable={false} nodesConnectable={false} elementsSelectable={false} nodesFocusable={false} edgesFocusable={false}
          deleteKeyCode={null} selectionKeyCode={null} multiSelectionKeyCode={null} zoomOnScroll={false} zoomOnPinch={false} zoomOnDoubleClick={false} preventScrolling={false} panOnDrag={false}>
          <Background color="var(--line)" gap={24} />
        </ReactFlow>
      )}
    </div>
  )
}
