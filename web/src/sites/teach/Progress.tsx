import { useInfiniteQuery, useQuery } from "@tanstack/react-query"
import { Activity, Check, Clock, ListChecks, Target, Users } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { api } from "@/api/client"
import type { Course, Miss, CourseMisses, CourseReport, CourseStanding, CourseTrainee, Timeline, TimelineEvent, TraineeAttempts } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, Loading, nameOf, Note, ReadError } from "@/components/ui"
import { ShowToo } from "@/components/more"
import { STANDING } from "@/lib/course"
import { day, minute } from "@/lib/format"
import { isoLasted, lasted, linkStep } from "@/lib/timeline"
import { Attempts } from "@/shared/Attempts"
import { Cell, FilterLine, found, Table } from "@/shared/Listing"
import { Who } from "@/shared/PeopleTable"
import { OutlineLines, UnitState } from "@/shared/Outline"
import { OpenCourse } from "@/shared/Course"
import { useLocation, Link } from "react-router"
import { useKept } from "@/shared/place"
import { useMe } from "@/shared/me"
import { oneEach } from "@/lib/versions"

/** A person's status in a Course, as a word in its tone, past due when they are, and on the roster the version it measures. */
export function StandingBadges({ s, version, hidePastDue }: { s: CourseStanding; version?: number; hidePastDue?: boolean }) {
  const [label, tone] = STANDING[s.status] ?? [s.status, "dim"]
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5">
      <span className={`bdg ${tone}`}>{s.status === "passed" && <Check aria-hidden />}{label}</span>
      {s.pastDue && !hidePastDue && <span className="bdg bad">Past due</span>}
      {version !== undefined && <span className="text-small text-muted">Measured on v{version}</span>}
    </span>
  )
}

/** The units that count done, as a bar with the same numbers beside it. */
export function UnitsBar({ s, who }: { s: CourseStanding; who: string }) {
  return (
    <div className="flex items-center gap-2">
      <div className="prog min-w-14 flex-1" role="progressbar" aria-label={`Units ${who} did`} aria-valuenow={s.unitsPassed} aria-valuemin={0} aria-valuemax={s.units}>
        <i style={{ width: `${s.units ? (100 * s.unitsPassed) / s.units : 0}%` }} />
      </div>
      <span className="text-small whitespace-nowrap">{s.unitsPassed}/{s.units}</span>
    </div>
  )
}

/**
 * Who takes a Course: this version's report, then everyone taking the Course across its versions, or one person's
 * evidence.
 */
