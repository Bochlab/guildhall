import { useIsFetching, useQuery, useQueryClient } from "@tanstack/react-query"
import { GitBranch, PackageOpen } from "lucide-react"
import { useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { LudusAsset, LudusSources } from "@/api/types"
import { Badge, Button, EmptyState, Loading, PageHeader, ReadError } from "@/components/ui"
import { useKept } from "@/shared/place"
import { minute } from "@/lib/format"
import { found, PAGE, ShowMore } from "@/shared/Listing"
import { SearchBox } from "@/shared/SearchBox"

const types: Record<string, string> = {
  blueprint: "Blueprint", template: "Template", role: "Local role", collection: "Local collection",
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
      <PageHeader title="Sources" line="Explore the blueprints and dependencies registered on your Ludus server. Browsing leaves the server unchanged.">
        <Button variant="primary" onClick={() => qc.invalidateQueries({ queryKey: ["ludus-sources"] })} disabled={!!fetching}>Refresh Sources</Button>
      </PageHeader>
      {list.isPending && <Loading what="Ludus Sources" />}
      {list.isError && <ReadError what="Ludus Sources" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} />}
      {list.data && (sources.length === 0 ? <EmptyState title="No Sources registered">Add a Source in Ludus, then return here to browse it.</EmptyState> :
        <div className="grid items-start gap-6 [overflow-wrap:anywhere] md:grid-cols-[17rem_minmax(0,1fr)]">
          <section aria-label="Registered Sources" className="min-w-0">
            <SearchBox label="Filter Sources" value={search} onChange={setSearch} className="mb-3" />
            <ul className="panel rows">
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
          </section> : <EmptyState small title={params.has("source") ? "Source unavailable" : "Choose a Source"}>Select a name to see its catalog and installation status.</EmptyState>}
        </div>)}
    </>
  )
}

function Catalog({ id }: { id: string }) {
  const list = useSources(id)
  const [search, setSearch] = useKept("assets-" + id, "")
  const [kind, setKind] = useKept("kind-" + id, "")
  const [max, setMax] = useKept("max-" + id, PAGE)
  const all = list.data?.assets ?? []
  const results = all.filter((a) => (!kind || a.kind === kind) && found(search, [a.id, a.name, a.description, a.version, ...a.requires]))
  return (
    <div className="mt-5">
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
        <ul className="grid gap-3" aria-label="Assets">
          {results.slice(0, max).map((a, i) => <Asset key={i} asset={a} />)}
        </ul>
        <ShowMore shown={Math.min(max, results.length)} total={results.length} step={PAGE} onMore={() => setMax(max + PAGE)} />
      </>)}
    </div>
  )
}

function Asset({ asset: a }: { asset: LudusAsset }) {
  return <li className="panel min-w-0 p-4">
    <div className="flex flex-wrap items-center gap-2 text-small text-muted">
      <span>{types[a.kind]}</span>
      {a.version && <span>Version {a.version}</span>}
      {a.state && <Badge tone={a.state === "installed" ? "ok" : "dim"}>{a.state.replaceAll("_", " ")}</Badge>}
      {a.installedVersion && <span>Installed {a.installedVersion}</span>}
    </div>
    <h3 className="mt-1 font-semibold">{a.name || a.id}</h3>
    {a.description && <p className="mt-1 text-small text-muted">{a.description}</p>}
    {!!a.requires.length && <div className="mt-3 flex flex-wrap items-baseline gap-2 text-small">
      <b>Requires</b>{a.requires.map((name, i) => <code key={i}>{name}</code>)}
    </div>}
  </li>
}
