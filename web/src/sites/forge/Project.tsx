import { keepPreviousData, useInfiniteQuery, useQuery, useQueryClient, type UseQueryResult } from "@tanstack/react-query"
import { Check, ChevronRight, Eraser, Flag, FlaskConical, MessageSquare, Play, RotateCcw, Send, ShieldCheck, Trash2, Undo2 } from "lucide-react"
import { Fragment, lazy, type ReactNode, Suspense, useEffect, useRef, useState } from "react"
import { Link, useNavigate, useParams, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { CheckResult, Cleared, FileChange, Me, ProjectDetail, ProjectProgress, ProjectRevision, Range, Release, ReleaseNote, Revision, TestRun } from "@/api/types"
import { Badge, Button, Input, Label, Loading, nameOf, Note, PageHeader, RankGem, ReadError } from "@/components/ui"
import { LongId } from "@/components/more"
import { fileUrl, isNewest, isOpen, reviewOrder, runsOnHost, STATE, stepOf, STEPS, unitsOf, type Step, KIND } from "@/lib/forge"
import { plural } from "@/lib/course"
import { minute, size } from "@/lib/format"
import { RANKS } from "@/lib/blueprintFilter"
import { LMSPackage } from "@/shared/CoursePackage"
import type { Go } from "./edit/fields"
import { ClashWindow, readAhead, SaveBar, useWork, type Work } from "./edit/work"
import { CommentList, CommentsWindow, PendingRemarks, type Remarks, toSend, useAsk, useRemarks } from "./Comments"
import { Panel } from "./Panel"
import { useForgeAct } from "./act"
import { FORGE_LINE } from "./Projects"
import { usePreviewStart } from "./Preview"
import { ConfirmWindow } from "@/components/Window"
import { useTrail } from "@/shared/trail"
import { useLive } from "@/shared/live"
import { SwitchTo } from "@/shared/ViewAs"
import { ROLE } from "@/lib/sites"
import { useMe } from "@/shared/me"

const Reports = lazy(() => import("./Reports"))
const Changes = lazy(() => import("@/shared/Changes"))
// The YAML reader and the forms load with the Draft step alone.
const Editor = lazy(() => import("./edit/Editor"))

/** A project's page: its one path, and the step of it being looked at. */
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
    if (progress.isError || (progress.data && shown.current && !isNewest(shown.current, progress.data))) refetch({ cancelRefetch: false })
  }, [progress.data, progress.isError, refetch])
  useTrail(d?.project.kind === "design" ? { name: "Ranges", to: "/forge/ranges" } : undefined, d?.project.title)
  if (!d || !me) {
    return (
      <>
        <PageHeader title="Project" line={FORGE_LINE} />
        {detail.isError ? <ReadError what="The project" error={detail.error} onRetry={() => detail.refetch()} retrying={detail.isFetching} /> : <Loading what="the project" />}
      </>
    )
  }
  return <Opened key={me.email + d.project.id} d={d} me={me} at={at} detail={detail} />
}

