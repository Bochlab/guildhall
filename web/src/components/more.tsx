import { Eye } from "lucide-react"
import { useState, type ReactNode } from "react"
import { minute } from "@/lib/format"
import { Button, StatusBadge } from "./ui"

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
