import { CalendarClock, UserPlus } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import type { RoleRun } from "@/api/types"
import { Avatar, Badge, Button, nameOf, ReadState } from "@/components/ui"
import { minute } from "@/lib/format"
import { isStaff } from "@/lib/sites"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { FaceOf } from "@/shared/Picker"
import { WhoWindow } from "@/shared/WhoRuns"

const STATE: Record<string, ["ok" | "warn" | "dim", string]> = { live: ["ok", "Live"], preparing: ["warn", "Preparing"], scheduled: ["dim", "Scheduled"], ended: ["dim", "Ended"] }

export const useRoleRuns = () => useLive<RoleRun[]>(["role-runs"], "/api/org/simulations")

/** Whether nobody but an Admin can run it any more, while it still goes on. */
export const orphan = (r: RoleRun) => r.state !== "ended" && !r.runners?.people.length

/** One Simulation of a Work Role: when it is and who runs it, and a way to name somebody. Who takes part is not here. */
export function RoleRunRow({ r, role }: { r: RoleRun; role?: boolean }) {
  const me = useMe()
  const [open, setOpen] = useState(false)
  const w = r.runners, lost = orphan(r), [tone, word] = r.cancelled ? ["dim", "Cancelled"] as const : STATE[r.state] ?? ["dim", r.state]
  const others = w?.people.filter((p) => p.id !== w.lead?.id) ?? []
  return (
    <li className="way">
      <span className="grid min-w-0 flex-[2_1_14rem] gap-1 [overflow-wrap:anywhere]">
        <span className="flex flex-wrap items-center gap-2"><b>{r.name}</b><Badge tone={tone}>{word}</Badge></span>
        <span className="flex flex-wrap items-center gap-1.5 text-small text-muted"><CalendarClock className="size-4" aria-hidden />{minute(r.startsAt)}{role && w?.role && ` · ${w.role}`}</span>
      </span>
      <span className="flex min-w-0 flex-[1_1_14rem] items-center gap-2">
        {lost ? <Badge tone="warn">Nobody to run it</Badge> : w?.lead ? <FaceOf p={w.lead} line="Leads it" /> : <Badge tone="warn">Nobody leads it</Badge>}
        {others.length > 0 && <span className="flex -space-x-1.5" title={others.map((p) => nameOf(p.email, p.name)).join(", ")}>{others.slice(0, 4).map((p) => <Avatar key={p.id} email={p.email} avatar={p.avatar} size={24} />)}<span className="sr-only">and {others.map((p) => nameOf(p.email, p.name)).join(", ")}</span></span>}
      </span>
      <span className="acts">
        {r.runs && <Button asChild variant="normal" size="sm"><Link to={"/teach/simulations?id=" + r.id}>Open in Teach<span className="sr-only">: {r.name}</span></Link></Button>}
        {w && r.state !== "ended" && <Button type="button" variant={lost ? "add" : "edit"} size="sm" onClick={() => setOpen(true)}>{lost ? <><UserPlus aria-hidden /> Name somebody</> : "Change who runs it"}<span className="sr-only">: {r.name}</span></Button>}
      </span>
      {open && w && <WhoWindow id={r.id} name={r.name} runners={w} staff={isStaff(me) && r.runs} onClose={() => setOpen(false)} />}
    </li>
  )
}

/** The Simulations of some Work Roles, those that nobody is left to run first. */
export function RoleRuns({ of }: { of: number }) {
  const list = useRoleRuns()
  const rows = (list.data ?? []).filter((r) => r.roleId === of).sort((a, b) => Number(orphan(b)) - Number(orphan(a)) || Number(a.state === "ended") - Number(b.state === "ended") || a.startsAt.localeCompare(b.startsAt))
  return (
    <section aria-labelledby="runs">
      <h2 id="runs" className="section-title mb-3">Simulations{rows.length > 0 && <span className="count">{rows.length}</span>}</h2>
      <ReadState query={list} what="Simulations of this role" />
      {list.data && (rows.length ? <ul className="rows">{rows.map((r) => <RoleRunRow key={r.id} r={r} />)}</ul> :
        <p className="panel none">None is planned for this role. Its trainers and Instructors schedule them in Teach.</p>)}
    </section>
  )
}
