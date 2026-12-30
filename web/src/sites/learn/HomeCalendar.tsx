import { ChevronLeft, ChevronRight } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import type { Simulation } from "@/api/types"
import { day, isoDay, kindOf, minute } from "@/lib/format"
import { calendarAgenda, hrefOf, monthDays, shiftMonth, type AssignmentDate } from "@/lib/home"

const monthYear = new Intl.DateTimeFormat("en", { timeZone: "UTC", month: "long", year: "numeric" })
const monthShort = new Intl.DateTimeFormat("en", { timeZone: "UTC", month: "short" })
const weekday = new Intl.DateTimeFormat("en", { timeZone: "UTC", weekday: "long" })
const WEEKDAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"]
const AGENDA_PREVIEW = 6

export function HomeCalendar({ dates, today, simulations = [] }: { simulations?: Simulation[]; dates: AssignmentDate[]; today: string }) {
  const thisMonth = today.slice(0, 7)
  const [browsing, setBrowsing] = useState<string>()
  const [selected, setSelected] = useState<string>()
  const month = browsing ?? thisMonth
  const monthTitle = monthYear.format(Date.parse(`${month}-01`))
  const days = monthDays(month)
  const counts = new Map<string, number>()
  for (const event of dates) counts.set(event.day, (counts.get(event.day) ?? 0) + 1)
  for (const s of simulations) {
    const date = isoDay(s.startsAt)
    counts.set(date, (counts.get(date) ?? 0) + 1)
  }
  const chosen = selected && counts.has(selected) && selected.startsWith(month) ? selected : undefined
  const agenda = calendarAgenda(dates, today, month, chosen)
  const sessions = simulations.filter(s => {
    const date = isoDay(s.startsAt)
    return chosen ? date === chosen : month === thisMonth ? date >= today : date.startsWith(month)
  }).sort((a, b) => a.startsAt.localeCompare(b.startsAt))
  const move = (offset: number) => {
    const next = shiftMonth(month, offset)
    setBrowsing(next === thisMonth ? undefined : next)
    setSelected(undefined)
  }
  return (
    <section className="home-box home-schedule" aria-label="Assignment calendar">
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
                      aria-controls="home-agenda" aria-label={`${day(date)}, ${count} ${simulations.some(s => isoDay(s.startsAt) === date) ? "scheduled" : count === 1 ? "assignment" : "assignments"}`}
                      onClick={() => setSelected(chosen === date ? undefined : date)}>{number}</button>
                  ) : <time className="home-date" aria-current={current} dateTime={date}>{number}</time>}
                </td>
              )
            })}</tr>
          ))}
        </tbody>
      </table>
      <div id="home-agenda">
        <h3 className="section-title mb-3" aria-live="polite">{chosen ? day(chosen) : month === thisMonth ? "Coming up" : "This month"}</h3>
        {sessions.map(s => <Link key={s.id} to={`/#simulation-${s.id}`} className="home-agenda-link mb-3 block [overflow-wrap:anywhere]">
          <b>{s.name}</b><span className="block text-small text-muted">Simulation · {minute(s.startsAt)}</span>
        </Link>)}
        {agenda.length ? (
          <>
            <AgendaList dates={agenda.slice(0, AGENDA_PREVIEW)} />
            {agenda.length > AGENDA_PREVIEW && (
              <details key={chosen ?? month} className="mt-2.5">
                <summary className="mb-2 text-small font-semibold text-accent">Show {agenda.length - AGENDA_PREVIEW} more</summary>
                <AgendaList dates={agenda.slice(AGENDA_PREVIEW)} />
              </details>
            )}
          </>
        ) : !sessions.length && <p className="text-small text-muted">{month === thisMonth ? "No upcoming assignment dates." : "No assignment dates this month."}</p>}
      </div>
    </section>
  )
}

function AgendaList({ dates }: { dates: AssignmentDate[] }) {
  return (
    <ul className="grid gap-3">
      {dates.map(({ day: date, assignment, kinds }) => {
        const time = Date.parse(date)
        return (
          <li key={`${date}/${assignment.id}`} className="flex min-w-0 items-center gap-3">
            <time className="home-agenda-date" dateTime={date} aria-hidden>
              <span className="block text-count font-semibold uppercase tracking-wider text-muted">{monthShort.format(time)}</span>
              {Number(date.slice(8))}
            </time>
            <div className="min-w-0 [overflow-wrap:anywhere]">
              <Link className="home-agenda-link text-ui font-semibold" to={hrefOf(assignment)}>{assignment.title}</Link>
              <div className="text-count text-muted"><span className="sr-only">{day(date)}, </span>{kindOf(assignment)} {kinds.join(" and ")} · {weekday.format(time)}</div>
            </div>
          </li>
        )
      })}
    </ul>
  )
}
