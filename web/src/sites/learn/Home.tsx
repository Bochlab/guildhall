import { useQueryClient } from "@tanstack/react-query"
import { ArrowRight, Check, ChevronRight, Play } from "lucide-react"
import { type ReactNode, useState } from "react"
import { Link, useLocation } from "react-router"
import { ApiError } from "@/api/client"
import type { Continue, Home as HomeData, HomeCourse, LearningHistory, LearnRoles, Me, MyAssignment, Range, Simulation } from "@/api/types"
import { Avatar, Badge, Bar, Button, Loading, nameOf, Note, RankGem, ReadError, type Tone } from "@/components/ui"
import { courseHref, examState, KIND_WORD, plural, topRank, unitHref } from "@/lib/course"
import { day, inDays, kindOf, until } from "@/lib/format"
import { asOne, assignmentDates, assignmentFinished, byCourse, campaignAt, campaignOf, hrefOf, soonestFirst } from "@/lib/home"
import { closing, currentWork, priorities, resultDate, runHref, target, type Work } from "@/lib/learning"
import { byNeed, titleOf, todo } from "@/lib/roles"
import { mayEnter } from "@/lib/sites"
import { levelProgress } from "@/lib/level"
import { rangeName, QueuePlace } from "@/shared/RangeState"
import { useLive, useNews } from "@/shared/live"
import { Saved, RemoveSaved, StorageError, useSaved } from "@/shared/SavedCourses"
import { useMe } from "@/shared/me"
import { SimulationNotice, useSimulations } from "@/shared/SimulationNotice"
import { HomeCalendar } from "./HomeCalendar"
import "./home.css"

/** Learn: what to do next, what is assigned, and the Ranges that run. */
export function Home() {
  const me = useMe()
  const home = useLive<HomeData>(["home"], "/api/home")
  const simulations = useSimulations()
  const ranges = useLive<Range[]>(["ranges"], "/api/ranges")
  const earned = useLive<LearningHistory>(["history", "earned"], "/api/learn/history/page?limit=1&earned=true")
  if (!me) return null
  const stale = !!home.data && (!(home.error instanceof ApiError) || (home.error.status ?? 500) >= 500)
  const progress = earned.isError
    ? <ReadError what="Progress" error={earned.error} onRetry={() => earned.refetch()} retrying={earned.isFetching} />
    : <Milestone history={earned.data} />
  const failures = <>
    {simulations.isError && <ReadError what="Simulations" error={simulations.error} onRetry={() => simulations.refetch()} retrying={simulations.isFetching} />}
    {ranges.isError && <ReadError what="Your Ranges" error={ranges.error} onRetry={() => ranges.refetch()} retrying={ranges.isFetching} />}
  </>
  if (!home.isSuccess) return <>
    <HomeGreeting me={me} />
    {home.isPending ? <Loading what="what is next for you" /> : <div className="grid gap-3">
      <ReadError what="Your Home" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} stale={stale} />
      {stale && <p className="text-small text-muted">Last read {until(new Date(home.dataUpdatedAt).toISOString())} · {plural(home.data!.assigned.length, "Assignment")}. Refresh before continuing.</p>}
      {failures}
      <SimulationNotice />
      {progress}
      <Link className="home-agenda-link" to="/learning">Portfolio</Link>
    </div>}
  </>
  // Welcome back only to someone who has been here before: worked on something, or earned anything.
  const returning = me.xp > 0 || !!home.data?.courses?.some((c) => c.status !== "not_started") || !!home.data?.continue?.started || (home.data?.assigned ?? []).some((a) => a.unitsPassed > 0 || (a.stepsDone ?? 0) > 0 || (a.status ?? "not_started") !== "not_started")
  return <TraineeHome me={me} home={home.data} returning={returning} simulations={simulations} ranges={ranges} progress={progress} failures={failures} />
}

const greetingDate = new Intl.DateTimeFormat("en", { timeZone: "UTC", weekday: "long", month: "long", day: "numeric" })

