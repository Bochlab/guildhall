import { useMutation, useQuery, useQueryClient, type UseQueryResult } from "@tanstack/react-query"
import { Archive, RefreshCw, Users } from "lucide-react"
import { type ReactNode, useState } from "react"
import { Link, useNavigate, useParams, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Blueprint, Check as CourseCheck, Course, CourseFiles, CourseMoved, CoursePackage, CourseReach, Me, ScoreboardSwitch as ScoreboardSwitchBody } from "@/api/types"
import { Badge, Button, EmptyState, LABEL, Loading, Note, PageHeader, RankGem, ReadError, StatusBadge, Versions } from "@/components/ui"
import { plural, styleBadge } from "@/lib/course"
import { ruleText } from "@/lib/review"
import { mayEnter } from "@/lib/sites"
import { oneEach } from "@/lib/versions"
import { KIND } from "./Attempts"
import { BringBack, ReplacedNote } from "./BringBack"
import { CourseMarkdown } from "./CourseMarkdown"
import { PackageFacts, PackageOutline, SOURCE } from "./CoursePackage"
import { ForgeLink, isAuthor } from "./ForgeLink"
import { Cell, found, Listing, Table } from "./Listing"
import { movedText, MoveWindow } from "./MoveRelease"
import { ConfirmWindow } from "@/components/Window"
import { useTrail } from "./trail"
import { HistorySettings, VisibilitySwitch } from "./Visibility"

const useMe = () => useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data

/** Every Course that has a release, and the Rank a Range Unit launches at: its design's Approved version's, none until one is. */
function useCourses() {
  const list = useQuery({ queryKey: ["courses"], queryFn: () => api<Course[]>("/api/courses") })
  const blueprints = useQuery({ queryKey: ["blueprints"], queryFn: () => api<Blueprint[]>("/api/blueprints") })
  const rank = (slug: string) => blueprints.data?.find((b) => b.slug === slug && b.status === "approved")?.rank
  return { list, blueprints, rank }
}

