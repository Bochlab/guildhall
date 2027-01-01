// The drawing of the page organizations/: who acts, the steps, and the site where each one happens. The page is complete
// without it. With it, the list below shows the step that is chosen.
import { ConnectionMode, MarkerType, Position, ReactFlow } from "@xyflow/react"
import { Building2, Crown, GraduationCap, Hammer, PenLine, School, User, UserCheck } from "lucide-react"
import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { createRoot } from "react-dom/client"
import { End } from "../web/src/shared/MapHandles"
import { people, steps } from "./organizations.mjs"

const ICONS = { Crown, PenLine, User, UserCheck }
const SITES = { learn: ["Learn", GraduationCap], teach: ["Teach", School], org: ["Org", Building2], forge: ["Forge", Hammer] }
const list = document.querySelector("#steps")
const sides = [["left", Position.Left], ["right", Position.Right]]

function Step({ data: { step, n, chosen, choose } }) {
  return (
    <>
      <button type="button" className="nopan stop" aria-pressed={chosen} aria-controls={step.id} onClick={() => choose(step.id)}>
        <small aria-hidden>{n}</small>
        <b><span className="said">Step {n} of {steps.length}: </span>{step.title}</b>
        {step.gets && <em>{step.gets}</em>}
        <span className="said">, {step.who}, in {SITES[step.site][0]}</span>
      </button>
      {sides.map(([id, side]) => <End key={id} id={id} position={side} />)}
    </>
  )
}
function Band({ data: { icon: Icon, name, kind, site, lit } }) {
  return <div aria-hidden className={["band", kind, site, lit && "lit"].filter(Boolean).join(" ")}><Icon size="1.1em" />{name}</div>
}
const nodeTypes = { step: Step, band: Band }

/** Neighbors in a row that have the same one of `key`, as [value, first, last]. */
function runs(from, to, key) {
  const out = []
  for (let i = from; i <= to; i++) {
    if (out.at(-1)?.[0] === steps[i][key]) out.at(-1)[2] = i
    else out.push([steps[i][key], i, i])
  }
  return out
}

/** Places for a width: one row where the words fit, else two. */
function places(width, unit, chosen, choose) {
  const room = 20 * unit, gap = 26 * unit, band = 30 * unit, height = 92 * unit, near = 12 * unit
  const rows = (width - 2 * room) / steps.length >= 138 * unit ? 1 : 2
  const columns = Math.ceil(steps.length / rows), w = (width - 2 * room - (columns - 1) * gap) / columns
  const nodes = [], edges = [], tall = 2 * (band + near) + height
  for (let row = 0; row < rows; row++) {
    const from = row * columns, to = Math.min(steps.length, from + columns) - 1, y = room + row * (tall + 2 * room)
    const x = (i) => room + (i - from) * (w + gap)
    const bands = (key, top, look) => {
      for (const [value, a, b] of runs(from, to, key)) {
        const lit = steps.findIndex((s) => s.id === chosen)
        nodes.push({ id: key + a, type: "band", position: { x: x(a), y: top }, width: x(b) - x(a) + w, height: band, focusable: false, data: { kind: key, lit: a <= lit && lit <= b, ...look(value) } })
      }
    }
    bands("who", y, (who) => ({ name: who, icon: ICONS[people[who]] }))
    for (let i = from; i <= to; i++) {
      const step = steps[i]
      nodes.push({ id: step.id, type: "step", position: { x: x(i), y: y + band + near }, width: w, height, focusable: false, data: { step, n: i + 1, chosen: chosen === step.id, choose } })
      if (i < to) edges.push({ id: "to-" + steps[i + 1].id, source: step.id, target: steps[i + 1].id, sourceHandle: "right", targetHandle: "left", type: "straight", focusable: false, markerEnd: { type: MarkerType.ArrowClosed, width: 18, height: 18 } })
    }
    bands("site", y + band + 2 * near + height, (site) => ({ name: SITES[site][0], icon: SITES[site][1], site }))
  }
  return { nodes, edges, height: 2 * room + rows * tall + (rows - 1) * 2 * room }
}

function Drawing({ onEmpty }) {
  const box = useRef(null), [width, setWidth] = useState(0), [view, setView] = useState("drawing")
  const [chosen, setChosen] = useState(() => named() ?? steps[0].id)
  useLayoutEffect(() => {
    const seen = new ResizeObserver(([entry]) => setWidth(Math.round(entry.contentRect.width)))
    seen.observe(box.current)
    return () => seen.disconnect()
  }, [])
  useEffect(() => {
    const follow = () => { if (named()) setChosen(named()) }
    addEventListener("hashchange", follow)
    return () => removeEventListener("hashchange", follow)
  }, [])
  useLayoutEffect(() => {
    list.classList.toggle("one", view === "drawing")
    for (const item of list.children) item.hidden = view === "drawing" && item.id !== chosen
    return onEmpty
  }, [view, chosen, onEmpty])
  const choose = (id) => { setChosen(id); history.replaceState(null, "", "#" + id) }
  const at = steps.findIndex((s) => s.id === chosen), next = steps[at + 1]
  const unit = parseFloat(getComputedStyle(document.documentElement).fontSize) / 16
  const { nodes, edges, height } = places(width, unit, chosen, choose)
  return (
    <>
      <div className="bar">
        <div className="views" role="group" aria-label="Show the steps as">
          {[["drawing", "Drawing"], ["list", "List"]].map(([key, name]) => <button key={key} type="button" aria-pressed={view === key} onClick={() => setView(key)}>{name}</button>)}
        </div>
        {view === "drawing" && <div className="turn">
          <button type="button" className="btn" disabled={at === 0} onClick={() => choose(steps[at - 1].id)}>Back</button>
          <button type="button" className="btn" disabled={!next} onClick={() => choose(next.id)}>{next ? "Next: " + next.title : "Next"}</button>
        </div>}
      </div>
      <div ref={box} role="group" aria-label="The steps. Press one to read about it." className="map" style={{ height }} hidden={view !== "drawing"}>
        {width > 0 && (
          <ReactFlow nodes={nodes} edges={edges} nodeTypes={nodeTypes} className="dark" connectionMode={ConnectionMode.Loose} nodesDraggable={false} nodesConnectable={false} elementsSelectable={false} nodesFocusable={false} edgesFocusable={false}
            deleteKeyCode={null} selectionKeyCode={null} multiSelectionKeyCode={null} zoomOnScroll={false} zoomOnPinch={false} zoomOnDoubleClick={false} preventScrolling={false} panOnDrag={false} />
        )}
      </div>
    </>
  )
}

/** The step that the address names. */
function named() {
  return steps.find((s) => "#" + s.id === location.hash)?.id
}

/** All steps again, for a screen that became too narrow for the drawing. */
function whole() {
  list.classList.remove("one")
  for (const item of list.children) item.hidden = false
}

export function draw(box) {
  const root = createRoot(box)
  root.render(<Drawing onEmpty={whole} />)
  return () => root.unmount()
}
