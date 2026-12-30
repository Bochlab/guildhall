import { useIsMutating, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowRight, BookOpen, Check, Clock, Lightbulb, ListChecks, Send, X } from "lucide-react"
import { type ReactNode, useEffect, useRef, useState } from "react"
import { Link, Navigate, useLocation } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Attempt, Launch, LearnCheck, LearnCourse, LearnUnit, LMSSession, OpenedHints, Range, Status, Usage } from "@/api/types"
import { Badge, Button, Input, Label, Note, RankGem, ReadError } from "@/components/ui"
import { useAnswers } from "@/lib/answers"
import { courseHref, duration, passAt, plural, submitsLeft, summaryOf, unitHref } from "@/lib/course"
import { mayExtend } from "@/lib/countdown"
import { day, until } from "@/lib/format"
import { levelOf } from "@/lib/level"
import { within } from "@/lib/sites"
import { shortHost } from "@/lib/theme"
import { useNotebook } from "./useNotebook"
import { ActivityHead, ActivityNav, ActivityOutline, Around, Reading } from "./Activity"
import { Attempts } from "./Attempts"
import { CourseMarkdown } from "./CourseMarkdown"
import { BlueprintArt } from "./Art"
import { Coming } from "./Coming"
import { Detail } from "./Range"
import { busy } from "./RangeState"
import { Passed } from "./Outline"
import { LudusAway } from "./Ranges"
import { ReportProblem, takesReports } from "./Report"
import { ConfirmWindow } from "@/components/Window"
import { LaunchPreview } from "./Launch"
import { Also, leftOut, type Read, Units } from "./ToUnit"
import { useLive } from "./live"
import { useMe } from "./me"

/** onVM: the Check is graded on its VM (a state or events Check), so the Trainee types no answer. */
const onVM = (kind: string) => kind === "state" || kind === "events"

/** One Course a person may see, kept current: its Ranges, grades and sign-off, and the versions it launches. */
export const useLearnCourse = (slug: string, enabled = true) => useLive<LearnCourse>(["learn", slug], `/api/learn/courses/${encodeURIComponent(slug)}`, { enabled })
/** One that is read. */
export type OpenCourse = ReturnType<typeof useLearnCourse> & { data: LearnCourse }

export const useRangeStatus = (enabled = true) => useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status"), enabled })

/** What leads on to a Course's own site, to the same page and with all its address says, when it was opened at the other's:
 * an address made without knowing its style, such as an LMS's or an old link, begins with /courses. */
export function useOwnSite(c?: LearnCourse) {
  const { pathname, search, hash, state } = useLocation()
  const at = c && courseHref(c.slug, c.style)
  return at && !within(at, pathname) && <Navigate replace state={state} to={at + pathname.split("/").slice(3).map((s) => `/${s}`).join("") + search + hash} />
}

/** In place of a Course that cannot be read. One that is gone and one the person may not open read the same. */
export function NoCourse({ course }: { course: ReturnType<typeof useLearnCourse> }) {
  if (!(course.error instanceof ApiError && course.error.status === 404)) return <ReadError what="This Course" error={course.error} onRetry={() => course.refetch()} retrying={course.isFetching} />
  return (
    <Note tone="warn" role="alert">
      There is no such Course, or it is not open to you. Check Ranges for machines you still have access to.{" "}
      <Button asChild variant="normal" size="sm" className="mt-2 flex w-fit"><Link to="/ranges">Open Ranges</Link></Button>
    </Note>
  )
}

const rangeLaunchKey = (slug: string) => ["learn", slug, "range-launch"]
export const useRangeLaunchPending = (slug: string) => useIsMutating({ mutationKey: rangeLaunchKey(slug) }) > 0

