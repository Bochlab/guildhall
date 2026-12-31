import { useMutation, useQuery } from "@tanstack/react-query"
import { useState } from "react"
import { useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { GuideItem, InstructorGuide } from "@/api/types"
import { Button, EmptyState, Loading, Note, ReadError } from "@/components/ui"
import { CourseHead, useCourse } from "@/shared/Course"

export function Guide() {
  const k = useCourse("/teach/courses")
  return <CourseHead k={k} tabs={[{ part: "", label: "Content", here: false }, { part: "/people", label: "People", here: false }, { part: "/guide", label: "Instructor guide", here: true }]}>
    {k.c && !k.list.isError && <GuideBody key={k.c.id} id={k.c.id} />}
  </CourseHead>
}

function GuideBody({ id }: { id: number }) {
  const url = `/api/courses/${id}/guide`
  const [params] = useSearchParams()
  const guide = useQuery({ queryKey: ["instructor-guide", id], queryFn: () => api<InstructorGuide>(url), gcTime: 0, retry: false, refetchOnWindowFocus: false })
  const [draft, setDraft] = useState<{ revision: number; notes: string }>()
  const save = useMutation({
    mutationFn: () => api(url, draft),
    onSuccess: async () => { setDraft(undefined); await guide.refetch() },
  })
  if (guide.isError) return <ReadError what="The instructor guide" error={guide.error} onRetry={() => guide.refetch()} retrying={guide.isFetching} />
  if (!guide.data) return <Loading what="the instructor guide" />
  const { revision, notes, items } = guide.data
  const units = new Map(items.map(i => [i.unit, i.title]))
  const unit = params.get("unit")
  const check = params.get("check")
  return <section className="grid min-w-0 gap-4 [overflow-wrap:anywhere]">
    <div><h2 className="section-title">Instructor guide</h2>
      <p className="mt-1 text-muted">For teaching staff only. Ask first, offer one hint at a time, then check the learner’s work. Keep solutions off shared screens.</p>
    </div>
    <div className="panel grid gap-2">
      <h3 className="part">Instructor notes for this version</h3>
      {draft ? <>
        <textarea className="input min-h-40 p-3" aria-label="Instructor notes" value={draft.notes} disabled={save.isPending} onChange={e => setDraft({ ...draft, notes: e.target.value })} />
        <p className="text-small text-muted">Review before saving. These notes are shared with instructors. Leave out credentials and generated codes.</p>
        {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
        <div className="flex gap-2"><Button disabled={save.isPending} onClick={() => save.mutate()}>Save notes</Button><Button variant="plain" disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel</Button></div>
      </> : <>
        {notes && <p className="whitespace-pre-wrap">{notes}</p>}
        <Button className="w-fit" variant={notes ? "edit" : "add"} onClick={() => { save.reset(); setDraft({ revision, notes }) }}>{notes ? "Edit notes" : "Add coaching notes"}</Button>
      </>}
    </div>
    {!units.size && <EmptyState small title="No built-in answers for this release">Add a walkthrough in Instructor notes.</EmptyState>}
    {[...units].sort(([a], [b]) => Number(b === unit) - Number(a === unit)).map(([key, title]) =>
      <section key={key}><h3 className="part mb-2">{title}</h3>
        <div className="grid gap-2">{items.filter(i => i.unit === key).map((item, n) => <Exercise key={item.key} item={item} n={n + 1} selected={key === unit && item.key === check} />)}</div>
      </section>)}
  </section>
}

function Exercise({ item, n, selected }: { item: GuideItem; n: number; selected: boolean }) {
  return <details className="panel" open={selected || undefined}>
    <summary className="cursor-pointer font-semibold">{selected && <span className="bdg warn">Check to revisit</span>} {n}. {item.prompt}</summary>
    <div className="mt-3 grid gap-3">
      <p>{item.ask || "This exercise needs a reviewed walkthrough. Add the steps in Instructor notes."}</p>
      {item.hints.map((hint, i) => <details key={hint}><summary className="cursor-pointer text-accent">Hint {i + 1}</summary><p className="mt-1">{hint}</p></details>)}
      {item.solution && <details className="rounded-md border border-line bg-control p-3"><summary className="cursor-pointer font-semibold">Show solution</summary>
        <p className="my-3 whitespace-pre-wrap">{item.solution}</p><b>Verify together</b><p>{item.verify}</p>
      </details>}
    </div>
  </details>
}
