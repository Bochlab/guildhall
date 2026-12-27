import { useQueryClient } from "@tanstack/react-query"
import { ArrowDown, ArrowRight, ArrowUp, Check, LogIn, RotateCcw, Save, Send, X } from "lucide-react"
import { lazy, type ReactNode, Suspense, useEffect, useRef, useState } from "react"
import { Link, useLocation, useNavigate } from "react-router"
import { api, ApiError } from "@/api/client"
import { useNotebook } from "./useNotebook"
import type { AUMedia, AUQuestion, AUView, LearnCourse } from "@/api/types"
import { Badge, Button, Input, Note } from "@/components/ui"
import { duration, plural } from "@/lib/course"
import { draftKey, dropDraft, keepDraft, readDraft, sameAnswers } from "@/lib/draft"
import { ActivityHead, ActivityNav, ActivityOutline, Around, LearnerOutline, LearnerOutlineButton, Reading, useLearnerOutline } from "./Activity"
import { CourseMarkdown } from "./CourseMarkdown"
import { useMe } from "./me"
import { Also, Units } from "./ToUnit"
import "./learner-activity.css"

const Flashcards = lazy(() => import("./Flashcards"))
const Sheet = lazy(() => import("./Sheet"))

const KIND: Record<string, [string, string]> = {
  page: ["Page", ""],
  knowledge_check: ["Knowledge check", "Answer every question. You can change an answer, and nothing is scored."],
  flashcards: ["Flashcards", ""],
  quiz: ["Quiz", "Answer every question, then submit."],
  range: ["Range Unit", "A Preview deploys no Range: a simulated grader stands in for its Checks."],
}

const pct = (n: number) => `${Math.round(n * 100)}%`

/**
 * Where an activity plays: a learner's Course, or a staff Preview of a draft. launch opens it and answers the path its
 * actions go to; path is its page in Normal mode or in Review; files is where a page's images are.
 */
export type PlayTarget = {
  /** names the Course for the answers a browser keeps */
  key: string
  around: Around
  launch: (review: boolean) => Promise<string>
  path: (review: boolean) => string
  files?: string
  /** the Course's name and version, as a printed sheet says them */
  course: string
  edition: string
  notebook?: LearnCourse
  preview?: boolean
  /** what to do once this unit is done: the Course's next step, or its result once nothing is left */
  after?: { title: string; to: string; result?: boolean }
  /** the units that after leaves out, as they count for nothing */
  also?: { title: string; to: string }[]
  /** what to practice before another try of a quiz that was not passed */
  drill?: { title: string; to: string }[]
  /** the unit to go on to with Mark as read, when there is one */
  onward?: { title: string; to: string }
  /** set when the unit counts toward nothing in its Course: why, in words */
  practice?: string
  /** the way to report a problem with the unit; none in a Preview */
  report?: ReactNode
  /** read the Course again after an action, so its next step and standing follow */
  refresh?: () => void
}

