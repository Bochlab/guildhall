import { expect, test } from "vitest"
import { describe } from "./Design"
import { nameFor } from "./upload"
import { values } from "./yaml"

const configs = import.meta.glob<string>("../../../../../starter/blueprints/*/range-config.yml", { query: "?raw", import: "default", eager: true, exhaustive: true })
// What the starter designs do not have: a named router, rules of each kind, windows settings, half a VM.
const OWN = `ludus:
  - {vm_name: "{{ range_id }}-a", hostname: a, template: custom, vlan: 10, ip_last_octet: 5, ram_gb: 1.5, cpus: 1, windows: {sysprep: true}}
  - {vm_name: b, linux: true}
router: {vm_name: "{{ range_id }}-gw", hostname: gw, ram_gb: 4}
network:
  inter_vlan_default: REJECT
  external_default: REJECT
  wireguard_vlan_default: ACCEPT
  always_blocked_networks: [192.168.0.0/16, 172.16.0.0/12]
  rules:
    - {name: web, vlan_src: 10, vlan_dst: public, protocol: tcp, ports: "80:443", action: ACCEPT}
    - {name: one, vlan_src: 10, vlan_dst: 20, protocol: tcp, ports: 22, action: DROP}
    - {name: single, vlan_src: 10, ip_last_octet_src: 5, vlan_dst: 20, ip_last_octet_dst: 10-20, protocol: udp, ports: 53, action: ACCEPT}
`

test("the map beside the form shows what the server reads in a range config", () => {
  const made = [...Object.keys(configs).sort().map((f) => configs[f]), OWN].map((yaml) => ({ yaml, ...describe(values(yaml).data, "{{ range_id }}-a") }))
  expect(made).toHaveLength(3)
  // yaml_edit_test.go compares these with the server's own reading.
  return expect(JSON.stringify(made, null, 1) + "\n").toMatchFileSnapshot("./map.made.json")
})

test("an uploaded file gets a free name that every system takes", () => {
  const taken = new Set(["images/the-map.png"])
  expect(nameFor("The Map.PNG", "images/", taken)).toBe("images/the-map-2.png")
  expect(nameFor("Übersicht (1).png", "images/", taken)).toBe("images/ubersicht-1.png")
  expect(nameFor("图.png", "images/", taken)).toBe("images/file.png")
  expect(nameFor("../../x.png", "images/", taken)).toBe("images/x.png")
})
