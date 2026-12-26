import { useMutation } from "@tanstack/react-query"
import { useCallback, useEffect, useId, useRef, useState } from "react"
import { useSearchParams } from "react-router"
import { assessmentEdits } from "@/lib/unsaved"
import { api, ApiError } from "@/api/client"
import type { Assignment, CampaignPortfolio, CampaignRubric, MarkingRequest } from "@/api/types"
import { Badge, Button, Input, Label, Loading, Note, ReadError } from "@/components/ui"
import { ConfirmWindow, Window } from "@/components/Window"
import { assessmentAccessLost, AssessmentText, SubmittedReport, CampaignGrade, CampaignRubricView, useAssessmentDraft, useCampaignPortfolio } from "@/shared/CampaignAssessment"

type RecordValue = Record<string, unknown>
const object = (value: unknown): value is RecordValue => !!value && typeof value === "object" && !Array.isArray(value)
const only = (value: RecordValue, keys: string[]) => Object.keys(value).every((key) => keys.includes(key))

function readRubric(text: string): CampaignRubric {
  const rubric: unknown = JSON.parse(text)
  if (!object(rubric) || !only(rubric, ["instructions", "passMark", "sections", "gates"]) ||
    typeof rubric.instructions !== "string" || !Number.isInteger(rubric.passMark) ||
    (rubric.gates != null && (!Array.isArray(rubric.gates) || !rubric.gates.every((gate) => typeof gate === "string"))) ||
    !Array.isArray(rubric.sections) || rubric.sections.length === 0 || !rubric.sections.every((section: unknown) =>
      object(section) && only(section, ["title", "weight", "minimum", "criteria"]) &&
      typeof section.title === "string" && Number.isInteger(section.weight) && Number.isInteger(section.minimum) &&
      Array.isArray(section.criteria) && section.criteria.length > 0 && section.criteria.every((criterion: unknown) =>
        object(criterion) && only(criterion, ["key", "title", "guide", "max", "source", "course", "unit", "required"]) &&
        typeof criterion.key === "string" && typeof criterion.title === "string" && typeof criterion.guide === "string" &&
        typeof criterion.max === "number" && Number.isInteger(criterion.max) && criterion.max > 0 &&
        (criterion.source === "manual" || criterion.source === "quiz" || criterion.source === "range") &&
        (criterion.course === undefined || typeof criterion.course === "string") &&
        (criterion.unit === undefined || typeof criterion.unit === "string") &&
        (criterion.required === undefined || typeof criterion.required === "boolean")))) {
    throw new Error("Choose a Campaign rubric JSON file with sections, criteria and verification checks.")
  }
  return { ...rubric, gates: rubric.gates ?? [] } as unknown as CampaignRubric
}

