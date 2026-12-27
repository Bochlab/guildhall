import { BY_HAND, CannotWrite, type Path, replaceScalars, values } from "./yaml"

const fail = (why: string): never => { throw new CannotWrite(why) }
const map = (x: unknown) => x && typeof x === "object" && !Array.isArray(x) ? x as Record<string, unknown> : fail("Use a plain YAML mapping.")
const address = /range_second_octet|\d{1,3}(?:\.\d{1,3}){3}/
const peers = ["ludus_parent_dc_ip", "ludus_child_dc_ip", "ludus_trust_partner_dc_ip", "ludus_dns_forward_server"]

/** Produce a reproducible draft for one Arena round. Only addresses vary. */
export function networkVariant(text: string, round: number) {
  if (!Number.isInteger(round) || round < 0 || round > 999999) fail("Choose a round number from 0 to 999999.")
  const { data, error } = values(text)
  if (error) fail(error)
  const config = map(data), network = map(config.network)
  if (Object.keys(config).some((key) => key !== "network" && key !== "ludus") ||
    Object.keys(network).length !== 2 || network.inter_vlan_default !== "REJECT" || network.external_default !== "REJECT") {
    fail("Use an isolated design with just the two REJECT defaults and no router overrides or rules.")
  }
  const vms = Array.isArray(config.ludus) ? config.ludus.map(map) : []
  const vlan = vms[0]?.vlan
  if (typeof vlan !== "string" || !/^[1-9]\d{0,2}$/.test(vlan) || +vlan < 2 || +vlan > 255 || vms.length > 253) {
    fail("Use one VLAN with explicit addresses for each VM.")
  }
  // A seeded shuffle for repeatable exercises. The round number is public.
  let state = round + 1
  // Mix adjacent round numbers before choosing the subnet.
  state = Math.imul(state ^ (state >>> 16), 0x45d9f3b) >>> 0
  function draw(pool: number[]) {
    state = (Math.imul(1664525, state) + 1013904223) >>> 0
    return pool.splice(Math.floor(state / 4294967296 * pool.length), 1)[0]
  }
  const next = draw(Array.from({ length: 253 }, (_, i) => i + 2).filter((v) => v !== Number(vlan)))
  const pool = Array.from({ length: 253 }, (_, i) => i + 1)
  const edits: { path: Path; value: number | string }[] = []
  const hosts = vms.map((vm, i) => {
    if (["unmanaged", "force_ip", "dns_rewrites", "primary_dns_server", "secondary_dns_server"].some((key) => Object.hasOwn(vm, key))) {
      return fail("Review unmanaged guests and explicit address or DNS overrides by hand.")
    }
    const last = vm.ip_last_octet, name = vm.hostname
    if (typeof name !== "string" || !name.trim() || typeof vm.vm_name !== "string" || !vm.vm_name.trim() ||
        vm.vlan !== vlan || typeof last !== "string" || !/^[1-9]\d{0,2}$/.test(last) || +last > 253) {
      return fail("Give each VM a name, a hostname and a last octet from 1 to 253 on the same VLAN.")
    }
    const octet = draw(pool)
    edits.push({ path: ["ludus", i, "vlan"], value: next }, { path: ["ludus", i, "ip_last_octet"], value: octet })
    return { name, from: vlan + "." + last, to: next + "." + octet }
  })
  const targets = new Map(hosts.map((host) => [host.from, host.to]))
  if (targets.size !== hosts.length || new Set(hosts.map((h) => h.name.toLowerCase())).size !== hosts.length ||
      new Set(vms.map((vm) => String(vm.vm_name).toLowerCase())).size !== hosts.length) fail("Use unique VM names, hostnames and addresses.")
  let references = 0
  function visit(value: unknown, path: Path) {
    if (value === BY_HAND) fail("Edit anchors, tags and aliases by hand.")
    if (value && typeof value === "object") {
      for (const [k, child] of Object.entries(value)) {
        if (address.test(k)) fail("An address in a YAML key needs manual review.")
        visit(child, [...path, Array.isArray(value) ? Number(k) : k])
      }
    }
    if (typeof value !== "string" || !address.test(value)) return
    const match = /^(10\.\{\{\s*range_second_octet\s*\}\}\.)(\d+\.\d+)$/.exec(value)
    const to = match && targets.get(match[2])
    if (!match || !to || path.length !== 4 || path[0] !== "ludus" || path[2] !== "role_vars" || !peers.includes(String(path[3]))) {
      return fail("An address reference needs manual review. Only named directory peers in role_vars can move automatically.")
    }
    edits.push({ path, value: match[1] + to })
    references++
  }
  visit(config, [])
  return { text: replaceScalars(text, edits), hosts, references }
}