/** Every Course that has a release, once, with its versions inside it. base: the address its pages are under. published: only what is or was live. */
export function CourseList({ base, title, line, published }: { base: string; title: string; line: string; published?: boolean }) {
  const me = useMe()
  const { list, blueprints, rank } = useCourses()
  const [search, setSearch] = useState("")
  const all = list.data ?? []
  // One entry per Course: the version that matters, with the others as its history.
  const entries = oneEach(all, (c) => c.slug).filter((e) => !published || e.shown.status !== "candidate")
  // A pending version is part of its entry: its title, status, submitter and "new release coming" find it too.
  const shown = entries.filter(({ shown: c, newer }) => found(search, [c.title, c.slug, c.style, LABEL[c.status], c.submittedBy, ...(newer ? [newer.title, newer.submittedBy, "new release coming"] : [])]))
  const same = (t: string) => entries.filter((e) => e.shown.title === t).length > 1
  return (
    <>
      <PageHeader title={title} line={line} />
      <Listing what="Courses" list={list} total={entries.length} shown={shown.length} search={search} onSearch={setSearch}
        empty={
          <EmptyState art="/art/empty-blueprints.png" title="No Courses yet"
            action={isAuthor(me) && <Button asChild variant="normal" size="sm"><Link to="/forge/projects">Open the Forge</Link></Button>}>
            Authors make Courses in the Forge. Each shows up here with its first {published ? "published " : ""}release.
          </EmptyState>
        }>
        <Table label="Courses" head={["Course", "Style", "Range Units", "Sent by", "Status"]}>
                {shown.map(({ key, shown: c, newer }) => {
                  const units = c.units.filter((u) => u.kind === "range")
                  const unapproved = blueprints.isSuccess && units.some((u) => !rank(u.blueprint!))
                  return (
                    <tr key={key} data-key={key} >
                      <td>
                        <Link to={`${base}/${encodeURIComponent(c.slug)}`} className="opens text-ui font-bold hover:text-accent">{c.title}</Link>{" "}
                        <span className="text-small whitespace-nowrap text-muted">{same(c.title) && c.slug + " "}v{c.version}</span>
                        {/* Under the name, where a phone shows it. */}
                        {newer && <span className="mt-1 block"><Badge tone="warn">New release coming: v{newer.version}</Badge> <span className="text-small text-muted">In testing or review in the Forge</span></span>}
                      </td>
                      <Cell label="Style"><span className={`bdg ${styleBadge(c.style)[1]}`}>{styleBadge(c.style)[0]}</span></Cell>
                      <Cell label="Range Units">
                        <span className="inline-flex flex-wrap items-center gap-1">
                          {units.map((u) => rank(u.blueprint!)
                            ? <RankGem key={u.key} rank={rank(u.blueprint!)!} small decorative />
                            : <span key={u.key} className="text-small text-muted" aria-hidden>{u.blueprint}</span>)}
                          {units.length > 0 && <span className="sr-only">{plural(units.length, "Range Unit")}: {units.map((u) => `${u.blueprint}${rank(u.blueprint!) ? `, Rank ${rank(u.blueprint!)}` : ""}`).join("; ")}</span>}
                          {/* A Course with no Range Unit counts what it has instead, as its learners' card does, for every reader. */}
                          {units.length === 0 && <span className="text-small text-muted">{activityCount(c) === "-" ? <><span aria-hidden>-</span><span className="sr-only">0 Range Units</span></> : activityCount(c)}</span>}
                        </span>
                        {units.length > 0 && (
                          <details className="relative z-1 w-fit text-small">
                            <summary className="py-1.5 text-accent">Units<span className="sr-only"> in {c.title}</span></summary>
                            <ul className="grid gap-1 text-muted [overflow-wrap:anywhere]">
                              {units.map((u) => <li key={u.key}>{u.title} · {u.blueprint}{rank(u.blueprint!) && ` · Rank ${rank(u.blueprint!)}`}</li>)}
                            </ul>
                          </details>
                        )}
                      </Cell>
                      <Cell label="Sent by" className="text-small [overflow-wrap:anywhere]">{c.submittedBy}</Cell>
                      <Cell label="Status">
                        <span className="inline-flex flex-wrap items-center gap-1.5">
                          {c.status !== "approved" && <StatusBadge status={c.status} />}
                          {c.status !== "candidate" && (c.public ? "Public" : "Private")}
                          {unapproved && <span className="bdg warn">Range design not approved</span>}
                        </span>
                      </Cell>
                    </tr>
                  )
                })}
        </Table>
      </Listing>
    </>
  )
}

/** The Course version at this address: the one that matters now, or the one the address names. */
export function useCourse(base: string) {
  const { slug = "" } = useParams()
  const [params] = useSearchParams()
  const { list, rank } = useCourses()
  const v = params.get("v")
  const release = params.get("release")
  const entry = oneEach(list.data ?? [], (c) => c.slug).find((e) => e.key === slug)
  const versions = entry?.versions ?? []
  // A release that never went live shares its number with the one that did, so ?release= names one, and ?v= means what people got.
  const c = release !== null ? versions.find((x) => String(x.id) === release)
    : v !== null ? versions.find((x) => String(x.version) === v && x.wasLive) ?? versions.find((x) => String(x.version) === v) : entry?.shown
  useTrail(c?.title)
  /** Where another part of the Course, or another version of it, is. */
  const at = (part = "", id = release) => `${base}/${encodeURIComponent(slug)}${part}${id !== null ? `?release=${id}` : v !== null ? `?v=${v}` : ""}`
  return { list, rank, slug, v, versions, c, at, base }
}
export type OpenCourse = ReturnType<typeof useCourse>