function HomeGreeting({ me, returning, today, classes, deadlines = 0 }: {
  me: Me; returning?: boolean; today?: string; classes?: string[]; deadlines?: number
}) {
  return (
    <header className="home-greeting">
      <Avatar email={me.email} avatar={me.avatar} size={64} />
      <div className="min-w-0">
        <h1>{returning ? "Welcome back" : "Welcome"}, {nameOf(me.email)}</h1>
        {today && <p className="text-small text-muted">
          <time dateTime={today}>{greetingDate.format(Date.parse(today))}</time>
          {!!classes?.length && <> · {classes.length} {classes.length === 1 ? "Class" : "Classes"}</>}
          {deadlines > 0 && <> · {plural(deadlines, "deadline")} this week</>}
        </p>}
      </div>
      <LevelMeter xp={me.xp} />
    </header>
  )
}

export function LevelMeter({ xp }: { xp: number }) {
  const lp = levelProgress(xp)
  return (
    <div className="home-level">
      <b>Level {lp.level}</b>
      <span className="home-xp font-mono text-small font-semibold text-gold">{xp} XP</span>
      <Bar kind="xp" label="XP to the next Level" value={Math.round(lp.pct)} max={100} text={`${xp} of ${lp.next} XP`} />
      <span className="home-level-next text-small text-muted">{lp.next - xp} XP to Level {lp.level + 1}</span>
    </div>
  )
}

function TraineeHome({ me, home, returning, simulations, ranges, progress, failures }: {
  me: Me; home: HomeData; returning: boolean; simulations: ReturnType<typeof useSimulations>
  ranges: ReturnType<typeof useLive<Range[]>>; progress: ReactNode; failures: ReactNode
}) {
  const { hash } = useLocation()
  // What moved here, such as an Exam signed off, may have earned XP.
  const qc = useQueryClient()
  useNews(home, () => qc.invalidateQueries({ queryKey: ["me"] }))
  const mine = ranges.isSuccess ? ranges.data : []
  const [focused, hold] = useState<string>()
  const work = currentWork(home, simulations.isSuccess ? simulations.data : [], mine)
  // Only resume independent work when the server still offers Continue.
  const ordered = priorities(work.filter(w => (home.continue || w.grants.length || !w.course) && (!w.range?.warning || w.run || w.next)), home.today, focused)
  const runs = simulations.isSuccess ? simulations.data : []
  const notice = runs.find(r => hash === "#simulation-" + r.id) ?? runs.find(r => r.cancelled || r.previousStart && r.state !== "live")
  // The invitation directory covers all other runs. One Course can also be
  // the next step of several Campaigns, with its own direct assignment.
  const seen = new Set<string>()
  const distinct = ordered.filter(w => {
    if (!w.next) return true
    const key = w.next.version + "/" + w.next.unit
    if (w.kind === "Exam") return true
    if (seen.has(key)) return false
    seen.add(key)
    return true
  })
  const extras = distinct.slice(1).filter(w => !w.run)
  const waiting = !ordered.length && home.assigned.find(g => g.examState === "review")
  const review = groupsForReview(home).filter(([a]) => a !== waiting && !ordered.some(w => w.kind === "Campaign submission" && w.grants[0] === a))
  const more = extras.slice(0, 3)
  const finished = review.slice(0, 3 - more.length)
  const linked = new Set(work.filter(w => w.kind !== "Practice" || w === ordered[0] || more.includes(w)).map(w => w.range))
  const separate = mine.filter(r => !r.warning && !r.simulation && !linked.has(r))
  const lead = ordered[0]
  const next = lead?.next
  const running = lead?.range?.state === "deployed"
  const { assigned, today, classes } = home
  const preview = !lead && !assigned.some(a => a.examState === "review") ?
    home.courses?.find(c => c.style === "course" && c.open && c.public && c.status === "not_started" && !c.order && !c.independent) : undefined
  const current = preview || home.courses?.find(c => c.id === next?.version)
  const groups = soonestFirst(byCourse(assigned), today)
  const dates = assignmentDates(groups)
  const sunday = new Date(`${today}T00:00:00Z`)
  sunday.setUTCDate(sunday.getUTCDate() + (7 - sunday.getUTCDay()) % 7)
  const weekEnd = sunday.toISOString().slice(0, 10)
  const deadlines = dates.filter((d) => d.day >= today && d.day <= weekEnd && !assignmentFinished(d.assignment) && d.kinds.some((kind) => kind !== "opens")).length
  return (
    <>
      <HomeGreeting me={me} returning={returning} today={today} classes={classes} deadlines={deadlines} />
      <div className="home-layout">
        <div className="home-main">
          {failures}
          <section aria-labelledby="assigned-title" className="grid min-w-0 gap-3">
            <h2 id="assigned-title" className="sr-only">{assigned.length ? "Assigned to you" : "Your work"}</h2>
            <ul className="grid min-w-0 gap-3">
              <RoleNext quiet={!!lead} />
              <li onFocusCapture={() => hold(lead && target(lead))} onBlurCapture={() => hold(undefined)} className="min-w-0">
                <NextStep key={lead ? target(lead) : preview?.id} lead={lead} today={today} current={current} running={running} next={next} assigned={assigned} />
              </li>
            </ul>
            {!lead && mayEnter(me, "forge") && <p className="text-small text-muted"><span>Try a Course in the Forge</span> · <Link className="home-agenda-link" to="/forge/projects">Open Courses in the Forge</Link></p>}
            <SimulationNotice />
            {notice && lead?.run !== notice && <ChangeNotice run={notice} />}
            {(more.length > 0 || finished.length > 0) && <div className="home-box">
              <h2 className="section-title mb-2.5">{more.length ? "Next up" : "Your record"}</h2>
              <ul className="home-assignment-list">
                {more.map(w => <OtherWork key={w.key} work={w} today={today} />)}
                {finished.map(g => g[0].kind === "campaign" ? <CampaignRow key={g[0].id} a={g[0]} today={today} /> : <AssignedRow key={g[0].id} grants={g} today={today} />)}
              </ul>
            </div>}
          </section>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-ui">
            <Link className="home-agenda-link inline-flex items-center gap-1 py-1 font-semibold" to="/learning">Portfolio<ArrowRight className="size-4" aria-hidden /></Link>
            {work.length > 0 && <span className="text-muted">{work.length} current</span>}
            {!assigned.length && !returning && <span className="text-muted">Nothing assigned</span>}
            <Link className="home-agenda-link" to="/learning/saved">Saved</Link>
            <Link className="home-agenda-link" to="/learning/results">Results</Link>
          </div>
          {ranges.isSuccess && (!!separate.length || !mine.length) && <section className="text-small text-muted" aria-label="Your Ranges">
            {separate.length ? <Link className="home-agenda-link" to={`/ranges?range=${separate[0].id}`}>Open {rangeName(separate[0])}</Link> :
              <span>No Ranges running</span>}
          </section>}
        </div>
        <div className="home-side">
          <HomeCalendar simulations={runs} represented={new Set([lead, ...more].flatMap(w => w?.grants.map(a => a.id) ?? []))} dates={dates} today={today} />
          {progress}
          <Saved compact courses={home.courses} current={next?.version} />
        </div>
      </div>
    </>
  )
}