/** The project's page, once it is read. */
function Opened({ d, me, at, detail }: { d: ProjectDetail; me: Me; at: string; detail: UseQueryResult<ProjectDetail> }) {
  const [params, setParams] = useSearchParams()
  const w = useWork(d, me, async () => (await detail.refetch()).data)
  const preview = usePreviewStart()
  const [reading, setReading] = useState<"reports" | "comments" | null>(null)
  const remarks = useRemarks(me.email, d)
  const p = d.project
  const here = stepOf(p)
  const asked = STEPS.findIndex((s) => slug(s) === params.get("step"))
  const view = (asked < 0 ? here : asked) as Step
  // Without a step in the URL the page follows the project along its path.
  const go = (step?: Step) => setParams(step === undefined ? {} : { step: slug(STEPS[step]) })
  const edit: Go = ({ at, file, line }) => setParams({ step: "draft", ...(at ? { at } : {}), ...(file ? { file } : {}), ...(line ? { line: String(line) } : {}) })
  const open = d.releases.find(isOpen)
  // The release whose changes this page showed first: another one may take its place while it is being read, and the page
  // follows it through its test runs and back to the review.
  const [read, setRead] = useState<number>()
  if (!open && read) setRead(undefined)
  const unanswered = d.comments.filter((c) => !c.doneBy).length
  const marks: Partial<Record<Step, string>> = { 1: d.problems.length ? plural(d.problems.length, "problem") : "", 4: p.live ? `release ${p.live}` : "" }
  return (
    <>
      <PageHeader title={p.title} line={<>{KIND[p.kind]}, revision {p.revision}, saved by <span className="[overflow-wrap:anywhere]">{p.savedBy}</span>{p.savedByKey && " with an API key"} <span className="whitespace-nowrap">at {minute(p.savedAt)}</span></>}>
        {p.reports > 0 && <Button variant="normal" onClick={() => setReading("reports")}><Flag aria-hidden /> {plural(p.reports, "report")}</Button>}
        {d.comments.length > 0 && view !== 3 && <Button variant="normal" onClick={() => setReading("comments")}><MessageSquare aria-hidden /> {unanswered ? plural(unanswered, "open comment") : "Comments"}</Button>}
        {p.kind === "course" && <Button variant="normal" disabled={preview.isPending || w.save.isPending || (!w.dirty && d.problems.length > 0)} onClick={() => (w.dirty ? w.save.mutate("", { onSuccess: (r) => { if (r) preview.mutate(p.id) } }) : preview.mutate(p.id))}><FlaskConical aria-hidden /> {preview.isPending ? "Opening..." : w.dirty ? "Save and preview" : "Preview"}</Button>}
        {/* The step to take now. With unsaved work that is Save, below, or saving and checking at once. */}
        {view === 0 && (w.dirty ? <SaveAndCheck w={w} go={go} /> : <Button onClick={() => go(1)}><Check aria-hidden /> Check it</Button>)}
      </PageHeader>
      {detail.isError && <ReadError what="The project" error={detail.error} onRetry={() => detail.refetch()} retrying={detail.isFetching} stale className="mb-4" />}
      {preview.isError && <Note tone="bad" role="alert" className="mb-4">{preview.error.message}</Note>}
      <nav aria-label="The project's path" className="mb-4.5">
        <ol className="flex flex-wrap items-center gap-x-1.5 gap-y-2">
          {STEPS.map((s, i) => (
            <Fragment key={s}>
              {i > 0 && <li aria-hidden><ChevronRight className="size-4 text-muted" /></li>}
              <li>
                <button type="button" className="chip gap-1.5" aria-pressed={view === i} aria-current={here === i ? "step" : undefined} onClick={() => go(i as Step)}>
                  {i < here ? <Check className="size-3.5 text-green" aria-hidden /> : i === here ? <span className="text-gold" aria-hidden>◆</span> : null} {s}
                  {i === here && <span className="sr-only"> (the project is here)</span>}
                  {marks[i as Step] && <span className="n">{marks[i as Step]}</span>}
                </button>
              </li>
            </Fragment>
          ))}
        </ol>
      </nav>
      {view === 0 && (
        <Suspense fallback={<Loading what="the editor" />}>
          <Editor w={w} go={edit} place={{ at: params.get("at"), file: params.get("file"), line: Number(params.get("line")) }} revisions={<Revisions d={d} at={at} linked={w.linked} dirty={w.dirty} />} remove={<DeleteProject d={d} at={at} onGone={w.discard} />} />
        </Suspense>
      )}
      {view === 1 && <Checked d={d} w={w} edit={edit} go={go} />}
      {view === 2 && <Testing d={d} at={at} open={open} me={me} go={go} w={w} />}
      {view === 3 && <Reviewing d={d} at={at} open={open} me={me} go={go} w={w} edit={edit} remarks={remarks} read={read} setRead={setRead} />}
      {view === 4 && <Published d={d} go={go} />}
      <SaveBar w={w} always={view === 0} />
      <ClashWindow w={w} />
      {reading === "reports" && <Suspense><Reports at={at} onUnit={(key) => { setReading(null); edit({ at: "unit:" + key }) }} onClose={() => setReading(null)} /></Suspense>}
      {reading === "comments" && <CommentsWindow w={w} go={edit} onClose={() => setReading(null)} />}
    </>
  )
}

const slug = (s: string) => s.toLowerCase().replace(" ", "-")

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

/** Saves the work and shows what Check says of that very revision. A save that stops, as when someone else saved too, stays here. */
const SaveAndCheck = ({ w, go, lead }: { w: Work; go: StepProps["go"]; lead?: boolean }) => (
  <Button variant={lead ? "primary" : "normal"} disabled={w.save.isPending} onClick={() => w.save.mutate("", { onSuccess: (r) => { if (r) go(1) } })}>
    <Check aria-hidden /> {w.save.isPending ? "Saving..." : "Save and check"}
  </Button>
)

