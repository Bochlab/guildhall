import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowDown, ArrowUp, Check, Copy, Pencil, Plus, X } from "lucide-react"
import { type FormEvent, type ReactNode, useState } from "react"
import { Link, useLocation, useSearchParams, useParams, useNavigate } from "react-router"
import { api, ApiError } from "@/api/client"
import type { RemovalImpact, AssignedPerson, Assignment, AssignmentRequest, AssignmentRow, Blueprint, Class, Course, Created, Person, Home } from "@/api/types"
import { Avatar, Badge, Bar, Button, EmptyState, Input, Loading, nameOf, Note, PageHeader, RankGem, ReadError } from "@/components/ui"
import { courseHref, examState } from "@/lib/course"
import { day, isoDay, kindOf, windowText } from "@/lib/format"
import { studyPaths } from "@/lib/paths"
import { campaignNext, evidenceOf, peopleWord } from "@/lib/home"
import { levelOf } from "@/lib/level"
import { Cell, FilterLine, found, Listing, NoCell, paged, Table } from "@/shared/Listing"
import { usePage } from "@/shared/page"
import { NewerRelease } from "@/shared/MoveRelease"
import { Who } from "@/shared/PeopleTable"
import { ConfirmWindow, Window } from "@/components/Window"
import { useTrail } from "@/shared/trail"
import { useLive } from "@/shared/live"
import { useKept } from "@/shared/place"
import { RangeLinks } from "./RangeLinks"
import { CampaignPlan } from "./CampaignPlan"
import { TeachCampaignAssessment } from "./CampaignAssessment"


const STATUS: Record<string, [string, "ok" | "warn" | "dim"]> = {
  passed: ["Passed", "ok"], in_progress: ["In progress", "warn"], launched: ["Launched", "ok"], not_started: ["Not started", "dim"],
}
const UNIT_KIND: Record<string, string> = { page: "Page", knowledge_check: "Knowledge check", quiz: "Quiz", flashcards: "Flashcards", publisher: "Publisher activity" }
const FILTERS = [["current", "Current"], ["closed", "Closed"], ["", "All"]] as const

const notOpenYet = (a: Assignment) => a.opensOn > isoDay(new Date())

/** The Assignments with how far their people are. */
export function Assignments() {
  // One whose last day is over is out of the way, not gone.
  const [only, setOnly] = useKept<string>("only", "current")
  const l = usePage<AssignmentRow>("assignments", "/api/assignments/page", { only })
  const pick = (f: string) => { setOnly(f); l.top() }
  const count = (f: string) => (f ? l.data?.counts[f] : l.data?.total) ?? 0
  const navigate = useNavigate()
  // What is being made has an address of its own.
  const making = useLocation().pathname === "/teach/assignments/new"
  const [from] = useSearchParams()
  const kind = from.get("kind")
  // Made from the page of a Class or a Course, it leads back there.
  const back = from.has("class") ? `/teach/classes/${from.get("class")}` : from.has("course") ? `/teach/courses/${encodeURIComponent(from.get("course")!)}` : "/teach/assignments"
  return (
    <>
          <PageHeader title="Assignments">
            <Button asChild variant="normal"><Link id="new-campaign" to="/teach/assignments/new?kind=campaign"><Plus aria-hidden /> New Campaign</Link></Button>
            <Button asChild><Link to="/teach/assignments/new"><Plus aria-hidden /> New Assignment</Link></Button>
          </PageHeader>
      <Listing what="Assignments" {...paged(l)} onClear={() => pick("")}
        none={only === "current" && !l.search && <EmptyState small title="Nothing is assigned now" action={<Button variant="normal" size="sm" onClick={() => pick("closed")}>Show closed</Button>} />}
        filters={count("closed") > 0 && (
          <div role="group" aria-label="Which Assignments" className="flex flex-wrap gap-1.5">
            {FILTERS.map(([f, name]) => <button key={f} type="button" className="chip" aria-pressed={only === f} onClick={() => pick(f)}>{name}<span className="n">{count(f)}</span></button>)}
          </div>
        )}
        empty={
          <EmptyState art="/art/empty-people.png" title="No Assignments yet">
            Use New Assignment above to assign a published Course or Range design to people. A Private one shows up for them only once it is assigned.
          </EmptyState>
        }>
        <Table label="Assignments" head={["Assigned", "Kind", "To", "Window", "Progress"]}>
          {l.data?.items.map(({ assignment: a, people, done, pastDue: late, email }) => {
            const gaps = a.gaps?.length ?? 0
            return (
              <tr key={a.id}>
                <td>
                  <span className="inline-flex flex-wrap items-center gap-1.5">
                    <Ranks a={a} />
                    <Link to={`/teach/assignments/${a.id}`} className="opens text-ui font-bold hover:text-accent">{a.title}</Link>
                    {a.newer && <Badge tone="warn">Newer release out</Badge>}
                  </span>
                  {a.newer && <span className="block text-small text-muted">Assigned v{a.version} · Latest v{a.newer.version}</span>}
                </td>
                <Cell label="Kind">{kindOf(a)}</Cell>
                <Cell label="To">
                  {a.classes.length > 0 && a.to}
                  {a.classes.length > 0 ? <span className="text-muted"> · {peopleWord(people)}</span>
                    : people === 0 ? a.to : email ? <span className="[overflow-wrap:anywhere]">{email}</span> : peopleWord(people)}
                </Cell>
                {windowText(a) || !a.open || late || gaps ? (
                  <Cell label="Window">
                    <span className="flex flex-wrap items-center gap-1.5">
                      {windowText(a)}
                      {!a.open && <Badge tone="dim">{notOpenYet(a) ? "Not open yet" : "Closed"}</Badge>}
                      {late > 0 && <Badge tone="bad">{late} past due</Badge>}
                    </span>
                    {gaps > 0 && (
                      <details className="relative z-1 w-fit text-small">
                        <summary className="py-1.5 text-gold">{gaps === 1 ? "1 Course gone" : `${gaps} Courses gone`}<span className="sr-only"> from {a.title}</span></summary>
                        <ul className="mt-1 grid max-w-sm gap-1 text-muted">{a.gaps!.map((g) => <li key={g}>{g}</li>)}</ul>
                      </details>
                    )}
                  </Cell>
                ) : <NoCell />}
                <Cell label="Progress" className="sm:w-56"><Progress a={a} n={done} of={people} /></Cell>
              </tr>
            )
          })}
        </Table>
      </Listing>
      {making && (kind === "campaign" ? <CampaignWindow initialClass={from.get("class") ?? ""} onClose={made => navigate(made && from.has("class") ? `/teach/assignments/${made}` : back)} /> : <AssignmentWindow onClose={() => navigate(back)} />)}
    </>
  )
}

