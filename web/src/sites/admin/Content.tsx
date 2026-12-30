import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Check, Download, Eye, Loader2 } from "lucide-react"
import { useState } from "react"
import { api, ApiError } from "@/api/client"
import type { Dependency, DependencyFiles, InstallRequest } from "@/api/types"
import { StatusBadge, StatusChips } from "@/components/more"
import { Badge, Button, EmptyState, Note, PageHeader } from "@/components/ui"
import { ORIGIN, replaces } from "@/shared/Design"
import { bySlug, hasStatus, oneEach, type Entry } from "@/lib/versions"
import { minute } from "@/lib/format"
import { Link } from "react-router"
import { Cell, found, Listing, Table } from "@/shared/Listing"
import { ConfirmWindow, Window } from "@/components/Window"
import { historyText, replacedNotes } from "@/lib/replacedNotes"
import { useKept } from "@/shared/place"

const STATUSES = ["all", "candidate", "approved", "replaced"] as const
type StatusFilter = (typeof STATUSES)[number]

/** The roles, collections and templates on the Ludus server. */
export function useDependencies() {
  const list = useQuery({
    queryKey: ["dependencies"], queryFn: () => api<Dependency[]>("/api/dependencies"),
    // Ludus alone knows of builds and of what it holds, whoever started them: read now and then while the page is shown.
    refetchInterval: (q) => (q.state.data?.some((d) => d.build === "building") ? 15_000 : 60_000),
  })
  return list
}

export function Content({ section }: { section?: "Images and templates" | "Ansible" }) {
  const list = useDependencies()
  const all = (list.data ?? []).filter((d) => !section || (section === "Ansible" ? d.kind !== "template" : d.kind === "template"))
  // One entry per role, collection, or template: the version that matters, with the others inside it.
  const entries = oneEach(all, (d) => `${d.kind} ${d.name}`)
  const [status, setStatus] = useKept<StatusFilter>("status", "all")
  const [openID, setOpenID] = useState<number | null>(null)
  const open = all.find((d) => d.id === openID)
  const [search, setSearch] = useKept("search", "")
  const counts = Object.fromEntries(STATUSES.map((s) => [s, entries.filter((e) => hasStatus(e, s)).length])) as Record<StatusFilter, number>
  const shown = entries.filter((e) => hasStatus(e, status) && found(search, [e.shown.name, e.shown.kind, ORIGIN[e.shown.origin]]))
  const count = (f: (x: Dependency) => boolean) => entries.filter((e) => e.versions.some(f)).length
  const building = count((x) => x.build === "building")
  const toInstall = count((x) => x.status === "approved" && !x.installed && !x.historical)
  const drifted = count((x) => x.drift === "missing" || x.drift === "differs")
  return (
    <>
      {section ? <PageHeader title={section} line={section === "Ansible" ? "Roles and collections for your Range designs." : "Find a template for a VM on Ludus."}>
        <Button variant="primary" asChild><Link to="/admin/library/sources">Browse Sources</Link></Button>
      </PageHeader> : <PageHeader title="Roles and templates" line="What Range designs need on your Ludus server: roles, collections and templates, and the version of each that it holds." />}
      {toInstall > 0 && (
        <Note tone="warn" className="mb-4">
          <b>{toInstall} approved {toInstall === 1 ? "role or template is" : "roles and templates are"} not installed on Ludus.</b> Range designs that need {toInstall === 1 ? "it" : "them"} launch once you install {toInstall === 1 ? "it" : "them"}.
        </Note>
      )}
      {drifted > 0 && (
        <Note tone="bad" className="mb-4">
          <b>{drifted} installed {drifted === 1 ? "role or template has" : "roles and templates have"} changed on the Ludus server since Guildhall installed {drifted === 1 ? "it" : "them"}.</b> Install the approved version again to put it back.
        </Note>
      )}
      {building > 0 && (
        <Note tone="info" className="mb-4">
          <b>Building {building} {building === 1 ? "template" : "templates"}.</b> A build takes a while; Range designs that need it can be tested once it is built.
        </Note>
      )}
      <Listing what="roles and templates" list={list} total={entries.length} shown={shown.length} search={search} onSearch={setSearch} onClear={() => setStatus("all")}
        filters={<StatusChips statuses={STATUSES} counts={counts} value={status} onChange={setStatus} />}
        empty={
          <EmptyState art="/art/empty-deps.png" title="No roles or templates yet"
            action={<Button asChild variant="normal"><Link to="/forge/ranges">Open the Forge</Link></Button>}>
            They arrive with Range designs: once one has a release, the roles, collections, and templates it needs are listed here.
          </EmptyState>
        }>
        <Table label="Roles and templates" head={["Name", "Kind", "Source", "Build", "Used by", "Status", null]}>
          {shown.map((e) => <Row key={e.key} e={e} onOpen={setOpenID} />)}
        </Table>
      </Listing>
      {open && <Revision key={open.id} d={open} versions={entries.find((e) => e.versions.includes(open))?.versions ?? [open]} onOpen={setOpenID} onClose={() => setOpenID(null)} />}
    </>
  )
}

