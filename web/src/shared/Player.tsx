import { useQueryClient } from "@tanstack/react-query"
import { ArrowDown, ArrowRight, ArrowUp, BookOpen, Check, Clock, Eye, FileText, FlaskConical, ListChecks, LogIn, RotateCcw, Save, Send, X } from "lucide-react"
import { lazy, type ReactNode, Suspense, useCallback, useEffect, useRef, useState } from "react"
import { Link, useLocation, useNavigate } from "react-router"
import { api, ApiError } from "@/api/client"
import type { AUMedia, AUQuestion, AUView } from "@/api/types"
import { Badge, Button, Input, Note } from "@/components/ui"
import { duration, plural } from "@/lib/course"
import { draftKey, dropDraft, keepDraft, readDraft, sameAnswers } from "@/lib/draft"
import { ActivityHead, ActivityNav, ActivityOutline, Around, Reading } from "./Activity"
import { CourseMarkdown } from "./CourseMarkdown"
import { ConfirmWindow } from "@/components/Window"
import { useMe } from "./me"

const Flashcards = lazy(() => import("./Flashcards"))
const Sheet = lazy(() => import("./Sheet"))

const PLAY_LINE = "One activity of a Course, played and recorded by Guildhall."

const KIND: Record<string, [string, string]> = {
  page: ["Page", "Read it, then mark it as read."],
  media: ["Page", "Watch or listen, and read along. Nothing to mark."],
  knowledge_check: ["Knowledge check", "Answer each question once to finish. You can change your answers: each shows its feedback, and nothing is scored."],
  flashcards: ["Flashcards", "Turn each card and say whether you knew it. Nothing is scored, and the cards come again on later days."],
  quiz: ["Quiz", "Answer every question, then submit. Your score is recorded."],
  range: ["Range Unit", "A Preview deploys no Range: a simulated grader stands in for its Checks."],
}

const pct = (n: number) => `${Math.round(n * 100)}%`

/** What finishing the unit takes, from its moveOn rule. */
function toFinish(v: AUView): string {
  switch (v.moveOn) {
    case "Completed": return v.kind === "page" ? "read it" : v.kind === "knowledge_check" ? "answer every question" : v.kind === "flashcards" ? "see every card once" : "complete it"
    case "Passed": return v.kind === "quiz" ? `score ${pct(v.passMark ?? 1)} or more` : "pass its Checks"
    case "CompletedAndPassed": return `submit it and score ${pct(v.passMark ?? 1)} or more`
    case "CompletedOrPassed": return "submit it, or pass"
    default: return v.questions || v.cards ? "nothing: it is practice" : v.media?.length ? "nothing: it is there to watch and read" : "nothing: it is there to read"
  }
}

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
  preview?: boolean
  /** what to do once this unit is done: the Course's next step, or its result once nothing is left */
  after?: { title: string; to: string; result?: boolean }
  /** set when the unit counts toward nothing in its Course: why, in words */
  practice?: string
  /** the way to report a problem with the unit; none in a Preview */
  report?: ReactNode
  /** read the Course again after an action, so its next step and standing follow */
  refresh?: () => void
}

/** The activity player, on a learner's Course or a staff Preview. */
export function Player({ review, target }: { review: boolean; target: PlayTarget }) {
  const navigate = useNavigate()
  const [view, setView] = useState<AUView>()
  const [base, setBase] = useState("")
  const [error, setError] = useState("")
  const [round, setRound] = useState(0)
  // Come back to after a sign-in: whoever signed in starts the activity themselves, never by the page opening.
  const restored = !!(useLocation().state as { restored?: boolean } | null)?.restored
  const [held, setHeld] = useState(restored)
  const begun = useRef(-1)
  const closed = useRef("") // the launch Close ended, so leaving the page does not close it again
  // While an action is on its way the trail's links wait, so nothing else opens under it; once the activity offers its
  // own Next, the trail leaves its Next out.
  const [lock, setLock] = useState(false)
  const [ahead, setAhead] = useState(false)
  const onState = useCallback((waiting: boolean, next: boolean) => { setLock(waiting); setAhead(next) }, [])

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
      <ActivityNav around={target.around} lock={lock} ahead={ahead} />
      {held ? (
        <div className="grid max-w-xl gap-3">
          <h1>Open this activity?</h1>
          <Note tone="info">You signed in and came back to this activity. Opening it starts it in the Course player, as you.</Note>
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => setHeld(false)}>Open the activity <ArrowRight aria-hidden /></Button>
            <Button asChild variant="plain"><Link to={back}>Back to {target.around.label}</Link></Button>
          </div>
        </div>
      ) : !view ? (
        <>
          <h1>{error ? "This activity did not open" : "Opening the activity"}</h1>
          <p className="mt-0.5 mb-4 text-muted">{PLAY_LINE}</p>
          {error ? (
            <div className="grid max-w-xl gap-3">
              <Note tone="bad" role="alert">{error}</Note>
              <div className="flex flex-wrap gap-2">
                <Button variant="normal" onClick={() => setRound((n) => n + 1)}><RotateCcw aria-hidden /> Open it again</Button>
                <Button asChild variant="plain"><Link to={back}>Back to the Course</Link></Button>
              </div>
            </div>
          ) : <p role="status" className="text-small text-muted">Starting it in the Course player...</p>}
        </>
      ) : (
        <Activity v={view} base={base} target={target} onView={setView} onAgain={() => setRound((n) => n + 1)}
          onState={onState}
          onClose={async (to) => {
            // A Close Guildhall did not take throws, and the page stays, for another Close.
            await api(`${base}/close`, {})
            closed.current = base
            // Back on the Course, focus goes to the step to take now (state back), not to the top of a long page.
            navigate(to ?? back, { state: { back: true } })
          }} />
      )}
    </>
  )
}

