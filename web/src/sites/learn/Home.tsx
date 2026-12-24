import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Check, Hourglass, Lock, Play } from "lucide-react"
import { useEffect, useState, type ReactNode } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Home as HomeData, Me, MyAssignment, Range, Status } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, Loading, nameOf, Note, PageHeader, RankGem, ReadError } from "@/components/ui"
import { timeLeft } from "@/lib/countdown"
import { examState, STANDING, topRank, unitHref } from "@/lib/course"
import { day, inDays, kindOf } from "@/lib/format"
import { byCourse, campaignAt, comingUp, completedText, hrefOf, soonestFirst } from "@/lib/home"
import { mayEnter } from "@/lib/sites"
import { levelProgress } from "@/lib/level"
import { RangeFor, rangeName, StateBadge, useRankOf } from "@/shared/RangeState"
import { useLive, useNews } from "@/shared/live"

/** Learn: what to do next, what is assigned, and the Ranges that run. */
export function Home() {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const home = useLive<HomeData>(["home"], "/api/home")
  if (!me) return <></>
  // Welcome back only to someone who has been here before: worked on something, or earned anything.
  const returning = me.xp > 0 || !!home.data?.continue?.started || (home.data?.assigned ?? []).some((a) => a.unitsPassed > 0 || (a.stepsDone ?? 0) > 0 || (a.status ?? "not_started") !== "not_started")
  return (
    <>
      {!home.data && <Hero me={me} />}
      {home.isError && <ReadError what="Your Home" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} stale={!!home.data} className="mb-4" />}
      {home.isPending && <Loading what="what is next for you" />}
      {home.data && <TraineeHome me={me} home={home.data} returning={returning} />}
    </>
  )
}

/** Who is here and their Level, with the one thing to do next beside it. */
function Hero({ me, returning, children }: { me: Me; returning?: boolean; children?: ReactNode }) {
  const lp = levelProgress(me.xp)
  return (
    <>
      <PageHeader title={`${returning ? "Welcome back" : "Welcome"}, ${nameOf(me.email)}`} line={returning ? "Pick up where you left off." : "Find a Course or see what your Instructor assigned."} />
      <section className="panel mb-6 grid items-center gap-x-6 gap-y-4 lg:grid-cols-2" aria-label="Your progress and what to do next">
        <div className="flex min-w-0 items-center gap-4">
          <Avatar email={me.email} avatar={me.avatar} size={64} />
          <div className="min-w-0 flex-1">
            <b className="font-display text-title leading-tight">Level {lp.level}</b>
            <div className="prog hot my-1.5" role="progressbar" aria-label="XP to the next Level" aria-valuenow={Math.round(lp.pct)} aria-valuemin={0} aria-valuemax={100}
              aria-valuetext={`${me.xp} of ${lp.next} XP`}><i style={{ width: `${Math.max(lp.pct, 2)}%` }} /></div>
            <span className="font-mono text-small text-muted">{me.xp} XP · {lp.next - me.xp} to Level {lp.level + 1}</span>
          </div>
        </div>
        {children}
      </section>
    </>
  )
}