/** Launches with the Course and Blueprint versions the page shows. If either moved on, the server refuses and the Course is read again. */
function useLaunch(slug: string, key: string, version: number, blueprint: number, onResult?: (error?: Error) => void) {
  const qc = useQueryClient()
  return useMutation({
    mutationKey: rangeLaunchKey(slug),
    mutationFn: () => api<Range>(`/api/learn/courses/${encodeURIComponent(slug)}/units/${encodeURIComponent(key)}/launch`, { version, blueprint }),
    onSuccess: (_, done: () => void) => {
      done()
      onResult?.()
      return Promise.all([
        qc.invalidateQueries({ queryKey: ["learn", slug] }),
        qc.invalidateQueries({ queryKey: ["status"] }),
      ])
    },
    onError: (e, done) => {
      done()
      onResult?.(e)
      if (e instanceof ApiError && e.code === "changed") qc.invalidateQueries({ queryKey: ["learn", slug] })
    },
  })
}

/** What the way to a Course's result is called: a CTF with a Scoreboard shows it there too. */
export const resultWord = (c: LearnCourse) => (c.scoreboard ? "View CTF result and Scoreboard" : "View your Course result")

/** What comes after a Range Unit once it is passed, or once its Submits are spent: the Course's next unit, else its result. */
export function nextStep(c: LearnCourse, u: LearnUnit) {
  const spent = !!c.exam && !u.passedAt && submitsLeft(u) === 0
  if (!u.passedAt && !spent) return
  if (c.next && c.next.unit !== u.key) return { to: unitHref(c, c.next), text: `Next: ${c.next.title}` }
  if (c.passedAt || spent) return { to: courseHref(c.slug, c.style), text: c.exam ? "Open your Exam" : resultWord(c) }
}

/** One Range Unit: its instructions and Checks on the left, its Range on the right: a full preview before launch, then
 * every way in. Another LMS may have opened it (launched): then there is no Course around it to go to. */
