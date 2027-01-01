import { useQuery } from "@tanstack/react-query"
import { AppWindow, ArrowRight, CircleCheck, Hammer, type LucideIcon, Package, RefreshCw, Router, ScrollText, Server, Terminal, TriangleAlert, X } from "lucide-react"
import { useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Dependency, LibraryItem, LibraryOffer, LibraryOffers, RangeLibrary } from "@/api/types"
import { StatusBadge } from "@/components/more"
import { Badge, Bar, Button, EmptyState, Note, PageHeader, ReadState } from "@/components/ui"
import { day, isoDay, minute } from "@/lib/format"
import { bySlug, oneEach } from "@/lib/versions"
import { Cell, found, Listing, NoCell, PAGE, Table } from "@/shared/Listing"
import { CARDS } from "@/shared/Art"
import { useKept } from "@/shared/place"
import { Window } from "@/components/Window"
import { AddTemplate } from "./AddTemplate"
import { Galaxy } from "./Galaxy"
import { Action, Revision } from "./Content"
import { useLibrary } from "./useLibrary"

const link = "font-semibold text-accent hover:underline"
type Item = { kind: string; name: string; copies: LibraryItem[]; sources: LibraryOffer[]; versions: Dependency[] }
const key = (x: { kind: string; name: string }) => x.kind + " " + x.name

// A name is a way to group observations. Only Guildhall records have an approval or an install action.
function inventory(data: RangeLibrary, offers: LibraryOffer[], images: boolean) {
  const rows = new Map<string, Item>()
  function row(x: { kind: string; name: string }) {
    const id = key(x)
    if (!rows.has(id)) rows.set(id, { name: x.name, kind: x.kind, copies: [], sources: [], versions: [] })
    return rows.get(id)!
  }
  for (const x of data.items) row(x).copies.push(x)
  for (const x of offers) row(x).sources.push(x)
  for (const e of oneEach(data.dependencies, key)) row(e.shown).versions = [e.shown, ...e.versions.filter(v => v !== e.shown)]
  return [...rows.values()].filter(x => (x.kind === "template") === images).sort((a, b) => a.name.localeCompare(b.name))
}

/** What somebody wants to know first of a thing in the library. The order is that of the list: what needs a hand, what is
 * at work, what can be used, and what could be added. */
const STATES = {
  look: ["Needs a look", "bad"], review: ["Waits for review", "warn"], missing: ["Not built", "warn"], building: ["Building", "warn"], built: ["Built", "ok"], installed: ["Installed", "ok"], source: ["In a Source", "info"], none: ["Not on Ludus", "dim"],
} as const
type State = keyof typeof STATES

const current = (x: Item) => x.versions.find((d) => d.status === "approved" && !d.historical)
function stateOf(x: Item): State {
  const has = (build: string) => x.copies.some((c) => c.build === build)
  if (current(x)?.drift) return "look"
  if (!x.copies.length && x.versions.some((d) => d.status === "candidate" && !d.historical)) return "review"
  if (x.kind !== "template") return x.copies.length ? "installed" : x.versions.length || !x.sources.length ? "none" : "source"
  return has("building") ? "building" : has("built") ? "built" : x.copies.length ? "missing" : x.versions.length || !x.sources.length ? "none" : "source"
}
const order = Object.keys(STATES)

/** A sign for what it is: a collection, a role, or the system a template builds. */
function signOf({ kind, name }: Item): LucideIcon {
  if (kind === "collection") return Package
  if (kind === "role") return ScrollText
  return /win|commando/i.test(name) ? AppWindow : /kali|parrot|remnux/i.test(name) ? Terminal : /router|pfsense|opnsense|firewall/i.test(name) ? Router : Server
}

export function Images() {
  return <Inventory images />
}

export function Ansible() {
  return <Inventory images={false} />
}

