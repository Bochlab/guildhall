import { FilePlus, FileText, GitBranch, History, MessageSquare, Network, Plus, Settings, Trash2 } from "lucide-react"
import { type ReactNode, useContext, useEffect, useRef, useState } from "react"
import { Link } from "react-router"
import { Badge, Button, Input, Loading, Note, ReadError } from "@/components/ui"
import { whereNow } from "@/lib/comments"
import { KIND_WORD } from "@/lib/course"
import { fileUrl } from "@/lib/forge"
import { FormField } from "@/shared/Form"
import { FormWindow } from "@/components/Window"
import { CommentsHere } from "../Comments"
import { Panel } from "../Panel"
import { CodeArea } from "./code"
import { CourseSettings, NewUnit, UnitView, unitKind } from "./Course"
import { DesignFrame, DesignSettings, NetworkView, NewVM, shortName, useDesign, VMView } from "./Design"
import { Editing, focusOn, type Go, RefusedNote, type Shared, Undo, useIds, useYaml, type Yaml } from "./fields"
import { UploadFiles } from "./upload"
import { rootOf, useText, type Work } from "./work"
import { BY_HAND } from "./yaml"

// The Draft step: the outline of a Course or a Range design on the left, one part of it open beside it. Everything it
// changes is text of the project's files, kept by work.tsx. Only this step loads it.

type Place = { at: string | null; file: string | null; line: number }
/** revisions and remove belong to the project's page: remove goes under its settings. */
type Side = { w: Work; place: Place; revisions: ReactNode; remove: ReactNode }

export default function Editor({ go, ...side }: Side & { go: Go }) {
  const { w } = side
  const [refused, setRefused] = useState<Shared["refused"]>(null)
  const [removed, setRemoved] = useState<Shared["removed"]>(null)
  const wanted = useRef("")
  useEffect(() => {
    const e = wanted.current && document.getElementById(wanted.current)
    if (e) { wanted.current = ""; focusOn(e) }
  })
  return (
    <Editing.Provider value={{ w, go: (to) => { setRefused(null); go(to) }, refused, setRefused, removed, setRemoved, focus: (at) => { wanted.current = at } }}>
      {w.d.source && (
        <Note tone="info" className="mb-4.5">
          <GitBranch className="mr-1 inline size-4" aria-hidden />It comes from <span className="font-mono [overflow-wrap:anywhere]">{w.d.source.url}</span>, so it is read-only here. Change it in Git and pull, or unlink the repository, under <Link to="/forge/projects" className="font-semibold underline">Projects</Link>.
        </Note>
      )}
      {w.d.project.kind === "design" ? <Design {...side} /> : <Course {...side} />}
    </Editing.Provider>
  )
}

/** The outline beside the open part. A Range design's VM has the map there too, so DesignFrame places both. */
const BESIDE = "grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[14.5rem_minmax(0,1fr)]"

type Entry = { at: string; title: string; what?: string; problem?: boolean; comments?: number; icon?: ReactNode }