/** What the person can do now for a qualification of theirs: one that came back or can be submitted, and, while nothing else
 * waits for them, one to go on with. One just given shows in any case, until its training is begun. quiet: something else waits. */
function RoleNext({ quiet }: { quiet: boolean }) {
  const roles = useLive<LearnRoles>(["learn-roles"], "/api/learn/roles").data?.roles ?? []
  const x = byNeed(roles.filter((r) => r.state === "active"))[0]
  const fresh = x?.standing?.stage === "training" && !x.standing.done
  if (!x?.standing || !(x.returned || x.submit || fresh) && (quiet || !todo(x) && !["signing", "training"].includes(x.standing.stage))) return null
  const s = x.standing
  return <li className="way main min-w-0">
    <div className="min-w-[min(100%,14rem)] flex-1 [overflow-wrap:anywhere]">
      <p className="text-small font-semibold text-accent">{x.kind === "certification" ? "Your certification" : "Your Work Role"}{fresh && ", new"}</p>
      <h2 className="name">{titleOf(x)}</h2>
      <p className="text-small text-muted">{todo(x) || (s.stage === "signing" ? `${s.signed} of ${s.items} signed. Show the next one to a trainer.` : `${s.done} of ${plural(s.steps, "step")} of the training done.`)}</p>
    </div>
    <Button asChild variant="normal"><Link to={`/qualifications/${x.id}`}>{x.returned ? "See what is missing" : x.submit ? "Submit it" : fresh ? "Begin" : "Go on"}<span className="sr-only">: {titleOf(x)}</span></Link></Button>
  </li>
}

