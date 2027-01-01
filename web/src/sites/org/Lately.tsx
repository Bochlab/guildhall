import { Award, BadgeCheck, BookOpen, CircleX, Clock, LogOut, type LucideIcon, MessageCircleQuestion, Send, Undo2, UserCheck } from "lucide-react"
import { Link } from "react-router"
import type { RoleEvent } from "@/api/types"
import { Avatar, nameOf } from "@/components/ui"
import { day, inDays, isoDay, minute } from "@/lib/format"
import { ShowMore } from "@/shared/Listing"
import { useKept } from "@/shared/place"
import { says } from "@/shared/RoleEvent"
import { PersonLink, qualificationPath } from "./parts"

const LINES = 8 // what shows at first

/** What each decision is: waiting gold, done green, over gray, said no red. The sentence says it too. */
const SIGN: Record<string, [LucideIcon, string]> = {
  requested: [MessageCircleQuestion, "text-gold"], book_requested: [MessageCircleQuestion, "text-gold"], submitted: [Send, "text-gold"], returned: [Undo2, "text-gold"],
  approved: [UserCheck, "text-green"], assigned: [UserCheck, "text-green"], qualified: [BadgeCheck, "text-green"], certified: [Award, "text-green"], book_opened: [BookOpen, "text-green"],
  declined: [CircleX, "text-danger"], book_declined: [CircleX, "text-danger"], ended: [LogOut, "text-muted"], withdrawn: [Undo2, "text-muted"], book_withdrawn: [Undo2, "text-muted"],
}

/** The same decision about several people, one after the other on one day, is one line with all of them. */
export function folded(events: RoleEvent[]) {
  const out: RoleEvent[][] = []
  for (const e of events) {
    const last = out.at(-1), one = last?.[0]
    if (one && one.kind === e.kind && one.role?.id === e.role?.id && one.byEmail === e.byEmail && one.reason === e.reason && isoDay(one.at) === isoDay(e.at) && e.person && last.every((x) => x.person && x.person.id !== e.person!.id)) last.push(e)
    else out.push([e])
  }
  return out
}

/** What was decided in the Work Roles of an Organization, day by day, the last first. */
export function Lately({ events }: { events: RoleEvent[] }) {
  const [max, setMax] = useKept("lately", LINES), lines = folded(events), today = isoDay(new Date())
  const days = new Map<string, RoleEvent[][]>()
  for (const line of lines.slice(0, max)) { const at = isoDay(line[0].at); days.set(at, [...days.get(at) ?? [], line]) }
  return (
    <>
      <div className="grid gap-4">
        {[...days].map(([at, list]) => (
          <section key={at} aria-label={`Decided on ${day(list[0][0].at)}`}>
            <h3 className="part mb-2">{at === today ? "Today" : inDays(at, today) === "yesterday" ? "Yesterday" : day(list[0][0].at)}</h3>
            <ul className="rows">{list.map((line, i) => <Line key={i} line={line} />)}</ul>
          </section>
        ))}
      </div>
      <ShowMore shown={Math.min(max, lines.length)} total={lines.length} step={20} onMore={() => setMax(max + 20)} />
    </>
  )
}

function Line({ line }: { line: RoleEvent[] }) {
  const [e] = line, who = line.flatMap((x) => x.person ?? []), [does, how] = says(e.kind, who.length > 1)
  const [Icon, color] = SIGN[e.kind] ?? [Clock, "text-muted"], rest = who.length - 6
  return (
    <li className="way flex-nowrap items-start">
      <Icon className={`mt-1 size-5 flex-none ${color}`} aria-hidden />
      {who.length > 0 && <span className="flex flex-none -space-x-2" aria-hidden>{who.slice(0, 3).map((p) => <Avatar key={p.id} email={p.email} avatar={p.avatar} size={30} />)}</span>}
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        {who.length ? who.slice(0, 6).map((p, i) => <span key={p.id}>{i > 0 && (i === who.length - 1 ? " and " : ", ")}<PersonLink p={p} /></span>) : <b>Somebody</b>}{rest > 0 && ` and ${rest} more`} {does}{" "}
        {e.role && <Link to={qualificationPath(e.role.id)} className="font-semibold hover:text-accent">{e.role.name}</Link>}
        <span className="block text-small text-muted">{how && e.byEmail && <>{how} {nameOf(e.byEmail, e.byName)}, </>}{minute(e.at).slice(-5)}</span>
        {e.reason && <q className="mt-1 block border-l-2 border-border pl-2.5 text-small text-muted [quotes:none]">{e.reason}</q>}
      </span>
    </li>
  )
}
