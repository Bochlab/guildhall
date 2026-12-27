import { ArrowRight, FlaskConical } from "lucide-react"
import { useState } from "react"
import type { ProjectDetail } from "@/api/types"
import { Button, Note } from "@/components/ui"
import { KIND_WORD, plural, rangeUnits } from "@/lib/course"
import { fileUrl } from "@/lib/forge"
import { CourseCardFace } from "@/shared/CourseCard"

export default function LearnerView({ d, dirty, busy, start, edit }: {
  d: ProjectDetail; dirty: boolean; busy: boolean; start: () => void; edit: () => void
}) {
  const [open, setOpen] = useState(false)
  const { project: p, learnerView: c } = d
  if (!c) return <div className="panel grid justify-items-start gap-3">
    <p>{d.problems.length ? "Resolve the problems in Edit and save the Course to see its card." : "Publisher activities in a cmi5.zip open only after publication. Check the package outline in the Library."}</p>
    <Button variant="normal" onClick={edit}>Back to Edit</Button>
  </div>
  const src = c.banner ? fileUrl(p.id, p.revision, `courses/${p.slug}/banner.png`) : undefined
  const labs = rangeUnits(c.units)
  const toggle = () => setOpen(value => !value)
  return (
    <div className="grid min-w-0 gap-4 [overflow-wrap:anywhere]">
      {dirty && <Note role="status" tone="warn">Showing saved revision {p.revision}. Save your edits to refresh the card and try the Course.</Note>}
      <div className="grid items-start gap-5 md:grid-cols-[minmax(17rem,0.9fr)_minmax(0,1.6fr)]">
        <section aria-label="Course card" className="min-w-0">
          <h2 className="section-title mb-3">Course card</h2>
          <div className="bp pointer-events-none"><CourseCardFace c={c} src={src} /></div>
        </section>
        <section aria-label="What learners see" className="panel grid min-w-0 justify-items-start gap-3">
          <h2>What learners see</h2>
          <p className="text-small text-muted">Saved revision {p.revision} · Check the description, objectives and Range requirements.</p>
          <Button aria-expanded={open} aria-controls="course-preview" onClick={toggle}>
            {open ? "Close Course preview" : "Open Course preview"} <ArrowRight aria-hidden className={open ? "-rotate-90" : "rotate-90"} />
          </Button>
          <div hidden={!open} id="course-preview" role="region" aria-label="Course preview" className="w-full min-w-0">
            <h3 className="mt-1">{c.title}</h3>
            {c.description && <p className="mt-2">{c.description}</p>}
            {c.objectives.length > 0 && <>
              <h3 className="mt-4">What you’ll learn</h3>
              <ul className="mt-2 list-disc space-y-1 pl-5">{c.objectives.map(o => <li key={o}>{o}</li>)}</ul>
            </>}
            <h3 className="mt-4">Outline</h3>
            <p className="my-2 text-small text-muted">{plural(c.progress?.units ?? 0, "required Unit")} · {!labs.length ? "No Range" : labs.every(u => u.moveOn === "NotApplicable") ? "Range optional" : "Range required"}</p>
            <ol className="divide-y divide-border">{c.units.map(u => <li key={u.key} className="py-2">
              <b>{u.title}</b>
              <div className="text-small text-muted">{KIND_WORD[u.kind]} · {u.moveOn === "NotApplicable" ? "Optional" : "Required"}{u.blueprint && ` · ${u.blueprint.name}`}</div>
            </li>)}</ol>
          </div>
          <div className="mt-1 w-full border-t border-border pt-4">
            <h3>Try the activities</h3>
            <p className="mt-1 text-small text-muted">Preview records no learner progress.{labs.length > 0 && " Range results are simulated. Use Test runs to verify the Checks."}</p>
          </div>
          <Button disabled={busy || dirty} variant="normal" onClick={start}><FlaskConical aria-hidden /> Try Course</Button>
        </section>
      </div>
    </div>
  )
}