function TraineeHome({ me, home, returning }: { me: Me; home: HomeData; returning: boolean }) {
  const ranges = useLive<Range[]>(["ranges"], "/api/ranges")
  const usage = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") }).data?.usage
  // What moved here, such as an Exam signed off, may have earned XP.
  const qc = useQueryClient()
  useNews(home, () => qc.invalidateQueries({ queryKey: ["me"] }))
  const mine = (ranges.data ?? []).filter((r) => r.owner === me.email)
  const { assigned, today } = home
  // An Exam that waits for review, or is signed off, is not work left to do.
  const finished = (a: MyAssignment) => a.status === "passed" || ["review", "passed", "failed"].includes(a.examState ?? "")
  const left = assigned.filter((a) => !finished(a))
  const next = home.continue
  const firstProject = !returning && assigned.length === 0 && mayEnter(me, "forge")
  const waiting = assigned.find((a) => a.examState === "review")
  const groups = soonestFirst(byCourse(assigned), today)
  // What is behind the person is folded away; an Exam that waits for its review is not.
  const passed = groups.filter((g) => g[0].status === "passed" || g[0].receipt)
  const rows = (list: MyAssignment[][]) => <ul className="rows">{list.map((g) => g[0].kind === "campaign" ? <CampaignRow key={g[0].id} a={g[0]} today={today} /> : <AssignedRow key={g[0].id} grants={g} today={today} />)}</ul>
  const coming = comingUp(groups.filter((g) => !passed.includes(g)), today)
  const assignedPanel = (
    <section aria-labelledby="assigned-title">
      <h2 id="assigned-title" className="section-title mb-2.5">Assigned to you</h2>
      {assigned.length === 0 ? (
        <EmptyState small title="Nothing assigned"
          action={firstProject && <Button asChild variant="normal" size="sm"><Link to="/courses">Browse Courses</Link></Button>}>
          {firstProject
            ? "An Instructor can assign a published Course in Teach. You can also browse Public Courses."
            : "When an Instructor assigns you a Course or a Range design, it shows up here."}
        </EmptyState>
      ) : (
        <>
          {passed.length < groups.length && rows(groups.filter((g) => !passed.includes(g)))}
          {passed.length > 0 && (
            <details className="mt-2.5" open={passed.length === groups.length}>
              <summary className="mb-2 text-small font-semibold text-muted">Finished ({passed.length})</summary>
              {rows(passed)}
            </details>
          )}
        </>
      )}
    </section>
  )
  return (
    <>
      <Hero me={me} returning={returning}>
        <div className="way main">
          {next ? (
            <>
              {next.rank && <RankGem rank={next.rank} />}
              <div className="min-w-[min(100%,12rem)] flex-1">
                <div className="slot-label">{next.started ? "Continue" : "Up next"} · {next.courseTitle}</div>
                <b className="text-body">{next.title}</b>
                <div className="text-small text-muted">
                  {next.kind === "range" ? (next.started ? "The Range Unit you last worked on" : "The next Range Unit") : next.started ? "The activity you last worked on" : next.kind === "publisher" ? "The next activity, in a window of its own" : "The next activity"} {next.xp > 0 && <span className="xpt ml-1">+{next.xp} XP</span>}
                </div>
              </div>
              <Button asChild className="max-sm:w-full">
                {/* A publisher's activity opens from its row, so this only goes there: it says so. */}
                <Link to={unitHref(next.course, next)}><Play aria-hidden /> {next.kind === "publisher" ? `Go to ${next.title}` : next.started ? "Continue" : "Start"}{next.kind !== "publisher" && <span className="sr-only">: {next.title}</span>}</Link>
              </Button>
            </>
          ) : waiting ? (
            <>
              <div className="min-w-[min(100%,12rem)] flex-1">
                <div className="slot-label">Waiting for review · {waiting.title}</div>
                <b className="text-body">Your Exam is with an Instructor</b>
                <div className="text-small text-muted">Nothing to do until they sign it off: its result shows on the Exam's page.</div>
              </div>
              <Button asChild className="max-sm:w-full"><Link to={hrefOf(waiting)}>Open {waiting.title}</Link></Button>
            </>
          ) : assigned.length > 0 && left.length === 0 ? (
            <>
              <div className="min-w-[min(100%,12rem)] flex-1">
                <div className="slot-label">All done</div>
                <b className="text-body">Everything assigned to you is finished</b>
                <div className="text-small text-muted">Your passes and results are on your Courses. XP is on your Profile.</div>
              </div>
              <Button asChild className="max-sm:w-full"><Link to="/courses"><Check aria-hidden /> View your Courses</Link></Button>
            </>
          ) : firstProject ? (
            <>
              <div className="min-w-[min(100%,12rem)] flex-1">
                <div className="slot-label">Get started</div>
                <b className="text-body">Try a Course in the Forge</b>
                <div className="text-small text-muted">Open a draft and choose Preview. Your progress here stays separate from learner records.</div>
              </div>
              <Button asChild className="max-sm:w-full"><Link to="/forge/projects">Open Projects in the Forge</Link></Button>
            </>
          ) : (
            <>
              <div className="min-w-[min(100%,12rem)] flex-1">
                <div className="slot-label">Continue</div>
                <b className="text-body">Nothing to pick up</b>
                <div className="text-small text-muted">{left.length > 0 ? "What is assigned to you cannot be started today: its days are below." : "Start a Course, or launch a Range of your own."}</div>
              </div>
              <Button asChild className="max-sm:w-full"><Link to="/courses"><Play aria-hidden /> Browse Courses</Link></Button>
            </>
          )}
        </div>
      </Hero>

      <div className={`grid grid-cols-[minmax(0,1fr)] items-start gap-6 ${coming.length > 0 ? "xl:grid-cols-[minmax(0,1fr)_minmax(0,21rem)]" : ""}`}>
      <div className="grid min-w-0 gap-6">
        {assignedPanel}
        <section aria-labelledby="ranges-title">
          <h2 id="ranges-title" className="section-title mb-2.5">Your Ranges</h2>
          {ranges.isError && <ReadError what="Your Ranges" error={ranges.error} onRetry={() => ranges.refetch()} retrying={ranges.isFetching} stale={!!ranges.data} />}
          {ranges.isPending && <Loading what="your Ranges" />}
          {ranges.isSuccess && (mine.length === 0 ? (
            <EmptyState small title="No Ranges running"
              action={<Button asChild variant="normal" size="sm"><Link to="/ranges#launch">Launch a Range</Link></Button>}>
              Launch one of your own, or a Range Unit from a Course.
            </EmptyState>
          ) : (
            <ul className="rows">{mine.map((r) => <RangeRow key={r.id} r={r} canExtend={!!usage?.rangeExtension && !r.extended} />)}</ul>
          ))}
        </section>
      </div>
      {coming.length > 0 && (
        <section className="panel" aria-labelledby="coming-title">
          <h2 id="coming-title" className="section-title mb-2.5">Coming up</h2>
          <ul className="grid gap-2.5">
            {coming.slice(0, 6).map((d) => (
              <li key={d.day + d.title} className="flex gap-3">
                <span className="w-22 flex-none pt-px font-mono text-small text-accent">{day(d.day)}</span>
                <span className="min-w-0 [overflow-wrap:anywhere]"><b className="font-semibold">{d.title}</b><span className="block text-small text-muted">{d.what} {inDays(d.day, today)}</span></span>
              </li>
            ))}
          </ul>
        </section>
      )}
      </div>
    </>
  )
}

