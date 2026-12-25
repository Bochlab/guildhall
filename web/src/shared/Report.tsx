import { useMutation } from "@tanstack/react-query"
import { Flag } from "lucide-react"
import { useState } from "react"
import { api } from "@/api/client"
import type { LearnCourse, UnitReport } from "@/api/types"
import { Button, Label, Note } from "@/components/ui"
import { FormWindow } from "@/components/Window"
import { REPORT } from "@/lib/course"

/** Whether a Course takes reports from the person now: an Exam does once it is signed off. */
export const takesReports = (c: LearnCourse) => c.style !== "exam" || c.exam?.state === "passed" || c.exam?.state === "failed"

/** The way to say that something in a unit is unclear, wrong or out of date. */
export function ReportProblem({ slug, version, unit, title }: { slug: string; version: number; unit: string; title: string }) {
  const [asking, setAsking] = useState(false)
  const send = useMutation({
    mutationFn: (v: Record<string, string>) => api(`/api/learn/courses/${encodeURIComponent(slug)}/units/${encodeURIComponent(unit)}/report`, { version, kind: v.kind, note: v.note } satisfies UnitReport),
    onSuccess: () => setAsking(false),
  })
  return (
    <div className="grid justify-items-start gap-2">
      <Button type="button" variant="plain" size="sm" onClick={() => { send.reset(); setAsking(true) }}><Flag aria-hidden /> Report a problem</Button>
      {send.isSuccess && <Note tone="ok" role="status">Thank you. The Authors of this Course will read it.</Note>}
      {asking && (
        <FormWindow title="Report a problem" line={<>About “{title}”. The Authors of this Course read it, without your name.</>} action={send.isPending ? "Sending..." : "Send"} busy={send.isPending} error={send.error} onSubmit={(v) => send.mutate(v)} onCancel={() => setAsking(false)}>
          <fieldset className="mt-3 grid gap-1.5">
            <legend className="mb-1.5 text-small font-semibold">What is it?</legend>
            {Object.entries(REPORT).map(([kind, name]) => (
              <label key={kind} className="flex min-h-9 items-center gap-2.5 rounded-md border border-line bg-control px-2.5"><input type="radio" name="kind" value={kind} required /> {name}</label>
            ))}
          </fieldset>
          <Label htmlFor="report-note" className="mt-3 mb-1.5 text-small font-semibold">What did you see? (optional)</Label>
          <textarea id="report-note" name="note" rows={3} maxLength={500} className="input" />
        </FormWindow>
      )}
    </div>
  )
}