/** What the Ludus server holds of an installed role or collection, next to what Guildhall installed. */
const DRIFT: Record<string, { tone: string; text: (d: Dependency) => string }> = {
  missing: { tone: "text-danger", text: () => "No longer on the Ludus server" },
  differs: { tone: "text-danger", text: (d) => `Ludus reports version ${d.ludusVersion}` },
  unknown: { tone: "text-muted", text: () => "Ludus reports no comparable version, so a change cannot be seen" },
}

/** A version as people read it: a short content digest, the galaxy version, or where it comes from. */
const label = (d: Dependency) => (d.version.length > 16 ? d.version.slice(0, 12) : d.version) || ORIGIN[d.origin]

/** Who brought a version and when, or that Guildhall did not record who. */
const provenance = (d: Dependency) => `${minute(d.submittedAt)} · ${d.submittedBy || "submitter unknown"}`

/** One role, collection, or template once: the version that matters, then every version with its own actions, each
 * naming its version: install, repair, or restore. History has no Install action; a Candidate has none either, as it is
 * approved with its Range design in the Forge. */
function Row({ e, onOpen }: { e: Entry<Dependency>; onOpen: (id: number) => void }) {
  const { shown: d, newer } = e
  const others = e.versions.filter((v) => v !== d)
  const drift = DRIFT[d.drift]
  const usedBy = bySlug(d.usedBy)
  return (
    <tr data-key={e.key}>
      <td>
        {/* A Candidate newer than the row's version is what needs reading, so the name opens it ;
            an older pending revision opens from its own Open under Other versions. */}
        <button type="button" className="opens text-left font-bold [overflow-wrap:anywhere] hover:text-accent" aria-haspopup="dialog" onClick={() => onOpen((newer ?? d).id)}>
          {d.name}<span className="sr-only">, open version {label(newer ?? d)}</span>
        </button>
        {others.length > 0 && (
          <details className="relative z-1 mt-1 text-small text-muted" open={others.some((v) => actionOf(v) !== "")}>
            <summary className="cursor-pointer">{others.length} other {others.length === 1 ? "version" : "versions"}</summary>
            <ul aria-label={`Other versions of ${d.name}`} className="mt-1 grid gap-1.5">
              {others.map((v) => (
                <li key={v.id} className="flex flex-wrap items-center gap-1.5">
                  <span className="text-ink">{label(v)}</span>
                  <StatusBadge status={v.status} />
                  {v.installed && <span className="text-green">installed</span>}
                  {DRIFT[v.drift] && <span className={DRIFT[v.drift].tone}>{DRIFT[v.drift].text(v)}</span>}
                  {v.testOnly && <span className="text-gold">{v.testOnly}</span>}
                  {v === newer && <span className="text-gold">waits in the Forge</span>}
                  {v.historical && <span>{historyText(v, e.versions)}</span>}
                  {v.restores && <span className={v.build ? "text-danger" : "text-gold"}>{v.build ? "Removed from Ludus by a replacement that failed, and Ludus now lists another template of this name" : "Removed from Ludus by a replacement that failed: restore it"}</span>}
                  {/* Its own line on a narrow screen, so time and author never squeeze between the status and the actions. */}
                  <span className="basis-full sm:basis-auto">{provenance(v)}</span>
                  <Button size="sm" variant="plain" aria-haspopup="dialog" onClick={() => onOpen(v.id)}><Eye aria-hidden /> Open<span className="sr-only"> version {label(v)}</span></Button>
                  <Action key={v.id} d={v} versioned />
                </li>
              ))}
            </ul>
          </details>
        )}
      </td>
      <Cell label="Kind" className="text-muted">{d.kind}</Cell>
      <Cell label="Source" className="text-muted">
        {ORIGIN[d.origin]}
        {d.version && (d.version.length > 16
          ? <span className="text-ink"> @ {d.version.slice(0, 12)}<span className="sr-only">{d.version.slice(12)}</span></span>
          : <span className="text-ink"> @ {d.version}</span>)}
      </Cell>
      <Cell label="Build">
        {d.build === "built" && <Badge tone="ok"><Check aria-hidden />Built</Badge>}
        {d.build === "building" && <Badge tone="warn"><Loader2 className="animate-spin" aria-hidden />Building</Badge>}
        {d.build === "not built" && <Badge tone="dim">Not built</Badge>}
        {!d.build && <span className="text-muted">-</span>}
      </Cell>
      <Cell label="Used by" className="text-muted sm:max-w-56">
        {usedBy.slice(0, 3).join("; ") || "-"}
        {usedBy.length > 3 && (
          <details className="relative z-1 text-small">
            <summary className="py-1.5 text-accent">{usedBy.length - 3} more<span className="sr-only"> using {d.name}</span></summary>
            {usedBy.slice(3).join("; ")}
          </details>
        )}
      </Cell>
      <Cell label="Status">
        <StatusBadge status={d.status} />
        {d.status === "approved" && d.approvedAt && <span className="ml-2 text-small text-muted">{ago(d.approvedAt)}<span className="sr-only">, {minute(d.approvedAt)}</span></span>}
        {replacedNotes(d, e.versions).map((n) => <span key={n.text} className={`mt-1 block text-small ${n.tone}`}>{n.text}</span>)}
        {d.status === "approved" && d.installedAt && <span className="mt-1 block text-small text-green">Installed {ago(d.installedAt)}<span className="sr-only">, {minute(d.installedAt)}</span></span>}
        {d.status === "approved" && !d.installed && <span className="mt-1 block text-small text-gold">Not installed on Ludus</span>}
        {d.testOnly && <span className="mt-1 block text-small text-gold">{d.testOnly}</span>}
        {drift && <span className={`mt-1 block text-small ${drift.tone}`}>{drift.text(d)}</span>}
        {d.managed && <span className="mt-1 block text-small text-muted">Managed by Guildhall: installed at the launch that needs it</span>}
        {newer && <span className="mt-1 block"><Badge tone="warn">New version coming</Badge> <span className="text-gold">{label(newer)}</span><span className="block text-small text-muted">Waits for its Range design in the Forge</span></span>}
      </Cell>
      <td className="whitespace-nowrap sm:text-right">
        <Action key={d.id} d={d} />
      </td>
    </tr>
  )
}

