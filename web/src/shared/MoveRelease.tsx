import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { FileDiff, Users } from "lucide-react"
import { lazy, Suspense, useState } from "react"
import { api } from "@/api/client"
import type { Assignment, CourseFiles, CourseMove, CourseMoved } from "@/api/types"
import { Button, Loading, Note, ReadError } from "@/components/ui"
import { fileChanges } from "@/lib/fileChanges"
import { ConfirmWindow } from "@/components/Window"

const Changes = lazy(() => import("./Changes"))

const people = (n: number) => (n === 1 ? "1 person" : `${n} people`)

/** What a move did, in words. */
export function movedText(m: CourseMoved, version: number) {
  const kept = m.kept > 0 ? ` ${people(m.kept)} ${m.kept === 1 ? "stays" : "stay"} on the release they passed or sit an Exam on.` : ""
  return `Whoever starts from now on gets release ${version}.${m.moved > 0 ? ` ${people(m.moved)} who had started ${m.moved === 1 ? "moves" : "move"} to it, and their progress starts again.` : ""}${kept}`
}

/** An Assignment's newer release: that it is out, what it changed, and who gets it. */
export function NewerRelease({ a, locked }: { a: Assignment; locked: boolean }) {
  const [showing, setShowing] = useState(false)
  const [moving, setMoving] = useState(false)
  const [moved, setMoved] = useState<{ m: CourseMoved; version: number }>()
  const n = a.newer
  return (
    <>
      <div role="status">{moved && <Note tone="ok" className="mb-4">{movedText(moved.m, moved.version)}</Note>}</div>
      {n && (
        <section aria-labelledby="newer-title" className="panel mb-4.5">
          <h2 id="newer-title" className="section-title mb-2">A newer release is out: release {n.version}</h2>
          <p className="mb-3 text-small">This Assignment gives release {a.version}, and nobody moves by itself. Look at what changed, then decide who gets release {n.version}.</p>
          <div className="flex flex-wrap gap-2">
            <Button variant="normal" aria-expanded={showing} onClick={() => setShowing(!showing)}><FileDiff aria-hidden /> {showing ? "Hide what changed" : "See what changed"}</Button>
            <Button variant="normal" disabled={locked} onClick={() => setMoving(true)}><Users aria-hidden /> Give people release {n.version}</Button>
          </div>
          {showing && a.courseId && <div className="mt-4"><CourseChanges from={a.courseId} to={n.courseId} /></div>}
        </section>
      )}
      {moving && n && <MoveWindow courseId={n.courseId} version={n.version} title={a.title} assignment={a.id} what="this Assignment" onDone={(m) => { setMoved({ m, version: n.version }); setMoving(false); setShowing(false) }} onCancel={() => setMoving(false)} />}
    </>
  )
}

/** What differs between two releases of a Course. */
function CourseChanges({ from, to }: { from: number; to: number }) {
  const read = (id: number) => ({ queryKey: ["course-files", id], queryFn: () => api<CourseFiles>(`/api/courses/${id}/files`) })
  const a = useQuery(read(from)), b = useQuery(read(to))
  const failed = [a, b].find((r) => r.isError)
  if (failed) return <ReadError what="What changed" error={failed.error} onRetry={() => { a.refetch(); b.refetch() }} retrying={a.isFetching || b.isFetching} />
  if (!a.data || !b.data) return <Loading what="what changed" />
  return (
    <Suspense fallback={<Loading what="what changed" />}>
      <Changes changes={fileChanges(a.data.files, b.data.files)} link={(path, side) => `/api/courses/${side === "before" ? from : to}/files/${path.split("/").map(encodeURIComponent).join("/")}`} />
    </Suspense>
  )
}

/** Asks who gets a Course's newest release, through one Assignment or, with assignment 0, all of them. */
export function MoveWindow({ courseId, version, title, assignment, what, onDone, onCancel }: {
  courseId: number; version: number; title: string; assignment: number; what: string; onDone: (m: CourseMoved) => void; onCancel: () => void
}) {
  const qc = useQueryClient()
  const [everyone, setEveryone] = useState(false)
  const move = useMutation({
    mutationFn: () => api<CourseMoved>(`/api/courses/${courseId}/move`, { assignmentId: assignment, everyone } satisfies CourseMove),
    onSuccess: onDone,
    onSettled: () => qc.invalidateQueries(),
  })
  const choice = (value: boolean, name: string, hint: string) => (
    <label className="flex items-start gap-2.5 rounded-md border border-line bg-control p-2.5">
      <input type="radio" name="who" className="mt-1" checked={everyone === value} onChange={() => setEveryone(value)} />
      <span><b className="block text-small">{name}</b><span className="text-small text-muted">{hint}</span></span>
    </label>
  )
  return (
    <ConfirmWindow title={`Who gets release ${version} of ${title}?`} action={move.isPending ? "Giving it..." : `Give release ${version}`} tone="primary" busy={move.isPending} onConfirm={() => move.mutate()} onCancel={onCancel}
      extra={
        <fieldset className="mt-3 grid gap-2">
          <legend className="sr-only">Who gets it</legend>
          {choice(false, "New people only", "Whoever has not started yet. Who started finishes on the release they have.")}
          {choice(true, "Everyone who has not passed", "Who started moves to it too, and their progress starts again: only work on the new release counts from then on. What they did on the older one stays on their record.")}
          {move.isError && <p role="alert" className="text-small text-danger">{move.error.message}</p>}
        </fieldset>
      }>
      <p>It counts for {what}. Who passed keeps their pass and their release, and a started Exam never moves.</p>
    </ConfirmWindow>
  )
}
