import { Background, BaseEdge, type Connection, ConnectionMode, type Edge, EdgeLabelRenderer, type EdgeProps, type Node, type NodeProps, ReactFlow, ReactFlowProvider, useReactFlow } from "@xyflow/react"
import "@xyflow/react/dist/base.css"
import { ArrowRight, Minus, Plus, Trash2 } from "lucide-react"
import { type ReactNode, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react"
import { Button, Note } from "@/components/ui"
import { Draw } from "@/shared/MapHandles"
import { drawDiagram, MOST, readDiagram, type Read, writeDiagram, wrongWith, SAMPLE } from "@/shared/diagramLayout"

// A diagram of a page, drawn by hand: boxes to press and rename, and a line from box to box. What it makes is the text of
// the diagram, whose layout is the one the learner sees, so a box has no place of its own to drag it to.

type Pick = { box: number } | { link: number } | undefined
type BoxData = { name: string; detail: string; on: boolean; pick: () => void }
type LineData = { path: string; head?: { x: number; y: number; up: boolean }; label: string; at: { x: number; y: number }; on: boolean; pick: () => void }

const BoxNode = ({ data: { name, detail, on, pick } }: NodeProps<Node<BoxData>>) => (
  <>
    <button type="button" aria-pressed={on} onClick={pick} className="grid h-full w-full place-content-center rounded-md border border-border bg-panel px-2 text-center leading-tight hover:border-accent aria-pressed:border-accent aria-pressed:bg-active">
      <b className="text-ui whitespace-nowrap">{name}</b>{detail && <span className="text-count whitespace-nowrap text-muted">{detail}</span>}
    </button>
    <Draw className={"map-grip-box" + (on ? " on" : "")} />
  </>
)
function LineEdge({ data }: EdgeProps<Edge<LineData>>) {
  const { path, head, label, at, on, pick } = data!, color = on ? "var(--accent)" : "var(--border)"
  return (
    <>
      <BaseEdge path={path} style={{ stroke: color, strokeWidth: on ? 2.5 : 1.5 }} />
      {head && <path d={`M${head.x} ${head.y}l-5 ${head.up ? 9 : -9}h10z`} fill={color} />}
      <EdgeLabelRenderer>
        <button type="button" aria-pressed={on} onClick={pick} style={{ transform: `translate(-50%,-50%) translate(${at.x}px,${at.y}px)` }} className="nodrag nopan pointer-events-auto absolute z-10 rounded border border-line bg-bg min-h-6 min-w-6 px-1.5 text-count text-muted hover:border-accent aria-pressed:border-accent aria-pressed:text-accent">{label || <span aria-hidden>...</span>}{!label && <span className="sr-only">A line without words</span>}</button>
      </EdgeLabelRenderer>
    </>
  )
}
const nodeTypes = { box: BoxNode }, edgeTypes = { line: LineEdge }

/** Only what the text can say: a name holds no parentheses, colon or arrow. */
const plain = (s: string) => s.replace(/[():\n]/g, "").replace(/(^|\s)(->|--)(?=\s|$)/g, "$1").slice(0, 40)
const unused = (all: Read) => { for (let i = all.boxes.length + 1; ; i++) if (!all.boxes.some((b) => b.name === `Box ${i}`)) return `Box ${i}` }

function Canvas({ d, pick, setPick, change, width }: { d: Read; pick: Pick; setPick: (p: Pick) => void; change: (d: Read, p?: Pick) => void; width: number }) {
  const drawn = useMemo(() => drawDiagram(d), [d]), { setViewport } = useReactFlow()
  const zoom = Math.min(1, (width - 32) / drawn.width)
  const fit = useMemo(() => ({ x: (width - drawn.width * zoom) / 2, y: 16, zoom }), [drawn, width, zoom])
  useEffect(() => { void setViewport(fit) }, [fit, setViewport])
  const nodes = drawn.boxes.map((b, i): Node => ({ id: String(i), type: "box", position: { x: b.x, y: b.y }, width: b.w, height: b.h, data: { name: b.name, detail: b.detail, on: !!pick && "box" in pick && pick.box === i, pick: () => setPick({ box: i }) } satisfies BoxData }))
  const edges = d.links.map((l, i): Edge => {
    const { path, head, label, mid } = drawn.lines[i]
    return { id: "l" + i, type: "line", source: String(l.from), target: String(l.to), sourceHandle: "from", targetHandle: "to", data: { path, head, at: label ?? mid, label: l.label, on: !!pick && "link" in pick && pick.link === i, pick: () => setPick({ link: i }) } satisfies LineData }
  })
  const join = (c: Connection) => {
    const from = Number(c.source), to = Number(c.target)
    if (from !== to && d.links.length < MOST.links) change({ ...d, links: [...d.links, { from, to, arrow: true, label: "" }] }, { link: d.links.length })
  }
  return (
    <div className="map border-b" style={{ height: drawn.height * zoom + 40 }}>
      <ReactFlow nodes={nodes} edges={edges} nodeTypes={nodeTypes} edgeTypes={edgeTypes} className="dark" defaultViewport={fit} minZoom={0.2} maxZoom={1.5} connectionMode={ConnectionMode.Loose} autoPanOnConnect={false} onConnect={join}
        nodesDraggable={false} nodesFocusable={false} edgesFocusable={false} elementsSelectable={false} deleteKeyCode={null} selectionKeyCode={null} multiSelectionKeyCode={null} zoomOnScroll={false} zoomOnPinch={false} zoomOnDoubleClick={false} preventScrolling={false} panOnDrag={false}>
        <Background color="var(--line)" gap={24} />
      </ReactFlow>
    </div>
  )
}

function Field({ label, value, set, bad, max = 40, wide }: { label: string; value: string; set: (v: string) => void; bad?: string; max?: number; wide?: boolean }) {
  const id = useId()
  return (
    <div className={"min-w-0 text-small text-muted " + (wide ? "basis-full" : "flex-[1_1_10rem]")}>
      <label className="grid gap-1">{label}<input className="input" value={value} maxLength={max} aria-invalid={!!bad || undefined} aria-describedby={bad && id} onChange={(e) => set(e.target.value)} /></label>
      {bad && <span id={id} className="mt-1 block text-danger">{bad}</span>}
    </div>
  )
}
const Row = ({ children }: { children: ReactNode }) => <div className="flex flex-wrap items-end gap-2">{children}</div>

/** set gets the text only while it is a whole diagram; until then a note says why the page still has the one before. */
export default function DiagramEdit({ source, set }: { source: string; set: (source: string) => void }) {
  const [d, setD] = useState<Read | undefined>(() => readDiagram(source)), [pick, setPick] = useState<Pick>()
  const last = useRef(source), box = useRef<HTMLDivElement>(null), [width, setWidth] = useState(0)
  // Written elsewhere, as by Undo: that is the diagram now.
  useEffect(() => { if (source !== last.current) { last.current = source; setD(readDiagram(source)); setPick(undefined) } }, [source])
  useLayoutEffect(() => {
    const o = new ResizeObserver(([e]) => setWidth(Math.round(e.contentRect.width)))
    o.observe(box.current!)
    return () => o.disconnect()
  }, [])
  if (!d) return <div ref={box}><p className="p-3 text-small text-gold">This text is not a diagram yet. Put it right as text, and it can be drawn again.</p></div>
  const change = (next: Read, p: Pick = pick) => {
    setD(next); setPick(p)
    if (!wrongWith(next)) set(last.current = writeDiagram(next))
  }
  const at = pick && "box" in pick ? pick.box : -1, line = pick && "link" in pick ? pick.link : -1, b = d.boxes[at], l = d.links[line]
  const edit = (more: Partial<Read["boxes"][0]>) => change({ ...d, boxes: d.boxes.map((x, i) => (i === at ? { ...x, ...more } : x)) })
  const redo = (more: Partial<Read["links"][0]>) => change({ ...d, links: d.links.map((x, i) => (i === line ? { ...x, ...more } : x)) })
  const full = d.links.length >= MOST.links, wrong = wrongWith(d)
  // A new box hangs on the one that is picked.
  const add = () => change({ ...d, boxes: [...d.boxes, { name: unused(d), detail: "" }], links: b && !full ? [...d.links, { from: at, to: d.boxes.length, arrow: true, label: "" }] : d.links }, { box: d.boxes.length })
  const drop = () => {
    const less = (i: number) => (i > at ? i - 1 : i)
    change({ ...d, boxes: d.boxes.filter((_, i) => i !== at), links: d.links.filter((x) => x.from !== at && x.to !== at).map((x) => ({ ...x, from: less(x.from), to: less(x.to) })) }, undefined)
    setPick(undefined)
  }
  const twin = b && d.boxes.some((x, i) => i !== at && x.name.trim() === b.name.trim())
  return (
    <div ref={box} className="mb-2 overflow-hidden rounded-md border bg-bg">
      {width > 0 && <ReactFlowProvider><Canvas {...{ d, pick, setPick, change, width }} /></ReactFlowProvider>}
      <div className="grid gap-3 bg-panel p-3">
        {wrong && <Note tone="warn" role="alert">Not in the page yet: {wrong}.</Note>}
        {full && <p className="text-small text-muted">A diagram holds {MOST.links} lines, and this one has them all.</p>}
        {b ? (
          <Row>
            <Field label="Name" value={b.name} set={(v) => edit({ name: plain(v) })} bad={!b.name.trim() ? "A box needs a name." : twin ? "Another box has this name." : undefined} />
            <Field label="Under it" value={b.detail} set={(v) => edit({ detail: plain(v) })} />
            <Button type="button" variant="danger" size="sm" disabled={d.boxes.length < 2} onClick={drop}><Trash2 aria-hidden /> Delete box</Button>
          </Row>
        ) : l ? (
          <Row>
            <Field label={`What the line from ${d.boxes[l.from].name} to ${d.boxes[l.to].name} says`} value={l.label} set={(v) => redo({ label: v.replace(/:+$/, "").slice(0, 40) })} />
            <Button type="button" variant="normal" size="sm" aria-pressed={l.arrow} onClick={() => redo({ arrow: !l.arrow })}>{l.arrow ? <ArrowRight aria-hidden /> : <Minus aria-hidden />} {l.arrow ? "Arrow" : "Plain line"}</Button>
            <Button type="button" variant="normal" size="sm" onClick={() => redo({ from: l.to, to: l.from })}>Turn round</Button>
            <Button type="button" variant="danger" size="sm" onClick={() => { change({ ...d, links: d.links.filter((_, i) => i !== line) }); setPick(undefined) }}><Trash2 aria-hidden /> Delete line</Button>
          </Row>
        ) : <p className="text-small text-muted">Press a box or a line to change it. To draw a line, pull the arrow beside a box to another box.</p>}
        <Row>
          <Field wide label="What the diagram shows, for whoever cannot see it" value={d.alt} max={300} set={(v) => change({ ...d, alt: v.replace(/\n/g, " ") })} bad={!d.alt.trim() ? "Say what it shows." : d.alt.trim() === SAMPLE ? "This is still the sample's text. Say what yours shows." : undefined} />
          <Button type="button" variant="normal" size="sm" disabled={d.boxes.length >= MOST.boxes} onClick={add}><Plus aria-hidden /> {b ? "Add a box after it" : "Add a box"}</Button>
          {b && !full && d.boxes.length > 1 && <select className="input w-auto" aria-label="Line to" value="" onChange={(e) => { const to = Number(e.target.value); change({ ...d, links: [...d.links, { from: at, to, arrow: true, label: "" }] }, { link: d.links.length }) }}><option value="" disabled>Line to...</option>{d.boxes.map((x, i) => i !== at && <option key={i} value={i}>{x.name}</option>)}</select>}
        </Row>
      </div>
    </div>
  )
}
