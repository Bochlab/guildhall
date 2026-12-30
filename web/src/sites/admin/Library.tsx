import { useQuery } from "@tanstack/react-query"
import { RefreshCw } from "lucide-react"
import { useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Dependency, LibraryItem, LibraryOffer, LibraryOffers, RangeLibrary } from "@/api/types"
import { StatusBadge } from "@/components/more"
import { Badge, Button, EmptyState, PageHeader, ReadState } from "@/components/ui"
import { minute } from "@/lib/format"
import { bySlug, oneEach } from "@/lib/versions"
import { Cell, found, Listing, PAGE, Table } from "@/shared/Listing"
import { useKept } from "@/shared/place"
import { Galaxy } from "./Galaxy"
import { Action, Revision } from "./Content"

function useLibrary() {
  return useQuery({
    queryKey: ["range-library"], queryFn: () => api<RangeLibrary>("/api/ludus/library"), retry: false,
    refetchInterval: (q) => q.state.data?.items.some((x) => x.build === "building") ? 15_000 : 60_000,
  })
}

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
  const version = list.data?.dependencies.find(d => d.id === open)
  const rows = list.data ? inventory(list.data, sources.data?.offers ?? [], images) : []
  const results = rows.filter(x => found(search, [x.name, x.kind, ...x.copies.map(c => c.version), ...x.sources.map(s => s.source), ...x.versions.flatMap(v => [v.version, ...v.usedBy.map(b => b.name)])])
    && (!filter || (filter === "installed" && x.copies.length) || (filter === "source" && x.sources.length) || x.versions.some(v => v.status === filter) || x.copies.some(c => c.build === filter) || x.kind === filter))
  const what = images ? "templates" : "roles and collections"
  return <>
    <PageHeader title={images ? "Images and templates" : "Ansible"} line={images
      ? "A built image can be selected in the Forge. A Test run checks it in a Range design."
      : "Global copies are shared. A user’s own copy takes precedence. Personal shows only the Guildhall service account."}>
      {images ? <Button asChild variant="primary"><Link to="/admin/library/sources">Browse Sources</Link></Button> : <Galaxy current={list.isSuccess} />}
    </PageHeader>
    <div className="mb-4 flex flex-wrap items-center gap-3 text-small text-muted">
      {list.data && <span>Last refreshed {minute(list.data.checkedAt)}</span>}
      {list.isSuccess && <Button variant="normal" size="sm" disabled={list.isFetching || sources.isFetching} onClick={() => { list.refetch(); sources.refetch() }}><RefreshCw aria-hidden />Refresh inventory</Button>}
      <Link className={link} to="/admin/ludus/content">All dependency versions</Link>
      {list.isError && <Link className={link} to="/admin/ludus">Check Ludus</Link>}
    </div>
    <ReadState query={sources} what="Source catalogs" />
    <Listing list={list} what={what} total={rows.length} shown={Math.min(max, results.length)} found={results.length}
      search={search} onSearch={s => { setSearch(s); setMax(PAGE) }} onClear={() => setFilter("")} onMore={() => setMax(max + PAGE)}
      filters={<select aria-label="Show" className="input sm:w-auto" value={filter} onChange={e => { setFilter(e.target.value); setMax(PAGE) }}>
        <option value="">All {what}</option>
        {images ? <><option value="built">Built</option><option value="not built">Not built</option><option value="building">Building</option></> :
          <><option value="role">Roles</option><option value="collection">Collections</option><option value="installed">Installed</option></>}
        <option value="source">From Sources</option><option value="approved">Approved</option><option value="candidate">Not published yet</option>
      </select>}
      empty={sources.isSuccess && <EmptyState art="/art/empty-deps.png" title={images ? "No templates yet" : "No roles or collections yet"}>
        {images ? "Browse Sources for an image or open Ready-made in the Forge to prepare starter templates." : "Add a pinned role or collection from Ansible Galaxy."}
      </EmptyState>}>
      <Table label={what} head={["Name", "On Ludus", "Guildhall review", "Used by"]}>
        {results.slice(0, max).map(x => <ItemRow key={key(x)} item={x} onOpen={setOpen} current={list.isSuccess} />)}
      </Table>
    </Listing>
    {version && <Revision d={version} versions={list.data!.dependencies.filter(d => key(d) === key(version))} onOpen={setOpen} onClose={() => setOpen(undefined)} />}
  </>
}

