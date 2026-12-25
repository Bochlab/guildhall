import { Fragment, lazy, memo, Suspense, useEffect, useLayoutEffect, useRef, useState } from "react"

const Highlight = memo(lazy(() => import("@/shared/Highlight").catch(() => ({
  default: ({ source }: { source: string }) => <>{source}</>,
}))))

/** A text file as it is, with line numbers. Tab leaves it, as it leaves any other field. line is where to start. */
export function CodeArea({ id, label, value, set, line, show, marks, yaml = /\.ya?ml$/i.test(label), className = "h-[62dvh]" }: {
  id: string; label: string; value: string; yaml?: boolean; /** without it the text can only be read */ set?: (v: string) => void; /** goes there, and picks the line */ line?: number; /** brings the line into sight whenever spot is another one */ show?: { spot: string; line: number }; /** lines with a comment */ marks?: number[]; className?: string
}) {
  const area = useRef<HTMLTextAreaElement>(null), numbers = useRef<HTMLPreElement>(null)
  const layer = useRef<HTMLPreElement>(null)
  // The textarea owns focus, selection and every edit. Only the copy behind it has markup.
  const sync = () => {
    const a = area.current
    if (!a) return
    if (numbers.current) numbers.current.scrollTop = a.scrollTop
    layer.current?.scrollTo(a.scrollLeft, a.scrollTop)
  }
  useLayoutEffect(sync, [value])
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
  const fieldStyle = "input rounded-l-none font-mono text-small leading-[1.5] " + className
  return (
    <div>
      <div className="relative flex min-w-0">
        <pre ref={numbers} aria-hidden className={"w-11 flex-none overflow-hidden rounded-l-lg border border-r-0 border-border bg-control py-1.5 pr-2 text-right font-mono text-small leading-[1.5] text-muted " + className}>
          {marks?.length ? Array.from({ length: count }, (_, i) => (marks.includes(i + 1) ? <Fragment key={i}><b className="text-gold">{i + 1}</b>{"\n"}</Fragment> : i + 1 + "\n")) : Array.from({ length: count }, (_, i) => i + 1).join("\n") + "\n"}{"\n\n"}
        </pre>
        <div className="relative min-w-0 flex-1">
          {yaml && (
            <pre ref={layer} aria-hidden className={fieldStyle + " yaml-layer pointer-events-none absolute inset-0 overflow-auto bg-control select-none"}>
              <Suspense fallback={value}><Highlight source={value} language="yaml" /></Suspense>{value.endsWith("\n") && "\u200b"}
            </pre>
          )}
          <textarea ref={area} id={id} aria-label={label} aria-describedby={id + "-line"} wrap="off" spellCheck={false} readOnly={!set} value={value}
            onChange={(e) => set?.(e.target.value)} onSelect={(e) => setAt(e.currentTarget.value.slice(0, e.currentTarget.selectionStart).split("\n").length)}
            onScroll={sync} className={fieldStyle + " relative block resize-none"} />
        </div>
      </div>
      <p id={id + "-line"} className="mt-1 text-small text-muted">Line {Math.min(at, count)} of {count}</p>
    </div>
  )
}
