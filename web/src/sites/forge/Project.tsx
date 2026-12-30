import { keepPreviousData, useInfiniteQuery, useQuery, useQueryClient, type UseQueryResult } from "@tanstack/react-query"
import { Check, Eraser, Flag, FlaskConical, MessageSquare, Play, Trash2, Undo2 } from "lucide-react"
import { lazy, type ReactNode, Suspense, useEffect, useRef, useState } from "react"
import { Link, useNavigate, useParams, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { CheckResult, Cleared, FileChange, Me, ProjectDetail, ProjectProgress, ProjectRevision, Range, Release, Revision, TestRun } from "@/api/types"
import { Badge, Button, Input, Label, Loading, nameOf, Note, PageHeader, RankGem, ReadError } from "@/components/ui"
import { LongId } from "@/components/more"
import { fileUrl, isNewest, isOpen, KIND, reviewOrder, runsOnHost, STATE } from "@/lib/forge"
import { leftOf, unitsOf } from "@/lib/next"
import { plural } from "@/lib/course"
import { minute, size } from "@/lib/format"
import { LMSPackage } from "@/shared/CoursePackage"
import type { Go } from "./edit/fields"
import { ClashWindow, readAhead, SaveBar, useWork, type Work } from "./edit/work"
import { CommentList, CommentsWindow, PendingRemarks, type Remarks, useAsk, useRemarks } from "./Comments"
import { Panel } from "./Panel"
import { useForgeAct } from "./act"
import { usePreviewStart } from "./Preview"
import { answerId, Approve, Before, NO_ANSWER, SendBack, typedOf, useGrade, Way } from "./Way"
import { CodeList, Replaces } from "./Code"
import { ConfirmWindow } from "@/components/Window"
import { useTrail } from "@/shared/trail"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"

const LearnerView = lazy(() => import("./LearnerView"))
const Reports = lazy(() => import("./Reports"))
const Changes = lazy(() => import("@/shared/Changes"))
// The YAML reader and the forms load with the Edit tab alone.
const Editor = lazy(() => import("./edit/Editor"))

/** A project's page: where it stands with its one next step, and below that its content, test runs, review and releases. */
export function ForgeProject() {
  const { id = "" } = useParams()
  const at = `/api/forge/projects/${encodeURIComponent(id)}`
  const me = useMe()
  const qc = useQueryClient()
  const detail = useQuery({ queryKey: ["forge", "project", id], retry: false, queryFn: async () => {
    const d = await api<ProjectDetail>(at)
    await readAhead(qc, d)
    return d
  } })
  // One small answer is followed, and the page is read again when that is another one: what someone else saved, tested or
  // approved, and what goes on by itself. It is read after the page, so it is never older. Unsaved work stays as it is.
  const { data: d, refetch } = detail
  const progress = useLive<ProjectProgress>(["forge-progress", id], at + "/progress", { enabled: !!d })
  const shown = useRef(d)
  useEffect(() => { shown.current = d })
  useEffect(() => {
    // A newer event can arrive while the previous detail is in flight. Joining that read would lose the update.
    if (progress.isError) refetch({ cancelRefetch: false })
    else if (progress.data && shown.current && !isNewest(shown.current, progress.data)) refetch({ cancelRefetch: true })
  }, [progress.data, progress.isError, progress.errorUpdatedAt, refetch])
  useTrail(d?.project.kind === "design" ? { name: "Ranges", to: "/forge/ranges" } : undefined, d?.project.title)
  if (!d || !me) {
    return (
      <>
        <PageHeader title="Project" />
        {detail.isError ? <ReadError what="The project" error={detail.error} onRetry={() => detail.refetch()} retrying={detail.isFetching} /> : <Loading what="the project" />}
      </>
    )
  }
  return <Opened key={me.email + d.project.id} d={d} me={me} at={at} detail={detail} />
}

const TABS = [["edit", "Edit"], ["test-runs", "Test runs"], ["review", "Review"], ["releases", "Releases"]] as const
const COURSE_TABS = [...TABS, ["learner", "Learner view"]] as const
type Tab = (typeof COURSE_TABS)[number][0]

/** The project's page, once it is read. */
function Opened({ d, me, at, detail }: { d: ProjectDetail; me: Me; at: string; detail: UseQueryResult<ProjectDetail> }) {
  const [params, setParams] = useSearchParams()
  const w = useWork(d, me, async () => (await detail.refetch()).data)
  const preview = usePreviewStart()
  const [reading, setReading] = useState<"reports" | "comments" | null>(null)
  const remarks = useRemarks(me.email, d)
  const p = d.project
  // Without a tab in the address the page shows the one its next step is on.
  const tabs = p.kind === "course" ? COURSE_TABS : TABS
  const view: Tab = tabs.find(([t]) => t === params.get("tab"))?.[0] ?? (p.state === "review" || p.state === "approved" ? "review" : p.testing ? "test-runs" : "edit")
  const show = (tab?: string) => setParams(tab ? { tab } : {})
  const edit: Go = ({ at, file, line }) => setParams({ tab: "edit", ...(at ? { at } : {}), ...(file ? { file } : {}), ...(line ? { line: String(line) } : {}) })
  const open = d.releases.find(isOpen)
  // The release whose changes this page showed first: another one may take its place while it is being read, and the page
  // follows it through its test runs and back to the review.
  const [read, setRead] = useState<number>()
  if (!open && read) setRead(undefined)
  const unanswered = d.comments.filter((c) => !c.doneBy).length
  const goTo = ({ field, path, line }: { field?: string; path: string; line: number }) => edit(field ? { at: field } : path ? { file: path, line } : {})
  return (
    <>
      <PageHeader title={p.title} line={<>{KIND[p.kind]} · saved by <span className="[overflow-wrap:anywhere]">{nameOf(p.savedBy)}</span>{p.savedByKey && " with an API key"}, <span className="whitespace-nowrap">{minute(p.savedAt)}</span></>}>
        {p.reports > 0 && <Button variant="normal" onClick={() => setReading("reports")}><Flag aria-hidden /> {plural(p.reports, "report")}</Button>}
        {d.comments.length > 0 && view !== "review" && <Button variant="normal" onClick={() => setReading("comments")}><MessageSquare aria-hidden /> {unanswered ? plural(unanswered, "open comment") : "Comments"}</Button>}
        {p.kind === "course" && view !== "learner" && <Button variant="normal" disabled={preview.isPending || w.save.isPending || (!w.dirty && d.problems.length > 0)} onClick={() => (w.dirty ? w.save.mutate("", { onSuccess: (r) => { if (r) preview.mutate(p.id) } }) : preview.mutate(p.id))}><FlaskConical aria-hidden /> {preview.isPending ? "Opening..." : w.dirty ? "Save and preview" : "Preview"}</Button>}
      </PageHeader>
      {detail.isError && <ReadError what="The project" error={detail.error} onRetry={() => detail.refetch()} retrying={detail.isFetching} stale className="mb-4" />}
      {preview.isError && <Note tone="bad" role="alert" className="mb-4">{preview.error.message}</Note>}
      <Way d={d} me={me} at={at} w={w} remarks={remarks} view={view} show={show} fix={() => goTo(d.problems[0])} />
      <nav aria-label="Parts of the project" className="mb-4.5 flex flex-wrap gap-1.5">
        {tabs.map(([t, label]) => <button key={t} type="button" className="chip" aria-pressed={view === t} onClick={() => show(t)}>{label}</button>)}
      </nav>
      {view === "learner" && (
        <Suspense fallback={<Loading what="the learner view" />}>
          <LearnerView key={p.revision} d={d} dirty={w.dirty} busy={preview.isPending || w.save.isPending || detail.isError} start={() => preview.mutate(p.id)} edit={() => show("edit")} />
        </Suspense>
      )}
      {view === "edit" && (
        <>
          <Found d={d} dirty={w.dirty} goTo={goTo} />
          <Suspense fallback={<Loading what="the editor" />}>
            <Editor w={w} go={edit} place={{ at: params.get("at"), file: params.get("file"), line: Number(params.get("line")) }} revisions={<Revisions d={d} at={at} linked={w.linked} dirty={w.dirty} />} remove={<DeleteProject d={d} at={at} onGone={w.discard} />} />
          </Suspense>
        </>
      )}
      {view === "test-runs" && <Testing d={d} open={open} me={me} />}
      {view === "review" && <Reviewing d={d} at={at} open={open} me={me} show={show} w={w} edit={edit} remarks={remarks} read={read} setRead={setRead} />}
      {view === "releases" && <Releases d={d} />}
      <SaveBar w={w} always={view === "edit"} />
      <ClashWindow w={w} />
      {reading === "reports" && <Suspense><Reports at={at} onUnit={(key) => { setReading(null); edit({ at: "unit:" + key }) }} onClose={() => setReading(null)} /></Suspense>}
      {reading === "comments" && <CommentsWindow w={w} go={edit} onClose={() => setReading(null)} />}
    </>
  )
}

/** Under the project's settings: the way out of it. */
function DeleteProject({ d, at, onGone }: { d: ProjectDetail; at: string; onGone: () => void }) {
  const navigate = useNavigate()
  const [asking, setAsking] = useState(false)
  const remove = useForgeAct(() => api(`${at}/delete`, {}), () => { onGone(); navigate(d.project.kind === "design" ? "/forge/ranges" : "/forge/projects", { replace: true }) })
  return (
    <div className="mt-8">
      <Button variant="danger" size="sm" onClick={() => { remove.reset(); setAsking(true) }}><Trash2 aria-hidden /> Delete project</Button>
      {asking && (
        <ConfirmWindow title={`Delete ${d.project.title}?`} action="Delete project" busy={remove.isPending} onConfirm={() => remove.mutate(undefined)} onCancel={() => setAsking(false)}>
          <p>Its files, revisions and releases go for good. One that is live or in use is kept: Guildhall then says why. Only an Admin deletes one that was ever published.</p>
          {remove.isError && <p role="alert" className="mt-2 text-danger">{remove.error.message}</p>}
        </ConfirmWindow>
      )}
    </div>
  )
}

/** Every revision, newest first, a page at a time: what each changed, two of them compared, one brought back, and the old
 * ones cleared. */
function Revisions({ d, at, linked, dirty }: { d: ProjectDetail; at: string; linked: boolean; dirty: boolean }) {
  const newest = d.project.revision
  const pages = useInfiniteQuery({
    queryKey: ["forge", "revisions", d.project.id, newest], initialPageParam: 0, placeholderData: keepPreviousData,
    queryFn: ({ pageParam }) => api<Revision[]>(`${at}/revisions?below=${pageParam}`),
    getNextPageParam: (page) => ((page.at(-1)?.number ?? 1) > 1 ? page.at(-1)!.number : undefined),
  })
  const all = pages.data?.pages.flat() ?? []
  const [compare, setCompare] = useState<{ from: number; to: number } | null>(null)
  const [back, setBack] = useState<Revision | null>(null)
  const restore = useForgeAct((r: Revision) => api<ProjectRevision>(`${at}/restore`, { revision: r.number, base: newest } satisfies ProjectRevision), () => setBack(null))
  const [clearing, setClearing] = useState(false)
  const clear = useForgeAct(() => api<Cleared>(`${at}/clear`, { revision: 0, base: newest } satisfies ProjectRevision), () => { setClearing(false); setCompare(null) })
  const pick = (which: "from" | "to", label: string) => (
    <div>
      <Label htmlFor={`cmp-${which}`} className="mb-1 text-small font-semibold">{label}</Label>
      <select id={`cmp-${which}`} value={compare![which]} onChange={(e) => setCompare({ ...compare!, [which]: Number(e.target.value) })}
        className="input w-auto">
        {which === "from" && <option value={0}>Nothing</option>}
        {all.map((r) => <option key={r.number} value={r.number}>Revision {r.number}</option>)}
        {compare![which] > 0 && !all.some((r) => r.number === compare![which]) && <option value={compare![which]}>Revision {compare![which]}</option>}
      </select>
    </div>
  )
  return (
    <Panel id="revisions-title" title="Revisions">
      {dirty && !linked && all.length > 1 && <p className="mb-2 text-small text-muted">Save or discard your changes before restoring a revision.</p>}
      <ul aria-label="Revisions" className="grid grid-cols-[minmax(0,1fr)]">
        {all.map((r) => (
          <li key={r.number} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line py-1.5 text-small last:border-0">
            <span className="w-8">{r.number}</span>
            <span className="min-w-[min(100%,14rem)] flex-1 [overflow-wrap:anywhere]">
              {r.note || <span className="text-muted">No note</span>}
              <span className="block text-small text-muted">{r.by}{r.byKey && " with an API key"} · {minute(r.at)}{r.commit && <> · commit <LongId id={r.commit} what={`the commit of revision ${r.number}`} /></>}</span>
            </span>
            <Button variant="plain" size="sm" onClick={() => setCompare({ from: r.before, to: r.number })}>Changes<span className="sr-only"> in revision {r.number}</span></Button>
            {!linked && r.number !== newest && <Button variant="plain" size="sm" disabled={dirty} onClick={() => { restore.reset(); setBack(r) }}><Undo2 aria-hidden /> Restore<span className="sr-only"> revision {r.number}</span></Button>}
          </li>
        ))}
      </ul>
      {pages.isPending && <Loading what="the revisions" />}
      {pages.isError && <ReadError what="The revisions" error={pages.error} onRetry={() => pages.refetch()} retrying={pages.isFetching} className="mt-2" />}
      {pages.hasNextPage && (
        <Button variant="normal" size="sm" className="mt-2" disabled={pages.isFetching} onClick={() => pages.fetchNextPage()}>{pages.isFetching ? "Loading..." : "Show older"}</Button>
      )}
      {compare && (
        <section aria-labelledby="compare-title" className="mt-4 border-t border-line pt-3">
          <div className="mb-3 flex flex-wrap items-end gap-3">
            <h3 id="compare-title" className="section-title self-center">Compare</h3>
            {pick("from", "From")}
            {pick("to", "To")}
            <Button variant="plain" size="sm" onClick={() => setCompare(null)}>Close</Button>
          </div>
          <Compared d={d} at={at} {...compare} />
        </section>
      )}
      <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-2 text-small text-muted">
        <span>All of them take {size(d.bytes)}.</span>
        {newest > 1 && <Button variant="plain" size="sm" onClick={() => { clear.reset(); setClearing(true) }}><Eraser aria-hidden /> Clear old revisions</Button>}
        {clear.data && <p role="status" className="text-green">{clear.data.revisions ? `Cleared ${plural(clear.data.revisions, "revision")}, ${size(clear.data.bytes)}.` : "Nothing to clear: each one left is needed."}</p>}
      </div>
      {clearing && (
        <ConfirmWindow title="Clear old revisions?" action="Clear old revisions" busy={clear.isPending} safeFirst onConfirm={() => clear.mutate(undefined)} onCancel={() => setClearing(false)}>
          <p>They go for good, with the files only they have: nobody can compare or restore them any more. The newest one stays, and so do those of a release and those that show who made what.</p>
          {clear.isError && <p role="alert" className="mt-2 text-danger">{clear.error.message}</p>}
        </ConfirmWindow>
      )}
      {back && (
        <ConfirmWindow title={`Restore revision ${back.number}?`} action="Restore" tone="primary" busy={restore.isPending} onConfirm={() => restore.mutate(back)} onCancel={() => setBack(null)}>
          <p>Its files become revision {newest + 1}. Nothing is lost: every revision there is stays.</p>
          {restore.isError && <p role="alert" className="mt-2 text-danger">{restore.error.message}</p>}
        </ConfirmWindow>
      )}
    </Panel>
  )
}

/** What a revision changed never changes, so it is read once. */
const useCompare = (at: string, from: number, to: number) =>
  useQuery({ queryKey: ["forge-compare", at, from, to], queryFn: () => api<FileChange[]>(`${at}/compare?from=${from}&to=${to}`), staleTime: Infinity, gcTime: 60_000 })

/** The files that differ between two revisions, from 0 being nothing. */
function Compared({ d, at, from, to, remarks }: { d: ProjectDetail; at: string; from: number; to: number; remarks?: ReturnType<typeof useAsk> }) {
  const changes = useCompare(at, from, to)
  const { id, kind } = d.project
  if (changes.isError) return <ReadError what="The changes" error={changes.error} onRetry={() => changes.refetch()} retrying={changes.isFetching} />
  if (!changes.data) return <Loading what="the changes" />
  return (
    <Suspense fallback={<Loading what="the changes" />}>
      <Changes key={`${from}-${to}`} changes={reviewOrder(kind, changes.data)} runs={(p) => runsOnHost(kind, p)} remarks={remarks} link={(p, side) => fileUrl(id, side === "before" ? from : to, p)} />
    </Suspense>
  )
}

/** What keeps the newest revision from being tested and published, over the editor, and what is only good to know. */
function Found({ d, dirty, goTo }: { d: ProjectDetail; dirty: boolean; goTo: (x: ProjectDetail["problems"][0]) => void }) {
  return (
    <>
      {d.problems.length > 0 && (
        <section aria-label="What to fix" className="mb-4.5">
          {dirty && <p className="mb-2 text-small text-muted">Found in what was saved last. Save to check again.</p>}
          <ul aria-label="Problems" className="grid grid-cols-[minmax(0,1fr)] gap-2">
            {d.problems.map((x, i) => (
              <li key={i}>
                <Note tone="bad">
                  <p className="[overflow-wrap:anywhere]">{x.message}</p>
                  {(x.path || x.line > 0) && <p className="font-mono text-small [overflow-wrap:anywhere] text-muted">{[x.path, x.line > 0 && `line ${x.line}`, x.unit].filter(Boolean).join(", ")}</p>}
                  {x.needs && <p className="mt-1 text-small">Publish that Range design first, then this Course.</p>}
                  {(x.path || x.field) && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => goTo(x)}>{x.field ? "Go to it" : "Open the file"}<span className="sr-only"> {x.field ?? x.path}</span></Button>}
                </Note>
              </li>
            ))}
          </ul>
        </section>
      )}
      {d.warnings.length > 0 && (
        <details className="mb-4.5 text-small">
          <summary className="w-fit cursor-pointer font-semibold text-muted">Good to know ({d.warnings.length})</summary>
          <ul aria-label="Good to know" className="mt-1.5 grid list-disc gap-1 pl-4 [overflow-wrap:anywhere]">{d.warnings.map((w) => <li key={w}>{w}</li>)}</ul>
        </details>
      )}
    </>
  )
}