/** One Assignment or Campaign, with each of its people. */
export function AssignmentPage() {
  const { id = "" } = useParams()
  const navigate = useNavigate()
  const one = useLive<Assignment>(["assignments", id], `/api/assignments/${encodeURIComponent(id)}`)
  const [editing, setEditing] = useState(false)
  const [removing, setRemoving] = useState(false)
  const [again, setAgain] = useState(false)
  const a = one.data
  useTrail(a?.title)
  const missing = one.error instanceof ApiError && one.error.status === 404
  if (!a || missing) {
    return (
      <>
        <PageHeader title="Assignment" line="Who it is assigned to, and how far each of them is." />
        {one.isPending && <Loading what="the Assignment" />}
        {missing ? <Note tone="warn" role="alert">There is no such Assignment: it was removed, or never made. Look under Assignments for what there is now.</Note>
          : one.isError && <ReadError what="The Assignment" error={one.error} onRetry={() => one.refetch()} retrying={one.isFetching} />}
      </>
    )
  }
  const Page = a.kind === "campaign" ? CampaignDetail : AssignmentDetail
  return (
    <>
      <Page a={a} locked={one.isError} onEdit={() => setEditing(true)} onAgain={() => setAgain(true)} onRemove={() => setRemoving(true)}
        stale={one.isError && <ReadError what={a.kind === "campaign" ? "This Campaign" : "This Assignment"} error={one.error} onRetry={() => one.refetch()} retrying={one.isFetching} stale className="mb-4" />} />
      {editing && (a.kind === "campaign" ? <CampaignWindow a={a} onClose={() => setEditing(false)} /> : <AssignmentWindow a={a} onClose={() => setEditing(false)} />)}
      {again && <CampaignWindow from={a} onClose={(made) => { setAgain(false); if (made) navigate(`/teach/assignments/${made}`) }} />}
      {removing && <RemoveWindow onEdit={() => { setRemoving(false); setEditing(true) }} a={a} locked={one.isError} onDone={() => navigate("/teach/assignments")} onCancel={() => setRemoving(false)} />}
    </>
  )
}

function Ranks({ a }: { a: Assignment }) {
  const ranks = a.units.map((u) => u.rank)
  return (
    <>
      {ranks.map((r, i) => r ? <RankGem key={i} rank={r} small decorative /> : null)}
      {ranks.some(Boolean) && <span className="sr-only">Ranks {ranks.filter(Boolean).join(", ")}: </span>}
    </>
  )
}

/** How many people on it passed the Course, or launched the Blueprint. */
function Progress({ a, n, of: t }: { a: Assignment; n: number; of: number }) {
  // A Campaign's progress is each Course's, on its own page: here, only how many it reaches and how many Courses.
  if (a.kind === "campaign") return <span className="whitespace-nowrap">{peopleWord(t)} · {a.steps?.length ?? 0} Courses</span>
  const what = a.kind === "course" ? "passed" : "launched"
  return (
    <div className="flex items-center gap-2">
      <Bar className="flex-1" label={`People who ${what} it`} value={n} max={t} />
      <span className="text-small whitespace-nowrap">{n}/{t} {what}</span>
    </div>
  )
}