export function TeachCampaignAssessment({ assignment, locked }: { assignment: Assignment; locked: boolean }) {
  const [params, setParams] = useSearchParams()
  const person = params.get("portfolio") ?? ""
  const jump = useRef(!!person)
  const [next, setNext] = useState<string>()
  const [guard, setGuard] = useState({ dirty: false, busy: false })
  const heading = useId()
  const picker = useId()
  const route = `/api/assignments/${assignment.id}`
  const rubric = useCampaignPortfolio(`${route}/rubric`)
  const member = assignment.people.find((p) => String(p.id) === person)
  const rubricData = assessmentAccessLost(rubric.error) ? undefined : rubric.data
  // Wait for the submission to take up space. Focusing the short loading state
  // can anchor the viewport at the bottom of a long rubric when it arrives.
  const opened = useCallback((element: HTMLElement | null) => {
    if (!element || !jump.current) return
    jump.current = false
    const title = document.getElementById(heading)
    title?.focus({ preventScroll: true })
    title?.scrollIntoView({ block: "start" })
  }, [heading])
  const choose = (value: string) => {
    jump.current = false
    const updated = new URLSearchParams(params)
    if (value) updated.set("portfolio", value)
    else updated.delete("portfolio")
    setParams(updated, { replace: true, preventScrollReset: true })
    setGuard({ dirty: false, busy: false })
    setNext(undefined)
  }

  if (rubric.error instanceof ApiError && rubric.error.status === 403) return null
  return <section className="mt-5 grid min-w-0 gap-3" aria-labelledby={heading}>
    <h2 id={heading} tabIndex={-1} className="section-title scroll-mt-24">Campaign assessment</h2>
    {rubric.isError && <ReadError what="The Campaign rubric" error={rubric.error} retrying={rubric.isFetching} stale={!!rubricData} onRetry={() => rubric.refetch()} />}
    {rubric.isPending && <Loading what="the Campaign rubric" />}
    {rubricData?.rubric ? <>
      <details className="panel min-w-0">
        <summary className="cursor-pointer font-semibold">Campaign rubric</summary>
        <div className="mt-3"><CampaignRubricView rubric={rubricData.rubric} /></div>
      </details>
      {assignment.people.length > 0 && <div className="grid max-w-md gap-1">
        <Label htmlFor={picker}>Learner</Label>
        <select id={picker} className="input" value={member ? person : ""} disabled={locked || guard.busy} onChange={(event) => {
          const value = event.currentTarget.value
          if (value === person) return
          if (guard.dirty) setNext(value)
          else choose(value)
        }}>
          <option value="">Choose a learner from the roster</option>
          {assignment.people.map((p) => <option value={p.id} key={p.id}>{p.email}</option>)}
        </select>
      </div>}
      {member && <LearnerMark key={member.id} path={`${route}/portfolios/${member.id}`} email={member.email} rubric={rubricData.rubric}
        locked={locked || rubric.isError} onGuard={setGuard} opened={opened} />}
      {person && !member && <Note tone="warn">This learner is no longer on the Campaign roster.</Note>}
      {next !== undefined && <ConfirmWindow title="Discard unsaved marks?" action="Discard and switch" cancel="Keep marking" safeFirst
        onCancel={() => setNext(undefined)} onConfirm={() => { assessmentEdits.delete(`${route}/portfolios/${person}`); choose(next) }}>
        Switching learners will discard the scores, verification checks and feedback you have edited since the last save.
      </ConfirmWindow>}
    </> : rubricData && <RubricImport path={`${route}/rubric`} locked={locked || rubric.isError} onAttached={rubric.refetch} />}
  </section>
}

function RubricImport({ path, locked, onAttached }: { path: string; locked: boolean; onAttached: () => Promise<unknown> }) {
  const id = useId()
  const [file, setFile] = useState<File>()
  const [preview, setPreview] = useState<CampaignRubric>()
  const [reading, setReading] = useState(false)
  const [error, setError] = useState("")
  const attach = useMutation({
    gcTime: 0,
    networkMode: "always",
    mutationFn: (rubric: CampaignRubric) => api<void>(path, rubric),
    onSuccess: async () => {
      setPreview(undefined)
      setFile(undefined)
      await onAttached()
    },
  })

  async function review() {
    if (!file) return
    setReading(true)
    setError("")
    try {
      setPreview(readRubric(await file.text()))
    } catch (error) {
      setError(error instanceof SyntaxError ? "This file does not contain valid JSON." : error instanceof Error ? error.message : "Could not read this file.")
    } finally {
      setReading(false)
    }
  }

  return <div className="panel grid gap-3">
    <p className="text-small text-muted">Attach the assessment rubric once for this Campaign. Everyone assigned to the Campaign can read it. Include only learner-facing instructions, criteria and verification checks.</p>
    <div className="grid max-w-md gap-1">
      <Label htmlFor={id}>Rubric JSON file</Label>
      <Input type="file" accept=".json,application/json" id={id} disabled={locked || reading || attach.isPending}
        onChange={(event) => { setFile(event.target.files?.[0]); setError(""); attach.reset() }} />
    </div>
    {error && <Note tone="bad" role="alert">{error}</Note>}
    <div><Button type="button" disabled={!file || reading || locked || attach.isPending} onClick={review}>Review rubric</Button></div>
    {preview && <Window title="Review Campaign rubric" big busy={attach.isPending} onClose={() => { setPreview(undefined); attach.reset() }}>
      <p className="mb-3 text-small text-muted">Review what the Class will see. Once attached, the rubric cannot be replaced on this Campaign.</p>
      <CampaignRubricView rubric={preview} />
      {attach.isError && <Note tone="bad" role="alert" className="mt-3">{attach.error.message}</Note>}
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        <Button type="button" variant="plain" disabled={attach.isPending} onClick={() => { setPreview(undefined); attach.reset() }}>Cancel</Button>
        <Button type="button" disabled={locked || attach.isPending} onClick={() => attach.mutate(preview)}>Attach rubric</Button>
      </div>
    </Window>}
  </div>
}

