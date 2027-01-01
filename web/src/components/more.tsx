import { AlertTriangle, Check, ChevronDown, Copy, Eye, type LucideIcon, XCircle } from "lucide-react"
import { useState, type ReactNode } from "react"
import { Link } from "react-router"
import { minute } from "@/lib/format"
import { Badge, Button, RankGem, type Tone } from "./ui"

// What few need, folded. Apart from ui.tsx, as Learn and the Arena start without it.

/** Shows what few need of a whole list, such as the details of Checks that pass. */
export function ShowToo({ on, set, children }: { on: boolean; set: (on: boolean) => void; children: ReactNode }) {
  return <label className="inline-flex items-center gap-2 py-1.5 text-small"><input type="checkbox" className="size-4" checked={on} onChange={(e) => set(e.target.checked)} /> {children}</label>
}

/** A long ID or digest: its first characters, and at a press all of it as text to select. */
export function LongId({ id, what, keep = 12 }: { id: string; what: string; keep?: number }) {
  const [all, setAll] = useState(false)
  if (id.length <= keep) return <span className="font-mono">{id}</span>
  return (
    <span className="relative z-1 [overflow-wrap:anywhere]">
      {all && <span className="font-mono text-ink">{id} </span>}
      <button type="button" aria-expanded={all} onClick={() => setAll(!all)} className={`underline decoration-dotted underline-offset-4 hover:text-ink ${all ? "" : "font-mono"}`}>
        {all ? "Less" : id.slice(0, keep) + "..."}<span className="sr-only">, {what}</span>
      </button>
    </span>
  )
}

type Version = { id: number; version: string | number; status: string; submittedAt: string; submittedBy: string }

/** The versions of one Blueprint or Course, newest first, in its drawer: each opens there as it was recorded, so
 * the list itself shows the Blueprint or Course once. Nothing when there is only the one shown. */
export function Versions({ versions, current, onOpen, detail }: { versions: Version[]; current: number; onOpen: (id: number) => void; detail?: (id: number) => string }) {
  if (versions.length < 2) return null
  return (
    <section aria-labelledby="versions-title" className="mb-4 rounded-md border border-line bg-control px-3 py-2">
      <h2 id="versions-title" className="section-title mb-1.5">Versions</h2>
      <ul aria-label="Versions" className="grid gap-1">
        {versions.map((v) => (
          <li key={v.id} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 border-b border-line pb-1 text-small last:border-0 last:pb-0">
            <span className="w-16">v{v.version}</span>
            <StatusBadge status={v.status} />
            <span className="order-last min-w-0 basis-full text-small text-muted [overflow-wrap:anywhere]">
              {minute(v.submittedAt)} · {v.submittedBy || "unknown"}{detail && ` · ${detail(v.id)}`}
            </span>
            {v.id === current
              ? <span className="ml-auto px-2 text-small text-accent">Showing</span>
              : <Button size="sm" variant="plain" className="ml-auto" onClick={() => onOpen(v.id)}><Eye aria-hidden /> Open<span className="sr-only"> v{v.version}</span></Button>}
          </li>
        ))}
      </ul>
    </section>
  )
}

/** Moves an open menu into the page where it would stick out at the side, as on a phone. */
function inside(menu: HTMLElement) {
  const box = menu.lastElementChild as HTMLElement, at = menu.getBoundingClientRect(), edge = 8
  const left = Math.max(edge, Math.min(at.right, document.documentElement.clientWidth - edge) - box.offsetWidth)
  box.style.right = "auto"
  box.style.left = `${left - at.left}px`
}

/** What few need of a page, behind one button beside its title: ways in, exports and links. */
export function More({ label = "More", small, children }: { label?: ReactNode; small?: boolean; children: ReactNode }) {
  return (
    <details className="more" onToggle={(e) => { if (e.currentTarget.open) inside(e.currentTarget) }} onKeyDown={(e) => { if (e.key === "Escape" && e.currentTarget.open) { e.stopPropagation(); e.currentTarget.open = false; e.currentTarget.querySelector("summary")?.focus() } }}
      onClick={(e) => { if ((e.target as Element).closest("a, button")) e.currentTarget.open = false }}
      onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) e.currentTarget.open = false }}>
      <summary className={`btn normal ${small ? "sm" : ""}`}>{label}<ChevronDown aria-hidden /></summary>
      <div tabIndex={-1}>{children}</div>
    </details>
  )
}

/** A few numbers side by side, each with its word: how much something has, takes or costs. A number with a page of its own
 * opens it: to is where, and says the link's name in full. */
export const Stats = ({ of, live }: { of: [value: ReactNode, word: string, open?: { to: string; says: string }][]; live?: boolean }) => (
  <dl className="stats" aria-live={live ? "polite" : undefined}>{of.map(([value, word, open]) => <div key={word}><dt>{word}</dt><dd>{open ? <Link to={open.to} aria-label={open.says}>{value}</Link> : value}</dd></div>)}</dl>
)

