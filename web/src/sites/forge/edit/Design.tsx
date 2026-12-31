import { Link } from "react-router"
import { useMe } from "@/shared/me"
import { NetworkRound } from "./NetworkRound"
import { useQuery } from "@tanstack/react-query"
import { ChevronLeft, ChevronRight, Trash2 } from "lucide-react"
import { Fragment, type ReactNode, startTransition, useContext, useMemo, useRef, useState } from "react"
import { api, bytes } from "@/api/client"
import type { Blueprint, Dependency, FileChange, Forge, LibraryItem, LudusTemplate, ProjectDetail, VM } from "@/api/types"
import { Button, Input, Label, Note, ReadState } from "@/components/ui"
import { plural } from "@/lib/course"
import { fileUrl, textOf } from "@/lib/forge"
import { shortHost } from "@/lib/theme"
import { NetworkMap } from "@/shared/NetworkMap"
import { FormField } from "@/shared/Form"
import { FormWindow } from "@/components/Window"
import { Panel } from "../Panel"
import { CodeArea, type RangeText } from "./code"
import { Editing, ItemActions, keyFrom, Lines, NumberField, SelectField, Small, TextField, Undo, useIds, useRemove, useYaml, type With, type Yaml } from "./fields"
import { base64, Banner } from "./upload"
import type { Schema } from "./schema"
import { rootOf, type Work } from "./work"
import { addItem, BY_HAND, linesAt, number, type Path, removeItem, setAt, values } from "./yaml"

// The forms of a Range design: its VMs, its network, and its settings, with the map and the range config beside them.

type Row = Record<string, unknown>
const row = (v: unknown): Row => (v && typeof v === "object" && !Array.isArray(v) ? v as Row : {})
const rows = (v: unknown) => (Array.isArray(v) ? v as unknown[] : [])
const text = (v: unknown) => (typeof v === "string" ? v : "")
const num = (v: unknown) => number(text(v)) ?? 0
/** A number or a word, as the server writes it. */
const word = (v: unknown) => String(number(text(v)) ?? text(v))
export const shortName = (hostname: string) => shortHost(hostname)
const PREFIX = /^\{\{\s*range_id\s*\}\}-/
const commando = "commando-vm-template"
const windowsLike = (template: string) => template.startsWith("win")
const windowsDefault = (template: string) => template === commando || windowsLike(template)

/** What a range config makes, as the server reads it: its VMs, the router first, and its network. The map follows what is
 * typed, which the server has not seen, so the browser reads it too; yaml_edit_test.go holds both readings together. */
export function describe(config: unknown, workstation = ""): { vms: VM[]; network: Blueprint["network"] } {
  const c = row(config), r = row(c.router), net = row(c.network)
  const vm = (v: Row): VM => ({
    name: text(v.vm_name), hostname: text(v.hostname), template: text(v.template), vlan: num(v.vlan), ipLastOctet: num(v.ip_last_octet), ramGB: num(v.ram_gb), cpus: num(v.cpus),
    workstation: !!workstation && text(v.vm_name) === workstation, windows: (v.windows !== undefined && v.windows !== null) || windowsLike(text(v.template)),
    ...(text(row(v.domain).fqdn) && { domain: text(row(v.domain).fqdn) }), ...(text(row(v.domain).role) && { domainRole: text(row(v.domain).role) }),
  } as VM)
  const router = { ...vm(r), name: text(r.vm_name) || "router", hostname: text(r.hostname) || "router", template: text(r.template) || "debian-13-x64-server-template", ramGB: num(r.ram_gb) || 2, cpus: num(r.cpus) || 2, vlan: 0, ipLastOctet: 0, workstation: false, windows: false, router: true } as VM
  return {
    vms: [router, ...rows(c.ludus).map((v) => vm(row(v)))],
    network: {
      interVlanDefault: text(net.inter_vlan_default) || "ACCEPT", externalDefault: text(net.external_default) || "ACCEPT", wireguardDefault: text(net.wireguard_vlan_default) || "REJECT",
      rules: rows(net.rules).map(row).map((x) => ({
        name: text(x.name), vlanSrc: word(x.vlan_src), vlanDst: word(x.vlan_dst), ...(text(x.ip_last_octet_src) && { hostSrc: word(x.ip_last_octet_src) }), ...(text(x.ip_last_octet_dst) && { hostDst: word(x.ip_last_octet_dst) }),
        protocol: text(x.protocol), ports: word(x.ports), action: text(x.action),
      })),
      blocked: rows(net.always_blocked_networks).map(text),
    },
  }
}