/** locked: the Assignments read failed, so what shows may be out of date: nothing here changes it until a read succeeds. */
function AssignmentDetail({ a, locked, stale, onEdit, onRemove }: { a: Assignment; locked: boolean; stale: ReactNode; onEdit: () => void; onRemove: () => void }) {
  const people = useQuery({ queryKey: ["people"], queryFn: () => api<Person[]>("/api/people") })
  const xp = new Map((people.data ?? []).map((p) => [p.id, p.xp]))
  const classOf = new Map((people.data ?? []).map((p) => [p.id, a.classes.filter((c) => p.classIds.includes(c.id)).map((c) => c.name).join(", ")]))
  const [search, setSearch] = useState("")
  const status = (p: AssignedPerson) => STATUS[p.status] ?? [p.status, "dim"]
  const shown = a.people.filter((p) => found(search, [p.email, status(p)[0], p.pastDue ? "past due" : ""]))
  const keys = a.kind === "course" ? ["passed", "in_progress", "not_started"] : ["launched", "not_started"]
  const late = a.people.filter((p) => p.pastDue).length
  const course = a.kind === "course"
  // Someone measured on another version than the Assignment's units are of: their count is of that version.
  const other = (p: Assignment["people"][number]) => course && !!p.version && p.version !== a.version
  // A Course of activities alone has no Range column.
  const hasRange = !course || a.units.some((u) => u.kind === "range")
  const [ending, setEnding] = useState<AssignedPerson | null>(null)
  return (
    <>
      <PageHeader title={a.title} line={`Assigned to ${a.to}${a.classes.length ? `, ${peopleWord(a.people.length)} now,` : ""} by ${a.createdBy} on ${day(a.createdAt)}.${windowText(a) ? ` Window: ${windowText(a)}.` : ""}`}>
        <div className="flex flex-wrap items-center gap-2">
          <Button asChild variant="plain"><Link to={course ? courseHref(a.slug, a.style) : `/teach/designs/${encodeURIComponent(a.slug)}`}>{!course ? "Open Range design" : a.style === "ctf" ? "Open in Arena" : "Open in Learn"}</Link></Button>
          {course && <Button asChild variant="normal"><Link to={evidenceOf(a.slug)}>People and evidence</Link></Button>}
          <Button variant="normal" disabled={locked} onClick={onEdit}><Pencil aria-hidden /> Change</Button>
        </div>
      </PageHeader>
      {stale}
      <NewerRelease a={a} locked={locked} />
      <div className="mb-4.5 grid grid-cols-[minmax(0,1fr)] gap-4 md:grid-cols-2">
        <section className="panel" aria-labelledby="asg-progress">
          <h2 id="asg-progress" className="section-title mb-2">Progress</h2>
          <dl className="mb-2.5 flex flex-wrap gap-7">
            {keys.map((k) => (
              <div key={k}>
                <dd className="text-title leading-tight font-bold">{a.people.filter((p) => p.status === k).length}</dd>
                <dt className="text-small text-muted">{STATUS[k][0]}</dt>
              </div>
            ))}
            {late > 0 && <div><dd className="text-title leading-tight font-bold text-danger">{late}</dd><dt className="text-small text-muted">Past due</dt></div>}
          </dl>
          <Progress a={a} n={a.people.filter((p) => p.doneAt).length} of={a.people.length} />
        </section>
        <section className="panel" aria-labelledby="asg-what">
          <h2 id="asg-what" className="section-title mb-2">{kindOf(a)}{course && a.version ? `, v${a.version}` : ""}</h2>
          <ul className="mb-2 grid grid-cols-[minmax(0,1fr)] gap-1.5" aria-label={course ? "Units" : "Range design"}>
            {a.units.map((u, i) => u.kind === "range" ? (
              <li key={i} className="flex items-center gap-2.5">
                {u.rank ? <RankGem rank={u.rank} small /> : <span className="bdg warn">Retired</span>}
                <span className="min-w-0 flex-1"><b className="block truncate">{u.title}</b>{course && <span className="block text-small text-muted">Range Unit · {u.blueprint}</span>}</span>
                {course && !u.counted && <span className="bdg dim">Optional</span>}
                {course ? <span className="xpt">{u.xp} XP</span> : <span className="text-small text-muted">Not graded</span>}
              </li>
            ) : (
              <li key={i} className="flex items-center gap-2.5">
                <span className="min-w-0 flex-1"><b className="block truncate">{u.title}</b><span className="block text-small text-muted">{UNIT_KIND[u.kind] ?? "Activity"}</span></span>
                {/* As the learner's outline marks it: a unit that counts toward nothing is practice, or optional. */}
                {!u.counted && <span className="bdg dim">{["quiz", "knowledge_check", "flashcards"].includes(u.kind) ? "Practice" : "Optional"}</span>}
              </li>
            ))}
          </ul>
          {course && (a.units.some((u) => !u.counted) || a.people.some((p) => p.version && p.version !== a.version)) && <p className="mb-1.5 text-small text-muted">{countedLine(a)}</p>}
          {/* The window is the Assignment's; each person's sitting or standing is in the table below. */}
          {!a.open && <p className="text-small text-muted">{a.opensOn && a.opensOn > isoDay(new Date()) ? `Opens on ${day(a.opensOn)}: launches through it are refused until then.`
            : a.closesOn ? `Closed on ${day(a.closesOn)}: launches through it are refused.` : "Closed today: launches through it are refused."}</p>}
        </section>
      </div>
      <FilterLine what="its people" total={a.people.length} shown={shown.length} value={search} onChange={setSearch} />
      {shown.length === 0 ? <p className="text-small text-muted">{a.people.length ? "Nobody matches this filter." : "Nobody is on this Assignment."}</p> : (
        <Table label={`People on ${a.title}`} head={["Person", "Status", ...(course ? ["Units done"] : []), ...(hasRange ? ["Range"] : []), "Due", "Level"]}>
          {shown.map((p) => {
            const [label, tone] = status(p)
            return (
              <tr key={p.id}>
                {/* The name opens this person's evidence in the Course: their units, Attempts and Timeline. */}
                <td><Who email={p.email} avatar={p.avatar} to={course ? evidenceOf(a.slug, p.id) : undefined} opens=": open their evidence" under={!p.direct && classOf.get(p.id) && `through ${classOf.get(p.id)}`} /></td>
                <Cell label="Status">
                  <span className="flex flex-wrap items-center gap-1.5">
                    <Badge tone={tone}>{p.status === "passed" && <Check aria-hidden />}{label}</Badge>
                    {p.doneAt && <span className="text-muted">{day(p.doneAt)}</span>}
                    {p.examState && <Badge tone={examState(p.examState)[1]}>{examState(p.examState)[0]}</Badge>}
                    {p.examState === "open" && (
                      <Button size="sm" variant="normal" disabled={locked} onClick={() => setEnding(p)}>End Exam<span className="sr-only"> for {nameOf(p.email)}</span></Button>
                    )}
                  </span>
                </Cell>
                {course && (
                  <Cell label="Units done" className="sm:w-48">
                    <div className="flex items-center gap-2">
                      <Bar className="flex-1" label={`Units ${nameOf(p.email)} did`} value={p.unitsPassed} max={p.units} />
                      <span>{p.unitsPassed}/{p.units}</span>
                      {other(p) && <span className="text-muted">on v{p.version}</span>}
                    </div>
                  </Cell>
                )}
                {hasRange && (p.ranges.length === 0 ? <NoCell /> : (
                  <Cell label="Range">
                    <RangeLinks ranges={p.ranges} of={p.email} at={`/teach/assignments/${a.id}`} titled={course} />
                  </Cell>
                ))}
                {p.pastDue || a.dueOn ? <Cell label="Due">{p.pastDue ? <Badge tone="bad">Past due</Badge> : day(a.dueOn)}</Cell> : <NoCell />}
                {xp.has(p.id) ? <Cell label="Level">{levelOf(xp.get(p.id)!)}</Cell> : <NoCell />}
              </tr>
            )
          })}
        </Table>
      )}
      <Remove what="Assignment" locked={locked} onRemove={onRemove} />
      {ending && <EndExamWindow a={a} p={ending} onDone={() => setEnding(null)} />}
    </>
  )
}

/** How many of an Assignment's units count toward passing its Course, so its people's "units done" reads plainly: on
 * its version, and anyone measured on another version counts that version's units. */
export function countedLine(a: Pick<Assignment, "units" | "version" | "people">) {
  const n = a.units.filter((u) => u.counted).length
  const counts = `On v${a.version}, ${n} of ${a.units.length} ${a.units.length === 1 ? "unit counts" : "units count"} toward passing${n < a.units.length ? "; the rest are practice or optional" : ""}.`
  const others = [...new Set(a.people.filter((p) => p.version && p.version !== a.version).map((p) => p.version!))].sort()
  return others.length ? `${counts} Anyone on ${others.map((v) => `v${v}`).join(" or ")} counts that version's units, as their row says.` : counts
}