/** The test runs of the release on its way. The page's next step starts the first one of each. */
function Testing({ d, open: r, me }: { d: ProjectDetail; open?: Release; me: Me }) {
  const design = d.project.kind === "design"
  const units = !r ? [] : design ? [""] : unitsOf(r)
  const waits = !!r && r.code.length > 0 && !r.codeBy
  const canTest = !waits && (r?.state === "testing" || r?.state === "review")
  const old = !!r && r.revision !== d.project.revision
  return (
    <Panel id="tests-title" title="Test runs">
      <p className="mb-3 max-w-prose text-small text-muted">
        {!d.testUnits && !units.length ? "Nothing in this Course runs on a Range, so there is nothing to test. Try it with Preview."
          : design ? "A test run deploys this Range design as a Range of your own. It passes when the deploy finishes."
            : "A test run launches a Range Unit as a Range of your own. Every Check has to fail on the untouched Range, but for one that says what must not happen, and all have to pass once you did the exercise."}
      </p>
      {old && units.length > 0 && <Note tone="warn" className="mb-3">These are of an older revision. What you saved since is tested anew.</Note>}
      {r && waits && <div className="mb-3"><p className="mb-1.5 text-small">It puts new code onto the Ludus server, and an Admin lets that in first:</p><CodeList code={r.code} /><Replaces of={r.replaces} test /></div>}
      {r && units.length > 0 && (
        <ul className="grid grid-cols-[minmax(0,1fr)] gap-3" aria-label="Test runs">
          {units.map((u) => <UnitTest key={u} r={r} unit={u} runs={r.tests.filter((t) => t.unit === u)} me={me} canTest={canTest} lead={!old && r.state === "testing" && leftOf(r)[0] === u} />)}
        </ul>
      )}
    </Panel>
  )
}

