import { useMutation, useQueryClient } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Class, ClassMove, Person } from "@/api/types"
import { Note } from "@/components/ui"

/** The Class a person is in, to change to another that whoever looks chooses for. */
export function ClassOf({ p, classes }: { p: Pick<Person, "id" | "email" | "classId" | "deleting">; classes: Class[] }) {
  const move = useMoveTo()
  return (
    <>
      <select aria-label={`Class of ${p.email}`} value={p.classId} disabled={move.isPending || p.deleting} onChange={(e) => move.mutate({ person: p.id, classId: Number(e.target.value) })}
        className="input">
        <option value={0}>No Class</option>
        {classes.filter((c) => c.yours || c.id === p.classId).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
      </select>
      {move.isError && <Note tone="bad" role="alert" className="mt-1 text-left">{move.error.message}</Note>}
    </>
  )
}

/** Moves a person to a Class, or to none with 0. */
export function useMoveTo() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ person, classId }: ClassMove & { person: number }) => api(`/api/people/${person}/class`, { classId } satisfies ClassMove),
    onSuccess: () => ["people", "classes", "class-progress", "assignments"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })),
  })
}