/** One of a few ways to go on, as a card with what it means. The cards of one question share a name and stand in a fieldset. */
export function Choice({ name, title, checked, disabled, onPick, children }: { name: string; title: string; checked: boolean; disabled?: boolean; onPick: () => void; children?: ReactNode }) {
  return (
    <label className="choice">
      <input type="radio" name={name} checked={checked} disabled={disabled} onChange={onPick} />
      <span className="min-w-0 [overflow-wrap:anywhere]"><b className="block">{title}</b>{children && <span className="block text-small text-muted">{children}</span>}</span>
    </label>
  )
}

/** How a page shows the same things, such as as a list or as a drawing: a small switch beside what it changes, or in the
 * header of the page. The browser remembers it (lib/kept.ts). */
export function Views<T extends string>({ all, on, onPick }: { all: Record<T, readonly [LucideIcon, string]>; on: T; onPick: (view: T) => void }) {
  return (
    <div className="pick" role="group" aria-label="Show as">
      {(Object.keys(all) as T[]).map((k) => { const [Icon, name] = all[k]; return <button key={k} type="button" aria-pressed={on === k} onClick={() => onPick(k)}><Icon aria-hidden /> {name}</button> })}
    </div>
  )
}

/** The Rank filter: All, then one gem per Rank with its count. */
export function RankFilter({ ranks, counts, total, value, onChange }: { ranks: string[]; counts: Record<string, number>; total: number; value: string; onChange: (r: string) => void }) {
  return (
    <div role="group" aria-label="Rank" className="flex flex-wrap items-center gap-1.5">
      <span className="tb-label" aria-hidden>Rank</span>
      <button type="button" className="chip" aria-pressed={value === "all"} onClick={() => onChange("all")}>
        All<span className="n">{total}</span>
      </button>
      {ranks.map((r) => (
        <button key={r} type="button" className="chip rchip" aria-pressed={value === r} disabled={!counts[r] && value !== r} onClick={() => onChange(r)}>
          <RankGem rank={r} small />
          <span className="n">{counts[r] ?? 0}</span>
        </button>
      ))}
    </div>
  )
}

const LABEL: Record<string, string> = { all: "All", candidate: "Not published yet", approved: "Approved", retired: "Retired", replaced: "Replaced" }

/** The status filter chips, each with its count. */
export function StatusChips<S extends string>({ statuses, counts, value, onChange }: { statuses: readonly S[]; counts: Record<S, number>; value: S; onChange: (s: S) => void }) {
  return (
    <div role="group" aria-label="Status" className="flex flex-wrap gap-1.5">
      {statuses.map((s) => (
        <button key={s} type="button" className="chip" aria-pressed={value === s} onClick={() => onChange(s)}>
          {LABEL[s]}<span className="n">{counts[s]}</span>
        </button>
      ))}
    </div>
  )
}

const TONE: Record<string, Tone> = { candidate: "warn", approved: "ok", retired: "dim", replaced: "dim" }

/** A Blueprint's or Dependency's status. */
export function StatusBadge({ status }: { status: string }) {
  const sym = status === "approved" ? <Check aria-hidden /> : status === "candidate" ? <span aria-hidden>◆</span> : <span aria-hidden>-</span>
  return <Badge tone={TONE[status] ?? "dim"}>{sym}<span>{LABEL[status]}</span></Badge>
}

/** One health line: state icon, name, and a short value on the right. */
export function CheckRow({ state, name, value, children }: { state: "ok" | "warn" | "fail"; name: string; value?: ReactNode; children?: ReactNode }) {
  const Icon = state === "ok" ? Check : state === "warn" ? AlertTriangle : XCircle
  const color = state === "ok" ? "text-green" : state === "warn" ? "text-gold" : "text-danger"
  return (
    <li className="flex-wrap">
      <Icon className={`size-4 flex-none ${color}`} aria-label={state === "ok" ? "OK" : state === "warn" ? "Warning" : "Failed"} />
      <span>{name}</span>
      {value !== undefined && <span className="v">{value}</span>}
      {children && <div className="w-full pl-6.5 text-small text-muted has-[>.sr-only]:sr-only">{children}</div>}
    </li>
  )
}

/** A copy button that says so once it has copied. */
export function CopyButton({ text, label = "Copy", className = "" }: { text: string; label?: string; className?: string }) {
  const [done, setDone] = useState("")
  return (
    <Button type="button" variant="normal" size="sm" className={className}
      onClick={() => copy(text).then((ok) => { setDone(ok ? "Copied" : "Copy failed"); setTimeout(() => setDone(""), 1600) })}>
      {done === "Copied" ? <Check aria-hidden /> : <Copy aria-hidden />} <span aria-live="polite">{done || label}</span>
    </Button>
  )
}

/** copy puts text on the clipboard. Plain http has no Clipboard API, so it falls back to the older copy command. */
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const t = document.createElement("textarea")
    t.value = text
    t.style.position = "fixed"
    t.style.opacity = "0"
    document.body.append(t)
    t.select()
    const ok = document.execCommand("copy")
    t.remove()
    return ok
  }
}