/** The action one Dependency version needs, if any. */
function actionOf(d: Dependency) {
  const drifted = d.drift === "missing" || d.drift === "differs"
  // A historical version never goes back over the current copy; the template removed by a failed replacement is restored, and says so, and
  // Install sends that confirmation (restore), so a page that showed it installed cannot restore it unseen.
  return d.managed || d.status === "candidate" || d.historical ? ""
    : d.restores ? "Restore on Ludus"
    : !d.installed ? "Install on Ludus"
    : d.kind === "template" && d.build === "not built" ? "Build again"
    : drifted ? "Install again" : ""
}

/** The action of one Dependency version: Install on Ludus, Restore on Ludus, Build again, or Install again. Keyed by the
 * version's ID, so a list refresh that changes which version a row shows closes a confirmation opened for another;
 * the request goes to the version the confirmation showed. versioned names the
 * version in the button's name, as in a row's list of versions. */
function Action({ d, versioned }: { d: Dependency; versioned?: boolean }) {
  const qc = useQueryClient()
  // The version as it was when its confirmation opened: what the Admin reviewed, kept while the list refreshes, so a
  // refresh never makes Install send another replacement than the one shown .
  const [confirm, setConfirm] = useState<Dependency | null>(null)
  const act = useMutation({
    // Install sends what the Admin reviewed: the server refuses if another install changed it meanwhile.
    mutationFn: ({ seen, adopt = false }: { seen: Dependency; adopt?: boolean }) =>
      api(`/api/dependencies/${seen.id}/install`, { replacing: seen.replacing, affects: seen.affects, affectsIds: seen.affectsIds, adopt, restore: seen.restores } satisfies InstallRequest),
    onSuccess: () => { setConfirm(null); setAdopting(null); qc.invalidateQueries() },
  })
  // A folder template an install that was cut off may have deleted (unsure): when Ludus holds a copy of its name, Install
  // refuses as ambiguous, and only that refusal opens a second step where the Admin may confirm the copy is this
  // version, which records it and changes nothing on Ludus.
  const [adopting, setAdopting] = useState<Dependency | null>(null)
  const action = actionOf(d)
  const asks = action === "Install on Ludus" || action === "Install again" || action === "Restore on Ludus"
  return (
    <>
      {action && (
        <Button size="sm" variant="normal" disabled={act.isPending}
          onClick={() => (asks ? setConfirm(d) : act.mutate({ seen: d }))}
          aria-label={`${action} ${d.kind} ${d.name}${versioned ? ` version ${label(d)}` : ""}`}>
          <Download aria-hidden /> {act.isPending ? "Starting..." : action}
        </Button>
      )}
      {act.isError && !confirm && !adopting && <Note tone="bad" role="alert" className="mt-1 text-left whitespace-normal">{act.error.message}</Note>}
      {confirm && (
        <ConfirmWindow title={`${confirm.restores ? "Restore" : "Install"} the ${confirm.kind} ${confirm.name} on Ludus?`} action={confirm.restores ? "Restore" : "Install"} tone={confirm.restores ? "primary" : undefined} busy={act.isPending}
          onConfirm={() => act.mutate({ seen: confirm }, { onError: (e) => { if (e instanceof ApiError && e.code === "ambiguous_template") { setAdopting(confirm); setConfirm(null) } } })} onCancel={() => setConfirm(null)}>
          <span className="mb-1.5 block">Version <span className="font-mono text-ink [overflow-wrap:anywhere]">{confirm.version || ORIGIN[confirm.origin]}</span>.</span>
          {confirm.restores
            ? <>
                Guildhall recorded that Ludus deleted this version to make room for another, and that the replacement failed. Restore uploads this exact version as the shared copy{confirm.affects.length > 0 ? <>, for {replaces(confirm)}</> : ""}, only if Ludus still holds no template of this name; otherwise it refuses and changes nothing.
                {confirm.build && <span className="mt-1.5 block text-danger">Ludus lists a template of this name now, which Guildhall did not install: Restore is refused until it is removed from Ludus.</span>}
              </>
            : confirm.affects.length > 0 || confirm.onServer
            ? <>Ludus keeps one shared copy of each {confirm.kind}, so this version replaces the shared copy on the server: {replaces(confirm)}.</>
            : <>It becomes the shared copy on the Ludus server. No Approved Range design here uses another version of it.</>}
          {" "}Future deployments that use the shared copy pick up the change; an author's own copy of the same name still comes first in their own Ranges.
          {act.isError && <p role="alert" className="mt-2 text-danger">{act.error.message}</p>}
        </ConfirmWindow>
      )}
      {adopting && (
        <ConfirmWindow title={`Is the template ${adopting.name} on Ludus this version?`} action="It is this version" busy={act.isPending}
          onConfirm={() => act.mutate({ seen: adopting, adopt: true })} onCancel={() => { setAdopting(null); act.reset() }}>
          {act.error?.message} Confirm only if you know the copy on Ludus is version <span className="font-mono text-ink [overflow-wrap:anywhere]">{adopting.version}</span>: Guildhall then records it installed as is, and changes nothing on Ludus.
        </ConfirmWindow>
      )}
    </>
  )
}