/** Check: what keeps the newest revision from being a release. It never says that all is well while there is unsaved work. */
function Checked({ d, w, edit, go }: { d: ProjectDetail; w: Work; edit: Go; go: StepProps["go"] }) {
  return (
    <Panel id="check-title" title="Check">
      {w.dirty && (
        <div className={d.problems.length ? "mb-4" : ""}>
          <Note tone="warn" className="mb-3">You have unsaved changes, and Guildhall checks only what is saved.{d.problems.length > 0 && ` The problems below are from revision ${d.project.revision}.`}</Note>
          <SaveAndCheck w={w} go={go} lead />
        </div>
      )}
      {d.problems.length === 0 ? !w.dirty && (
        <>
          <Note tone="ok" className="mb-3">Revision {d.project.revision} has no problems: it can be made into a release and tested.</Note>
          <Button onClick={() => go(2)}>Go on to the test run</Button>
        </>
      ) : (
        <>
          <p className="mb-2.5 text-small text-muted">Guildhall checks every revision as it would publish it. It cannot be released until this is fixed.</p>
          <ul aria-label="Problems" className="grid grid-cols-[minmax(0,1fr)] gap-2">
            {d.problems.map((x, i) => (
              <li key={i}>
                <Note tone="bad">
                  {x.path && <p className="font-mono text-small [overflow-wrap:anywhere]">{x.path}{x.line > 0 && `, line ${x.line}`}{x.unit && `, ${x.unit}`}</p>}
                  <p className="[overflow-wrap:anywhere]">{!x.path && x.line > 0 && `Line ${x.line}: `}{x.message}</p>
                  {x.needs && <p className="mt-1">Two approvals are needed: the Range design first, then this Course.</p>}
                  {(x.path || x.field) && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => edit(x.field ? { at: x.field } : { file: x.path, line: x.line })}>{x.field ? "Go to it" : "Open the file"}<span className="sr-only"> {x.field ?? x.path}</span></Button>}
                </Note>
              </li>
            ))}
          </ul>
        </>
      )}
      {d.warnings.length > 0 && (
        <div className="mt-4">
          <h3 id="notes-title" className="section-title mb-1.5">Good to know</h3>
          <ul aria-labelledby="notes-title" className="grid list-disc gap-1 pl-4 text-small [overflow-wrap:anywhere]">{d.warnings.map((w) => <li key={w}>{w}</li>)}</ul>
        </div>
      )}
    </Panel>
  )
}

type StepProps = { d: ProjectDetail; at: string; open?: Release; me: Me; go: (step?: Step) => void }

/** Makes the newest revision a release, when there is something new to release. */
function MakeRelease({ d, at, open, go, w }: Omit<StepProps, "me"> & { w: Work }) {
  const p = d.project
  const make = useForgeAct(() => api<Release>(`${at}/release`, { base: p.revision, revision: 0 } satisfies ProjectRevision), () => go())
  if (open?.revision === p.revision) return null
  if (w.dirty) return (
    <div className="grid justify-items-start gap-2.5">
      <Note tone="warn">You have unsaved changes, and a release holds only what is saved.</Note>
      <SaveAndCheck w={w} go={go} lead={!open} />
    </div>
  )
  if (!open && stepOf(p) === 4) return <p className="text-small text-muted">
    {p.state === "retired" ? `Release ${p.number} is retired, and nothing changed since. Bring it back, or change the draft to make the next one.`
      : `Release ${p.live} is live, and nothing changed since. Change the draft to make the next one.`}
  </p>
  return (
    <div className="grid justify-items-start gap-2.5">
      <p className="text-small text-muted">
        {open ? `The draft moved on: release ${open.number} is of revision ${open.revision}, and the newest is ${p.revision}. A new release replaces it, and is tested and reviewed anew.`
          : `A release fixes revision ${p.revision} as it is now. Test runs and the review are of exactly those files.`}
      </p>
      {d.problems.length > 0 && <Note tone="warn">Check found {plural(d.problems.length, "problem")} in revision {p.revision}: fix {d.problems.length === 1 ? "it" : "them"} first.</Note>}
      {open?.state === "approved" && <Note tone="warn">Release {open.number} is approved and not live yet: finish it or send it back first.</Note>}
      <Button variant={open ? "normal" : "primary"} disabled={make.isPending || d.problems.length > 0 || open?.state === "approved"} onClick={() => make.mutate(undefined)}>
        {make.isPending ? "Making it..." : `Make a release of revision ${p.revision}`}
      </Button>
      {make.isError && <Note tone="bad" role="alert">{make.error.message}</Note>}
    </div>
  )
}