/** How a failed action left the activity: its reply lost (it may be recorded), signed out, or its launch closed here. */
type Trouble = "" | "unknown" | "signedOut" | "closed"

function Activity({ v, base, target, onView, onAgain, onState, onClose }: {
  v: AUView; base: string; target: PlayTarget; onView: (v: AUView) => void; onAgain: () => void
  /** waiting: an action is on its way, or a Submit is in doubt; next: the activity shows its own Next */
  onState: (waiting: boolean, next: boolean) => void; onClose: (to?: string) => Promise<void>
}) {
  const qc = useQueryClient()
  const me = useMe()
  const readOnly = v.kind === "page" && v.moveOn === "NotApplicable"
  const practice = target.practice
  // Uncounted work with no questions (a page, a video) is optional: nothing about it is scored, so never "Practice".
  const optional = !!practice && !v.questions?.length && !v.cards
  const [kind, line] = KIND[readOnly && v.media?.length ? "media" : v.kind] ?? [v.kind, ""]
  const [busy, setBusy] = useState("") // the action on its way: state, responses, complete, grade or close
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
  // the page. A control that goes away with its action (Mark as read, now or once the read behind it lands) hands focus
  // to Next, or to Close until a Next arrives with the Course's read, which then takes it.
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
    const close = document.getElementById("play-close") as HTMLButtonElement | null
    if (at === from && from.isConnected) return // still there: wait for it to go
    // Focus lost with the control (or with a Next the Course's read replaced) lands on Next, else Close; Close gives way
    // to a Next that arrives. Focus the learner moved anywhere else ends the handoff.
    if (at === null || at === document.body || at === from) (next ?? (close && !close.disabled ? close : null))?.focus()
    else if (at === close && next) next.focus()
    else if (at !== next && at !== close) handoff.current = null
  })

  // Close and Next leave the activity: with unsaved answers they ask first (Save, Discard, or Stay).
  const [leaving, setLeaving] = useState<string | null>(null)
  const close = async (to?: string, force = false) => {
    // A Submit in doubt is settled first: leaving would save over it, or drop answers it may hold.
    if (trouble === "unknown") return
    if (dirty && !force) { setLeaving(to ?? ""); return }
    setLeaving(null)
    setBusy("close")
    setError("")
    try {
      await onClose(to)
    } catch (e) {
      setError(`Closing did not reach the Course player: ${(e as Error).message} ${dirty ? "Your unsaved answers stay in this browser." : "Your work so far is kept."} Close again to retry, or leave the page: opening this activity again ends this one.`)
      setBusy("")
    }
  }
  const saveAndLeave = async () => {
    const to = leaving || undefined
    setLeaving(null)
    if (await act("state", { responses: picked })) await close(to, true)
  }
  const discardAndLeave = async () => {
    const to = leaving || undefined
    if (key) dropDraft(key)
    await close(to, true)
  }

  // Whether the unit's rule is met, apart from its completion and result: a failed quiz can still be completed.
  // A quiz opened again after a failed Submit is an attempt in progress, not a failure.
  const fresh = quiz && !!result && !result.thisSession && !result.passed && open
  // A Submit in doubt: nothing shown about the result can be trusted until it is checked.
  const unknown = trouble === "unknown"
  const status = unknown ? "Checking submission" : readOnly || practice ? "" : s.satisfied ? "Finished" : fresh ? "In progress" : "Not finished"
  const known = (x: string) => (unknown ? "checking..." : x)
  const other = target.path(!review)
  const preview = !!target.preview
  // Done here: what comes next is the one obvious step.
  const finished = open && v.kind !== "range" && (readOnly || s.satisfied || (!!practice && (s.completed || !!result)))
  const after = finished && !unknown ? target.after : undefined
  const waiting = !!busy || unknown
  useEffect(() => onState(waiting, !!after), [waiting, after, onState])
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
  return (
    <>
      <ActivityHead title={v.title} line={review ? `Review: ${preview ? "the Preview's" : "your"} saved work, to read. Nothing you do here is recorded.` : practice && quiz ? "Practice: answer every question and submit to see your score." : line}>
        <li><Badge tone="info">{kind}</Badge></li>
        {practice && <li><Badge tone="dim">{optional ? "Optional" : "Practice"}</Badge></li>}
        {preview && <li><Badge tone="warn"><FlaskConical aria-hidden />Preview</Badge></li>}
        {review && <li><Badge tone="warn">Review</Badge></li>}
        {!!v.questions?.length && <li className="inline-flex items-center gap-1"><ListChecks className="size-3.5" aria-hidden />{plural(v.questions.length, "question")}</li>}
        {quiz && <li>pass at {pct(v.passMark ?? 1)}</li>}
        {!!v.media?.length && <li className="inline-flex items-center gap-1"><FileText className="size-3.5" aria-hidden />{plural(v.media.length, "media file")}</li>}
        {!!v.minutes && <li className="inline-flex items-center gap-1"><Clock className="size-3.5" aria-hidden />about {duration(v.minutes)}</li>}
        {status && <li><Badge tone={unknown ? "warn" : s.satisfied ? "ok" : fresh ? "info" : "dim"}>{s.satisfied && !unknown ? <Check aria-hidden /> : null}{status}</Badge></li>}
        {(quiz || v.kind === "range") && result && !practice && !fresh && !unknown && <li><Badge tone={result.passed ? "ok" : "bad"}>{result.simulated && "Simulated: "}{result.passed ? "Passed" : "Failed"}</Badge></li>}
      </ActivityHead>
      {preview && !review && <Note tone="info" className="mb-4.5">A staff Preview of a draft: nothing here is kept or is anyone's record, and it ends when the draft changes.</Note>}
      {/* Practice speaks of a score only where there are questions; anything else is optional, there to read or watch. */}
      {practice && !review && <Note tone="info" className="mb-4.5">{optional ? `Optional: nothing to mark or score. ${practice}` : `Practice: ${v.cards ? "nothing is scored" : "what you score here is feedback for you"}. ${practice}`}</Note>}
      {!v.open && !review && (
        <Note tone="warn" role={trouble === "closed" ? "alert" : undefined} className="mb-4.5">
          <p>This activity is closed here{trouble === "closed" ? ": it was opened again, in another tab or window, or closed" : ""}, so this page records nothing more.{quiz && dirty ? " Your unsaved answers stay in this browser." : ""}</p>
          <Button variant="normal" size="sm" className="mt-1.5" onClick={onAgain}><RotateCcw aria-hidden /> Open it here again</Button>
        </Note>
      )}

      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(320px,0.42fr)]">
        <div className="grid min-w-0 gap-5">
          {v.sheet && <Suspense><Sheet course={target.course} edition={target.edition} title={v.title} courseId={v.courseId} files={target.files} path={v.page ?? ""} text={v.text ?? ""} /></Suspense>}
          {v.cards && <Suspense><Flashcards cards={v.cards} review={review} calm={!!after} disabled={!!busy || !v.open} onSay={(k, knew) => act("responses", { responses: { [k]: knew ? "knew" : "missed" } })} /></Suspense>}
          {v.text && <Reading heading={v.kind === "range" ? "Instructions" : "Read"} title={v.title} courseId={v.courseId} files={target.files} path={v.page ?? ""} text={v.text} />}
          {v.media?.map((m, i) => <Media key={m.file} m={m} n={i + 1} courseId={v.courseId} files={target.files} lang={v.preferences.language} muted={v.preferences.audio === "off"} />)}
          {!!v.questions?.length && (
            <Questions v={v} picked={picked} busy={busy} locked={!!busy || review || !v.open || trouble === "unknown"} dirty={dirty} restored={restored}
              practice={!!practice} retryPri={!finished} notices={notices}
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
        </div>

        <div className="grid gap-5 lg:sticky lg:top-19">
        <aside className="panel grid gap-3" aria-labelledby="progress-title">
          <h2 id="progress-title" className="section-title">{preview ? "Preview progress" : "Your progress"}</h2>
          <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 text-small [&>dd]:text-right [&>dt]:text-muted">
            {practice
              ? <><dt>Counts toward</dt><dd className="!font-sans">{optional ? "nothing: it is optional" : "nothing: it is practice"}</dd></>
              : <><dt>To finish</dt><dd className="!font-sans">{toFinish(v)}</dd></>}
            {!readOnly && !practice && <><dt>Rule met</dt><dd>{known(s.satisfied ? "yes" : "not yet")}</dd></>}
            {v.kind !== "range" && !readOnly && <><dt>Completed</dt><dd>{known(s.completed ? "yes" : "no")}</dd></>}
            {quiz && <><dt>Last submission</dt><dd>{known(result ? (`${pct(result.score)}, ${result.passed ? "passed" : `below ${pct(v.passMark ?? 1)}`}`) : s.passed ? "passed" : "-")}</dd></>}
            {v.kind === "knowledge_check" && <><dt>Answered</dt><dd>{Object.keys(s.responses).length} of {v.questions?.length ?? 0}</dd></>}
          </dl>
          {!review && <p className="text-small text-muted">{preview
            ? "Guildhall checks the answers as it would a learner's and keeps nothing. Close the activity to go back to the Preview."
            : HINT[readOnly ? "media" : v.kind] ?? HINT.page}</p>}
          {v.kind === "page" && !readOnly && open && (
            s.completed
              ? <Note tone="ok" role="status">You marked this page as read.</Note>
              : <Button disabled={!!busy} onClick={() => act("complete")}><BookOpen aria-hidden /> Mark as read</Button>
          )}
          {!v.questions?.length && notices}
          {after && (
            <Button id="play-next" className="h-auto py-2.5" disabled={!!busy} onClick={() => close(after.to)}>
              {after.result ? after.title : <>Next: {after.title}</>} <ArrowRight aria-hidden />
            </Button>
          )}
          <div className="flex flex-wrap gap-2">
            <Button id="play-close" variant="normal" disabled={waiting} onClick={() => close()}><X aria-hidden /> Close and go back</Button>
            {waiting
              // While an action is pending, leaving for the other mode would close this launch under it.
              ? <Button variant="plain" disabled>{review ? <><RotateCcw aria-hidden /> Open normally</> : <><Eye aria-hidden /> Review</>}</Button>
              : <Button asChild variant="plain"><Link to={other}>{review ? <><RotateCcw aria-hidden /> Open normally</> : <><Eye aria-hidden /> Review</>}</Link></Button>}
          </div>
        </aside>
        <ActivityOutline around={target.around} lock={waiting} />
        {target.report}
        </div>
      </div>
      {leaving !== null && (
        <ConfirmWindow title="Leave with unsaved answers?" action={busy === "state" ? "Saving..." : "Save and leave"} tone="primary" cancel="Stay" busy={!!busy} safeFirst
          onConfirm={saveAndLeave} onCancel={() => setLeaving(null)}
          extra={<div className="mt-3"><Button variant="plain" size="sm" disabled={!!busy} onClick={discardAndLeave}>Leave without saving</Button></div>}>
          <p>Some of your answers are not saved. Save them for later, or leave without them.</p>
        </ConfirmWindow>
      )}
    </>
  )
}

/** What the progress panel says Guildhall does with this kind of activity. */
const HINT: Record<string, string> = {
  page: "Guildhall records that you read it in your Course record. Close it when you are done; you can come back to it.",
  media: "Nothing to mark: watch or listen, read along, then go on. You can come back to it.",
  knowledge_check: "Guildhall checks each answer and records it in your Course record. You can come back to it.",
  flashcards: "Guildhall keeps which cards you knew, to plan when each comes again. Open this on a later day for those that are due.",
  quiz: "Guildhall checks your answers and records them in your Course record. Save for later keeps them until you come back.",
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
function Questions({ v, picked, busy, locked, dirty, restored, practice, retryPri, notices, onPick, onCheck, onSave, onSubmit, onAgain }: {
  v: AUView; picked: Record<string, string>; busy: string; locked: boolean; dirty: boolean; restored: boolean; practice: boolean; retryPri: boolean
  notices: ReactNode; onPick: (q: string, c: string) => void; onCheck: (q: string, c: string) => void; onSave: () => void; onSubmit: () => void; onAgain: () => void
}) {
  const quiz = v.kind === "quiz"
  const result = v.saved.result
  const frozen = locked || (quiz && (!!result?.thisSession || v.saved.passed))
  const all = (v.questions ?? []).every((q) => picked[q.key]?.trim())
  const mark = pct(v.passMark ?? 1)
  return (
    <section className="panel min-w-0" aria-labelledby="questions-title">
      <h2 id="questions-title" className="section-title mb-3">Questions</h2>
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
          <span className="mr-2 text-muted">{n}</span>{q.prompt}
          {quiz && !!q.weight && q.weight > 1 && <span className="ml-2 text-small font-normal text-muted">counts {q.weight}</span>}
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
