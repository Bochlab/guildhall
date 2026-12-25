import { ArrowRight, Check } from "lucide-react"
import type { ReactNode } from "react"
import { Link } from "react-router"
import { Badge } from "@/components/ui"
import { KIND_WORD } from "@/lib/course"
import { day } from "@/lib/format"

// The outline of a Course, wherever it shows: as rows to act on (a Course's page, a Preview), and as lines beside or
// under something else (an activity, a release's package, a person's evidence).

/** A Course, or a Range Unit, that the person passed. */
export function Passed({ at }: { at: string }) {
  return <><Badge tone="ok"><Check aria-hidden /> Passed</Badge> <span className="text-small text-muted">{day(at)}</span></>
}

/** Where a unit stands for a person: its rule met or not, apart from any result; or that it counts for nothing (satisfied
 * is then absent). Work never opened says nothing, where started says so. at is when the rule was met. */
export function UnitState({ kind, satisfied, started, at }: { kind: string; satisfied?: boolean; started?: boolean; at?: string }) {
  if (satisfied) return <Badge tone="ok"><Check aria-hidden /> Done{at ? ` ${day(at)}` : ""}</Badge>
  // What counts toward nothing says so: Practice for questions, Optional for anything else.
  if (satisfied === undefined) return <span className="text-small text-muted">{["quiz", "knowledge_check", "flashcards"].includes(kind) ? "Practice" : "Optional"}</span>
  return started === undefined ? <Badge tone="dim">Not done</Badge> : started ? <Badge tone="info">Started</Badge> : null
}

/** One unit as a row to act on. next marks the one to take now; children are its facts and why it cannot be opened. */
export function OutlineRow({ id, n, of, next = false, gem, title, to, what, state, actions, children }: {
  id?: string; n: number; of: number; next?: boolean; gem?: ReactNode; title: string; to?: string; what: ReactNode
  state?: ReactNode; actions?: ReactNode; children?: ReactNode
}) {
  return (
    <li id={id} className={`way relative items-center ${next ? "main" : ""} ${to ? "hover:bg-hover" : ""}`} aria-current={next ? "step" : undefined}>
      <span className="w-4 flex-none text-center text-muted"><span aria-hidden>{n}</span><span className="sr-only">Unit {n} of {of}</span></span>
      {gem}
      <div className="grid min-w-[min(100%,12rem)] flex-1 gap-1">
        <h3 className="text-body font-bold">{to ? <Link to={to} className="opens">{title}</Link> : title}</h3>
        <p className="text-small text-muted">{what}</p>
        {children}
      </div>
      <div className="acts">{state}{actions}{to && <ArrowRight className="size-4 text-muted max-sm:hidden" aria-hidden />}</div>
    </li>
  )
}

/** A unit as a line: what it is, and beside it where it stands or what it takes. */
export type OutlineLine = { key: string; kind: string; title: string; to?: string; here?: boolean; depth?: number; note?: ReactNode; state?: ReactNode }

export function OutlineLines({ label, lines }: { label: string; lines: OutlineLine[] }) {
  return (
    <ol className="grid" aria-label={label}>
      {lines.map((l) => (
        <li key={l.key} aria-current={l.here || undefined} style={l.depth ? { paddingLeft: `${8 + Math.min(l.depth, 4) * 14}px` } : undefined}
          className={`flex flex-wrap items-center gap-x-2 gap-y-0.5 border-t border-line px-2 py-1.5 text-small first:border-t-0 ${l.here ? "bg-control text-ink" : ""}`}>
          <span className="min-w-0 flex-[1_1_9rem] [overflow-wrap:anywhere]">
            {l.to && !l.here ? <Link to={l.to} className="font-semibold hover:underline">{l.title}</Link> : <span className="font-semibold">{l.title}</span>}
            <span className="block text-small text-muted">{(l.depth ?? 0) > 4 && `Level ${l.depth} · `}{KIND_WORD[l.kind] ?? "Activity"}</span>
          </span>
          {l.note && <span className="text-small text-muted">{l.note}</span>}
          {l.state}
        </li>
      ))}
    </ol>
  )
}