/** Ends one person's sitting of an Exam early, so it is ready for review. */
function EndExamWindow({ a, p, onDone }: { a: Assignment; p: AssignedPerson; onDone: () => void }) {
  const qc = useQueryClient()
  const end = useMutation({
    mutationFn: () => api(`/api/assignments/${a.id}/people/${p.id}/end`, {}),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["assignments"] })
      qc.invalidateQueries({ queryKey: ["reviews"] })
      qc.invalidateQueries({ queryKey: ["status"] }) // the menu counts what waits
      onDone()
    },
  })
  return (
    <ConfirmWindow title={`End the Exam for ${nameOf(p.email)}?`} action={end.isPending ? "Ending..." : "End Exam"} tone="primary" busy={end.isPending} onConfirm={() => end.mutate()} onCancel={onDone}>
      <p>They can launch and Submit nothing more in {a.title}, and it waits for review with what they submitted so far.</p>
      {end.isError && <p role="alert" className="mt-2 text-danger">{end.error.message}</p>}
    </ConfirmWindow>
  )
}

/** New Assignment, or a change to one: what, to whom, and its days. */
function AssignmentWindow({ a, onClose }: { a?: Assignment; onClose: () => void }) {
  const qc = useQueryClient()
  const courses = useQuery({ queryKey: ["courses"], queryFn: () => api<Course[]>("/api/courses") })
  const blueprints = useQuery({ queryKey: ["blueprints"], queryFn: () => api<Blueprint[]>("/api/blueprints") })
  const people = useQuery({ queryKey: ["people"], queryFn: () => api<Person[]>("/api/people") })
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  // The page of a Course or a Class leads here with it chosen already.
  const [from] = useSearchParams()
  const [what, setWhat] = useState(a ? `${a.kind}:${a.slug}` : from.has("course") ? `course:${from.get("course")}` : "")
  const [chosen, setChosen] = useState<number[]>(a?.people.filter((p) => p.direct).map((p) => p.id) ?? [])
  const [chosenClasses, setChosenClasses] = useState<number[]>(a?.classes.map((c) => c.id) ?? from.getAll("class").map(Number))
  const [find, setFind] = useState("")
  const save = useMutation({
    mutationFn: (req: AssignmentRequest) => api(a ? `/api/assignments/${a.id}` : "/api/assignments", req),
    onSuccess: () => { qc.invalidateQueries(); onClose() },
  })
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const f = new FormData(e.currentTarget)
    const [kind, ...slug] = what.split(":")
    save.mutate({ kind, slug: slug.join(":"), personIds: chosen, classIds: chosenClasses, opensOn: String(f.get("opens")), closesOn: String(f.get("closes")), dueOn: String(f.get("due")) })
  }
  const approvedCourses = (courses.data ?? []).filter((c) => c.status === "approved")
  const approvedBlueprints = (blueprints.data ?? []).filter((b) => b.status === "approved")
  const q = find.trim().toLowerCase()
  // While searching, whoever is chosen stays in sight, first.
  const matches = (name: string) => !q || name.toLowerCase().includes(q)
  const first = <T extends { id: number }>(list: T[], ids: number[]) => (q ? [...list.filter((x) => ids.includes(x.id)), ...list.filter((x) => !ids.includes(x.id))] : list)
  const candidates = first((people.data ?? []).filter((p) => !p.deleting && !p.lms && (matches(p.email) || chosen.includes(p.id))), chosen)
  const shownClasses = first((classes.data ?? []).filter((c) => matches(c.name) || chosenClasses.includes(c.id)), chosenClasses)
  const none = !candidates.some((p) => matches(p.email)) && !shownClasses.some((c) => matches(c.name))
  const flip = (id: number) => (c: number[]) => (c.includes(id) ? c.filter((x) => x !== id) : [...c, id])
  const toggle = (id: number) => setChosen(flip(id))
  const toggleClass = (id: number) => setChosenClasses(flip(id))
  const count = chosen.length + chosenClasses.length
  // An Exam is taken only on its days, so both are required; a due day never is.
  const exam = approvedCourses.some((c) => what === `course:${c.slug}` && c.style === "exam")
  return (
    <Window title={a ? `Change the Assignment of ${a.title}` : "New Assignment"} onClose={onClose}
      line={`A Class reaches whoever is in it, and whoever joins later.${a ? " What people did stays." : ""}`}>
      <form className="mt-3" onSubmit={submit}>
            <label htmlFor="asg-what" className="mb-1 block text-small font-semibold">Assign</label>
            <select id="asg-what" required value={what} onChange={(e) => setWhat(e.target.value)} disabled={!!a?.kept} aria-describedby={a?.kept ? "asg-kept" : undefined}
              className="input mb-3">
              <option value="">{courses.isPending || blueprints.isPending ? "Loading Courses and Range designs..." : "Choose a Course or Range design"}</option>
              <optgroup label="Courses">{approvedCourses.map((c) => <option key={c.slug} value={`course:${c.slug}`}>{c.title}{c.public ? "" : " (Private)"}</option>)}</optgroup>
              <optgroup label="Range designs">{approvedBlueprints.map((b) => <option key={b.slug} value={`blueprint:${b.slug}`}>{b.name}{b.public ? "" : " (Private)"}</option>)}</optgroup>
            </select>
            {(courses.isError || blueprints.isError) && (
              <ReadError what="The Courses and Range designs to choose from" error={courses.error ?? blueprints.error} retrying={courses.isFetching || blueprints.isFetching}
                onRetry={() => { if (courses.isError) courses.refetch(); if (blueprints.isError) blueprints.refetch() }} className="-mt-1.5 mb-3" />
            )}
            {a?.kept && <div id="asg-kept" className="-mt-1.5 mb-3"><Note tone="info">Someone has started this Exam through it, so its Course stays; its people and days can still change.</Note></div>}
            <fieldset className="mb-3 min-w-0">
              <legend className="mb-1 text-small font-semibold">To <span className="font-normal text-muted">({count} chosen)</span></legend>
              <Input type="search" aria-label="Find Classes or people" placeholder="Find Classes or people" className="mb-1.5" value={find} onChange={(e) => setFind(e.target.value)} />
              <ul className="max-h-52 overflow-auto rounded-md border bg-control p-1">
                {shownClasses.map((c) => (
                  <li key={`c${c.id}`}>
                    <label className="flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 hover:bg-hover">
                      <input type="checkbox" className="size-4" checked={chosenClasses.includes(c.id)} onChange={() => toggleClass(c.id)} />
                      <span className="bdg info">Class</span>
                      <span className="min-w-0 flex-1 font-semibold [overflow-wrap:anywhere]">{c.name}</span>
                      <span className="flex-none text-small text-muted">{peopleWord(c.members.length)}</span>
                    </label>
                  </li>
                ))}
                {candidates.map((p) => (
                  <li key={p.id}>
                    <label className="flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 hover:bg-hover">
                      <input type="checkbox" className="size-4" checked={chosen.includes(p.id)} onChange={() => toggle(p.id)} />
                      <Avatar email={p.email} avatar={p.avatar} size={22} />
                      <span className="min-w-0 [overflow-wrap:anywhere]">{p.email}</span>
                    </label>
                  </li>
                ))}
                {/* Loading, unavailable, nobody at all, and nobody matching are four different things. */}
                {(people.isPending || classes.isPending) && <li role="status" className="p-2 text-small text-muted">Loading people and Classes...</li>}
                {!people.isPending && !classes.isPending && !people.isError && !classes.isError && none && (
                  <li className="p-2 text-small text-muted">{q ? `Nobody matches "${find.trim()}".` : "Nobody to assign yet: invite people under Classes."}</li>
                )}
              </ul>
              {(people.isError || classes.isError) && (
                <ReadError what="People and Classes" error={people.error ?? classes.error} retrying={people.isFetching || classes.isFetching}
                  onRetry={() => { if (people.isError) people.refetch(); if (classes.isError) classes.refetch() }} className="mt-1.5" />
              )}
            </fieldset>
            <div className="mb-2 grid grid-cols-1 gap-2 sm:grid-cols-3">
              {([["opens", "Opens", a?.opensOn, exam], ["closes", "Closes", a?.closesOn, exam], ["due", "Due", a?.dueOn, false]] as const).map(([name, label, value, required]) => (
                <div key={name}>
                  <label htmlFor={`asg-${name}`} className="mb-1 block text-small font-semibold">{label}{!required && <> <span className="font-normal text-muted">(optional)</span></>}</label>
                  {/* Focus sits on a segment inside a date field, where Chromium may match neither :focus-visible nor :focus, so its ring keys on :focus-within. */}
                  <Input id={`asg-${name}`} name={name} type="date" required={required} defaultValue={value ?? ""} />
                </div>
              ))}
            </div>
            <p className="mb-1 text-small text-muted">{exam ? "An Exam is taken only on its days, from the day it opens to the day it closes. " : ""}A launch is refused before it opens and after it closes. A due date never blocks; it marks who is past due.</p>
            {save.isError && <Note tone="bad" role="alert" className="mt-2">{save.error.message}</Note>}
            <div className="mt-4 flex justify-end gap-2">
              <Button type="button" variant="plain" onClick={onClose}>Cancel</Button>
              <Button type="submit" disabled={save.isPending || !what || count === 0}>{a ? "Save" : "Assign"}</Button>
            </div>
      </form>
    </Window>
  )
}