export function CourseTrainees({ k, c, list, person }: { k: OpenCourse; c: Course; list: CourseTrainee[]; person: number | null }) {
  const admin = useMe()?.isAdmin
  // The Approved version when c is another one, to open from here.
  const approved = k.versions.find((v) => v.status === "approved" && v.id !== c.id)
  const [search, setSearch] = useKept("search", "")
  // Back from a person, focus returns to their name in the list, as Reviews returns to the picked item.
  const from = (useLocation().state as { from?: number } | null)?.from
  useEffect(() => { if (person === null && from) document.getElementById(`trainee-${from}`)?.focus() }, [person, from])
  const titles = new Map(c.units.map((u) => [u.key, u.title]))
  if (person !== null) return <TraineeAttemptsView guide={c.style === "exam" ? undefined : k.at} courseId={c.id} personId={person} />
  if (list.length === 0) {
    const past = c.status === "retired" || c.status === "replaced"
    return (
      <EmptyState small title={past ? "Nobody took it" : "Nobody is taking it yet"}>
        {past ? "Nobody new starts it. A newer release, if there is one, has its own people."
          : c.status === "candidate" ? "Nobody can take it until it is published. Then whoever it is assigned to shows up here."
            : admin ? "Assign it to people or a Class on the Assignments page, or make it Public, and whoever starts it shows up here."
              : "Assign it to people or a Class on the Assignments page, and whoever starts it shows up here."}
      </EmptyState>
    )
  }
  const shown = list.filter((p) => found(search, [p.email, ...p.classes, STANDING[p.status]?.[0], p.pastDue ? "past due" : "", `v${p.version}`]))
  return (
    <>
      {/* Two scopes, each titled: this version's report, then the people across every version. */}
      <h3 className="section-title mb-1.5">This version, v{c.version}</h3>
      <VersionReport courseId={c.id} titleOf={(k) => titles.get(k) ?? k} />
      <Misses key={c.id} k={k} c={c} />
      {approved && (
        <p className="mb-3 text-small text-muted">
          People take v{approved.version}, the published version. <Link to={k.at("/people", String(approved.id))} className="text-accent hover:underline">Open v{approved.version}</Link>
        </p>
      )}
      <h3 className="section-title mt-1 mb-1.5">Everyone taking the Course</h3>
      <p className="mb-2 text-small text-muted">Each on the version they work on. Open a person for their evidence.</p>
      <FilterLine what="people" total={list.length} shown={shown.length} value={search} onChange={setSearch} />
      {shown.length === 0 ? <p className="text-small text-muted">Nobody matches this filter.</p> : (
        <Table label={`People taking ${c.title}`} head={["Person", "Status", "Units", "Activity"]}>
          {shown.map((p) => (
            <tr key={p.id}>
              <td><Who id={`trainee-${p.id}`} email={p.email} avatar={p.avatar} to={k.at(`/people/${p.id}`)} opens=": open their evidence" under={[p.classes.join(", ") || "No Class", p.assigned && "assigned"].filter(Boolean).join(" · ")} /></td>
              <Cell label="Status"><StandingBadges s={p} version={p.version} /></Cell>
              <Cell label="Units" className="sm:w-40"><UnitsBar s={p} who={nameOf(p.email)} /></Cell>
              <Cell label="Activity">{p.attempts} {p.attempts === 1 ? "Attempt" : "Attempts"} <span className="text-muted">· {p.lastActivity ? minute(p.lastActivity) : "not started"}</span></Cell>
            </tr>
          ))}
        </Table>
      )}
    </>
  )
}

/** The evidence behind a version's standing: who counts, how many started and passed, by Class and the
 * sessions. */
function VersionReport({ courseId, titleOf }: { courseId: number; titleOf: (key: string) => string }) {
  const q = useQuery({ queryKey: ["course-report", courseId], queryFn: () => api<CourseReport>(`/api/courses/${courseId}/report`) })
  const r = q.data
  if (q.isError && !r) return <ReadError what="This version's report" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} className="mb-3" />
  if (!r) return <Loading what="this version's report" className="mb-3" />
  if (r.people === 0) return <p className="mb-3 text-small text-muted">Nobody has worked on v{r.version} yet.</p>
  return (
    <section className="panel mb-3 grid gap-2 p-3" aria-label={`Report of version ${r.version}`}>
      <div className="flex flex-wrap items-center gap-2">
        <b>{r.satisfied} of {r.people} passed</b>
        <span className="text-small text-muted">{r.started} started · {r.current ? "everyone taking the Course" : `who worked on v${r.version}`} · {r.units} {r.units === 1 ? "unit counts" : "units count"}</span>
      </div>
      <ul className="flex flex-wrap gap-x-4 gap-y-1 text-small text-muted">
        <li className="inline-flex items-center gap-1"><Activity className="size-3.5" aria-hidden />{r.sessions} {r.sessions === 1 ? "session" : "sessions"}</li>
        <li className="inline-flex items-center gap-1"><Clock className="size-3.5" aria-hidden />{r.minutes} min</li>
        <li className="inline-flex items-center gap-1"><Users className="size-3.5" aria-hidden />{r.classes.map((c) => `${c.class || "No Class"} ${c.satisfied}/${c.people}`).join(" · ") || "nobody"}</li>
        {r.scores.map((s) => <li key={s.key} className="inline-flex flex-wrap items-center gap-1 [overflow-wrap:anywhere]"><Target className="size-3.5" aria-hidden />{titleOf(s.key)}: best {s.best}/{s.total} in {s.attempts} {s.attempts === 1 ? "Attempt" : "Attempts"}</li>)}
        {r.quizzes.map((s) => <li key={`quiz-${s.key}`} className="inline-flex flex-wrap items-center gap-1 [overflow-wrap:anywhere]"><ListChecks className="size-3.5" aria-hidden />{titleOf(s.key)}: best {s.best}% in {s.submissions} {s.submissions === 1 ? "submission" : "submissions"}</li>)}
        {r.lastActivity && <li>last {minute(r.lastActivity)}</li>}
      </ul>
      {q.isError && <ReadError what="This version's report" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} stale />}
    </section>
  )
}