/** The VMs of the newest draft of a Range design. */
export async function designOf(d: ProjectDetail) {
  const read = async (name: string) => row(values(await bytes(fileUrl(d.project.id, d.project.revision, rootOf(d) + name)).then(textOf).catch(() => "") ?? "").data)
  const config = text((await read("blueprint.yml")).config) || "range-config.yml"
  return describe(await read(config)).vms
}

export type Design = ReturnType<typeof useDesign>

/** The files of a Range design, each as a form changes it. */
export function useDesign(w: Work) {
  const root = rootOf(w.d)
  const main = useYaml(root + "blueprint.yml")
  const config = useYaml(root + (text(main.get(["config"])) || "range-config.yml"))
  const own = useYaml(root + "guildhall.yml"), needs = useYaml(root + "requirements.yml")
  // While the YAML is being typed it may say nothing for a moment: the outline and the map keep what it said last.
  const last = useRef<unknown>(undefined)
  if (config.data) last.current = config.data
  const station = text(own.get(["workstation", "vm"]))
  return { w, root, main, config, own, needs, station, vms: rows(row(last.current).ludus), map: describe(last.current, station) }
}

/** A part of a Range design with its map. The range config opens beside both over half of the page, and over all of it
 * where there is no room for two. Form, map and text follow each other's changes. */
export function DesignFrame({ x, at, open, setOpen, outline, children }: { x: Design; at: Path; open: boolean; setOpen: (open: boolean) => void; outline: ReactNode; children: ReactNode }) {
  const { go, focus } = useContext(Editing)
  const y = x.config, fixed = x.w.linked || !y.data
  const templates = useTemplates(x.w)
  const schema = useQuery({ queryKey: ["forge", "config-schema"], queryFn: () => api<Schema | null>("/api/forge/config-schema"), enabled: open, staleTime: Infinity, retry: false })
  const range = useMemo((): RangeText => ({ schema: schema.data ?? undefined, templates: templates.map((t) => ({ word: t.name, says: t.says })) }), [schema.data, templates])
  const move = (i: number, vlan: number) => y.run((s) => {
    const others = x.vms.map(row).filter((v, k) => k !== i && num(v.vlan) === vlan).map((v) => num(v.ip_last_octet)), had = num(row(x.vms[i]).ip_last_octet)
    s = setAt(s, ["ludus", i, "vlan"], vlan)
    return others.includes(had) ? setAt(s, ["ludus", i, "ip_last_octet"], freeOctet(others)) : s
  }, ["ludus", i])
  const net = (id: string) => (/^\d+$/.test(id) ? Number(id) : id)
  const join = (from: string, to: string) => {
    if (from === "0" || to === "0") return // these VMs have no VLAN yet
    const rules = rows(y.get(["network", "rules"])).length, { externalDefault, wireguardDefault, interVlanDefault } = x.map.network
    // The rule turns around what holds without it. People on the VPN always reach the VMs.
    const open = (to === "public" ? externalDefault : to === "wireguard" ? wireguardDefault : from === "wireguard" ? "ACCEPT" : interVlanDefault) === "ACCEPT"
    if (!addRule(y, { name: (open ? "Stop " : "Let through ") + from + " to " + to, vlan_src: net(from), vlan_dst: net(to), protocol: "all", ports: "all", action: open ? "REJECT" : "ACCEPT" })) return
    go({ at: "network" })
    focus("network/rules/" + rules)
  }
  return (
    <div className="design" data-open={open || undefined}>
      <div className="design-parts">
        {outline}
        <section className="panel min-w-0 [&_h3]:mt-0" aria-label="Map" data-map>
          <NetworkMap vms={x.map.vms} network={x.map.network} roles={x.vms.map((v) => rows(row(v).roles).map((r) => text(r) || text(row(r).name)))} edit={{ here: at[0] === "ludus" ? Number(at[1]) : -1, pick: (i) => go({ at: "ludus/" + i }), rule: (i) => { go({ at: "network" }); focus("network/rules/" + i) }, ...(fixed ? {} : { move, join }) }} />
        </section>
        <div className="design-form min-w-0">
          {y.error ? <Panel id="item-title" title="Form"><Note tone="info">The form waits until the YAML can be read.{!open && <Button variant="normal" size="sm" className="mt-1.5 block" onClick={() => setOpen(true)}>Open the YAML</Button>}</Note></Panel> : children}
        </div>
      </div>
      <aside className="design-yaml">
        <button type="button" className="design-arrow" aria-expanded={open} aria-controls={open ? "design-yaml" : undefined} onClick={() => setOpen(!open)}>
          {open ? <ChevronRight aria-hidden /> : <ChevronLeft aria-hidden />}<span>{open ? "Close YAML" : "YAML"}</span>
        </button>
        {open && (
          <Panel id="yaml-title" title="Range config">
            <div id="design-yaml">
              {y.error && <Note tone="warn" role="status" className="mb-2.5"><b>{y.line ? "Line " + y.line + " cannot be read yet." : "This cannot be read yet."}</b> The map shows how it was before, and what you typed stays here.</Note>}
              <CodeArea label={y.file} value={y.text!} set={x.w.linked ? undefined : (v) => x.w.set(y.file, v)} show={{ spot: at.join("/"), lines: at.length && y.data ? linesAt(y.text!, at) : undefined }} range={range} className="design-code" />
            </div>
          </Panel>
        )}
      </aside>
    </div>
  )
}