const NAMED = 5

/** Asks before an Assignment goes. A Course may have several, so it says whose this one is and when it runs. */
function RemoveWindow({ a, locked, onDone, onCancel, onEdit }: { onEdit: () => void; a: Assignment; locked: boolean; onDone: () => void; onCancel: () => void }) {
  const qc = useQueryClient()
  const named = [...a.classes.map((c) => `Class ${c.name}`), ...a.people.filter((p) => p.direct).map((p) => p.email)]
  const campaign = a.kind === "campaign"
  // Keep the review fixed until the user cancels, even if a live refresh invalidates the Assignment.
  const impact = useQuery({
    queryKey: ["removal", a.id], enabled: campaign, staleTime: "static", gcTime: 0, retry: false,
    queryFn: () => api<RemovalImpact>(`/api/assignments/${a.id}/impact`),
  })
  const result = impact.data
  const remove = useMutation({
    mutationFn: () => api(`/api/assignments/${a.id}/delete${result?.review ? "?review=" + result.review : ""}`, {}),
    onSuccess: () => { qc.invalidateQueries(); onDone() },
  })
  return (
    a.kept ? (
      <ConfirmWindow title={`The Assignment of ${a.title} stays`} action="Remove" busy onConfirm={() => {}} onCancel={onCancel}>
        Someone has started this Exam through it, and it holds their sitting and its sign-off, so it cannot be removed. Change its people or days instead.
      </ConfirmWindow>
    ) : <ConfirmWindow safeFirst title={`Remove the Assignment of ${a.title}?`} action="Remove"
      extra={campaign && <Button variant="plain" disabled={locked || remove.isPending} onClick={onEdit}>Change Closes instead</Button>}
      disabled={locked || (campaign && (!result || impact.isError || remove.isError))} busy={remove.isPending} onConfirm={() => remove.mutate()} onCancel={onCancel}>
      <p>This one is for {peopleWord(a.people.length)} now, {windowText(a) || "always open"}:</p>
      <ul className="my-1.5 list-disc pl-5 font-semibold text-ink [overflow-wrap:anywhere]">
        {named.slice(0, NAMED).map((x) => <li key={x}>{x}</li>)}
        {named.length > NAMED && <li>and {named.length - NAMED} more</li>}      </ul>      They keep their Attempts, passes, and Ranges. {a.kind === "campaign" ? "Its Courses no longer open through it: a Private one shows for them only if something else gives it." : <>{a.kind === "course" ? "A Private Course" : "A Private Range design"} no longer shows for them unless another Assignment gives it.</>}
      {campaign && <div className="my-2 space-y-2">
        <p>Completion receipts stay. Change Closes to stop new launches and keep the work.</p>
        {impact.isError ? <p role="alert">Could not check saved work. Cancel and reopen to review it.</p> : !result ? <p>Checking saved work…</p> :
          result.rubric && <>
            <p className="font-semibold text-danger">Removal permanently deletes the rubric and all portfolio work, including previous reviews and work by former members.</p>
            <ul>
              <li>Submissions: {result.submissions}</li>
              <li>Portfolios with feedback: {result.feedback}</li>
              <li>Draft marks: {result.drafts}</li>
              <li>Released grades: {result.grades}</li>
            </ul>
            <p>The results export omits the rubric, submissions, feedback and grades.</p>
          </>}
      </div>}
      {locked && <p role="alert" className="mt-2 text-gold">The Assignment could not be refreshed. Cancel and retry the read before removing it.</p>}
      {remove.isError && <p role="alert" className="mt-2 text-danger">{remove.error.message}</p>}
    </ConfirmWindow>
  )
}