const FEW = 8
/** From how many people a share says something. */
const RATE = 10

function useMisses(courseId: number, group: string) {
  return useQuery({
    queryKey: ["course-misses", courseId, group],
    queryFn: () => api<CourseMisses>(`/api/courses/${courseId}/misses${group ? `?class=${encodeURIComponent(group)}` : ""}`),
  })
}

/** What to explain again, for a published Course version and one Class. */
export function ClassMissedItems({ slug, classId }: { slug: string; classId: number }) {
  const list = useQuery({ queryKey: ["courses"], queryFn: () => api<Course[]>("/api/courses") })
  const [pickedVersion, setVersion] = useState(0)
  const live = (list.data ?? []).filter((c) => c.slug === slug && c.wasLive)
  const entry = oneEach(live, (c) => c.slug)[0]
  const version = entry?.versions.find((c) => c.id === pickedVersion) ?? entry?.shown
  return (
    <section className="panel mb-4 grid gap-3" id="class-missed-items" aria-labelledby="missed-title">
      <div className="flex flex-wrap items-center gap-3">
        <h2 id="missed-title" className="mr-auto text-ui font-semibold">Missed items{list.isSuccess && version && ` · v${version.version}`}</h2>
        {list.isSuccess && version && entry.versions.length > 1 && (
          <label className="flex flex-wrap items-center gap-2 text-small text-muted">
            Version
            <select className="input w-auto max-w-full" value={version.id} onChange={(e) => setVersion(Number(e.target.value))}>
              {entry.versions.map((c) => <option key={c.id} value={c.id}>v{c.version}</option>)}
            </select>
          </label>
        )}
      </div>
      {list.isError ? <ReadError what="The Course versions" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} />
        : list.isPending ? <Loading what="the Course versions" />
          : version ? <ClassMissedRows key={`${version.id}:${classId}`} course={version} group={classId} />
            : <p className="text-small text-muted">No published version is available.</p>}
    </section>
  )
}

function ClassMissedRows({ course, group }: { course: Course; group: number }) {
  const q = useMisses(course.id, String(group))
  return (
    <>
      <p className="text-small text-muted">Of those who tried each Check or question on v{course.version}, how many still need help?{course.style === "exam" && " An Exam counts once it is signed off."}</p>
      {q.isError ? <ReadError what="Missed items" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} />
        : q.data ? <MissedRows rows={q.data.rows} unitHref={`/teach/courses/${encodeURIComponent(course.slug)}?release=${course.id}`} label="Missed items" />
          : <Loading what="missed items" />}
    </>
  )
}

