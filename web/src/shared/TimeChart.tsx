import { type KeyboardEvent, type PointerEvent, useRef, useState } from "react"
import type { AuditBar } from "@/api/types"
import { day, minute } from "@/lib/format"

const LOOKS = [["ok", "Done", "bg-green"], ["denied", "Refused", "bg-gold"], ["failed", "Failed", "bg-danger"]] as const
const sum = (b: AuditBar) => b.ok + b.denied + b.failed
const events = (n: number) => `${n.toLocaleString("en")} ${n === 1 ? "event" : "events"}`

/** Events over time, a bar for each step, by how they ended. Dragging across it picks a time, and so do the arrows with
 * Shift and then Enter. step: how many seconds a bar is long. */
export function TimeChart({ label, bars, step, onPick }: { label: string; bars: AuditBar[]; step: number; onPick: (from: string, to: string) => void }) {
  const [at, setAt] = useState(-1) // the bar that is read out
  const [from, setFrom] = useState(-1) // where a choice began
  const [drag, setDrag] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const most = Math.max(1, ...bars.map(sum)), last = bars.length - 1
  const now = Math.min(at, last), [lo, hi] = from < 0 ? [now, now] : [Math.min(from, now), Math.max(from, now)]
  const end = (i: number) => new Date(Date.parse(bars[i].at) + step * 1000).toISOString()
  const time = step >= 86400 ? day : minute
  const clear = () => { setFrom(-1); setDrag(false) }
  const pick = () => { onPick(bars[lo].at, end(hi)); clear(); setAt(-1) }
  const over = (e: PointerEvent) => { const r = box.current!.getBoundingClientRect(); return Math.max(0, Math.min(last, Math.floor(((e.clientX - r.left) / r.width) * bars.length))) }
  const key = (e: KeyboardEvent) => {
    const to = { ArrowLeft: now < 0 ? last : Math.max(0, now - 1), ArrowRight: Math.min(last, now + 1), Home: 0, End: last }[e.key]
    if (to !== undefined) { setFrom(e.shiftKey ? (from < 0 ? Math.max(0, now) : from) : -1); setAt(to) }
    else if (e.key === "Enter" && now >= 0) pick()
    else if (e.key === "Escape" && now >= 0) { clear(); setAt(-1) }
    else return
    e.preventDefault()
  }
  if (!bars.length) return null
  const chosen = now < 0 ? undefined : bars.slice(lo, hi + 1).reduce((a, b) => ({ at: a.at, ok: a.ok + b.ok, denied: a.denied + b.denied, failed: a.failed + b.failed }))
  const says = chosen && `${time(chosen.at)}${hi > lo || step < 86400 ? ` to ${time(end(hi))}` : ""}: ${events(sum(chosen))}${chosen.denied ? `, ${chosen.denied.toLocaleString("en")} refused` : ""}${chosen.failed ? `, ${chosen.failed.toLocaleString("en")} failed` : ""}`
  return (
    <div>
      <div ref={box} tabIndex={0} role="slider" aria-label={label} aria-valuemin={1} aria-valuemax={bars.length} aria-valuenow={Math.max(0, now) + 1} aria-valuetext={says ?? "No time chosen"} aria-describedby="chart-how"
        className="flex h-28 cursor-crosshair touch-pan-y items-end gap-px select-none" onKeyDown={key} onBlur={() => { if (!drag) { clear(); setAt(-1) } }}
        onPointerDown={(e) => { if (e.button) return; e.currentTarget.setPointerCapture(e.pointerId); setDrag(true); setFrom(over(e)); setAt(over(e)) }}
        onPointerMove={(e) => setAt(over(e))} onPointerLeave={() => { if (!drag) setAt(-1) }} onPointerCancel={clear} onPointerUp={() => { if (drag) pick() }}>
        {bars.map((b, i) => (
          <div key={b.at} aria-hidden className={`flex h-full min-w-0 flex-1 flex-col justify-end ${now >= 0 && i >= lo && i <= hi ? "bg-active" : ""}`}>
            {[...LOOKS].reverse().map(([k, , look]) => b[k] > 0 && <i key={k} className={look} style={{ height: `max(2px, ${(100 * b[k]) / most}%)` }} />)}
          </div>
        ))}
      </div>
      <div className="mt-1.5 flex flex-wrap justify-between gap-x-4 border-t border-line pt-1.5 text-small text-muted" aria-hidden>
        <span>{time(bars[0].at)}</span><span className={says ? "text-ink" : "max-sm:hidden"}>{says ?? "Drag across the chart to narrow the time"}</span><span>{time(end(last))}</span>
      </div>
      <p id="chart-how" className="sr-only">Arrow keys read a bar. With Shift they choose several, and Enter narrows the time to them.</p>
    </div>
  )
}

export const TimeLegend = () => <span className="flex flex-wrap gap-x-4 text-small text-muted">{LOOKS.map(([k, word, look]) => <span key={k} className="inline-flex items-center gap-1.5"><i aria-hidden className={`size-3 rounded-sm ${look}`} />{word}</span>)}</span>
