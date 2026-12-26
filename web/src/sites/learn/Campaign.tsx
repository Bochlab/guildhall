import { ArrowRight, Check, Lock } from "lucide-react"
import { Link, useParams } from "react-router"
import type { CampaignStep, Home, LearnCourse, MyAssignment } from "@/api/types"
import { Badge, Button, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { courseHref, STANDING, unitHref } from "@/lib/course"
import { windowText } from "@/lib/format"
import { campaignAt, completedText, unlocks } from "@/lib/home"
import { CourseArt } from "@/shared/Art"
import { useLive } from "@/shared/live"
import type { Stop } from "@/shared/PathMap"
import { useTrail } from "@/shared/trail"
import { useWay, Way } from "@/shared/WayView"

/** One Campaign of the person: what it is for, its Courses in order with what opens each, and the one thing to do next. */
export function Campaign() {
  const { id } = useParams()
  const home = useLive<Home>(["home"], "/api/home")
  const a = home.data?.assigned.find((x) => x.kind === "campaign" && String(x.id) === id)
  useTrail({ name: "Home", to: "/" }, a?.title ?? "Campaign")
  if (a) return <>
    {home.isError && <ReadError what="This Campaign" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} stale className="mb-4" />}
    <Steps a={a} />
  </>
  return (
    <>
      <PageHeader title="Campaign" />
      {home.isPending ? <Loading what="the Campaign" />
        : home.isError ? <ReadError what="This Campaign" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} />
        : <Note tone="warn" role="alert">There is no such Campaign, or your Class no longer has it. What you passed in its Courses stays. <Link to="/">Back to Home</Link></Note>}
    </>
  )
}

function Steps({ a }: { a: MyAssignment }) {
  const steps = a.steps ?? []
  const at = campaignAt(a)
  // The Course it is at has the picture, and knows the unit to go on with.
  const { data: c } = useLive<LearnCourse>(["learn", at?.slug ?? ""], `/api/learn/courses/${encodeURIComponent(at?.slug ?? "")}`, { enabled: !!at })
  const done = a.stepsDone ?? 0
  const [path, choice] = useWay()
  const stops = steps.map((s): Stop => ({
    key: String(s.position), title: s.title ?? `Course ${s.position}`, says: s.locked ? unlocks(steps, s.position) : s.style === "ctf" ? "CTF" : "Course",
    state: s.locked ? "locked" : s.status === "passed" ? "done" : s === at && !a.receipt ? "here" : "open", to: !s.locked && s.slug ? courseHref(s.slug, s.style) : undefined,
  }))
  const when = windowText(a)
  return (
    <>
      <section className="panel mb-5 grid p-0 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]" aria-label="About this Campaign">
        <div className="order-2 flex min-w-0 flex-col gap-3 p-5 [overflow-wrap:anywhere] md:order-1 md:p-6">
          <div className="flex flex-wrap items-center gap-2">
            <span className="slot-label">Campaign</span>
            {a.receipt && <Badge tone="ok"><Check aria-hidden />Completed</Badge>}
            {a.pastDue && <Badge tone="bad">Past due</Badge>}
          </div>
          <h1>{a.title}</h1>
          <p className="text-body whitespace-pre-line text-muted">{a.goal}</p>
          <p className="text-small text-muted">From {nameOf(a.createdBy)}{when && <> · {when}</>}</p>
          <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5">
            <div className="prog min-w-24 flex-1" role="progressbar" aria-label="Courses done" aria-valuenow={done} aria-valuemin={0} aria-valuemax={steps.length}>
              <i style={{ width: `${(100 * done) / Math.max(steps.length, 1)}%` }} />
            </div>
            <span className="text-small text-muted">{done} of {steps.length} Courses done</span>
          </div>
          {a.receipt && <Note tone="ok" role="status">{completedText(a.receipt)}. A later version of a Course never takes this back.</Note>}
          {a.waiting && <Note tone="info" role="status">{a.waiting}</Note>}
          {!a.open && !a.receipt && <Note tone="warn">Nothing can be launched through it today: see its days above.</Note>}
          {at && (a.open || a.receipt) && (
            <Button asChild className="mt-1 h-auto w-fit py-2.5 text-left max-sm:w-full">
              {a.receipt || at.status === "passed" ? <Link to={courseHref(at.slug!, at.style)}>Review Course {at.position}: {at.title} <ArrowRight aria-hidden /></Link>
                : at.status === "in_progress" ? <Link to={c?.next ? unitHref(c, c.next) : courseHref(at.slug!, at.style)}>Continue Course {at.position}: {at.title} <ArrowRight aria-hidden /></Link>
                : <Link to={courseHref(at.slug!, at.style)}>Start Course {at.position}: {at.title} <ArrowRight aria-hidden /></Link>}
            </Button>
          )}
        </div>
        <CourseArt c={c} className="order-1 h-full min-h-40 overflow-hidden rounded-t-[5px] md:order-2 md:rounded-l-none md:rounded-r-[5px]" />
      </section>

      <section aria-labelledby="steps-title">
        <div className="mb-2.5 flex flex-wrap items-center gap-3"><h2 id="steps-title" className="section-title flex-1">Courses, in order</h2>{steps.length > 1 && choice}</div>
        {path && steps.length > 1 ? <Way label={`${a.title}: Courses in order`} stops={stops} /> : <ol className="rows" aria-label={`${a.title}: Courses in order`}>
          {steps.map((s) => <Step key={s.position} s={s} steps={steps} here={s === at && !a.receipt} version={a.receipt?.versions[s.position - 1]} />)}
        </ol>}
      </section>
    </>
  )
}

/** One Course of it. A locked one says what opens it, and a Private one the person may not see yet stays unnamed. */
function Step({ s, steps, here, version }: { s: CampaignStep; steps: CampaignStep[]; here: boolean; version?: number }) {
  const [state, tone] = s.locked ? ["Locked", "dim" as const] : STANDING[s.status ?? ""] ?? STANDING.not_started
  const name = s.title ?? `Course ${s.position}`
  return (
    <li className={`way [overflow-wrap:anywhere] ${here ? "main" : ""}`} aria-current={here ? "step" : undefined}>
      <span className="ic font-display" aria-hidden>{s.position}</span>
      <div className="min-w-[min(100%,12rem)] flex-1">
        <b>{name}</b>
        <div className="text-small text-muted">
          {s.style === "ctf" && "CTF · "}
          {version ? `Completed on v${version}` : s.locked ? <>{unlocks(steps, s.position)}{!s.title && ". Its title shows then"}</> : s.status === "passed" ? "Counts toward the Campaign" : here ? "You are here" : "Open to you"}
        </div>
      </div>
      <div className="acts">
        <Badge tone={tone}>{s.locked ? <Lock aria-hidden /> : s.status === "passed" && <Check aria-hidden />}{state}</Badge>
        {!s.locked && s.slug && <Button asChild variant="normal" size="sm"><Link to={courseHref(s.slug, s.style)}>{s.status === "passed" ? "Review" : "Open"}<span className="sr-only"> {name}</span></Link></Button>}
      </div>
    </li>
  )
}