const StateBadge = ({ r }: { r: Release }) => <Badge tone={STATE[r.state]?.[1] ?? "dim"}>{STATE[r.state]?.[0] ?? r.state}</Badge>

const TEST: Record<string, [string, "ok" | "warn" | "bad" | "info" | "dim"]> = {
  launching: ["Launching", "info"], grading: ["Grading", "info"], solve: ["Waiting for your solution", "warn"], passed: ["Passed", "ok"], failed: ["Failed", "bad"],
}

/** One Range Unit's test run, or the Range design's. lead: the page's next step starts it. */
function UnitTest({ r, unit, runs, me, canTest, lead }: { r: Release; unit: string; runs: TestRun[]; me: Me; canTest: boolean; lead: boolean }) {
  const t = runs[0] // one's own newest, else anyone's; another one is what the approval counts
  const counted = runs[1]
  const own = t?.by === me.email
  const run = useForgeAct(() => api<Range>(`/api/forge/releases/${r.id}/test`, { unit, workstation: "" }))
  const design = unit === ""
  const range = t?.rangeId || (t ? 0 : run.data?.id)
  const end = useForgeAct(() => api(`/api/forge/ranges/${range}/destroy`, {}))
  const [label, tone] = t ? TEST[t.state] ?? [t.state, "dim"] : ["No test run", "dim" as const]
  const busy = own && (t.state === "launching" || t.state === "grading")
  return (
    <li className="rounded-md border border-line bg-control p-3">
      <div className="flex flex-wrap items-center gap-2.5">
        <b className="min-w-0 flex-1 [overflow-wrap:anywhere]">{design ? "The Range design" : unit}</b>
        <Badge tone={tone}>{label}</Badge>
        {!!range && <Button asChild variant="plain" size="sm"><Link to={`/ranges?range=${range}`}>Open its Range<span className="sr-only">{!design && ` for ${unit}`}</span></Link></Button>}
        {canTest && (t || !lead) && <Button variant="normal" size="sm" disabled={busy || run.isPending} onClick={() => run.mutate(undefined)}><Play aria-hidden /> {run.isPending ? "Launching..." : own ? "Test again" : "Start a test run"}<span className="sr-only">{!design && ` of ${unit}`}</span></Button>}
      </div>
      {t?.by && <p className="mt-1 text-small text-muted">Started by {t.by} at {minute(t.at)}</p>}
      {counted && <p className="mt-1 text-small">The approval counts the run {counted.by} started at {minute(counted.at)}: {counted.state === "passed" ? <span className="text-green">passed</span> : <span className="text-danger">failed{counted.problem && `. ${counted.problem}`}</span>}</p>}
      {!!range && t?.rangeEnds && (
        <p className="mt-1 flex flex-wrap items-center gap-x-2 text-small text-muted">
          <span>Its Range goes by itself at {minute(t.rangeEnds)}.</span>
          <Button variant="plain" size="sm" disabled={end.isPending} onClick={() => end.mutate(undefined)}><Trash2 aria-hidden /> {end.isPending ? "Destroying..." : "Destroy it now"}<span className="sr-only">{!design && ` (${unit})`}</span></Button>
        </p>
      )}
      {end.isError && <Note tone="bad" role="alert" className="mt-2">{end.error.message}</Note>}
      {t && t.untouched.length > 0 && <Results t={t} />}
      {t?.state === "failed" && (t.problem || t.untouched.length === 0) && <Note tone="bad" className="mt-2">{t.problem || "The Range was gone before its Checks were graded."} Start another test run.</Note>}
      {t?.state === "solve" && (t.mine ? <Solve t={t} /> : <p className="mt-2 text-small">{nameOf(t.by)} does the solution on its Range, and has it graded.</p>)}
      {run.isError && <Note tone="bad" role="alert" className="mt-2">{run.error.message}</Note>}
    </li>
  )
}