function Milestone({ history }: { history?: LearningHistory }) {
  const item = history?.items[0]
  if (!item) return null
  return <section className="home-box [overflow-wrap:anywhere]">
    <h2 className="section-title mb-2">Latest milestone</h2>
    <Link className="home-agenda-link font-semibold" to={`/learning/results?earned=true&record=${encodeURIComponent(item.key)}`}>{item.title}</Link>
    <p className="text-small text-muted">{item.outcome === "completed" ? "Completed" : "Passed"} · {resultDate(item.at, day)}{item.xp ? ` · +${item.xp} XP` : ""}</p>
  </section>
}

function NextStep({ lead, today, next, assigned, current, running }: { lead?: Work; today: string; current?: HomeCourse; running: boolean; next?: Continue; assigned: MyAssignment[] }) {
  const bookmarks = useSaved()
  const resume = next?.started || current?.status === "in_progress"
  const of = next && campaignOf(assigned, next.course)
  const waiting = assigned.find((a) => a.examState === "review")
  const allDone = assigned.length > 0 && assigned.every(assignmentFinished)
  const total = next?.units ?? 0
  const done = next?.unitsPassed
  const progress = total > 0 && done !== undefined ? { done, total } : undefined
  const run = lead?.run
  const ends = lead && closing(lead, today)
  const active = lead?.grants.some(a => a.activeSitting)
  const cutoff = (ends ?? lead?.grants[0])?.closesAt
  const reason = active ? "Active Exam" : ends ? "Closes today" : ""
  const grant = lead?.grants[0]
  const campaign = of && assigned.find(a => a.id === of.id)
  const at = campaign && campaignAt(campaign)
  const alt = run ? {
    label: "Live Simulation · Range ready", title: run.name,
    line: [run.description, lead.range?.endsAt && `Range ends ${until(lead.range.endsAt)}`].filter(Boolean).join(" · "),
    href: runHref(run), action: "Join Simulation",
  } : lead ? {
    label: reason || lead.kind, title: lead.title,
    line: lead.cards ? `${lead.cards.courseTitle} · ${plural(lead.cards.count, "card")}` : lead.state,
    href: lead.href, action: lead.cards ? "Practice" : "Open " + lead.kind,
  } : waiting ? {
    label: `Waiting for review · ${waiting.title}`, title: "Your Exam is with an Instructor",
    line: "Your result will appear on the Exam's page once an Instructor signs it off.",
    href: hrefOf(waiting), action: `Open ${waiting.title}`,
  } : current ? {
    label: allDone ? "Caught up · Try a Course" : "Suggested Course", title: current.title,
    line: "This public Course is open and you haven’t started it. Preview its outline before deciding whether to begin.",
    href: courseHref(current.slug), action: "Preview",
  } : allDone ? {
    label: "Caught up", title: "Everything assigned to you is finished", line: "Review your results or explore a different topic.",
    href: "/learning/results", action: "Review results",
  } : {
    label: assigned.length ? "Assignments" : "Get started", title: assigned.length ? "Nothing to pick up" : "No open Courses yet",
    line: assigned.length ? "Check your schedule for when work opens." : "Ask an instructor to add you to a Class or share a Course with you.",
    href: assigned.length ? "/learning/agenda" : "/campaigns", action: assigned.length ? "Check schedule" : "Browse Paths",
  }
  return (
    <section id={run && `simulation-${run.id}`} style={current?.banner ? { backgroundImage: `linear-gradient(90deg, var(--panel) 0 48%, transparent 100%), url(/api/courses/${current.id}/files/banner.png)` } : undefined} className="home-box home-next home-next-art" aria-label="Your progress and what to do next">
      {next ? (
        <>
          <p className="home-next-copy text-ui font-semibold text-accent">{active ? reason : resume ? "Continue learning" : "Up next ·"} <Link className={resume ? "home-agenda-link mt-1 block font-display text-title font-semibold text-ink! no-underline! hover:underline!" : "home-agenda-link"} aria-label={grant?.kind === "course" ? `Open ${next.courseTitle}` : undefined} to={courseHref(next.course, current?.style ?? lead?.grants[0]?.style)}>{next.courseTitle}</Link></p>
          <h2 className="home-next-copy" data-resume={resume}>{next.title}</h2>
          {of && <p className="home-next-copy text-small text-muted"><Link className="home-agenda-link" aria-label={`Open ${of.title}`} to={`/campaigns/${of.id}`}>{of.title}</Link>, {of.place}</p>}
          {campaign && at && <div className="home-next-copy text-small text-muted"><p>{campaign.stepsDone ?? 0}/{campaign.steps?.length} done · Course {at.position} of {campaign.steps?.length}: {at.title}</p><p className="line-clamp-2">{campaign.goal}</p></div>}
          {lead?.range && <QueuePlace r={lead.range} />}
          <div className="home-next-copy flex flex-wrap items-center gap-x-2 text-small text-muted">
            {next.rank && <RankGem rank={next.rank} small />}
            <span>{KIND_WORD[next.kind] ?? "Activity"}</span>{next.xp > 0 && <span className="xpt">+{next.xp} XP</span>}
          </div>
          <div className="home-next-actions">
            <Button asChild>
              <Link aria-label={running ? `Return to lab: ${next.title}` : next.kind === "publisher" ? undefined : `${resume ? "Continue" : "Start"}: ${next.title}`} to={unitHref({ slug: next.course, style: current?.style ?? lead?.grants[0]?.style ?? "course" }, next)}><Play aria-hidden /> {next.kind === "publisher" ? `Go to ${next.title}` : running ? "Return to lab" : resume ? "Continue" : "Start"}</Link>
            </Button>
            {bookmarks.saved(next.version) && <RemoveSaved id={next.version} title={next.courseTitle} toggle={bookmarks.toggle} />}
            {progress && <p className="text-small text-muted">{progress.done}/{progress.total} required done</p>}
          </div>
          {lead && grant && <div className="home-next-copy mt-2 flex flex-wrap gap-2 text-small text-muted">
            {lead.grants.length > 1 && <span>{lead.grants.length} Assignments</span>}
            {grant.sources?.[0]?.name}
            {(active || ends) && cutoff && <strong className="text-gold">Ends {until(cutoff)}</strong>}
            {asOne(lead.grants, today).map(a => <span key={a.id}>{windowState(a, today)?.text}</span>)}
          </div>}
          {bookmarks.error && <StorageError />}
          {progress && <Bar className="home-next-progress" label="Required work done" value={progress.done} max={progress.total} />}
        </>
      ) : (
        <>
          <p className="text-ui font-semibold text-accent">{alt.label}</p>
          <h2 className="home-next-copy">{lead?.kind === "Practice" ? <span role="region" aria-label="Your Ranges"><b>{alt.title}</b></span> : alt.title}</h2>
          {!lead?.cards && <p className="home-next-copy line-clamp-3 text-small text-muted">{alt.line}</p>}
          <div className="home-next-actions" role={lead?.cards ? "region" : undefined} aria-label={lead?.cards ? "Flashcards for today" : undefined}>
            <Button asChild><Link to={alt.href} aria-label={lead?.cards ? `Practice ${lead.title}` : !lead && current ? `Preview ${current.title}` : undefined}>{alt.action}</Link></Button>
            {!lead && !waiting && alt.href !== "/campaigns" && <Link className="home-agenda-link" to="/campaigns">Browse Paths</Link>}
            {lead?.cards && <span>{alt.line}</span>}
          </div>
        </>
      )}
    </section>
  )
}