export function RangeUnit({ course, u, around, launched }: {
  course: OpenCourse; u: LearnUnit; around?: Around; launched?: LMSSession
}) {
  const c = course.data
  const slug = c.slug
  const notebook = useNotebook(launched || course.isError ? undefined : c)
  const status = useRangeStatus(!launched).data
  const usage = status?.usage
  // Taken away while it was open: what is written stays, and the Range is under Ranges.
  const gone = !launched && course.error instanceof ApiError && [401, 403, 404].includes(course.error.status ?? 0)
  const looking = !!launched && launched.mode !== "Normal" // its Range and Checks would only be refused
  const checks = u.checks ?? []
  const points = checks.reduce((s, k) => s + k.points, 0)
  const required = checks.filter((k) => k.required).length
  // The one next step: Launch; then the way in; then Submit, once the Workstation was opened, an answer was written or
  // this Range was submitted before; then the next unit, once this one is passed.
  const r = u.range
  const [worked, setWorked] = useWorkedRange() // the Range it was worked in here
  const next = launched || course.isError ? undefined : nextStep(c, u)
  const also = next && around && !c.exam && <Also what="Optional:" units={leftOut(c, u)} />
  // Where a lesson sent the person here to launch the Range: the way back to it, for while the Range comes up.
  const read = (useLocation().state as { read?: Read } | null)?.read
  // It shows once: beside the receipt of a Submit made here, which is where the person looks, else at the top.
  const [submitted, setSubmitted] = useState(false)
  const below = submitted || !u.passedAt ? next : undefined
  const submits = !!r && (!r.login || worked === r.id || !!u.attempts?.some((a) => a.createdAt > r.createdAt))

  if (gone && r?.simulation) return <>
    <h1 className="mb-4">Simulation access closed</h1>
    <NoCourse course={course} />
  </>
  return (
    <>
      {around && <ActivityNav around={around} />}
      <LudusAway status={status} />
      <ActivityHead title={u.title} actions={notebook.button} line={summaryOf(u)}>
        {u.moveOn === "NotApplicable" && <li>Optional practice · no Course credit or XP</li>}
        <li className="inline-flex items-center gap-1">{u.blueprint && <span className="mr-2 inline-flex"><RankGem rank={u.blueprint.rank} small /></span>}<ListChecks className="size-3.5" aria-hidden />{plural(checks.length, "Check")}, {points} pts</li>
        <li>{u.passMark !== undefined && u.passMark < 1 ? `pass at ${passAt(u.passMark, points)} pts` : "pass: every Check"}{required > 0 && `, ${required} required`}</li>
        {!!u.submits && <li className="inline-flex items-center gap-1"><Send className="size-3.5" aria-hidden />{c.exam?.state === "open" ? `${submitsLeft(u)} of ${plural(u.submits, "Submit")} left` : plural(u.submits, "Submit")}</li>}
        {c.exam?.state === "open" && c.exam.closesAt && <li>closes {until(c.exam.closesAt)}</li>}
        {!!u.minutes && <li className="inline-flex items-center gap-1"><Clock className="size-3.5" aria-hidden />about {duration(u.minutes)}</li>}
        {!!u.xp && <li className="xpt">{u.passedAt ? `${u.xp} XP earned` : `+${u.xp} XP`}</li>}
        {u.passedAt && <li><Passed at={u.passedAt} /></li>}
      </ActivityHead>
      {gone && <div className="mb-4.5"><NoCourse course={course} /></div>}
      {course.isError && !gone && <ReadError className="mb-4.5" what="This Course" error={course.error} onRetry={() => course.refetch()} retrying={course.isFetching} stale />}
      {u.passedAt && (
        <Note tone="ok" className="mb-4.5">
          Passed on {day(u.passedAt)}.{!launched && !c.next && !c.exam && c.passedAt && ` That was the last step: you passed ${c.title}.`} {c.exam?.blocked || "You may Submit again; it stays passed and earns no more XP."}
          {next && !below && <Button asChild size="sm" className="mt-2 flex w-fit"><Link to={next.to}>{next.text} <ArrowRight aria-hidden /></Link></Button>}
          {!below && also && <div className="mt-2">{also}</div>}
        </Note>
      )}

      <Units.Provider value={around}>
      {/* Instructions, then the Range, then the Checks on a phone; the Range on the right of both on a wide screen. */}
      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-x-5 gap-y-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(360px,0.5fr)] lg:grid-rows-[auto_1fr]">
        <Reading heading="Instructions" title={u.title} courseId={c.id} path={u.instructions ?? ""} text={u.text ?? ""} />
        <div className={`grid min-w-0 gap-4.5 lg:col-start-2 lg:row-span-2 lg:row-start-1${notebook.open ? " max-lg:contents" : ""}`}>
          {notebook.panel}
          {read && !u.passedAt && <Button asChild variant="normal" className="h-auto w-fit py-2"><Link to={read.to}><BookOpen aria-hidden /> {u.range ? "Read on" : "Back to"}: {read.title}</Link></Button>}
          {!looking && (u.range ? (
            <>
              <DeployProgress r={u.range} />
              <Detail key={u.range.id} r={{ ...u.range, unitTitle: u.title, courseTitle: c.title }} showOwner={false} canExtend={mayExtend(u.range, usage)} compact art={u.blueprint && <BlueprintArt b={u.blueprint} className="-mx-4.5 -mt-4.5 mb-3.5 rounded-t-[5px]" />} lead={!next && !submits} onOpen={() => setWorked(u.range?.id)} />
            </>
          ) : (
            <UnitLaunch slug={slug} version={c.id} u={u} usage={usage} stale={course.isError} gone={gone} />
          ))}
          {around && <ActivityOutline around={around} />}
          {!looking && u.key && takesReports(c) && <ReportProblem key={`${c.id}/${u.key}`} slug={slug} version={c.id} unit={u.key} title={u.title} />}
        </div>
        {!looking && <div className="min-w-0 lg:col-start-1 lg:row-start-2">
          {/* Keyed by version, sitting and unit: moving to another unit or version starts its own form and launch. */}
          <Checks key={`${c.id}/${c.exam?.assignmentId ?? 0}/${u.key}`} slug={slug} course={c} u={u} lead={!next && submits} gone={gone} onAnswer={() => setWorked(r?.id)} onSubmitted={() => setSubmitted(true)} next={below} also={also} />
        </div>}
      </div>
      </Units.Provider>
    </>
  )
}