/** Test run: the release on a real Range, before anyone reviews it. */
function Testing({ d, at, open, me, go, w }: StepProps & { w: Work }) {
  const units = !open ? [] : d.project.kind === "design" ? [""] : unitsOf(open)
  const canTest = open?.state === "testing" || open?.state === "review"
  const waits = !!open && open.code.length > 0 && !open.codeBy
  // The one step to take now: have a solution graded, start the next run that is missing, or go on once none is.
  const of = (u: string) => (open?.tests ?? []).filter((t) => t.unit === u)
  const left = units.filter((u) => !of(u).some((t) => t.counts && t.state === "passed"))
  const now = left.find((u) => of(u)[0]?.mine && of(u)[0].state === "solve") ?? left.find((u) => !["launching", "grading"].includes(of(u)[0]?.state))
  const lead = canTest && !waits ? now : undefined
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
      <Panel id="release-title" title={open ? <>Release {open.number}</> : "Make a release"}>
        {open && <p className="mb-2.5 flex flex-wrap items-center gap-2 text-small"><StateBadge r={open} /> <span className="text-muted">of revision {open.revision}</span></p>}
        <MakeRelease d={d} at={at} open={open} go={go} w={w} />
        {open?.state === "testing" && <Button variant={left.length === 0 ? "primary" : "normal"} className="mt-3" onClick={() => go(3)}>Go on to the review</Button>}
      </Panel>
      {open && waits && <LetCode r={open} me={me} />}
      {open && (
        <Panel id="tests-title" title="Test runs">
          <p className="mb-3 text-small text-muted">
            {d.project.kind === "design" ? "A test run deploys this Range design as a Range of your own. It passes when the deploy finishes."
              : "A test run launches a Range Unit as a Range of your own. Every Check has to fail on the untouched Range, but for one that says what must not happen, and all have to pass once you did the solution there."}{" "}
            A release can go to review without one, but then the approver has to write why.
          </p>
          {units.length === 0 && <p className="text-small">This Course has no Range Unit, so there is nothing to run. Play it with Preview.</p>}
          <ul className="grid grid-cols-[minmax(0,1fr)] gap-3" aria-label="Test runs">
            {units.map((u) => <UnitTest key={u} r={open} unit={u} runs={of(u)} me={me} canTest={canTest && !waits} lead={u === lead} />)}
          </ul>
        </Panel>
      )}
    </div>
  )
}

const StateBadge = ({ r }: { r: Release }) => <Badge tone={STATE[r.state]?.[1] ?? "dim"}>{STATE[r.state]?.[0] ?? r.state}</Badge>

/** New code for the Ludus host: only an Admin lets it in, before a test run can deploy it. */
function LetCode({ r, me }: { r: Release; me: Me }) {
  const [asking, setAsking] = useState(false)
  const allow = useForgeAct(() => api<Release>(`/api/forge/releases/${r.id}/review/code`, { digest: r.digest, rank: "", reason: "" }), () => setAsking(false))
  return (
    <Panel id="code-title" title="Code for the Ludus host">
      <p className="mb-2 text-small">This release brings new code that runs on the Ludus host. An Admin lets it in before a test run can deploy it.</p>
      <CodeList r={r} />
      <Replaces r={r} />
      {me.isAdmin && !r.whyNot ? <Button variant="normal" onClick={() => { allow.reset(); setAsking(true) }}><ShieldCheck aria-hidden /> Let this code in</Button>
        : <Note tone="info">{me.isAdmin ? `You cannot let it in: ${r.whyNot}.` : me.roles.includes("admin") ? `You work as ${ROLE[me.viewAs]} now, and only an Admin lets code in.` : "Ask an Admin to open this page, read the code under Review, and let it in."}</Note>}
      <SwitchTo me={me} role="admin" className="mt-2.5" />
      {r.noApprover && <NoApprover me={me} />}
      {asking && (
        <ConfirmWindow title="Let this code onto the Ludus host?" action={allow.isPending ? "Letting it in..." : "Let it in"} busy={allow.isPending} safeFirst onConfirm={() => allow.mutate(undefined)} onCancel={() => setAsking(false)}>
          <p>It runs there with the Proxmox credentials in reach. Read its files under Review first. The release still needs its approval.</p>
          <ul className="mt-2 list-disc pl-5">{r.code.map((c) => <li key={c}>{c}</li>)}</ul>
          <Replaces r={r} />
          {allow.isError && <p role="alert" className="mt-2 text-danger">{allow.error.message}</p>}
        </ConfirmWindow>
      )}
    </Panel>
  )
}

