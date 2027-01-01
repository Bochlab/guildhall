import { Link } from "react-router"
import type { RoleEvent } from "@/api/types"
import { nameOf } from "@/components/ui"
import { day } from "@/lib/format"

/** Each decision as its own line says it, as a sentence about somebody does, and what comes before whoever decided. */
const SAYS: Record<string, [alone: string, did: string, how?: string]> = {
  requested: ["Asked for it", "asked for"], withdrawn: ["Took back the request", "took back the request for"], approved: ["Approved", "is in", "approved by"], assigned: ["Put in the role", "is in", "put there by"],
  declined: ["Declined", "was declined for", "by"], ended: ["Ended", "left", "ended by"], qualified: ["Qualified", "is Qualified as", "recorded by"],
  book_requested: ["Asked for the Skillbook", "asked for the Skillbook of"], book_withdrawn: ["Took back asking for the Skillbook", "no longer asks for the Skillbook of"], book_opened: ["Skillbook opened", "works on the Skillbook of", "opened by"],
  book_declined: ["Skillbook not opened yet", "has to wait for the Skillbook of", "said by"], submitted: ["Submitted", "submitted the Skillbook of"], returned: ["Sent back", "got back the Skillbook of", "sent by"], certified: ["Certified", "is certified as", "by"],
}

// The same about several people at once, where the words differ.
const MANY: [RegExp, string][] = [[/^is /, "are "], [/^was /, "were "], [/^works /, "work "], [/^no longer asks /, "no longer ask "], [/^has /, "have "]]

/** What a decision says of whom it is about, and what comes before whoever decided. */
export function says(kind: string, many = false): [does: string, how?: string] {
  const [, does, how] = SAYS[kind] ?? [kind, kind]
  return [many ? MANY.reduce((s, [one, all]) => s.replace(one, all), does) : does, how]
}

/** One decision about a Work Role, in words. */
export function Event({ e, alone }: { e: RoleEvent; alone?: boolean }) {
  const by = e.byEmail ? nameOf(e.byEmail, e.byName) : "", [word, did, how] = SAYS[e.kind] ?? [e.kind, e.kind]
  return (
    <span className="min-w-0 [overflow-wrap:anywhere]">
      {alone ? <b>{word}</b>
        : <><b>{e.person ? nameOf(e.person.email, e.person.name) : "Somebody"}</b> {did} {e.role && <Link to={`/org/qualifications/${e.role.id}`} className="font-semibold hover:text-accent">{e.role.name}</Link>}</>}
      <span className="block text-small text-muted">{how && by && <span title={e.byEmail}>{alone ? `by ${by}` : `${how} ${by}`}, </span>}{day(e.at)}{e.reason && <>. “{e.reason}”</>}</span>
    </span>
  )
}