/** The Course report can also include learners who are not in a Class. */
function Misses({ k, c }: { k: OpenCourse; c: Course }) {
  const [group, setGroup] = useKept(`missed-items-class:${c.id}`, "")
  const [knownClasses, setKnownClasses] = useState<CourseMisses["classes"]>()
  const q = useMisses(c.id, group)
  const classes = q.data?.classes ?? knownClasses ?? []
  if (!q.isError && !q.data && !knownClasses) return <Loading what="what people get wrong" className="mb-3" />
  if (q.data && !classes.length && !q.data.rows.length && !q.isError) {
    return c.style === "exam" ? <p className="mb-3 text-small text-muted">What people get wrong shows here once an Exam is signed off.</p> : null
  }
  return (
    <section className="mb-4" aria-label="What people get wrong">
      <h3 className="section-title mb-1">What people get wrong</h3>
      <p className="mb-2 text-small text-muted">Learners who tried it and never got it right on this version, the most missed first.{c.style === "exam" && " An Exam counts once it is signed off."}</p>
      {(classes.length > 0 || group) && (
        <label className="mb-2 flex w-fit items-center gap-2 text-small">Class
          <select className="input w-auto max-w-full" value={group} onChange={(e) => { setKnownClasses(classes); setGroup(e.target.value) }}>
            <option value="">Everyone</option>
            {classes.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
            {!!group && !classes.some((x) => String(x.id) === group) && <option value={group}>Another Class</option>}
          </select>
        </label>
      )}
      {q.isError ? <ReadError what="What people get wrong" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} className="mb-3" />
        : q.data ? <MissedRows key={group} rows={q.data.rows} unitHref={k.at("", String(c.id))} label="What people get wrong" />
          : <Loading what="what people get wrong" />}
    </section>
  )
}

function MissedRows({ rows, unitHref, label }: { rows: Miss[]; unitHref: string; label: string }) {
  const [all, setAll] = useState(false)
  const shown = all ? rows : rows.filter((r) => r.missing).slice(0, FEW)
  return (
    <div className="min-w-0">
      {shown.length === 0 ? <p className="text-small text-muted">{rows.length ? "Everyone who tried got everything right in the end." : "No recorded results for this selection yet."}</p> : (
        <Table label={label} head={["Check or question", "Not yet right", "Unit"]}>
          {shown.map((r) => (
            <tr key={r.unit + "/" + r.key}>
              <td className="[overflow-wrap:anywhere]"><span>{r.text}</span><span className="mt-0.5 flex flex-wrap gap-1.5 text-small text-muted">{r.check ? "Check" : "Question"}{r.practice && <Badge tone="dim">Practice</Badge>}</span></td>
              <Cell label="Not yet right" className="sm:w-44"><b>{r.missing}</b> of {r.tried} {r.tried === 1 ? "person" : "people"}{r.tried >= RATE && <span className="text-muted"> · {Math.round((100 * r.missing) / r.tried)}%</span>}</Cell>
              <Cell label="Unit" className="sm:w-56"><Link to={unitHref + `#unit-${encodeURIComponent(r.unit)}`} className="text-accent hover:underline [overflow-wrap:anywhere]">{r.unitTitle}</Link></Cell>
            </tr>
          ))}
        </Table>
      )}
      {rows.length > (all ? 0 : shown.length) && <Button variant="normal" size="sm" className="mt-2" onClick={() => setAll(!all)}>{all ? "Show only the most missed" : `Show all ${rows.length} that people tried`}</Button>}
    </div>
  )
}

const EVENT: Record<string, string> = {
  launch: "Launch", attempt: "Attempt", review: "Review", statement: "Statement",
}

/** One line of a person's timeline: what happened, its state, links to the launch, Attempt and sitting it belongs to,
 * and for a statement its class, session, score, completion and duration. */
