import { ArrowRight, Check, ChevronRight, ClipboardList, Lock, Tag } from "lucide-react"
import type { ReactNode } from "react"
import { Link, useParams } from "react-router"
import type { CampaignStep, Home, LearnCourse, MyAssignment } from "@/api/types"
import { Badge, Button, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { courseHref, STANDING, unitHref } from "@/lib/course"
import { windowText } from "@/lib/format"
import { campaignAt, completedText, unlocks } from "@/lib/home"
import { assessmentAccessLost, useCampaignPortfolio } from "@/shared/CampaignAssessment"
import { CourseArt } from "@/shared/Art"
import { useLive } from "@/shared/live"
import type { Stop } from "@/shared/PathMap"
import { useTrail } from "@/shared/trail"
import { useWay, Way } from "@/shared/WayView"
import { LearnCampaignAssessment } from "./CampaignAssessment"
import { CampaignCurrent, CampaignFacts } from "./CampaignCurrent"
import "./campaign.css"

/** One Campaign of the person: what it is for, its Courses in order with what opens each, and the one thing to do next. */
export function Campaign() {
  const { id } = useParams()
  const home = useLive<Home>(["home"], "/api/home")
  const a = home.data?.assigned.find((x) => x.kind === "campaign" && String(x.id) === id)
  useTrail({ name: "Paths", to: "/campaigns" }, a?.title ?? "Campaign")
  if (a) return <>
    {home.isError && <ReadError what="This Campaign" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} stale className="mb-4" />}
    <Steps key={`steps-${a.id}`} a={a} stale={home.isError} />
    <LearnCampaignAssessment key={a.id} id={a.id} steps={a.steps ?? []} completed={!!a.receipt} open={a.open} locked={home.isError} />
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

function Steps({ a, stale }: { a: MyAssignment; stale: boolean }) {
  const review = useCampaignPortfolio(`/api/learn/campaigns/${a.id}/portfolio`)
  const assessment = assessmentAccessLost(review.error) ? undefined : review.data
  const steps = a.steps ?? []
  const at = campaignAt(a)
  const current = at && !a.receipt && at.status !== "passed" ? at : undefined
  const slug = current?.slug ?? ""
  const canReadCourse = !!slug && a.open && !stale
  const course = useLive<LearnCourse>(["learn", slug], `/api/learn/courses/${encodeURIComponent(slug)}`, { enabled: canReadCourse })
  const c = canReadCourse && !course.isError ? course.data : undefined
  const next = c?.next
  const tags = [...new Set(c?.tags)].filter((tag) => tag && !/^(path|role|entry):/.test(tag))
  const topics = tags.length ? tags.map((tag) => tag === "active-directory" ? "Active Directory" : tag.replaceAll("-", " ").replace(/^./, (letter) => letter.toUpperCase())) : c?.objectives ?? []
  const [path, choice] = useWay()
  const showPath = path && steps.length > 1
  const when = windowText(a)

  const passed = (s: CampaignStep) => s.status === "passed" || !!a.receipt?.versions[s.position - 1]
  const toCourse = (s: CampaignStep) => {
    if (stale || s.locked || !s.slug) return undefined
    if (s === current && (course.isError || c?.retired || (c?.state && c.state !== "open"))) return undefined
    if (a.open || passed(s)) return courseHref(s.slug, s.style)
  }
  const stops = steps.map((s): Stop => ({
    key: String(s.position), title: stepTitle(s), says: s.locked ? lockedText(s, steps) : s.style === "ctf" ? "CTF" : "Course",
    state: s.locked ? "locked" : passed(s) ? "done" : s === current ? "here" : "open", to: toCourse(s),
  }))
  const mainTo = at && toCourse(at)
  const mainAction = at && (passed(at) ? "Review" : at.status === "in_progress" ? "Continue" : "Start")
  const currentPreview = current && canReadCourse && (course.isError
    ? <ReadError what="This Course" error={course.error} onRetry={() => course.refetch()} retrying={course.isFetching} />
    : <CampaignCurrent key={current.position} c={c} title={stepTitle(current)} to={mainTo} loading={course.isPending} compact={showPath} />)

  return (
    <div className="campaign">
      <section className="campaign-hero" aria-label="About this Campaign">
        <CourseArt c={c} className="campaign-hero-art" />
        <div className="campaign-hero-title">
          <div className="flex flex-wrap items-center gap-2">
            <span className="slot-label">Campaign</span>
            <span className="text-small text-muted">Required order</span>
            {a.receipt && <Badge tone="ok"><Check aria-hidden />Completed</Badge>}
            {a.pastDue && <Badge tone="bad">Past due</Badge>}
          </div>
          <h1>{a.title}</h1>
          {at && mainTo && (
            <Button asChild className="h-auto w-fit py-2.5 text-left">
              <Link to={current && c && next && at.status === "in_progress" ? unitHref(c, next) : mainTo}
                aria-label={`${mainAction} Course ${at.position}: ${stepTitle(at)}`}>
                {mainAction} Course {at.position} <ArrowRight aria-hidden />
              </Link>
            </Button>
          )}
        </div>
        <CampaignProgress done={a.receipt?.versions.length ?? a.stepsDone ?? 0} total={steps.length} position={current?.position} progress={c?.progress} />
      </section>

      <div className="campaign-overview">
        <div>
          {a.goal && <>
            <h2 className="text-lead">Learning goal</h2>
            <p className="mt-1 whitespace-pre-line text-ui text-muted">{a.goal}</p>
          </>}
          <p className="mt-1 text-small text-muted">From {nameOf(a.createdBy)}{when && <> · {when}</>}</p>
        </div>
        {topics.length > 0 && <section aria-labelledby="campaign-topics">
          <h2 id="campaign-topics" className="text-lead">Topics in Course {current?.position}</h2>
          <ul role="list" className="campaign-topics text-small">
            {topics.map((topic, i) => <li key={i}>{tags.length > 0 && <Tag aria-hidden />}{topic}</li>)}
          </ul>
        </section>}
      </div>

      <div className="grid gap-2 empty:hidden">
        {a.receipt && <Note tone="ok" role="status">{completedText(a.receipt)}. A later version of a Course never takes this back.</Note>}
        {a.waiting && <Note tone="info" role="status">{a.waiting}</Note>}
        {!a.open && !a.receipt && <Note tone="warn">Nothing can be launched through it today: see its days above.</Note>}
        {assessment?.rubric && <a href="#campaign-assessment" className="flex w-fit items-center gap-2 text-small font-semibold text-accent hover:underline">
          <ClipboardList aria-hidden className="size-4" />
          <span className="sr-only">Campaign assessment · </span>
          {assessment.mark?.released ? "View grade" : assessment.sharedFeedback ? "View feedback" : assessment.text ? "Portfolio submitted" : "Grading criteria"}
        </a>}
      </div>

      <section aria-labelledby="steps-title">
        <div className="campaign-path-heading"><h2 id="steps-title" className="section-title flex-1">Course path</h2>{steps.length > 1 && choice}</div>
        {showPath ? <>
          <Way label={`${a.title}: Courses in order`} stops={stops} />
          {currentPreview && <div className="campaign-path-preview">{currentPreview}</div>}
        </> : <ol className="campaign-timeline" role="list" aria-label={`${a.title}: Courses in order`}>
          {steps.map((s) => <Step key={s.position} s={s} steps={steps} here={s === current} passed={passed(s)} to={toCourse(s)}
            version={a.receipt?.versions[s.position - 1]} c={s === current ? c : undefined}>
            {s === current && currentPreview}
          </Step>)}
        </ol>}
      </section>
    </div>
  )
}

export function CampaignProgress({ done, total, position, progress, label = "Campaign progress" }: { label?: string; done: number; total: number; position?: number; progress?: LearnCourse["progress"] }) {
  const percent = total ? 100 * done / total : 0
  return <section className="campaign-progress" aria-labelledby="campaign-progress">
    <div className="flex flex-wrap items-baseline justify-between gap-x-2">
      <h2 id="campaign-progress" className="text-lead">{label}</h2>
      <b className="font-display text-lead leading-none text-accent" aria-hidden="true">{Math.round(percent)}%</b>
    </div>
    {total > 0 && <div className="prog" role="progressbar" aria-label="Courses done" aria-valuenow={done} aria-valuemin={0} aria-valuemax={total}>
      <i style={{ width: `${percent}%` }} />
    </div>}
    <div className="campaign-progress-counts text-small">
      <span><b className="font-display text-lead leading-tight">{done} of {total}</b> <span>Courses done</span></span>
      {!!progress?.units && <span><b className="font-display text-lead leading-tight">{progress.unitsPassed} of {progress.units}</b> <span>Course {position} · Required Units</span></span>}
    </div>
  </section>
}

const stepTitle = (s: CampaignStep) => s.title ?? `Course ${s.position}`
const lockedText = (s: CampaignStep, steps: CampaignStep[]) => `${unlocks(steps, s.position)}${s.title ? "" : ". Its title shows then"}`

/** An ordered step with a marker and the detail the learner can use. */
export function Step({ s, steps, here, passed, to, version, c, children }: {
  s: CampaignStep; steps: CampaignStep[]; here: boolean; passed: boolean; to?: string; version?: number; c?: LearnCourse; children?: ReactNode
}) {
  const title = stepTitle(s)
  const [state, tone] = STANDING[s.status ?? ""] ?? STANDING.not_started
  const heading = here && <>
    {c && <CourseArt c={c} className="campaign-thumbnail" />}
    <span className="min-w-0 flex-1">
      <span className="flex flex-wrap items-center gap-2"><Badge tone={s.status === "in_progress" ? "info" : tone}>{state}</Badge>{s.style === "ctf" && <span className="text-small text-muted">CTF</span>}</span>
      <b className="my-0.5 block font-display text-lead font-bold leading-tight"><span className="sr-only">Course {s.position}: </span>{title}</b>
      {c && <CampaignFacts c={c} />}
    </span>
  </>
  return <li className="campaign-step" aria-current={here ? "step" : undefined} data-state={s.locked ? "locked" : here ? "current" : passed ? "passed" : "open"}>
    <span className="campaign-marker font-display text-small font-bold leading-none" aria-hidden="true">{s.locked ? <Lock /> : passed ? <Check /> : s.position}</span>
    {here ? children ? <details className="campaign-current" open>
      <summary className="campaign-current-heading">
        {heading}
        <ChevronRight className="campaign-current-chevron size-4 flex-none" aria-hidden />
      </summary>
      <div className="campaign-current-body">{children}</div>
    </details> : <div className="campaign-current campaign-current-heading">{heading}</div> : <div className="campaign-step-line">
      <div className="min-w-0">
        <b className="campaign-step-title">{title}</b>
        {(s.style === "ctf" || version) && <p className="text-small text-muted">{s.style === "ctf" && "CTF"}{version && `${s.style === "ctf" ? " · " : ""}Completed on v${version}`}</p>}
      </div>
      <div className="campaign-step-actions">
        {s.locked ? <><span className="sr-only">Locked</span><span className="text-small text-muted">{lockedText(s, steps)}</span></>
          : <>{passed ? <span className="text-small text-green">Passed</span> : <Badge tone={tone}>{state}</Badge>}
            {to && <Button asChild variant="plain" size="sm"><Link to={to}>{passed ? "Review" : "Open"}<span className="sr-only"> {title}</span><ChevronRight aria-hidden /></Link></Button>}
          </>}
      </div>
    </div>}
  </li>
}
