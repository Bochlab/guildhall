import { useQuery } from "@tanstack/react-query"
import { ChevronDown, ShieldCheck, Target } from "lucide-react"
import { lazy, Suspense, useEffect, useId, useState, type ReactNode } from "react"
import { api, ApiError } from "@/api/client"
import type { CampaignMark, CampaignPortfolio, CampaignRubric, RubricCriterion, RubricSection } from "@/api/types"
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

function RubricCard({ section, number, heading: Heading, rate, pending, children }: {
  section: RubricSection; number: number; heading: "h3" | "h4"; rate?: number; pending?: boolean; children: ReactNode
}) {
  const id = useId()
  const [expanded, setExpanded] = useState(false)
  const scoring = rate !== undefined
  const count = section.criteria.length
  const title = <>
    <span aria-hidden className="rounded border border-line bg-control px-2 py-1 font-mono text-small text-accent">{String(number).padStart(2, "0")}</span>
    <span id={id} className="min-w-0 flex-1 font-display text-lead font-bold">{section.title}</span>
  </>
  return <section aria-labelledby={id} className="min-w-0 rounded-lg border border-line bg-control">
    <div className={`relative flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border-l-2 py-3 pl-3 sm:pl-4 ${scoring ? "border-blue bg-panel pr-4" : expanded ? "border-accent bg-active pr-10" : "border-line bg-panel pr-10 hover:border-accent hover:bg-hover"}`}>
      <Heading className="min-w-0 flex-1 basis-64">
        {scoring ? <span className="flex items-center gap-3">{title}</span>
          : <button type="button" aria-expanded={expanded} aria-controls={`${id}-criteria`}
              className="flex w-full items-center gap-3 text-left after:absolute after:inset-0 after:rounded-lg"
              onClick={() => setExpanded(!expanded)}>
              {title}
              <ChevronDown aria-hidden className={`absolute right-3 size-4 shrink-0 text-accent ${expanded ? "rotate-180" : ""}`} />
            </button>}
      </Heading>
      <dl className="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-small text-muted">
        <div className="flex gap-1.5"><dt>Weight</dt><dd className="font-semibold text-accent">{section.weight}%</dd></div>
        {section.minimum > 0 && <div className="flex gap-1.5"><dt>Minimum</dt><dd className="font-semibold text-gold">{section.minimum}%</dd></div>}
        {scoring ? <div className="flex gap-1.5"><dt>Section rate</dt><dd className="font-semibold text-ink">{scoreText(rate)}%{pending && " · Pending"}</dd></div>
          : <div className="flex gap-1.5"><dt>{count === 1 ? "Criterion" : "Criteria"}</dt><dd className="font-semibold text-ink">{count}</dd></div>}
      </dl>
    </div>
    <div hidden={!scoring && !expanded} id={`${id}-criteria`} className="px-3 sm:px-4">{children}</div>
  </section>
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
  const count = rubric.sections.reduce((sum, s) => sum + s.criteria.length, 0)
  return <div className="grid min-w-0 gap-3 [overflow-wrap:anywhere]">
    <div className="grid min-w-0 gap-3 rounded-lg border border-line [background:var(--next)] p-3 sm:p-4">
      <dl className="flex flex-wrap items-center gap-x-7 gap-y-3 sm:gap-x-12">
        <div className="flex flex-col-reverse">
          <dt className="text-small text-muted">Overall pass mark</dt>
          <dd className="flex items-center gap-2 font-display text-title font-bold leading-tight text-accent">
            <Target aria-hidden className="size-6 shrink-0" />{rubric.passMark}%
          </dd>
        </div>
        <div className="flex flex-col-reverse">
          <dt className="text-small text-muted">{count === 1 ? "Criterion" : "Criteria"}</dt>
          <dd className="font-display text-title font-bold leading-tight text-violet">{count}</dd>
        </div>
        {!!rubric.gates?.length && <div className="flex flex-col-reverse">
          <dt className="text-small text-muted">Required checks</dt>
          <dd className="font-display text-title font-bold leading-tight text-gold">{rubric.gates.length}</dd>
        </div>}
      </dl>
      <details className="border-t border-line pt-3 text-small" open={manual ? true : undefined}>
        <summary className="cursor-pointer font-semibold text-accent">Submission instructions</summary>
        <div className="mt-2"><AssessmentText>{rubric.instructions}</AssessmentText></div>
      </details>
    </div>
    {rubric.sections.map((section, index) => {
      const available = section.criteria.reduce((total, criterion) => total + criterion.max, 0)
      const rate = marks ? 100 * section.criteria.reduce((total, { key }) => total + (scoreOf(key) ?? 0), 0) / available : undefined
      const pending = marks && section.criteria.some(({ key }) => scoreOf(key) === undefined)
      return <RubricCard key={index} section={section} number={index + 1} heading={Heading} rate={rate} pending={pending}>
        <ul className="grid divide-y divide-line">
          {section.criteria.map((criterion, position) => {
            const label = `${id}-criterion-${index}-${position}`
            const description = `${label}-guide`
            const value = scoreOf(criterion.key)
            return <li key={criterion.key} className="grid min-w-0 gap-2 py-3 sm:grid-cols-[minmax(0,1fr)_auto]">
              <div className="min-w-0 text-small">
                <p id={label} className="font-semibold">{criterion.title}</p>
                <div id={description} className="grid gap-1 text-muted">
                  {criterion.guide && <AssessmentText>{criterion.guide}</AssessmentText>}
                  <p className="text-blue">{criterion.source === "manual" ? "Manual" : criterion.source === "quiz" ? "Automatic quiz" : "Automatic Range"} · {criterion.max} points{criterion.required && " · Full points required"}</p>
                </div>
              </div>
              {criterion.source === "manual" && manual ? manual(criterion, label, description)
                : marks && <p className="text-small font-semibold">{value === undefined ? "Pending" : `${scoreText(value)} / ${criterion.max}`}</p>}
            </li>
          })}
        </ul>
      </RubricCard>
    })}
    {!!rubric.gates?.length && <fieldset className="grid min-w-0 gap-2 rounded-lg border border-line bg-control p-4 text-small">
      <legend className="px-2 font-semibold text-gold"><ShieldCheck aria-hidden className="mr-2 inline size-4" />Verification checks</legend>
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