function groupsForReview(home: HomeData) {
  return byCourse(home.assigned).filter(([a]) => a.receipt || a.examState && ["review", "failed", "passed"].includes(a.examState))
    .sort(([a],[b]) => Number(b.examState === "review") - Number(a.examState === "review"))
}

function ChangeNotice({ run }: { run: Simulation }) {
  return <p id={`simulation-${run.id}`} className="text-small [overflow-wrap:anywhere]">
    {run.cancelled ? <>Cancelled · {run.name} · {until(run.startsAt)}</> :
      <Link className="home-agenda-link" to={`/simulations/${run.id}`}>{run.name} · {run.previousStart && "Rescheduled · "}{until(run.startsAt)}</Link>}
  </p>
}

function OtherWork({ work: w, today }: { work: Work; today: string }) {
  if (w.cards) return <li><section className="way flex-wrap" aria-label="Flashcards for today">
    <Link className="home-agenda-link font-semibold" to={w.href}>Practice {w.title}</Link>
    <span className="text-small text-muted">{w.cards.courseTitle} · {plural(w.cards.count, "card")}</span>
  </section></li>
  const a = w.grants[0]
  if (a && w.kind !== "Campaign submission") return a.kind === "campaign" ? <CampaignRow a={a} today={today} /> : <AssignedRow grants={w.grants} today={today} />
  return <li className="way">
    <Link className="home-agenda-link font-semibold" to={w.href}>{w.title}</Link>
    <span className="text-small text-muted">{w.kind} · {w.state}</span>
  </li>
}

