import { useQuery } from "@tanstack/react-query"
import { ArrowRight, FileText, LockKeyhole, X } from "lucide-react"
import { useId, useState, useSyncExternalStore } from "react"
import { api } from "@/api/client"
import type { CourseNotebook, LearnCourse, Me } from "@/api/types"
import { CopyButton } from "@/components/more"
import { Button, Loading, Note, ReadError } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"
import { limit, notebookPath, openNotebook } from "@/lib/notebook"
import { ReportEditor } from "./ReportEditor"

const templates = {
  notes: "## Prediction\n\n## Observation\n\n## What changed my mind",
  report: "## Executive summary\n\n## Evidence\n\n## Findings and impact\n\n## Recommended action\n\n## Verification and remaining risk",
}

export default function Notebook({ course, me, close, sheet }: { sheet?: string; course: LearnCourse; me: Me; close: () => void }) {
  const [generation, reset] = useState(0)
  const q = useQuery({
    queryKey: ["notebook", me.id, course.id, generation],
    queryFn: () => api<CourseNotebook>(notebookPath(course.slug)),
    gcTime: 0, staleTime: Infinity, retry: false,
  })
  return <div className="grid min-w-0 gap-3 [overflow-wrap:anywhere]">
    <div className="flex items-center justify-between gap-2">
      <h2 className="flex items-center gap-2 text-lead"><LockKeyhole aria-hidden className="size-4 text-accent" /> Private notebook</h2>
      <Button type="button" variant="plain" size="icon" aria-label="Close notebook" onClick={close}><X aria-hidden /></Button>
    </div>
    {q.isError ? <ReadError what="Your notebook" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} />
      : !q.data ? <Loading what="your notebook" />
      : q.data.viewer !== me.id || q.data.version !== course.id ? <Note tone="warn">Reopen the Course to use the current notebook.</Note>
      : <Pages key={generation} initial={q.data} sheet={sheet} email={me.email} slug={course.slug} reload={() => reset(generation + 1)} />}
  </div>
}

function Pages({ initial, email, slug, reload, sheet }: { sheet?: string; initial: CourseNotebook; email: string; slug: string; reload: () => void }) {
  const [draft] = useState(() => openNotebook(slug, email, initial))
  const { book, state } = useSyncExternalStore(draft.subscribe, draft.read)
  const [page, setPage] = useState<"notes" | "report">("notes")
  const [discard, setDiscard] = useState(false)
  const help = useId()
  const text = book[page]
  const notes = page === "notes"
  const update = (value: string) => draft.edit({ ...book, [page]: value })
  const combined = [book.report, book.notes].filter(Boolean).join("\n\n")
  const withSheet = [book.notes, sheet].filter(Boolean).join("\n\n")
  const conflict = state === "Conflict"
  const over = [...combined].length > limit
  if (state === "Unavailable") return <Note role="alert" tone="warn">Notebook access changed. Reopen the Course after signing in.</Note>
  return <>
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div role="group" aria-label="Notebook pages" className="pick">
        <button type="button" aria-pressed={notes} onClick={() => setPage("notes")}>Notes</button>
        <button type="button" aria-pressed={!notes} onClick={() => setPage("report")}>Report</button>
      </div>
      <span role="status" className="text-small text-muted">{state === "Saved" && !book.revision ? "Autosave on" : state}</span>
    </div>
    <p id={help} className="text-small text-muted">Autosaved to your account for this Course version. Leave out credentials and personal data.</p>
    {notes && sheet && !conflict && !book.notes.includes(sheet) && [...withSheet].length <= limit &&
      <Button className="w-fit" type="button" variant="normal" size="sm" onClick={() => update(withSheet)}>
        <FileText aria-hidden /> Add this Sheet to notes
      </Button>}
    {!text.trim() && !conflict && (!notes || !sheet) && <Button className="w-fit" type="button" variant="normal" size="sm" onClick={() => update(templates[page])}>
      <FileText aria-hidden /> {notes ? "Use observation template" : "Use report template"}
    </Button>}
    <ReportEditor key={page} value={text} onChange={update} label={notes ? "Course notes" : "Course report"} describedBy={help} readOnly={conflict} invalid={[...text].length > limit} />
    <div className="flex flex-wrap items-center justify-between gap-2">
      <span className="text-small text-muted">{[...text].length.toLocaleString()} / 32,000</span>
      {notes && !conflict && <Button type="button" variant="normal" size="sm" disabled={!text.trim() || over} onClick={() => {
        draft.edit({ ...book, report: combined })
        setPage("report")
      }}>Add to report <ArrowRight aria-hidden /></Button>}
      {(!notes || conflict) && text.trim() && <CopyButton text={text} label={notes ? "Copy notes" : "Copy report"} />}
    </div>
    {state === "Too long" ? <Note role="alert" tone="warn">Shorten the {[...book.notes].length > limit ? "notes" : "report"} to 32,000 characters to resume saving.</Note>
      : state === "Failed" ? <Note role="alert" tone="bad">Not saved. Keep this tab open. <Button type="button" size="sm" variant="normal" onClick={draft.save}>Retry save</Button></Note>
      : conflict ? <Note role="alert" tone="warn">Another copy changed. Copy any edits you want to keep from both pages before reloading.
        <Button type="button" variant="normal" size="sm" onClick={() => setDiscard(true)}>Reload notebook</Button></Note>
      : <p className="text-small text-muted">{notes ? over ? "Adding all notes would exceed the report limit. Copy a shorter excerpt instead." : "Add to report copies all notes once. Later edits stay separate." : "This draft stays private. For an assigned portfolio, add it in Campaign assessment and review it before submitting."}</p>}
    {discard && <ConfirmWindow title="Discard unsaved notebook edits?" safeFirst action="Discard and reload" cancel="Keep edits"
      onCancel={() => setDiscard(false)} onConfirm={() => { draft.discard(); reload() }}>
      This replaces both Notes and Report with the last saved versions.
    </ConfirmWindow>}
  </>
}
