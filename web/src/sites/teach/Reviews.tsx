import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { CalendarDays, Clock, Send } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { Link, useNavigate, useParams } from "react-router"
import { api } from "@/api/client"
import type { ExamReview, Review } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, nameOf, Note, PageHeader } from "@/components/ui"
import { plural } from "@/lib/course"
import { days, minute } from "@/lib/format"
import { Attempts } from "@/shared/Attempts"
import { ConfirmWindow } from "@/components/Window"
import { useLive } from "@/shared/live"

export const REVIEWS_LINE = "Finished Exams wait here for your sign-off, the oldest first."

const keyOf = (r: Pick<Review, "assignmentId" | "personId">) => `${r.assignmentId}-${r.personId}`

/** Why the sign-off waits while an Attempt is still grading, as the server refuses it. */
export const GRADING = "Guildhall is still grading an Attempt of this Exam: sign it off once every Attempt is graded."

/** grading: an Attempt of the sitting has no grade yet. */
const grading = (rv: ExamReview) => rv.units.some((u) => u.attempts.some((a) => !a.gradedAt))

/** How a sitting came to be ready for review, in words. */
export function readyWhy(r: Pick<Review, "why" | "endedBy">) {
  return r.why === "submits" ? "Every Submit used" : r.why === "ended" ? `Ended by ${r.endedBy ? nameOf(r.endedBy) : "an Instructor"}` : "Its close day passed"
}

