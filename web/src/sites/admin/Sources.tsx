import { useIsFetching, useQuery, useQueryClient } from "@tanstack/react-query"
import { GitBranch, PackageOpen, RefreshCw } from "lucide-react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { LibraryItem, LudusAsset, LudusSources } from "@/api/types"
import { Badge, Button, EmptyState, Loading, PageHeader, ReadError, ReadState } from "@/components/ui"
import { CARDS } from "@/shared/Art"
import { useKept } from "@/shared/place"
import { minute } from "@/lib/format"
import { found, PAGE, ShowMore } from "@/shared/Listing"
import { SearchBox } from "@/shared/SearchBox"
import { themeOf } from "@/lib/theme"
import { useLibrary } from "./useLibrary"

const types: Record<string, string> = {
  blueprint: "Range design", template: "Template", role: "Local role", collection: "Local collection",
  "galaxy-role": "Required role", "galaxy-collection": "Required collection",
}

function useSources(id = "") {
  return useQuery({
    queryKey: ["ludus-sources", id],
    queryFn: () => api<LudusSources>("/api/ludus/sources" + (id ? "?source=" + encodeURIComponent(id) : "")),
  })
}

export function Sources() {
  const qc = useQueryClient()
  const fetching = useIsFetching({ queryKey: ["ludus-sources"] })
  const list = useSources()
  const [params, setParams] = useSearchParams()
  const [search, setSearch] = useKept("sources", "")
  const sources = list.data?.sources ?? []
  const selected = sources.find((s) => s.id === params.get("source"))
  const visible = sources.filter((s) => found(search, [s.id, s.name, s.description]))
  return (
    <>
      <PageHeader title="Sources" line="Browse Range designs and the templates, roles and collections they need. Open a requirement to see what you can use or add.">
        <Button variant="normal" onClick={() => {
          for (const key of ["ludus-sources", "library-offers", "range-library"]) qc.invalidateQueries({ queryKey: [key] })
        }} disabled={!!fetching}><RefreshCw aria-hidden />Refresh Sources</Button>
      </PageHeader>
      {list.isPending && <Loading what="Ludus Sources" />}
      {list.isError && <ReadError what="Ludus Sources" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} />}
      {list.data && (sources.length === 0 ? <EmptyState title="No Sources registered">Add a Source in Ludus, then return here to browse it.</EmptyState> :
        <div className="grid items-start gap-6 [overflow-wrap:anywhere] md:grid-cols-[17rem_minmax(0,1fr)]">
          <section aria-label="Registered Sources" className="min-w-0">
            <SearchBox label="Filter Sources" value={search} onChange={setSearch} className="mb-3" />
            <ul className="rows">
              {visible.map((s) => {
                const Icon = s.type === "git" ? GitBranch : PackageOpen
                return <li key={s.id}>
                  <button type="button" className="way aria-pressed:text-accent" aria-pressed={selected === s} onClick={() => setParams({ source: s.id })}>
                    <span className="ic"><Icon aria-hidden /></span>
                    <span className="min-w-0 flex-1"><b className="block">{s.name || s.id}</b><span className="text-small text-muted">{s.id}</span></span>
                  </button>
                </li>
              })}
            </ul>
            {!visible.length && <p role="status" className="text-muted">No Sources match this filter.</p>}
          </section>
          {selected ? <section aria-label="Source catalog" className="min-w-0">
            <h2 className="section-title">{selected.name || selected.id}</h2>
            <p className="mt-1 text-small text-muted">{[selected.type === "git" ? "Git" : "Upload", selected.license, selected.lastSyncStatus && "Sync " + selected.lastSyncStatus, selected.lastSyncedAt && minute(selected.lastSyncedAt)].filter(Boolean).join(" · ")}</p>
            {selected.description && <p className="mt-2">{selected.description}</p>}
            <Catalog key={selected.id} id={selected.id} />
          </section> : <EmptyState small title={params.has("source") ? "Source unavailable" : "Choose a Source"}>Choose a catalog to see its designs and what they need.</EmptyState>}
        </div>)}
    </>
  )
}