/** The head of a Course's staff pages: what it is, and its parts, where it has more than one. */
export function CourseHead({ k, tabs, children }: { k: OpenCourse; tabs?: { part: string; label: string; n?: number; here: boolean }[]; children?: ReactNode }) {
  const { c, list } = k
  return (
    <>
      <PageHeader title={c?.title ?? "Course"} line={c ? c.description || "No description." : "Its content, releases and settings."} />
      <div className="mb-4 flex flex-wrap items-center gap-2">
        {c && <>
          <StatusBadge status={c.status} />
          <span className={`bdg ${styleBadge(c.style)[1]}`}>{styleBadge(c.style)[0]}</span>
          <span className="text-small text-muted"><span>{c.slug} v{c.version}</span> · {SOURCE[c.source] ?? c.source}, sent by {c.submittedBy}</span>
        </>}
      </div>
      {list.isError && <ReadError what="The Course" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="the Course" />}
      {list.isSuccess && !list.isFetching && !c && (
        <Note tone="warn" role="alert" className="mb-4 [overflow-wrap:anywhere]">The requested Course version <span>{k.slug}{k.v !== null && ` v${k.v}`}</span> is unavailable. Look under Courses for what there is now.</Note>
      )}
      {c && tabs && (
        <nav aria-label="Parts of this Course" className="mb-4 flex flex-wrap gap-1.5">
          {tabs.map((t) => <Link key={t.part} to={k.at(t.part)} className="chip" aria-current={t.here ? "page" : undefined}>{t.label}{t.n !== undefined && <span className="n">{t.n}</span>}</Link>)}
        </nav>
      )}
      {c && children}
    </>
  )
}