/** Ludus holds one role, collection or template of a name, so a test run's code takes the place of a live design's. */
const Replaces = ({ r }: { r: Release }) => r.replaces.length > 0 && (
  <Note tone="warn" className="mb-3">
    <p>Ludus holds one copy of each name. While a test Range deploys, this code takes the place of what these run:</p>
    <ul className="my-1 list-disc pl-5">{r.replaces.map((x) => <li key={x} className="[overflow-wrap:anywhere]">{x}</li>)}</ul>
    <p>Guildhall puts a live role or collection back about a minute after the deploy, and new Ranges of those designs wait until then. A template stays, and their new Ranges get it too: put the old one back with a new release.</p>
  </Note>
)

const CodeList = ({ r }: { r: Release }) => (
  <ul aria-label="New code for the Ludus host" className="mb-3 grid gap-1 text-small">
    {r.code.map((c) => <li key={c} className="flex items-start gap-2"><Badge tone="warn">Code</Badge><span className="min-w-0 [overflow-wrap:anywhere]">{c}</span></li>)}
  </ul>
)

/** Nobody here may approve: say so, and where to change that, instead of a dead end. */
const NoApprover = ({ me }: { me: Me }) => (
  <Note tone="warn" role="status" className="mt-2">
    Nobody on this install may approve this release. {me.isAdmin
      ? <>Give someone else the role on <Link to="/admin/people" className="font-semibold underline">People</Link>, or turn off "A second person approves every release" in <Link to="/admin/settings/forge" className="font-semibold underline">Settings</Link>.</>
      : "Ask an Admin to give someone else the role, or to turn off the second person in Settings."}
  </Note>
)

const TEST: Record<string, [string, "ok" | "warn" | "bad" | "info" | "dim"]> = {
  launching: ["Launching", "info"], grading: ["Grading", "info"], solve: ["Waiting for your solution", "warn"], passed: ["Passed", "ok"], failed: ["Failed", "bad"],
}

/** One Range Unit's test run, or the Range design's. */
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
        {canTest && <Button variant={lead && !(t?.mine && t.state === "solve") ? "primary" : "normal"} size="sm" disabled={busy || run.isPending} onClick={() => run.mutate(undefined)}><Play aria-hidden /> {run.isPending ? "Launching..." : own ? "Test again" : "Start a test run"}<span className="sr-only">{!design && ` of ${unit}`}</span></Button>}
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
      {t?.state === "solve" && (t.mine ? <Solve t={t} lead={lead} /> : <p className="mt-2 text-small">{nameOf(t.by)} does the solution on its Range, and has it graded.</p>)}
      {run.isError && <Note tone="bad" role="alert" className="mt-2">{run.error.message}</Note>}
    </li>
  )
}

// How the server's grading says that a Check takes a typed answer and got none (reasonNoAnswer in internal/ranges).
const NO_ANSWER = "No answer was given."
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
function Solve({ t, lead }: { t: TestRun; lead: boolean }) {
  const grade = useForgeAct((answers: Record<string, string>) => api(`/api/forge/tests/${t.id}/solved`, { answers }))
  const typed = t.untouched.filter((c) => c.reason === NO_ANSWER)
  return (
    <form className="mt-3 border-t border-line pt-3" onSubmit={(e) => { e.preventDefault(); grade.mutate(Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>) }}>
      <p className="text-small">The untouched Range is as it should be. Now do the solution there, as a learner would{typed.length > 0 && ", type the answers it asks for"}, and grade it.</p>
      {typed.map((c) => (
        <div key={c.key} className="mt-2.5 max-w-md">
          <Label htmlFor={`answer-${t.id}-${c.key}`} className="mb-1.5 text-small font-semibold">Answer to {c.key}</Label>
          <Input id={`answer-${t.id}-${c.key}`} name={c.key} required autoComplete="off" spellCheck={false} className="font-mono" />
        </div>
      ))}
      <Button type="submit" variant={lead ? "primary" : "normal"} className="mt-3" disabled={grade.isPending}><Check aria-hidden /> {grade.isPending ? "Grading..." : "Grade"}<span className="sr-only"> {t.unit}</span></Button>
      {grade.isError && <Note tone="bad" role="alert" className="mt-2">{grade.error.message}</Note>}
    </form>
  )
}