function Catalog({ id }: { id: string }) {
  const list = useSources(id)
  const live = useLibrary()
  const [search, setSearch] = useKept("assets-" + id, "")
  const [kind, setKind] = useKept("kind-" + id, "")
  const [max, setMax] = useKept("max-" + id, PAGE)
  const all = list.data?.assets ?? []
  const byName = new Map<string, LibraryItem[]>()
  const kinds = new Map<string, Set<string>>()
  for (const item of [...all, ...(live.data?.items ?? [])]) {
    const kind = item.kind.replace(/^galaxy-/, "")
    const name = item.name || ("id" in item ? item.id : "")
    if (!name || kind === "blueprint") continue
    const matches = kinds.get(name) ?? new Set<string>()
    matches.add(kind)
    kinds.set(name, matches)
    if ("scope" in item) {
      const key = kind + " " + name
      byName.set(key, [...(byName.get(key) ?? []), item])
    }
  }
  const results = all.filter((a) => (!kind || a.kind === kind) && found(search, [a.id, a.name, a.description, a.version, ...a.requires]))
  return (
    <div className="mt-5">
      <ReadState query={live} what="Ludus inventory" />
      {list.isPending && <Loading what="the catalog" />}
      {list.isError && <ReadError what="The catalog" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} />}
      {list.data && (all.length === 0 ? <EmptyState small title="This Source has no catalog entries" /> : <>
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <select aria-label="Asset type" className="input sm:w-auto" value={kind} onChange={(e) => { setKind(e.target.value); setMax(PAGE) }}>
            <option value="">All types</option>
            {Object.entries(types).map(([key, label]) => all.some((a) => a.kind === key) && <option key={key} value={key}>{label}</option>)}
          </select>
          <SearchBox label="Find an asset or dependency" className="min-w-0 flex-1 basis-60" value={search} onChange={(s) => { setSearch(s); setMax(PAGE) }} />
          <span role="status" className="text-small text-muted">{Math.min(max, results.length)} of {all.length}</span>
        </div>
        {!results.length && <EmptyState small title="No matching assets" action={<Button variant="normal" size="sm" onClick={() => { setKind(""); setSearch("") }}>Clear filters</Button>} />}
        <ul className={CARDS} aria-label="Assets">
          {results.slice(0, max).map((a, i) => <Asset key={i} asset={a} inventory={live.isSuccess ? byName : undefined} kinds={kinds} current={list.isSuccess && live.isSuccess} />)}
        </ul>
        <ShowMore shown={Math.min(max, results.length)} total={results.length} step={PAGE} onMore={() => setMax(max + PAGE)} />
      </>)}
    </div>
  )
}

const inventoryLink = (kind: string, name: string) =>
  "/admin/library" + (kind === "template" ? "" : "/ansible") + "?q=" + encodeURIComponent(name)