/** row: beside the open YAML it is one row without the VMs, which the map names. */
function Outline({ what, entries, here, go, add, row }: { row?: boolean; what: string; entries: Entry[]; here: string; go: Go; add?: { label: string; run: () => void } }) {
  const line = (e: Entry) => (
    <li key={e.at}>
      <button type="button" aria-current={e.at === here ? "true" : undefined} onClick={() => go({ at: e.at })}
        className="flex w-full items-start gap-2 rounded px-2 py-1.5 text-left text-small text-muted hover:bg-hover hover:text-ink aria-[current]:text-ink">
        {e.icon}
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><span className="font-semibold">{e.title}</span>{e.what && <span className="block text-small text-muted">{e.what}</span>}</span>
        {!!e.comments && <Badge tone="warn"><MessageSquare aria-hidden /> {e.comments}<span className="sr-only"> open {e.comments === 1 ? "comment" : "comments"}</span></Badge>}
        {e.problem && <Badge tone="bad">Problem</Badge>}
      </button>
    </li>
  )
  const own = entries.filter((e) => /\/\d+$/.test(e.at)), rest = entries.filter((e) => !own.includes(e))
  return (
    <nav aria-label={what} className={"units panel p-0 lg:sticky lg:top-19" + (row ? " halved:relative halved:top-0" : "")}>
      <div className={"p-4.5 lg:max-h-[calc(100dvh-6rem)] lg:overflow-y-auto" + (row ? " halved:flex halved:flex-wrap halved:items-center halved:gap-x-2 halved:px-3 halved:py-2" : "")}>
      <h2 className={"section-title mb-2" + (row ? " halved:hidden" : "")}>{what}</h2>
      {own.length > 0 && <ol aria-label={what} className={"-mx-1.5 grid grid-cols-[minmax(0,1fr)]" + (row ? " halved:hidden" : "")}>{own.map(line)}</ol>}
      {add && <Button variant="normal" size="sm" className={"mt-1.5" + (row ? " halved:mt-0" : "")} onClick={add.run}><Plus aria-hidden /> {add.label}</Button>}
      <ul className={"-mx-1.5 mt-2.5 grid grid-cols-[minmax(0,1fr)] border-t border-line pt-2" + (row ? " halved:m-0 halved:flex halved:flex-wrap halved:border-0 halved:p-0" : "")}>{rest.map(line)}</ul>
      </div>
    </nav>
  )
}

const ICON = "mt-0.5 size-4 flex-none"
const LAST: Entry[] = [
  { at: "files", title: "Files", icon: <FileText className={ICON} aria-hidden /> },
  { at: "revisions", title: "Revisions", icon: <History className={ICON} aria-hidden /> },
]

/** The open part of the project. When another one opens, or Check leads to a field, focus goes there. */
function Part({ at, ready, children }: { at: string; ready: boolean; children: ReactNode }) {
  const seen = useRef<string | null>(null)
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!ready || seen.current === at) return
    const opening = seen.current === null
    seen.current = at
    if (document.activeElement?.closest("[data-undo]")) return // where something was just removed
    if (document.activeElement?.closest("[data-map], .cm-editor")) return // picked on the map, which stays in sight, or at the line that was asked for
    if (opening && at.split("/").length < 3) return
    for (let id = at; id; id = id.replace(/\/?[^/]*$/, "")) {
      const e = document.getElementById(id)
      if (e) return focusOn(e)
    }
    // A unit begins with what the learner reads, and has its settings after it.
    const title = at.startsWith("units/") ? box.current?.querySelector("h2") : document.getElementById("item-title")
    if (!title) return
    title.tabIndex = -1
    title.focus({ preventScroll: true })
    // Where the form is below the outline, to its top, clear of the bar over the page.
    const { top } = title.getBoundingClientRect()
    if (top < 110 || top > innerHeight - 200) window.scrollBy(0, top - 110)
  }, [at, ready])
  return <div ref={box} className="min-w-0">{children}</div>
}

/** Why there is no form, and the file instead. */
function NoForm({ y, go }: { y: Yaml; go: Go }) {
  if (y.q.isError) return <ReadError what="The file" error={y.q.error} onRetry={() => y.q.refetch()} retrying={y.q.isFetching} />
  if (y.text === undefined && !y.gone) return <Loading what="the project" />
  return (
    <Panel id="item-title" title="Files">
      <Note tone="warn">
        <p>{y.gone ? <><span className="font-mono">{y.file}</span> is not there, so there is no form for it.</> : y.text === null ? <><span className="font-mono">{y.file}</span> is too large or not text.</> : <>The forms cannot read <span className="font-mono">{y.file}</span>. {y.error}</>}</p>
        <Button variant="normal" size="sm" className="mt-1.5" onClick={() => go({ file: y.file, line: y.line })}>Open the file{y.line ? ", line " + y.line : ""}</Button>
      </Note>
    </Panel>
  )
}