/** Adds a rule, with the list or the network it goes into where there is none yet. */
const addRule = (y: Yaml, rule: Record<string, string | number>) => (y.get(["network"]) ? y.run((s) => addItem(s, ["network", "rules"], rule), ["network", "rules"]) : y.set(["network"], { rules: [rule] }))
const freeOctet = (used: number[]) => Array.from({ length: 243 }, (_, i) => i + 11).find((o) => !used.includes(o)) ?? 11

/** The templates a VM may use: what Ludus has or a release brought, and the project's own. */
function useTemplates(w: Work) {
  const own = w.d.files.filter((f) => /^templates\/.*\.pkr\.hcl$/.test(f.path))
  const all = useQuery({ queryKey: ["forge", "templates"], queryFn: () => api<{ templates: LudusTemplate[] }>("/api/forge/templates") })
  const mine = useQuery({
    queryKey: ["forge-file", "templates", w.d.project.id, own.map((f) => f.sha256).join()], enabled: own.length > 0, staleTime: Infinity,
    queryFn: () => Promise.all(own.map(async (f) => {
      const s = textOf(await bytes(fileUrl(w.d.project.id, w.d.project.revision, f.path))) ?? ""
      return (/variable\s+"vm_name"\s*\{[^}]*?default\s*=\s*"([^"]+)"/.exec(s) ?? /^\s*vm_name\s*=\s*"([^"$]+)"/m.exec(s))?.[1] ?? ""
    })),
  })
  return useMemo(() => {
    const there = all.data?.templates ?? [], names = there.map((t) => t.name)
    return [
      ...there.map((t) => ({ ...t, says: t.built ? "" : "not built yet" })),
      ...(mine.data ?? []).filter((n) => n && !names.includes(n)).map((name) => ({ name, windows: windowsDefault(name), says: "this project's own: an Admin approves it" })),
    ].sort((a, b) => a.name.localeCompare(b.name))
  }, [all.data, mine.data])
}
type Templates = ReturnType<typeof useTemplates>
const labelled = (all: Templates) => all.map((t): [string, string] => [t.name, t.name + (t.says && " (" + t.says + ")")])
/** Whether a template is of Windows: as Ludus says, or else by its name. */
const isWindows = (all: Templates, name: string) => all.find((t) => t.name === name)?.windows ?? windowsDefault(name)

