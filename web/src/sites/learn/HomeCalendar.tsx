import { ChevronLeft, ChevronRight } from "lucide-react"
import { useKept } from "@/shared/place"
import { Link, useLocation } from "react-router"
import type { Simulation } from "@/api/types"
import { day, isoDay, kindOf, minute, until } from "@/lib/format"
import { assignmentFinished, calendarAgenda, hrefOf, monthDays, shiftMonth, type AssignmentDate } from "@/lib/home"

const monthYear = new Intl.DateTimeFormat("en", { timeZone: "UTC", month: "long", year: "numeric" })
const monthShort = new Intl.DateTimeFormat("en", { timeZone: "UTC", month: "short" })
const weekday = new Intl.DateTimeFormat("en", { timeZone: "UTC", weekday: "long" })
const WEEKDAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"]
type CalendarEntry = { source?: AssignmentDate; date: string; id: string; at?: string; title: string; href: string; detail: string; finished?: boolean; shown?: boolean }

export function HomeCalendar({ dates, today, simulations = [], full = false, partial, represented }: {
  simulations?: Simulation[]; dates: AssignmentDate[]; today: string; full?: boolean; partial?: boolean; represented?: Set<number>
}) {
  const params = new URLSearchParams(useLocation().search)
  const when = full ? params.get("day") || params.get("month") || "" : ""
  const valid = /^\d{4}-(0[1-9]|1[0-2])(-[0-3]\d)?$/.test(when)
  const thisMonth = today.slice(0, 7)
  const [view, set] = useKept("calendar", { month: valid ? when.slice(0, 7) : "", selected: valid && when.length === 10 ? when : "" })
  const month = view.month || thisMonth
  const chosen = view.selected
  const monthTitle = monthYear.format(Date.parse(`${month}-01`))
  const days = monthDays(month)
  const events: CalendarEntry[] = dates.map(source => {
    const { day: date, assignment: a, kinds } = source
    return { source, date, id: "assignment-" + a.id, href: hrefOf(a), title: a.title,
      detail: kindOf(a) + " " + kinds.join(" and "), finished: assignmentFinished(a), shown: represented?.has(a.id) }
  })
  for (const s of simulations) {
    if (s.cancelled || s.state === "live") continue
    events.push({ date: isoDay(s.startsAt), id: "simulation-" + s.id, at: s.startsAt, title: s.name, href: "/simulations#simulation-" + s.id,
      detail: `${s.previousStart ? "Rescheduled" : "Simulation"} · ${minute(s.startsAt)} ${until(s.startsAt).split(" ").pop()} · Run ${s.id}` })
  }
  const counts = new Map<string, number>()
  const sessions = new Set<string>()
  for (const event of events) {
    counts.set(event.date, (counts.get(event.date) ?? 0) + 1)
    if (event.at) sessions.add(event.date)
  }
  const localToday = isoDay(new Date())
  const included = new Set(calendarAgenda(dates, today, month, chosen, !!view.month))
  const agenda = events.filter(e => e.source ? included.has(e.source) : chosen ? e.date === chosen : view.month ? e.date.startsWith(month) : e.date >= localToday)
    .sort((a,b) => a.date.localeCompare(b.date) || (a.at ? Date.parse(a.at) : 0) - (b.at ? Date.parse(b.at) : 0) || a.id.localeCompare(b.id))
  const seen = new Set<string>()
  const preview = full ? [] : agenda.filter(e => {
    if (e.shown || seen.has(e.id)) return false
    seen.add(e.id)
    return true
  })
  const [limit, show] = useKept("schedule-limit", 5)
  const visible = full ? agenda.slice(0, limit) : preview.slice(0, 2)
  const [calendar, toggle] = useKept("show-month", !!when)
  const move = (offset: number) => set({ month: shiftMonth(month, offset), selected: "" })
  return (
    <section className={full ? "home-schedule full-agenda" : "home-box home-schedule"} aria-label="Assignment calendar">
      {full && <button className="schedule-toggle" aria-expanded={calendar} aria-controls="month-grid"
        onClick={() => toggle(!calendar)}>{calendar ? "Hide calendar" : "Choose a date"}</button>}
      <div id="month-grid" hidden={full && !calendar}>
        <div className="flex items-center justify-between gap-1.5">
          <h2 id="home-month" className="text-lead font-bold" aria-live="polite">{monthTitle}</h2>
          <div className="flex shrink-0">
            <button type="button" className="home-month-arrow" aria-label="Previous month" onClick={() => move(-1)}><ChevronLeft aria-hidden /></button>
            <button type="button" className="home-month-arrow" aria-label="Next month" onClick={() => move(1)}><ChevronRight aria-hidden /></button>
          </div>
        </div>
        <table className="home-month" aria-labelledby="home-month">
          <thead><tr>{WEEKDAYS.map((name) => (
            <th key={name} scope="col"><span className="sr-only">{name}</span><span aria-hidden>{name.slice(0, 2)}</span></th>
          ))}</tr></thead>
          <tbody>
            {Array.from({ length: days.length / 7 }, (_, week) => (
              <tr key={week}>{days.slice(week * 7, week * 7 + 7).map((date, i) => {
                if (!date) return <td key={i} />
                const number = Number(date.slice(8))
                const count = counts.get(date)
                const current = date === today ? "date" : undefined
                return (
                  <td key={date}>
                    {count ? (
                      <button type="button" className="home-date" aria-current={current} aria-pressed={chosen === date}
                        aria-controls="home-agenda" aria-label={`${day(date)}, ${count} ${sessions.has(date) ? "scheduled" : count === 1 ? "assignment" : "assignments"}`}
                        onClick={() => set({ ...view, selected: chosen === date ? "" : date })}>{number}</button>
                    ) : <time className="home-date" aria-current={current} dateTime={date}>{number}</time>}
                  </td>
                )
              })}</tr>
            ))}
          </tbody>
        </table>
        <div className="flex flex-wrap justify-between gap-2 text-small font-semibold text-accent">
          {full ? <>
            <button className="cursor-pointer hover:underline" onClick={() => set({ month: "", selected: "" })}>Full schedule</button>
            <button className="cursor-pointer hover:underline" onClick={() => set({ month, selected: "" })}>View month</button>
          </> : <>
            <Link to="/learning/agenda">Full schedule</Link>
            <Link to={`/learning/agenda?month=${month}`}>View month</Link>
            {chosen && <Link to={`/learning/agenda?day=${chosen}`}>Open {day(chosen)}</Link>}
          </>}
        </div>
      </div>
      <div id="home-agenda" className="min-w-0">
        <h3 className="section-title mb-3" aria-live="polite">{chosen ? day(chosen) : view.month ? monthTitle : "Coming up"}</h3>
        {visible.length > 0 && <ul className="grid gap-3">
          {visible.map(e => <li key={e.date + e.id} className="flex min-w-0 items-center gap-3">
            <time className="home-agenda-date" dateTime={e.date} aria-hidden>
              <span className="block text-count font-semibold uppercase tracking-wider text-muted">{monthShort.format(Date.parse(e.date))}</span>
              {Number(e.date.slice(8))}
            </time>
            <Link className="home-agenda-link min-w-0 text-ui [overflow-wrap:anywhere]" to={e.href}>
              <b>{e.title}</b>
              <span className="block text-count text-muted">{!e.at && <span className="sr-only">{day(e.date)}, </span>}{e.detail}{!e.at && " · " + weekday.format(Date.parse(e.date))}{e.finished && " · No action due"}</span>
            </Link>
          </li>)}
        </ul>}
        {!full && agenda.some(e => e.shown) && <p className="mt-2 text-small text-muted">Dates for work above are marked on the calendar.</p>}
        {full && visible.length < agenda.length && <button className="chip mt-3" onClick={() => show(limit + 5)}>Show more dates</button>}
        {partial && <p className="text-small text-muted">Simulation dates are unavailable.</p>}
        {!partial && !agenda.length && <p className="text-small text-muted">{chosen || view.month ? "No dates here." : "No upcoming dates."}</p>}
      </div>
    </section>
  )
}
