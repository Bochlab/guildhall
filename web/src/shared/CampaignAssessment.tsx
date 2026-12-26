import { useQuery } from "@tanstack/react-query"
import { lazy, Suspense, useEffect, useId, useState, type ReactNode } from "react"
import { api, ApiError } from "@/api/client"
import type { CampaignMark, CampaignPortfolio, CampaignRubric, RubricCriterion } from "@/api/types"
import { assessmentEdits } from "@/lib/unsaved"
import { useMe } from "./me"
import { Badge } from "@/components/ui"

export function useCampaignPortfolio(path: string) {
  return useQuery({
    queryKey: ["campaign-assessment", path],
    queryFn: () => api<CampaignPortfolio>(path),
    gcTime: 0,
  })
}

export function assessmentAccessLost(error: Error | null) {
  return error instanceof ApiError && (error.status === 401 || error.status === 403 || error.status === 404)
}

// The caller is keyed by the Campaign or the selected learner. Keep the revision with the
// unsaved text so a return through Back still detects a review made in another tab.
export function useAssessmentDraft<T>(path: string, error: Error | null) {
  const email = useMe()?.email
  const [draft, setDraft] = useState<T | undefined>(() => {
    const edit = assessmentEdits.get(path)
    return edit && edit.email === email ? edit.value as T : undefined
  })
  useEffect(() => {
    if (assessmentAccessLost(error)) assessmentEdits.delete(path)
  }, [path, error])
  function update(value: T | undefined) {
    if (value === undefined) assessmentEdits.delete(path)
    else if (email) assessmentEdits.set(path, { email, value })
    setDraft(value)
  }
  return [draft, update] as const
}

const scores = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 })
export const scoreText = (score: number) => scores.format(score)

export function AssessmentText({ children }: { children: ReactNode }) {
  return <p className="max-w-[75ch] whitespace-pre-wrap [overflow-wrap:anywhere]">{children}</p>
}

export function CampaignRubricView({ rubric, marks, manual, gate, heading: Heading = "h3" }: {
  rubric: CampaignRubric
  marks?: CampaignMark["marks"]
  heading?: "h3" | "h4"
  manual?: (criterion: RubricCriterion, label: string, description: string) => ReactNode
  gate?: (index: number, text: string) => ReactNode
}) {
  const id = useId()
  const scoreOf = (key: string) => marks && Object.hasOwn(marks, key) ? marks[key] : undefined
  return <div className="grid min-w-0 gap-4 [overflow-wrap:anywhere]">
    <div className="grid gap-2 text-small">
      <AssessmentText>{rubric.instructions}</AssessmentText>
      <p className="text-muted">Overall pass mark {rubric.passMark}%</p>
    </div>
    {rubric.sections.map((section, index) => {
      const available = section.criteria.reduce((total, criterion) => total + criterion.max, 0)
      const rate = marks ? 100 * section.criteria.reduce((total, { key }) => total + (scoreOf(key) ?? 0), 0) / available : undefined
      const pending = marks && section.criteria.some(({ key }) => scoreOf(key) === undefined)
      return <section key={index} aria-labelledby={`${id}-section-${index}`} className="panel min-w-0">
        <Heading id={`${id}-section-${index}`} className="text-lead">{section.title}</Heading>
        <dl className="mt-1 flex flex-wrap gap-x-5 gap-y-1 text-small text-muted">
          <div className="flex gap-1.5"><dt>Weight</dt><dd>{section.weight}%</dd></div>
          <div className="flex gap-1.5"><dt>Minimum</dt><dd>{section.minimum}%</dd></div>
          {rate !== undefined && <div className="flex gap-1.5"><dt>Section rate</dt><dd>{scoreText(rate)}%{pending && " · Pending"}</dd></div>}
        </dl>
        <ul className="mt-3 grid gap-3">
          {section.criteria.map((criterion, position) => {
            const label = `${id}-criterion-${index}-${position}`
            const description = `${label}-guide`
            const value = scoreOf(criterion.key)
            return <li key={criterion.key} className="grid min-w-0 gap-2 border-t border-border pt-3 sm:grid-cols-[minmax(0,1fr)_auto]">
              <div className="min-w-0 text-small">
                <p id={label} className="font-semibold">{criterion.title}</p>
                <div id={description} className="grid gap-1 text-muted">
                  {criterion.guide && <AssessmentText>{criterion.guide}</AssessmentText>}
                  <p>{criterion.source === "manual" ? "Manual" : criterion.source === "quiz" ? "Automatic quiz" : "Automatic Range"} · {criterion.max} points{criterion.required && " · Full points required"}</p>
                </div>
              </div>
              {criterion.source === "manual" && manual ? manual(criterion, label, description)
                : marks && <p className="text-small font-semibold">{value === undefined ? "Pending" : `${scoreText(value)} / ${criterion.max}`}</p>}
            </li>
          })}
        </ul>
      </section>
    })}
    {!!rubric.gates?.length && <fieldset className="grid min-w-0 gap-2 text-small">
      <legend className="mb-1 font-semibold">Verification checks</legend>
      <ul className="grid gap-2">{rubric.gates.map((text, index) => <li key={index}>{gate ? gate(index, text) : text}</li>)}</ul>
    </fieldset>}
  </div>
}

export function CampaignGrade({ mark }: { mark: CampaignMark }) {
  return <div className="flex flex-wrap items-center gap-2">
    <b className="text-lead">{scoreText(mark.total)}%</b>
    <Badge tone={!mark.complete ? "warn" : mark.passed ? "ok" : "bad"}>
      {!mark.complete ? "Pending" : mark.passed ? "Passed" : "Did not pass"}
    </Badge>
  </div>
}

const Preview = lazy(() => import("./ReportEditor").then(({ ReportPreview }) => ({ default: ReportPreview })))

export function SubmittedReport({ text }: { text: string }) {
  return <Suspense fallback={<AssessmentText>{text}</AssessmentText>}><Preview text={text} /></Suspense>
}