/** A Check with any other reason was not compared: it could not be run, which proves nothing. */
const notRun = (c: CheckResult) => !c.passed && !!c.reason && c.reason !== NO_ANSWER

/** What each Check said on the untouched Range, where it has to fail, and after the solution, where it has to pass. */
function Results({ t }: { t: TestRun }) {
  const cell = (ok: boolean, text: string, why?: ReactNode) => <><Badge tone={ok ? "ok" : "bad"}>{text}</Badge>{why && <span className="mt-0.5 block [overflow-wrap:anywhere] text-muted">{why}</span>}</>
  return (
    <ul aria-label={`Checks of ${t.unit}`} className="mt-2.5 text-small">
      {t.untouched.map((u) => {
        const s = t.solved.find((x) => x.key === u.key)
        return (
          <li key={u.key} className="grid items-start gap-x-4 gap-y-1.5 border-t border-line py-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)_minmax(0,1.5fr)]">
            <b className="[overflow-wrap:anywhere]">{u.key}</b>
            <div><span className="text-muted">Untouched: </span>{notRun(u) ? cell(false, "Could not be run", u.reason) : u.meant ? cell(true, "Passes untouched, as meant") : cell(!u.passed, u.passed ? "Passed: it proves nothing" : "Failed, as it must")}</div>
            <div><span className="text-muted">Solved: </span>{!s ? "-" : cell(s.passed, s.passed ? "Passed" : "Failed", !s.passed && <>{s.reason}{s.found && <> Found <span className="font-mono">{s.found}</span>.</>}{s.expected && <> Expected <span className="font-mono">{s.expected}</span>.</>}</>)}</div>
          </li>
        )
      })}
    </ul>
  )
}

