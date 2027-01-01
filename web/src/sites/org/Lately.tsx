import { Award, BadgeCheck, BookOpen, CircleX, Clock, LogOut, type LucideIcon, MessageCircleQuestion, Send, Undo2, UserCheck } from "lucide-react"
import { Fragment, type ReactNode } from "react"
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

/** Decisions of one day that say the same are one line: about several people in one Work Role, or about one of them in
 * several. What somebody did themself, such as asking, says the same whoever did it. */
export function folded(events: RoleEvent[]) {
  const by = (list: RoleEvent[][], key: (e: RoleEvent) => string) => {
    const out: RoleEvent[][] = [], at = new Map<string, RoleEvent[]>()
    for (const line of list) {
      const [e] = line, k = `${isoDay(e.at)} ${e.kind} ${e.byEmail === e.person?.email ? "" : e.byEmail} ${e.reason} ${key(e)}`, had = at.get(k)
      if (line.length > 1 || !e.person || !e.role) out.push(line)
      else if (had && !had.some((x) => x.person?.id === e.person?.id && x.role?.id === e.role?.id)) had.push(e)
      else { out.push(line); at.set(k, line) }
    }
    return out
  }
  return by(by(events.map((e) => [e]), (e) => `role ${e.role?.id}`), (e) => `person ${e.person?.id}`)
}

/** Each thing once, in the order they came. */
const once = <T extends { id: number }>(list: (T | undefined)[]) => [...new Map(list.flatMap((x) => x ?? []).map((x) => [x.id, x])).values()]
const listed = (parts: ReactNode[]) => parts.map((x, i) => <Fragment key={i}>{i > 0 && (i === parts.length - 1 ? " and " : ", ")}{x}</Fragment>)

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
  const [e] = line, who = once(line.map((x) => x.person)), roles = once(line.map((x) => x.role)), [does, how] = says(e.kind, who.length > 1)
  const [Icon, color] = SIGN[e.kind] ?? [Clock, "text-muted"], rest = who.length - 6
  return (
    <li className="way flex-nowrap items-start">
      <Icon className={`mt-1 size-5 flex-none ${color}`} aria-hidden />
      {who.length > 0 && <span className="flex flex-none -space-x-2" aria-hidden>{who.slice(0, 3).map((p) => <Avatar key={p.id} email={p.email} avatar={p.avatar} size={28} />)}</span>}
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        {who.length ? listed([...who.slice(0, 6).map((p) => <PersonLink key={p.id} p={p} />), ...(rest > 0 ? [`${rest} more`] : [])]) : <b>Somebody</b>} {does}{" "}
        {listed(roles.map((r) => <Link key={r.id} to={qualificationPath(r.id)} className="font-semibold hover:text-accent">{r.name}</Link>))}
        {how && e.byEmail && <span className="text-small text-muted">, {how} {nameOf(e.byEmail, e.byName)}</span>}
        {e.reason && <q className="mt-1 block border-l-2 border-border pl-2.5 text-small text-muted [quotes:none]">{e.reason}</q>}
      </span>
      <time dateTime={e.at} className="mt-0.5 flex-none font-mono text-small text-muted">{minute(e.at).slice(-5)}</time>
    </li>
  )
}
