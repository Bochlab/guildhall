import { useMutation } from "@tanstack/react-query"
import { lazy, Suspense, useState } from "react"
import { api, ApiError } from "@/api/client"
import type { CampaignStep, PortfolioRequest } from "@/api/types"
import { Badge, Button, Loading, Note, ReadError } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"
import { limit as PORTFOLIO_LIMIT } from "@/lib/notebook"
import { assessmentAccessLost, AssessmentText, SubmittedReport, CampaignGrade, CampaignRubricView, useAssessmentDraft, useCampaignPortfolio } from "@/shared/CampaignAssessment"

const PortfolioEditor = lazy(() => import("./PortfolioEditor"))

// A successful submission disables the dialog's opener. Focus the receipt once, when it appears.
function focusReceipt(receipt: HTMLParagraphElement | null) {
  receipt?.focus()
}

export function LearnCampaignAssessment({ id, open, locked, steps }: { id: number; steps: CampaignStep[]; open: boolean; locked: boolean }) {
  const path = `/api/learn/campaigns/${id}/portfolio`
  const query = useCampaignPortfolio(path)
  const portfolio = assessmentAccessLost(query.error) ? undefined : query.data
  const [draft, setDraft] = useAssessmentDraft<PortfolioRequest>(path, query.error)
  const [confirm, setConfirm] = useState<"submit" | "discard">()
  const [notice, setNotice] = useState("")
  const heading = "campaign-assessment"
  const save = useMutation({
    gcTime: 0,
    networkMode: "always",
    mutationFn: (request: PortfolioRequest) => api<void>(path, request),
    onSuccess: async () => {
      setConfirm(undefined)
      setDraft(undefined)
      setNotice("Portfolio submitted.")
      await query.refetch()
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409) void query.refetch()
    },
  })

  const failure = query.isError && <ReadError what="The Campaign assessment" error={query.error} retrying={query.isFetching} stale={!!portfolio?.rubric} onRetry={() => query.refetch()} />
  if (!portfolio?.rubric) return failure

  const current = portfolio
  const mark = portfolio.mark?.released ? portfolio.mark : undefined
  const text = draft?.text ?? portfolio.text
  const length = [...text].length
  const tooLong = length > PORTFOLIO_LIMIT
  const conflict = !!draft && (draft.revision !== portfolio.revision || !!mark || (save.error instanceof ApiError && save.error.code === "moved"))
  const canEdit = open && !mark && !locked && !query.isError
  const canSubmit = canEdit && !query.isFetching && !save.isPending && !conflict && !tooLong && !!draft && !!text.trim()
  const replacing = !!portfolio.text.trim()

  return <section className="mt-5 grid min-w-0 gap-2 [overflow-wrap:anywhere] sm:gap-3" aria-labelledby={heading}>
    <div className="flex flex-wrap items-center gap-2">
      <h2 id={heading} tabIndex={-1} className="section-title flex-1 scroll-mt-24">Campaign assessment</h2>
      <Button variant="normal" size="sm" disabled={query.isFetching || save.isPending} onClick={() => void query.refetch()}>Check for feedback</Button>
    </div>
    {failure}
    <div aria-live="polite" aria-atomic="true">{portfolio.sharedFeedback && <div className="panel grid min-w-0 gap-2">
      <h3 className="text-lead">Latest shared feedback</h3>
      <AssessmentText>{portfolio.sharedFeedback}</AssessmentText>
    </div>}</div>
    {mark && <section className="panel grid min-w-0 gap-2" aria-labelledby={`${heading}-grade`}>
      <h3 id={`${heading}-grade`} className="text-lead">Released grade</h3>
      <CampaignGrade mark={mark} />
      {mark.feedback && <div className="grid gap-1 text-small">
        <h4 className="font-semibold">Feedback</h4>
        <AssessmentText>{mark.feedback}</AssessmentText>
      </div>}
    </section>}
    <details className="panel min-w-0" open={mark ? true : undefined}>
      <summary className="cursor-pointer font-semibold">{mark ? "Score breakdown" : "Campaign rubric"}</summary>
      <div className="mt-3">
        <CampaignRubricView rubric={portfolio.rubric} marks={mark ? mark.marks ?? {} : undefined}
          gate={mark ? (index, text) => <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
            <span>{text}</span>
            <Badge tone={mark.gates?.[index] ? "ok" : "warn"}>{mark.gates?.[index] ? "Verified" : "Unverified"}</Badge>
          </div> : undefined} />
      </div>
    </details>
    <section className="panel grid min-w-0 gap-2 sm:gap-3" aria-labelledby={`${heading}-portfolio`}>
      <div className="flex flex-wrap items-center gap-2">
        <h3 id={`${heading}-portfolio`} className="text-lead">Portfolio</h3>
        {draft ? <Badge tone="warn">Unsubmitted changes</Badge> : replacing && <Badge tone="ok">Submitted</Badge>}
      </div>
      {!mark && !open && <Note tone="warn">The Campaign submission window is closed.</Note>}
      {canEdit || draft ? <div className="grid min-w-0 max-w-[75ch] gap-2">
        <p id={`${heading}-guidance`} className="text-small text-muted">Only the portfolio below goes to staff. Edits stay in this tab until you submit. Remove passwords, access tokens, private keys and personal data.</p>
        <Suspense fallback={<Loading what="the portfolio editor" />}>
          <PortfolioEditor steps={steps} value={text} readOnly={!canEdit || save.isPending || conflict}
            describedBy={`${heading}-guidance ${heading}-count`} invalid={tooLong}
            onChange={(edit) => {
              setDraft(edit === current.text ? undefined : { revision: draft?.revision ?? current.revision, text: edit })
              setNotice("")
              save.reset()
            }} />
        </Suspense>
        <p id={`${heading}-count`} className={tooLong ? "text-small text-danger" : "text-small text-muted"}>{length.toLocaleString()} of 32,000 characters{tooLong && ". Shorten your portfolio before submitting."}</p>
        {draft && replacing && <p className="text-small text-muted">Staff still see your previous submission.</p>}
        {conflict && <Note tone="warn" role="alert">Your portfolio changed while you were editing. Your edits are still here. Reload the current portfolio before submitting again.
          <Button type="button" variant="normal" className="mt-2" onClick={() => setConfirm("discard")}>Reload portfolio</Button>
        </Note>}
        {save.isError && !confirm && !conflict && <Note tone="bad" role="alert">{save.error.message}</Note>}
        {canEdit && <div><Button type="button" variant="normal" disabled={!canSubmit} onClick={() => { save.reset(); setConfirm("submit") }}>Submit portfolio</Button></div>}
      </div> : replacing ? <SubmittedReport text={portfolio.text} />
        : <p className="text-small text-muted">No portfolio submitted.</p>}
      {/* Focus announces the receipt. Orca repeats it if the same text is also exposed as a child. */}
      {notice && <p role="status" aria-label={notice} aria-live="off" tabIndex={-1} ref={focusReceipt} className="text-small">
        <span aria-hidden="true">{notice}</span>
      </p>}
    </section>
    {confirm === "discard" && <ConfirmWindow title="Reload your portfolio?" action="Discard and reload" cancel="Keep edits" safeFirst
      onCancel={() => setConfirm(undefined)} onConfirm={() => { save.reset(); setDraft(undefined); setConfirm(undefined); void query.refetch() }}>
      Reloading will discard your unsaved edits.
    </ConfirmWindow>}
    {confirm === "submit" && <ConfirmWindow title="Submit your portfolio?" action="Submit portfolio" tone="primary" safeFirst
      busy={save.isPending} disabled={!canSubmit} onCancel={() => setConfirm(undefined)} onConfirm={() => { if (canSubmit && draft) save.mutate(draft) }}
      extra={save.isError && <Note tone="bad" role="alert" className="mt-3">{save.error.message}</Note>}>
      {replacing ? "This replaces your submitted portfolio and clears any draft grade. Your Instructor will review the new text."
        : "Your Instructor will be able to read this text. Check that you removed sensitive information before submitting."}
    </ConfirmWindow>}
  </section>
}
