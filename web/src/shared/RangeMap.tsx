import { Background, BaseEdge, type Connection, ConnectionMode, type Edge, EdgeLabelRenderer, type EdgeProps, getBezierPath, getSmoothStepPath, MarkerType, type Node, type NodeProps, Position, ReactFlow, ReactFlowProvider, useNodesState, useReactFlow } from "@xyflow/react"
import "@xyflow/react/dist/base.css"
import { Building2, Globe, Laptop, Monitor, Network as NetworkIcon, Package, Router as RouterIcon, Terminal } from "lucide-react"
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react"
import type { Network, VM } from "@/api/types"
import { shortHost } from "@/lib/theme"
import { Draw, End } from "./MapHandles"
import { type Arrow, around, type Hub, layout, type Layout, type Net, netName, type Placed, passes, ruleText } from "./layout"

/** What the map changes in the design it shows. VMs and rules go by their place in the range config. */
export type MapEdit = { /** the VM that is open */ here: number; pick: (vm: number) => void; rule: (rule: number) => void; /** without these it can only be read */ move?: (vm: number, vlan: number) => void; join?: (from: string, to: string) => void }
export type MapProps = { vms: VM[]; network: Network; /** the VMs of a Range, with power and addresses */ live?: boolean; /** what is set up on each VM, the router not counted */ roles?: string[][]; /** the map changes the design, whose form names the rules */ edit?: MapEdit }

const short = (template: string) => template.replace(/-(x64|template|server|enterprise|desktop)/g, "")
const IN_DOMAIN: Record<string, string> = { "primary-dc": "Controls", "alt-dc": "Also controls" }
type VMData = Placed & { live?: boolean; edit?: MapEdit; roles?: string[] }

function VMNode({ data: { vm, i, live, edit, roles } }: NodeProps<Node<VMData>>) {
  const windows = vm.windows || /^win/i.test(vm.template)
  const line = "flex items-center gap-1.5 text-small leading-snug text-muted"
  const inside = (
    <>
      <span className={`grid size-7 flex-none place-items-center rounded-md bg-active ${windows ? "text-blue" : "text-violet"}`} aria-hidden>{windows ? <Monitor className="size-4" /> : <Terminal className="size-4" />}</span>
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-1.5"><b className="truncate leading-tight" title={shortHost(vm.hostname, live)}>{shortHost(vm.hostname, live) || "No name"}</b>{vm.workstation && <span className="flex-none rounded border border-accent px-1 text-count text-accent">Workstation</span>}</span>
        <span className="block truncate text-small leading-snug text-muted" title={vm.template}>{short(vm.template) || "No template"} · {vm.cpus || "?"} CPU · {vm.ramGB || "?"} GB</span>
        <span className="block truncate font-mono text-small leading-snug">{vm.ip ?? `10.x.${vm.vlan}.${vm.ipLastOctet || "?"}`}</span>
        {vm.domain && <span className={line}><Building2 className="size-3.5 flex-none text-blue" aria-hidden /><span className="truncate" title={vm.domain}>{IN_DOMAIN[vm.domainRole ?? ""] ?? "Joined to"} {vm.domain}</span></span>}
        {!!roles?.length && <span className={line}><Package className="size-3.5 flex-none text-gold" aria-hidden /><span className="truncate" title={roles.join(", ")}>{roles.join(", ")}</span></span>}
        {live && <span className={line}><span className={`dot ${vm.poweredOn ? "" : "off"}`} aria-hidden />{vm.poweredOn ? "Powered on" : "Powered off"}</span>}
      </span>
    </>
  )
  const box = "flex h-full w-full items-start gap-2.5 rounded-md border px-2.5 py-2 text-left "
  return edit
    ? <button type="button" aria-current={edit.here === i || undefined} onClick={() => edit.pick(i)} className={box + "border-line bg-panel hover:border-accent aria-[current]:border-accent aria-[current]:bg-active" + (edit.move ? " cursor-grab" : "")}>{inside}</button>
    : <div className={box + (vm.workstation ? "border-accent bg-panel" : "border-line bg-panel")}>{inside}</div>
}