/** A Campaign drilled down: its goal, its Courses in order, and who its Class reaches now. */
function CampaignDetail({ a, locked, stale, onEdit, onAgain, onRemove }: { a: Assignment; locked: boolean; stale: ReactNode; onEdit: () => void; onAgain: () => void; onRemove: () => void }) {
  const steps = a.steps ?? []
  const [search, setSearch] = useState("")
  // Each member as their Home shows them: how many Courses count, the one they are at, and what comes next.
  const rows = a.people.map((p) => ({ p, c: p.campaign, next: p.campaign ? campaignNext(p.campaign, a) : undefined }))
  const shown = rows.filter(({ p, next }) => found(search, [p.email, next?.label, next?.at?.title, p.pastDue ? "past due" : ""]))
  const ranged = a.people.some((p) => p.ranges.length > 0)
  const count = (label: string) => rows.filter((r) => r.next?.label === label).length
  return (
    <>
      <PageHeader title={<span className="[overflow-wrap:anywhere]">{a.title}</span>} line={`Campaign for ${a.to}, ${locked ? "" : `${peopleWord(a.people.length)} now, `}by ${a.createdBy} on ${day(a.createdAt)}.${windowText(a) ? ` Window: ${windowText(a)}.` : ""}`}>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="plain" onClick={onAgain}><Copy aria-hidden /> Use again</Button>
          <Button variant="normal" disabled={locked} onClick={onEdit}><Pencil aria-hidden /> Change</Button>
        </div>
      </PageHeader>
      {stale}
      {/* A Course with no live version stays required: staff see it before anyone asks. */}
      {(a.gaps?.length ?? 0) > 0 && (
        <ul className="mb-4 grid grid-cols-[minmax(0,1fr)] gap-1.5 [overflow-wrap:anywhere]" aria-label="Courses unavailable through this Campaign">
          {a.gaps!.map((g) => <li key={g}><Note tone="warn">{g}</Note></li>)}
        </ul>
      )}
      <div className="mb-4.5 grid grid-cols-[minmax(0,1fr)] gap-4 md:grid-cols-2">
        <section className="panel" aria-labelledby="cmp-goal">
          <h2 id="cmp-goal" className="section-title mb-2">Goal</h2>
          <p className="mb-2 text-small whitespace-pre-line [overflow-wrap:anywhere]">{a.goal}</p>
          <p className="text-small text-muted">Members see this goal and the order. A locked Private Course stays unnamed unless another grant lets them see it.</p>
        </section>
        <section className="panel" aria-labelledby="cmp-courses">
          <h2 id="cmp-courses" className="section-title mb-2">Courses, in order</h2>
          <ol className="mb-2 grid grid-cols-[minmax(0,1fr)] gap-1.5" aria-label="Courses in order">
            {steps.map((s) => (
              <li key={s.position} className="grid grid-cols-[1.5rem_minmax(0,1fr)] items-center gap-x-2.5 sm:grid-cols-[1.5rem_minmax(0,1fr)_auto]">
                <span className="text-small text-muted">{s.position}.</span>
                <span className="[overflow-wrap:anywhere]"><b>{s.title}</b><span className="block text-small text-muted">{s.slug}</span></span>
                {s.slug && <Link className="col-start-2 text-small font-semibold text-accent hover:underline sm:col-start-3" to={evidenceOf(s.slug)}>People and evidence<span className="sr-only"> of {s.title} ({s.slug})</span></Link>}
              </li>
            ))}
          </ol>
          <p className="text-small text-muted">
            {!a.open ? "Closed now: launches through it are refused. Other Assignments of these Courses hold on their own days."
              : a.gaps?.length || !a.classes.length ? "Window open." : "Window open: its first Course can be launched through it today."}
            {!!a.gaps?.length && " Members cannot launch an unavailable Course or any Course after it through this Campaign. It opens again once a new release of it is published in the Forge."}
          </p>
          <p className="mt-1 text-small text-muted">Members stay on the release they started. A Course's own page gives them its newest one. The order and the Class stay. {a.completed ? "Someone has completed it, so no Course can be added." : "A Course can be added at the end until someone completes it."}</p>
        </section>
      </div>
      {a.people.length > 0 && (
        <FilterLine what="its people" total={a.people.length} shown={shown.length} value={search} onChange={setSearch}>
          <dl className="flex flex-wrap gap-x-5 gap-y-1 text-small text-muted">
            {["Finished", "In progress", "Waiting", "Not started", "Window closed", `Opens ${day(a.opensOn)}`].map((k) => count(k) > 0 && (
              <div key={k} className="flex items-baseline gap-1.5"><dd className="font-bold text-ink">{count(k)}</dd><dt>{k}</dt></div>
            ))}
          </dl>
        </FilterLine>
      )}
      {a.people.length === 0 ? (
        <EmptyState small title={locked ? "Retry to check current membership." : a.classes.length ? `Nobody is in ${a.to} yet.` : "The Class was deleted."}>
          {!locked && (a.classes.length ? "Whoever joins it gets the Campaign at once." : "Use again gives its Courses to another Class.")}
        </EmptyState>
      ) : shown.length === 0 ? <p className="text-small text-muted">Nobody matches this filter.</p> : (
        <Table label={`People on ${a.title}`} head={["Person", "Courses done", "Next", ...(ranged ? ["Range"] : []), "Due"]}>
          {shown.map(({ p, c, next }) => {
            const n = c?.steps.length ?? steps.length
            const at = next?.at?.slug ? next.at : undefined
            return (
              <tr key={p.id}>
                {/* The name opens this person's evidence in the Course they are at, on the version it measures. */}
                <td><Who email={p.email} avatar={p.avatar} to={at && evidenceOf(at.slug!, p.id, at.version)} opens={at && ` (${p.email}): open their evidence in ${at.title}${at.version ? ` v${at.version}` : ""}`} /></td>
                <Cell label="Courses done">
                  <span className="flex items-center gap-2">
                    <Bar className="w-16 flex-none" label={`Courses that count for ${p.email}`} value={c?.stepsDone ?? 0} max={n} />
                    <span className="whitespace-nowrap">{c?.stepsDone ?? 0}/{n} done</span>
                  </span>
                </Cell>
                {next ? (
                  <Cell label="Next" className="sm:max-w-md">
                    <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                      <Badge tone={next.tone}>{next.label === "Finished" && <Check aria-hidden />}{next.label}</Badge>
                      <span className="text-muted [overflow-wrap:anywhere]">{next.text}</span>
                    </span>
                  </Cell>
                ) : <NoCell />}
                {ranged && (p.ranges.length ? <Cell label="Range"><RangeLinks ranges={p.ranges} of={p.email} at={`/teach/assignments/${a.id}`} /></Cell> : <NoCell />)}
                {p.pastDue || a.dueOn ? <Cell label="Due">{p.pastDue ? <Badge tone="bad">Past due</Badge> : day(a.dueOn)}</Cell> : <NoCell />}
              </tr>
            )
          })}
        </Table>
      )}
      <TeachCampaignAssessment key={a.id} assignment={a} locked={locked} />
      <Remove what="Campaign" locked={locked} onRemove={onRemove} />
    </>
  )
}