// What a publisher's own activity may give away, where Guildhall cannot see it.
const PUBLISHER_FEEDBACK = "It holds a publisher's cmi5 package, whose activities can show their own feedback, answers included, and Guildhall cannot see or stop that. In an Exam or a CTF, make sure nothing in them reveals what a Range Unit, a quiz or an Exam answer expects."

/** Review: the release sent to someone else, with everything they decide on. */
function Reviewing({ d, at, open: r, me, go, w, edit, remarks, read, setRead }: StepProps & { w: Work; edit: Go; remarks: Remarks; read?: number; setRead: (id: number) => void }) {
  useEffect(() => { if (r && !read) setRead(r.id) }, [r, read, setRead])
  const asking = useAsk(r, remarks)
  // Who comments sends it back with the comments: so not before it is in review.
  const commenting = !!r && r.state !== "testing"
  if (!r) {
    const last = d.releases[0]
    return (
      <Panel id="review-title" title="Review">
        {last?.state === "returned" && <Note tone="warn" className="mb-3">The release of revision {last.revision} was sent back{last.reason ? `: ${last.reason}` : "."} Change the draft, then make the next release.</Note>}
        <p className="mb-3 text-small text-muted">No release is on its way. Make one from the newest revision first.</p>
        <Button onClick={() => go(2)}>Go to the test run</Button>
      </Panel>
    )
  }
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 xl:grid-cols-[minmax(0,1fr)_minmax(340px,0.45fr)]">
      <Panel id="changes-title" title={r.since ? "Changes since the live release" : "Every file"}>
        <Compared d={d} at={at} from={r.since} to={r.revision} remarks={commenting ? asking : undefined} />
        {asking.window}
      </Panel>
      <div className="grid min-w-0 gap-4.5 xl:sticky xl:top-19">
        <Panel id="review-title" title={<>Release {r.number}</>}>
          <p className="mb-2.5"><StateBadge r={r} /></p>
          <dl className="mb-3 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-small [&>dd]:[overflow-wrap:anywhere] [&>dt]:text-muted">
            <dt>Files</dt><dd>revision {r.revision}{r.since ? `, since revision ${r.since}` : ", the first release"}</dd>
            <dt>Digest</dt><dd><LongId id={r.digest} what="the digest" keep={16} /></dd>
            <dt>Made by</dt><dd>{r.makers.join(", ")}</dd>
            {r.state !== "testing" && <><dt>Sent by</dt><dd>{r.submittedBy}</dd></>}
            {r.note && <><dt>Note</dt><dd className="whitespace-pre-wrap">{r.note}</dd></>}
            <dt>Test runs</dt><dd>{r.untested ? <span className="text-gold">{r.untested}</span> : r.kind === "design" || r.tests.length ? `all passed, run by ${[...new Set(r.tests.filter((t) => t.counts).map((t) => nameOf(t.by)))].join(", ")}` : "none needed"}</dd>
            {r.approvedBy && <><dt>Approved by</dt><dd>{r.approvedBy}{r.reason && <>: {r.reason}</>}</dd></>}
          </dl>
          {r.code.length > 0 && <><p className="mb-1.5 text-small">New code that runs on the Ludus host, so an Admin approves it:</p><CodeList r={r} /></>}
          {r.state !== "testing" && d.files.some((f) => f.path.endsWith("/cmi5.zip")) && <Note tone="warn" className="mb-3">{PUBLISHER_FEEDBACK}</Note>}
          {!!read && read !== r.id && r.submittedBy !== me.email && (
            <Note tone="warn" role="alert" className="mb-3">
              <p>This is another release than the one you were reading, which it replaced. Nothing was approved: read its changes first.</p>
              <Button variant="normal" size="sm" className="mt-1.5" onClick={() => setRead(r.id)}>I read them</Button>
            </Note>
          )}
          {r.warnings.length > 0 && (
            <Note tone="warn" className="mb-3">
              <b>Before you approve</b>
              <ul aria-label="Warnings" className="mt-1 list-disc pl-4 [overflow-wrap:anywhere]">{r.warnings.map((w) => <li key={w}>{w}</li>)}</ul>
            </Note>
          )}
          {r.state === "testing" && <Submit r={r} />}
          {r.state === "review" && (read === r.id || r.submittedBy === me.email) && <Approve key={r.id} r={r} at={at} me={me} go={() => { remarks.clear(); go() }} unsent={remarks.list.length} />}
          {r.state === "approved" && <GoLive r={r} go={go} />}
          {commenting && <PendingRemarks remarks={remarks} d={d} r={r} />}
          {r.state !== "testing" && <SendBack key={`back-${r.id}`} d={d} r={r} mine={r.submittedBy === me.email} remarks={remarks} />}
        </Panel>
        {d.comments.length > 0 && <Panel id="comments-title" title="Comments so far"><CommentList w={w} go={edit} /></Panel>}
      </div>
    </div>
  )
}