type AssignmentState = { tone: Tone; text: string }

function AssignmentLine({ a, details, states, rank, children }: {
  a: MyAssignment; details: ReactNode; states: AssignmentState[]; rank?: string; children?: ReactNode
}) {
  const art = a.kind === "campaign" ? "blue" : a.kind === "blueprint" ? "network" : "generic"
  const action = a.kind !== "campaign" && a.status === "passed" ? "Review" : "Open"
  return (
    <li className="home-assignment">
      <img className="home-assignment-art" src={`/art/banner-${art}.png`} alt="" loading="lazy" />
      <div className="home-assignment-copy">
        <Link className="home-assignment-link font-display text-read font-bold" to={hrefOf(a)}><span className="sr-only">{action} </span>{a.title}</Link>
        <div className="flex flex-wrap items-center gap-x-1.5 text-small text-muted">
          {rank && <RankGem rank={rank} small />}<span>{details}</span>
        </div>
      </div>
      {states.length > 0 && <div className="home-assignment-states">
        {states.map((state) => <Badge key={state.text} tone={state.tone}>{state.tone === "ok" && <Check aria-hidden />}{state.text}</Badge>)}
      </div>}
      <ChevronRight className="home-assignment-arrow size-4 text-accent" aria-hidden />
      {children && <div className="home-assignment-details">{children}</div>}
    </li>
  )
}

function AssignedRow({ grants, today }: { grants: MyAssignment[]; today: string }) {
  const a = grants[0] // the open grant first: its progress is the Course's one standing
  const sitting = a.examState
  const units = a.kind === "course" ? a.unitsTotal : 0
  const done = a.status === "passed" ? { tone: "ok" as const, text: `Passed${a.passedAt ? ` ${day(a.passedAt)}` : ""}` }
    : sitting && sitting !== "open" && sitting !== "scheduled" ? { tone: examState(sitting)[1], text: examState(sitting)[0] } : null
  const states = done ? [done] : [...new Map(asOne(grants, today)
    .map((g) => windowState(g, today))
    .filter((s) => s !== null)
    .map((s) => [s.text, s])).values()]
  const from = [...new Set(grants.map((g) => nameOf(g.createdBy)).filter(Boolean))].join(", ")
  return (
    <AssignmentLine a={a} states={states} rank={topRank(a.units.map((u) => u.rank))} details={<>
      {kindOf(a)}{from && ` · from ${from}`}{grants.length > 1 && ` · ${grants.length} Assignments`}
      {units > 0 && !done && <> · {a.unitsPassed}/{units} required done</>}
    </>} />
  )
}

/** Where an Assignment's window and due date stand today. */
function windowState(g: MyAssignment, today: string): AssignmentState | null {
  return g.pastDue ? { tone: "bad", text: "past due" }
    : !g.open && g.opensOn > today ? { tone: "dim", text: `opens ${inDays(g.opensOn, today)}` }
    : !g.open ? { tone: "dim", text: g.closesOn ? `closed ${day(g.closesOn)}` : "Unavailable" }
    : g.dueOn ? { tone: "warn", text: `due ${inDays(g.dueOn, today)}` }
    : g.closesOn ? { tone: "warn", text: `closes ${inDays(g.closesOn, today)}` } : null
}

/** A Campaign on Home: its goal, how many of its Courses count and the one it is at. */
function CampaignRow({ a, today }: { a: MyAssignment; today: string }) {
  const n = a.steps?.length ?? 0
  const at = campaignAt(a)
  const state = a.receipt ? { tone: "ok" as const, text: `Completed ${day(a.receipt.completedAt)}` }
    : windowState(a, today) ?? (a.status === "in_progress" ? { tone: "info" as const, text: "In progress" } : null)
  return (
    <AssignmentLine a={a} states={state ? [state] : []} details={<>
      Campaign{a.createdBy && ` · from ${nameOf(a.createdBy)}`} · {a.stepsDone ?? 0}/{n} done{at && !a.receipt && <> · Course {at.position} of {n}: {at.title}</>}
    </>}>
      {(a.goal || a.waiting) && <>
        {a.goal && <p className="line-clamp-3 text-small whitespace-pre-line text-muted">{a.goal}</p>}
        {a.waiting && <Note tone="info" role="status" className="mt-1.5">{a.waiting}</Note>}
      </>}
    </AssignmentLine>
  )
}
