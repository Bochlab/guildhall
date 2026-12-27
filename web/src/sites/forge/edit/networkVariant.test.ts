import { expect, test } from "vitest"
import { networkVariant } from "./networkVariant"
import { values } from "./yaml"

const configs = import.meta.glob<string>("../../../../../blueprints/*/range-config.yml", { query: "?raw", import: "default", eager: true })
const config = (slug: string) => configs["../../../../../blueprints/" + slug + "/range-config.yml"]
const plan = (slug: string, round = 26) => networkVariant(config(slug), round)

test.each(["quay-mini", "minilab", "goad-light", "goad-forest", "goad-ws01", "goad-lx01"])("a round gives %s a repeatable, distinct address plan", (slug) => {
  const result = plan(slug)
  expect(result).toEqual(plan(slug))
  expect(result.text).not.toEqual(plan(slug, 27).text)
  expect(new Set(result.hosts.map((v) => v.to)).size).toBe(result.hosts.length)
  expect(result.hosts.every((v) => v.from !== v.to)).toBe(true)
  expect(result.text).toContain("external_default: REJECT")
  expect(result.text).toContain("inter_vlan_default: REJECT")
  expect(result.text).toContain(config(slug).split("\n")[0])
  expect(values(result.text).error).toBeUndefined()
})

test("the joined member, child and both forest roots still refer to the same machines", () => {
  const { hosts, text, references } = plan("goad-forest")
  expect(references).toBe(6)
  const after = (values(text).data as { ludus: { role_vars: Record<string, string> }[] }).ludus
  const address = (i: number) => "10.{{ range_second_octet }}." + hosts[i].to
  expect(after[0].role_vars.ludus_dns_forward_server).toBe(address(3))
  expect(after[0].role_vars.ludus_trust_partner_dc_ip).toBe(address(3))
  expect(after[1].role_vars.ludus_parent_dc_ip).toBe(address(0))
  expect(after[2].role_vars.ludus_child_dc_ip).toBe(address(1))
  expect(after[3].role_vars.ludus_dns_forward_server).toBe(address(0))
  expect(after[3].role_vars.ludus_trust_partner_dc_ip).toBe(address(0))
  expect(text).toContain("ludus_enable_sid_history: false")
})

test("a variant refuses rules, ambiguous addressing and hidden references", () => {
  const base = config("goad-light")
  for (const text of [
    base.replace("network:", "network:\n  rules: [{action: DROP}]"),
    base.replace("external_default: REJECT", "external_default: ACCEPT"),
    base.replace("ip_last_octet: 11", "ip_last_octet: 10"),
    base.replace("vlan: 10", "vlan: 20"),
    base.replace("ip_last_octet: 10", "ip_last_octet: 0"),
    base.replace("10.{{ range_second_octet }}.10.10", "10.{{ range_second_octet }}.10.88"),
    base.replace("ludus_child_dc_hostname: winterfell", "custom: 192.0.2.12"),
    base.replace("hostname: kingslanding", "hostname: &name kingslanding"),
    base.replace("hostname: kingslanding", "hostname: kingslanding\n    other: '{{ range_second_octet }}'"),
  ]) expect(() => networkVariant(text, 103)).toThrow()
  for (const n of [NaN, -1, 1.1, 1000000]) expect(() => networkVariant(base, n)).toThrow()
})

test("overrides and out-of-band DNS need their own review", () => {
  const base = config("minilab")
  for (const option of ["unmanaged: true", "force_ip: true", "dns_rewrites: []", "primary_dns_server: ns.example.org", "secondary_dns_server: ns.example.org"]) {
    expect(() => networkVariant(base.replace("hostname: dc", "hostname: dc\n    " + option), 8)).toThrow()
  }
})

test("the editor preserves comments and flow style when addresses change length", () => {
  const before = "\ufeffnetwork: {inter_vlan_default: REJECT, external_default: REJECT}\r\nludus: [{vm_name: desk, hostname: desk, vlan: 7, ip_last_octet: 1}] # seat\r\n"
  const plan = networkVariant(before, 999999)
  const [vlan, last] = plan.hosts[0].to.split(".")
  expect(plan.text).toBe(before.replace("vlan: 7", "vlan: " + vlan).replace("octet: 1", "octet: " + last))
})