/** Reviews: the Exams ready for an Instructor's sign-off, oldest first, and the one picked with its evidence. */
export function Reviews() {
  const { assignment, person } = useParams()
  const navigate = useNavigate()
  const list = useQuery({ queryKey: ["reviews"], queryFn: () => api<Review[]>("/api/reviews") })
  const shown = list.data ?? []
  const picked = shown.find((r) => keyOf(r) === `${assignment}-${person}`) ?? shown[0]
  // Picked from the queue, the review takes focus, so on a phone it is in view below a long queue.
  const [chosen, setChosen] = useState(false)
  // What the last sign-off did, said before the next sitting takes its place.
  const [said, setSaid] = useState("")
  const queue = useRef<HTMLUListElement>(null)
  const backToQueue = () => queue.current?.querySelector<HTMLElement>("[aria-current=true]")?.focus()
  return (
    <>
      <PageHeader title="Reviews" line={REVIEWS_LINE} />
      <div role="status">{said && <Note tone="ok" className="mb-4">{said}</Note>}</div>
      {list.isError && (
        <Note tone="bad" role="alert" className="mb-4">
          The Exams waiting for review could not be loaded: {list.error.message}{" "}
          <Button variant="normal" size="sm" className="mt-1.5" onClick={() => list.refetch()}>Retry</Button>
        </Note>
      )}
      {list.isPending && <p className="text-small text-muted" role="status">Loading the Exams waiting for review...</p>}
      {!list.isSuccess ? null : shown.length === 0 ? (
        <EmptyState art="/art/empty-search.png" title="Nothing to review"
          action={<Button asChild variant="normal" size="sm"><Link to="/teach/assignments">Open Assignments</Link></Button>}>
          An Exam shows here once a person has used every Submit, an Instructor ends it, or its close day passes.
        </EmptyState>
      ) : (
        <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(280px,0.34fr)_minmax(0,1fr)]">
          <section className="panel p-2.5 lg:sticky lg:top-19" aria-labelledby="queue-title">
            <h2 id="queue-title" className="section-title mx-1 mt-1 mb-2.5">Waiting ({shown.length})</h2>
            <ul ref={queue} className="grid max-h-[40dvh] gap-1.5 overflow-y-auto p-0.5 lg:max-h-[calc(100dvh-240px)]" aria-label="Exams waiting for review">
              {shown.map((r) => (
                <li key={keyOf(r)}>
                  <button type="button" aria-current={r === picked ? "true" : undefined} onClick={() => { setChosen(true); setSaid(""); navigate(`/teach/reviews/${r.assignmentId}/${r.personId}`) }}
                    className={`way w-full flex-nowrap gap-2.5 p-2.5 text-left ${r === picked ? "main" : "hover:border-border"}`}>
                    <Avatar email={r.email} avatar={r.avatar} size={30} />
                    <span className="min-w-0 flex-1">
                      <b className="block truncate">{nameOf(r.email)}</b>
                      <span className="block truncate text-small text-muted">{r.title}</span>
                      <span className="block text-small text-muted">{minute(r.readyAt)}</span>
                      {r.couldRead && <Badge tone="warn">Could read the answers</Badge>}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </section>
          {picked && <ReviewDetail key={keyOf(picked)} r={picked} focus={chosen} onBack={backToQueue}
            onDone={(s) => { setSaid(s); setChosen(false); navigate("/teach/reviews") }} />}
        </div>
      )}
    </>
  )
}

/** One sitting's evidence, every Range Unit's Attempts with each Check's result, and the sign-off. */
function ReviewDetail({ r, focus, onBack, onDone }: { r: Review; focus: boolean; onBack: () => void; onDone: (said: string) => void }) {
  const qc = useQueryClient()
  // Until every Attempt is graded the sign-off waits, and the review asks again for the grades.
  const q = useLive<ExamReview>(["review", r.assignmentId, r.personId], `/api/reviews/${r.assignmentId}/${r.personId}`)
  const [result, setResult] = useState<"passed" | "failed" | "">("")
  const [note, setNote] = useState("")
  const [asking, setAsking] = useState(false)
  const sign = useMutation({
    mutationFn: () => api(`/api/reviews/${r.assignmentId}/${r.personId}`, { result, note }),
    onSuccess: () => {
      setAsking(false)
      qc.invalidateQueries({ queryKey: ["reviews"] })
      qc.invalidateQueries({ queryKey: ["status"] }) // the menu counts what waits
      qc.invalidateQueries({ queryKey: ["assignments"] })
      onDone(`Signed off ${nameOf(r.email)}'s Exam as ${result}.`)
    },
  })
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => { if (focus) heading.current?.focus() }, [focus])
  const name = nameOf(r.email)
  const units = q.data?.units ?? []
  // The server refuses a pass while a Range Unit has no Attempt to judge it by.
  const missing = units.filter((u) => u.attempts.length === 0).map((u) => u.title)
  const wait = q.isError ? "The Attempts did not load: Retry them above." : !q.data ? "Loading the Attempts..." : grading(q.data) ? GRADING : !result ? "Pick passed or failed first." : ""
  return (
    <div className="grid min-w-0 gap-4.5">
      <section className="panel grid gap-2.5" aria-label={`Review of ${name}`}>
        <div className="flex flex-wrap items-center gap-3">
          <Avatar email={r.email} avatar={r.avatar} size={42} />
          <span className="min-w-0 flex-1">
            <b className="block text-lead">{name}</b>
            <span className="block text-small text-muted [overflow-wrap:anywhere]">{r.email}</span>
          </span>
          <Badge tone="warn">Waiting for review</Badge>
          <Button variant="normal" size="sm" className="lg:hidden" onClick={onBack}>Back to the queue</Button>
        </div>
        <h2 ref={heading} tabIndex={-1} className="text-lead font-bold"><Link to={`/courses/${r.course}`} className="hover:text-accent">{r.title}</Link></h2>
        <ul className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-small text-muted" aria-label="About this sitting">
          <li className="inline-flex items-center gap-1"><CalendarDays className="size-3.5" aria-hidden />{days(r)}</li>
          <li className="inline-flex items-center gap-1"><Clock className="size-3.5" aria-hidden />ready {minute(r.readyAt)}: {readyWhy(r)}</li>
          <li className="inline-flex items-center gap-1"><Send className="size-3.5" aria-hidden />{r.submits} of {plural(r.submitsAllowed, "Submit")} used</li>
        </ul>
      </section>

      <section aria-labelledby="attempts-title">
        <h2 id="attempts-title" className="section-title mb-2.5">Attempts</h2>
        {q.isError && (
          <Note tone="bad" role="alert">
            The Attempts could not be loaded: {q.error.message}{" "}
            <Button variant="normal" size="sm" className="mt-1.5" onClick={() => q.refetch()}>Retry</Button>
          </Note>
        )}
        <div className="grid gap-3.5">
          {units.map((u) => (
            <section key={u.key} className="panel" aria-label={`Attempts at ${u.title}`}>
              <h3 className="mb-2 flex flex-wrap items-center gap-2 text-body font-bold">
                {u.title}
                <span className="text-small font-normal text-muted">{plural(u.attempts.length, "Attempt")}</span>
              </h3>
              {u.attempts.length === 0
                ? <p className="text-small text-muted">No Submit: nothing was graded for this Range Unit.</p>
                : <Attempts list={u.attempts} />}
            </section>
          ))}
        </div>
      </section>

      <section className="panel grid gap-3" aria-labelledby="signoff-title">
        <h2 id="signoff-title" className="section-title">Sign off</h2>
        {/* It informs and stops nothing: the pass is still the Instructor's to judge. */}
        {q.data?.couldRead && <Note tone="warn">{name} {q.data.couldRead}. Judge the pass with that in mind.</Note>}
        {q.data?.whyNot ? <Note tone="info">{q.data.whyNot[0].toUpperCase() + q.data.whyNot.slice(1)}.</Note> : <>
        <p className="text-small text-muted">
          Passed writes the Course pass and each Range Unit's XP; either way each Range Unit is recorded with your decision. A sign-off is final: for a retake, make a new Assignment.
        </p>
        <div role="group" aria-label="Result" className="flex flex-wrap gap-1.5">
          <button type="button" className="chip" disabled={!q.data || missing.length > 0} aria-describedby={q.data && missing.length ? "pass-missing" : undefined}
            aria-pressed={result === "passed"} onClick={() => setResult("passed")}>Passed</button>
          <button type="button" className="chip" disabled={!q.data} aria-pressed={result === "failed"} onClick={() => setResult("failed")}>Failed</button>
          {q.data && missing.length > 0 && (
            <span id="pass-missing" className="self-center text-small text-muted">
              Passed needs an Attempt at every Range Unit: {missing.join(", ")} {missing.length === 1 ? "has" : "have"} none.
            </span>
          )}
        </div>
        <label htmlFor="review-note" className="text-small font-semibold">Note for {name} <span className="font-normal text-muted">(optional)</span></label>
        <textarea id="review-note" rows={3} maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)}
          className="input"
          placeholder="What they did well, and what to work on." />
        <div className="flex flex-wrap items-center gap-3">
          <Button disabled={wait !== ""} aria-describedby={wait ? "signoff-wait" : undefined} onClick={() => setAsking(true)}>{result ? `Sign off as ${result}` : "Sign off"}</Button>
          {wait && <span id="signoff-wait" className="text-small text-muted">{wait}</span>}
        </div>
        </>}
      </section>

      {asking && (
        <ConfirmWindow title={`Sign off ${name}'s Exam as ${result}?`} action={sign.isPending ? "Signing off..." : `Sign off as ${result}`} tone="primary"
          busy={sign.isPending} onConfirm={() => sign.mutate()} onCancel={() => { setAsking(false); sign.reset() }}>
          <p>{name} sees {result} {note.trim() ? "and your note" : "with no note"}{result === "passed" ? ", and earns the Course pass and its XP" : ""}. A sign-off cannot be changed.</p>
          {sign.isError && <p role="alert" className="mt-2 text-danger">{sign.error.message}</p>}
        </ConfirmWindow>
      )}
    </div>
  )
}