/** The activity player, on a learner's Course or a staff Preview. */
export function Player({ review, target, rangeShortcut }: {
  review: boolean; target: PlayTarget; rangeShortcut?: (locked: boolean) => ReactNode
}) {
  const navigate = useNavigate()
  const [view, setView] = useState<AUView>()
  const [base, setBase] = useState("")
  const [error, setError] = useState("")
  const [round, setRound] = useState(0)
  // Come back to after a sign-in: whoever signed in starts the activity themselves, never by the page opening.
  const restored = !!(useLocation().state as { restored?: boolean } | null)?.restored
  const [held, setHeld] = useState(restored)
  const begun = useRef(-1)
  const closed = useRef("") // the launch that Next ended, so leaving the page does not close it again
  // While an action is on its way the outline's links wait, so nothing else opens under it.
  const [lock, setLock] = useState(false)

  useEffect(() => {
    if (held || begun.current === round) return
    begun.current = round
    setView(undefined)
    setError("")
    ;(async () => {
      try {
        const at = await target.launch(review)
        setBase(at)
        setView(await api<AUView>(`${at}/start`, {}))
        // Opened again (Check result, Open it here again): what it recorded may finish the Course, so read it again.
        if (round > 0) target.refresh?.()
      } catch (e) {
        setError((e as Error).message)
      }
    })()
  }, [target, review, round, held])

  // Leaving the page closes the session, so Guildhall records how long it was open.
  const launch = view?.open ? base : ""
  useEffect(() => {
    if (!launch) return
    const close = () => fetch(`${launch}/close`, { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}", keepalive: true })
    window.addEventListener("pagehide", close)
    return () => {
      window.removeEventListener("pagehide", close)
      if (closed.current !== launch) close()
    }
  }, [launch])

  const back = target.around.back

  return (
    <>
      {(target.preview || held || !view) && <ActivityNav around={target.around} lock={lock} />}
      {held ? (
        <div className="grid max-w-xl gap-3">
          <h1>Open this activity?</h1>
          <Note tone="info">You signed in and came back to this activity. Opening it starts it as you.</Note>
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => setHeld(false)}>Open the activity <ArrowRight aria-hidden /></Button>
            <Button asChild variant="plain"><Link to={back}>Back to {target.around.label}</Link></Button>
          </div>
        </div>
      ) : !view ? (
        <>
          <h1>{error ? "This activity did not open" : "Opening the activity"}</h1>
          {error ? (
            <div className="mt-4 grid max-w-xl gap-3">
              <Note tone="bad" role="alert">{error}</Note>
              <div className="flex flex-wrap gap-2">
                <Button variant="normal" onClick={() => setRound((n) => n + 1)}><RotateCcw aria-hidden /> Open it again</Button>
                <Button asChild variant="plain"><Link to={back}>Back to the Course</Link></Button>
              </div>
            </div>
          ) : <p role="status" className="mt-1 text-muted">One moment...</p>}
        </>
      ) : (
        <Activity v={view} base={base} target={target} again={round > 0} onView={setView} onAgain={() => setRound((n) => n + 1)}
          onWait={setLock} rangeShortcut={rangeShortcut}
          onNext={async (to) => {
            // A close Guildhall did not take throws, and the page stays, for another try.
            await api(`${base}/close`, {})
            closed.current = base
            // Back on the Course, focus goes to the step to take now (state back), not to the top of a long page.
            navigate(to, { state: { back: true } })
          }} />
      )}
      {(held || !view) && rangeShortcut?.(lock)}
    </>
  )
}

/** How a failed action left the activity: its reply lost (it may be recorded), signed out, or its launch closed here. */
type Trouble = "" | "unknown" | "signedOut" | "closed"