/** One Dependency version, read-only: what Guildhall recorded of it, and its files as stored when it is from the
 * Forge. */
function Revision({ d, versions, onOpen, onClose }: { d: Dependency; versions: Dependency[]; onOpen: (id: number) => void; onClose: () => void }) {
  const files = useQuery({ queryKey: ["dependency-files", d.id], queryFn: () => api<DependencyFiles>(`/api/dependencies/${d.id}/files`), enabled: d.origin === "folder" })
  const rows: [string, string][] = [
    ["Version", d.version || "-"], ["Source", ORIGIN[d.origin] ?? d.origin],
    ["Made", provenance(d)],
    ["Approved", d.approvedAt ? minute(d.approvedAt) : "-"],
    ["Installed", d.installedAt ? minute(d.installedAt) : d.installed ? "built into Ludus" : "-"],
    ...(DRIFT[d.drift] ? [["On Ludus now", DRIFT[d.drift].text(d)] as [string, string]] : []),
    ["Used by", bySlug(d.usedBy).join("; ") || "-"],
  ]
  return (
    <Window side title={`${d.kind} ${d.name}`} line="One recorded version, read only: it never changes." onClose={onClose} className="wide">
        <div className="mb-3 flex flex-wrap items-center gap-2"><StatusBadge status={d.status} /></div>
        <dl className="mb-4 grid gap-1 text-small">
          {rows.map(([k, v]) => (
            <div key={k}><dt className="inline text-muted">{k}: </dt><dd className={`inline [overflow-wrap:anywhere] ${k === "Version" ? "font-mono text-small" : ""}`}>{v}</dd></div>
          ))}
        </dl>
        {versions.length > 1 && (
          <section aria-labelledby="revisions-title" className="mb-4 rounded-md border border-line bg-control px-3 py-2">
            <h3 id="revisions-title" className="section-title mb-1.5">Versions</h3>
            <ul aria-label="Versions" className="grid gap-1">
              {versions.map((v) => (
                <li key={v.id} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 border-b border-line pb-1 text-small last:border-0 last:pb-0">
                  <span>{label(v)}</span>
                  <StatusBadge status={v.status} />
                  <span className="min-w-0 flex-1 basis-full text-small text-muted sm:basis-0">{provenance(v)}</span>
                  {v.id === d.id
                    ? <span className="px-2 text-small text-accent">Showing</span>
                    : <Button size="sm" variant="plain" onClick={() => onOpen(v.id)}><Eye aria-hidden /> Open<span className="sr-only"> version {label(v)}</span></Button>}
                </li>
              ))}
            </ul>
          </section>
        )}
        {files.isError && <p role="alert" className="text-danger">{files.error.message}</p>}
        {files.data && (
          <>
            <h3 className="section-title mb-2">Files</h3>
            <ul className="grid gap-1.5" aria-label="Files">
              {files.data.files.map((f) => (
                <li key={f.path}>
                  <details className="rounded-md border bg-control">
                    <summary className="cursor-pointer px-2.5 py-1.5 font-mono text-small">{f.path}</summary>
                    {f.binary
                      ? <p className="px-2.5 pb-2 text-small text-muted">Binary file, {f.size} bytes.</p>
                      : <pre role="region" aria-label={f.path} tabIndex={0} className="max-h-80 overflow-auto border-t px-2.5 py-2 font-mono text-small whitespace-pre-wrap">{f.text}</pre>}
                  </details>
                </li>
              ))}
            </ul>
          </>
        )}
    </Window>
  )
}

/** How long ago, in the largest whole unit. */
function ago(at: string) {
  const s = Math.max(0, (Date.now() - new Date(at).getTime()) / 1000)
  if (s < 60) return "just now"
  for (const [n, unit] of [[86400, "day"], [3600, "hour"], [60, "min"]] as const) if (s >= n) { const k = Math.floor(s / n); return `${k} ${unit}${k > 1 && unit !== "min" ? "s" : ""} ago` }
}