export function NewVM({ x, onClose }: { x: Design; onClose: () => void }) {
  const { go } = useContext(Editing)
  const templates = useTemplates(x.w)
  const n = rows(x.config.get(["ludus"])).length
  const add = ({ name, template, vlan }: Record<string, string>) => startTransition(() => {
    const taken = x.vms.map((v) => shortName(text(row(v).vm_name)))
    const vm = "{{ range_id }}-" + keyFrom(name, taken, "vm")
    const used = x.vms.map(row).filter((v) => num(v.vlan) === Number(vlan)).map((v) => num(v.ip_last_octet))
    const done = x.config.run((s) => addItem(s, ["ludus"], { vm_name: vm, hostname: vm, template, vlan: Number(vlan), ip_last_octet: freeOctet(used), ram_gb: 4, cpus: 2, ...(isWindows(templates, template) ? { windows: { sysprep: false } } : { linux: true }) }), ["ludus"])
    onClose()
    if (done) go({ at: "ludus/" + n })
  })
  return (
    <FormWindow title="Add a VM" line="You can change all of it afterwards." action="Add it" error={null} onCancel={onClose} onSubmit={add}>
      <FormField name="name" label="Name" autoComplete="off" hint="Such as web-server." />
      <Label htmlFor="template" className="mt-3.5 mb-1.5 text-small font-semibold">Template</Label>
      <select id="template" name="template" required className="input"><option value="">Choose</option>{labelled(templates).map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select>
      <Label htmlFor="vlan" className="mt-3.5 mb-1.5 text-small font-semibold">Network (VLAN)</Label>
      <Input id="vlan" name="vlan" type="number" min={2} max={255} required defaultValue={num(row(x.vms.at(-1)).vlan) || 10} aria-describedby="vlan-hint" />
      <p id="vlan-hint" className="mt-1 text-small text-muted">VMs with the same number share a network.</p>
    </FormWindow>
  )
}

/** guildhall.yml without the Workstation. What else is in the file stays; null when that is nothing. */
const noStation = (x: Design) => (Object.keys(row(x.own.data)).length > 1 ? setAt(x.own.text!, ["workstation"], undefined) : null)

/** A name as Ludus fills it in: Guildhall gives a Range an ID of six characters. */
const inRange = (name: string) => name.replace(/\{\{\s*range_id\s*\}\}/g, "r00000")
const badHostname = (h: string) => (/^[A-Za-z0-9][A-Za-z0-9.-]{0,62}$/.test(inRange(h)) ? undefined : "Letters, digits, dots and dashes, a letter or digit first, and at most 63 with the Range's ID.")

export function VMView({ x, i, n }: { x: Design; i: number; n: number }) {
  const { w, go } = useContext(Editing)
  const y = x.config, at: Path = ["ludus", i]
  const vm = row(y.get(at)), name = text(vm.vm_name), template = text(vm.template)
  const templates = useTemplates(w)
  if (y.get(at) === BY_HAND) return <Panel id="item-title" title="VM"><Note tone="info">This VM is written by hand, with YAML that no form shows. Change it in the range config.</Note></Panel>
  const windows = vm.windows !== undefined, full = inRange(text(vm.hostname)).length
  const long = (windows || windowsDefault(template)) && full > 15 && full
  // The Workstation is named by the VM's name, and offers its template.
  const rename = (short: string) => {
    const to = (PREFIX.exec(name)?.[0] ?? "") + short.replace(/\s+/g, "-")
    const done = y.run((s) => { const out = setAt(s, [...at, "vm_name"], to); return vm.hostname === vm.vm_name ? setAt(out, [...at, "hostname"], to) : out }, [...at, "vm_name"])
    if (done && x.station && x.station === name) x.own.set(["workstation", "vm"], to)
  }
  const system = (s: string, win: boolean) => (win === windows ? s : win ? setAt(setAt(s, [...at, "windows"], { sysprep: false }), [...at, "linux"], undefined) : setAt(setAt(s, [...at, "linux"], true), [...at, "windows"], undefined))
  const use = (to: string) => {
    const done = y.run((s) => system(setAt(s, [...at, "template"], to), isWindows(templates, to)), [...at, "template"])
    if (!done || !x.station || x.station !== name) return
    const k = rows(x.own.get(["workstation", "allowed"])).indexOf(template)
    x.own.run((s) => { if (x.own.get(["workstation", "default"]) === template) s = setAt(s, ["workstation", "default"], to); return k < 0 ? s : setAt(s, ["workstation", "allowed", k], to) }, ["workstation"])
  }
  // What names it goes with it, or it would mean the next VM of this name or in this network: the rules of a network that
  // is empty without it, and the Workstation.
  const rules = rows(y.get(["network", "rules"])), vlan = num(vm.vlan)
  const idle = x.vms.some((v, k) => k !== i && num(row(v).vlan) === vlan) ? [] : rules.flatMap((r, k) => ([row(r).vlan_src, row(r).vlan_dst].some((v) => num(v) === vlan && text(v)) ? [k] : []))
  const also: With = {
    edit: (s) => idle.toReversed().reduce((s, k) => removeItem(s, ["network", "rules"], k), s),
    files: () => (x.station && x.station === name ? [[x.own.file, x.own.text!, noStation(x)]] : []),
    and: [idle.length > 0 && "the rules of its VLAN " + vlan, x.station && x.station === name && "its place as the Workstation"].filter(Boolean).join(" and "),
  }
  const id = at.join("/")
  return (
    <Panel id="item-title" title="VM">
      <NameField id={id + "/vm_name"} name={name} set={rename} />
      <div className="mt-3.5">
        <Label htmlFor={id + "/template"} className="mb-1.5 text-small font-semibold">Template</Label>
        <select id={id + "/template"} className="input" value={template} onChange={(e) => use(e.target.value)}>
          {!templates.some((t) => t.name === template) && <option value={template}>{template || "Choose"}</option>}
          {labelled(templates).map(([v, l]) => <option key={v} value={v}>{l}</option>)}
        </select>
      </div>
      <div className="grid gap-x-4 sm:grid-cols-2">
        <NumberField y={y} at={[...at, "vlan"]} label="Network (VLAN)" min={2} max={255} hint="VMs with the same number share a network." />
        <NumberField y={y} at={[...at, "ip_last_octet"]} label="Last number of its address" min={1} max={253} hint={"From 1 to 253. Its address is 10.x." + (num(vm.vlan) || "?") + "." + (num(vm.ip_last_octet) || "?") + ", where x is the Range's own number."} />
        <NumberField y={y} at={[...at, "ram_gb"]} label="Memory, in GB" min={1} max={4096} />
        <NumberField y={y} at={[...at, "cpus"]} label="CPUs" min={1} max={512} />
        <div className="mt-3.5">
          <Label htmlFor={id + "/system"} className="mb-1.5 text-small font-semibold">System</Label>
          <select id={id + "/system"} className="input" value={windows ? "windows" : "linux"} aria-describedby={template === commando && !windows ? id + "/system-hint" : undefined} onChange={(e) => y.run((s) => system(s, e.target.value === "windows"), at)}><option value="linux">Linux</option><option value="windows">Windows</option></select>
          {template === commando && !windows && <p id={id + "/system-hint"} role="alert" className="mt-2 text-small text-gold">
            Commando needs Windows. Select Windows here so Ludus can connect to the VM.
          </p>}
        </div>
        <TextField y={y} at={[...at, "hostname"]} label="Hostname" mono bad={badHostname(text(vm.hostname))} hint={long ? `With the Range's ID it has ${long} characters, and Windows keeps the first 15.` : undefined} />
      </div>
      {(windows || vm.domain !== undefined) && <Domain y={y} at={at} on={vm.domain !== undefined} />}
      <Roles x={x} at={[...at, "roles"]} />
      {!w.linked && <ItemActions y={y} list={["ludus"]} i={i} n={n} what="VM" go={go} also={also} />}
    </Panel>
  )
}

function NameField({ id, name, set }: { id: string; name: string; set: (short: string) => void }) {
  const short = name.replace(PREFIX, "")
  return (
    <div>
      <Label htmlFor={id} className="mb-1.5 text-small font-semibold">Name</Label>
      <Input id={id} value={short} autoComplete="off" spellCheck={false} aria-describedby={id + "-hint"} className="font-mono" onChange={(e) => set(e.target.value)} />
      <p id={id + "-hint"} className="mt-1 text-small text-muted">{PREFIX.test(name) ? "Ludus puts the Range's own ID before it. " : ""}Checks name the VM by it: change it there too.</p>
    </div>
  )
}

function Domain({ y, at, on }: { y: Yaml; at: Path; on: boolean }) {
  return (
    <fieldset className="mt-4 min-w-0">
      <legend className="sr-only">Windows domain</legend>
      <label className="flex items-center gap-2 text-small"><input type="checkbox" className="size-4" checked={on} onChange={(e) => y.set([...at, "domain"], e.target.checked ? { fqdn: "ludus.domain", role: "member" } : undefined)} /> Part of a Windows domain</label>
      {on && <div className="grid gap-x-4 sm:grid-cols-2">
        <TextField y={y} at={[...at, "domain", "fqdn"]} label="Domain" mono />
        <SelectField y={y} at={[...at, "domain", "role"]} label="What it is there" options={[["primary-dc", "First domain controller"], ["alt-dc", "Another domain controller"], ["member", "Member"]]} />
      </div>}
    </fieldset>
  )
}

const SCOPE = "ansible/roles/"
/** A role's folder in a list of paths: the one of its name, or the one whose meta/main.yml says that name. */
async function roleFolder(name: string, paths: string[], read: (path: string) => Promise<string>) {
  const dirs = [...new Set(paths.filter((p) => p.startsWith(SCOPE)).map((p) => p.split("/")[2]))]
  if (dirs.includes(name)) return name
  for (const d of dirs) {
    const said = text(row(row(values(await read(SCOPE + d + "/meta/main.yml").catch(() => "")).data).galaxy_info).role_name)
    if (said && (name === said || name.endsWith("." + said))) return d
  }
}

/** The roles of a VM. An Admin can also pin reviewed Galaxy releases from the library. */
function Roles({ x, at }: { x: Design; at: Path }) {
  const { w } = useContext(Editing)
  const me = useMe()
  const pins = useQuery({ queryKey: ["galaxy-pins"], queryFn: () => api<LibraryItem[]>("/api/ludus/galaxy"), enabled: !!me?.isAdmin && !w.linked })
  const library = pins.isSuccess ? pins.data : []
  const live = useQuery({ queryKey: ["blueprints"], queryFn: () => api<Blueprint[]>("/api/blueprints") })
  const [problem, setProblem] = useState(""), [busy, setBusy] = useState(false)
  const removeRole = useRemove(x.config)
  const used = rows(x.config.get(at)).map((r) => text(r) || text(row(r).name))
  const own = [...new Set([...w.d.files.map((f) => f.path), ...Object.keys(w.drafts)].filter((p) => p.startsWith(SCOPE)).map((p) => p.split("/")[2]))]
  const known = new Map<string, { d: Dependency; slug: string }>()
  for (const b of (live.data ?? []).filter((b) => b.status === "approved")) for (const d of b.dependencies ?? []) if (d.kind === "role" && d.installed && (d.origin === "folder" || d.origin === "galaxy")) known.set(d.name, { d, slug: b.slug })
  const pinned = rows(x.needs.get(["roles"])).map((r) => text(row(r).name))
  const roles = library.filter(d => d.kind === "role")
  const collections = rows(x.needs.get(["collections"])).map(row)
  const available = library.filter(d => d.kind === "collection" && !collections.some(c => c.name === d.name))
  const ready = x.needs.gone || typeof x.needs.text === "string"
  const pin = (list: string, name: string, version: string) => {
    if (x.needs.gone) {
      w.set(x.needs.file, list + ":\n  - name: " + JSON.stringify(name) + "\n    version: " + JSON.stringify(version) + "\n")
      return true
    }
    return x.needs.run(s => addItem(s, [list], { name, version }), [list])
  }
  const offered = [...new Set([...own, ...pinned, ...known.keys(), ...roles.map(d => d.name)])].filter((r) => !used.includes(r)).sort()
  const isNew = (r: string) => !known.has(r)
  // A role's variables are named after it. They go with it, and all of them with the last role.
  const vars = [...at.slice(0, -1), "role_vars"], set = Object.keys(row(x.config.get(vars)))
  const remove = (i: number) => {
    const stem = (r: string) => r.split(".").at(-1)! + "_"
    const mine = used.length < 2 ? set : set.filter((v) => used.filter((r) => v.startsWith(stem(r))).sort((a, b) => stem(b).length - stem(a).length)[0] === used[i])
    removeRole(at, i, "the role " + used[i], {
      whole: used.length < 2,
      edit: (s) => (mine.length === set.length && set.length ? setAt(s, vars, undefined) : mine.reduce((s, v) => setAt(s, [...vars, v], undefined), s)),
      and: mine.length ? plural(mine.length, "variable") + " of it" : "",
    })
  }
  const add = async (name: string) => {
    const k = known.get(name)
    setProblem("")
    setBusy(true)
    try {
      if (!own.includes(name) && !pinned.includes(name)) {
        const role = roles.find(d => d.name === name)
        if (role || k?.d.origin === "galaxy") {
          if (!pin("roles", name, role?.version ?? k!.d.version)) return
        } else if (k) await copyRole(w, name, k.slug)
      }
      x.config.run((s) => addItem(s, at, name), at)
    } catch (e) { setProblem((e as Error).message) } finally { setBusy(false) }
  }
  return (
    <fieldset className="mt-4 min-w-0" id={at.join("/")}>
      <legend className="text-small font-semibold">Roles</legend>
      <p className="text-small text-muted">What Ansible sets up on the VM after it is made.</p>
      <ul aria-label="Roles of this VM" className="mt-1.5 grid gap-1">
        {used.map((r, i) => (
          <Fragment key={i}><Undo y={x.config} list={at} i={i} as="li" />
          <li id={[...at, i].join("/")} tabIndex={-1} className="flex items-center gap-2 text-small">
            <span className="min-w-0 flex-1 font-mono text-small [overflow-wrap:anywhere]">{r || "Written by hand"}{r && live.data && isNew(r) && <span className="block font-sans text-gold">New: an Admin has to approve it.</span>}</span>
            {!w.linked && <Button type="button" variant="plain" size="icon-sm" aria-label={"Remove the role " + r} onClick={() => remove(i)}><Trash2 aria-hidden /></Button>}
          </li></Fragment>
        ))}
        <Undo y={x.config} list={at} i={used.length} as="li" />
      </ul>
      {!w.linked && <>
        <h3 className="mt-3 text-small font-semibold">Add configuration</h3>
        <ReadState query={live} what="published roles" />
        {!ready && <ReadState query={x.needs.q} what="design requirements" />}
        {me?.isAdmin && <ReadState query={pins} what="Range Library versions" />}
        {live.isSuccess && !offered.length && <p className="text-small text-muted">No more roles to add from this project or published designs.</p>}
        {me?.isAdmin ? <Link className="text-small font-semibold text-accent hover:underline" to="/admin/library/ansible">Open Ansible in the Range Library</Link>
          : <p className="text-small text-muted">Ask an Admin to review missing roles in the Range Library.</p>}
      </>}
      {!w.linked && offered.length > 0 && (
        <select aria-label="Add a role" className="input mt-1.5" value="" disabled={busy || !ready} onChange={(e) => void add(e.target.value)}>
          <option value="">{busy ? "Adding..." : "Add a role"}</option>
          {offered.map((r) => <option key={r} value={r}>{r}{isNew(r) ? " (new: an Admin approves it)" : ""}</option>)}
        </select>
      )}
      {!w.linked && available.length > 0 && <select aria-label="Add a collection" disabled={!ready} className="input mt-1.5" value="" onChange={e => {
        const d = available.find(x => x.name === e.target.value)
        if (d) pin("collections", d.name, d.version)
      }}>
        <option value="">Add a collection for the design</option>
        {available.map(d => <option key={d.name} value={d.name}>{d.name} {d.version}</option>)}
      </select>}
      {collections.length > 0 && <div className="mt-2 text-small">Collections for the whole design
        {collections.map((c, i) => <p key={i} className="text-muted [overflow-wrap:anywhere]">{text(c.name)} {text(c.version)}</p>)}
      </div>}
      {problem && <Note tone="bad" role="alert" className="mt-2">{problem}</Note>}
    </fieldset>
  )
}

/** Copies a role's folder, unchanged, from the live release of the Range design that brought it: the same bytes are no new code. */
async function copyRole(w: Work, name: string, slug: string) {
  const from = (await api<Forge>("/api/forge")).projects.find((p) => p.kind === "design" && p.slug === slug)
  if (!from) throw new Error("The role " + name + " belongs to the Range design " + slug + ", whose project is gone. Upload its folder instead.")
  const at = "/api/forge/projects/" + from.id
  const revision = (await api<ProjectDetail>(at)).releases.find((r) => r.state === "published")?.revision
  if (!revision) throw new Error("The Range design " + slug + " is no longer live.")
  const paths = (await api<FileChange[]>(at + "/compare?from=0&to=" + revision)).map((f) => f.path)
  const folder = await roleFolder(name, paths, async (p) => textOf(await bytes(fileUrl(from.id, revision, p))) ?? "")
  if (!folder) throw new Error("The role " + name + " is not in the project of " + slug + ".")
  const files = await Promise.all(paths.filter((p) => p.startsWith(SCOPE + folder + "/")).map(async (p) => [p, await base64(new Blob([await bytes(fileUrl(from.id, revision, p))]))] as const))
  await w.add.mutateAsync({ note: "Added the role " + name + " of " + slug, make: () => Object.fromEntries(files) })
}

const ACTIONS: [string, string][] = [["ACCEPT", "Let through"], ["REJECT", "Refuse"], ["DROP", "Drop silently"]]

export function NetworkView({ x }: { x: Design }) {
  const { w, focus } = useContext(Editing)
  const y = x.config, at: Path = ["network", "rules"], rules = rows(y.get(at)), ids = useIds(rules.map((r) => text(row(r).name)))
  const base = (v: string) => (y.get(["network"]) ? y.set(["network", "inter_vlan_default"], v) : y.set(["network"], { inter_vlan_default: v }))
  const vlans = [...new Set(x.vms.map((v) => num(row(v).vlan)))].filter(Boolean).sort((a, b) => a - b)
  const empty = (r: Row) => [r.vlan_src, r.vlan_dst].map((v) => number(text(v))).filter((v) => v !== undefined && !vlans.includes(v))
  const fresh = { name: "Rule " + (rules.length + 1), vlan_src: vlans[0] ?? "all", vlan_dst: vlans[1] ?? "all", protocol: "all", ports: "all", action: "ACCEPT" }
  return (
    <Panel id="item-title" title="Network">
      <Label htmlFor="network/inter_vlan_default" className="mb-1.5 text-small font-semibold">Between VLANs, unless a rule says otherwise</Label>
      <select id="network/inter_vlan_default" className="input" value={text(y.get(["network", "inter_vlan_default"])) || "ACCEPT"} onChange={(e) => base(e.target.value)}>{ACTIONS.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select>
      <h3 className="mt-4 mb-2 text-small font-semibold">Rules</h3>
      <ol aria-label="Rules" className="grid gap-3">
        {rules.map((r, i) => (
          <Fragment key={ids[i]}><Undo y={y} list={at} i={i} as="li" />
          <li id={[...at, i].join("/")} tabIndex={-1} className="min-w-0 rounded-md border border-line bg-control p-3">
            <div className="flex items-center gap-2"><b className="flex-1 text-body">Rule {i + 1}</b><Small y={y} list={at} i={i} n={rules.length} name={"rule " + (i + 1)} /></div>
            <TextField y={y} at={[...at, i, "name"]} label="Name" className="mt-2!" />
            <div className="grid gap-x-4 sm:grid-cols-2">
              <TextField y={y} at={[...at, i, "vlan_src"]} label="From VLAN" number />
              <TextField y={y} at={[...at, i, "vlan_dst"]} label="To VLAN" number />
              <SelectField y={y} at={[...at, i, "protocol"]} label="Protocol" options={["all", "tcp", "udp", "icmp"].map((p) => [p, p])} />
              <TextField y={y} at={[...at, i, "ports"]} label="Ports" number hint="One, a range such as 80:90, or all." />
            </div>
            {empty(row(r)).length > 0 && <p className="mt-2 text-small text-gold">No VM is in VLAN {empty(row(r)).join(" or ")}.</p>}
            <SelectField y={y} at={[...at, i, "action"]} label="What happens" options={ACTIONS} />
          </li></Fragment>
        ))}
        <Undo y={y} list={at} i={rules.length} as="li" />
      </ol>
      {!w.linked && <Button variant="normal" size="sm" className="mt-3" onClick={() => { if (addRule(y, fresh)) focus([...at, rules.length].join("/")) }}>Add a rule</Button>}
      {!w.linked && <NetworkRound y={y} />}
    </Panel>
  )
}

export function DesignSettings({ x }: { x: Design }) {
  const { w } = useContext(Editing)
  const templates = labelled(useTemplates(w))
  const banner = x.root + "banner.png"
  const vm = x.vms.map(row).find((v) => text(v.vm_name) === x.station)
  const choose = (name: string) => {
    if (!name) return Object.keys(row(x.own.data)).length > 1 ? x.own.run(() => noStation(x)!) : w.set(x.own.file, null)
    const template = text(x.vms.map(row).find((v) => text(v.vm_name) === name)?.template)
    if (x.own.gone) return w.set(x.own.file, "workstation:\n  vm: " + JSON.stringify(name) + "\n  default: " + JSON.stringify(template) + "\n  allowed:\n    - " + JSON.stringify(template) + "\n")
    if (!x.own.get(["workstation"])) return x.own.set(["workstation"], { vm: name, default: template, allowed: [template] })
    x.own.run((s) => {
      s = setAt(setAt(s, ["workstation", "vm"], name), ["workstation", "default"], template)
      return rows(x.own.get(["workstation", "allowed"])).includes(template) ? s : addItem(s, ["workstation", "allowed"], template)
    }, ["workstation"])
  }
  return (
    <Panel id="item-title" title="Range design settings">
      <TextField y={x.main} at={["name"]} label="Name" max={200} className="mt-0!" />
      <TextField y={x.main} at={["description"]} label="Description" rows={3} hint="What the Range is for." />
      <TextField y={x.main} at={["version"]} label="Version" hint="Raise it with each change, such as 1.1.0." />
      <Lines y={x.main} at={["tags"]} label="Tag" add="Add a tag" max={20} />
      <div className="mt-4 border-t border-line pt-3">
        <Label htmlFor="workstation/vm" className="mb-1.5 text-small font-semibold">Workstation: the VM learners work from in the browser</Label>
        <select id="workstation/vm" className="input" value={x.station} onChange={(e) => choose(e.target.value)}>
          <option value="">None: the Range is reached over WireGuard only</option>
          {x.vms.map(row).map((v, i) => <option key={i} value={text(v.vm_name)}>{shortName(text(v.vm_name))}</option>)}
          {x.station && !vm && <option value={x.station}>{x.station} (not a VM here)</option>}
        </select>
        {vm && vm.windows === undefined && !rows(vm.roles).some((r) => (text(r) || text(row(r).name)).includes("guildhall_xrdp")) && <Note tone="info" className="mt-2">A Linux desktop needs the role guildhall_xrdp for remote desktop. Add it on the VM: Check holds the release back until then.</Note>}
        {x.station && <>
          <SelectField y={x.own} at={["workstation", "default"]} label="Its template, unless they choose another" options={templates} />
          <Lines y={x.own} at={["workstation", "allowed"]} label="Template they may choose" add="Add a template" max={20} options={templates} />
        </>}
      </div>
      <Banner w={w} path={banner} url={w.d.files.some((f) => f.path === banner) ? fileUrl(w.d.project.id, w.d.project.revision, banner) : undefined} />
    </Panel>
  )
}