const listOf = (v: unknown) => (Array.isArray(v) ? v as unknown[] : [])
const field = (v: unknown, k: string) => (v && typeof v === "object" && k in v ? String((v as Record<string, unknown>)[k] ?? "") : "")

/** The files a unit names, from the project's folder. */
const filesOf = (u: unknown) => (u && typeof u === "object" ? Object.values(u).filter((v): v is string => typeof v === "string" && /^[^\s]+\.md$/.test(v)) : [])

function Course({ w, place: asked, revisions, remove }: Side) {
  const { go } = useContext(Editing)
  const y = useYaml(rootOf(w.d) + "course.yml")
  const [adding, setAdding] = useState(false)
  const units = listOf(y.get(["units"]))
  const clean = !w.drafts[y.file]
  // A link may name a unit by its key, as what learners reported does: its place in the list is another day by day.
  const named = asked.at?.startsWith("unit:") ? units.findIndex((u) => "unit:" + field(u, "key") === asked.at) : -1
  const place = asked.at?.startsWith("unit:") ? { ...asked, at: named < 0 ? null : "units/" + named } : asked
  const here = view(place, units.length ? "units/0" : "settings", !!y.data)
  const i = Number(here.split("/")[1])
  const ids = useIds(units.map((u) => field(u, "key")))
  return (
    <div className={BESIDE}>
      <Outline what="Units" here={here} go={go} add={w.linked || !y.data ? undefined : { label: "Add a unit", run: () => setAdding(true) }} entries={[
        ...units.map((u, k) => ({ at: "units/" + k, title: u === BY_HAND ? "Unit " + (k + 1) : field(u, "title") || field(u, "key") || "No title", what: u === BY_HAND ? "Written by hand" : KIND_WORD[unitKind(u)] ?? unitKind(u), problem: clean && w.d.problems.some((p) => p.field?.startsWith("units/" + k + "/") || p.field === "units/" + k), comments: w.d.comments.filter((c) => !c.doneBy && (c.unit === field(u, "key") || filesOf(u).includes(c.path.slice(rootOf(w.d).length)))).length })),
        { at: "settings", title: "Course settings", icon: <Settings className={ICON} aria-hidden />, problem: clean && w.d.problems.some((p) => p.field && !p.field.startsWith("units/")) }, ...LAST]} />
      <Part at={place.at ?? here} ready={!!y.data}>
        {here === "settings" ? <CommentsHere w={w} go={go} whole /> : units[i] ? <CommentsHere key={ids[i]} w={w} go={go} unit={field(units[i], "key")} files={filesOf(units[i])} /> : null}
        {here === "files" ? <Files w={w} place={place} go={go} /> : here === "revisions" ? revisions : !y.data ? <NoForm y={y} go={go} /> : (
          <fieldset disabled={w.linked} className="min-w-0">
            <RefusedNote />
            <Undo y={y} list={["units"]} go={go} />
            {here === "settings" || !units[i] ? <CourseSettings y={y} /> : <UnitView key={ids[i]} y={y} i={i} n={units.length} />}
          </fieldset>
        )}
        {here === "settings" && remove}
      </Part>
      {adding && <NewUnit y={y} after={here.startsWith("units/") ? i : units.length - 1} onClose={() => setAdding(false)} />}
    </div>
  )
}