function Inventory({ images }: { images: boolean }) {
  const list = useLibrary()
  const sources = useQuery({
    queryKey: ["library-offers"], queryFn: () => api<LibraryOffers>("/api/ludus/library/offers"), staleTime: 60_000, retry: false,
  })
  const [params] = useSearchParams()
  const [search, setSearch] = useKept("search", params.get("q") ?? "")
  const [filter, setFilter] = useKept("filter", "")
  const [max, setMax] = useKept("max", PAGE)
  const [open, setOpen] = useState<number>()
  const [picked, setPicked] = useKept("picked", "")
  const [over, setOver] = useState(false) // on a narrow window the details open over the list
  const [approved, setApproved] = useState("")
  const version = list.data?.dependencies.find(d => d.id === open)
  const rows = list.data ? inventory(list.data, sources.data?.offers ?? [], images).map(x => ({ ...x, state: stateOf(x) }))
    .sort((a, b) => order.indexOf(a.state) - order.indexOf(b.state) || a.name.localeCompare(b.name)) : []
  const is = (x: (typeof rows)[number], f: string) => !f || f === x.state || f === x.kind
  const results = rows.filter(x => found(search, [x.name, x.kind, ...x.copies.map(c => c.version), ...x.sources.map(s => s.source), ...x.versions.flatMap(v => [v.version, ...v.usedBy.map(b => b.name)])]) && is(x, filter))
  const what = images ? "templates" : "roles and collections"
  const chips: [string, string][] = [["", "All"], ...(images ? [] : [["role", "Roles"], ["collection", "Collections"]] as [string, string][]), ...Object.entries(STATES).map(([k, [word]]): [string, string] => [k, word])]
  const item = rows.find(x => key(x) === picked)
  const pick = (x: Item) => { setPicked(key(x)); setOver(!window.matchMedia("(min-width: 80rem)").matches) }
  const details = item && <Details item={item} current={list.isSuccess} onOpen={id => { setOver(false); setOpen(id) }} onAway={() => setOver(false)} />
  return <>
    <PageHeader title={images ? "Images and templates" : "Ansible"} line={images
      ? "A template is the starting point for a VM. Choose a built image to start a Range design, then test it in the Forge."
      : "Roles configure a VM. Collections supply roles and plugins. Personal shows the service account’s own copy. It takes precedence over a global copy."}>
      {list.isSuccess && <Button variant="normal" disabled={list.isFetching || sources.isFetching} onClick={() => { list.refetch(); sources.refetch() }}><RefreshCw aria-hidden />Refresh inventory</Button>}
      {images ? <AddTemplate key={params.get("add")} start={params.get("add") === "template"} current={list.isSuccess} onApproved={name => {
        setApproved(name); setSearch(name); setFilter("")
      }} /> : <Galaxy current={list.isSuccess} />}
    </PageHeader>
    {approved && search === approved && rows.some(x => x.name === approved && !x.copies.length) && list.isSuccess && <Note role="status" tone="ok" className="mb-3">
      Saved {approved}. Choose <b>Install on Ludus</b> to upload the files and start the build.
    </Note>}
    <ReadState query={sources} what="Source catalogs" />
    <Listing list={list} what={what} total={rows.length} shown={Math.min(max, results.length)} found={results.length}
      search={search} onSearch={s => { setSearch(s); setMax(PAGE) }} onClear={() => setFilter("")} onMore={() => setMax(max + PAGE)}
      filters={<div role="group" aria-label="Show" className="flex flex-wrap gap-1.5">{chips.map(([k, label]) => {
        const n = rows.filter(x => is(x, k)).length
        return (n > 0 || k === filter) && <button key={k} type="button" className="chip" aria-pressed={filter === k} onClick={() => { setFilter(k); setMax(PAGE) }}>{label}<span className="n">{n}</span></button>
      })}</div>}
      empty={sources.isSuccess && <EmptyState art="/art/empty-deps.png" title={images ? "No templates yet" : "No roles or collections yet"}>
        {images ? "Choose Add template to upload a build recipe or browse Sources for an existing template." : "Add a pinned role or collection from Ansible Galaxy."}
      </EmptyState>}>
      <div className={item && !over ? "grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(19rem,24rem)]" : ""}>
        <Table label={what} head={[images ? "Template" : "Name", "State", "Used by", null]}>
          {results.slice(0, max).map(x => <ItemRow key={key(x)} item={x} state={x.state} on={key(x) === picked} onPick={() => pick(x)} current={list.isSuccess} />)}
        </Table>
        {item && !over && <section aria-label="Details" className="panel sticky top-[calc(var(--top)+1rem)] max-xl:hidden">
          <div className="mb-3 flex items-start gap-2"><h2 className="name min-w-0 flex-1 [overflow-wrap:anywhere]">{item.name}</h2><Button type="button" variant="plain" size="icon-sm" onClick={() => setPicked("")}><X aria-hidden /><span className="sr-only">Close the details</span></Button></div>
          {details}
        </section>}
      </div>
    </Listing>
    <p className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-1 text-small text-muted">
      {list.data && <span>Last refreshed {minute(list.data.checkedAt)}</span>}
      <Link className={link} to="/admin/ludus/content">All dependency versions</Link>
      {list.isError && <Link className={link} to="/admin/ludus">Check Ludus</Link>}
    </p>
    {over && item && <Window title={item.name} onClose={() => setOver(false)}><div className="mt-3">{details}</div></Window>}
    {version && <Revision key={version.id} d={version} versions={list.data!.dependencies.filter(d => key(d) === key(version))} onOpen={setOpen} onClose={() => setOpen(undefined)} />}
  </>
}

