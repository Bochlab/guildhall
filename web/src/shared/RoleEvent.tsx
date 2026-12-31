import { Link } from "react-router"
import type { RoleEvent } from "@/api/types"
import { nameOf } from "@/components/ui"
import { day } from "@/lib/format"

const DID: Record<string, string> = { requested: "asked for", withdrawn: "took back the request for", approved: "is in", assigned: "is in", declined: "was declined for", ended: "left" }
const HOW: Record<string, string> = { approved: "approved by", assigned: "put there by", declined: "by", ended: "ended by" }

/** One decision about a Work Role, in words. */
export function Event({ e, alone }: { e: RoleEvent; alone?: boolean }) {
  const by = e.byEmail ? nameOf(e.byEmail, e.byName) : ""
  return (
    <span className="min-w-0 [overflow-wrap:anywhere]">
      {alone ? <b>{({ requested: "Asked for it", withdrawn: "Took back the request", approved: "Approved", assigned: "Put in the role", declined: "Declined", ended: "Ended" } as Record<string, string>)[e.kind] ?? e.kind}</b>
        : <><b>{e.person ? nameOf(e.person.email, e.person.name) : "Somebody"}</b> {DID[e.kind] ?? e.kind} {e.role && <Link to={`/org/qualifications/${e.role.id}`} className="font-semibold hover:text-accent">{e.role.name}</Link>}</>}
      <span className="block text-small text-muted">{HOW[e.kind] && by && <span title={e.byEmail}>{alone ? `by ${by}` : `${HOW[e.kind]} ${by}`}, </span>}{day(e.at)}{e.reason && <>. “{e.reason}”</>}</span>
    </span>
  )
}