function Design({ w, place, revisions, remove }: Side) {
  const { go } = useContext(Editing)
  const x = useDesign(w)
  const [adding, setAdding] = useState(false)
  const [yaml, setYaml] = useState(false)
  const clean = !w.drafts[x.config.file]
  // The range config may say nothing while it is typed. Only without its text is there no form.
  const broken = !x.main.data ? x.main : typeof x.config.text !== "string" ? x.config : undefined
  const here = view(place, x.vms.length ? "ludus/0" : "settings", !broken)
  const i = Number(here.split("/")[1])
  const ids = useIds(x.vms.map((v) => field(v, "vm_name")))
  const bad = (f: string) => clean && w.d.problems.some((p) => p.field?.startsWith(f))
  const form = here !== "files" && here !== "revisions" && !broken
  const outline = (
    <Outline row={yaml && form} what="VMs" here={here} go={go} add={w.linked || !x.config.data ? undefined : { label: "Add a VM", run: () => setAdding(true) }} entries={[
      ...x.vms.map((v, k) => ({ at: "ludus/" + k, title: v === BY_HAND ? "VM " + (k + 1) : shortName(field(v, "vm_name")) || "No name", what: v === BY_HAND ? "Written by hand" : field(v, "template"), problem: bad("ludus/" + k + "/") })),
      { at: "network", title: "Network", icon: <Network className={ICON} aria-hidden />, problem: bad("network") },
      { at: "settings", title: "Range design settings", icon: <Settings className={ICON} aria-hidden />, problem: w.d.problems.some((p) => p.path === x.main.file) && !w.drafts[x.main.file] }, ...LAST]} />
  )
  return (
    <div className={form ? "" : BESIDE}>
      {!form && outline}
      <Part at={place.at ?? here} ready={!broken}>
        {here === "settings" && <CommentsHere w={w} go={go} whole />}
        {here === "files" ? <Files w={w} place={place} go={go} /> : here === "revisions" ? revisions : broken ? <NoForm y={broken} go={go} /> : (
          <>
            <RefusedNote />
            <DesignFrame x={x} open={yaml} setOpen={setYaml} outline={outline} at={here.startsWith("ludus/") ? ["ludus", i] : here === "network" ? ["network"] : []}>
              <fieldset disabled={w.linked} className="min-w-0">
                <Undo y={x.config} list={["ludus"]} go={go} />
                {here === "network" ? <NetworkView x={x} /> : here === "settings" || !x.vms[i] ? <DesignSettings x={x} /> : <VMView key={ids[i]} x={x} i={i} n={x.vms.length} />}
              </fieldset>
            </DesignFrame>
          </>
        )}
        {here === "settings" && remove}
      </Part>
      {adding && <NewVM x={x} onClose={() => setAdding(false)} />}
    </div>
  )
}

/** Which part a place is in. Without the form's file, everything but the files is that. */
function view({ at, file }: Place, first: string, form: boolean) {
  if (file || at === "files") return "files"
  if (at === "revisions") return at
  if (!at) return form ? first : "settings"
  return /^(units|ludus)\/\d+/.exec(at)?.[0] ?? (at.startsWith("network") ? "network" : "settings")
}

const FILES = 100