function ItemRow({ item, onOpen, current }: { item: Item; onOpen: (id: number) => void; current: boolean }) {
  const { kind, name, copies, sources, versions } = item
  const used = bySlug(versions.flatMap(v => v.usedBy))
  const tracked = versions.some(v => v.installedAt)
  return <tr data-key={key(item)}>
    <td className="[overflow-wrap:anywhere]">
      <b>{name}</b>
      <div className="text-small text-muted">{kind}{copies.length > 0 && !tracked && " · External"}</div>
      {sources.map((s, i) => <Link key={i} className={"block text-small " + link} to={"/admin/library/sources?source=" + encodeURIComponent(s.source)}>{s.source} {s.version}</Link>)}
    </td>
    <Cell label="On Ludus" className="[overflow-wrap:anywhere]">
      {copies.map((x, i) => x.build
        ? <div key={i}><Badge tone={x.build === "built" ? "ok" : "warn"}>{x.build === "built" ? "Built" : x.build === "building" ? "Building" : "Not built"}</Badge><div className="text-small text-muted">No image test recorded</div></div>
        : <div key={i}>Installed · {x.scope === "personal" ? "Personal" : "Global"}<div className="text-small text-muted">{x.version || "Version unknown"}</div></div>)}
      {!copies.length && (sources.length ? "Available from a Source" : "Not listed")}
    </Cell>
    <Cell label="Guildhall review" className="[overflow-wrap:anywhere]">
      {!versions.length && <span className="text-muted">Not reviewed</span>}
      {versions.map(d => <div key={d.id} className="grid justify-items-start gap-1">
        <button type="button" className={link} aria-haspopup="dialog" onClick={() => onOpen(d.id)}>
          <StatusBadge status={d.status} /> {d.version.length > 16 ? d.version.slice(0, 12) : d.version || "Details"}<span className="sr-only"> of {name}</span>
        </button>
        {d.drift === "differs" && <span className="text-danger">Version conflict</span>}
        {d.drift === "missing" && <span className="text-danger">Global copy missing</span>}
        {d.testOnly && <span className="text-gold">{d.testOnly}</span>}
        {current && <Action d={d} versioned />}
      </div>)}
    </Cell>
    <Cell label="Used by" className="text-muted sm:max-w-56">{used.join(", ") || "No designs"}</Cell>
  </tr>
}

export function Jobs() {
  const list = useLibrary()
  const building = list.data?.items.filter(x => x.build === "building") ?? []
  const installed = (list.data?.dependencies ?? []).filter(d => d.installedAt)
    .sort((a, b) => b.installedAt!.localeCompare(a.installedAt!))
  const jobs = [...building.map(x => ({ ...x, when: "Building" })), ...installed.map(d => ({ ...d, when: "Installed " + minute(d.installedAt!) }))]
  return <>
    <PageHeader title="Jobs" line="Current template builds and the last installation Guildhall recorded for each version.">
      <Button asChild variant="primary"><Link to="/admin/library">Find a template</Link></Button>
    </PageHeader>
    <ReadState query={list} what="builds and installs" />
    {list.isSuccess && !jobs.length && <EmptyState title="No builds or installs yet">Start with a template or add a role or collection under Ansible.</EmptyState>}
    {!!jobs.length && <ul className="panel rows">{jobs.map((d, i) => <li key={i}>
      <Link className="way" to={(d.kind === "template" ? "/admin/library" : "/admin/library/ansible") + "?q=" + encodeURIComponent(d.name)}>
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{d.name} {d.version}</span>
        <span>{d.when}</span>
      </Link>
    </li>)}</ul>}
  </>
}
