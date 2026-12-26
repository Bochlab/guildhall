import { createContext, type ReactNode, useContext, useEffect, useRef } from "react"
import { Link, useLocation } from "react-router"
import type { LearnCourse, LearnUnit } from "@/api/types"
import { outlineUnits, unitHref } from "@/lib/course"

/** The Course around the text shown, whose units a link such as [Take over the server](#take-over) leads to. Apart, each
 * opens a tab of its own: the text is beside a machine, whose page would end. */
export const Units = createContext<{ apart?: boolean; here: string; units: { key: string; title: string; to?: string }[] } | undefined>(undefined)

/** Where a link in a text led from: the unit read, at the link itself, so the way back ends where the person was. */
export type Read = { title: string; to: string }

/** A link in a text to another unit of its Course, by its key. One that cannot be opened now is plain
 * text, and a # that names no unit stays on the page. */
export function ToUnit({ unit, children }: { unit: string; children: ReactNode }) {
  const around = useContext(Units), at = around?.units.find((u) => u.key === unit), to = at?.to
  if (!at) return <a href={`#${unit}`}>{children}</a>
  if (to && around!.apart) return <a href={to} target="_blank" rel="noreferrer">{children}</a>
  return to ? <Way id={`to-${unit}`} to={to} from={around!.units.find((u) => u.key === around!.here)}>{children}</Way> : <>{children}</>
}

function Way({ id, to, from, children }: { id: string; to: string; from?: { title: string; to?: string }; children: ReactNode }) {
  const back = useLocation().hash === `#${id}`, a = useRef<HTMLAnchorElement>(null)
  useEffect(() => {
    if (!back) return
    a.current?.scrollIntoView({ block: "center" })
    a.current?.focus({ preventScroll: true })
  }, [back])
  return <Link ref={a} id={id} to={to} state={from?.to && { read: { title: from.title, to: `${from.to}#${id}` } satisfies Read }}>{children}</Link>
}

/** The units that the next step leaves out, as they count for nothing: said, so nobody has to find them. */
export function Also({ what, units }: { what: string; units?: { title: string; to: string }[] }) {
  if (!units?.length) return null
  return <p className="text-small text-muted">{what} {units.map((u, i) => <span key={u.to}>{i > 0 && ", "}<Link className="font-semibold text-accent underline" to={u.to}>{u.title}</Link></span>)}</p>
}

/** The units the way on leaves out as they count for nothing: those between here and the next step, or to the end when none
 * is left. A next step that comes earlier leaves out nothing. */
export function leftOut(c: Pick<LearnCourse, "id" | "slug" | "style" | "next" | "units">, here: LearnUnit) {
  const us = outlineUnits(c.units), at = us.findIndex((u) => u.key === here.key), next = c.next ? us.findIndex((u) => u.key === c.next!.unit) : us.length
  return us.slice(at + 1, Math.max(at + 1, next)).filter((u) => u.satisfied === undefined && !u.blocked && u.kind !== "publisher").map((u) => ({ title: u.title, to: unitHref(c, u, false, c.id) }))
}