/** The Author did the solution on the Range: their typed answers, and the second grading. */
function Solve({ t }: { t: TestRun }) {
  const grade = useGrade()
  const typed = typedOf(t)
  return (
    <form className="mt-3 border-t border-line pt-3" onSubmit={(e) => { e.preventDefault(); grade.mutate({ t, answers: Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string> }) }}>
      <p className="text-small">The untouched Range is as it should be. Now do the exercise there, as a learner would{typed.length > 0 && ", type the answers it asks for"}, and have it graded.</p>
      {typed.map((c) => (
        <div key={c.key} className="mt-2.5 max-w-md">
          <Label htmlFor={answerId(t, c.key)} className="mb-1.5 text-small font-semibold">Answer to {c.key}</Label>
          <Input id={answerId(t, c.key)} name={c.key} required autoComplete="off" spellCheck={false} className="font-mono" />
        </div>
      ))}
      {typed.length > 0 && <Button type="submit" variant="normal" className="mt-3" disabled={grade.isPending}><Check aria-hidden /> {grade.isPending ? "Grading..." : "Grade"}<span className="sr-only"> {t.unit}</span></Button>}
      {grade.isError && <Note tone="bad" role="alert" className="mt-2">{grade.error.message}</Note>}
    </form>
  )
}

/** What changed since the live release, and for who may approve it everything they decide on. */
function Reviewing({ d, at, open, me, show, w, edit, remarks, read, setRead }: { d: ProjectDetail; at: string; open?: Release; me: Me; show: (tab?: string) => void; w: Work; edit: Go; remarks: Remarks; read?: number; setRead: (id: number) => void }) {
  // What is not sent yet has nobody deciding on it: then these are the changes as they are.
  const r = open && open.state !== "testing" ? open : undefined
  useEffect(() => { if (r && !read) setRead(r.id) }, [r, read, setRead])
  const asking = useAsk(r, remarks)
  const [back, setBack] = useState(false)
  const from = r ? r.since : d.releases.find((x) => x.number === d.project.live && x.publishedAt)?.revision ?? 0
  const to = r?.revision ?? d.project.revision
  const seen = useCompare(at, from, to).isSuccess
  const changes = (
    <Panel id="changes-title" title={from ? "Changes since the live release" : "Every file"}>
      {from === to ? <p className="text-small text-muted">Nothing changed since.</p> : <Compared d={d} at={at} from={from} to={to} remarks={r && r.submittedBy !== me.email ? asking : undefined} />}
      {asking.window}
    </Panel>
  )
  if (!r) return changes
  const mine = r.submittedBy === me.email
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 xl:grid-cols-[minmax(0,1fr)_minmax(340px,0.45fr)]">
      {changes}
      <div className="grid min-w-0 gap-4.5 xl:sticky xl:top-19">
        <Panel id="review-title" title={<>Release {r.number}</>}>
          <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-small [&>dd]:[overflow-wrap:anywhere] [&>dt]:text-muted">
            <dt>Files</dt><dd>revision {r.revision}{r.since ? `, since revision ${r.since}` : ", the first release"}</dd>
            <dt>Digest</dt><dd><LongId id={r.digest} what="the digest" keep={16} /></dd>
            <dt>Made by</dt><dd>{r.makers.join(", ")}</dd>
            <dt>Sent by</dt><dd>{r.submittedBy}</dd>
            {r.reviewer && <><dt>Requested reviewer</dt><dd>{r.reviewer}</dd></>}
            {r.note && <><dt>Note</dt><dd className="whitespace-pre-wrap">{r.note}</dd></>}
            <dt>Test runs</dt><dd>{r.untested ? <span className="text-gold">{r.untested}</span> : r.kind === "design" || r.tests.length ? `all passed, run by ${[...new Set(r.tests.filter((t) => t.counts).map((t) => nameOf(t.by)))].join(", ")}` : "none needed"}</dd>
            {r.approvedBy && <><dt>Approved by</dt><dd>{r.approvedBy}{r.reason && <>: {r.reason}</>}</dd></>}
          </dl>
          <Before d={d} r={r} />
          {!!read && read !== r.id && !r.whyNot && (
            <Note tone="warn" role="alert" className="mt-3">
              <p>This is another release than the one you were reading, which it replaced. Nothing was approved: read its changes first.</p>
              <Button variant="normal" size="sm" className="mt-1.5" onClick={() => setRead(r.id)}>I read them</Button>
            </Note>
          )}
          {remarks.list.length > 0 && !r.whyNot && r.state === "review" && <Note tone="warn" className="mt-3">{plural(remarks.list.length, "comment")} of yours {remarks.list.length === 1 ? "is" : "are"} not sent: only sending it back sends {remarks.list.length === 1 ? "it" : "them"}.</Note>}
          {!mine && <PendingRemarks remarks={remarks} d={d} r={r} />}
          {r.state === "review" && read === r.id && !r.whyNot
            ? <Approve key={r.id} d={d} r={r} ready={seen} action={["Approve and publish", "Publishing..."]} onDone={() => { remarks.clear(); show() }}>{!mine && <Button type="button" variant="normal" onClick={() => setBack(true)}><Undo2 aria-hidden /> Send it back</Button>}</Approve>
            : !mine && <Button variant="normal" className="mt-3" onClick={() => setBack(true)}><Undo2 aria-hidden /> Send it back</Button>}
          {back && <SendBack d={d} r={r} remarks={remarks} onClose={() => setBack(false)} />}
        </Panel>
        {d.comments.length > 0 && <Panel id="comments-title" title="Comments so far"><CommentList w={w} go={edit} /></Panel>}
      </div>
    </div>
  )
}