type MarkDraft = { revision: number; scores: Record<string, string>; gates: boolean[]; feedback: string }

function markingValues(portfolio: CampaignPortfolio, rubric: CampaignRubric): MarkDraft {
  const scores = Object.fromEntries(rubric.sections.flatMap((section) => section.criteria.flatMap(({ key, source }) => {
    const marks = portfolio.mark?.marks
    const score = marks && Object.hasOwn(marks, key) ? marks[key] : undefined
    return source === "manual" && score !== undefined ? [[key, String(score)]] : []
  })))
  return {
    revision: portfolio.revision,
    scores,
    gates: (rubric.gates ?? []).map((_, index) => portfolio.mark?.gates?.[index] ?? false),
    feedback: portfolio.mark?.feedback ?? "",
  }
}

function LearnerMark({ path, email, rubric, locked, onGuard, opened }: {
  opened: (element: HTMLElement | null) => void
  path: string; email: string; rubric: CampaignRubric; locked: boolean
  onGuard: (guard: { dirty: boolean; busy: boolean }) => void
}) {
  const query = useCampaignPortfolio(path)
  const portfolio = assessmentAccessLost(query.error) ? undefined : query.data
  const [draft, setDraft] = useAssessmentDraft<MarkDraft>(path, query.error)
  const [confirm, setConfirm] = useState<"release" | "return" | "discard" | "share">()
  const [notice, setNotice] = useState("")
  const id = useId()
  const save = useMutation({
    gcTime: 0,
    networkMode: "always",
    mutationFn: (request: MarkingRequest) => api<void>(path, request),
    onSuccess: async (_, request) => {
      setConfirm(undefined)
      setDraft(undefined)
      setNotice(request.shareFeedback ? "Feedback shared." : request.release ? "Grade released." : portfolio?.mark?.released ? "Grade returned to draft." : "Draft saved.")
      await query.refetch()
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409) void query.refetch()
    },
  })
  useEffect(() => {
    onGuard({ dirty: !!draft, busy: save.isPending })
    return () => onGuard({ dirty: false, busy: false })
  }, [draft, save.isPending, onGuard])

  const failure = query.isError && <ReadError what="The learner’s portfolio" error={query.error} retrying={query.isFetching} stale={!!portfolio} onRetry={() => query.refetch()} />
  if (!portfolio) return query.isPending ? <Loading what="the learner’s portfolio" /> : failure

  const mark = portfolio.mark
  const released = !!mark?.released
  const values = draft ?? markingValues(portfolio, rubric)
  const conflict = !!draft && (portfolio.revision !== draft.revision || released || (save.error instanceof ApiError && save.error.code === "moved"))
  const blocked = locked || query.isError || query.isFetching || save.isPending || conflict
  const hasText = !!portfolio.text.trim()
  const liveScores = new Map<string, number>(Object.entries(mark?.marks ?? {}))
  const manualMarks: MarkingRequest["marks"] = Object.create(null)
  const invalid = new Set<string>()
  for (const { key, max, source } of rubric.sections.flatMap((section) => section.criteria)) {
    if (source !== "manual") continue
    liveScores.delete(key)
    const raw = Object.hasOwn(values.scores, key) ? values.scores[key] : ""
    if (raw === "") continue
    const score = Number(raw)
    if (!Number.isFinite(score) || score < 0 || score > max || !Number.isInteger(score * 4)) {
      invalid.add(key)
    } else {
      manualMarks[key] = score
      liveScores.set(key, score)
    }
  }
  const feedbackLength = [...values.feedback].length
  const feedbackTooLong = feedbackLength > 4000
  const valid = invalid.size === 0 && !feedbackTooLong
  const incomplete = rubric.sections.some((section) => section.criteria.some(({ key }) => !liveScores.has(key)))
  const write = (release: boolean, shareFeedback = false) => {
    if (blocked || !valid || (release && (!hasText || released))) return
    save.mutate({ revision: values.revision, marks: manualMarks, gates: values.gates, feedback: values.feedback, release, shareFeedback })
  }

  return <section ref={opened} className="grid min-w-0 gap-3 [overflow-wrap:anywhere]" aria-labelledby={id}>
    <div className="flex flex-wrap items-center gap-2">
      <h3 id={id} className="text-lead">Assessment for {email}</h3>
      <Badge tone={released ? "ok" : "dim"}>{released ? "Released" : hasText ? "Submitted" : "Awaiting submission"}</Badge>
    </div>
    {failure}
    <section className="panel min-w-0" aria-labelledby={`${id}-submission`}>
      <h4 id={`${id}-submission`} className="mb-2 font-semibold">Submitted portfolio</h4>
      {hasText ? <SubmittedReport text={portfolio.text} /> : <p className="text-small text-muted">No portfolio submitted. A learner must submit a portfolio before you can release their grade.</p>}
    </section>
    {mark && !draft && <div className="flex flex-wrap items-center gap-2"><span className="text-small text-muted">{released ? "Released grade" : "Current score"}</span><CampaignGrade mark={mark} /></div>}
    {portfolio.sharedFeedback && <div className="panel grid gap-1">
      <h4 className="font-semibold">Latest shared feedback</h4>
      <AssessmentText>{portfolio.sharedFeedback}</AssessmentText>
    </div>}
    {portfolio.previous && !released && <details className="panel">
      <summary className="cursor-pointer font-semibold">Previous review · staff only</summary>
      <p className="my-2 text-small">These scores refer to earlier work. Check them against the new submission before using them again. Verification checks must be repeated.</p>
      <AssessmentText>{portfolio.previous.feedback}</AssessmentText>
      <ul className="my-2 text-small">
        {rubric.sections.flatMap(s => s.criteria).filter(c => c.source === "manual" && Object.hasOwn(portfolio.previous?.marks ?? {}, c.key))
          .map(c => <li key={c.key}>{c.title} · {portfolio.previous?.marks[c.key]} / {c.max}</li>)}
      </ul>
      <Button type="button" variant="normal" disabled={blocked || !!draft} onClick={() => {
        const prior = markingValues({ ...portfolio, mark: portfolio.previous }, rubric)
        setDraft({ ...values, scores: { ...prior.scores, ...values.scores }, gates: (rubric.gates ?? []).map(() => false) })
        setNotice("Earlier scores filled in where blank. Review the new work before saving.")
      }}>Fill blank scores from previous review</Button>
    </details>}
    <CampaignRubricView rubric={rubric} heading="h4" marks={Object.fromEntries(liveScores)} manual={({ key, max }, label, description) => (
      <Input type="number" min={0} max={max} step={0.25} className="self-start sm:w-28" value={Object.hasOwn(values.scores, key) ? values.scores[key] : ""}
        aria-labelledby={label} aria-describedby={description} aria-invalid={invalid.has(key) || undefined}
        readOnly={released || conflict} disabled={locked || query.isError || save.isPending}
        onChange={(event) => { setNotice(""); setDraft({ ...values, scores: { ...values.scores, [key]: event.currentTarget.value } }) }} />
    )} gate={(index, text) => (
      <label className="flex items-start gap-2">
        <input type="checkbox" className="mt-0.5 size-4 shrink-0" checked={values.gates[index]} disabled={locked || query.isError || save.isPending || released || conflict}
          onChange={(event) => { const gates = [...values.gates]; gates[index] = event.target.checked; setNotice(""); setDraft({ ...values, gates }) }} />
        <span>{text}</span>
      </label>
    )} />
    <div className="grid max-w-[75ch] gap-1">
      <Label htmlFor={`${id}-feedback`}>Feedback</Label>
      <textarea id={`${id}-feedback`} autoComplete="off" rows={5} className="input resize-y" value={values.feedback}
        aria-describedby={`${id}-feedback-limit`} aria-invalid={feedbackTooLong || undefined}
        disabled={locked || query.isError || save.isPending} readOnly={released || conflict}
        onChange={(event) => { setNotice(""); setDraft({ ...values, feedback: event.target.value }) }} />
      <p id={`${id}-feedback-limit`} className={feedbackTooLong ? "text-small text-danger" : "text-small text-muted"}>
        {feedbackLength.toLocaleString()} of 4,000 characters{feedbackTooLong && ". Shorten your feedback before saving."}
      </p>
    </div>
    {invalid.size > 0 && <Note tone="warn">Enter each score from 0 to its maximum in quarter-point steps.</Note>}
    {conflict && <Note tone="warn" role="alert">
      This assessment changed while you were marking. Your edits are still here. Reload the current assessment before making further changes.
      <Button type="button" variant="normal" className="mt-2" onClick={() => setConfirm("discard")}>Reload assessment</Button>
    </Note>}
    {save.isError && !confirm && !conflict && <Note tone="bad" role="alert">{save.error.message}</Note>}
    {notice && <p className="text-small" role="status">{notice}</p>}
    <div className="flex flex-wrap items-center gap-2">
      {released ? <Button type="button" variant="normal" disabled={blocked} onClick={() => { save.reset(); setConfirm("return") }}>Return to draft</Button> : <>
        <Button type="button" variant="normal" disabled={blocked || !valid || !draft} onClick={() => write(false)}>Save draft</Button>
        <Button type="button" variant="normal" disabled={blocked || !valid || !hasText || !values.feedback.trim()} onClick={() => { save.reset(); setConfirm("share") }}>Share feedback</Button>
        <Button type="button" disabled={blocked || !valid || !hasText} onClick={() => { save.reset(); setConfirm("release") }}>Release grade</Button>
      </>}
      {draft && <span className="text-small text-muted">Unsaved changes</span>}
    </div>
    {confirm === "discard" && <ConfirmWindow title="Reload the current assessment?" action="Discard and reload" cancel="Keep edits" safeFirst
      onCancel={() => setConfirm(undefined)} onConfirm={() => { save.reset(); setDraft(undefined); setConfirm(undefined); void query.refetch() }}>
      Reloading will discard your unsaved scores, verification checks and feedback.
    </ConfirmWindow>}
    {confirm === "share" && <ConfirmWindow title="Share this feedback?" action="Share feedback" safeFirst busy={save.isPending}
      disabled={blocked || !valid || !hasText || !values.feedback.trim()} onCancel={() => setConfirm(undefined)} onConfirm={() => write(false, true)}
      extra={save.isError && <Note tone="bad" role="alert" className="mt-3">{save.error.message}</Note>}>
      {email} will see this feedback in place of the previous shared note. Scores stay private and the portfolio stays open for corrections during the submission window.
    </ConfirmWindow>}
    {(confirm === "release" || confirm === "return") && <ConfirmWindow
      title={confirm === "release" ? "Release this Campaign grade?" : "Return this grade to draft?"}
      action={confirm === "release" ? "Release grade" : "Return to draft"} tone="primary" safeFirst busy={save.isPending} disabled={blocked || !valid || (confirm === "release" && !hasText)}
      extra={save.isError && <Note tone="bad" role="alert" className="mt-3">{save.error.message}</Note>}
      onConfirm={() => write(confirm === "release")} onCancel={() => setConfirm(undefined)}>
      {confirm === "release" ? `${email} will see the scores, verification checks and feedback. Releasing the grade locks the portfolio.${incomplete ? " Missing scores will leave the grade pending. Use Share feedback instead if the learner still needs to edit." : ""}`
        : `This hides the grade and its feedback from ${email}. Separately shared feedback stays visible. The learner can resubmit while the Campaign is open.`}
    </ConfirmWindow>}
  </section>
}
