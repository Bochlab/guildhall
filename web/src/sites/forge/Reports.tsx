import { useQuery } from "@tanstack/react-query"
import { Pencil } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { api } from "@/api/client"
import type { LearnerReport, LearnerReports, ReportClose } from "@/api/types"
import { Badge, Button, Input, Label, Loading, Note, ReadError } from "@/components/ui"
import { Window } from "@/components/Window"
import { REPORT } from "@/lib/course"
import { minute } from "@/lib/format"
import { useForgeAct } from "./act"

/** What learners reported on a Course, by unit: each open until an Author closes it, whatever is released meanwhile. */
export default function Reports({ at, onUnit, onClose }: { at: string; onUnit: (key: string) => void; onClose: () => void }) {
  const q = useQuery({ queryKey: ["forge", "reports", at], queryFn: () => api<LearnerReports>(`${at}/reports`) })
  const byUnit = new Map<string, LearnerReport[]>()
  for (const r of q.data?.open ?? []) byUnit.set(r.unit, [...(byUnit.get(r.unit) ?? []), r])
  const units = [...byUnit.values()]
  // Closing one takes its form away: the focus goes to those left.
  const rest = useRef<HTMLDivElement>(null)
  const open = q.data?.open.length
  useEffect(() => { if (document.activeElement === document.body) rest.current?.focus() }, [open])
  return (
    <Window side title="Learners' reports" line="What learners say is unclear, wrong or out of date. It comes without names, and a new release closes none." onClose={onClose}>
      {q.isError && <ReadError what="The reports" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} stale={!!q.data} className="mt-3" />}
      {q.isPending && <Loading what="the reports" />}
      <div ref={rest} tabIndex={-1} role="group" aria-label="Open reports" className="outline-none">
      {q.data && units.length === 0 && <Note tone="ok" className="mt-3">No report is open.</Note>}
      {units.map((list) => (
        <section key={list[0].unit} aria-labelledby={"unit-" + list[0].unit} className="mt-4.5">
          <div className="mb-1 flex flex-wrap items-center gap-x-3 gap-y-1">
            <h3 id={"unit-" + list[0].unit} className="min-w-0 flex-1 text-body font-bold [overflow-wrap:anywhere]">{list.at(-1)!.title}</h3>
            <Button type="button" variant="plain" size="sm" onClick={() => onUnit(list[0].unit)}><Pencil aria-hidden /> Open the unit<span className="sr-only"> {list.at(-1)!.title}</span></Button>
          </div>
          <ul aria-label={"Reports on " + list.at(-1)!.title}>{list.map((r) => <Open key={r.id} r={r} at={at} />)}</ul>
        </section>
      ))}
      </div>
      {!!q.data?.closed.length && (
        <details className="mt-5 text-small">
          <summary className="cursor-pointer font-semibold">Closed</summary>
          <ul className="mt-1.5">
            {q.data.closed.map((r) => (
              <li key={r.id} className="border-t border-line py-2 [overflow-wrap:anywhere]">
                <p><b>{r.title}</b>, release {r.version}: {REPORT[r.kind].toLowerCase()}{r.note && `. ${r.note}`}</p>
                <p className="text-muted">{r.reason} · {r.closedBy}, {minute(r.closedAt!)}</p>
              </li>
            ))}
          </ul>
        </details>
      )}
    </Window>
  )
}

function Open({ r, at }: { r: LearnerReport; at: string }) {
  const [closing, setClosing] = useState(false)
  const close = useForgeAct((reason: string) => api(`${at}/reports/${r.id}/close`, { reason } satisfies ReportClose))
  const id = "reason-" + r.id
  return (
    <li className="border-t border-line py-2.5">
      <p className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-small text-muted"><Badge tone="warn">{REPORT[r.kind]}</Badge> release {r.version}, {minute(r.at)}</p>
      {r.note && <p className="mt-1.5 [overflow-wrap:anywhere]">{r.note}</p>}
      {closing ? (
        <form className="mt-2" onSubmit={(e) => { e.preventDefault(); close.mutate(String(new FormData(e.currentTarget).get("reason"))) }}>
          <Label htmlFor={id} className="mb-1.5 text-small font-semibold">Why do you close it?</Label>
          <Input id={id} name="reason" required maxLength={500} autoFocus placeholder="Fixed in the next release" />
          {close.isError && <p role="alert" className="mt-2 text-small text-danger">{close.error.message}</p>}
          <div className="mt-2 flex gap-2">
            <Button type="submit" variant="normal" size="sm" disabled={close.isPending}>{close.isPending ? "Closing..." : "Close report"}</Button>
            <Button type="button" variant="plain" size="sm" disabled={close.isPending} onClick={() => setClosing(false)}>Cancel</Button>
          </div>
        </form>
      ) : <Button type="button" variant="normal" size="sm" className="mt-2" onClick={() => setClosing(true)}>Close it<span className="sr-only">: {r.note || REPORT[r.kind]}</span></Button>}
    </li>
  )
}
