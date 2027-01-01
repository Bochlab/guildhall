import { useMutation, useQueryClient } from "@tanstack/react-query"
import { type ReactNode, useEffect, useState } from "react"
import { api } from "@/api/client"
import type { Change, ChangeRequest } from "@/api/types"
import { Badge, Button, Input, Label, Loading, nameOf, Note } from "@/components/ui"
import { people } from "@/lib/course"
import { Window } from "@/components/Window"
import { Cell, NoCell, Table } from "./Listing"
import { Who } from "./PeopleTable"

/** What one thing would do to each of several people, before it does: who is, who will be, and who cannot. The server reads
 * each person again on the confirmation, and one who changed meanwhile is left alone and shown, to be looked at once more. */
export function Review({ title, line, action, url, req, chosen, reason, refresh, onClose, onDone, children }: {
  title: string; line?: ReactNode; action: string; url: string; req: Pick<ChangeRequest, "do" | "targetId">; chosen: number[]
  /** asks for a reason, which the record keeps */
  reason?: string
  /** what is read again afterwards */
  refresh: string[]; onClose: () => void; onDone?: (changed: number[]) => void; children?: ReactNode
}) {
  const qc = useQueryClient()
  const [who, setWho] = useState(chosen)
  const [why, setWhy] = useState("")
  const plan = useMutation({ mutationFn: (ids: number[]) => api<Change[]>(url, { ...req, check: true, people: ids.map((id) => ({ id })) } satisfies ChangeRequest) })
  const go = useMutation({
    mutationFn: (list: Change[]) => api<Change[]>(url, { ...req, check: false, reason: why, people: list.map((c) => ({ id: c.id, seen: c.seen })) } satisfies ChangeRequest),
    onSuccess: (list) => { onDone?.(list.filter((c) => c.done).map((c) => c.id)) },
    onSettled: () => { for (const k of refresh) void qc.invalidateQueries({ queryKey: [k] }) },
  })
  const { mutate: read } = plan
  useEffect(() => { read(who) }, [read, who])
  const list = go.data ?? plan.data
  const ready = plan.data?.filter((c) => c.changes && !c.refused) ?? [], failed = go.data?.filter((c) => c.failed) ?? []
  const done = go.data?.filter((c) => c.done).length ?? 0, same = plan.data?.filter((c) => !c.changes && !c.refused).length ?? 0, cannot = plan.data?.filter((c) => c.refused).length ?? 0
  const again = () => { setWho(failed.map((c) => c.id)); go.reset() }
  return (
    <Window big title={title} busy={go.isPending} onClose={onClose} line={line}>
      <div className="mt-3 grid gap-3">
        {!go.data && children}
        {plan.isPending && <Loading what="what this would change" />}
        {plan.isError && <Note tone="bad" role="alert">{plan.error.message}</Note>}
        {list && (
          <p role="status" className="font-semibold">
            {go.data ? `${people(done)} changed${failed.length ? `, ${failed.length} not` : ""}.`
              : [ready.length ? `${people(ready.length)} will change` : "Nobody would change", same > 0 && `${same} ${same === 1 ? "is" : "are"} as wanted already`, cannot > 0 && `${cannot} cannot`].filter(Boolean).join(", ") + ". Nothing is changed yet."}
          </p>
        )}
        {list && (
          <div className="max-h-[50dvh] overflow-y-auto">
            <Table label="What changes" head={["Person", "Now", go.data ? "Result" : "Then", "Note"]}>
              {list.map((c) => (
                <tr key={c.id}>
                  <td><Who email={c.email || "erased person"} avatar={c.avatar} name={c.email ? nameOf(c.email, c.name) : "Nobody"} /></td>
                  <Cell label="Now"><span className="text-muted">{c.now || "-"}</span></Cell>
                  <Cell label={go.data ? "Result" : "Then"}>
                    {c.failed || c.refused ? <Badge tone="bad">{go.data ? "Not changed" : "Cannot"}</Badge> : go.data ? c.done ? <Badge tone="ok">{c.then}</Badge> : <span className="text-muted">Unchanged</span> : c.changes ? <b>{c.then}</b> : <span className="text-muted">Unchanged</span>}
                  </Cell>
                  {c.why ? <Cell label="Note">{c.why[0].toUpperCase() + c.why.slice(1)}</Cell> : <NoCell />}
                </tr>
              ))}
            </Table>
          </div>
        )}
        {reason && !go.data && ready.length > 0 && (
          <div><Label htmlFor="change-why" className="mb-1.5 text-small font-semibold">{reason}</Label><Input id="change-why" value={why} maxLength={500} autoComplete="off" onChange={(e) => setWhy(e.target.value)} /></div>
        )}
        {go.isError && <Note tone="bad" role="alert">{go.error.message}</Note>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant={go.data && !failed.length ? "primary" : "plain"} disabled={go.isPending} onClick={onClose}>{go.data ? "Close" : "Cancel"}</Button>
          {failed.length > 0 && <Button type="button" onClick={again}>Look at {failed.length === 1 ? "them" : `the ${failed.length}`} again</Button>}
          {!go.data && <Button type="button" disabled={!ready.length || go.isPending || plan.isPending} onClick={() => go.mutate(ready)}>{action}{ready.length > 0 && ` ${people(ready.length)}`}</Button>}
        </div>
      </div>
    </Window>
  )
}
