import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowRight, Check, ChevronRight, Hourglass, Play, UsersRound } from "lucide-react"
import { lazy, type ReactNode, Suspense, useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Continue, Home as HomeData, Me, MyAssignment, Range, Status } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, Loading, nameOf, Note, RankGem, ReadError, type Tone } from "@/components/ui"
import { mayExtend, timeLeft } from "@/lib/countdown"
import { courseHref, examState, KIND_WORD, plural, topRank, unitHref } from "@/lib/course"
import { day, inDays, kindOf, until } from "@/lib/format"
import { asOne, assignmentDates, assignmentFinished, byCourse, campaignAt, campaignOf, hrefOf, soonestFirst } from "@/lib/home"
import { closing, currentWork, priorities, runHref, target, type Work } from "@/lib/learning"
import { mayEnter } from "@/lib/sites"
import { levelProgress } from "@/lib/level"
import { busy, RangeFor, rangeName, StateBadge, useRankOf } from "@/shared/RangeState"
import { useLive, useNews } from "@/shared/live"
import { Saved, RemoveSaved, StorageError, useSaved } from "@/shared/SavedCourses"
import { useMe } from "@/shared/me"
import { useNow } from "@/shared/now"
import { SimulationNotice, useSimulations } from "@/shared/SimulationNotice"
import { HomeCalendar } from "./HomeCalendar"
import "./home.css"

const DueCards = lazy(() => import("./DueCards"))

/** Learn: what to do next, what is assigned, and the Ranges that run. */
export function Home() {
  const me = useMe()
  const home = useLive<HomeData>(["home"], "/api/home")
  if (!me) return <></>
  // Welcome back only to someone who has been here before: worked on something, or earned anything.
  const returning = me.xp > 0 || !!home.data?.courses?.some((c) => c.status !== "not_started") || !!home.data?.continue?.started || (home.data?.assigned ?? []).some((a) => a.unitsPassed > 0 || (a.stepsDone ?? 0) > 0 || (a.status ?? "not_started") !== "not_started")
  return (
    <>
      {!home.data && <HomeGreeting me={me} />}
      {home.isError && <ReadError what="Your Home" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} stale={!!home.data} className="mb-4" />}
      {home.isPending && <Loading what="what is next for you" />}
      {home.data && <TraineeHome me={me} home={home.data} returning={returning} />}
    </>
  )
}

const greetingDate = new Intl.DateTimeFormat("en", { timeZone: "UTC", weekday: "long", month: "long", day: "numeric" })

function HomeGreeting({ me, returning, today, classes, deadlines = 0 }: {
  me: Me; returning?: boolean; today?: string; classes?: string[]; deadlines?: number
}) {
  const lp = levelProgress(me.xp)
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
      <div className="home-level">
        <b>Level {lp.level}</b>
        <span className="home-xp font-mono text-small font-semibold text-gold">{me.xp} XP</span>
        <div className="prog hot" role="progressbar" aria-label="XP to the next Level" aria-valuenow={Math.round(lp.pct)} aria-valuemin={0} aria-valuemax={100}
          aria-valuetext={`${me.xp} of ${lp.next} XP`}><i style={{ width: `${lp.pct}%` }} /></div>
        <span className="home-level-next text-small text-muted">{lp.next - me.xp} XP to Level {lp.level + 1}</span>
      </div>
    </header>
  )
}

function TraineeHome({ me, home, returning }: { me: Me; home: HomeData; returning: boolean }) {
  const ranges = useLive<Range[]>(["ranges"], "/api/ranges")
  const usage = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") }).data?.usage
  // What moved here, such as an Exam signed off, may have earned XP.
  const qc = useQueryClient()
  useNews(home, () => qc.invalidateQueries({ queryKey: ["me"] }))
  const simulations = useSimulations()
  const mine = ranges.isSuccess ? ranges.data : []
  const [focused, hold] = useState<string>()
  const work = currentWork(home, simulations.isSuccess ? simulations.data : [], mine)
  const ordered = priorities(work, home.today, focused)
  const lead = ordered[0]
  const next = lead?.next
  const running = lead?.range?.state === "deployed"
  const { assigned, today, classes } = home
  const firstProject = !returning && assigned.length === 0 && mayEnter(me, "forge")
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
          <Link className="home-agenda-link justify-self-start font-semibold" to="/learning">My Learning</Link>
          {simulations.isError && <ReadError what="Simulations" error={simulations.error} onRetry={() => simulations.refetch()} retrying={simulations.isFetching} />}
          <div onFocusCapture={() => hold(lead && target(lead))} onBlurCapture={() => hold(undefined)}>
            <NextStep key={lead && target(lead)} lead={lead} today={today} current={home.courses?.find(c => c.id === next?.version)} running={running} next={next} assigned={assigned} firstProject={firstProject} />
          </div>
          <SimulationNotice home except={lead?.run?.id} />
          <Saved compact courses={home.courses} current={home.continue?.version} />
          {!!home.cards?.length && <Suspense><DueCards cards={home.cards} /></Suspense>}
          <Assignments groups={groups} today={today} firstProject={firstProject} />
          {!!classes?.length && <Classes names={classes} />}
        </div>
        <div className="home-side">
          <HomeCalendar simulations={simulations.isSuccess ? simulations.data.filter(s => !s.cancelled) : []} dates={dates} today={today} />
          <section className="home-box home-ranges" aria-labelledby="ranges-title">
            <h2 id="ranges-title" className={ranges.isSuccess && mine.length === 0 ? "sr-only" : "section-title mb-2.5"}>Your Ranges</h2>
            {ranges.isError && <ReadError what="Your Ranges" error={ranges.error} onRetry={() => ranges.refetch()} retrying={ranges.isFetching} stale={!!ranges.data} />}
            {ranges.isPending && <Loading what="your Ranges" />}
            {ranges.isSuccess && !!mine.length && <ul className="grid gap-2.5">{mine.map((r) => <RangeRow key={r.id} r={r} canExtend={mayExtend(r, usage)} />)}</ul>}
            {ranges.isSuccess && mine.length === 0 && (
              <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                <img className="pixelated size-10 shrink-0" src="/art/empty-ranges.png" alt="" />
                <span className="flex-1 text-small text-muted">No Ranges running</span>
                <Link className="home-agenda-link inline-flex items-center gap-1 py-2 text-ui font-semibold" to="/ranges#launch">Browse<span className="sr-only"> and launch a Range</span><ArrowRight className="size-3.5" aria-hidden /></Link>
              </div>
            )}
          </section>
        </div>
      </div>
    </>
  )
}