type HubData = { hub: Hub; /** the router stands below it */ over: boolean; router?: VM; network: Network; live?: boolean }
/** The router, or what is on its other side: the internet, and the computer of whoever works in the Range. */
function HubNode({ data: { hub: { id }, over, router, network, live } }: NodeProps<Node<HubData>>) {
  const [Icon, color, name, says] = id === "router" ? [RouterIcon, "text-accent", "Router", short(router?.template ?? "")] as const
    : id === "internet" ? [Globe, "text-green", "Internet", network.externalDefault === "ACCEPT" ? "Open to the VMs" : "Closed"] as const
    : [Laptop, "text-violet", "You", "Browser or VPN"] as const
  return (
    <div className={"flex h-full items-center gap-2.5 rounded-md border bg-panel px-2.5 " + (id === "router" ? "border-accent" : "border-line")}>
      <Icon className={`size-5 flex-none ${color}`} aria-hidden />
      <span className="min-w-0"><b className="flex items-center gap-1.5 leading-tight">{name}{live && id === "router" && <span className={`dot ${router?.poweredOn ? "" : "off"}`}><span className="sr-only">{router?.poweredOn ? "Powered on" : "Powered off"}</span></span>}</b><span className="block truncate text-small leading-snug text-muted">{says}</span></span>
      {id === "router" ? <><End id="west" position={Position.Left} /><End id="east" position={Position.Right} /><End id="south" position={Position.Bottom} /></>
        : <End id="in" position={over ? Position.Bottom : id === "you" ? Position.Left : Position.Right} />}
    </div>
  )
}

/** The cable from the router to a VLAN or to what is beside it. It says what is joined, and the arrows what passes. */
function CableEdge({ sourceX: x, sourceY: y, targetX: tx, targetY: ty, data }: EdgeProps<Edge<{ unit: number; tall?: boolean; closed?: boolean }>>) {
  const { unit, tall, closed } = data!, down = y + 22 * unit
  const path = ty < y + 1 ? `M ${x} ${y} H ${tx} V ${ty}` : tall ? `M ${x} ${y} V ${down} H ${tx - 14 * unit} V ${ty} H ${tx}` : `M ${x} ${y} V ${down} H ${tx} V ${ty}`
  return <BaseEdge path={path} style={{ stroke: "var(--border)", strokeWidth: 1.5, strokeLinejoin: "round", strokeDasharray: closed ? "4 5" : undefined }} />
}

type NetData = { net: Net; subnet: string; tall: boolean; over?: boolean; open: boolean }
/** The points an arrow starts and ends at: one for each way to the net beside it, and one for the long way round. */
const points = (tall: boolean): [string, Position, object?][] => (tall
  ? [["back-out", Position.Top, { left: "9.25rem" }], ["on-in", Position.Top, { left: "4.5rem" }], ["on-out", Position.Bottom, { left: "4.5rem" }], ["back-in", Position.Bottom, { left: "9.25rem" }], ["far", Position.Right]]
  : [["on-in", Position.Left, { top: "1.25rem" }], ["back-out", Position.Left, { top: "3.625rem" }], ["on-out", Position.Right, { top: "1.25rem" }], ["back-in", Position.Right, { top: "3.625rem" }], ["far", Position.Bottom]])

function NetNode({ data: { net, subnet, tall, over, open } }: NodeProps<Node<NetData>>) {
  const Icon = /^\d+$/.test(net.id) ? NetworkIcon : Globe
  return (
    <div className={"h-full rounded-md border " + (over ? "border-accent bg-hover" : "border-border bg-control")}>
      <p className={"flex items-center gap-2 px-2.5 py-2 text-small font-semibold text-muted " + (net.vms.length ? "border-b" : "")}><Icon className="size-3.5" aria-hidden />{netName(net.id)}{Icon === NetworkIcon && net.id !== "0" && <span className="ml-auto font-mono font-normal">{net.vms.length ? subnet : "no VM"}</span>}{open && <span className="w-5 flex-none" />}</p>
      <End id="cable" position={tall ? Position.Left : Position.Top} style={tall ? { top: "1.25rem" } : undefined} />
      {points(tall).map(([id, position, style]) => <End key={id} {...{ id, position, style }} />)}
      {open && <Draw className="map-grip-net" />}
    </div>
  )
}

