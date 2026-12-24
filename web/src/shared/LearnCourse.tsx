import { useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowDown, ArrowRight, CalendarDays, Check, Clock, ExternalLink, FileText, ListChecks, Network, Send, Server } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { Link, useLocation, useParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { AUOutcome, AUOutcomes, Launch, LearnCourse, LearnUnit, Me, Scoreboard, Status } from "@/api/types"
import { Avatar, Badge, Button, Loading, nameOf, Note, PageHeader, RankGem, ReadError } from "@/components/ui"
import { cookiesApart } from "@/lib/cookies"
import { auRow, duration, examState, KIND_WORD, LEARN_LINE, outlineUnits, passAt, plural, rangeUnits, requirements, segments, styleBadge, submitsLeft, summaryOf, unitHref } from "@/lib/course"
import { day, days, minute, until } from "@/lib/format"
import { mayEnter } from "@/lib/sites"
import { freeGB } from "@/lib/theme"
import { CourseMarkdown } from "@/shared/CourseMarkdown"
import { BlueprintArt } from "@/shared/Design"
import { Cell } from "@/shared/Listing"
import { OutlineRow, Passed, UnitState } from "@/shared/Outline"
import { StateBadge } from "@/shared/RangeState"
import { NoCourse, useLearnCourse, useOwnSite } from "@/shared/RangeUnit"
import { useTrail } from "@/shared/trail"

/** One Course as a full preview: what it teaches, every unit with its Checks and cost, and where to start. Nothing here deploys. */
export function LearnCoursePage() {
  const slug = useParams().slug ?? ""
  const course = useLearnCourse(slug)
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const usage = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") }).data?.usage
  const c = course.data
  const elsewhere = useOwnSite(c)
  const ranked = !!useScoreboards(slug, !!c?.scoreboard).data?.length
  useTrail(c?.title)
  if (!c && course.isError) return <><PageHeader title="Course" line={LEARN_LINE} /><NoCourse course={course} /></>
  if (!c) return <><PageHeader title="Course" line={LEARN_LINE} /><Loading what="the Course" /></>
  if (elsewhere) return elsewhere
  const staff = mayEnter(me, "teach")
  const units = rangeUnits(c.units)
  // One ordered outline: every unit that launches (a Range Unit, an activity the Course player records, a
  // publisher's AU) is a row of it, and a page to read stays where it was written, between them.
  const outline = outlineUnits(c.units)
  const activities = outline.filter((u) => u.kind !== "range")
  const pages = c.units.filter((u) => u.kind === "page" && !activities.includes(u))
  const publishers = outline.some((u) => u.kind === "publisher")
  // How far the person is, the same as every other read shows it: units whose moveOn counts, on this version.
  const passed = c.progress?.unitsPassed ?? 0
  const total = c.progress?.units ?? 0
  const earned = units.filter((u) => u.passedAt).reduce((n, u) => n + (u.xp ?? 0), 0)
  const checks = units.flatMap((u) => u.checks ?? [])
  const points = checks.reduce((n, k) => n + k.points, 0)
  const started = units.some((u) => u.passedAt || u.range || u.attempts?.length)
  const exam = c.exam
  // Continue: the unit the server picks, as Home does; none when nothing outstanding can be launched today.
  const next = c.next ? outline.find((u) => u.key === c.next!.unit) : undefined
  const first = units.find((u) => u.blueprint)?.blueprint
  const heaviest = units.map((u) => u.blueprint).filter((b) => !!b).sort((a, b) => b!.ramGB - a!.ramGB)[0]
  const banner = c.banner ? `/api/courses/${c.id}/files/banner.png` : undefined
  // What was signed off: of a sitting, or of staff's own, whom the Exam itself shows whole.
  const signed = exam?.state === "passed" || exam?.state === "failed" ? { result: exam.state, note: exam.note } : c.signed
  const begun = started || (c.progress?.status ?? "not_started") !== "not_started"
  // Once passed, the first unit that can still be opened, read-only: a Range Unit's page, an activity's Review, or a
  // publisher's AU's Review (only once it is done). None when nothing can be.
  // The first counted one first: Review leads to the work that earned the pass, not a practice unit before it.
  const reviewable = (u: LearnUnit) => !u.blocked && (u.kind === "range" || (u.kind === "publisher" ? u.satisfied : true))
  const review = c.passedAt && !exam && !c.retired
    ? outline.find((u) => reviewable(u) && u.satisfied !== undefined) ?? outline.find(reviewable)
    : undefined
  // A Course read that failed again shows what was last read: nothing launches from it until a read succeeds.
  const stale = course.isError
  const cta = c.retired || stale || (exam && exam.state !== "open") ? null : review ? `Review: ${review.title}` : next ? `${begun ? "Continue" : "Start"}: ${next.title}` : null
  const submits = units.reduce((n, u) => n + (u.submits ?? 0), 0)
  const used = units.reduce((n, u) => n + Math.min(u.submitsUsed ?? 0, u.submits ?? 0), 0)
  const ctaUnit = review ?? next
  return (
    <>
      <section className="panel mb-5 grid p-0 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]" aria-label="About this Course">
        <div className="order-2 flex min-w-0 flex-col gap-3 p-5 md:order-1 md:p-6">
          <div className="flex flex-wrap items-center gap-2">
            <span className="slot-label">{styleBadge(c.style)[0]}</span>
            {c.passedAt && !exam && <Passed at={c.passedAt} />}
            {exam && <Badge tone={examState(exam.state)[1]}>{examState(exam.state)[0]}</Badge>}
            {staff && <span className={`bdg ${c.public ? "info" : "dim"}`}>{c.public ? "Public" : "Private"}</span>}
            {staff && <span className="text-small text-muted">v{c.version}</span>}
          </div>
          <h1>{c.title}</h1>
          <p className="text-body text-muted">{c.description || (exam ? `An Exam, open on ${days(exam)}. Its pages and Range Units show only on its days.` : units.length > 0 ? "Read its pages, do its units, and launch a Range for each Range Unit." : activities.length > 0 ? "Read its pages and do its activities. It has no Range to launch." : "Read its pages. It has no Range to launch.")}</p>
          {!exam && requirements(c.units, c.style) && <p className="text-small text-muted">{requirements(c.units, c.style)}</p>}
          <ul className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-small text-muted" aria-label="At a glance">
            {exam && <li className="inline-flex items-center gap-1"><CalendarDays className="size-3.5" aria-hidden />{days(exam)}</li>}
            {units.length === 0 && pages.length > 0 && <li className="inline-flex items-center gap-1"><FileText className="size-3.5" aria-hidden />{pages.length} {pages.length === 1 ? "page" : "pages"}</li>}
            {units.length > 0 && <>
            {units.some((u) => u.blueprint) && <li className="inline-flex items-center gap-1">{units.map((u) => u.blueprint && <RankGem key={u.key} rank={u.blueprint.rank} small />)}</li>}
            <li className="inline-flex items-center gap-1"><Network className="size-3.5" aria-hidden />{units.length} Range {units.length === 1 ? "Unit" : "Units"}</li>
            {pages.length > 0 && <li className="inline-flex items-center gap-1"><FileText className="size-3.5" aria-hidden />{pages.length} {pages.length === 1 ? "page" : "pages"}</li>}
            <li className="inline-flex items-center gap-1"><ListChecks className="size-3.5" aria-hidden />{plural(checks.length, "Check")}, {points} pts</li>
            {submits > 0 && <li className="inline-flex items-center gap-1"><Send className="size-3.5" aria-hidden />{plural(submits, "Submit")}</li>}
            {c.minutes > 0 && <li className="inline-flex items-center gap-1"><Clock className="size-3.5" aria-hidden />about {duration(c.minutes)}</li>}
            <li className="xpt">{c.xp} XP</li>
            </>}
          </ul>
          {exam ? units.length > 0 && (
            <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5">
              <div className="prog min-w-24 flex-1" role="progressbar" aria-label="Submits used" aria-valuenow={used} aria-valuemin={0} aria-valuemax={submits}>
                <i style={{ width: `${(100 * used) / Math.max(submits, 1)}%` }} />
              </div>
              <span className="text-small text-muted">{used} of {plural(submits, "Submit")} used{exam.state === "open" && exam.closesAt && ` · closes ${until(exam.closesAt)}`}</span>
            </div>
          ) : total > 0 && (
            <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5">
              <div className="prog min-w-24 flex-1" role="progressbar" aria-label="Units done" aria-valuenow={passed} aria-valuemin={0} aria-valuemax={total}>
                <i style={{ width: `${(100 * passed) / Math.max(total, 1)}%` }} />
              </div>
              <span className="text-small text-muted">{passed} of {total} required done{units.length > 0 && <> · {earned} of {c.xp} XP</>}</span>
            </div>
          )}
          {c.retired && <Note tone="warn" id="course-retired">This Course is retired, so it cannot be started.{units.some((u) => u.range) ? " Its Ranges you hold stay until you destroy them." : ""}</Note>}
          {exam?.state === "scheduled" && <Note tone="warn">{exam.blocked} Its pages and Range Units show here on its days.</Note>}
          {exam?.state === "review" && <Note tone="ok" role="status">Your Exam is waiting for review. An Instructor signs it off, and you will see passed or failed here.</Note>}
          {signed && (
            <Note tone={signed.result === "passed" ? "ok" : "bad"} role="status">
              <p>An Instructor signed off your Exam: <b>{signed.result}</b>.{signed.result === "passed" ? " Its Range Units and their XP are yours." : " Ask your Instructor about a retake."}</p>
              {signed.note && <blockquote className="mt-1.5 border-l-2 border-border pl-2.5 whitespace-pre-wrap text-ink" aria-label="Note from your Instructor">{signed.note}</blockquote>}
            </Note>
          )}
          {exam?.state === "open" && <Note tone="warn">This is an Exam: each Range Unit takes a set number of Submits, and you see no results or hints for them until an Instructor reviews it. Reset does not use a Submit.{outline.some((u) => (u.kind === "quiz" || u.kind === "knowledge_check") && u.satisfied === undefined) && " A practice activity in it shows its own score: that is feedback for you, and counts for nothing in the Exam."}{publishers && " A publisher's activity in it may show its own feedback: that is the publisher's, is not assessed and counts for nothing in the Exam."}</Note>}
          {course.isError && <ReadError what="This Course" error={course.error} onRetry={() => course.refetch()} retrying={course.isFetching} stale />}
          {/* The board is below the outline, so who has passed is led to it. */}
          {c.passedAt && ranked && <Button asChild variant="normal" className="w-fit"><a href="#scoreboard-title">See the Scoreboard <ArrowDown aria-hidden /></a></Button>}
          {cta && ctaUnit && (
            <div className="mt-1 flex flex-wrap items-center gap-3">
              <Button asChild className="h-auto py-2.5">
                <Link to={unitHref(c, ctaUnit, !!review && ctaUnit.kind !== "range", c.id)}>{cta} <ArrowRight aria-hidden /></Link>
              </Button>
              <span className="text-small text-muted">
                {ctaUnit.kind === "range" ? "Opens the unit to read first. Nothing deploys until you press Launch there." : ctaUnit.kind === "publisher" ? `Its ${review ? "Review" : "Open"} launches it in a window of its own. No Range, nothing deploys.` : "Opens it in the Course player. No Range, nothing deploys."}
              </span>
            </div>
          )}
        </div>
        <div className="order-1 min-h-40 overflow-hidden rounded-t-[5px] md:order-2 md:rounded-l-none md:rounded-r-[5px]">
          {first ? <BlueprintArt b={first} src={banner} className="h-full min-h-40" /> : <div className="art hue-gray h-full min-h-40" aria-hidden><img src={banner ?? "/art/banner-generic.png"} alt="" /></div>}
        </div>
      </section>

      <div className={`grid grid-cols-[minmax(0,1fr)] items-start gap-5 ${units.length > 0 ? "lg:grid-cols-[minmax(0,1fr)_minmax(320px,0.42fr)]" : ""}`}>
        <div className="grid min-w-0 gap-5">
          {c.objectives.length > 0 && (
            <section className="panel" aria-labelledby="learn-title">
              <h2 id="learn-title" className="section-title mb-3">What you'll learn</h2>
              <ul className="grid gap-x-6 gap-y-2 sm:grid-cols-2">
                {c.objectives.map((o, i) => <li key={i} className="flex gap-2"><Check className="mt-0.5 size-4 flex-none text-green" aria-hidden />{o}</li>)}
              </ul>
            </section>
          )}
          {(outline.length > 0 || pages.length > 0) && (
            <Outline c={c} outline={outline} stale={stale} next={next && !c.passedAt && exam?.state !== "review" && !(exam && signed) ? next : undefined} />
          )}
          {c.scoreboard && <Scoreboards slug={c.slug} />}
        </div>

        {units.length > 0 && <aside className="panel grid gap-4 lg:sticky lg:top-19" aria-labelledby="before-title">
          <h2 id="before-title" className="section-title">Before you launch</h2>
          <p className="text-small text-muted">Each Range Unit deploys a Range of its own when you press Launch on its page. That takes a few minutes, or about half an hour for a Windows domain; read on while it runs, and destroy it when you are done.</p>
          <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-2 text-small [&>dd]:text-right [&>dt]:text-muted">
            {heaviest && <><dt>Largest Range</dt><dd>{plural(heaviest.vms.length, "VM")}, {heaviest.ramGB} GB</dd></>}
            <dt>Your Range slots</dt><dd>{usage ? (usage.rangeLimit ? `${usage.rangesUsed} of ${usage.rangeLimit} used` : `${usage.rangesUsed} held, no limit`) : "-"}</dd>
            {!!usage?.serverBudgetGB && <><dt>Server RAM free</dt><dd>{freeGB(usage)} GB</dd></>}
            <dt>A Range lives</dt><dd>{usage?.rangeLifetimeHours ? `${usage.rangeLifetimeHours} h${usage.rangeExtension ? ", extend once" : ""}` : "until you destroy it"}</dd>
          </dl>
        </aside>}
      </div>
    </>
  )
}

// Under the Course's key, so a graded Attempt that refetches the Course refetches the ranking too.
const useScoreboards = (slug: string, enabled = true) => useQuery({ queryKey: ["learn", slug, "scoreboards"], queryFn: () => api<Scoreboard[]>(`/api/learn/courses/${encodeURIComponent(slug)}/scoreboards`), enabled })

/** A CTF's Scoreboards: one for each Assignment of it the person is on, or every one to staff. */
function Scoreboards({ slug }: { slug: string }) {
  const boards = useScoreboards(slug)
  const [emails, setEmails] = useState(false)
  const list = boards.data ?? []
  if (list.length === 0 && !boards.isError) return null
  return (
    <section aria-labelledby="scoreboard-title">
      <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
        <h2 id="scoreboard-title" className="section-title">Scoreboard</h2>
        {list.length > 0 && <label className="inline-flex items-center gap-2 py-1.5 text-small">
          <input type="checkbox" checked={emails} onChange={(e) => setEmails(e.target.checked)} /> Show email addresses
        </label>}
      </div>
      {boards.isError && <ReadError what="The Scoreboard" error={boards.error} onRetry={() => boards.refetch()} retrying={boards.isFetching} stale={list.length > 0} className="mb-3" />}
      <div className="grid gap-3">
        {list.map((b) => {
          const label = b.classes.length ? b.classes.join(", ") : `People assigned ${minute(b.createdAt)}`
          const window = [b.opensOn && `opens ${day(b.opensOn)}`, b.closesOn && `closes ${day(b.closesOn)}`].filter(Boolean).join(", ")
          return (
            <div key={b.assignmentId} className="panel min-w-0 p-0">
              {list.length > 1 && (
                <p className="px-4 pt-3 text-small"><b>{label}</b>{window && <span className="text-muted"> · {window}</span>}</p>
              )}
              <div className="px-2 py-1.5" role="region" aria-label={`Scoreboard: ${label}`}>
                <table className="cards">
                  <thead><tr><th>Person</th><th className="text-right">Rank</th><th className="text-right">Points</th><th className="text-right">Reached</th></tr></thead>
                  <tbody>
                    {b.entries.map((e) => (
                      <tr key={e.email} className={e.you ? "bg-active" : ""} aria-current={e.you || undefined}>
                        <td>
                          <span className="flex items-center gap-2">
                            <Avatar email={e.email} avatar={e.avatar} size={24} />
                            <span className="min-w-0 [overflow-wrap:anywhere]">{emails ? e.email : nameOf(e.email)}</span>
                            {e.you && <Badge tone="info">You</Badge>}
                          </span>
                        </td>
                        <Cell label="Rank" className="sm:text-right">{e.rank}</Cell>
                        <Cell label="Points" className="sm:text-right"><span>{e.points}<span className="text-muted"> / {b.total}</span></span></Cell>
                        <Cell label="Reached" className="text-muted sm:text-right">{e.at ? minute(e.at) : "-"}</Cell>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )
        })}
      </div>
      <p className="mt-2 text-small text-muted">Points from each person's best Attempt at each Range Unit while the Assignment holds; on a tie, who got there first ranks higher. Only the people on the Assignment and staff see it.</p>
    </section>
  )
}

/** A publisher AU's reported results, each apart: completion, success and score. */
function Outcome({ o }: { o?: AUOutcome }) {
  if (!o) return null
  // The row's own badge says whether it met what this Course asks; what the activity reported is detail, folded away.
  return (
    <details className="text-small text-muted">
      <summary className="cursor-pointer">What it reported</summary>
      <ul className="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-small" aria-label="Its results">
        <li>{o.completed ? "Completed" : "No completion reported"}</li>
        <li>{o.passed === undefined ? "No result reported" : o.passed ? "Passed" : "Failed"}</li>
        {o.score !== undefined && <li>Score {Math.round(o.score * 100)}%</li>}
      </ul>
    </details>
  )
}

/** The one launch of a publisher's AU this page follows: which AU, in which mode, and how it went. */
type Opening = { version: number; key: string; au: number; title: string; mode: "Normal" | "Review" } & (
  { state: "opening" } | { state: "opened" } | { state: "back" } | { state: "blocked"; url: string; closed: boolean } | { state: "failed"; error: string })

/**
 * A publisher's AU launches into a window of its own on the publisher site, with no opener and no
 * referrer, whatever its launchMethod, as it never runs on Guildhall's origin. The page follows one launch at a
 * time: opening another forgets the last, its fallback link too. The window opens on the click, so the browser lets
 * it, and is pointed at the single-use handoff once the launch answers; a blocked window leaves a link to the same
 * handoff; a failed launch says why and Try again launches again in the same mode. Back on the page, once, the Course,
 * Home and the results are read again and focus returns to the control that opened it.
 */
function usePublisherLaunch(c: LearnCourse) {
  const qc = useQueryClient()
  const [o, setO] = useState<Opening>()
  // A launch refused because the Course changed: said once the outline is read again, which drops the old row's state.
  const [notice, setNotice] = useState<string>()
  const seq = useRef(0)
  // The version shown now: a launch of another (the outline was read again since) gives up its focus and fallback.
  const shown = useRef(c.id)
  shown.current = c.id
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["learn", c.slug] })
    qc.invalidateQueries({ queryKey: ["home"] })
  }
  useEffect(() => {
    if (o?.state !== "opened") return
    const back = () => {
      if (document.visibilityState !== "visible") return
      refresh()
      setO((x) => (x && x.state === "opened" ? { ...x, state: "back" } : x))
      if (o.version === shown.current) document.getElementById(`${auRow(o.au)}-${o.mode === "Review" ? "review" : "open"}`)?.focus()
    }
    window.addEventListener("focus", back)
    document.addEventListener("visibilitychange", back)
    return () => {
      window.removeEventListener("focus", back)
      document.removeEventListener("visibilitychange", back)
    }
  }, [o?.state, o?.au, o?.mode])
  const launch = async (u: LearnUnit, mode: "Normal" | "Review") => {
    const mine = ++seq.current
    const base = { version: c.id, key: u.key!, au: u.au!, title: u.title, mode }
    const w = window.open("", "_blank")
    if (w) {
      w.opener = null
      holding(w, c.title, u.title)
    }
    setO({ ...base, state: "opening" })
    setNotice(undefined)
    try {
      // The version and unit this page shows: a launch of anything else is refused, and launches nothing. So is one
      // from a browser that would let a package's script plant a login (cookiesApart), and the error says so.
      const l = await api<Launch>(`/api/learn/courses/${encodeURIComponent(c.slug)}/aus/${u.au}/launch`, { mode, version: c.id, unit: u.key, cookiesApart: cookiesApart() })
      if (!l.url) throw new Error("The launch gave no address to open.")
      if (mine !== seq.current) return w?.close()
      if (w && !w.closed) {
        w.location.replace(l.url)
        setO({ ...base, state: "opened" })
      } else {
        // No window: the browser blocked it, or it was closed before the activity loaded. Either way, one link opens it.
        setO({ ...base, state: "blocked", url: l.url, closed: !!w })
      }
    } catch (e) {
      w?.close()
      refresh()
      if (mine === seq.current) setO({ ...base, state: "failed", error: e instanceof Error ? e.message : String(e) })
      if (mine === seq.current && e instanceof ApiError && e.code === "changed") setNotice(e.message)
    }
  }
  // What the page follows, only while it is of the version and unit shown: matched by both, never by index alone.
  const of = (u: LearnUnit) => (o && o.version === c.id && o.key === u.key ? o : undefined)
  return { of, notice: o?.version === c.id ? undefined : notice, busy: o?.state === "opening", launch, opened: () => setO((x) => (x && x.state === "blocked" ? { ...x, state: "opened" } : x)) }
}

/**
 * The window a publisher's AU opens into, while its launch is on its way: Guildhall's own look (its stylesheet, a System
 * window) with the Course and activity named and a status line, never a blank browser page. Same origin until the
 * launch answers and the window leaves for the publisher's handoff.
 */
function holding(w: Window, course: string, title: string) {
  try {
    const d = w.document
    d.title = `Opening ${title} - Guildhall`
    // Its own small style: the app's stylesheets never load in a blank window, and it must not look like a bare page.
    const style = d.createElement("style")
    style.textContent = holdingStyle()
    d.head.append(style)
    const main = d.createElement("main")
    main.className = "hold"
    const panel = d.createElement("section")
    panel.className = "window"
    const label = d.createElement("p")
    label.textContent = course
    const h1 = d.createElement("h1")
    h1.textContent = title
    const status = d.createElement("p")
    status.setAttribute("role", "status")
    status.textContent = "Opening the activity. It plays on its publisher's site, in this window."
    panel.append(label, h1, status)
    main.append(panel)
    d.body.append(main)
  } catch {
    // A window the browser keeps from us stays as it is: the launch still points it at the activity.
  }
}

/** The holding window's look: the theme's tokens as they are here, and a window drawn with them (it loads no stylesheet). */
const holdingStyle = () => {
  const now = getComputedStyle(document.documentElement)
  const tokens = ["bg", "window", "window-line", "ink", "muted"].map((t) => `--${t}: ${now.getPropertyValue("--" + t)};`).join(" ")
  return `
:root { color-scheme: ${now.colorScheme}; ${tokens} }
body { margin: 0; min-height: 100vh; color: var(--ink); background: var(--bg); font: 15px/1.5 Inter, system-ui, sans-serif; }
.hold { display: grid; min-height: 100vh; place-items: center; padding: 24px; box-sizing: border-box; }
.window { display: grid; gap: 6px; width: 100%; max-width: 384px; padding: 16px; box-sizing: border-box; background: var(--window); border: 1px solid var(--window-line); border-radius: 3px; }
p { margin: 0; color: var(--muted); }
h1 { margin: 0; font-size: 1.25rem; }
`
}

/** The Course's one ordered outline: its pages where they were written, and its units in their blocks. */
function Outline({ c, outline, next, stale }: { c: LearnCourse; outline: LearnUnit[]; next?: LearnUnit; stale: boolean }) {
  const pl = usePublisherLaunch(c)
  const exam = c.exam
  const publishers = outline.some((u) => u.kind === "publisher")
  const outcomes = useQuery({
    queryKey: ["learn", c.slug, "outcomes"],
    queryFn: () => api<AUOutcomes>(`/api/learn/courses/${encodeURIComponent(c.slug)}/outcomes`),
    enabled: publishers && !exam,
  }).data
  const location = useLocation()
  // Results are shown only on the version they were read of, each on its AU by key.
  const resultsOf = (u: LearnUnit) => (outcomes?.version === c.id ? outcomes.aus.find((x) => x.key === u.key) : undefined)
  // A link names the version and unit it was made for: one made for another leads to the current outline, focusing nothing.
  const params = new URLSearchParams(location.search)
  const linked = params.get("v"), linkedUnit = params.get("unit")
  const changed = (!!linked && Number(linked) !== c.id) || (!!linkedUnit && !outline.some((u) => u.key === linkedUnit && location.hash.replace(/-review$/, "") === `#${auRow(u.au ?? -1)}`))
  // Back from the Course player, focus lands on the step to take now, else on the Course's title, never far down the page.
  const back = (location.state as { back?: boolean } | null)?.back
  useEffect(() => {
    if (!back) return
    requestAnimationFrame(() => {
      const step = document.querySelector<HTMLElement>('#outline [aria-current="step"]')
      const h1 = document.querySelector<HTMLElement>("h1")
      if (h1 && !h1.hasAttribute("tabindex")) h1.tabIndex = -1
      const to = step?.querySelector<HTMLElement>("a, button:not(:disabled)") ?? h1
      step?.scrollIntoView({ block: "center" })
      if (!step) window.scrollTo({ top: 0 })
      to?.focus()
    })
  }, [back])
  // One reason that holds every row (a closed window, a retired Course) is said once above them, not on each row.
  const reasons = outline.map((u) => u.blocked || (u.kind === "publisher" && c.retired ? "This Course is retired." : "")).filter(Boolean)
  const shared = reasons.length > 1 && reasons.length === outline.length && reasons.every((r) => r === reasons[0]) ? reasons[0] : ""
  // Continue and the hero lead to a publisher's AU by its row: bring it into view and focus its Open, or its Review.
  useEffect(() => {
    const id = location.hash.slice(1)
    if (!id.startsWith("au-") || changed) return
    requestAnimationFrame(() => {
      const row = document.getElementById(id.replace(/-review$/, ""))
      row?.scrollIntoView({ block: "center" })
      document.getElementById(id.endsWith("-review") ? id : `${id}-open`)?.focus()
    })
  }, [location.hash, changed])
  return (
    <section id="outline" aria-labelledby="outline-title" className="grid gap-4">
      <h2 id="outline-title" className="section-title">Outline</h2>
      {changed && <Note tone="warn" role="status">This Course changed since the link you followed was made, so nothing was picked for you. Choose from its current outline.</Note>}
      {pl.notice && <Note tone="warn" role="alert">{pl.notice}</Note>}
      {/* A retired Course's hero already says why; the rows point at it. */}
      {shared && !c.retired && <Note tone="warn" id="outline-blocked">{shared}</Note>}
      {stale && <Note tone="warn" id="outline-stale">This outline is as it was last read. Nothing opens from it until the Course is read again: use Retry above.</Note>}
      {segments(c.units).map((g, gi) => "page" in g ? (
        <section key={`p${gi}`} className="panel min-w-0" aria-label={`Page: ${g.page.title || g.page.page}`}>
          <CourseMarkdown courseId={c.id} path={g.page.page!} text={g.page.text ?? ""} />
        </section>
      ) : (
        <div key={`b${gi}`} className="grid gap-2">
          {g.block && <h3 className="text-small font-semibold text-muted">{g.block}</h3>}
          <ol className="rows" aria-label={g.block ? `Outline: ${g.block}` : "Outline"}>
            {g.units.map((u) => {
              const n = outline.indexOf(u) + 1
              const here = u === next
              // A row held by the shared reason says so briefly, pointing at the note above; a stale outline opens nothing.
              const hold = stale ? { short: "Waiting for a fresh read", note: "outline-stale" } : shared ? { short: c.retired ? "Retired" : "Not open now", note: c.retired ? "course-retired" : "outline-blocked" } : undefined
              return u.kind === "range"
                ? <OutlineUnit key={u.key} c={c} u={u} n={n} of={outline.length} next={here} exam={exam?.state} hold={hold} />
                : u.kind === "publisher"
                  ? <PublisherRow key={u.key} u={u} n={n} of={outline.length} next={here} retired={c.retired} pl={pl} hold={hold}
                    outcome={resultsOf(u)} />
                  : <ActivityRow key={u.key} c={c} u={u} n={n} of={outline.length} next={here} hold={hold} />
            })}
          </ol>
        </div>
      ))}
    </section>
  )
}

/** Why a row cannot be opened, when a note above the outline says it for every row: a short state, tied to the note. */
type Hold = { short: string; note: string }

/** A row's reason it cannot be opened now: its own in full, or briefly when the outline's note says it. */
function Blocked({ why, hold }: { why?: string; hold?: Hold }) {
  if (hold) return <p className="text-small text-gold" aria-describedby={hold.note}>{hold.short}</p>
  return why ? <p className="text-small text-gold">{why}</p> : null
}

/** One activity the Course player plays and records: a page to mark read or watch, a knowledge check or a quiz. */
function ActivityRow({ c, u, n, of, next, hold }: { c: LearnCourse; u: LearnUnit; n: number; of: number; next: boolean; hold?: Hold }) {
  const what = u.kind === "quiz" ? `Quiz, pass at ${Math.round((u.passMark ?? 1) * 100)}%` : u.kind === "page" ? (u.moveOn === "NotApplicable" ? "Page with media to watch" : "Page to read") : KIND_WORD[u.kind] ?? "Activity"
  return (
    <OutlineRow n={n} of={of} next={next} title={u.title} what={<>{what} · no Range</>} state={<UnitState kind={u.kind} satisfied={u.satisfied} started={!!u.started} />}
      actions={!u.blocked && !hold && <>
        {/* Review once there is work to read back, as on a publisher's row; Open is the row's one way in. */}
        {u.satisfied && <Button asChild variant="plain" size="sm"><Link to={unitHref(c, u, true, c.id)}>Review<span className="sr-only"> {u.title}</span></Link></Button>}
        <Button asChild variant="normal" size="sm"><Link to={unitHref(c, u, false, c.id)}>Open<span className="sr-only"> {u.title}</span> <ArrowRight aria-hidden /></Link></Button>
      </>}>
      <Blocked why={u.blocked} hold={u.blocked || hold?.note === "outline-stale" ? hold : undefined} />
    </OutlineRow>
  )
}

/** One publisher's AU: Open, and Review once done, each its own launch in its own mode (usePublisherLaunch). */
function PublisherRow({ u, n, of, next, retired, pl, outcome, hold }: {
  u: LearnUnit; n: number; of: number; next: boolean; retired: boolean; pl: ReturnType<typeof usePublisherLaunch>; outcome?: AUOutcome; hold?: Hold
}) {
  const id = auRow(u.au!)
  const o = pl.of(u)
  const busy = pl.busy
  const blocked = u.blocked || (retired ? "This Course is retired." : "")
  const how = o?.mode === "Review" ? "Review of " : ""
  return (
    <OutlineRow id={id} n={n} of={of} next={next} title={u.title} what="Publisher activity · opens in a window of its own, no Range" state={<UnitState kind={u.kind} satisfied={u.satisfied} started={!!u.started} />}
      // A window closed before the activity loaded leaves its launch to open by the link: the one way to open it.
      actions={!blocked && !hold && !(o?.state === "blocked" && o.closed) && (o?.state === "failed"
        // One recovery for a failed launch: Try again, in the mode it was opened in.
        ? <Button id={`${id}-${o.mode === "Review" ? "review" : "open"}`} variant="normal" size="sm" disabled={busy} onClick={() => pl.launch(u, o.mode)}>Try again<span className="sr-only"> {how}{u.title}</span></Button>
        : <>
          {u.satisfied && <Button id={`${id}-review`} variant="plain" size="sm" disabled={busy} onClick={() => pl.launch(u, "Review")}>Review<span className="sr-only"> {u.title}</span></Button>}
          <Button id={`${id}-open`} variant="normal" size="sm" disabled={busy} onClick={() => pl.launch(u, "Normal")}>
            Open<span className="sr-only"> {u.title} in a new window</span> <ExternalLink aria-hidden />
          </Button>
        </>)}>
        <Outcome o={outcome} />
        <Blocked why={blocked} hold={blocked || hold?.note === "outline-stale" ? hold : undefined} />
        <div role="status" className="text-small">
          {o?.state === "opening" && <span className="text-muted">Opening {how}{u.title}...</span>}
          {o?.state === "opened" && <span className="text-muted">{how ? "Review opened" : "Opened"} in a new window. Come back here when you are done; your progress is read again.</span>}
          {o?.state === "back" && <span className="text-muted">Back from {how}{u.title}. Your progress was read again.</span>}
          {o?.state === "blocked" && !hold && (
            <span>The activity window isn't open{o.closed ? "" : " (your browser may have blocked it)"}. <a href={o.url} target="_blank" rel="noopener noreferrer" className="font-semibold text-accent underline" onClick={pl.opened}>Open {how}{u.title} in a new window</a></span>
          )}
        </div>
        {o?.state === "failed" && <p role="alert" className="text-small text-danger">{o.error}</p>}
    </OutlineRow>
  )
}

/** One Range Unit in a Course's outline: what you do, what grades it, what it costs, and where you are. */
/** exam is the state of the person's sitting of an Exam; once it waits for review or is signed off the hero says so, not each unit. */
function OutlineUnit({ c, u, n, of, next, exam, hold }: { c: LearnCourse; u: LearnUnit; n: number; of: number; next: boolean; exam?: string; hold?: Hold }) {
  const path = unitHref(c, u)
  const checks = u.checks ?? []
  const points = checks.reduce((s, k) => s + k.points, 0)
  const required = checks.filter((k) => k.required).length
  const last = u.attempts?.find((a) => a.gradedAt)
  return (
    <OutlineRow n={n} of={of} next={next} gem={u.blueprint && <RankGem rank={u.blueprint.rank} />} title={u.title} to={path} what={summaryOf(u)}
      state={<>
        {!!u.xp && <span className="xpt">{u.passedAt ? `${u.xp} XP earned` : `+${u.xp} XP`}</span>}
        {u.passedAt ? <Passed at={u.passedAt} /> : u.range ? <StateBadge state={u.range.state} /> : exam === "review" || exam === "passed" || exam === "failed" ? null : exam ? <Badge tone="dim">{plural(submitsLeft(u), "Submit")} left</Badge> : last ? <Badge tone="dim">Last {last.points}/{last.total}</Badge> : null}
      </>}
      actions={<Button asChild variant="normal" size="sm"><Link to={path}>{u.range ? "Open Range" : u.passedAt ? "Review" : u.blocked || hold || exam ? "Open" : u.attempts?.length ? "Continue" : "Start"}<span className="sr-only"> {u.title}</span> <ArrowRight aria-hidden /></Link></Button>}>
        <ul className="flex flex-wrap gap-x-3 gap-y-1 text-small text-muted" aria-label={`About ${u.title}`}>
          <li className="inline-flex items-center gap-1"><ListChecks className="size-3.5" aria-hidden />{plural(checks.length, "Check")}, {points} pts{required > 0 && `, ${required} required`}</li>
          {u.passMark !== undefined && u.passMark < 1 && <li>pass at {passAt(u.passMark, points)} pts</li>}
          {!!u.submits && <li className="inline-flex items-center gap-1"><Send className="size-3.5" aria-hidden />{plural(u.submits, "Submit")}</li>}
          {!!u.minutes && <li className="inline-flex items-center gap-1"><Clock className="size-3.5" aria-hidden />about {duration(u.minutes)}</li>}
          {u.blueprint && <li className="inline-flex items-center gap-1"><Server className="size-3.5" aria-hidden />{u.blueprint.name}: {plural(u.blueprint.vms.length, "VM")}, {u.blueprint.ramGB} GB</li>}
        </ul>
        {/* Stale, the Range Unit's page still reads; its Launch waits there for a fresh read too. */}
        {(u.blocked || hold?.note === "outline-stale") && exam !== "review" && exam !== "passed" && exam !== "failed" && <Blocked why={u.blocked} hold={hold} />}
    </OutlineRow>
  )
}
