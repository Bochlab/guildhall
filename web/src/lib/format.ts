import type { Assignment, MyAssignment } from "@/api/types"
import { plural, styleBadge } from "./course"

/** The local day of a time in the browser's zone as YYYY-MM-DD, to compare with the days of a window. */
export const isoDay = (t: string | Date) => new Date(t).toLocaleDateString("sv-SE")

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]

/** A day as people read it, 26 Dec, with its year when that is another than this one: of a time in the browser's zone, or
 * of a window's own day, YYYY-MM-DD. */
export function day(t: string | Date) {
  const [y, m, d] = (typeof t === "string" && t.length === 10 ? t : isoDay(t)).split("-").map(Number)
  return `${d} ${MONTHS[m - 1]}${y === new Date().getFullYear() ? "" : ` ${y}`}`
}

/** A day, YYYY-MM-DD, as people say it relative to today. */
export function inDays(day: string, today: string) {
  const n = Math.round((Date.parse(day) - Date.parse(today)) / 864e5)
  return n < -1 ? `${-n} days ago` : n === -1 ? "yesterday" : n === 0 ? "today" : n === 1 ? "tomorrow" : `in ${n} days`
}

/** A time to the minute in the browser's zone, as 26 Dec 14:05. */
export const minute = (t: string) => `${day(t)} ${new Date(t).toLocaleTimeString("sv-SE").slice(0, 5)}`

/** What the server says, with the instants in it as the times this browser shows. */
export const local = (text: string) => text.replace(/\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ/g, minute)

/** A time to the minute with its year and zone, for what must be done by then. */
export const until = (t: string) => `${new Date(t).toLocaleString("sv-SE").slice(0, 16)} ${new Date(t).toLocaleTimeString("en", { timeZoneName: "short" }).split(" ").pop()}`

/** So many bytes as people say it: 340 kB, 12 MB, 1.4 GB. */
export const size = (n: number) => (n >= 1 << 30 ? `${(n / (1 << 30)).toFixed(1)} GB` : n >= 1 << 20 ? `${Math.round(n / (1 << 20))} MB` : `${Math.ceil(n / 1024)} kB`)

/** How long something has waited, as people say it: 40 s, about 25 min, 3 h 10 min. */
export function waited(seconds: number) {
  if (seconds < 60) return `${seconds} s`
  if (seconds < 3600) return `about ${Math.round(seconds / 60)} min`
  const h = Math.floor(seconds / 3600), m = Math.floor((seconds % 3600) / 60)
  return `${h} h${m ? ` ${m} min` : ""}`
}

/** An Exam's days in words: the one day, or from the open day to the close day. */
export const days = (e: { opensOn: string; closesOn: string }) => (e.opensOn === e.closesOn ? day(e.opensOn) : `${day(e.opensOn)} to ${day(e.closesOn)}`)

/** What an Assignment gives, as its badge writes it: a Blueprint, or the Course's style. */
export const kindOf = (a: Pick<MyAssignment, "kind" | "style">) => (a.kind === "blueprint" ? "Range design" : a.kind === "campaign" ? "Campaign" : styleBadge(a.style)[0])

/** The window of an Assignment in words: when it opens and closes, and when it is due. */
export function windowText(a: Pick<Assignment, "opensOn" | "closesOn" | "dueOn">) {
  const count = (from: string, to: string) => Math.round((Date.parse(to) - Date.parse(from)) / 864e5) + 1
  const one = a.opensOn === isoDay(new Date()) ? "Today only" : `${day(a.opensOn)} only`
  const w = a.opensOn && a.opensOn === a.closesOn ? one : a.opensOn && a.closesOn ? `${day(a.opensOn)} to ${day(a.closesOn)} (${plural(count(a.opensOn, a.closesOn), "day")})` : a.opensOn ? `from ${day(a.opensOn)}` : a.closesOn ? `until ${day(a.closesOn)}` : ""
  return [w, a.dueOn && `due ${day(a.dueOn)}`].filter(Boolean).join(", ")
}