function ArrowEdge(p: EdgeProps<Edge<{ arrow: Arrow; unit: number; tall: boolean; pick?: (rule: number) => void }>>) {
  const { arrow, unit, tall, pick } = p.data!
  const [path, x, middle] = arrow.near ? getBezierPath(p) : getSmoothStepPath({ ...p, borderRadius: 14, offset: around(arrow.lane) * unit })
  // Of two arrows beside each other, down and up, each has its words at another height.
  const y = arrow.near && tall ? middle + (arrow.forward ? -14 : 14) * unit : middle
  const open = arrow.rules.some((r) => passes(r.rule))
  return (
    <>
      <BaseEdge path={path} markerEnd={p.markerEnd} style={{ stroke: open ? "var(--green)" : "var(--danger)", strokeWidth: 2, strokeDasharray: open ? undefined : "6 5" }} />
      <EdgeLabelRenderer>
        <span className="nodrag nopan pointer-events-auto absolute z-10 grid max-w-40 rounded border border-line bg-bg font-mono text-count" style={{ transform: `translate(-50%,-50%) translate(${x}px,${y}px)` }}>
          {arrow.rules.slice(0, 4).map(({ rule, i }, k) => {
            const says = <>{!passes(rule) && <span className="sr-only">not </span>}{k === 3 && arrow.rules.length > 4 ? `${arrow.rules.length - 3} more` : ruleText(rule)}</>
            const look = "truncate px-1.5 py-0.5 text-left " + (passes(rule) ? "text-green" : "text-danger line-through")
            return pick
              ? <button key={i} type="button" title={rule.name} onClick={() => pick(i)} className={look + " hover:bg-hover"}><span className="sr-only">Rule {i + 1}: {rule.name}, </span>{says}</button>
              : <span key={i} title={rule.name} className={look}>{says}</span>
          })}
        </span>
      </EdgeLabelRenderer>
    </>
  )
}
const nodeTypes = { vm: VMNode, net: NetNode, hub: HubNode }, edgeTypes = { arrow: ArrowEdge, cable: CableEdge }

function drawn(l: Layout, { vms, network, live, roles, edit }: MapProps, still: boolean) {
  const edges = l.arrows.map((arrow): Edge => {
    const way = arrow.near ? (arrow.forward ? "on" : "back") : ""
    const from = way ? way + "-out" : "far", to = way ? way + "-in" : "far"
    const color = arrow.rules.some((r) => passes(r.rule)) ? "var(--green)" : "var(--danger)"
    return { id: arrow.from + ">" + arrow.to, type: "arrow", source: arrow.from, target: arrow.to, sourceHandle: from, targetHandle: to, data: { arrow, unit: l.unit, tall: l.tall, pick: edit?.rule }, markerEnd: { type: MarkerType.ArrowClosed, color, width: 18, height: 18 }, focusable: false, selectable: false, zIndex: 5 }
  })
  const cable = (target: string, sourceHandle: string, targetHandle: string, closed = false): Edge => ({ id: "cable>" + target, type: "cable", source: "router", target, sourceHandle, targetHandle, data: { unit: l.unit, tall: l.tall, closed }, focusable: false, selectable: false, zIndex: 0 })
  const beside = l.hub.filter((h) => h.id !== "router")
  edges.unshift(...beside.map((h) => cable(h.id, h.id === "you" ? "east" : "west", "in", h.id === "internet" && network.externalDefault !== "ACCEPT")), ...l.nets.filter((n) => n.id !== "0" && n.id !== "all").map((n) => cable(n.id, "south", "cable")))
  const router = vms.find((v) => v.router), number = live ? /^10\.(\d+)\./.exec(vms.find((v) => !v.router)?.ip ?? "")?.[1] ?? "x" : "x"
  const nodes = l.hub.map((hub): Node => ({ id: hub.id, type: "hub", position: { x: hub.x, y: hub.y }, width: hub.w, height: hub.h, data: { hub, over: l.hub.some((h) => h.y > hub.y), router, network, live }, draggable: false, selectable: false, focusable: false })).concat(l.nets.flatMap((net): Node[] => [
    { id: net.id, type: "net", position: { x: net.x, y: net.y }, width: net.w, height: net.h, data: { net, subnet: `10.${number}.${net.id}.0/24`, tall: l.tall, open: !!edit?.join && !still }, draggable: false, selectable: false, focusable: false },
    ...net.vms.map((v): Node => ({ id: "vm" + v.i, type: "vm", parentId: net.id, position: { x: v.x, y: v.y }, width: l.card.w, height: l.card.h, data: { ...v, live, edit, roles: roles?.[v.i] }, draggable: !!edit?.move && !still, selectable: false, focusable: false })),
  ]))
  return { nodes, edges }
}