const step = (r: Release, name: string) => `/api/forge/releases/${r.id}/review/${name}`

function Submit({ r }: { r: Release }) {
  const [note, setNote] = useState("")
  const send = useForgeAct(() => api<Release>(step(r, "submit"), { note }))
  return (
    <form onSubmit={(e) => { e.preventDefault(); send.mutate(undefined) }}>
      <Label htmlFor="submit-note" className="mb-1.5 text-small font-semibold">Note for the reviewer (optional)</Label>
      <textarea id="submit-note" rows={4} maxLength={4000} value={note} onChange={(e) => setNote(e.target.value)} className="input" placeholder="What changed, and how you tested it." />
      {send.isError && <Note tone="bad" role="alert" className="mt-2">{send.error.message}</Note>}
      <Button type="submit" className="mt-2.5" disabled={send.isPending}><Send aria-hidden /> {send.isPending ? "Sending..." : "Send to review"}</Button>
    </form>
  )
}

/** The approval of exactly the digest shown, once every change was read from the server. */
function Approve({ r, at, me, go, unsent }: { r: Release; at: string; me: Me; go: () => void; unsent: number }) {
  const [rank, setRank] = useState(r.rank)
  const [reason, setReason] = useState("")
  const read = useCompare(at, r.since, r.revision).isSuccess
  const approve = useForgeAct(() => api<Release>(step(r, "approve"), { digest: r.digest, rank, reason: reason.trim() }), () => go())
  if (r.whyNot) {
    return (
      <>
        <Note tone="info">You cannot approve it: {r.whyNot}.</Note>
        {r.code.length > 0 && <SwitchTo me={me} role="admin" className="mt-2.5" />}
        {r.noApprover && <NoApprover me={me} />}
      </>
    )
  }
  return (
    <form className="grid gap-2.5" onSubmit={(e) => { e.preventDefault(); approve.mutate(undefined) }}>
      {r.kind === "design" && (
        <div>
          <Label htmlFor="rank" className="mb-1.5 text-small font-semibold">Rank</Label>
          <span className="flex items-center gap-2">
            <select id="rank" required value={rank} onChange={(e) => setRank(e.target.value)} className="input w-auto">
              <option value="">Choose</option>
              {RANKS.map((x) => <option key={x}>{x}</option>)}
            </select>
            <RankGem rank={rank} small decorative />
          </span>
        </div>
      )}
      {r.untested && (
        <div>
          <Label htmlFor="reason" className="mb-1.5 text-small font-semibold">Why approve it without passed test runs</Label>
          <textarea id="reason" required rows={3} maxLength={4000} value={reason} onChange={(e) => setReason(e.target.value)} className="input" />
        </div>
      )}
      <p className="text-small text-muted">It goes live at once, or as soon as Ludus holds what it needs. {r.kind === "course" && "Nobody moves to it: an Instructor decides that on each Assignment."}</p>
      {unsent > 0 && <Note tone="warn">{plural(unsent, "comment")} of yours {unsent === 1 ? "is" : "are"} not sent, and an approval drops {unsent === 1 ? "it" : "them"}. Send the release back to send {unsent === 1 ? "it" : "them"}.</Note>}
      {approve.isError && <Note tone="bad" role="alert">{approve.error.message}</Note>}
      <Button type="submit" className="w-fit" disabled={!read || approve.isPending || (!!r.untested && !reason.trim())}><Check aria-hidden /> {approve.isPending ? "Approving..." : "Approve and publish"}</Button>
    </form>
  )
}

