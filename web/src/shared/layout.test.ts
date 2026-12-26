import { expect, test } from "vitest"
import type { Network, NetworkRule, VM } from "@/api/types"
import { layout, ruleText } from "./layout"

const vm = (vlan: number, router = false) => ({ vlan, router }) as VM
const rule = (vlanSrc: string, vlanDst: string, more: Partial<NetworkRule> = {}): NetworkRule => ({ name: "", vlanSrc, vlanDst, protocol: "tcp", ports: "80", action: "ACCEPT", ...more })
const network = (...rules: NetworkRule[]) => ({ rules, blocked: [], interVlanDefault: "REJECT", externalDefault: "ACCEPT", wireguardDefault: "REJECT" }) as Network
const vms = [vm(30), vm(10), vm(0, true), vm(10), vm(66)]

test("the nets follow the rules, and each VM keeps its place in the range config without the router", () => {
  const l = layout(vms, network(rule("66", "10"), rule("10", "30")), 2000, 74)
  expect(l.nets.map((n) => [n.id, n.vms.map((v) => v.i)])).toEqual([["66", [3]], ["10", [1, 2]], ["30", [0]]])
  expect(l.tall).toBe(false)
  expect(layout(vms, network(), 2000, 74).nets.map((n) => n.id)).toEqual(["30", "10", "66"])
})

test("rules of one way share an arrow, and those that pass a net by go round it, each in its own lane", () => {
  const l = layout(vms, network(rule("66", "10"), rule("10", "30"), rule("66", "10", { action: "REJECT" }), rule("30", "66"), rule("10", "public"), rule("10", "10")), 400, 74)
  expect(l.nets.map((n) => n.id)).toEqual(["66", "10", "30", "public"])
  expect(l.arrows.map((a) => [a.from, a.to, a.near, a.lane, a.rules.map((r) => r.i)])).toEqual([["66", "10", true, 0, [0, 2]], ["10", "30", true, 0, [1]], ["30", "66", false, 0, [3]], ["10", "public", false, 1, [4]]])
  expect(l.apart).toHaveLength(1)
})

test("nothing lies on anything else, at any width", () => {
  for (const width of [300, 500, 800, 1400, 2500]) {
    const l = layout(vms, network(rule("66", "10"), rule("10", "public")), width, 74, 1.25)
    for (const [k, a] of l.nets.entries()) {
      for (const b of l.nets.slice(k + 1)) expect(l.tall ? a.y + a.h < b.y : a.x + a.w < b.x).toBe(true)
      for (const v of a.vms) expect(v.x + l.card.w <= a.w && v.y + l.card.h <= a.h).toBe(true)
      expect(a.x + a.w <= l.w && a.y + a.h <= l.h).toBe(true)
      for (const h of l.hub) expect(h.y + h.h < a.y).toBe(true) // the router stands over all of them
    }
    for (const [k, h] of l.hub.entries()) {
      expect(h.x >= 0 && h.x + h.w <= l.w).toBe(true)
      for (const o of l.hub.slice(k + 1)) expect(h.x + h.w < o.x || o.x + o.w < h.x || h.y + h.h < o.y || o.y + o.h < h.y).toBe(true)
    }
  }
  expect(layout(vms, network(), 800, 74).hub.map((h) => h.id).toSorted()).toEqual(["internet", "router", "you"])
})

test("on a phone the map is still large enough to read", () => {
  const l = layout(vms, network(), 338, 74)
  expect(338 / l.w).toBeGreaterThan(0.8)
  expect(l.hub.find((h) => h.id === "router")!.y).toBeGreaterThan(0)
  expect(338 / layout([vm(10)], network(), 338, 74).w).toBeGreaterThan(0.8)
  expect(new Set(layout(vms, network(), 800, 74).hub.map((h) => h.y))).toEqual(new Set([0]))
})

test("a rule is told in few words", () => {
  expect(ruleText(rule("10", "20", { ports: "80,443" }))).toBe("tcp 80,443")
  expect(ruleText(rule("10", "20", { protocol: "all", ports: "all" }))).toBe("everything")
  expect(ruleText(rule("10", "20", { protocol: "udp", ports: "53", hostSrc: "5" }))).toBe(".5 to all udp 53")
})