const KINDS: Record<string, string> = { template: "Template", role: "Role", collection: "Collection" }
const ofLudus = (x: Item) => x.versions.some(v => v.origin === "ludus")
/** What it is, and where the copy on Ludus came from when it was not Guildhall. */
const madeBy = (x: Item) => KINDS[x.kind] + (ofLudus(x) ? " that comes with Ludus" : x.copies.length > 0 && !x.versions.some(v => v.installedAt) ? (x.kind === "template" ? " on Ludus" : " made outside Guildhall") : "")
const useWith = (name: string) => "/forge/ranges?new=1&template=" + encodeURIComponent(name)

/** One thing in a line: what it is, how it stands, who uses it, and the next step where there is one. */
function ItemRow({ item, state, on, onPick, current: fresh }: { item: Item; state: State; on: boolean; onPick: () => void; current: boolean }) {
  const { kind, name, copies, sources, versions } = item, Icon = signOf(item)
  const used = bySlug(versions.flatMap(v => v.usedBy)), approved = current(item), [word, tone] = STATES[state]
  const starter = copies.some(c => c.starter && c.build === "not built"), image = kind === "template"
  return <tr data-key={key(item)} className={on ? "bg-active" : undefined}>
    <td className="sm:min-w-64">
      <span className="flex items-center gap-3">
        <span className="grid size-9 flex-none place-items-center rounded-md bg-active text-accent"><Icon className="size-4.5" aria-hidden /></span>
        <span className="min-w-0 [overflow-wrap:anywhere]">
          <button type="button" className="opens text-left font-bold hover:text-accent" aria-pressed={on} onClick={onPick}>{name}</button>
          <span className="block text-small text-muted">{madeBy(item)}{sources.map((s, i) => <span key={i}> · <Link className="hover:text-accent hover:underline" to={"/admin/library/sources?source=" + encodeURIComponent(s.source)}>{s.source}</Link> {s.version}</span>)}</span>
          {versions.filter(v => v.testOnly).map(v => <span key={v.id} className="block text-small text-gold">{v.testOnly}</span>)}
        </span>
      </span>
    </td>
    <Cell label="State">
      <span className="flex flex-wrap items-center gap-x-2 gap-y-1"><Badge tone={tone}>{state === "building" && <Hammer aria-hidden />}{word}</Badge>
        {!image && copies.map((x, i) => <span key={i} className="text-small">{x.version || "Version unknown"}{x.scope === "personal" && <span className="text-muted"> Personal</span>}</span>)}</span>
      {approved?.drift && <span className="block text-small text-danger">{approved.drift === "missing" ? "Global copy missing" : "Version conflict"}</span>}
    </Cell>
    {used.length ? <Cell label="Used by" className="text-small sm:max-w-64">{used.slice(0, 3).join(", ")}{used.length > 3 && <span className="text-muted"> and {used.length - 3} more</span>}</Cell> : <NoCell />}
    <td>
      <span className="flex flex-wrap items-center justify-end gap-1.5 whitespace-nowrap max-sm:justify-start">
        {fresh && state === "built" && <Button asChild variant="normal" size="sm"><Link to={useWith(name)}>Use in a Range<span className="sr-only"> with {name}</span></Link></Button>}
        {state === "building" && <Button asChild variant="normal" size="sm"><Link to="/admin/library/jobs">Follow build<span className="sr-only"> of {name}</span></Link></Button>}
        {starter && (!approved || approved.managed) && <Button asChild variant="normal" size="sm"><Link to="/forge/library/ready">Check starter builds<span className="sr-only"> for {name}</span></Link></Button>}
        {fresh && state !== "building" && versions.map(d => <Action key={d.id} d={d} versioned />)}
        {versions.some(d => d.status === "candidate" && !d.historical) && <Button asChild variant="normal" size="sm"><Link to="/forge/releases">Review release<span className="sr-only"> of {name}</span></Link></Button>}
      </span>
    </td>
  </tr>
}