const RELEASES = 20

/** Every release there was, the newest first. */
function Releases({ d }: { d: ProjectDetail }) {
  const [max, setMax] = useState(RELEASES)
  return (
      <Panel id="releases-title" title="Releases">
        {d.releases.length === 0 && <p className="text-small text-muted">No release yet.</p>}
        <ul aria-label="Releases" className="grid grid-cols-[minmax(0,1fr)]">
          {d.releases.slice(0, max).map((r) => (
            <li key={r.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line py-2 text-small last:border-0">
              {/* A release that never went live gives its number back, to the next one. */}
              <b className="w-20">{r.publishedAt || isOpen(r) ? `Release ${r.number}` : "Unreleased"}</b>
              <StateBadge r={r} />
              <RankGem rank={r.rank} small />
              <span className="min-w-[min(100%,14rem)] flex-1 text-small [overflow-wrap:anywhere] text-muted">
                Revision {r.revision} · made {minute(r.createdAt)}
                {r.approvedBy && <> · approved by {r.approvedBy}</>}{r.publishedAt && <> · {r.state === "published" ? "live since" : "went live"} {minute(r.publishedAt)}</>}
                {r.reason && <span className="block">{r.state === "returned" ? "Sent back" : "Approved without passed test runs"}: {r.reason}</span>}
              </span>
              {r.exports && <LMSPackage id={r.courseId} name={`${r.slug}-release-${r.number}-lms.zip`} what={`release ${r.number}`} />}
            </li>
          ))}
        </ul>
        {d.releases.length > max && <Button variant="normal" size="sm" className="mt-2" onClick={() => setMax(max + RELEASES)}>Show {Math.min(RELEASES, d.releases.length - max)} more</Button>}
      </Panel>
  )
}
