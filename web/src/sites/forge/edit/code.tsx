import { useEffect, useRef, useState } from "react"

/** A text file as it is, with line numbers. Tab leaves it, as it leaves any other field. line is where to start. */
export function CodeArea({ id, label, value, set, line, show, className = "h-[62dvh]" }: {
  id: string; label: string; value: string; /** without it the text can only be read */ set?: (v: string) => void; /** goes there, and picks the line */ line?: number; /** brings the line into sight whenever spot is another one */ show?: { spot: string; line: number }; className?: string
}) {
  const area = useRef<HTMLTextAreaElement>(null), numbers = useRef<HTMLPreElement>(null)
  const [at, setAt] = useState(1)
  const count = value.split("\n").length
  useEffect(() => {
    const a = area.current
    if (!a || !line) return
    const from = a.value.split("\n").slice(0, line - 1).join("\n").length + (line > 1 ? 1 : 0)
    const end = a.value.indexOf("\n", from)
    a.focus()
    a.setSelectionRange(from, end < 0 ? a.value.length : end)
    a.scrollTop = Math.max(0, (line - 4) * parseFloat(getComputedStyle(a).lineHeight))
    setAt(line)
  }, [line])
  const spot = show?.spot
  useEffect(() => {
    const a = area.current
    if (a && show && document.activeElement !== a) a.scrollTop = Math.max(0, (show.line - 2) * parseFloat(getComputedStyle(a).lineHeight))
    // Only when it is another place: the line of the same one moves while the text above it changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [spot])
  return (
    <div>
      <div className="relative flex min-w-0">
        <pre ref={numbers} aria-hidden className={"w-11 flex-none overflow-hidden rounded-l-lg border border-r-0 border-border bg-control py-1.5 pr-2 text-right font-mono text-small leading-[1.5] text-muted " + className}>
          {Array.from({ length: count }, (_, i) => i + 1).join("\n") + "\n\n\n"}
        </pre>
        <textarea ref={area} id={id} aria-label={label} aria-describedby={id + "-line"} wrap="off" spellCheck={false} readOnly={!set} value={value}
          onChange={(e) => set?.(e.target.value)} onSelect={(e) => setAt(e.currentTarget.value.slice(0, e.currentTarget.selectionStart).split("\n").length)}
          onScroll={(e) => { if (numbers.current) numbers.current.scrollTop = e.currentTarget.scrollTop }}
          className={"input resize-none rounded-l-none font-mono text-small leading-[1.5] " + className} />
      </div>
      <p id={id + "-line"} className="mt-1 text-small text-muted">Line {Math.min(at, count)} of {count}</p>
    </div>
  )
}