function Asset({ asset: a, inventory, kinds, current }: {
  asset: LudusAsset
  inventory?: Map<string, LibraryItem[]>
  kinds: Map<string, Set<string>>
  current: boolean
}) {
  const name = a.name || a.id
  const kind = a.kind.replace(/^galaxy-/, "")
  const copies = inventory ? (inventory.get(kind + " " + name) ?? []) : undefined
  const image = kind === "template"
  const listed = a.state === "installed"
  const requirements = a.requires.map(name => {
    const matches = kinds.get(name)
    const kind = matches?.size === 1 ? [...matches][0] : undefined
    const items = kind ? inventory?.get(kind + " " + name) : undefined
    const status = !inventory ? "" : !kind ? "Check type" : !items ? "Not visible"
      : kind !== "template" ? "Installed" : items.some(item => item.build === "built") ? "Built"
      : items.some(item => item.build === "building") ? "Building" : "Needs build"
    return { name, kind, status }
  })
  const attention = requirements.filter(r => r.status && r.status !== "Built" && r.status !== "Installed").length
  const compare = inventoryLink(kind, name)
  const look = themeOf({ tags: name.split(/\W+/), vms: a.requires.map(template => ({ template })) })
  return <li className={`${kind === "blueprint" ? "bp" : "panel p-4"} min-w-0 [overflow-wrap:anywhere]`}>
    {kind === "blueprint" && <div className={`art small flex-none hue-${look.hue}`}><img src={look.banner} alt="" /><span className="cat">Range design</span></div>}
    <div className={kind === "blueprint" ? "p-4 pt-3" : ""}>
    <div className="flex flex-wrap items-center gap-2 text-small text-muted">
      {kind !== "blueprint" && <span>{types[a.kind]}</span>}
      {a.version && <span>Version {a.version}</span>}
      {attention > 0 && <Badge tone="warn">{attention} {attention === 1 ? "requirement" : "requirements"} to check</Badge>}
      {a.state === "upgrade_available" && <Badge tone="warn">Update available</Badge>}
    </div>
    <h3 className="name mt-1">{a.name || a.id}</h3>
    {a.description && <p className="mt-1 text-small text-muted">{a.description}</p>}
    {kind !== "blueprint" && copies && <div className="mt-2 text-small">
      {!copies.length && <p className={listed ? "text-gold" : "text-muted"}>{listed
        ? "Not visible to Guildhall. The owner may have installed a private copy. Check who can use it before adding another."
        : image ? "No matching image in Guildhall. Add the template files to build it."
        : a.galaxy ? "No matching install in Guildhall. Check the release on Galaxy."
        : "No matching install in Guildhall. Check access with the Source owner."}</p>}
      {copies.map((c, i) => <p key={i}>{image
        ? c.build === "built" ? "Built image visible on Ludus" : c.build === "building" ? "Build in progress" : "Recipe visible, image not built"
        : (c.scope === "personal" ? "Service account" : "Global") + " · " + (c.version || "Version unknown")}</p>)}
      <div className="mt-2 flex flex-wrap items-center gap-3">
        <Link className="font-semibold text-accent hover:underline" to={compare}>
          {image ? "View template" : "View versions"}<span className="sr-only"> for {name}. Compare in {image ? "Images and templates" : "Ansible"}</span>
        </Link>
        {current && copies.some(c => c.build === "built") && <Button asChild size="sm" variant="normal"><Link to={"/forge/ranges?new=1&template=" + encodeURIComponent(name)}>Use in a Range</Link></Button>}
        {current && !copies.length && image && <Button asChild size="sm" variant="normal"><Link to="/admin/library?add=template">Upload template files</Link></Button>}
        {current && !copies.length && a.galaxy && <Button asChild size="sm" variant="normal">
          <Link to={compare + "&add=" + kind + "&version=" + encodeURIComponent(a.version)}>Review on Galaxy</Link>
        </Button>}
      </div>
    </div>}
    {requirements.length > 0 && <div className="mt-3 text-small">
      <b>Requires</b>
      <ul className="mt-1 grid gap-1">
        {requirements.map((r, i) => <li key={i} className="flex flex-wrap items-baseline gap-x-3">
          {r.kind ? <Link className="font-mono text-accent underline" to={inventoryLink(r.kind, r.name)}>{r.name}</Link> : <code>{r.name}</code>}
          {r.status && <span className="text-muted">{r.status}</span>}
        </li>)}
      </ul>
    </div>}
    {a.state && <details className="mt-3 text-small text-muted">
      <summary className="cursor-pointer">Source history</summary>
      <p className="mt-1">{listed ? "Source reports installed" : a.state === "not_installed"
        ? "This catalog has no record of installing it. The same name may already exist on Ludus."
        : a.state.replaceAll("_", " ")}{a.installedVersion && " · " + a.installedVersion}</p>
    </details>}
    </div>
  </li>
}