function Activity({ v, base, target, again, onView, onAgain, onWait, onNext, rangeShortcut }: {
  v: AUView; base: string; target: PlayTarget; /** opened once more, by a button that is gone now */ again: boolean; onView: (v: AUView) => void; onAgain: () => void
  /** an action is on its way, or a Submit is in doubt */
  onWait: (waiting: boolean) => void; onNext: (to: string) => Promise<void>
  rangeShortcut?: (locked: boolean) => ReactNode
}) {
  const qc = useQueryClient()
  const me = useMe()
  const readOnly = v.kind === "page" && v.moveOn === "NotApplicable"
  const practice = target.practice
  // Uncounted work with no questions (a page, a video) is optional: nothing about it is scored, so never "Practice".
  const optional = !!practice && !v.questions?.length && !v.cards
  const [kind, line] = KIND[v.kind] ?? [v.kind, ""]
  const [busy, setBusy] = useState("") // the action on its way: state, responses, complete, grade or next
  const [error, setError] = useState("")
  const [saved, setSaved] = useState(false)
  const [trouble, setTrouble] = useState<Trouble>("")
  const s = v.saved
  const review = v.mode === "Review"
  const result = s.result
  const quiz = v.kind === "quiz"
  const open = v.open && !review
  const submitted = quiz && (!!result?.thisSession || s.passed)

  // A quiz's answers as picked here. Those not saved yet stay in this tab (draft.ts) until they are saved, submitted or
  // discarded, so a refresh, Back, a lost sign-in or another page never drops them: they come back when it opens again.
  const key = quiz && open && me ? draftKey(me.email, target.key, v.courseId, v.au) : ""
  const [picked, setPicked] = useState<Record<string, string>>(s.responses)
  const [restored, setRestored] = useState(false)
  useEffect(() => {
    const d = key && !submitted ? readDraft(key, s.responses) : undefined
    if (d) { setPicked(d); setRestored(true) }
    // Once, as the activity opens: later views carry what this page saved.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])
  const dirty = quiz && open && !submitted && !sameAnswers(picked, s.responses)
  useEffect(() => {
    if (!key) return
    if (submitted) dropDraft(key)
    else keepDraft(key, s.responses, picked)
  }, [key, submitted, s.responses, picked])

  const act = async (action: string, body: unknown = {}) => {
    const from = document.activeElement as HTMLElement | null
    setBusy(action)
    setError("")
    setSaved(false)
    setTrouble("")
    try {
      onView(await api<AUView>(`${base}/${action}`, body))
      setSaved(action === "state")
      if (action === "state" || action === "responses") setRestored(false)
      if (action !== "state") target.refresh?.()
      return true
    } catch (e) {
      const status = e instanceof ApiError ? e.status ?? 0 : 0
      if (status === 401) setTrouble("signedOut")
      else if (e instanceof ApiError && e.code === "au_closed") { setTrouble("closed"); onView({ ...v, open: false }) }
      else if (e instanceof ApiError && e.code === "busy") setError("Not saved: Guildhall is busy. What you entered is still here, so try again in a few seconds.")
      // A Submit whose reply never came may be recorded: check before answering again.
      else if (action === "responses" && quiz && (status === 0 || status >= 500)) setTrouble("unknown")
      else setError((e as Error).message)
      return false
    } finally {
      setBusy("")
      // Once the page shows what the action did (see the effect on refocus), focus goes back where it belongs.
      setRefocus({ from })
    }
  }

  // The control that acted was disabled while it waited: once the page shows the outcome, focus goes back to it, not to
  // the page. A control that goes away with its action hands focus to Next, or to what the end of the page says until a
  // Next arrives with the Course's read, which then takes it.
  const handoff = useRef<HTMLElement | null>(null)
  const [refocus, setRefocus] = useState<{ from: HTMLElement | null }>()
  useEffect(() => {
    if (refocus) {
      setRefocus(undefined)
      handoff.current = refocus.from
      if (refocus.from?.isConnected && !(refocus.from as HTMLButtonElement).disabled) refocus.from.focus()
    }
    if (!handoff.current) return
    const at = document.activeElement
    const from = handoff.current
    const next = document.getElementById("play-next")
    const end = document.getElementById("play-end")
    if (at === from && from.isConnected) return // still there: wait for it to go
    // Focus the learner moved anywhere else ends the handoff.
    if (at === null || at === document.body || at === from) (next ?? end)?.focus()
    else if (at === end && next) next.focus()
    else if (at !== next && at !== end) handoff.current = null
  })

  // Opened again, the focus goes to the first question to answer, else to the title.
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!again || document.activeElement !== document.body) return
    const h1 = document.querySelector<HTMLElement>("main h1")
    if (h1) h1.tabIndex = -1
    ;(box.current?.querySelector<HTMLElement>('[aria-label="Questions"] :is(input, button):not(:disabled)') ?? h1)?.focus()
    // Once, as it opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const next = async (to: string) => {
    setBusy("next")
    setError("")
    try {
      await onNext(to)
    } catch (e) {
      setError(`Closing this activity did not reach Guildhall: ${(e as Error).message} Your work so far is kept. Try again.`)
      setBusy("")
    }
  }
  // One press for a page that was read: it is recorded, and the next unit opens.
  const read = async () => { if (await act("complete") && target.onward) await next(target.onward.to) }

  // Whether the unit's rule is met, apart from its completion and result: a failed quiz can still be completed.
  // A quiz opened again after a failed Submit is an attempt in progress, not a failure.
  const fresh = quiz && !!result && !result.thisSession && !result.passed && open
  // A Submit in doubt: nothing shown about the result can be trusted until it is checked.
  const unknown = trouble === "unknown"
  const status = unknown ? "Checking submission" : !readOnly && !practice && s.satisfied ? "Finished" : ""
  const preview = !!target.preview
  // Done here: what comes next is the one obvious step.
  const finished = open && (readOnly || s.satisfied || (!!practice && (s.completed || !!result)))
  const after = finished && !unknown ? target.after : undefined
  const waiting = !!busy || unknown
  useEffect(() => onWait(waiting), [waiting, onWait])
  const signIn = () => qc.resetQueries({ queryKey: ["me"] })
  const notices = (
    <>
      {saved && <Note tone="ok" role="status">Saved. Your answers come back when you open this quiz again.</Note>}
      {error && <Note tone="bad" role="alert">{error}</Note>}
      {trouble === "unknown" && (
        <Note tone="warn" role="alert">
          <p>Guildhall did not hear back about your submission, so it may already be recorded. Check the result before you answer again: your answers are kept.</p>
          <Button variant="normal" size="sm" className="mt-1.5" onClick={() => { target.refresh?.(); onAgain() }}><RotateCcw aria-hidden /> Check result</Button>
        </Note>
      )}
      {trouble === "signedOut" && (
        <Note tone="bad" role="alert">
          <p>You are signed out, so this was not recorded.{quiz ? " Your answers stay in this browser: sign in again, open this quiz, and they come back." : " Sign in again, then open this activity again."}</p>
          <Button variant="normal" size="sm" className="mt-1.5" onClick={signIn}><LogIn aria-hidden /> Sign in again</Button>
        </Note>
      )}
    </>
  )
  const notebook = useNotebook(target.notebook, v.sheet ? v.text : undefined)
  const savedOutline = useLearnerOutline()
  const outline = notebook.open ? { ...savedOutline, open: false, toggle: () => {
    notebook.close()
    if (!savedOutline.open) savedOutline.toggle()
  } } : savedOutline
  const learnerOutline = !target.preview && target.around.units.length > 1
  return (
    <>
      <ActivityHead title={v.title} actions={(learnerOutline || notebook.button) &&
        <div className="flex flex-wrap gap-2">
          {learnerOutline && <LearnerOutlineButton around={target.around} outline={outline} />}
          {notebook.button}
        </div>} line={review ? `Review: ${preview ? "the Preview's" : "your"} saved work, to read. Nothing you do here is recorded.` : [practice && quiz ? "Submit to see your score: it is feedback for you." : line, practice].filter(Boolean).join(" ")}>
        <li>{kind}</li>
        {!!v.questions?.length && <li>{plural(v.questions.length, "question")}</li>}
        {quiz && <li>pass at {pct(v.passMark ?? 1)}</li>}
        {quiz && !practice && ["Completed", "CompletedOrPassed"].includes(v.moveOn) && <li>done with any score</li>}
        {!!v.minutes && <li>about {duration(v.minutes)}</li>}
        {practice && <li><Badge tone="dim">{optional ? "Optional" : "Practice"}</Badge></li>}
        {review && <li><Badge tone="warn">Review</Badge></li>}
        {status && <li><Badge tone={unknown ? "warn" : "ok"}>{!unknown && <Check aria-hidden />}{status}</Badge></li>}
        {(quiz || v.kind === "range") && result && !practice && !fresh && !unknown && <li><Badge tone={result.passed ? "ok" : "bad"}>{result.simulated && "Simulated: "}{result.passed ? "Passed" : "Failed"}</Badge></li>}
      </ActivityHead>
      {preview && !review && <Note tone="info" className="mb-4.5">A staff Preview of a draft: nothing here is kept or is anyone's record, and it ends when the draft changes.</Note>}
      {!v.open && !review && (
        <Note tone="warn" role={trouble === "closed" ? "alert" : undefined} className="mb-4.5">
          <p>This activity is closed here{trouble === "closed" ? ": it was opened again, in another tab or window, or closed" : ""}, so this page records nothing more.{quiz && dirty ? " Your unsaved answers stay in this browser." : ""}</p>
          <Button variant="normal" size="sm" className="mt-1.5" onClick={onAgain}><RotateCcw aria-hidden /> Open it here again</Button>
        </Note>
      )}

      <Units.Provider value={waiting ? undefined : target.around}>
      <div ref={box} data-notebook={notebook.open || undefined} data-outline-open={learnerOutline && outline.open ? true : undefined}
        className={target.preview ? "grid grid-cols-[minmax(0,1fr)] items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(260px,0.3fr)]" : "learner-activity-layout"}>
        {!target.preview && <div className="learner-activity-side">
          {rangeShortcut?.(waiting)}
          {notebook.panel}
          {learnerOutline && <LearnerOutline around={target.around} outline={outline} lock={waiting} />}
          {target.report && <div className="learner-activity-report">{target.report}</div>}
        </div>}
        <div className="grid min-w-0 gap-5">
          {v.sheet && <Suspense><Sheet course={target.course} edition={target.edition} title={v.title} courseId={v.courseId} files={target.files} path={v.page ?? ""} text={v.text ?? ""} /></Suspense>}
          {v.cards && <Suspense><Flashcards cards={v.cards} review={review} calm={!!after} disabled={!!busy || !v.open} onSay={(k, knew) => act("responses", { responses: { [k]: knew ? "knew" : "missed" } })} /></Suspense>}
          {v.text && <Reading heading={v.kind === "range" ? "Instructions" : ""} title={v.title} courseId={v.courseId} files={target.files} path={v.page ?? ""} text={v.text} />}
          {v.media?.map((m, i) => <Media key={m.file} m={m} n={i + 1} courseId={v.courseId} files={target.files} lang={v.preferences.language} muted={v.preferences.audio === "off"} />)}
          {!!v.questions?.length && (
            <Questions v={v} picked={picked} busy={busy} locked={!!busy || review || !v.open || trouble === "unknown"} dirty={dirty} restored={restored}
              practice={!!practice} drill={waiting ? undefined : target.drill} retryPri={!finished} notices={notices}
              onPick={(q, c) => { setPicked((p) => ({ ...p, [q]: c })); setSaved(false); setRestored(false) }}
              onCheck={(q, c) => act("responses", { responses: { [q]: c } })}
              onSave={() => act("state", { responses: picked })} onSubmit={() => act("responses", { responses: picked })} onAgain={onAgain} />
          )}
          {v.kind === "range" && (
            <section className="panel" aria-labelledby="range-title">
              <h2 id="range-title" className="section-title mb-2">Simulated grader</h2>
              <p className="mb-3 text-small text-muted">A Preview deploys no Range. Record a simulated pass or failure to see how the Course takes a Range Unit's result. It proves nothing of the Checks: prove them with a test run in the Forge.</p>
              {!review && v.open && (!result || (!result.passed && !result.thisSession)) && (
                <div className="flex flex-wrap gap-2">
                  <Button disabled={!!busy} onClick={() => act("grade", { passed: true })}><Check aria-hidden /> Simulate a pass</Button>
                  <Button variant="normal" disabled={!!busy} onClick={() => act("grade", { passed: false })}><X aria-hidden /> Simulate a failure</Button>
                </div>
              )}
              {result && (
                <Note tone={result.passed ? "ok" : "warn"} role="status">
                  {result.passed
                    ? "Simulated pass. A pass stays for the rest of this Preview, as cmi5 keeps it: take a fresh Preview to simulate a failure."
                    : result.thisSession
                      ? "Simulated failure. Open the unit again to simulate a pass."
                      : "The last simulated result was a failure. Simulate a pass, or another failure."}
                </Note>
              )}
            </section>
          )}
          {/* The end of the page: what it still takes, and the one way on. */}
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            {review ? <Button asChild variant="normal"><Link to={target.path(false)}><RotateCcw aria-hidden /> Open it to work on it</Link></Button>
              : v.kind === "page" && !readOnly && open && !s.completed ? (
                <Button className="h-auto py-2.5" disabled={!!busy} onClick={read}><Check aria-hidden /> Mark as read{target.onward && <> and go on <ArrowRight aria-hidden /></>}</Button>
              ) : after && (
                <Button id="play-next" className="h-auto py-2.5" disabled={!!busy} onClick={() => next(after.to)}>
                  {after.result ? after.title : <>Next: {after.title}</>} <ArrowRight aria-hidden />
                </Button>
              )}
            <span id="play-end" tabIndex={-1} role="status" className="text-small text-muted outline-none">
              {v.kind === "page" && !readOnly && open && (!s.completed ? target.onward && <>Next: {target.onward.title}</> : !after && "You read this page.")}
              {v.kind === "knowledge_check" && !s.completed && `${Object.keys(s.responses).length} of ${v.questions?.length ?? 0} answered`}
            </span>
            {after && !waiting && <Also what="Optional:" units={target.also} />}
          </div>
          {!v.questions?.length && notices}
        </div>

        {target.preview && <div className="grid gap-5 lg:sticky lg:top-19">
          <ActivityOutline around={target.around} lock={waiting} />
          {target.report}
        </div>}
      </div>
      </Units.Provider>
    </>
  )
}

/** One audio or video file with its text alternative, captions and transcript. */
function Media({ m, n, courseId, files, lang, muted }: { m: AUMedia; n: number; courseId: number; files?: string; lang: string; muted: boolean }) {
  const id = `media-${n}`
  const track = m.captions ? <track kind="captions" src={m.captions} srcLang={lang.split("-")[0]} label="Captions" default /> : null
  return (
    <section className="panel min-w-0" aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`} className="section-title mb-2">{m.kind === "audio" ? "Listen" : "Watch"}</h2>
      <figure className="grid gap-2">
        {m.kind === "audio"
          ? <audio controls preload="metadata" muted={muted} src={m.file} aria-describedby={`${id}-alt`} className="w-full rounded-md">{track}</audio>
          : <video controls preload="metadata" muted={muted} src={m.file} aria-describedby={`${id}-alt`} className="w-full rounded-md border bg-art">{track}</video>}
        <figcaption id={`${id}-alt`} className="text-small text-muted">{m.alt}</figcaption>
      </figure>
      {m.transcript && (
        <details className="mt-3 rounded-md border bg-control px-3 py-2">
          <summary className="cursor-pointer text-small font-semibold">Transcript</summary>
          <div className="mt-2"><CourseMarkdown courseId={courseId} files={files} path={m.transcriptPath ?? ""} text={m.transcript} /></div>
        </details>
      )}
    </section>
  )
}

/** A knowledge check's or a quiz's questions: one group of choices each, with the quiz's actions and their status. */
function Questions({ v, picked, busy, locked, dirty, restored, practice, drill, retryPri, notices, onPick, onCheck, onSave, onSubmit, onAgain }: {
  v: AUView; picked: Record<string, string>; busy: string; locked: boolean; dirty: boolean; restored: boolean; practice: boolean; drill: PlayTarget["drill"]; retryPri: boolean
  notices: ReactNode; onPick: (q: string, c: string) => void; onCheck: (q: string, c: string) => void; onSave: () => void; onSubmit: () => void; onAgain: () => void
}) {
  const quiz = v.kind === "quiz"
  const result = v.saved.result
  const frozen = locked || (quiz && (!!result?.thisSession || v.saved.passed))
  const all = (v.questions ?? []).every((q) => picked[q.key]?.trim())
  const mark = pct(v.passMark ?? 1)
  return (
    <section className="panel min-w-0" aria-label="Questions">
      {restored && <Note tone="info" className="mb-3">Your answers that were not saved are back. Save or submit them.</Note>}
      <ol className="grid gap-4">
        {v.questions?.map((q, i) => (
          <Question key={q.key} q={q} n={i + 1} quiz={quiz} value={picked[q.key]} disabled={frozen}
            feedback={v.saved.feedback?.[q.key]?.response === picked[q.key] ? v.saved.feedback?.[q.key] : undefined}
            onPick={(c) => onPick(q.key, c)} onCheck={() => onCheck(q.key, picked[q.key])} />
        ))}
      </ol>
      <div className="mt-4 grid gap-3">
        {quiz && result && (
          <Note tone={practice ? "info" : result.passed ? "ok" : result.thisSession ? "bad" : "info"} role="status">
                          {practice ? (result.thisSession ? "Practice score:" : "Your last practice score was") : result.thisSession ? "You scored" : "Your last score was"} <b>{pct(result.score)}</b>
              {practice ? `; the quiz's pass mark is ${mark}.` : result.passed ? ": passed." : `: not passed; the quiz passes at ${mark}.`}
              {!result.passed && v.mode === "Normal" && v.open && (result.thisSession ? " Edit your answers and submit again." : " Change any answer and submit again.")}
              {!result.passed && <Also what="Practice first:" units={drill} />}
          </Note>
        )}
        {quiz && v.mode === "Normal" && v.open && (
          <div className="flex flex-wrap items-center gap-2">
            {result?.thisSession && !result.passed ? (
              <Button variant={retryPri ? "primary" : "normal"} disabled={locked} onClick={onAgain}><RotateCcw aria-hidden /> Edit and submit again</Button>
            ) : !v.saved.passed && !result?.thisSession && (
              <>
                <Button disabled={locked || !all} onClick={onSubmit}><Send aria-hidden /> Submit answers</Button>
                <Button variant="normal" disabled={locked} onClick={onSave}><Save aria-hidden /> Save for later</Button>
                <span role="status" className="text-small text-muted">
                  {busy === "state" ? "Saving..." : busy === "responses" ? "Submitting..." : dirty ? <span className="text-gold">Unsaved changes</span> : null}
                  {!busy && !all && <>{dirty ? " · " : ""}Answer every question to submit.</>}
                </span>
              </>
            )}
          </div>
        )}
        {notices}
      </div>
    </section>
  )
}