function TimelineItem({ e, go, titleOf, details }: { e: TimelineEvent; details: boolean; go: (key: string) => void; titleOf: (key: string) => string }) {
  const tone = e.passed === false ? "bad"
    : e.state === "passed" || e.passed ? "ok" : "dim"
  const link = (key: string, text: string) => (
    <a href={`#tl-${key}`} className="text-small text-accent hover:underline" onClick={(ev) => { ev.preventDefault(); go(key) }}>{text}</a>
  )
  return (
    <li id={`tl-${e.key}`} tabIndex={-1} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 border-t border-line px-2 py-1.5 text-small first:border-t-0">
      <span className="text-small text-muted">{minute(e.at)}</span>
      <span className="bdg info">{EVENT[e.kind] ?? e.kind}</span>
      {e.unit && <span className="text-small font-semibold">{titleOf(e.unit)}</span>}
      {e.kind === "statement" ? (
        <>
          <span className="text-small">{e.verb?.split("/").pop()}</span>
          {e.passed != null && <Badge tone={e.passed ? "ok" : "bad"}>{e.passed ? "Passed" : "Failed"}</Badge>}
          {e.score != null && <span className="text-small">score {Math.round(e.score * 100)}%</span>}
          {e.completion != null && <span className="text-small">{e.completion ? "completed" : "not completed"}</span>}
          {e.duration && <span className="text-small text-muted">{isoLasted(e.duration)}</span>}
        </>
      ) : (
        <>
          {e.state && <span className={`bdg ${tone}`}>{e.state}</span>}
          {e.points != null && <span className="text-small">{e.points}/{e.total} pts</span>}
          {e.seconds != null && <span className="text-small text-muted">{lasted(e.seconds)}</span>}
        </>
      )}
      {e.session && !details && <span className="text-small text-muted">session …{e.session.slice(-6)}</span>}
      {e.kind !== "launch" && !!e.launchId && link(`launch/${e.launchId}`, `Launch #${e.launchId}`)}
      {e.kind !== "attempt" && !!e.attemptId && link(`attempt/${e.attemptId}`, `Attempt #${e.attemptId}`)}
      {e.kind !== "review" && !!e.sitting && link(`review/${e.sitting}`, `Sitting ${e.sitting}`)}
      {details && (
        <div className="basis-full text-muted [overflow-wrap:anywhere]">
          {e.unit && <div>Unit key · <code>{e.unit}</code></div>}
          {e.verb && <div>Verb · <code>{e.verb}</code></div>}
          {e.class && <div>Statement class · {e.class}</div>}
          {e.session && <div>Session · <code>{e.session}</code></div>}
        </div>
      )}
    </li>
  )
}

/** The raw records behind a person's standing in a Course version, read once they are opened. */
function TimelineFold({ courseId, personId, version }: { courseId: number; personId: number; version: number }) {
  const [open, setOpen] = useState(false)
  return (
    <section className="mt-4" aria-label="Timeline">
      <details className="panel" open={open} onToggle={(e) => setOpen(e.currentTarget.open)}>
        <summary className="cursor-pointer"><h3 className="section-title inline">Timeline, v{version}</h3> <span className="text-small text-muted">Every launch, Attempt and statement as recorded.</span></summary>
        {open && <div className="mt-3"><TimelineView courseId={courseId} personId={personId} /></div>}
      </details>
    </section>
  )
}

