import { Background, type Edge, type Node, type NodeProps, Position, ReactFlow } from "@xyflow/react"
import "@xyflow/react/dist/base.css"
import { useLayoutEffect, useMemo, useRef, useState } from "react"
import type { Organization } from "@/api/types"
import { people } from "@/lib/course"
import { End } from "@/shared/MapHandles"

const W = 212, H = 84, GAP = 20, DROP = 44, ROOM = 24

function TeamNode({ data: { o, on, pick } }: NodeProps<Node<{ o: Organization; on: boolean; pick: (id: number) => void }>>) {
  return (
    <>
      <button type="button" aria-pressed={on} onClick={() => pick(o.id)} className={`nopan flex h-full w-full flex-col justify-center rounded-lg border px-3 text-left hover:border-accent hover:bg-hover ${on ? "border-accent bg-active" : o.parentId ? "border-border bg-panel" : "border-accent bg-panel"}`}>
        <b className="line-clamp-2 leading-tight">{o.name}</b>
        <span className="text-small text-muted">{people(o.people)}{o.here !== o.people && `, ${o.here} here`}</span>
      </button>
      <End id="top" position={Position.Top} /><End id="bottom" position={Position.Bottom} />
    </>
  )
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

/** The Organization as a drawing, the whole of it in the room there is. The table beside it says the same in words. */
export default function OrgChart({ all, root, on, pick }: { all: Organization[]; root: Organization; on: number; pick: (id: number) => void }) {
  const box = useRef<HTMLDivElement>(null), [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const o = new ResizeObserver(([e]) => setWidth(Math.round(e.contentRect.width)))
    o.observe(box.current!)
    return () => o.disconnect()
  }, [])
  const { nodes, edges, wide, high } = useMemo(() => {
    const at = placed(all, root.id), list = all.filter((o) => at.has(o.id))
    const nodes = list.map((o): Node => ({ id: String(o.id), type: "team", position: { x: at.get(o.id)!.x * (W + GAP), y: at.get(o.id)!.y * (H + DROP) }, width: W, height: H, data: { o, on: o.id === on, pick }, focusable: false }))
    const edges = list.filter((o) => at.has(o.parentId)).map((o): Edge => ({ id: `e${o.id}`, source: String(o.parentId), target: String(o.id), sourceHandle: "bottom", targetHandle: "top", type: "smoothstep", focusable: false, style: { stroke: "var(--border)", strokeWidth: 2 } }))
    const all2 = [...at.values()]
    return { nodes, edges, wide: Math.max(...all2.map((p) => p.x)) * (W + GAP) + W + 2 * ROOM, high: Math.max(...all2.map((p) => p.y)) * (H + DROP) + H + 2 * ROOM }
  }, [all, root, on, pick])
  const zoom = Math.min(1, width / wide)
  return (
    <div ref={box} role="group" aria-label={`Teams of ${root.name}`} className="map rounded-md border border-border bg-bg" style={{ height: Math.max(high * Math.max(zoom, 0.55), 160) }}>
      {width > 0 && (
        <ReactFlow key={`${width} ${nodes.length}`} nodes={nodes} edges={edges} nodeTypes={nodeTypes} className="dark" defaultViewport={{ x: zoom < 0.55 ? ROOM : (width - (wide - 2 * ROOM) * zoom) / 2, y: ROOM * zoom, zoom: Math.max(zoom, 0.55) }} minZoom={0.3} maxZoom={1.25}
          nodesDraggable={false} nodesConnectable={false} elementsSelectable={false} nodesFocusable={false} edgesFocusable={false} deleteKeyCode={null} selectionKeyCode={null} multiSelectionKeyCode={null} zoomOnScroll={false} zoomOnDoubleClick={false} preventScrolling={false}>
          <Background color="var(--line)" gap={24} />
        </ReactFlow>
      )}
    </div>
  )
}
