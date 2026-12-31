import { useMutation, useQueryClient } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Class, ClassLearner, Person } from "@/api/types"
import { Button, Note } from "@/components/ui"

/** The Classes a person learns in, to add to and take from as far as whoever looks chooses for them. */
export function ClassesOf({ p, classes }: { p: Pick<Person, "id" | "email" | "classIds" | "deleting">; classes: Class[] }) {
  const learn = useLearn()
  const busy = learn.isPending || p.deleting
  const others = classes.filter((c) => c.yours && !p.classIds.includes(c.id))
  return (
    <div className="grid gap-2">
      {p.classIds.length > 0 && (
        <ul className="grid gap-1.5" aria-label={`Classes of ${p.email}`}>
          {classes.filter((c) => p.classIds.includes(c.id)).map((c) => (
            <li key={c.id} className="flex items-center gap-2">
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{c.name}</span>
              {c.yours && <Button type="button" variant="danger" size="sm" disabled={busy} onClick={() => learn.mutate({ classId: c.id, personId: p.id, learns: false })}>Remove<span className="sr-only"> from {c.name}</span></Button>}
            </li>
          ))}
        </ul>
      )}
      {others.length > 0 && (
        <select aria-label={`Add ${p.email} to a Class`} value="" disabled={busy} onChange={(e) => learn.mutate({ classId: Number(e.target.value), personId: p.id, learns: true })} className="input">
          <option value="">{p.classIds.length ? "Add to another Class" : "Add to a Class"}</option>
          {others.map((c) => <option key={c.id} value={c.id}>{c.name}{c.instructors.some((x) => x.id === p.id) && " (teaches it now)"}</option>)}
        </select>
      )}
      {!p.classIds.length && !others.length && <span className="text-muted">No Class</span>}
      {learn.isError && <Note tone="bad" role="alert">{learn.error.message}</Note>}
    </div>
  )
}

/** Has a person learn in a Class, or learn there no more. Their other Classes stay as they are. */
export function useLearn() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ classId, ...req }: ClassLearner & { classId: number }) => api(`/api/classes/${classId}/learners`, req satisfies ClassLearner),
    onSuccess: () => ["people", "classes", "class-progress", "assignments"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })),
  })
}
