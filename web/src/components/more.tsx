import { useState, type ReactNode } from "react"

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
