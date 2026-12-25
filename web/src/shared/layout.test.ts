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
    }
  }
})

test("a rule is told in few words", () => {
  expect(ruleText(rule("10", "20", { ports: "80,443" }))).toBe("tcp 80,443")
  expect(ruleText(rule("10", "20", { protocol: "all", ports: "all" }))).toBe("everything")
  expect(ruleText(rule("10", "20", { protocol: "udp", ports: "53", hostSrc: "5" }))).toBe(".5 to all udp 53")
})
