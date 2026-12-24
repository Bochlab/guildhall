import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Archive, LayoutGrid, List } from "lucide-react"
import { useState } from "react"
import { Link, useSearchParams, useParams, useNavigate } from "react-router"
import { api } from "@/api/client"
import type { Blueprint, Me } from "@/api/types"
import { Badge, Button, EmptyState, Loading, Note, PageHeader, RankGem, ReadError, StatusBadge, StatusChips } from "@/components/ui"
import { Versions } from "@/components/more"
import { filterBlueprints, STATUSES, type StatusFilter } from "@/lib/blueprintFilter"
import { oneEach } from "@/lib/versions"
import { BringBack, ReplacedNote } from "@/shared/BringBack"
import { BlueprintArt, BlueprintCard, CARDS, ORIGIN, Resources, Tags } from "@/shared/Design"
import { NetworkMap } from "@/shared/NetworkMap"
import { ForgeLink, isAuthor } from "@/shared/ForgeLink"
import { Cell, Listing, Table } from "@/shared/Listing"
import { ConfirmWindow } from "@/components/Window"
import { HistorySettings, VisibilitySwitch } from "@/shared/Visibility"
import { useTrail } from "./trail"
import { mayEnter } from "@/lib/sites"
import { useKept } from "@/shared/place"

/** Every Range design that has a release, once, with its versions inside it. base: the address its pages are under. */
export function DesignList({ base, title, line }: { base: string; title: string; line: string }) {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const list = useQuery({ queryKey: ["blueprints"], queryFn: () => api<Blueprint[]>("/api/blueprints") })
  const [status, setStatus] = useKept<StatusFilter>("status", "all")
  const [search, setSearch] = useKept("search", "")
  const [view, setView] = useKept<"cards" | "table">("view", "cards")
  // One entry per design: the version that matters, with the others as its history.
  const entries = oneEach(list.data ?? [], (b) => b.slug)
  const { counts, shown } = filterBlueprints(entries, status, search)
  const to = (slug: string) => `${base}/${encodeURIComponent(slug)}`

  return (
    <>
      <PageHeader title={title} line={line} />
      <Listing what="Range designs" list={list} total={entries.length} shown={shown.length} search={search} onSearch={setSearch} onClear={() => setStatus("all")}
        filters={<StatusChips statuses={STATUSES} counts={counts} value={status} onChange={setStatus} />}
        after={
          <div role="group" aria-label="View" className="flex rounded-md border">
            {([["cards", "Cards", LayoutGrid], ["table", "Table", List]] as const).map(([v, label, Icon]) => (
              <Button key={v} variant="plain" size="sm" aria-label={label} aria-pressed={view === v} className={view === v ? "bg-active" : ""} onClick={() => setView(v)}><Icon aria-hidden /></Button>
            ))}
          </div>
        }
        empty={
          <EmptyState art="/art/empty-blueprints.png" title="No Range designs yet"
            action={isAuthor(me) && <Button asChild variant="normal" size="sm"><Link to="/forge/ranges">Open the Forge</Link></Button>}>
            Authors make Range designs in the Forge. Each shows up here with its first release.
          </EmptyState>
        }>
      {view === "cards" && (
        <ul className={CARDS}>
          {shown.map(({ key, shown: b, newer }) => (
            <BlueprintCard key={key} b={b} to={to(key)}>
              <StatusBadge status={b.status} />
              {newer && <Badge tone="warn">New release coming: v{newer.version}</Badge>}
              {!b.public && <span className="bdg dim">Private</span>}
              <span className="min-w-0 text-small text-muted [overflow-wrap:anywhere]">Forge · {b.submittedBy}</span>
            </BlueprintCard>
          ))}
        </ul>
      )}
      {view === "table" && (
        <Table label="Range designs" head={["Name", "Size", "Tags", "Source", "Status"]}>
              {shown.map(({ key, shown: b, newer }) => (
                <tr key={key} data-key={key}>
                  <td>
                    <Link to={to(key)} className="opens text-ui font-bold hover:text-accent">{b.name}</Link>
                  </td>
                  <Cell label="Size"><Resources b={b} /></Cell>
                  <Cell label="Tags"><Tags tags={b.tags} /></Cell>
                  <Cell label="Source">{source(b)}</Cell>
                  <Cell label="Status"><span className="inline-flex flex-wrap items-center gap-2"><StatusBadge status={b.status} />{newer && <Badge tone="warn">New release coming</Badge>}{!b.public && <span className="bdg dim">Private</span>} <RankGem rank={b.rank} small /></span></Cell>
                </tr>
              ))}
        </Table>
      )}
      </Listing>
    </>
  )
}

// source says where a design's version came from and who sent it in.
function source(b: Blueprint) {
  return `from the Forge, by ${b.submittedBy}`
}

