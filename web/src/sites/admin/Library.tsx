import { useQuery } from "@tanstack/react-query"
import { RefreshCw } from "lucide-react"
import { useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Dependency, LibraryItem, LibraryOffer, LibraryOffers, RangeLibrary } from "@/api/types"
import { StatusBadge } from "@/components/more"
import { Badge, Button, EmptyState, Note, PageHeader, ReadState } from "@/components/ui"
import { minute } from "@/lib/format"
import { bySlug, oneEach } from "@/lib/versions"
import { Cell, found, Listing, PAGE, Table } from "@/shared/Listing"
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
  const [approved, setApproved] = useState("")
  const version = list.data?.dependencies.find(d => d.id === open)
  const rows = list.data ? inventory(list.data, sources.data?.offers ?? [], images) : []
  const results = rows.filter(x => found(search, [x.name, x.kind, ...x.copies.map(c => c.version), ...x.sources.map(s => s.source), ...x.versions.flatMap(v => [v.version, ...v.usedBy.map(b => b.name)])])
    && (!filter || (filter === "installed" && x.copies.length) || (filter === "source" && x.sources.length) || x.versions.some(v => v.status === filter) || x.copies.some(c => c.build === filter) || x.kind === filter))
  const what = images ? "templates" : "roles and collections"
  return <>
    <PageHeader title={images ? "Images and templates" : "Ansible"} line={images
      ? "A template is the starting point for a VM. Choose a built image to start a Range design, then test it in the Forge."
      : "Roles configure a VM. Collections supply roles and plugins. Personal shows the service account’s own copy. It takes precedence over a global copy."}>
      {images ? <AddTemplate key={params.get("add")} start={params.get("add") === "template"} current={list.isSuccess} onApproved={name => {
        setApproved(name); setSearch(name); setFilter("")
      }} /> : <Galaxy current={list.isSuccess} />}
    </PageHeader>
    {approved && search === approved && rows.some(x => x.name === approved && !x.copies.length) && list.isSuccess && <Note role="status" tone="ok" className="mb-3">
      Saved {approved}. Choose <b>Install on Ludus</b> to upload the files and start the build.
    </Note>}
    <div className="mb-4 flex flex-wrap items-center gap-3 text-small text-muted">
      <Link className={link} to="/admin/library/sources">Browse Sources</Link>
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
        {images ? "Choose Add template to upload a build recipe or browse Sources for an existing template." : "Add a pinned role or collection from Ansible Galaxy."}
      </EmptyState>}>
      <Table label={what} head={["Name", images ? "Image" : "Installed version", "Used by", "Next step"]}>
        {results.slice(0, max).map(x => <ItemRow key={key(x)} item={x} onOpen={setOpen} current={list.isSuccess} />)}
      </Table>
    </Listing>
    {version && <Revision key={version.id} d={version} versions={list.data!.dependencies.filter(d => key(d) === key(version))} onOpen={setOpen} onClose={() => setOpen(undefined)} />}
  </>
}