function NextStep({ lead, today, next, assigned, firstProject, current, running }: { lead?: Work; today: string; current?: NonNullable<HomeData["courses"]>[number]; running: boolean; next?: Continue; assigned: MyAssignment[]; firstProject: boolean }) {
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
  const reason = active ? "Active Exam" : ends ? "Closes today" : ""
  const alt = run ? {
    label: "Live Simulation · Range ready", title: run.name,
    line: [run.description, lead.range?.endsAt && `Range ends ${until(lead.range.endsAt)}`].filter(Boolean).join(" · "),
    href: runHref(run), action: "Join Simulation",
  } : lead ? {
    label: reason || lead.kind, title: lead.title,
    line: lead.cards ? `${lead.cards.courseTitle} · ${plural(lead.cards.count, "card")}` : lead.state,
    href: lead.href, action: lead.cards ? "Practice" : lead.kind === "Portfolio" ? "Open Portfolio" : "Open " + lead.kind,
  } : waiting ? {
    label: `Waiting for review · ${waiting.title}`, title: "Your Exam is with an Instructor",
    line: "Your result will appear on the Exam's page once an Instructor signs it off.",
    href: hrefOf(waiting), action: `Open ${waiting.title}`,
  } : allDone ? {
    label: "All done", title: "Everything assigned to you is finished", line: "Your passes and results are on your Courses. XP is on your Profile.",
    href: "/courses", action: "View your Courses",
  } : firstProject ? {
    label: "Get started", title: "Try a Course in the Forge",
    line: "Open a draft and choose Preview to try it privately. Publish it in the Forge, then assign it in Teach to start tracking progress.",
    href: "/forge/projects", action: "Open Courses in the Forge",
  } : {
    label: assigned.length ? "Assignments" : "Get started", title: assigned.length ? "Nothing to pick up" : "Choose a Course",
    line: assigned.length ? "Check the assignment dates below for when you can start." : "Preview a Course, start a lesson or save it for later.",
    href: "/courses", action: "Browse Courses",
  }
  return (
    <section id={run && `simulation-${run.id}`} style={current?.banner ? { backgroundImage: `linear-gradient(90deg, var(--panel) 0 48%, transparent 100%), url(/api/courses/${current.id}/files/banner.png)` } : undefined} className={`home-box home-next${next || run ? " home-next-art" : ""}`} aria-label="Your progress and what to do next">
      {next ? (
        <>
          <p className="home-next-copy text-ui font-semibold text-accent">{reason || (resume ? "Continue learning" : "Up next ·")} <Link className={resume ? "home-agenda-link mt-1 block text-title font-bold text-ink" : "home-agenda-link"} to={courseHref(next.course, current?.style ?? lead?.grants[0]?.style)}>{next.courseTitle}</Link></p>
          <h2 className="home-next-copy" data-resume={resume}>{next.title}</h2>
          {of && <p className="home-next-copy text-small text-muted"><Link className="home-agenda-link" to={`/campaigns/${of.id}`}>{of.title}</Link>, {of.place}</p>}
          <div className="home-next-copy flex flex-wrap items-center gap-x-2 text-small text-muted">
            {next.rank && <RankGem rank={next.rank} small />}
            <span>{KIND_WORD[next.kind] ?? "Activity"}</span>{next.xp > 0 && <span className="xpt">+{next.xp} XP</span>}
          </div>
          <div className="home-next-actions">
            <Button asChild>
              <Link aria-label={running ? `Return to lab: ${next.title}` : next.kind === "publisher" ? undefined : `${resume ? "Continue" : "Start"}: ${next.title}`} to={unitHref({ slug: next.course, style: current?.style ?? lead?.grants[0]?.style ?? "course" }, next)}><Play aria-hidden /> {next.kind === "publisher" ? `Go to ${next.title}` : running ? "Return to lab" : resume ? "Continue" : "Start"}</Link>
            </Button>
            {bookmarks.saved(next.version) && <RemoveSaved id={next.version} title={next.courseTitle} toggle={bookmarks.toggle} />}
            {progress && <p className="text-small text-muted">{progress.done} of {progress.total} required {progress.total === 1 ? "Unit" : "Units"} done</p>}
          </div>
          {bookmarks.error && <StorageError />}
          {progress && <div className="home-next-progress" aria-hidden><span style={{ width: `${Math.min(100, 100 * progress.done / progress.total)}%` }} /></div>}
        </>
      ) : (
        <>
          <p className="text-ui font-semibold text-accent">{alt.label}</p>
          <h2 className="home-next-copy">{alt.title}</h2>
          <p className="home-next-copy line-clamp-3 text-small text-muted">{alt.line}</p>
          <div className="home-next-actions"><Button asChild><Link to={alt.href}>{alt.action}</Link></Button></div>
        </>
      )}
    </section>
  )
}