function RangeRow({ r, canExtend }: { r: Range; canExtend: boolean }) {
  const qc = useQueryClient()
  // The time left ticks, as on the Ranges page.
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    if (!r.endsAt) return
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [r.endsAt])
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
        </div>
      </div>
      <div className="acts">
      <StateBadge state={r.state} />
      {r.extended && <Badge tone="dim">Extended</Badge>}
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

function AssignedRow({ grants, today }: { grants: MyAssignment[]; today: string }) {
  const a = grants[0] // the open grant first: its progress is the Course's one standing
  const sitting = a.examState
  const units = a.kind === "course" ? a.unitsTotal : 0
  // Finished work says so, with its one date, in place of what is left and the days it holds.
  const done = a.status === "passed" ? { tone: "ok" as const, text: `Passed${a.passedAt ? ` ${day(a.passedAt)}` : ""}` }
    : sitting && sitting !== "open" && sitting !== "scheduled" ? { tone: examState(sitting)[1], text: examState(sitting)[0] } : null
  const stateOf = (g: MyAssignment) => windowState(g, today)
  const states = done ? [done] : grants.map(stateOf).filter((s, i, all) => s && all.findIndex((x) => x?.text === s.text) === i)
  const from = [...new Set(grants.map((g) => nameOf(g.createdBy)))].join(", ")
  return (
    <li className="way">
      <RankGem rank={topRank(a.units.map((u) => u.rank))} small />
      <div className="min-w-[min(100%,12rem)] flex-1">
        <b>{a.title}</b>
        <div className="text-small text-muted">
          {kindOf(a)} · from {from}{grants.length > 1 && ` · ${grants.length} Assignments`}
          {units > 0 && !done && <> · {a.unitsPassed}/{units} required done</>}
        </div>
      </div>
      <div className="acts">
      {states.map((s) => s && <Badge key={s.text} tone={s.tone}>{done?.tone === "ok" && <Check aria-hidden />}{s.text}</Badge>)}
      <Button asChild variant="normal" size="sm"><Link to={hrefOf(a)}>{a.status === "passed" ? "Review" : "Open"}<span className="sr-only"> {a.title}</span></Link></Button>
      </div>
    </li>
  )
}