/** Approved, but not live yet: why, and another try. */
function GoLive({ r, go }: { r: Release; go: () => void }) {
  const publish = useForgeAct(() => api<Release>(step(r, "publish"), {}), () => go())
  return (
    <>
      <Note tone={r.problem ? "bad" : "info"} role="status" className="mb-2.5">{r.problem ? <>It is approved but not live: {r.problem}{r.triesAt && <> Guildhall tries again by itself at {minute(r.triesAt)}.</>}</> : "It is approved and goes live once Ludus holds what it needs."}</Note>
      <Button disabled={publish.isPending} onClick={() => publish.mutate(undefined)}><RotateCcw aria-hidden /> {publish.isPending ? "Trying..." : "Try again"}</Button>
      {publish.isError && publish.error.message !== r.problem && <Note tone="bad" role="alert" className="mt-2">{publish.error.message}</Note>}
    </>
  )
}

function SendBack({ d, r, mine, remarks }: { d: ProjectDetail; r: Release; mine: boolean; remarks: Remarks }) {
  const [asking, setAsking] = useState(false)
  const { note, setNote, list } = remarks
  const back = useForgeAct(async () => api<Release>(step(r, "return"), { note: note.trim(), comments: await toSend(d, r, list) } satisfies ReleaseNote), () => { remarks.clear(); setAsking(false) })
  const verb = mine ? "Take it back" : "Send it back"
  return (
    <>
      <Button variant="normal" className="mt-2.5" onClick={() => { back.reset(); setAsking(true) }}><Undo2 aria-hidden /> {verb}</Button>
      {asking && (
        <ConfirmWindow title={`${verb}?`} action={verb} tone="primary" busy={back.isPending} disabled={!mine && !note.trim() && !list.length} onConfirm={() => back.mutate(undefined)} onCancel={() => setAsking(false)}
          extra={
            <div className="mt-3">
              <Label htmlFor="back-note" className="mb-1.5 text-small font-semibold">{mine ? "Why (optional)" : list.length ? "Anything else that has to change (optional)" : "What has to change"}</Label>
              <textarea id="back-note" rows={4} maxLength={4000} value={note} onChange={(e) => setNote(e.target.value)} className="input" />
              {back.isError && <p role="alert" className="mt-2 text-small text-danger">{back.error.message}</p>}
            </div>
          }>
          <p>Release {r.number} ends here. The draft stays, and its next release is tested and reviewed anew.{list.length > 0 && ` Your ${plural(list.length, "comment")} ${list.length === 1 ? "goes" : "go"} with it.`}</p>
        </ConfirmWindow>
      )}
    </>
  )
}

const RELEASES = 20

/** Published: the live release, where it is retired, and every release there was. */
function Published({ d, go }: Pick<StepProps, "d" | "go">) {
  const [max, setMax] = useState(RELEASES)
  const p = d.project
  const course = p.kind === "course"
  const live = d.releases.find((r) => r.number === p.live)
  const retired = live ? undefined : d.releases.find((r) => r.state === "retired")
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
      <Panel id="live-title" title="Live">
        {live ? <p className="mb-2.5">Release <b>{live.number}</b> is what people get now{live.publishedAt && `, since ${minute(live.publishedAt)}`}. {live.approvedBy && `${nameOf(live.approvedBy)} approved it.`}</p>
          : retired ? <p className="mb-2.5">Release <b>{retired.number}</b> is retired: nobody new gets it, and who began goes on. It can be brought back.</p>
            : <p className="text-small text-muted">No release is live, so nobody can {course ? "take" : "launch"} it.</p>}
        {(live || retired) && <div className="flex flex-wrap gap-2.5">
          <Button onClick={() => go(0)}>{stepOf(p) === 4 ? "Start a new draft" : "Go on with the draft"}</Button>
          <Button asChild variant="normal"><Link to={`/forge/library/${course ? "courses" : "designs"}/${encodeURIComponent(p.slug)}`}>Open it in the Library</Link></Button>
        </div>}
      </Panel>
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
    </div>
  )
}
