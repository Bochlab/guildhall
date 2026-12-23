import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Download, GitBranch, Link2, Plus, Search, Unlink, Upload } from "lucide-react"
import { useRef, useState } from "react"
import { Link, useNavigate, useSearchParams } from "react-router"
import { api, ApiError, upload } from "@/api/client"
import type { Error as ApiFailure, Forge as ForgeData, Imported, Moved, ProjectCreate, Source, SourceLink } from "@/api/types"
import { Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { KIND, plain, projectPath, stateOf } from "@/lib/forge"
import { plural } from "@/lib/course"
import { minute } from "@/lib/format"
import { FormField } from "@/shared/Form"
import { ShowMore } from "@/shared/Listing"
import { ConfirmWindow, FormWindow } from "@/components/Window"
import { ProjectRows } from "./Rows"

export const FORGE_LINE = "Where Courses and Range designs are made: draft, check, test on a real Range, review, publish."

// What two revisions hold never changes, so these reads are never made twice.
const FIXED = ["forge-file", "forge-compare"]

/** Something done in the Forge: whatever came of it, every page that shows its outcome reads again. */
export function useForgeAct<V, T>(run: (v: V) => Promise<T>, onSuccess?: (t: T, v: V) => void) {
  const qc = useQueryClient()
  return useMutation({ mutationFn: run, onSuccess, onSettled: () => qc.invalidateQueries({ predicate: (q) => !FIXED.includes(String(q.queryKey[0])) }) })
}

const PAGE = 50

/** What people learn from: Courses, CTFs and Exams, and the repositories that bring projects of both kinds. */
export const Projects = () => <ProjectList kind="course" title="Projects" line="Courses, CTFs and Exams in the making: draft, check, test on a real Range, review, publish." />

/** What Range Units run on. */
export const Ranges = () => <ProjectList kind="design" title="Ranges" line="Range designs in the making: the VMs and networks that Range Units launch." />

function ProjectList({ kind, title, line }: { kind: "course" | "design"; title: string; line: string }) {
  const navigate = useNavigate()
  const forge = useQuery({ queryKey: ["forge"], queryFn: () => api<ForgeData>("/api/forge") })
  const [search, setSearch] = useState("")
  const [max, setMax] = useState(PAGE)
  const [params, setParams] = useSearchParams()
  const [making, setMaking] = useState<"project" | "link" | null>(params.has("new") ? "project" : null)
  const [brought, setBrought] = useState<{ from: string; list: Imported[] } | null>(null)
  const file = useRef<HTMLInputElement>(null)
  // Over projects that are here already it is refused first, naming them, and sent again once that is meant.
  const archive = useForgeAct(({ f, over }: { f: File; over: Moved[] }) => upload<Imported[]>(`/api/forge/archives${over.length ? `?${new URLSearchParams(over.map((m) => ["base", `${m.project}@${m.revision}`]))}` : ""}`, f),
    (list, { f }) => setBrought({ from: f.name, list }))
  const over = archive.error instanceof ApiError && archive.error.code === "moved" ? ((archive.error.body as ApiFailure).moved ?? []) : []
  const create = useForgeAct((p: ProjectCreate) => api<Imported>("/api/forge/projects", p), (p) => navigate(projectPath(p.projectId)))
  const d = forge.data
  const q = search.trim().toLowerCase()
  const all = (d?.projects ?? []).filter((p) => p.kind === kind)
  const found = all.filter((p) => [p.title, p.slug, KIND[p.kind], stateOf(p), p.savedBy].some((s) => s.toLowerCase().includes(q)))
  const repo = new Map((d?.sources ?? []).map((s) => [s.id, s]))
  return (
    <>
      <PageHeader title={title} line={line}>
        {kind === "course" && <Button variant="normal" onClick={() => setMaking("link")}><Link2 aria-hidden /> Link a Git repository</Button>}
        <Button variant="normal" disabled={archive.isPending} onClick={() => file.current?.click()}><Upload aria-hidden /> {archive.isPending ? "Uploading..." : "Upload an archive"}</Button>
        <input ref={file} type="file" hidden aria-label="Archive" accept=".zip,.tar,.tar.gz,.tgz" onChange={(e) => {
          const f = e.currentTarget.files?.[0]
          e.currentTarget.value = "" // the same file again is a new upload
          if (f) { setBrought(null); archive.mutate({ f, over: [] }) }
        }} />
        <Button onClick={() => { create.reset(); setMaking("project") }}><Plus aria-hidden /> {kind === "design" ? "New Range design" : "New project"}</Button>
      </PageHeader>
      {forge.isError && <ReadError what="The Forge" error={forge.error} onRetry={() => forge.refetch()} retrying={forge.isFetching} stale={!!d} className="mb-4" />}
      {forge.isPending && <Loading what="the projects" />}
      {archive.isError && over.length === 0 && <Note tone="bad" role="alert" className="mb-4">{archive.variables?.f.name}: {archive.error.message}</Note>}
      {over.length > 0 && (
        <ConfirmWindow title="Save it on top of what is here?" action="Save on top" tone="primary" safeFirst onConfirm={() => archive.mutate({ f: archive.variables!.f, over })} onCancel={() => archive.reset()}>
          <p>These projects of {archive.variables?.f.name} are here already, with other files. It becomes their newest revision; the ones before stay, to compare and restore.</p>
          <ul aria-label="Projects here already" className="mt-2 list-disc pl-5">{over.map((m) => <li key={m.project}><span className="font-mono [overflow-wrap:anywhere]">{m.project}</span>, revision {m.revision} by {m.by}</li>)}</ul>
        </ConfirmWindow>
      )}
      <div role="status">{brought && <Brought {...brought} />}</div>
      {d && all.length === 0 && (
        <EmptyState art="/art/empty-blueprints.png" title={kind === "design" ? "No Range designs yet" : "No projects yet"}
          action={<Button asChild variant="normal" size="sm"><a href="/api/forge/instructions" download="guildhall-authoring.md"><Download aria-hidden /> Authoring instructions</a></Button>}>
          Start a new one, upload an archive of Courses and Range designs, or link the Git repository they live in{kind === "design" && ", under Projects"}. The instructions tell you, or an AI agent, how the files are written.
        </EmptyState>
      )}
      {d && all.length > 0 && (
        <section aria-labelledby="projects-title" className="mb-6">
          <div className="mb-3 flex flex-wrap items-center gap-x-3 gap-y-2">
            <h2 id="projects-title" className="section-title">{kind === "design" ? "Range designs" : "Projects"}</h2>
            <span className="text-small text-muted">Showing {Math.min(max, found.length)} of {all.length}</span>
            <span className="flex-1" />
            <Button asChild variant="plain" size="sm"><a href="/api/forge/instructions" download="guildhall-authoring.md"><Download aria-hidden /> Authoring instructions</a></Button>
            <div className="relative max-sm:w-full">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted" aria-hidden />
              <Input type="search" aria-label="Filter projects" placeholder="Filter projects" className="w-52 pl-8 max-sm:w-full" value={search} onChange={(e) => { setSearch(e.target.value); setMax(PAGE) }} />
            </div>
          </div>
          {found.length === 0 && <EmptyState small title="No projects match this filter" action={<Button variant="normal" size="sm" onClick={() => setSearch("")}>Clear filter</Button>} />}
          <ProjectRows label={title} of={found.slice(0, max)} repo={(p) => repo.get(p.sourceId)?.url} />
          <ShowMore shown={max} total={found.length} step={PAGE} onMore={() => setMax(max + PAGE)} />
        </section>
      )}
      {kind === "course" && d && d.sources.length > 0 && (
        <section aria-labelledby="sources-title">
          <h2 id="sources-title" className="section-title mb-1.5">Linked repositories</h2>
          <p className="mb-3 text-small text-muted">Their projects, Range designs too, are read-only here: change them in Git, then pull. Nobody checked who made a commit: its author is what the commit says.</p>
          <ul aria-label="Linked repositories" className="grid grid-cols-[minmax(0,1fr)] gap-2">
            {d.sources.map((s) => <SourceRow key={s.id} s={s} projects={d.projects.filter((p) => p.sourceId === s.id).length} onPulled={(list) => setBrought({ from: s.url, list })} />)}
          </ul>
        </section>
      )}
      {making === "project" && <NewProject kind={kind} busy={create.isPending} error={create.error} onCreate={create.mutate} onCancel={() => { setMaking(null); if (params.has("new")) setParams({}, { replace: true }) }} />}
      {making === "link" && <LinkRepository onDone={(url, list) => { setMaking(null); setBrought({ from: url, list }) }} onCancel={() => setMaking(null)} />}
    </>
  )
}

/** What an archive or a repository brought. */
function Brought({ from, list }: { from: string; list: Imported[] }) {
  const changed = list.filter((i) => i.new)
  return (
    <Note tone={changed.length ? "ok" : "info"} className="mb-4">
      <p className="[overflow-wrap:anywhere]">{changed.length ? `${from} brought a new revision to ${plural(changed.length, "project")}.` : `${from} holds nothing new.`}</p>
      {changed.length > 0 && (
        <ul className="mt-1 flex flex-wrap gap-x-4 gap-y-1">
          {changed.map((i) => <li key={i.projectId}><Link to={projectPath(i.projectId)} className="font-semibold underline">{i.slug}</Link> <span className="text-muted">{KIND[i.kind]}, revision {i.revision}</span></li>)}
        </ul>
      )}
    </Note>
  )
}

function NewProject({ kind, busy, error, onCreate, onCancel }: { kind: "course" | "design"; busy: boolean; error: Error | null; onCreate: (p: ProjectCreate) => void; onCancel: () => void }) {
  // The short name follows the title until someone writes one.
  const [slug, setSlug] = useState<string | null>(null)
  const [title, setTitle] = useState("")
  return (
    <FormWindow title={kind === "design" ? "New Range design" : "New project"} line="It starts as a draft with a first file to change. Nobody sees it before it is published." action={busy ? "Creating..." : "Create project"}
      busy={busy} error={error} onCancel={onCancel} onSubmit={(v) => onCreate({ kind: v.kind ?? kind, slug: v.slug.trim(), title: v.title.trim() })}>
      {kind === "course" && <>
      <Label htmlFor="kind" className="mt-3.5 mb-1.5 text-small font-semibold">What it is</Label>
      <select id="kind" name="kind" className="input">
        <option value="course">Course</option>
        <option value="ctf">CTF</option>
        <option value="exam">Exam</option>
      </select>
      </>}
      <FormField name="title" label="Title" onChange={(e) => setTitle(e.target.value)} />
      <FormField name="slug" label="Short name" value={slug ?? plain(title).slice(0, 64)} onChange={(e) => setSlug(e.target.value)} hint="Letters, digits, dots, dashes and underscores. It names the folder and stays the same for good." />
    </FormWindow>
  )
}

/** Links a repository. An SSH host's key is confirmed first: the server refuses until it comes back with its fingerprint. */
function LinkRepository({ onDone, onCancel }: { onDone: (url: string, list: Imported[]) => void; onCancel: () => void }) {
  const [url, setUrl] = useState("")
  const link = useForgeAct((s: SourceLink) => api<Imported[]>("/api/forge/sources", s), (list, s) => onDone(s.url, list))
  const ssh = /^(ssh:\/\/|[^/]+@[^/]+:)/.test(url.trim())
  const hostKey = link.error instanceof ApiError && link.error.code === "host_key" ? (link.error.body as { hostKey: string }).hostKey : undefined
  return (
    <>
      <FormWindow title="Link a Git repository" line="Every Course and Range design in it becomes a project, read-only here." action={link.isPending ? "Reading it..." : "Link repository"}
        busy={link.isPending} error={hostKey ? null : link.error} onCancel={onCancel}
        onSubmit={(v) => link.mutate({ url: v.url.trim(), ref: v.ref.trim(), user: ssh ? "" : v.user.trim(), secret: v.secret, hostKey: "" })}>
        <Label htmlFor="url" className="mt-3.5 mb-1.5 text-small font-semibold">URL</Label>
        <Input id="url" name="url" required autoComplete="off" spellCheck={false} className="font-mono" placeholder="https://git.example.com/courses.git" value={url} onChange={(e) => setUrl(e.target.value)} />
        <FormField name="ref" label="Branch or tag" required={false} hint="Empty takes the repository's default branch." autoComplete="off" />
        {ssh ? (
          <>
            <Label htmlFor="secret" className="mt-3.5 mb-1.5 text-small font-semibold">SSH private key</Label>
            <textarea id="secret" name="secret" required rows={5} spellCheck={false} autoComplete="off" aria-describedby="secret-hint" className={`input font-mono text-small`} />
            <p id="secret-hint" className="mt-1 text-small text-muted">Use a key that can only read this repository. Guildhall keeps it encrypted and never shows it again.</p>
          </>
        ) : (
          <>
            <FormField name="user" label="User (optional)" required={false} autoComplete="off" />
            <FormField name="secret" label="Token (optional)" type="password" required={false} autoComplete="off" hint="For a private repository, one that can only read it. Guildhall keeps it encrypted and never shows it again." />
          </>
        )}
      </FormWindow>
      {hostKey && (
        <ConfirmWindow title="Is this the right server?" action="Trust it and link" tone="primary" safeFirst busy={link.isPending}
          onConfirm={() => link.mutate({ ...link.variables!, hostKey })} onCancel={() => link.reset()}>
          <p>{link.error?.message}</p>
          <p className="mt-2">Compare its key with the one its operator publishes, and link only when they are the same:</p>
          <code className="mt-1.5 block font-mono text-small text-ink">{hostKey}</code>
        </ConfirmWindow>
      )}
    </>
  )
}

function SourceRow({ s, projects, onPulled }: { s: Source; projects: number; onPulled: (list: Imported[]) => void }) {
  const [asking, setAsking] = useState(false)
  const pull = useForgeAct(() => api<Imported[]>(`/api/forge/sources/${s.id}/pull`, {}), onPulled)
  const unlink = useForgeAct(() => api(`/api/forge/sources/${s.id}/unlink`, {}), () => setAsking(false))
  return (
    <li className="way">
      <span className="ic"><GitBranch aria-hidden /></span>
      <div className="min-w-[min(100%,16rem)] flex-1 [overflow-wrap:anywhere]">
        <b className="font-mono text-small">{s.url}</b>
        <div className="text-small text-muted">
          {s.ref || "default branch"} · {plural(projects, "project")} · linked by {nameOf(s.linkedBy)}{s.hasCredential && " · private, with a kept credential"}
        </div>
        {s.commit && (
          <div className="text-small text-muted">
            At <span className="font-mono" title={s.commit}>{s.commit.slice(0, 12)}</span> "{s.commitMessage}" by {s.commitAuthor} (not checked){s.pulledAt && <>, pulled {minute(s.pulledAt)}</>}
          </div>
        )}
      </div>
      <Button variant="normal" size="sm" disabled={pull.isPending} onClick={() => pull.mutate(undefined)}><Download aria-hidden /> {pull.isPending ? "Pulling..." : "Pull"}<span className="sr-only"> {s.url}</span></Button>
      <Button variant="plain" size="sm" onClick={() => { unlink.reset(); setAsking(true) }}><Unlink aria-hidden /> Unlink<span className="sr-only"> {s.url}</span></Button>
      {(pull.error ?? s.problem) && <Note tone="bad" role={pull.isError ? "alert" : undefined} className="w-full">{pull.isError ? pull.error.message : `The last pull failed: ${s.problem}`}</Note>}
      {asking && (
        <ConfirmWindow title="Unlink this repository?" action="Unlink" tone="primary" busy={unlink.isPending} onConfirm={() => unlink.mutate(undefined)} onCancel={() => setAsking(false)}>
          <p>Guildhall forgets <span className="font-mono">{s.url}</span> and its credential. {projects === 1 ? "Its project stays" : "Its projects stay"}, to be changed here from then on.</p>
          {unlink.isError && <p role="alert" className="mt-2 text-danger">{unlink.error.message}</p>}
        </ConfirmWindow>
      )}
    </li>
  )
}