/** Where an Assignment's window and due date stand today, as a Badge says it; null when it has neither. */
function windowState(g: MyAssignment, today: string) {
  return g.pastDue ? { tone: "bad" as const, text: `past due` }
    : !g.open && g.opensOn > today ? { tone: "dim" as const, text: `opens ${inDays(g.opensOn, today)}` }
    : !g.open ? { tone: "dim" as const, text: `closed ${day(g.closesOn)}` }
    : g.dueOn ? { tone: "warn" as const, text: `due ${inDays(g.dueOn, today)}` }
    : g.closesOn ? { tone: "warn" as const, text: `closes ${inDays(g.closesOn, today)}` } : null
}

/** A Campaign on Home: one row with its goal, how many of its Courses count, and its Courses in order.
 * A Course it keeps locked says so, and a Private one the person may not otherwise see stays unnamed: its place shows,
 * never its title. Open goes to the Course it is at; why it waits, when a result is not confirmed yet, is said below. */
function CampaignRow({ a, today }: { a: MyAssignment; today: string }) {
  const steps = a.steps ?? []
  const at = campaignAt(a)
  // A completed Campaign says so, with its one local day, in place of its window: its receipt stands.
  const state = a.receipt ? { tone: "ok" as const, text: `Completed ${day(a.receipt.completedAt)}` } : windowState(a, today)
  return (
    <li className="way [overflow-wrap:anywhere]">
      <div className="min-w-[min(100%,12rem)] flex-1">
        <b>{a.title}</b>
        <div className="text-small text-muted">
          Campaign · from {nameOf(a.createdBy)} · {steps.length} Courses in order · {a.stepsDone ?? 0}/{steps.length} done
        </div>
      </div>
      <div className="acts">
      {state && <Badge tone={state.tone}>{a.receipt && <Check aria-hidden />}{state.text}</Badge>}
      {at && <Button asChild variant="normal" size="sm"><Link to={hrefOf(a)}>{at.status === "passed" ? "Review" : "Open"}<span className="sr-only"> {at.title}</span></Link></Button>}
      </div>
      <div className="w-full">
        <p className="mb-2 text-small whitespace-pre-line">{a.goal}</p>
        <ol className="grid grid-cols-[minmax(0,1fr)] gap-1" aria-label={`${a.title}: Courses in order`}>
          {steps.map((s) => {
            const [label, tone] = s.locked ? ["Locked", "dim" as const] : STANDING[s.status ?? ""] ?? ["Not started", "dim" as const]
            return (
              <li key={s.position} className="flex items-center gap-2.5 rounded-[5px] bg-control px-2 py-1.5">
                <span className="w-6 flex-none text-small text-muted">{s.position}.</span>
                <span className="min-w-0 flex-1 truncate">
                  {s.title ?? <span className="text-muted">Course {s.position}<span className="sr-only">, its title shows once it opens to you</span></span>}
                </span>
                <Badge tone={tone}>{s.locked && <Lock aria-hidden />}{label}</Badge>
              </li>
            )
          })}
        </ol>
        {a.receipt && <p className="mt-1.5 text-small text-muted">{completedText(a.receipt)}. A later version of a Course never takes this back.</p>}
        {a.waiting && <Note tone="info" role="status" className="mt-1.5">{a.waiting}</Note>}
        {!a.waiting && !a.receipt && steps.some((s) => s.locked) && <p className="mt-1.5 text-small text-muted">To open a Course, finish the Courses before it. Its title shows once it opens to you.</p>}
      </div>
    </li>
  )
}
