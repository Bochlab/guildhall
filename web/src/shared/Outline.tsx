import { ArrowRight, Check, Crosshair, ExternalLink, FileText, GraduationCap, Layers, ListChecks, type LucideIcon, Network } from "lucide-react"
import type { ReactNode } from "react"
import { Link } from "react-router"
import { Badge } from "@/components/ui"
import { KIND_WORD } from "@/lib/course"
import { day } from "@/lib/format"

// The outline of a Course, wherever it shows: as rows to act on (a Course's page, a Preview), and as lines beside or
// under something else (an activity, a release's package, a person's evidence).

const KIND: Record<string, [LucideIcon, string]> = {
  page: [FileText, "text-blue"], knowledge_check: [ListChecks, "text-violet"], quiz: [ListChecks, "text-violet"], flashcards: [Layers, "text-pink"], range: [Network, "text-orange"], publisher: [ExternalLink, "text-green"],
  course: [GraduationCap, "text-blue"], simulation: [Crosshair, "text-pink"],
}
/** The sign of what a unit is, in a color of its own; the words beside it say the same. */
export function KindSign({ kind }: { kind: string }) {
  const [Icon, color] = KIND[kind] ?? KIND.page
  return <span className={`grid size-7 flex-none place-items-center rounded-md border border-line bg-active ${color}`} aria-hidden><Icon className="size-4" /></span>
}

/** A Course, or a Range Unit, that the person passed. */
export function Passed({ at }: { at: string }) {
  return <><Badge tone="ok"><Check aria-hidden /> Passed</Badge> <span className="text-small text-muted">{day(at)}</span></>
}

/** What a unit that counts toward nothing is called: Practice for questions and cards, Optional for anything else. */
export const uncounted = (kind: string) => (["quiz", "knowledge_check", "flashcards"].includes(kind) ? "Practice" : "Optional")

/** Where a unit stands for a person: its rule met or not, apart from any result; or that it counts for nothing (satisfied
 * is then absent). Work never opened says nothing, where started says so. at is when the rule was met. */
export function UnitState({ kind, satisfied, started, at }: { kind: string; satisfied?: boolean; started?: boolean; at?: string }) {
  if (satisfied) return <Badge tone="ok"><Check aria-hidden /> Done{at ? ` ${day(at)}` : ""}</Badge>
  if (satisfied === undefined) return <span className="text-small text-muted">{uncounted(kind)}</span>
  return started === undefined ? <Badge tone="dim">Not done</Badge> : started ? <Badge tone="info">Started</Badge> : null
}

/** One unit as a row to act on. next marks the one to take now; children are its facts and why it cannot be opened. */
export function OutlineRow({ id, n, of, kind, next = false, gem, title, to, what, state, actions, children }: {
  id?: string; n: number; of: number; kind?: string; next?: boolean; gem?: ReactNode; title: string; to?: string; what: ReactNode
  state?: ReactNode; actions?: ReactNode; children?: ReactNode
}) {
  return (
    <li id={id} className={`way relative items-center ${next ? "main" : ""} ${to ? "hover:bg-hover" : ""}`} aria-current={next ? "step" : undefined}>
      <span className="w-4 flex-none text-center text-muted"><span aria-hidden>{n}</span><span className="sr-only">Unit {n} of {of}</span></span>
      {kind && <KindSign kind={kind} />}
      <div className="grid min-w-[min(100%,12rem)] flex-1 gap-1">
        <h3 className="name">{to ? <Link to={to} className="opens">{title}</Link> : title}</h3>
        <p className="text-small text-muted">{what}</p>
        {children}
      </div>
      <div className="acts">{gem}{state}{actions}{to && <ArrowRight className="size-4 text-muted max-sm:hidden" aria-hidden />}</div>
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
          {l.kind !== "block" && <KindSign kind={l.kind} />}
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
