import { Link } from "react-router"
import type { AssignedRange } from "@/api/types"
import { nameOf } from "@/components/ui"
import { timeLeft } from "@/lib/countdown"
import { StateBadge } from "@/shared/RangeState"

/** The Ranges a person in a table holds, each a way into it for who looks after it. at: the page the table is on. */
export function RangeLinks({ ranges, of, at, titled = true }: { ranges: AssignedRange[]; of: string; at: string; titled?: boolean }) {
  return (
    <ul className="grid gap-1">
      {ranges.map((r) => {
        const title = titled && <span className="[overflow-wrap:anywhere]">{r.title}</span>
        return (
          <li key={r.id} className="flex flex-wrap items-center gap-1.5">
            {r.yours ? (
              <Link to={`${at}/ranges/${r.id}`} className="flex flex-wrap items-center gap-1.5 text-accent hover:underline">
                <StateBadge state={r.state} />{title || "Open"}<span className="sr-only">: open {nameOf(of)}'s Range{!title && ` of ${r.title}`}</span>
              </Link>
            ) : <><StateBadge state={r.state} />{title && <span className="text-muted">{title}</span>}</>}
            {r.endsAt && <span className="text-muted">{timeLeft(Date.parse(r.endsAt) - Date.now())} left</span>}
          </li>
        )
      })}
    </ul>
  )
}
