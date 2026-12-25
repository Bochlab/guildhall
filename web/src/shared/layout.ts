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
export type Layout = { nets: Net[]; arrows: Arrow[]; tall: boolean; unit: number; card: { w: number; h: number }; w: number; h: number; /** rules with no arrow, as they stay inside one net */ apart: NetworkRule[] }

/** Sizes at a text size of 16 px. unit makes them larger where the text is. */
const CARD = 216, GAP = 10, PAD = 12, HEAD = 40, SIDE = 150, BELOW = 104, LANE = 30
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

  const [W, card, gap, pad, head, side, below] = [CARD, high, GAP, PAD, HEAD, SIDE, BELOW].map((n) => n * unit)
  const beside = order.length * (W + pad * 2) + (order.length - 1) * side
  const tall = beside * READABLE > width
  const nets: Net[] = []
  let at = 0, w = 0, h = 0
  for (const [k, id] of order.entries()) {
    const of = own.filter((v) => String(v.vm.vlan) === id)
    const cols = tall && width >= 2 * W + 120 * unit ? Math.min(2, Math.max(1, of.length)) : 1, rows = Math.ceil(of.length / cols)
    const net = {
      id, x: tall ? 0 : at, y: tall ? at : 0, w: pad * 2 + cols * W + (cols - 1) * gap, h: rows ? head + pad * 2 + rows * card + (rows - 1) * gap : head,
      vms: of.map((v, n) => ({ ...v, x: pad + (n % cols) * (W + gap), y: head + pad + Math.floor(n / cols) * (card + gap) })),
    }
    nets.push(net)
    const words = arrows.some((a) => a.near && (a.from === id ? a.to : a.to === id ? a.from : "") === order[k + 1])
    at += tall ? net.h + (words ? below : below / 2) : net.w + side
    w = Math.max(w, net.x + net.w)
    h = Math.max(h, net.y + net.h)
  }
  const round = far.length ? (40 + far.length * LANE) * unit : 0
  return { nets, arrows, apart, tall, unit, card: { w: W, h: card }, w: w + (tall && far.length ? round + 40 * unit : 0), h: h + (tall ? 0 : round) }
}
/** How far from the nets an arrow goes that takes the long way round. */
export const around = (lane: number) => 34 + lane * LANE
