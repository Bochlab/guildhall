import type { Network, NetworkRule, VM } from "@/api/types"

// Where everything on the map of a Range is drawn. It is worked out from the design alone, so the same design always looks
// the same, and nothing about places is kept.

/** What a rule can name that is no VLAN of the Range. */
const OUTSIDE: Record<string, string> = { public: "Internet", wireguard: "People on the VPN", all: "Every VLAN" }
export const netName = (id: string) => OUTSIDE[id] ?? (id === "0" ? "No VLAN yet" : "VLAN " + id)

/** A VM, and its place in the range config, the router not counted. */
export type Placed = { vm: VM; i: number; x: number; y: number }
export type Net = { id: string; x: number; y: number; w: number; h: number; vms: Placed[] }
/** All rules from one net to another: one arrow. i are their places in the range config, and lane tells arrows apart that
 * go the long way round. */
export type Arrow = { from: string; to: string; near: boolean; forward: boolean; lane: number; rules: { rule: NetworkRule; i: number }[] }
/** What every VLAN hangs on: the router, and what is on its other sides. */
export type Hub = { id: "internet" | "router" | "you"; x: number; y: number; w: number; h: number }
export type Layout = { hub: Hub[]; nets: Net[]; arrows: Arrow[]; tall: boolean; unit: number; card: { w: number; h: number }; w: number; h: number; /** rules with no arrow, as they stay inside one net */ apart: NetworkRule[] }

/** Sizes at a text size of 16 px. unit makes them larger where the text is. */
const CARD = 248, GAP = 10, PAD = 12, HEAD = 40, SIDE = 150, BELOW = 104, LANE = 30, HUB = 172, HIGH = 52, APART = 34, DROP = 48, BUS = 26, LOW = 22
/** How small the map may get before its nets go below each other. */
const READABLE = 0.8

export const passes = (r: NetworkRule) => r.action === "ACCEPT"
/** What a rule is about, as the map says it beside the arrow: "tcp 80,443", or ".5 to .20 udp 53" for single machines. */
export function ruleText(r: NetworkRule) {
  const who = r.hostSrc || r.hostDst ? `${r.hostSrc ? "." + r.hostSrc : "all"} to ${r.hostDst ? "." + r.hostDst : "all"} ` : ""
  const ports = r.ports !== "all" && r.ports
  const what = ports ? `${r.protocol} ${ports}` : r.protocol === "all" ? "everything" : r.protocol
  return who + what
}

/** The nets in the order the rules lead through them: beside each other where they fit in width, or else below each other. */
export function layout(vms: VM[], network: Network, width: number, high: number, unit = 1): Layout {
  const own = vms.filter((v) => !v.router).map((vm, i) => ({ vm, i }))
  const { rules } = network
  const ids = [...new Set([...own.map((v) => String(v.vm.vlan)), ...rules.flatMap((r) => [r.vlanSrc, r.vlanDst])])].filter((id) => id && id !== "null" && id !== "undefined")
  const order: string[] = []
  const add = (id: string) => {
    if (!ids.includes(id) || order.includes(id)) return
    order.push(id)
    rules.filter((r) => r.vlanSrc === id).forEach((r) => add(r.vlanDst))
  }
  rules.forEach((r) => add(r.vlanSrc))
  ids.forEach(add)

  const arrows: Arrow[] = [], apart: NetworkRule[] = []
  rules.forEach((rule, i) => {
    const a = order.indexOf(rule.vlanSrc), b = order.indexOf(rule.vlanDst)
    if (a < 0 || b < 0 || a === b) return void apart.push(rule)
    const same = arrows.find((x) => x.from === rule.vlanSrc && x.to === rule.vlanDst)
    if (same) same.rules.push({ rule, i })
    else arrows.push({ from: rule.vlanSrc, to: rule.vlanDst, near: Math.abs(a - b) === 1, forward: b > a, lane: 0, rules: [{ rule, i }] })
  })
  const far = arrows.filter((a) => !a.near)
  far.forEach((a, k) => { a.lane = k })

  const [W, card, gap, pad, head, side, below, hubW, hubH, apartW, drop, bus] = [CARD, high, GAP, PAD, HEAD, SIDE, BELOW, HUB, HIGH, APART, DROP, BUS].map((n) => n * unit)
  const beside = order.length * (W + pad * 2) + (order.length - 1) * side
  const tall = beside * READABLE > width
  const nets: Net[] = []
  // The internet stands beside the VLANs where a rule names it, else beside the router.
  const top = (["internet", "router", "you"] as const).filter((id) => !(id === "internet" && order.includes("public")) && !(id === "you" && order.includes("wireguard")))
  // On a phone the router stands below the two others, or its words would be too small to read.
  const low = top.length === 3 && (3 * hubW + 2 * apartW) * READABLE > width, step = low ? hubH + LOW * unit : 0
  const across = low ? 2 : top.length, hubs = across * hubW + (across - 1) * apartW, first = step + hubH + drop
  let at = tall ? first : 0, w = 0, h = first
  for (const [k, id] of order.entries()) {
    const of = own.filter((v) => String(v.vm.vlan) === id)
    const cols = tall && width >= 2 * W + 120 * unit ? Math.min(2, Math.max(1, of.length)) : 1, rows = Math.ceil(of.length / cols)
    const net = {
      id, x: tall ? bus : at, y: tall ? at : first, w: pad * 2 + cols * W + (cols - 1) * gap, h: rows ? head + pad * 2 + rows * card + (rows - 1) * gap : head,
      vms: of.map((v, n) => ({ ...v, x: pad + (n % cols) * (W + gap), y: head + pad + Math.floor(n / cols) * (card + gap) })),
    }
    nets.push(net)
    const words = arrows.some((a) => a.near && (a.from === id ? a.to : a.to === id ? a.from : "") === order[k + 1])
    at += tall ? net.h + (words ? below : below / 2) : net.w + side
    w = Math.max(w, net.x + net.w)
    h = Math.max(h, net.y + net.h)
  }
  const round = far.length ? (40 + far.length * LANE) * unit : 0
  // The narrower of the two stands in the middle of the other. Below each other the VLANs hang on one line at their left.
  const from = Math.max(0, (w - hubs) / 2), more = Math.max(0, (hubs - w) / 2)
  if (!tall) nets.forEach((n) => { n.x += more })
  const hub = top.map((id, k) => ({ id, x: from + (low ? k / 2 : k) * (hubW + apartW), y: id === "router" ? step : 0, w: hubW, h: hubH }))
  w = Math.max(w, hubs)
  return { hub, nets, arrows, apart, tall, unit, card: { w: W, h: card }, w: w + (tall && far.length ? round + 40 * unit : 0), h: h + (tall ? 0 : round) }
}
/** How far from the nets an arrow goes that takes the long way round. */
export const around = (lane: number) => 34 + lane * LANE