/** One Course version: every page and Check in it, and beside them its versions, who sees it, its package, and Retire. */
export function CourseContent({ k, c }: { k: OpenCourse; c: Course }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const { versions, rank } = k
  const me = useMe()
  // Only an Admin retires and sets Visibility; an Instructor or an Author reads the same.
  const admin = me?.isAdmin === true
  const teaches = mayEnter(me, "teach")
  const files = useQuery({ queryKey: ["course-files", c.id], queryFn: () => api<CourseFiles>(`/api/courses/${c.id}/files`) })
  // The package as frozen, and who a retirement reaches. Every action refreshes every Course read when it
  // settles, so a page read before another person acted shows the refusal and how the version stands now.
  const pkg = useQuery({ queryKey: ["course-package", c.id, c.status], queryFn: () => api<CoursePackage>(`/api/courses/${c.id}/package`), retry: false })
  // Counted for each version on its own: work on another version of the Course never counts as work on this one.
  const reach = useQuery({ queryKey: ["course-reach", c.id], queryFn: () => api<CourseReach>(`/api/courses/${c.id}/reach`), retry: false, enabled: admin })
  const [confirmRetire, setConfirmRetire] = useState(false)
  const retire = useMutation({
    mutationFn: () => api(`/api/courses/${c.id}/retire`, {}),
    onSuccess: () => setConfirmRetire(false),
    onSettled: () => qc.invalidateQueries(),
  })
  const rule = (key?: string, written?: string) => ruleText(pkg.data, key, written)
  const text = new Map((files.data?.files ?? []).map((f) => [f.path, f.text]))
  const md = (path: string) =>
    files.isSuccess ? <CourseMarkdown courseId={c.id} path={path} text={text.get(path) ?? ""} />
      : files.isError ? <p className="text-small text-muted">{path} could not be read: see the Retry above.</p>
        : <p className="text-small text-muted" role="status">Loading {path}...</p>
  // Retire waits for every read it rests on. A failed read says so at the decision, with a retry.
  const reads: [string, UseQueryResult<unknown>][] = [["the package", pkg], ["the files", files], ["who it reaches", reach]]
  // Ready only once every read has arrived and none is being read again: a cached answer while a newer one is on its
  // way is not what the decision rests on.
  const ready = reads.every(([, r]) => r.isSuccess && !r.isFetching && !r.isError)
  const r = reach.data
  // What the newest release was given to, once an Instructor or Admin did that here.
  const [moving, setMoving] = useState(false)
  const [moved, setMoved] = useState<CourseMoved>()
  const [refusal, setRefusal] = useState<string>()
  let unitNo = 0

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(320px,0.45fr)]">
      <div className="min-w-0 lg:row-start-1">
        {c.status === "candidate" && (
          <Note tone="info" className="mb-3">
            This release is tested and reviewed in the Forge. Nobody can take it before it is published.
            {c.blocks.length > 0 && <ul className="mt-1.5 grid gap-1" aria-label="Blocks its approval">{c.blocks.map((m) => <li key={m}>Blocked: {m}</li>)}</ul>}
            {c.warnings.length > 0 && <ul className="mt-1.5 grid gap-1" aria-label="Warnings">{c.warnings.map((m) => <li key={m}>Warning: {m}</li>)}</ul>}
          </Note>
        )}
        <ReplacedNote v={c} />
        {files.isError && <ReadError what="The Course's files" error={files.error} onRetry={() => files.refetch()} retrying={files.isFetching} className="mb-2" />}
    {pkg.data && (c.source === "import" || pkg.data.outline.some((i) => i.kind === "publisher")) && <PackageOutline p={pkg.data} />}
    {c.units.map((u) =>
      u.kind === "page" ? (
        <section key={u.key} className="mb-5" aria-label={`Page: ${u.title || u.page}`}>
          <h2 className="section-title mb-0.5">{u.title || "Page"}</h2>
          <p className="mb-2 text-small text-muted">{u.page}{!u.key?.startsWith("page:") && ` · ${u.key} · ${rule(u.key, u.move_on)}`}</p>
          {md(u.page!)}
          {(u.media ?? []).length > 0 && (
            <ul className="mt-2 grid gap-2" aria-label={`Media of ${u.title || u.page}`}>
              {u.media!.map((m) => (
                <li key={m.file} className="rounded-md border border-line bg-control p-2.5 text-small">
                  <p className="mb-1"><span className="bdg info">{/\.(mp4|webm)$/i.test(m.file) ? "Video" : "Audio"}</span> <span className="font-mono text-small">{m.file}</span></p>
                  <p className="mb-1">{m.alt}</p>
                  {m.captions && <p className="font-mono text-small text-muted">Captions: {m.captions}</p>}
                  {m.transcript && <details><summary className="cursor-pointer text-small text-muted">Transcript: <span className="font-mono">{m.transcript}</span></summary>{md(m.transcript)}</details>}
                </li>
              ))}
            </ul>
          )}
        </section>
      ) : u.kind === "knowledge_check" || u.kind === "quiz" ? (
        <section key={u.key} className="panel mb-5 p-3.5" aria-label={`${u.kind === "quiz" ? "Quiz" : "Knowledge check"}: ${u.title}`}>
          <h3 className="mb-1 flex flex-wrap items-center gap-2 text-body font-bold">
            <span className="bdg info">{u.kind === "quiz" ? "Quiz" : "Knowledge check"}</span>
            {u.title}
          </h3>
          <p className="mb-3 text-small text-muted">
            {u.key} · {rule(u.key, u.move_on)}{u.kind === "quiz" && ` · passes at ${Math.round((u.pass_mark ?? 1) * 100)}% of the weight`}
          </p>
          <ol className="grid gap-2">
            {u.questions!.map((q, n) => (
              <li key={q.key} className="rounded-md border border-line bg-control p-2.5 text-small">
                <p className="mb-1 flex flex-wrap gap-1.5"><span className="text-small text-muted">{n + 1}.</span><span className="flex-1 whitespace-pre-wrap">{q.prompt}</span>
                  {u.kind === "quiz" && <span className="text-small text-muted">weight {q.weight ?? 1}</span>}</p>
                <ul className="grid gap-0.5">
                  {q.choices.map((ch) => (
                    <li key={ch.key}>
                      {ch.key === q.answer ? <span className="bdg ok">Answer</span> : <span className="bdg">Choice</span>} {ch.text}
                      {ch.feedback && <span className="text-muted"> - {ch.feedback}</span>}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ol>
        </section>
      ) : (
        <section key={u.key} className="panel mb-5 p-3.5" aria-label={`Range Unit: ${u.title}`}>
          <h3 className="mb-1 flex flex-wrap items-center gap-2 text-body font-bold">
            <span className="text-small text-muted">{++unitNo}</span>
            {rank(u.blueprint!) ? <RankGem rank={rank(u.blueprint!)!} small /> : <span className="bdg warn">Range design not approved</span>}
            {u.title}
          </h3>
          <p className="mb-3 text-small text-muted">
            {u.key} · Range design {u.blueprint} · passes at {Math.round((u.pass_mark ?? 1) * 100)}% of points{!!u.submits && ` · ${u.submits} ${u.submits === 1 ? "Submit" : "Submits"}`}
          </p>
          <h4 className="mb-1 text-small font-semibold text-muted">Instructions</h4>
          <div className="mb-3 rounded-md border bg-control p-2.5">{md(u.instructions!)}</div>
          <h4 className="mb-1.5 text-small font-semibold text-muted">Checks</h4>
          <p className="mb-1.5 text-small text-muted">What is found must match, unless a Check says it must not.</p>
          <ul className="grid gap-2">{u.checks!.map((k) => <CheckItem key={k.key} k={k} />)}</ul>
        </section>
      ),
    )}
      </div>
      <aside aria-label="About this version" className="min-w-0">
        <Versions versions={versions} current={c.id} onOpen={(id) => navigate(k.at("", String(id)))} detail={(id) => SOURCE[versions.find((v) => v.id === id)?.source ?? ""] ?? ""} />
        {c.status === "approved" && admin && <Reads reads={reads} />}
        <div className="mb-3 flex flex-wrap gap-2 empty:hidden">
          <ForgeLink project={c.projectId} base={k.base} />
          {c.status === "approved" && teaches && versions.some((v) => v.wasLive && v.id !== c.id) && <Button variant="normal" onClick={() => setMoving(true)}><Users aria-hidden /> Give people this release</Button>}
          {c.status === "approved" && admin && (
            <Button variant="normal" disabled={!ready} onClick={() => { retire.reset(); setConfirmRetire(true); reads.forEach(([, q]) => q.refetch()) }}><Archive aria-hidden /> Retire</Button>
          )}
          {admin && <BringBack v={c} versions={versions} kind="courses" name={`${c.title} v${c.version}`} />}
        </div>
        {me && !admin && (c.status === "approved" || c.status === "retired") && <p className="mb-3 text-small text-muted">Only an Admin can {c.status === "approved" ? "retire a Course" : "bring a Course back"}.</p>}
        <div role="status">{moved && <Note tone="ok" className="mb-3">{movedText(moved, c.version)}</Note>}</div>
        {/* A version kept as history changes nothing live: its settings hold for every version, so they change on the current one. */}
        {c.status === "candidate" || c.status === "approved" ? (
          <>
            <VisibilitySwitch url={`/api/courses/${c.id}/visibility`} isPublic={c.public} slug={c.slug} noun="Course" privateOnly={c.style === "exam"} readOnly={!admin} onRefused={setRefusal} />
            {c.style === "ctf" && <ScoreboardSwitch c={c} readOnly={!teaches} onRefused={setRefusal} />}
          </>
        ) : <>
          {/* A switch refused from a stale page: the version is history now, read only. */}
          {refusal && <Note tone="bad" role="alert" className="mb-3">{refusal}</Note>}
          <HistorySettings items={[["Visibility", c.public ? "Public" : "Private"], ...(c.style === "ctf" ? [["Scoreboard", c.scoreboard ? "on" : "off"] as [string, string]] : [])]} /></>}
        {pkg.isError && <p role="alert" className="mb-2 text-danger">{pkg.error.message}</p>}
        {pkg.data && <PackageFacts p={pkg.data} id={c.id} forLMS={pkg.data.exports ? `${c.slug}-v${c.version}-lms.zip` : undefined} />}
      </aside>
      {moving && <MoveWindow courseId={c.id} version={c.version} title={c.title} assignment={0} what="every Assignment and Campaign that gives it" onDone={(m) => { setMoved(m); setMoving(false) }} onCancel={() => setMoving(false)} />}
      {confirmRetire && c.status !== "approved" && (
        // Someone else decided while the window was open: it says how the version stands now, and offers only Close.
        <ConfirmWindow title={`${c.title} v${c.version} is ${c.status === "retired" ? "already retired" : `no longer Approved`}`} onCancel={() => setConfirmRetire(false)}>
          <p className="mb-2"><StatusBadge status={c.status} /></p>
          {c.status === "retired" ? "Another Admin retired it while this window was open, so there is nothing more to do here." : "It changed while this window was open, so it can no longer be retired from here."}
        </ConfirmWindow>
      )}
      {confirmRetire && c.status === "approved" && (
        <ConfirmWindow title={`Retire ${c.title} v${c.version}?`} action="Retire" busy={retire.isPending} disabled={!ready}
          extra={<div className="mt-2"><Reads reads={reads} /></div>}
          onConfirm={() => retire.mutate()} onCancel={() => setConfirmRetire(false)}>
          Nobody new can start it. Its versions and everyone's progress in it are kept.
          {ready && r && ` ${reaches(r)} with it; ${people(r.worked)} worked on v${c.version}.`}
          {ready && r && <div className="mt-2"><CampaignReach r={r} /></div>}
          {retire.isError && <p role="alert" className="mt-2 text-danger">{retire.error.message}</p>}
        </ConfirmWindow>
      )}
    </div>
  )
}

/** A CTF's Scoreboard switch, the same for every version: on, each Assignment of it ranks the people on it. */
function ScoreboardSwitch({ c, readOnly, onRefused }: { c: Course; readOnly?: boolean; onRefused?: (why: string) => void }) {
  const qc = useQueryClient()
  const set = useMutation({
    mutationFn: (on: boolean) => api(`/api/courses/${c.id}/scoreboard`, { on } satisfies ScoreboardSwitchBody),
    onError: (e) => onRefused?.(e.message),
    onSettled: () => qc.invalidateQueries(), // a refusal says how the version stands now too
  })
  return (
    <section aria-labelledby="scoreboard" className="panel mb-4.5">
      <div className="mb-2 flex items-center gap-2.5">
        <h2 id="scoreboard" className="section-title flex-1">Scoreboard</h2>
        <input type="checkbox" role="switch" className="switch" aria-labelledby="scoreboard" aria-describedby="scoreboard-hint"
          checked={c.scoreboard} disabled={readOnly || set.isPending} onChange={(e) => set.mutate(e.target.checked)} />
        <span className="w-6 text-small text-muted">{c.scoreboard ? "on" : "off"}</span>
      </div>
      <p id="scoreboard-hint" className="text-small text-muted">
        {c.scoreboard
          ? "Each Assignment of this CTF has a Scoreboard: the people on it by points from their best Attempt at each Range Unit while it holds, ties going to who got there first. Only they and staff see it."
          : "Off: there is no Scoreboard. On, each Assignment of this CTF gets one that only the people on it and staff see."} It holds for every version of {c.slug}.
      </p>
      {set.isError && <p role="alert" className="mt-1 text-danger">{set.error.message}</p>}
    </section>
  )
}

/** What a Course with no Range Unit holds, as its learners' card counts it: its activities, else its pages. */
function activityCount(c: Course) {
  // An imported package's activities are its publisher's AUs, which its units do not list.
  const acts = c.units.filter((u) => u.kind === "quiz" || u.kind === "knowledge_check" || u.kind === "publisher").length + (c.activities ?? 0)
  const pages = c.units.filter((u) => u.kind === "page").length
  return acts ? (acts === 1 ? "1 activity" : `${acts} activities`) : pages ? plural(pages, "page") : "-"
}

const people = (n: number) => (n === 1 ? "1 person" : `${n} people`)
const reaches = (r: CourseReach) => `${r.assignments === 1 ? "1 Assignment reaches" : `${r.assignments} Assignments reach`} ${people(r.assigned)}`

/**
 * The Campaigns a retirement changes: the step the Course is in each, how many members have not finished it, and a
 * warning when that step is left with nothing a Campaign opens. Completed receipts stay.
 */
function CampaignReach({ r }: { r: CourseReach }) {
  const cs = r.campaigns ?? []
  if (cs.length === 0) return null
  return (
    <div className="mb-2 text-small text-muted" aria-label="Campaigns it changes">
      <p>
        {cs.length === 1 ? "It is in 1 Campaign" : `It is in ${cs.length} Campaigns`}, where {people(r.unfinished)} {r.unfinished === 1 ? "has" : "have"} not finished.
        {" "}Retiring it leaves that Course required for them. Completed receipts stay, with the versions they were completed on.
      </p>
      <ul className="mt-1 grid grid-cols-[minmax(0,1fr)] gap-1">
        {cs.map((x) => (
          <li key={x.id} className="[overflow-wrap:anywhere]">
            Course {x.position} of <b className="text-ink">{x.title}</b>: {people(x.unfinished)} not finished.
            {x.gap && <Note tone="warn" className="mt-1">Warning: {x.gap}</Note>}
          </li>
        ))}
      </ul>
    </div>
  )
}

/** The reads a decision rests on, while any is loading or has failed: the failure with a retry, at the decision. */
function Reads({ reads }: { reads: [string, UseQueryResult<unknown>][] }) {
  const failed = reads.filter(([, r]) => r.isError)
  if (failed.length > 0) {
    return (
      <Note tone="bad" role="alert" className="mb-2">
        Could not read {failed.map(([what, r]) => `${what} (${r.error?.message})`).join("; ")}. Nothing can be decided until it is read.
        <Button size="sm" variant="normal" className="ml-2" onClick={() => failed.forEach(([, r]) => r.refetch())}><RefreshCw aria-hidden /> Try again</Button>
      </Note>
    )
  }
  if (reads.some(([, r]) => r.isFetching)) return <p className="mb-2 text-small text-muted" role="status">Reading the package, the files and who it reaches...</p>
  return null
}

/** One Check as staff see it: what the Trainee reads, and what grades it. */
function CheckItem({ k }: { k: CourseCheck }) {
  const rows: [string, string | undefined][] = [["Answer", k.answer], ["VM", k.vm], ["Path", k.path], ["Command", k.command], ["Output", k.output],
    ["Source", k.source], ["Event ID", k.event_id ? String(k.event_id) : undefined], ["Pattern", k.pattern], ["Hint", k.hint]]
  return (
    <li className="rounded-md border border-line bg-control p-2.5 text-small">
      <div className="mb-1 flex flex-wrap items-center gap-1.5">
        <span className="bdg info">{KIND[k.kind] ?? k.kind}</span>
        {k.expect === "no_match" && <span className="bdg warn">Must not match</span>}
        {k.required && <span className="bdg warn">Required</span>}
        <span className="ml-auto text-small text-muted">{k.points} pts · {k.key}</span>
      </div>
      <p className="mb-1">{k.description}</p>
      <dl className="grid gap-0.5">
        {rows.filter(([, v]) => v).map(([label, v]) => (
          <div key={label}><dt className="inline text-muted">{label}: </dt><dd className={`inline whitespace-pre-wrap [overflow-wrap:anywhere] ${label === "Hint" ? "" : "font-mono text-small"}`}>{v}</dd></div>
        ))}
      </dl>
    </li>
  )
}