/** The Range the person opened or answered in this tab, which a reload keeps. */
export function useWorkedRange() {
  const key = "guildhall-worked"
  const [worked, setWorked] = useState(() => { try { return Number(sessionStorage.getItem(key)) } catch { return 0 } })
  return [worked, (id = 0) => {
    if (id === worked) return
    setWorked(id)
    try { sessionStorage.setItem(key, String(id)) } catch { /* a browser that keeps nothing asks for the way in again */ }
  }] as const
}

/** Before launch: the lab this Range Unit deploys, what it costs, and the one Launch button. */
export function UnitLaunch({ slug, version, u, usage, stale = false, gone = false, withArt = true, locked = false, onLaunchResult }: {
  slug: string; version: number; u: LearnUnit; usage?: Usage; stale?: boolean; gone?: boolean; withArt?: boolean; locked?: boolean; onLaunchResult?: (error?: Error) => void
}) {
  const b = u.blueprint
  const launch = useLaunch(slug, u.key!, version, b?.id ?? 0, onLaunchResult)
  return (
    <section className={withArt ? "panel" : "course-range-launch"} aria-labelledby="launch-title">
      {b && withArt && <BlueprintArt b={b} className="-mx-4.5 -mt-4.5 mb-3.5 rounded-t-[5px]" />}
      <h2 id="launch-title" className={withArt ? "section-title mb-3" : "sr-only"}>Your Range</h2>
      {!b ? <Note tone="warn">{u.blocked || "This Range Unit cannot be launched."}</Note> : <>
        <h3 className="mb-1 flex items-center gap-2 text-lead font-bold"><RankGem rank={b.rank} decorative />{b.name}</h3>
        {/* A Course read that failed again launches nothing from what was last read, until a read succeeds. */}
        <LaunchPreview compact={!withArt} key={version} b={b} usage={usage} stale={stale} busy={launch.isPending || launch.isSuccess /* until the refetch brings the Range */} error={launch.error}
          blocked={gone ? "This Course is no longer open to you." : stale ? "This Range Unit is as it was last read: Launch waits until the Course is read again (Retry above)." : locked ? "Launch waits until the current action is finished." : u.blocked}
          launch={(_, done) => launch.mutate(done)} />
      </>}
    </section>
  )
}

/** While a Range comes up: how far it is, and that the page may be left. */
export function DeployProgress({ r }: { r: Range }) {
  if (!r.progress && r.state !== "queued" || !busy(r.state)) return null
  return (
    <section className="panel" aria-labelledby="progress-title">
      <h2 id="progress-title" className="section-title mb-2.5">Coming up</h2>
      {r.state === "queued" ? <p role="status" className="text-small">Waiting in the Launch Queue{r.position ? `, #${r.position}` : ""}</p> : <Coming r={r} />}
      <p className="mt-1.5 text-small text-muted">Keep reading, or leave this page: the Range keeps going and shows up under Ranges.</p>
    </section>
  )
}