function Question({ q, n, quiz, value, disabled, feedback, onPick, onCheck }: {
  q: AUQuestion; n: number; quiz: boolean; value?: string; disabled: boolean; feedback?: { correct: boolean; feedback?: string }
  onPick: (c: string) => void; onCheck: () => void
}) {
  const name = `q-${q.key}`
  return (
    <li>
      <fieldset className="grid gap-2 rounded-md border bg-control p-3">
        <legend className="float-left px-1 text-body font-bold">
          <span className="mr-2 text-muted" aria-hidden="true">{n}</span>
          <span className="sr-only">Question {n}. </span>{q.prompt}
          {quiz && !!q.weight && q.weight > 1 && <span className="ml-2 text-small font-normal text-muted"> counts {q.weight}</span>}
        </legend>
        {q.kind === "fill_in" ? (
          <Input aria-label={`Answer to question ${n}`} className="font-mono" value={value ?? ""} disabled={disabled} maxLength={200} autoComplete="off" autoCapitalize="none" autoCorrect="off" spellCheck={false}
            onChange={(e) => onPick(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter" && !quiz && value?.trim()) onCheck() }} />
        ) : q.kind === "ordering" ? <Ordering q={q} n={n} value={value} disabled={disabled} onPick={onPick} /> : q.choices?.map((c) => (
          <label key={c.key} className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-ui hover:bg-hover has-[:checked]:bg-active">
            <input type="radio" name={name} value={c.key} checked={value === c.key} disabled={disabled} onChange={() => onPick(c.key)} />
            {c.text}
          </label>
        ))}
        {!quiz && (
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="normal" size="sm" disabled={disabled || !value?.trim()} onClick={onCheck}>Check answer<span className="sr-only"> to question {n}</span></Button>
          </div>
        )}
        {!quiz && feedback && (
          <Note tone={feedback.correct ? "ok" : "warn"} role="status">
            <b>{feedback.correct ? "Right." : "Not quite."}</b>{feedback.feedback && <> {feedback.feedback}</>}
          </Note>
        )}
      </fieldset>
    </li>
  )
}

/** The steps of an ordering question, each with buttons that move it. It has no answer until something moved, or the
 * person says that it is right as it stands. */
function Ordering({ q, n, value, disabled, onPick }: { q: AUQuestion; n: number; value?: string; disabled: boolean; onPick: (order: string) => void }) {
  const steps = q.choices ?? []
  const order = value ? value.split(",") : steps.map((c) => c.key)
  const [said, setSaid] = useState("")
  const list = useRef<HTMLOListElement>(null)
  const text = (key: string) => steps.find((c) => c.key === key)?.text ?? key
  const move = (from: number, to: number) => {
    const next = order.toSpliced(from, 1).toSpliced(to, 0, order[from])
    onPick(next.join(","))
    setSaid(`${text(order[from])} is now step ${to + 1} of ${order.length}.`)
    // The focus stays on the button that moved it, or on the other one at the end of the list.
    requestAnimationFrame(() => {
      const [up, down] = list.current?.children[to]?.querySelectorAll("button") ?? []
      ;((to < from ? up : down)?.disabled ? (to < from ? down : up) : to < from ? up : down)?.focus()
    })
  }
  return (
    <>
      <ol ref={list} className="grid gap-1.5" aria-label={`Steps of question ${n}, in your order`}>
        {order.map((key, i) => (
          <li key={key} className="flex items-center gap-2 rounded-md border border-line px-2 py-1.5 text-ui">
            <span className="w-5 flex-none text-center font-mono text-small text-accent" aria-hidden>{i + 1}</span>
            <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{text(key)}</span>
            <Button type="button" variant="plain" size="icon" aria-label={`Move ${text(key)} up`} disabled={disabled || i === 0} onClick={() => move(i, i - 1)}><ArrowUp aria-hidden /></Button>
            <Button type="button" variant="plain" size="icon" aria-label={`Move ${text(key)} down`} disabled={disabled || i === order.length - 1} onClick={() => move(i, i + 1)}><ArrowDown aria-hidden /></Button>
          </li>
        ))}
      </ol>
      <span className="sr-only" role="status">{said}</span>
      {!value && !disabled && <p className="flex flex-wrap items-center gap-2 text-small text-muted">Move the steps into the right order, or <Button type="button" variant="normal" size="sm" onClick={() => { onPick(order.join(",")); setSaid("Your answer is the order as it stands.") }}>Keep this order</Button></p>}
    </>
  )
}