function ItemRow({ item, onOpen, current }: { item: Item; onOpen: (id: number) => void; current: boolean }) {
  const { kind, name, copies, sources, versions } = item
  const used = bySlug(versions.flatMap(v => v.usedBy))
  const tracked = versions.some(v => v.installedAt)
  const [inspect, setInspect] = useState(false)
  const image = kind === "template"
  const built = copies.some(c => c.build === "built")
  const building = copies.some(c => c.build === "building")
  const starter = copies.some(c => c.starter && c.build === "not built")
  const missing = image && !copies.length
  const approved = versions.find(d => d.status === "approved" && !d.historical)
  const personal = copies.some(c => c.scope === "personal")
  const source = sources[0]
  const use = "/forge/ranges?new=1&template=" + encodeURIComponent(name)
  return <tr data-key={key(item)}>
    <td className="[overflow-wrap:anywhere]">
      <button type="button" className={"text-left " + link} aria-haspopup="dialog" onClick={() => setInspect(true)}>{name}</button>
      <div className="text-small text-muted">{kind}{copies.length > 0 && !tracked && " · External"}</div>
      {sources.map((s, i) => <Link key={i} className={"block text-small " + link} to={"/admin/library/sources?source=" + encodeURIComponent(s.source)}>{s.source} {s.version}</Link>)}
      {inspect && <Window title={name} line={image ? "Template details" : kind === "role" ? "Role details" : "Collection details"} onClose={() => setInspect(false)}>
        <div className="mt-3 grid gap-3 [overflow-wrap:anywhere]">
          {copies.length > 0 && !tracked && <p>Guildhall has no installation record for this {kind}. The name alone cannot verify who supplied its files.</p>}
          {image ? <p>{built ? "Ludus sees a VM template with this name. Create a design and use a Test run to check the VM before publishing."
            : building ? "Ludus is building the image. Follow progress in Jobs."
            : missing ? "This account cannot see a recipe or built image on Ludus. Add a template using its original Packer files."
            : starter ? "This image is used by a ready-made Range. Check which builds are needed in the Forge."
            : tracked ? "The build has not finished successfully. Check the build on Ludus before trying again."
            : "Ludus lists a recipe without a built VM. Guildhall cannot read that recipe for approval. Have its owner verify the files and build it in Ludus, then refresh here."}</p>
            : <p>{personal ? "Personal means the Guildhall service account. Other users can have different versions. " : ""}A shared version applies unless a user has a personal copy. To approve code used by a design, review its release in the Forge.</p>}
          {versions.length > 0 && <section><h3 className="section-title">Saved versions</h3>
            {versions.map(d => <button key={d.id} className={"mt-2 block text-left " + link} onClick={() => { setInspect(false); onOpen(d.id) }}>
              <StatusBadge status={d.status} /> {d.version || "Ludus copy"} · Inspect files and usage
            </button>)}
          </section>}
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="plain" onClick={() => setInspect(false)}>Close</Button>
            {starter && <Button asChild><Link to="/forge/library/ready">Check starter builds</Link></Button>}
            {current && built && <Button asChild><Link to={use}>Use in a Range</Link></Button>}
            {building && <Button asChild><Link to="/admin/library/jobs">Follow build</Link></Button>}
            {missing && <Button asChild><Link onClick={() => setInspect(false)} to="/admin/library?add=template">Add template</Link></Button>}
            {!image && <Button asChild><Link to="/forge/ranges">Open Range designs</Link></Button>}
          </div>
        </div>
      </Window>}
    </td>
    <Cell label={image ? "Image" : "Installed version"} className="[overflow-wrap:anywhere]">
      {copies.map((x, i) => x.build
        ? <Badge key={i} tone={built ? "ok" : "warn"}>{built ? "Built" : building ? "Building" : "Not built"}</Badge>
        : <div key={i}>{x.version || "Version unknown"} <span className="text-small text-muted">· {x.scope === "personal" ? "Personal" : "Global"}</span></div>)}
      {!copies.length && (source ? "Available from a Source" : "Not listed by Ludus")}
      {approved && <button type="button" className={"mt-1 block text-left text-small " + link} aria-haspopup="dialog" onClick={() => onOpen(approved.id)}>
        Approved {approved.version.slice(0, 12)}<span className="sr-only"> of {name}</span>
      </button>}
      {approved?.drift === "differs" && <span className="text-danger">Version conflict</span>}
      {approved?.drift === "missing" && <span className="text-danger">Global copy missing</span>}
    </Cell>
    <Cell label="Used by" className="text-muted sm:max-w-56">{used.join(", ") || "No designs"}</Cell>
    <Cell label="Next step">
      <div className="grid justify-items-start gap-1">
        {current && built && <Button asChild variant="normal" size="sm"><Link to={use}>Use in a Range<span className="sr-only"> with {name}</span></Link></Button>}
        {building && <Link to="/admin/library/jobs" className={link}>Follow build</Link>}
        {starter && (!approved || approved.managed) && <Link className={link} to="/forge/library/ready">Check starter builds</Link>}
        {current && !building && versions.map(d => <Action key={d.id} d={d} versioned />)}
        {versions.some(d => d.status === "candidate" && !d.historical) && <Link to="/forge/releases" className={link}>Review release</Link>}
        {current && !image && approved?.installed && !approved.drift && <Link className={link} to="/forge/ranges">Use in a Range</Link>}
        {versions.filter(v => v.testOnly).map(v => <span key={v.id} className="text-small text-gold">{v.testOnly}</span>)}
        {!built && !building && !starter && (!approved || !image) &&
          <Button size="sm" variant="normal" aria-haspopup="dialog" onClick={() => setInspect(true)}>{image ? missing ? "How to add" : "How to build" : "Inspect"}<span className="sr-only"> for {name}</span></Button>}
      </div>
    </Cell>
  </tr>
}

export function Jobs() {
  const list = useLibrary()
  const building = list.data?.items.filter(x => x.build === "building") ?? []
  const installed = (list.data?.dependencies ?? []).filter(d => d.installedAt && !building.some(b => key(b) === key(d)))
    .sort((a, b) => b.installedAt!.localeCompare(a.installedAt!))
  const jobs = [
    ...building.map(x => ({ ...x, when: "Building" })),
    ...installed.map(d => {
      const state = d.kind !== "template" || d.historical ? ""
        : d.build === "built" ? "Built · " : d.build === "not built" ? "Not built · " : "Not visible · "
      return { ...d, when: state + "Installed " + minute(d.installedAt!) }
    }),
  ]
  return <>
    <PageHeader title="Jobs" line="Follow builds in progress and the last install of each version. Open an item to see its current state.">
      <Button asChild variant="primary"><Link to="/admin/library">Find a template</Link></Button>
    </PageHeader>
    <div className="mb-4 flex flex-wrap items-center gap-3 text-small text-muted">
      {list.data && <span>Last refreshed {minute(list.data.checkedAt)}</span>}
      {list.isSuccess && <Button variant="normal" size="sm" disabled={list.isFetching} onClick={() => list.refetch()}>Refresh Jobs</Button>}
      <Link className={link} to="/admin/audit?action=catalog">Check the audit log</Link>
    </div>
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