const EDGE = 14 // room around the map
function Canvas({ l, width, ...map }: MapProps & { l: Layout; width: number }) {
  const { vms, network, live, roles, edit } = map
  // A finger scrolls the page, so there the form moves a VM and makes a rule.
  const still = useMemo(() => matchMedia("(pointer: coarse)").matches, [])
  const made = useMemo(() => drawn(l, { vms, network, live, roles, edit }, still), [l, vms, network, live, roles, edit, still])
  const [nodes, setNodes, onNodesChange] = useNodesState(made.nodes)
  const { getIntersectingNodes, setViewport } = useReactFlow()
  useEffect(() => setNodes(made.nodes), [made, setNodes])
  const zoom = Math.min(1, (width - 2 * EDGE) / l.w)
  const fit = useMemo(() => ({ x: Math.max(EDGE, (width - l.w * zoom) / 2), y: EDGE, zoom }), [l, width, zoom])
  useEffect(() => { void setViewport(fit) }, [fit, setViewport])
  const under = (n: Node) => getIntersectingNodes(n).find((x) => x.type === "net" && x.id !== n.parentId && /^[1-9]/.test(x.id))?.id
  const light = (to?: string) => setNodes((all) => all.map((x) => (x.type === "net" && !!x.data.over !== (x.id === to) ? { ...x, data: { ...x.data, over: x.id === to } } : x)))
  return (
    <ReactFlow nodes={nodes} edges={made.edges} nodeTypes={nodeTypes} edgeTypes={edgeTypes} onNodesChange={onNodesChange} className="dark" defaultViewport={fit} minZoom={0.2} maxZoom={1.5}
      connectionMode={ConnectionMode.Loose} autoPanOnConnect={false} deleteKeyCode={null} selectionKeyCode={null} multiSelectionKeyCode={null} zoomOnScroll={false} zoomOnDoubleClick={false} preventScrolling={false} panOnDrag={false} zoomOnPinch={false} nodesFocusable={false} edgesFocusable={false} nodeDragThreshold={4}
      onNodeDrag={(_, n) => light(under(n))}
      onNodeDragStop={(_, n) => { const to = under(n); light(); if (to) edit!.move!((n.data as VMData).i, Number(to)); setNodes(made.nodes) }}
      onConnect={(c: Connection) => c.source !== c.target && edit!.join!(c.source, c.target)}>
      <Background color="var(--line)" gap={24} />
    </ReactFlow>
  )
}

/** The networks of a Range with their VMs, and an arrow for what the rules let through or stop between them. */
function Drawing(map: MapProps) {
  const { vms, network, live, roles } = map
  // Every card has the lines that one of them needs.
  const high = 74 + 18 * [live, vms.some((v) => v.domain), roles?.some((r) => r.length)].filter(Boolean).length
  const box = useRef<HTMLDivElement>(null), [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const o = new ResizeObserver(([e]) => setWidth(Math.round(e.contentRect.width)))
    o.observe(box.current!)
    return () => o.disconnect()
  }, [])
  const l = useMemo(() => layout(vms, network, width, high, parseFloat(getComputedStyle(document.documentElement).fontSize) / 16), [vms, network, width, high])
  const zoom = Math.min(1, (width - 2 * EDGE) / l.w)
  return <div ref={box} className="map overflow-hidden rounded-md border border-border bg-bg" style={{ height: width ? l.h * zoom + 2 * EDGE + 12 : 240 }}>{width > 0 && <ReactFlowProvider><Canvas {...map} {...{ l, width }} /></ReactFlowProvider>}</div>
}

/** The map with what passes between the networks in words, and the firewall rules by name. */
export default function RangeMap({ vms, network, live, roles, edit }: MapProps) {
  const says = (r: Network["rules"][0]) => `${netName(r.vlanSrc)} to ${netName(r.vlanDst)}, ${ruleText(r)}`
  const listed = edit ? network.rules.filter((r) => r.vlanSrc === r.vlanDst) : network.rules // the others are arrows
  return (
    <>
      <h3 className="section-title mt-5 mb-2">Network</h3>
      <p className="mb-2 text-small text-muted">
        {network.interVlanDefault === "ACCEPT" ? "Between VLANs everything passes but what a red arrow stops." : "Between VLANs nothing passes but what a green arrow lets through."}
        {network.externalDefault === "ACCEPT" ? " The VMs reach the internet" : " The VMs reach the internet only where an arrow leads there"}
        {network.wireguardDefault === "ACCEPT" && " and the computers of people on the VPN"}.
        {network.blocked.length > 0 && <> Never reached: <span className="font-mono">{network.blocked.join(", ")}</span>.</>}
        {edit?.move && <span className="hidden pointer-fine:inline"> Drag a VM to another VLAN, or draw an arrow from the corner of one to another.</span>}
      </p>
      <Drawing {...{ vms, network, live, roles, edit }} />
      {listed.length > 0 && (
        <ul className="mt-2.5 grid gap-1 text-small" aria-label="Firewall rules">
          {listed.map((r, i) => <li key={i}><span className={passes(r) ? "text-green" : "text-danger"}>{r.action}</span> {says(r)}<span className="text-muted"> · {r.name}</span></li>)}
        </ul>
      )}
    </>
  )
}