/** The hints of a Check that the person opened, and the way to the next one once a Submit did not pass it. */
function Hints({ slug, version, unit, k, off }: { slug: string; version: number; unit: string; k: LearnCheck; off: boolean }) {
  const qc = useQueryClient()
  const list = useRef<HTMLOListElement>(null)
  const open = useMutation({
    mutationFn: () => api<OpenedHints>(`/api/learn/courses/${encodeURIComponent(slug)}/units/${encodeURIComponent(unit)}/hint`, { version, check: k.key, shown: k.hints?.length ?? 0 }),
    onSettled: () => qc.invalidateQueries({ queryKey: ["learn", slug] }),
  })
  const left = k.moreHints ?? 0, shown = k.hints ?? []
  // The last hint takes the button away: the focus goes to what it opened.
  useEffect(() => { if (open.isSuccess && !left && document.activeElement === document.body) list.current?.focus() }, [open.isSuccess, left])
  return (
    <div aria-live="polite">
      {shown.length > 0 && (
        <ol ref={list} tabIndex={-1} aria-label="Hints" className="mt-1 grid gap-1 text-small">
          {shown.map((h, i) => <li key={i} className="border-l-2 border-gold pl-2 whitespace-pre-wrap [overflow-wrap:anywhere]"><span className="text-gold">{shown.length + left > 1 ? `Hint ${i + 1}` : "Hint"}:</span> {h}</li>)}
        </ol>
      )}
      {left > 0 && (
        <Button type="button" variant="normal" size="sm" className="mt-1.5" disabled={off || open.isPending} onClick={() => open.mutate()}>
          <Lightbulb aria-hidden /> {shown.length ? "Next hint" : "Open a hint"} <span className="font-normal text-muted">{left} left, no points lost</span>
        </Button>
      )}
      {open.isError && <p role="alert" className="mt-1 text-small text-danger">{open.error.message}</p>}
    </div>
  )
}

/** How a Check is graded, which only staff are told, out of the way of who tries the Range Unit. */
const Graded = ({ children }: { children: ReactNode }) => <details className="mt-1 text-small text-muted"><summary className="w-fit cursor-pointer">How it is graded</summary>{children}</details>

/** A Range Unit's Checks with an answer box for each flag, Submit, and the person's Attempts. In an Exam each Submit
 * counts and shows only as received, so Submit asks first. */