/** All of one thing: what Guildhall knows of it, where it comes from, its versions, who uses it and what to do next. */
function Details({ item, current: fresh, onOpen, onAway }: { item: Item; current: boolean; onOpen: (id: number) => void; onAway: () => void }) {
  const { kind, name, copies, sources, versions } = item, state = stateOf(item), [word, tone] = STATES[state]
  const image = kind === "template", tracked = versions.some(v => v.installedAt), used = bySlug(versions.flatMap(v => v.usedBy))
  const starter = copies.some(c => c.starter && c.build === "not built"), missing = image && !copies.length
  return <div className="grid gap-4 [overflow-wrap:anywhere]">
    <p className="flex flex-wrap items-center gap-2"><Badge tone={tone}>{word}</Badge><span className="text-small text-muted">{madeBy(item)}</span></p>
    <p className="text-small">{image ? state === "built" ? "Ludus sees a VM template with this name. Create a design and use a Test run to check the VM before publishing."
      : state === "building" ? "Ludus is building the image. Follow progress in Jobs."
      : missing ? "This account cannot see a recipe or built image on Ludus. Add a template using its original Packer files."
      : starter ? "This image is used by a ready-made Range. Check which builds are needed in the Forge."
      : tracked ? "The build has not finished successfully. Check the build on Ludus before trying again."
      : "Ludus lists a recipe without a built VM. Guildhall cannot read that recipe for approval. Have its owner verify the files and build it in Ludus, then refresh here."
      : `${copies.some(c => c.scope === "personal") ? "Personal means the Guildhall service account. Other users can have different versions. " : ""}A shared version applies unless a user has a personal copy. To approve code used by a design, review its release in the Forge.`}</p>
    {copies.length > 0 && !tracked && !ofLudus(item) && <p className="text-small text-muted">Guildhall has no installation record for this {kind}. The name alone cannot verify who supplied its files.</p>}
    {!image && copies.length > 0 && <section><h3 className="part mb-1.5">On Ludus</h3><ul className="text-small">{copies.map((c, i) => <li key={i}>{c.version || "Version unknown"} <span className="text-muted">{c.scope === "personal" ? "Personal" : "Global"}</span></li>)}</ul></section>}
    {sources.length > 0 && <section><h3 className="part mb-1.5">From Sources</h3><ul className="text-small">{sources.map((s, i) => <li key={i}><Link className={link} onClick={onAway} to={"/admin/library/sources?source=" + encodeURIComponent(s.source)}>{s.source}</Link> {s.version}</li>)}</ul></section>}
    {versions.length > 0 && <section><h3 className="part mb-1.5">Saved versions</h3>
      <ul className="grid justify-items-start gap-2">{versions.map(d => <li key={d.id}><button type="button" aria-haspopup="dialog" className={"flex flex-wrap items-center gap-2 text-left text-small " + link} onClick={() => onOpen(d.id)}>
        <StatusBadge status={d.status} /> {d.version.slice(0, 16) || "Ludus copy"}<span className="sr-only"> of {name}:</span> files and usage
      </button></li>)}</ul>
    </section>}
    <section><h3 className="part mb-1.5">Used by</h3><p className="text-small">{used.join(", ") || <span className="text-muted">No Range design uses it yet.</span>}</p></section>
    <div className="flex flex-wrap gap-2 empty:hidden">
      {starter && <Button asChild variant="normal"><Link to="/forge/library/ready">Check starter builds</Link></Button>}
      {fresh && state === "built" && <Button asChild variant="normal"><Link to={useWith(name)}>Use in a Range</Link></Button>}
      {state === "building" && <Button asChild variant="normal"><Link to="/admin/library/jobs">Follow build</Link></Button>}
      {missing && <Button asChild variant="add"><Link onClick={onAway} to="/admin/library?add=template">Add template</Link></Button>}
      {!image && <Button asChild variant="normal"><Link to="/forge/ranges">Open Range designs</Link></Button>}
    </div>
  </div>
}

