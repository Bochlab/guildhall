import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useState } from "react"
import { api } from "@/api/client"
import type { Simulation } from "@/api/types"
import { Input, Note } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"
import { until } from "@/lib/format"
import { base } from "./SimulationList"
import { localMinute, localStart } from "./schedule"

export type ScheduleReview = { op: "cancel" | "reschedule"; review?: string }

export function ChangeSchedule({ sim, decision, close }: { sim: Simulation; decision: ScheduleReview; close: () => void }) {
  const [when, setWhen] = useState(localMinute(new Date(sim.startsAt)))
  const startsAt = localStart(when)
  const cancel = decision.op === "cancel"
  const stale = decision.review !== sim.review
  const cache = useQueryClient()
  const save = useMutation({
    mutationFn: () => api(`${base}/${sim.id}/${decision.op}`, { review: decision.review, startsAt: cancel ? undefined : startsAt }),
    onSuccess: close,
    onSettled: () => cache.invalidateQueries({ queryKey: ["simulations"] }),
  })
  const allocated = sim.seats.filter(s => s.rangeId)
  const pending = allocated.filter(s => s.readiness === "preparing").length
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
  return <ConfirmWindow safeFirst title={cancel ? "Cancel Simulation?" : "Reschedule Simulation"}
    action={cancel ? "Cancel Simulation" : "Update invitations"} cancel="Keep Simulation"
    tone={cancel ? "danger" : "primary"} onCancel={close} busy={save.isPending}
    disabled={stale || !cancel && (!startsAt || when === localMinute(new Date(sim.startsAt)))}
    onConfirm={() => save.mutate()}
    extra={!cancel && !stale && <div className="mt-3 grid gap-2">
      <label className="grid gap-1">New start time<Input type="datetime-local" value={when} disabled={save.isPending} onChange={e => setWhen(e.target.value)} /></label>
      {startsAt ? <b className="text-green">{until(startsAt)} · {zone}</b> : <Note tone="warn">Choose a valid local time. Check for a clock change.</Note>}
    </div>}>
    <div className="grid gap-3 [overflow-wrap:anywhere]">
      <b>{sim.name}</b>
      {stale ? <Note tone="warn" role="alert">The schedule or roster changed. Close this window and review it again.</Note> : <>
        <p>Currently {until(sim.startsAt)} · {zone}</p>
        <div>
          <b>Notify in Learn ({sim.seats.length})</b>
          <ul className="max-h-32 overflow-auto">{sim.seats.map(s => <li key={s.personId}>{s.email}</li>)}</ul>
        </div>
        <p>Access has not been released. {allocated.length} Range{allocated.length !== 1 && "s"} allocated · {pending} preparing.</p>
        {cancel ? <>
          <p>Remove the calendar entry and replace each invitation with a cancellation notice.</p>
          {!!allocated.length && <Note tone="warn">Remove all allocated Ranges, including pending deployments. Unsaved VM changes will be lost. External connections may work until removal is confirmed.</Note>}
        </> : <>
          <p>Update the existing calendar entries. This does not release access or start new Ranges.</p>
          {!!allocated.length && <Note tone="warn">Keep existing Ranges and their original lifetimes. They may expire before the new start. Existing external connections may still reach them.</Note>}
        </>}
      </>}
      {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
    </div>
  </ConfirmWindow>
}