/** Every file of the project, with what is not saved yet, and one of them open as text. */
function Files({ w, place, go }: { w: Work; place: Place; go: Go }) {
  const [search, setSearch] = useState("")
  const [max, setMax] = useState(FILES)
  const [making, setMaking] = useState(false)
  const paths = [...new Set([...w.d.files.map((f) => f.path), ...Object.keys(w.drafts)])].sort()
  const found = paths.filter((p) => p.toLowerCase().includes(search.trim().toLowerCase()))
  const here = place.file ?? paths[0]
  const state = (p: string) => { const x = w.drafts[p]; return x && (x.text === null ? "Deleted" : x.was ? "Changed" : "New") }
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 xl:grid-cols-[minmax(0,1fr)_18.75rem]">
      <Panel id="files-title" title="Files" className="xl:order-2">
        <div className="mb-2 flex flex-wrap items-center gap-2">
          <Input type="search" aria-label="Filter files" placeholder="Filter files" className="min-w-32 flex-1" value={search} onChange={(e) => { setSearch(e.target.value); setMax(FILES) }} />
          {!w.linked && <Button variant="normal" size="sm" onClick={() => setMaking(true)}><FilePlus aria-hidden /> New file</Button>}
          {!w.linked && <UploadFiles w={w} root={rootOf(w.d)} onDone={(p) => go({ file: p })} />}
        </div>
        <ul aria-label="Files" className="-mx-1 grid max-h-[60dvh] grid-cols-[minmax(0,1fr)] overflow-y-auto p-1 [scrollbar-color:var(--border)_transparent] [scrollbar-width:thin]">
          {found.slice(0, max).map((p) => (
            <li key={p}>
              <button type="button" aria-current={p === here ? "true" : undefined} onClick={() => go({ file: p })}
                className="flex w-full items-center gap-2 rounded px-2 py-1 text-left font-mono text-small text-muted hover:bg-hover hover:text-ink aria-[current]:bg-active aria-[current]:text-ink">
                <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{p}</span>{state(p) && <Badge tone="warn">{state(p)}</Badge>}
              </button>
            </li>
          ))}
        </ul>
        <p className="mt-2 text-small text-muted">Showing {Math.min(max, found.length)} of {paths.length}</p>
        {found.length > max && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => setMax(max + FILES)}>Show {Math.min(FILES, found.length - max)} more</Button>}
      </Panel>
      {here ? <div className="min-w-0 xl:order-1"><CommentsHere key={here} w={w} go={go} file={here} /><OneFile key={here} w={w} path={here} line={place.line} /></div> : <Panel id="item-title" title="File"><p className="text-small text-muted">No files.</p></Panel>}
      {making && (
        <FormWindow title="New file" line="It is part of the project once you save." action="Create file" onCancel={() => setMaking(false)}
          error={null} onSubmit={(v) => { const p = v.path.trim(); if (!paths.includes(p)) w.set(p, ""); setMaking(false); go({ file: p }) }}>
          <FormField name="path" label="Path" defaultValue={rootOf(w.d)} autoComplete="off" hint="A path that is there already opens that file." />
        </FormWindow>
      )}
    </div>
  )
}

function OneFile({ w, path, line }: { w: Work; path: string; line: number }) {
  const t = useText(w, path)
  const marks = w.d.comments.flatMap((c) => (c.path === path && c.line && !c.doneBy && typeof t.text === "string" ? [whereNow(t.text, c.line, c.about)] : []))
  const url = fileUrl(w.d.project.id, w.d.project.revision, path)
  const f = t.saved
  return (
    <Panel id="item-title" title="File">
      <div className="mb-2 flex flex-wrap items-center gap-2">
        <b className="min-w-[min(100%,12rem)] flex-1 font-mono text-small [overflow-wrap:anywhere]">{path}</b>
        {f && <Button asChild variant="plain" size="sm"><a href={url} download>Download<span className="sr-only"> {path} as it was saved</span></a></Button>}
        {!w.linked && !t.gone && <Button variant="plain" size="sm" onClick={() => w.set(path, null)}><Trash2 aria-hidden /> Delete<span className="sr-only"> {path}</span></Button>}
      </div>
      {t.gone ? (
        <Note tone="info">
          <p>{w.drafts[path] ? "It is deleted when you save. The revisions before keep it." : "It is not in the newest revision."}</p>
          {w.drafts[path] && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => w.undo(path)}>Bring it back</Button>}
        </Note>
      ) : t.q.isError ? <ReadError what="The file" error={t.q.error} onRetry={() => t.q.refetch()} retrying={t.q.isFetching} />
        : t.text === undefined ? <Loading what="the file" />
          : t.text !== null ? <CodeArea label={path} value={t.text ?? ""} set={w.linked ? undefined : (v) => w.set(path, v)} line={line} marks={marks} />
            : <>
              {/\.(png|jpe?g|gif|webp)$/i.test(path) && <img src={url} alt={"The picture " + path} className="mb-2 max-h-96 max-w-full rounded-md border" />}
              <p className="text-small text-muted">Not text, or too large to show here: {f?.size.toLocaleString("en")} bytes, SHA-256 <span className="font-mono">{f?.sha256.slice(0, 12)}</span>.</p>
            </>}
    </Panel>
  )
}