export function Checks({ slug, course, u, lead, gone, onAnswer, onSubmitted, next, also, apart }: {
  slug: string; course: LearnCourse; u: LearnUnit; lead: boolean; gone: boolean; onAnswer: () => void; onSubmitted: () => void
  next?: { to: string; text: string }; also?: ReactNode; /** what comes next is not of this page, which has to go: the console */ apart?: boolean
}) {
  const version = course.id
  const sitting = course.exam?.assignmentId ?? 0
  const exam = !!course.exam
  const qc = useQueryClient()
  const me = useMe()
  const [answers, answer] = useAnswers(me?.email ?? "", `${version}/${sitting}/${u.key}`, u.range?.id ?? 0, exam)
  // A Submit is an action on this page's launch of the unit's AU: launched and started on the first Submit,
  // its action ID kept until the server answers, so a retry after a lost reply is the same Submit. An ordinary launch
  // takes one Submit, so the next one launches again; an Exam's launch takes each Submit left. The form is this unit's
  // and version's alone (its key), and every Submit names both, so the server refuses one that is not its launch's.
  const sub = useRef<{ launch?: number; action?: string }>({})
  const submit = useMutation({
    mutationFn: async () => {
      const s = sub.current
      if (s.launch === undefined) {
        const l = await api<Launch>(`/api/learn/courses/${encodeURIComponent(slug)}/aus/${u.rangeAU}/launch`, { version, unit: u.key })
        if (l.courseId !== version || l.au !== u.rangeAU) throw new Error("This Course changed since the page was opened. Reload it to Submit.")
        await api(`/api/learn/launches/${l.id}/start`, {})
        s.launch = l.id
      }
      s.action ??= crypto.randomUUID()
      try {
        const at = await api<Attempt>(`/api/learn/launches/${s.launch}/submit`, { action: s.action, unit: u.key, version, assignmentId: sitting, answers })
        sub.current = exam ? { launch: s.launch } : {}
        return at
      } catch (e) {
        // Refused: the next Submit starts over on a new launch. Anything else may have reached Guildhall: kept to retry.
        if (e instanceof ApiError && e.status !== undefined && e.status < 500) sub.current = {}
        throw e
      }
    },
    onMutate: () => setBefore(me?.xp),
    onSuccess: () => { onSubmitted(); return qc.invalidateQueries({ queryKey: ["learn", slug] }) },
  })
  const [before, setBefore] = useState<number>() // the person's XP at Submit
  const attempts = u.attempts ?? []
  const last = attempts[0]
  const counted = last?.gradedAt && !last.givenBack // one given back is no result
  const grade = counted ? `Last Attempt: ${last.points} of ${last.total} points, ${last.passed ? "passed" : "not passed"}.` : ""
  const debrief = course.style === "course" && !!grade
  const grading = !exam && !!last && !last.gradedAt
  // Why the grade is not there yet, when Guildhall cannot reach the Range or Ludus.
  const waits = grading && last.note
  const [asking, setAsking] = useState(false)
  const left = submitsLeft(u)
  // A pass of the Attempt just submitted here earned XP: show it, and the new Level should it have brought one.
  const earned = last?.gradedAt && last.id === submit.data?.id ? last.xp ?? 0 : 0
  useEffect(() => { if (earned) qc.invalidateQueries({ queryKey: ["me"] }) }, [earned, qc])
  const levelUp = !!earned && before !== undefined && levelOf(before + earned) > levelOf(before) && levelOf(before + earned)
  // A Submit that was the last thing to do here left the focus on a button that is off: it goes on to the next step.
  const go = useRef<HTMLAnchorElement>(null)
  const over = !!next && submit.isSuccess
  useEffect(() => { if (over && (document.activeElement === document.body || document.activeElement?.matches(":disabled"))) go.current?.focus() }, [over])
  const result = (key: string) => (counted ? last.results.find((r) => r.key === key) : undefined)
  const deployed = u.range?.state === "deployed"
  return (
    <section className="panel mb-4.5" aria-labelledby="checks-title">
      <h2 id="checks-title" className="section-title mb-2.5">Checks</h2>
      <form onSubmit={(e) => { e.preventDefault(); if (gone) return; if (exam) setAsking(true); else submit.mutate() }}>
        <ul className="chk checks @container">
          {(u.checks ?? []).map((k) => {
            const r = result(k.key)
            const id = `answer-${k.key}`
            return (
              <li key={k.key} className="flex-wrap @max-md:items-start" data-result={r && (r.passed ? "passed" : "failed")}>
                {r ? (
                  r.passed ? <Check className="size-4 flex-none text-green" aria-label="Passed" /> : <X className="size-4 flex-none text-danger" aria-label="Failed" />
                ) : (
                  <span className="w-4 flex-none text-center text-muted" aria-hidden>◇</span>
                )}
                <div className="min-w-48 flex-1 [overflow-wrap:anywhere]">
                  <Label className="@max-md:flex-col @max-md:items-start" htmlFor={onVM(k.kind) ? undefined : id}>{k.description}{k.required && <Badge tone="warn">Required</Badge>}</Label>
                  {r?.reason && <p className="text-small text-muted">{r.reason}</p>}
                  {!exam && <Hints slug={slug} version={version} unit={u.key!} k={k} off={gone} />}
                  {k.command && (
                    <Graded><p>
                      Staff: runs on {shortHost(k.vm ?? "")}: <span className="whitespace-pre-wrap text-ink">{k.command}</span>
                      {k.output && <>, expects <span className="text-ink">{k.output}</span></>}
                    </p></Graded>
                  )}
                  {k.pattern && (
                    <Graded><p>
                      Staff: reads {k.source}{k.eventId ? ` event ${k.eventId}` : ""} on {shortHost(k.vm ?? "")} for <span className="text-ink">{k.pattern}</span>
                    </p></Graded>
                  )}
                  {r?.found && <pre className="mt-1 whitespace-pre-wrap font-mono text-small text-muted">Found: <span className="text-ink">{r.found}</span></pre>}
                </div>
                {!onVM(k.kind) && (
                  <Input id={id} className="w-full font-mono sm:w-64" autoComplete="off" spellCheck={false} maxLength={1024}
                    value={answers[k.key] ?? ""} onChange={(e) => { answer(k.key, e.target.value); onAnswer() }} />
                )}
                <span className="v">{k.points} pts</span>
              </li>
            )
          })}
        </ul>
        <div className="mt-3 flex flex-wrap items-center gap-3">
          <Button type="submit" variant={lead && deployed && !gone ? "primary" : "normal"} disabled={gone || !deployed || u.rangeAU === undefined || submit.isPending || grading || (exam && (!!u.blocked || left === 0))}>
            <Send aria-hidden /> {grading ? "Grading..." : "Submit"}
          </Button>
          <span className="text-small text-muted" role="status">
            {gone ? "This Course is no longer open to you, so it takes no Submit. What you wrote is still here to read." : exam
              ? u.blocked || (!deployed ? `Submit works once your Range is deployed. ${plural(left, "Submit")} left.` : `${plural(left, "Submit")} left. Each one counts, and you see no results until an Instructor reviews the Exam.`)
              : !deployed ? "Submit works once your Range is deployed." : grade || (last?.givenBack && "Your last Submit does not count; Attempts below says why. Submit again.") || "Guildhall grades every Check at Submit. Submit as often as you like."}
          </span>
          {!deployed && debrief && <span className="text-small text-muted" role="status">{grade}</span>}
        </div>
        {submit.isError && !gone && <Note tone="bad" role="alert" className="mt-2">{submit.error instanceof ApiError && submit.error.code === "busy" ? "Not submitted: Guildhall is busy. Your answers are still here, so Submit again in a few seconds." : submit.error.message}</Note>}
        {exam && submit.isSuccess && <Note tone="ok" role="status" className="mt-2">Submit received. {plural(left, "Submit")} left for this Range Unit.</Note>}
        {waits && <Note tone="warn" role="status" className="mt-2">{waits}</Note>}
        {asking && (
          <ConfirmWindow title="Use a Submit?" action={submit.isPending ? "Submitting..." : "Use a Submit"} tone="primary" busy={submit.isPending}
            onConfirm={() => submit.mutate(undefined, { onSettled: () => setAsking(false) })} onCancel={() => setAsking(false)}>
            <p>{left === 1 ? "This uses your last Submit for this Range Unit." : `This uses one of your ${left} Submits left for this Range Unit.`} You will not see how it did until an Instructor reviews the Exam.</p>
          </ConfirmWindow>
        )}
        {!!earned && (
          <Note tone="ok" role="status" className="mt-2">
            Range Unit passed. <span className="xpt">+{earned} XP</span>
            {levelUp && <b className="ml-2 text-gold">Level up: Level {levelUp}</b>}
          </Note>
        )}
        {next && <Button asChild className="mt-3 flex w-fit">{apart ? <a ref={go} href={next.to}>{next.text} <ArrowRight aria-hidden /></a> : <Link ref={go} to={next.to}>{next.text} <ArrowRight aria-hidden /></Link>}</Button>}
        {next && also && <div className="mt-2">{also}</div>}
      </form>
      {u.debrief ? (
        <>
          <h3 className="section-title mt-4 mb-1.5">Debrief</h3>
          <CourseMarkdown courseId={version} path="course.yml" text={u.debrief} />
        </>
      ) : debrief && (
        <>
          <h3 className="section-title mt-4 mb-1.5">Debrief</h3>
          <ol className="list-decimal space-y-1 pl-5 marker:text-accent">
            <li>What did you expect?</li>
            <li>Which evidence confirmed or changed your view?</li>
            <li>What will you check first next time?</li>
          </ol>
        </>
      )}
      {attempts.length > 0 && (
        <>
          <h3 className="section-title mt-4 mb-1.5">Attempts</h3>
          <Attempts label="Attempts" list={attempts} exam={exam} />
        </>
      )}
      {/* History only: another version's Attempts never mark these Checks, give hints or hold Submit. */}
      {(u.earlierAttempts?.length ?? 0) > 0 && (
        <details className="mt-3 text-small text-muted">
          <summary className="cursor-pointer">Earlier versions ({u.earlierAttempts!.length})</summary>
          <div className="mt-1.5"><Attempts label="Attempts on earlier versions" list={u.earlierAttempts!} exam={exam} /></div>
        </details>
      )}
    </section>
  )
}
