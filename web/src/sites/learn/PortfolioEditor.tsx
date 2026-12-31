import { useQuery } from "@tanstack/react-query"
import { useId, useState, type ComponentProps } from "react"
import { api } from "@/api/client"
import type { CampaignStep, CourseNotebook } from "@/api/types"
import { Button, Loading, Note, ReadError } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"
import { limit, notebookPath, openNotebook } from "@/lib/notebook"
import { useMe } from "@/shared/me"
import { ReportEditor, ReportPreview } from "@/shared/ReportEditor"

type Props = Omit<ComponentProps<typeof ReportEditor>, "label"> & { steps: CampaignStep[] }

export default function PortfolioEditor({ steps, ...editor }: Props) {
  const [adding, setAdding] = useState(false)
  const choices = steps.filter(s => s.slug && !s.locked && s.style === "course")
  return <>
    {!editor.readOnly && !!choices.length && <Button type="button" className="w-fit" variant="add" onClick={() => setAdding(true)}>Add Course report</Button>}
    {adding && !editor.readOnly && !!choices.length && <ChooseReport steps={choices} value={editor.value} cancel={() => setAdding(false)}
      onChange={text => { editor.onChange(text); setAdding(false) }} />}
    <ReportEditor {...editor} label="Redacted portfolio" initialMode="Markdown" />
  </>
}

function ChooseReport({ steps, value, cancel, onChange }: Pick<Props, "steps" | "value" | "onChange"> & { cancel: () => void }) {
  const me = useMe()
  const [selected, select] = useState("")
  const [copy, setCopy] = useState<{ slug: string; text: string }>()
  const hint = useId()
  const slug = steps.find(s => s.slug === selected)?.slug ?? steps[0].slug!
  const q = useQuery({
    queryKey: ["saved-report", me?.id, slug], enabled: !!me, gcTime: 0, retry: false,
    queryFn: async () => {
      const book = await api<CourseNotebook>(notebookPath(slug))
      if (!me || book.viewer !== me.id) throw new Error("Reopen the Campaign after signing in.")
      if (openNotebook(slug, me.email, book).read().state !== "Saved") throw new Error("Finish saving the Course notebook first.")
      return book.report
    },
  })
  const report = q.data ?? ""
  const editing = copy?.slug === slug
  const excerpt = editing ? copy.text : report
  const combined = [value, excerpt].filter(Boolean).join("\n\n")
  const length = [...combined].length
  const excess = length - limit
  const ready = !!report.trim() && !!excerpt.trim() && excess <= 0 && !q.isFetching && !q.isError
  return <ConfirmWindow title="Add Course report" action="Add to portfolio" tone="primary" disabled={!ready} onCancel={cancel}
    onConfirm={() => { if (ready) onChange(combined) }} extra={<div className="mt-3 grid min-w-0 gap-3">
      <label>Course<select className="input" disabled={editing} value={slug} onChange={e => { setCopy(undefined); select(e.target.value) }}>
        {steps.map(s => <option key={s.position} value={s.slug}>{s.title ?? s.slug}</option>)}
      </select></label>
      {q.isError ? <ReadError what="The saved report" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} />
        : q.isPending ? <Loading what="your saved report" />
        : !report.trim() ? <Note tone="warn">Open Notebook in this Course and write a Report first.</Note>
        : <>
          <div className="flex items-center justify-between gap-2">
            <span className="text-small font-semibold">{editing ? "Report copy · Markdown" : "Saved report"}</span>
            <Button type="button" variant={editing ? "normal" : "edit"} size="sm" onClick={() => setCopy(editing ? undefined : { slug, text: report })}>
              {editing ? "Reset copy" : "Edit copy"}
            </Button>
          </div>
          {editing
            ? <textarea autoFocus className="input block font-mono" rows={7} aria-label="Report copy" aria-describedby={hint} aria-invalid={excess > 0 || undefined}
                autoComplete="off" value={excerpt} onChange={e => setCopy({ slug, text: e.target.value })} />
            : <div className="max-h-[35vh] overflow-auto" tabIndex={0} role="region" aria-label="Saved Course report"><ReportPreview text={report} /></div>}
          <div id={hint} role="status" className="text-small text-muted">
            {excess > 0
              ? <Note tone="warn">Remove {excess.toLocaleString()} {excess === 1 ? "character" : "characters"} to fit.</Note>
              : <>{length.toLocaleString()} of 32,000 portfolio characters</>}
          </div>
        </>}
    </div>}>
    Shorten or redact this copy before adding it. Your saved report and private notes stay unchanged.
  </ConfirmWindow>
}