/** One version of a Range design: its network, Workstation and what it needs, and beside them its versions, who sees it, and Retire. */
export function DesignPage({ base }: { base: string }) {
  const { slug = "" } = useParams()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const list = useQuery({ queryKey: ["blueprints"], queryFn: () => api<Blueprint[]>("/api/blueprints") })
  const release = params.get("release")
  const entry = oneEach(list.data ?? [], (b) => b.slug).find((e) => e.key === slug)
  const versions = entry?.versions ?? []
  const b = release !== null ? versions.find((x) => String(x.id) === release) : entry?.shown
  useTrail(b?.name)
  const staff = mayEnter(me, "teach")
  const [confirmRetire, setConfirmRetire] = useState(false)
  const retire = useMutation({
    mutationFn: () => api(`/api/blueprints/${b!.id}/retire`, {}),
    onSuccess: () => { setConfirmRetire(false); qc.invalidateQueries() },
  })
  return (
    <>
      <PageHeader title={b?.name ?? "Range design"} line={b ? b.description || "No description." : "Its network, releases and settings."} />
      <div className="mb-4 flex flex-wrap items-center gap-2">
        {b && <>
          <RankGem rank={b.rank} small />
          <StatusBadge status={b.status} />
          <span className="text-small text-muted"><span>{b.slug} v{b.version}</span> · {source(b)}</span>
        </>}
      </div>
      {list.isError && <ReadError what="The Range design" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="the Range design" />}
      {list.isSuccess && !list.isFetching && !b && <Note tone="warn" role="alert">There is no Range design <span>{slug}</span> here. Look under Range designs for what there is now.</Note>}
      {b && (
        <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(320px,0.45fr)]">
          <div className="min-w-0">
            <BlueprintArt b={b} className="mb-3.5 h-[128px] rounded-md" />
            <ReplacedNote v={b} />
            {b.status === "candidate" && <Note tone="info" className="mb-3">This release is tested and reviewed in the Forge. Nobody can launch it before it is published.</Note>}
            {b.status === "approved" && b.warnings.length > 0 && (
              <ul className="mb-3 grid gap-1.5" aria-label="Warnings">
                {b.warnings.map((m) => <li key={m}><Note tone="warn">Warning: {m}</Note></li>)}
              </ul>
            )}
            <Resources b={b} />
            <NetworkMap vms={b.vms} network={b.network} wide />

            <h2 className="section-title mt-5 mb-2">Workstation</h2>
            {b.workstation ? (
              <dl className="grid gap-1.5 text-small">
                <div><dt className="inline text-muted">Default: </dt><dd className="inline">{b.workstation.default}</dd></div>
                <div><dt className="inline text-muted">Allowed: </dt><dd className="inline">{b.workstation.allowed.join(", ")}</dd></div>
              </dl>
            ) : (
              <p className="text-small text-gold">None. This Range design is reached over WireGuard only.</p>
            )}

            <h2 className="section-title mt-5 mb-2">What it needs on Ludus</h2>
            {me?.isAdmin && <p className="mb-2 text-small text-muted">They are installed under <Link to="/admin/ludus/content" className="text-accent underline">Roles and templates</Link>.</p>}
            <ul className="grid gap-1.5">
              {b.dependencies.map((d) => (
                <li key={d.id} className="flex items-center gap-2 border-b border-line pb-1.5 text-small last:border-0">
                  <div className="min-w-0 flex-1">
                    <b className="[overflow-wrap:anywhere]">{d.name}</b>{d.version && <span className="text-muted"> {d.version}</span>}
                    <div className="text-small text-muted">{d.kind} · {ORIGIN[d.origin] ?? d.origin}{d.status === "approved" && !d.installed && <span className="text-gold"> · not installed on Ludus</span>}</div>
                  </div>
                  <StatusBadge status={d.status} />
                </li>
              ))}
            </ul>
          </div>
          <aside aria-label="About this version" className="min-w-0">
            <Versions versions={versions} current={b.id} onOpen={(id) => navigate(`${base}/${encodeURIComponent(slug)}?release=${id}`)} />
            <div className="mb-3 flex flex-wrap gap-2 empty:hidden">
              <ForgeLink project={b.projectId} base={base} />
              {staff && <BringBack v={b} versions={versions} kind="blueprints" name={`${b.name} v${b.version}`} />}
              {staff && b.status === "approved" && <Button variant="normal" onClick={() => setConfirmRetire(true)}><Archive aria-hidden /> Retire</Button>}
            </div>
            {me && !staff && (b.status === "approved" || b.status === "retired") && <p className="mb-3 text-small text-muted">Only an Instructor or an Admin can {b.status === "approved" ? "retire a Range design" : "bring a Range design back"}.</p>}
            {/* A version kept as history changes nothing live: its settings hold for every version, so they change on the current one. */}
            {b.status === "candidate" || b.status === "approved"
              ? <VisibilitySwitch url={`/api/blueprints/${b.id}/visibility`} isPublic={b.public} slug={b.slug} noun="Range design" readOnly={!staff} />
              : <HistorySettings items={[["Visibility", b.public ? "Public" : "Private"]]} />}
          </aside>
        </div>
      )}
      {b && confirmRetire && (
        <ConfirmWindow title={`Retire ${b.name} v${b.version}?`} action="Retire" busy={retire.isPending} onConfirm={() => retire.mutate()} onCancel={() => setConfirmRetire(false)}>
          Nobody can launch it again. Ranges already running keep running.
          {retire.isError && <p role="alert" className="mt-2 text-danger">{retire.error.message}</p>}
        </ConfirmWindow>
      )}
    </>
  )
}
