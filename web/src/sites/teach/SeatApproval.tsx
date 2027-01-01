import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Check, PenLine } from "lucide-react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { RunItem, SeatApproval, SignReply, SignRequest, Simulation, SimulationSeat } from "@/api/types"
import { Badge, Button, nameOf, Note } from "@/components/ui"
import { day } from "@/lib/format"
import { inBrief } from "@/lib/roles"
import { useAgain } from "@/shared/again"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"

/** The line items of Skillbooks that participants can have signed on this run, for a trainer of theirs. */
export function useRunItems(sim: Simulation) {
  const trains = !!useMe()?.roles.includes("trainer")
  return useLive<RunItem[]>(["work-role", "run", sim.id], `/api/org/simulations/${sim.id}/items`, { enabled: trains && !sim.cancelled && (sim.state === "live" || sim.state === "ended") }).data ?? []
}

/** Whether what a participant did counts for the Work Roles that ask for this Simulation, and what of their Skillbook it
 * shows. To approve is for whoever runs it, to sign for a trainer of the Work Role, and neither for oneself. */
export function Approval({ sim, seat, items }: { sim: Simulation; seat: SimulationSeat; items: RunItem[] }) {
  const me = useMe(), again = useAgain(), qc = useQueryClient(), name = nameOf(seat.email!, seat.name), own = me?.email === seat.email
  const approve = useMutation({
    mutationFn: (yes: boolean) => api(`/api/teach/simulations/${sim.id}/approve`, { personId: seat.personId!, approve: yes } satisfies SeatApproval),
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: ["simulations"] }), again()]),
  })
  const sign = useMutation({
    mutationFn: (x: RunItem) => api<SignReply>(`/api/work-roles/${x.roleId}/people/${x.person.id}/signatures`, { versionId: x.versionId, items: [{ id: x.id, meaning: x.meaning }], note: "", simulationId: sim.id } satisfies SignRequest),
    onSettled: again,
  })
  const error = approve.error ?? sign.error
  const took = !!seat.rangeId || !!seat.attempts?.length || !["unallocated", "cancelled", "", undefined].includes(seat.cleanup)
  if (!took && !seat.approvedAt) return null
  return (
    <div className="grid gap-2 border-t border-line pt-2.5 text-small">
      <div className="flex flex-wrap items-center justify-between gap-2">
        {seat.approvedAt ? <><span className="flex flex-wrap items-center gap-2"><Badge tone="ok"><Check aria-hidden />Approved</Badge><span className="text-muted">{day(seat.approvedAt)}</span></span>
          {!own && <Button size="sm" variant="plain" disabled={approve.isPending} onClick={() => approve.mutate(false)}>Take it back<span className="sr-only">: the approval of {name}</span></Button>}</>
          : own ? <span className="text-muted">Somebody else approves your own part.</span>
          : <><span className="min-w-0 flex-1 text-muted">Did they do what it is for? Then it counts for a Work Role that asks for it.</span><Button size="sm" variant="add" disabled={approve.isPending} onClick={() => approve.mutate(true)}><Check aria-hidden /> Approve<span className="sr-only"> what {name} did</span></Button></>}
      </div>
      {items.map((x) => (
        <div key={`${x.roleId} ${x.id}`} className="flex flex-wrap items-center justify-between gap-2">
          <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><Link className="font-semibold hover:text-accent" to={`/org/qualifications/${x.roleId}/people/${x.person.id}`}>Skillbook of {x.role}</Link><span className="line-clamp-2 text-muted">{inBrief(x.text)}</span></span>
          {x.signed ? <Badge tone="ok"><Check aria-hidden />Signed</Badge> : <Button size="sm" variant="normal" disabled={sign.isPending} onClick={() => sign.mutate(x)}><PenLine aria-hidden /> Sign<span className="sr-only"> it for {name}</span></Button>}
        </div>
      ))}
      {error && <Note tone="bad" role="alert">{error.message}</Note>}
    </div>
  )
}