/** A person's timeline in a Course version, newest first: each Older loads the next page alone, after the last. */
function TimelineView({ courseId, personId }: { courseId: number; personId: number }) {
  const qs = useInfiniteQuery({
    queryKey: ["timeline", courseId, personId],
    initialPageParam: "",
    queryFn: ({ pageParam }) => api<Timeline>(`/api/courses/${courseId}/trainees/${personId}/timeline?limit=30${pageParam ? `&before=${encodeURIComponent(pageParam)}` : ""}`),
    getNextPageParam: (last) => last.next || undefined,
  })
  const all = qs.data?.pages ?? []
  const seen = new Set<string>()
  const events = all.flatMap((p) => p.events).filter((e) => !seen.has(e.key) && !!seen.add(e.key))
  // Titles as the version this Timeline is of names its units, never another version's.
  const titles = Object.assign({}, ...all.map((p) => p.titles ?? {})) as Record<string, string>
  const titleOf = (k: string) => titles[k] ?? k
  // A link to an event shows it, loading older pages until it is there; one not on this Timeline says so.
  const [details, setDetails] = useState(false)
  const [want, setWant] = useState<string | null>(null)
  const [absent, setAbsent] = useState<string | null>(null)
  useEffect(() => {
    if (!want || qs.isFetching) return
    // A page that failed stays failed until Older asks again: no paging on its own.
    const step = linkStep(want, seen, !!qs.hasNextPage, qs.isError)
    if (step === "load") {
      qs.fetchNextPage()
      return
    }
    if (step === "show") {
      const el = document.getElementById(`tl-${want}`)
      el?.scrollIntoView({ block: "center" })
      el?.focus()
    }
    setAbsent(step === "absent" ? want : null) // "stop" leaves the error showing, its Retry asking again
    setWant(null)
  })
  return (
    <>
      {qs.isError && <ReadError what={qs.data ? "Older events" : "The Timeline"} error={qs.error} retrying={qs.isFetching}
        onRetry={() => (qs.data ? qs.fetchNextPage() : qs.refetch())} className="mb-2" />}
      {qs.isPending && <Loading what="the Timeline" />}
      {qs.data && events.length === 0 && <p className="text-small text-muted">Nothing yet.</p>}
      {events.length > 0 && <>
        <ShowToo on={details} set={setDetails}>Show unit keys and statement details</ShowToo>
        <ul className="rounded-md border border-line bg-control">{events.map((e) => <TimelineItem key={e.key} e={e} go={setWant} titleOf={titleOf} details={details} />)}</ul>
      </>}
      {absent && <Note tone="warn" role="status" className="mt-2">{absent.replace("/", " #")} is not on this version's Timeline.</Note>}
      {qs.hasNextPage && !(qs.isError && qs.data) && <Button variant="normal" size="sm" className="mt-2" disabled={qs.isFetchingNextPage} onClick={() => qs.fetchNextPage()}>Older</Button>}
    </>
  )
}

/** One person's Attempts in a Course, each Check beside what it expected and what was found. */
function TraineeAttemptsView({ courseId, personId, guide }: { guide?: OpenCourse["at"]; courseId: number; personId: number }) {
  const q = useQuery({ queryKey: ["trainee-attempts", courseId, personId], queryFn: () => api<TraineeAttempts>(`/api/courses/${courseId}/trainees/${personId}`) })
  const t = q.data
  // Opened, focus goes to the person's name, as Reviews moves it to the picked item's detail.
  const heading = useRef<HTMLElement>(null)
  const name = t?.email
  useEffect(() => { if (name) heading.current?.focus() }, [name])
  return (
    <>
      {q.isError && <ReadError what="This person's evidence" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} stale={!!t} className="mb-2" />}
      {q.isPending && <Loading what="this person's evidence" />}
      {t && (
        <>
          {/* The identity wraps rather than hides: on a phone the standing stacks under the whole email. */}
          <div className="mb-3 flex flex-wrap items-center gap-2.5">
            <Avatar email={t.email} avatar={t.avatar} size={34} />
            <span className="min-w-0 flex-[1_1_12rem]">
              <b ref={heading} tabIndex={-1} className="block w-fit text-body">{nameOf(t.email)}</b>
              <span className="block text-small [overflow-wrap:anywhere] text-muted">{t.email}</span>
            </span>
            <span className="flex w-full flex-col items-start gap-1 sm:ml-auto sm:w-auto sm:min-w-40 sm:items-end">
              <StandingBadges s={t.standing} version={t.measuredVersion} />
              <span className="w-32"><UnitsBar s={t.standing} who={nameOf(t.email)} /></span>
            </span>
          </div>
          {guide && <CoachLink t={t} at={guide} />}
          {t.sittings.length > 0 && (
            <section className="mt-1" aria-label="Sittings">
              <h3 className="section-title mb-1.5">Sittings</h3>
              <ul className="rounded-md border border-line bg-control">
                {t.sittings.map((s) => (
                  <li key={s.assignmentId} className="flex flex-wrap items-center gap-2 border-t border-line px-2 py-1.5 text-small first:border-t-0">
                    <span className="text-small">Sitting {s.assignmentId}</span>
                    {s.version > 0 ? <span className="text-small text-muted">v{s.version}</span> : <Badge tone="dim">Not started</Badge>}
                    {s.current && <Badge tone="info">Current sitting</Badge>}
                    {s.submits > 0 && <span className="text-small text-muted">{s.submits} {s.submits === 1 ? "Submit" : "Submits"}</span>}
                    {s.result ? <Badge tone={s.result === "passed" ? "ok" : "bad"}>Review: {s.result}{s.signedAt ? ` ${day(s.signedAt)}` : ""}</Badge> : s.ended && <Badge tone="dim">Ended</Badge>}
                    {s.signedBy && <span className="text-small text-muted">by {s.signedBy}</span>}
                  </li>
                ))}
              </ul>
            </section>
          )}
          {t.activities.length > 0 && (
            // What was recorded of each activity, at a glance, before the Range Units' full Attempts.
            <section className="mt-3" aria-label="Activities">
              <h3 className="section-title mb-1.5">Activities, v{t.measuredVersion}</h3>
              <div className="rounded-md border border-line bg-control">
                <OutlineLines label="Activities" lines={t.activities.map((a) => ({
                  key: a.key, kind: a.kind, title: a.title,
                  note: a.kind === "quiz" && (a.submissions ? `best ${a.best === undefined ? "-" : `${a.best}%`} in ${a.submissions} ${a.submissions === 1 ? "submission" : "submissions"}` : "no submissions"),
                  state: <UnitState kind={a.kind} satisfied={a.counted ? !!a.satisfied : undefined} at={a.satisfiedAt} />,
                }))} />
              </div>
            </section>
          )}
          {t.units.map((u) => (
            <section key={u.key} className="mt-3" aria-label={`Attempts at ${u.title}`}>
              <h3 className="section-title mb-1.5 flex flex-wrap items-center gap-2">
                {u.title}
                {u.passedAt && <Badge tone="ok"><Check aria-hidden /> Passed {day(u.passedAt)}</Badge>}
                {!u.passedAt && u.earnedAt && <Badge tone="dim">Earned on an earlier version {day(u.earnedAt)}</Badge>}
              </h3>
              {u.attempts.length === 0
                ? <p className="text-small text-muted">No Range Attempts yet.</p>
                : <Attempts list={u.attempts} />}
              {!!u.hints?.length && <p className="mt-1.5 text-small text-muted">Hints opened: {u.hints.map((h) => `${h.check} ${h.opened} of ${h.of}`).join(", ")}.</p>}
            </section>
          ))}
          {/* The Timeline of the version the standing measures, the evidence behind it. */}
          {t.measuredId !== courseId && <p className="mt-3 text-small text-muted">Their standing, activities and Timeline are of v{t.measuredVersion}, the version they work on.</p>}
          <TimelineFold key={t.measuredId} courseId={t.measuredId} personId={personId} version={t.measuredVersion} />
        </>
      )}
    </>
  )
}

function CoachLink({ t, at }: { t: TraineeAttempts; at: OpenCourse["at"] }) {
  const last = t.units.flatMap(u => u.attempts.filter(a => a.gradedAt && !a.givenBack && a.courseVersion === t.measuredVersion).map(a => ({ u, a }))).sort((a, b) => b.a.id - a.a.id)[0]
  const missed = last?.a.results.find(r => !r.passed && !r.reason)
  const focus = missed ? "&" + new URLSearchParams({ unit: last.u.key, check: missed.key }) : ""
  return <div className="panel mb-4 grid justify-items-start gap-2">
    {missed && <p>Last attempt · {last.u.title} · {missed.description}</p>}
    <Button asChild variant="normal"><Link to={at("/guide", String(t.measuredId)) + focus}>Instructor guide · v{t.measuredVersion}</Link></Button>
  </div>
}