function Classes({ names }: { names: string[] }) {
  return (
    <section className="home-box home-classes" aria-labelledby="home-classes-title">
      <h2 id="home-classes-title" className="section-title mb-2.5">My Classes</h2>
      <ul className="home-class-list">
        {names.map((name, i) => <li key={`${name}/${i}`}><UsersRound className="size-4 shrink-0 text-accent" aria-hidden /><span>{name}</span></li>)}
      </ul>
    </section>
  )
}

function Assignments({ groups, today, firstProject }: { groups: MyAssignment[][]; today: string; firstProject: boolean }) {
  const done = groups.filter(([a]) => a.status === "passed" || a.receipt)
  const pending = groups.filter(([a]) => a.status !== "passed" && !a.receipt)
  const rows = (list: MyAssignment[][]) => (
    <ul className="home-assignment-list">{list.map((g) => g[0].kind === "campaign" ? <CampaignRow key={g[0].id} a={g[0]} today={today} /> : <AssignedRow key={g[0].id} grants={g} today={today} />)}</ul>
  )
  return (
    <section className="home-box" aria-labelledby="assigned-title">
      <h2 id="assigned-title" className="section-title mb-2.5">Assigned to you</h2>
      {groups.length === 0 && <EmptyState small title="Nothing assigned"
        action={firstProject && <Button asChild variant="normal" size="sm"><Link to="/courses">Browse Courses</Link></Button>}>
        {firstProject ? "Look here for assigned Courses and Ranges. Capture the flag challenges appear in Arena."
          : "When an Instructor assigns you a Course, Campaign or Range design, it shows up here."}
      </EmptyState>}
      {pending.length > 0 && rows(pending)}
      {done.length > 0 && (
        <details className="mt-2.5" open={pending.length === 0}>
          <summary className="mb-2 text-small font-semibold text-muted">Finished ({done.length})</summary>
          {rows(done)}
        </details>
      )}
    </section>
  )
}

function RangeRow({ r, canExtend }: { r: Range; canExtend: boolean }) {
  const qc = useQueryClient()
  // The time left ticks, as on the Ranges page.
  const now = useNow(!!r.endsAt)
  const rankOf = useRankOf()
  const extend = useMutation({
    mutationFn: () => api<Range>(`/api/ranges/${r.id}/extend`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ranges"] }),
  })
  return (
    <li className="way">
      <RankGem rank={rankOf(r)} />
      <div className="min-w-[min(100%,12rem)] flex-1">
        <b>{r.blueprint}</b>
        <div className="text-small text-muted">
          <RangeFor r={r} />
          {!!r.number && <> · Range {r.number}</>}
          {r.endsAt && <> · {timeLeft(Date.parse(r.endsAt) - now)} left</>}
          {r.position && <> · #{r.position} in the Launch Queue</>}
          {r.progress && busy(r.state) && <> · {r.progress.says}, step {r.progress.step} of {r.progress.steps}</>}
        </div>
      </div>
      <div className="acts">
      <StateBadge state={r.state} />
      {r.endsAt && canExtend && r.state !== "destroying" && (
        <Button variant="plain" size="sm" onClick={() => extend.mutate()} disabled={extend.isPending}>
          <Hourglass aria-hidden /> Extend<span className="sr-only"> {rangeName(r)}</span>
        </Button>
      )}
      <Button asChild variant="normal" size="sm">
        <Link to={r.course && !r.courseClosed ? `/courses/${r.course}/${r.unit}` : `/ranges?range=${r.id}`}>Open<span className="sr-only"> {rangeName(r)}</span></Link>
      </Button>
      </div>
      {extend.isError && <Note tone="bad" role="alert" className="w-full">{extend.error.message}</Note>}
    </li>
  )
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