/** The way out, away from the page's work. */
const Remove = ({ what, locked, onRemove }: { what: string; locked: boolean; onRemove: () => void }) => (
  <Button variant="plain" className="mt-4.5 text-danger hover:text-danger" disabled={locked} onClick={onRemove}>Remove {what}</Button>
)

/** New Campaign: a title, a goal, at least two live Courses or CTFs in order, one Class, and its days. With from, one
 * that starts as a copy of another. With a, a change to that one: its Class and the Courses it has stay as they are. */
function CampaignWindow({ a, from, initialClass = "", onClose }: { initialClass?: string; a?: Assignment; from?: Assignment; onClose: (made?: number) => void }) {
  const qc = useQueryClient()
  const courses = useQuery({ queryKey: ["courses"], queryFn: () => api<Course[]>("/api/courses") })
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes"), enabled: !a })
  const [classId, setClassId] = useState(initialClass)
  const [path] = useSearchParams()
  const start = a ?? from
  const [title, setTitle] = useState(start?.title ?? path.get("path") ?? "")
  const [goal, setGoal] = useState(start?.goal ?? "")
  const [picked, setChosen] = useState<string[]>(start?.steps?.flatMap((s) => s.slug ?? []) ?? [...new Set(path.getAll("step"))])
  const [adding, setAdding] = useState("")
  const save = useMutation({
    mutationFn: (req: AssignmentRequest) => api<Created | undefined>(a ? `/api/assignments/${a.id}` : "/api/assignments", req),
    onSuccess: (made) => { qc.invalidateQueries(); onClose(made?.id) },
  })
  // A Campaign never holds an Exam.
  const fits = new Map((courses.data ?? []).filter((c) => c.status === "approved" && c.style !== "exam").map((c) => [c.slug, c]))
  const home = useQuery({ queryKey: ["home"], queryFn: () => api<Home>("/api/home"), enabled: !start })
  const paths = studyPaths(home.data?.courses).filter((p) => p.courses.every((c) => fits.has(c.slug)))
  const titleOf = (slug: string) => fits.get(slug)?.title ?? start?.steps?.find((s) => s.slug === slug)?.title ?? slug
  const fixed = a?.steps?.length ?? 0
  // A copy starts without the Courses that have no live release any more.
  const gone = from && courses.data ? (from.steps ?? []).flatMap((s) => s.slug ?? []).filter((slug) => !fits.has(slug)) : []
  const chosen = picked.filter((slug) => !gone.includes(slug))
  const move = (i: number, by: number) => {
    const next = [...chosen]
    const to = i + by
    ;[next[i], next[to]] = [next[to], next[i]]
    setChosen(next)
    // At either end the pressed arrow becomes disabled. Keep focus on the Course that moved.
    const direction = to === fixed || (by > 0 && to < next.length - 1) ? "down" : "up"
    requestAnimationFrame(() => document.getElementById(`cmp-${direction}-${to}`)?.focus())
  }
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const f = new FormData(e.currentTarget)
    save.mutate({ kind: "campaign", slug: "", title: String(f.get("title")), goal: String(f.get("goal")), courses: chosen, personIds: [], classIds: a ? a.classes.map((c) => c.id) : [Number(f.get("class"))],
      opensOn: String(f.get("opens")), closesOn: String(f.get("closes")), dueOn: String(f.get("due")) })
  }
  return (
    <Window title={a ? `Change ${a.title}` : from ? `Use ${from.title} again` : "New Campaign"} onClose={() => onClose()} back={start ? undefined : "new-campaign"}
      line={a ? "Members see the change at once. What they opened, passed and completed stays."
        : "Members of one Class take these Courses in order. Each later Course stays locked until they finish the preceding Courses. Once saved, the order and the Class stay; a Course can only be added at the end."}>
      <form className="mt-3" onSubmit={submit}>
            {!start && <CampaignPlan fits={fits} locked={!courses.isSuccess || save.isPending} apply={plan => {
              setTitle(plan.title)
              setGoal(plan.goal)
              setChosen(plan.courses)
              setAdding("")
              save.reset()
            }} />}
            {!start && paths.length > 0 && <div className="mb-3">
              <label htmlFor="cmp-path" className="mb-1 block text-small font-semibold">Start from a Path <span className="font-normal text-muted">(optional)</span></label>
              <select id="cmp-path" className="input" value="" disabled={save.isPending} onChange={(e) => { const p = paths.find((x) => x.key === e.target.value); if (p) { setTitle(p.title); setChosen(p.courses.map((c) => c.slug)); setAdding(""); save.reset() } }}>
                <option value="">Choose a Path</option>
                {paths.map((p) => <option key={p.key} value={p.key}>{p.title} ({p.courses.length} Courses)</option>)}
              </select>
              <p className="mt-1 text-small text-muted">It fills in the title and its Courses in their order, each in the version that is live now.</p>
            </div>}
            <label htmlFor="cmp-title" className="mb-1 block text-small font-semibold">Title</label>
            <Input id="cmp-title" name="title" required maxLength={200} value={title} onChange={e => setTitle(e.target.value)} className="mb-3" />
            <label htmlFor="cmp-goal-text" className="mb-1 block text-small font-semibold">Goal</label>
            <textarea id="cmp-goal-text" name="goal" required maxLength={2000} rows={3} value={goal} onChange={e => setGoal(e.target.value)} aria-describedby="cmp-goal-help" className="input mb-1 py-1.5" />
            <p id="cmp-goal-help" className="mb-3 text-small text-muted">Every member reads the goal. Leave out Private titles that only some members may see.</p>
            <fieldset className="mb-3">
              <legend className="mb-1 text-small font-semibold">Courses, in order <span className="font-normal text-muted">({chosen.length} chosen, at least 2)</span></legend>
              <span className="sr-only" role="status">{chosen.length ? `Course order: ${chosen.map((slug) => `${titleOf(slug)} (${slug})`).join(", ")}` : "No Courses chosen"}</span>
              {chosen.length > 0 && (
                <ol className="mb-1.5 grid grid-cols-[minmax(0,1fr)] gap-1 rounded-md border bg-control p-1" aria-label="Chosen Courses, in order">
                  {chosen.map((slug, i) => (
                    <li key={slug} className="flex items-center gap-1.5 rounded px-1.5 py-1">
                      <span className="w-5 text-small text-muted">{i + 1}.</span>
                      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><b>{titleOf(slug)}</b><span className="block text-small text-muted">{slug}</span></span>
                      {i >= fixed && (
                        <>
                          <Button type="button" size="icon-sm" variant="plain" id={`cmp-up-${i}`} aria-label={`Move ${titleOf(slug)} (${slug}) up`} disabled={i === fixed} onClick={() => move(i, -1)}><ArrowUp aria-hidden /></Button>
                          <Button type="button" size="icon-sm" variant="plain" id={`cmp-down-${i}`} aria-label={`Move ${titleOf(slug)} (${slug}) down`} disabled={i === chosen.length - 1} onClick={() => move(i, 1)}><ArrowDown aria-hidden /></Button>
                          <Button type="button" size="icon-sm" variant="plain" aria-label={`Take ${titleOf(slug)} (${slug}) out`} onClick={() => { setChosen(chosen.filter((x) => x !== slug)); document.getElementById("cmp-add")?.focus() }}><X aria-hidden /></Button>
                        </>
                      )}
                    </li>
                  ))}
                </ol>
              )}
              {gone.length > 0 && <p className="mb-1.5 text-small text-gold">Left out, as no release of it is live now: {gone.map(titleOf).join(", ")}.</p>}
              {a?.completed ? <p className="text-small text-muted">Someone has completed this Campaign, so no Course can be added. Use again makes a new one from it.</p> : (
                <div className="flex gap-2">
                  <select id="cmp-add" aria-label="Course to add" value={adding} onChange={(e) => setAdding(e.target.value)} className="input mb-0 min-w-0 flex-1">
                    <option value="">{courses.isPending ? "Loading Courses..." : "Choose a Course to add"}</option>
                    {[...fits.values()].filter((c) => !chosen.includes(c.slug)).map((c) => <option key={c.slug} value={c.slug}>{c.title} ({c.slug}{c.style === "ctf" ? ", CTF" : ""}){c.public ? "" : " (Private)"}</option>)}
                  </select>
                  <Button type="button" variant="normal" disabled={!adding} onClick={() => { setChosen([...chosen, adding]); setAdding(""); document.getElementById("cmp-add")?.focus() }}><Plus aria-hidden /> Add</Button>
                </div>
              )}
              {courses.isError && <ReadError what="The Courses to choose from" error={courses.error} stale={!!courses.data} retrying={courses.isFetching} onRetry={() => courses.refetch()} className="mt-1.5" />}
            </fieldset>
            {a ? <p className="mb-3 text-small"><b className="font-semibold">Class</b> {a.classes[0]?.name ?? "Deleted"}</p> : (
              <>
                <label htmlFor="cmp-class" className="mb-1 block text-small font-semibold">Class</label>
                <select id="cmp-class" name="class" required value={classId} onChange={event => setClassId(event.target.value)} className="input mb-3">
                  <option value="">{classes.isPending ? "Loading Classes..." : classes.isError && !classes.data ? "Classes unavailable" : classes.data?.length ? "Choose one Class" : "No Classes yet: an Admin makes one under Classes"}</option>
                  {(classes.data ?? []).map((c) => <option key={c.id} value={c.id}>{c.name} ({peopleWord(c.members.length)})</option>)}
                </select>
                {classes.isError && <ReadError what="The Classes" error={classes.error} stale={!!classes.data} retrying={classes.isFetching} onRetry={() => classes.refetch()} className="-mt-1.5 mb-3" />}
              </>
            )}
            <div className="mb-2 grid grid-cols-1 gap-2 sm:grid-cols-3">
              {([["opens", "Opens", a?.opensOn], ["closes", "Closes", a?.closesOn], ["due", "Due", a?.dueOn]] as const).map(([name, label, value]) => (
                <div key={name}>
                  <label htmlFor={`cmp-${name}`} className="mb-1 block text-small font-semibold">{label} <span className="font-normal text-muted">(optional)</span></label>
                  <Input id={`cmp-${name}`} name={name} type="date" defaultValue={value ?? ""} />
                </div>
              ))}
            </div>
            <p className="mb-1 text-small text-muted">Outside its days a launch through the Campaign is refused; other Assignments of its Courses hold on their own. A due date never blocks.</p>
            {save.isError && <Note tone="bad" role="alert" className="mt-2">{save.error.message}</Note>}
            <div className="mt-4 flex justify-end gap-2">
              <Button type="button" variant="plain" onClick={() => onClose()}>Cancel</Button>
              <Button type="submit" disabled={save.isPending || (!a && (courses.isError || classes.isError || chosen.length < 2))}>{a ? "Save" : "Assign Campaign"}</Button>
            </div>
      </form>
    </Window>
  )
}