/** What Ludus builds and installed for Guildhall: what is at work, what needs somebody, and what is done, day by day. */
export function Jobs() {
  const list = useLibrary()
  const building = list.data?.items.filter(x => x.build === "building") ?? []
  const installed = (list.data?.dependencies ?? []).filter(d => d.installedAt && !building.some(b => key(b) === key(d)))
    .sort((a, b) => b.installedAt!.localeCompare(a.installedAt!))
  const wrong = (d: Dependency) => d.historical ? "" : d.kind === "template" && d.build !== "built" ? d.build === "not built" ? "Uploaded, but not built" : "Uploaded, but not visible on Ludus" : d.drift === "missing" ? "Installed, but gone from Ludus" : d.drift ? "Ludus has another version" : ""
  const look = installed.filter(wrong), done = installed.filter(d => !wrong(d)), today = isoDay(new Date())
  const days = new Map<string, Dependency[]>()
  for (const d of done) { const at = isoDay(d.installedAt!); days.set(at, [...days.get(at) ?? [], d]) }
  const to = (d: { kind: string; name: string }) => (d.kind === "template" ? "/admin/library" : "/admin/library/ansible") + "?q=" + encodeURIComponent(d.name)
  const said = (d: { name: string; version: string }) => `${d.name} ${d.version.length > 20 ? d.version.slice(0, 12) : d.version}`.trim()
  return <>
    <PageHeader title="Jobs" line="What Ludus builds and installs for Guildhall.">
      {list.isSuccess && <Button variant="normal" disabled={list.isFetching} onClick={() => list.refetch()}><RefreshCw aria-hidden />Refresh Jobs</Button>}
      <Button asChild variant="primary"><Link to="/admin/library">Find a template</Link></Button>
    </PageHeader>
    <ReadState query={list} what="builds and installs" />
    {list.isSuccess && !building.length && !installed.length && <EmptyState art="/art/empty-deps.png" title="No builds or installs yet">Start with a template or add a role or collection under Ansible.</EmptyState>}
    <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
      {building.length > 0 && <section aria-labelledby="now">
        <h2 id="now" className="section-title mb-3">At work now <span className="count">{building.length}</span></h2>
        <ul className={CARDS}>{building.map((x, i) => <li key={i} className="panel grid content-start gap-2.5 [overflow-wrap:anywhere]">
          <span className="flex flex-wrap items-center justify-between gap-2"><Link className="name hover:text-accent" to={to(x)}>{x.name}</Link><Badge tone="warn"><Hammer aria-hidden />Building</Badge></span>
          <Bar label={`Building ${x.name}`} max={1} />
          <span className="text-small text-muted">A build can take an hour. This page looks again every 15 seconds.</span>
        </li>)}</ul>
      </section>}
      {look.length > 0 && <section aria-labelledby="look">
        <h2 id="look" className="section-title mb-3">Needs a look <span className="count">{look.length}</span></h2>
        <ul className="rows">{look.map(d => <li key={d.id}><Link className="way" to={to(d)}>
          <TriangleAlert className="size-5 flex-none text-gold" aria-hidden />
          <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><b>{said(d)}</b><span className="block text-small text-muted">{wrong(d)}, {minute(d.installedAt!)}</span></span>
          <ArrowRight className="size-4 flex-none text-muted" aria-hidden />
        </Link></li>)}</ul>
      </section>}
      {done.length > 0 && <section aria-labelledby="done">
        <h2 id="done" className="section-title mb-3">Done</h2>
        <div className="grid gap-4">{[...days].map(([at, all]) => <section key={at} aria-label={`Done on ${day(all[0].installedAt!)}`}>
          <h3 className="part mb-2">{at === today ? "Today" : day(all[0].installedAt!)}</h3>
          <ul className="rows">{all.map(d => <li key={d.id}><Link className="way" to={to(d)}>
            <CircleCheck className="size-5 flex-none text-green" aria-hidden />
            <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{said(d)}</span>
            <span className="text-small text-muted">{KINDS[d.kind]}{d.historical ? ", replaced since" : d.kind === "template" ? ", built" : ""}</span>
            <span className="font-mono text-small text-muted">{minute(d.installedAt!).slice(-5)}</span>
          </Link></li>)}</ul>
        </section>)}</div>
      </section>}
    </div>
    <p className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-1 text-small text-muted">
      {list.data && <span>Last refreshed {minute(list.data.checkedAt)}</span>}
      <Link className={link} to="/admin/audit?action=catalog">Who did it is in the Records</Link>
    </p>
  </>
}
