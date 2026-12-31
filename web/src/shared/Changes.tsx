import { MessageSquare } from "lucide-react"
import { type KeyboardEvent, useMemo, useState } from "react"
import type { FileChange, FileText } from "@/api/types"
import { Badge, Button } from "@/components/ui"
import { inLines, languageOf } from "@/lib/language"
import { lineDiff, numbered, withContext, type DiffLine } from "@/lib/lineDiff"
import { colors } from "./Highlight"

const FILES = 20 // files shown at first, and with each Show more
const LINES = 500 // lines of one file shown at first
const inColor = (text: string, language: string) => inLines(text, colors(text, language))
const COLORED = 256 * 1024 // a longer file is shown without colors, which would hold the browser up

/** Comments on a line of a file as it is now, or with line 0 on the file: how to write one, and which lines have one. */
type Remarking = { ask: (path: string, line: number, text: string) => void; marks: (path: string) => Set<number> }

/** The changed files, each as a line diff. runs names the files that are code for the Ludus host; link gives the address
 * of a file's bytes, for one that is not shown. Loaded only by a page that shows changes. */
export default function Changes({ changes, runs, link, remarks }: { changes: FileChange[]; runs?: (path: string) => boolean; link?: (path: string, side: "before" | "after") => string; remarks?: Remarking }) {
  const [shown, setShown] = useState(FILES)
  if (changes.length === 0) return <p className="text-small text-muted">No file changed.</p>
  return (
    <>
      <p className="mb-2 text-small text-muted">Showing {Math.min(shown, changes.length)} of {changes.length} changed {changes.length === 1 ? "file" : "files"}</p>
      <ul className="grid grid-cols-[minmax(0,1fr)] gap-4" aria-label="Changed files">
        {changes.slice(0, shown).map((c) => <li key={c.path}><Change c={c} runs={runs?.(c.path)} link={link} remarks={remarks} /></li>)}
      </ul>
      {shown < changes.length && <Button variant="normal" size="sm" className="mt-3" onClick={() => setShown(shown + FILES)}>Show {Math.min(FILES, changes.length - shown)} more files</Button>}
    </>
  )
}

const whole = (op: "+" | "-", text: string): DiffLine[] => (text ? text.replace(/\n$/, "").split("\n").map((t) => ({ op, text: t })) : [])
const about = (f: FileText) => `${f.size.toLocaleString("en")} bytes, SHA-256 ${f.sha256.slice(0, 12)}`

function Change({ c, runs, link, remarks }: { c: FileChange; runs?: boolean; link?: (path: string, side: "before" | "after") => string; remarks?: Remarking }) {
  const [all, setAll] = useState(false)
  const [at, setAt] = useState(0) // the line whose number Tab stops at: the arrow keys move it
  const { before, after } = c
  const hidden = after?.hidden || before?.hidden
  const lines = useMemo(() => (hidden ? [] : !before ? numbered(whole("+", after?.text ?? "")) : !after ? whole("-", before.text) : withContext(numbered(lineDiff(before.text, after.text)))), [hidden, before, after])
  // The colors of the text as it is now, read whole. A line that went is read alone.
  const language = languageOf(c.path), now = useMemo(() => (after && !after.hidden && after.text.length <= COLORED ? inColor(after.text, language) : []), [after, language])
  const pieces = (l: DiffLine) => (l.op === "@" || l.text.length > 2000 ? undefined : l.op === "-" ? inColor(l.text, language)[0] : now[l.n! - 1]) ?? [{ text: l.text, class: "" }]
  const marks = remarks?.marks(c.path)
  const first = lines.find((l) => l.n)?.n ?? 0
  const move = (e: KeyboardEvent<HTMLElement>) => {
    const d = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0
    if (!d || !(e.target instanceof HTMLButtonElement)) return
    const all = [...e.currentTarget.querySelectorAll("button")]
    e.preventDefault()
    all[all.indexOf(e.target) + d]?.focus()
  }
  const op = !before ? "added" : !after ? "removed" : "changed"
  return (
    <>
      <div className="mb-1 flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="font-mono text-small [overflow-wrap:anywhere] text-accent">{c.path}</span>
        <Badge tone={op === "added" ? "ok" : op === "removed" ? "bad" : "dim"}>{op}</Badge>
        {runs && <Badge tone="warn">Runs on the Ludus host</Badge>}
        {remarks && after && <Button type="button" variant={marks!.has(0) ? "edit" : "plain"} size="sm" onClick={() => remarks.ask(c.path, 0, "")}><MessageSquare aria-hidden /> {marks!.has(0) ? "Change your comment" : "Comment"}<span className="sr-only"> on {c.path}</span></Button>}
      </div>
      {hidden ? (
        <div className="grid gap-0.5 rounded-md border bg-control p-2 text-small text-muted">
          <p>Its content is {hidden}.</p>
          {before && <p>Before: <span className="font-mono">{about(before)}</span>{link && <> · <a href={link(c.path, "before")} download className="text-accent hover:underline">Download<span className="sr-only"> {c.path} as it was</span></a></>}</p>}
          {after && <p>After: <span className="font-mono">{about(after)}</span>{link && <> · <a href={link(c.path, "after")} download className="text-accent hover:underline">Download<span className="sr-only"> {c.path} as it is now</span></a></>}</p>}
        </div>
      ) : lines.length === 0 ? <p className="text-small text-muted">An empty file.</p> : (
        <pre className="source-code max-h-[70dvh] overflow-auto rounded-md border bg-control py-2 font-mono text-small leading-relaxed" tabIndex={0} role="region" aria-label={`Changes to ${c.path}`} onKeyDown={remarks && move} data-arrows={remarks && ""}>
          {(all ? lines : lines.slice(0, LINES)).map((l, i) => (
            <div key={i} className={"w-max min-w-full px-2 " + (remarks ? "flex min-h-6 " : "") + (l.op === "+" ? "diff-in" : l.op === "-" ? "diff-out" : l.op === "@" ? "text-accent italic" : "")}>
              {remarks && (l.n ? <button type="button" tabIndex={l.n === (at || first) ? 0 : -1} aria-label={`${marks!.has(l.n) ? "Change your comment" : "Comment"} on line ${l.n}`} onFocus={() => setAt(l.n!)} onClick={() => remarks.ask(c.path, l.n!, l.text)}
                className={"mr-2 min-w-9 flex-none cursor-pointer rounded-sm px-1 text-right text-muted select-none hover:bg-hover hover:text-ink " + (marks!.has(l.n) ? "bg-active font-bold !text-gold" : "")}>{l.n}</button> : <span className="mr-2 min-w-9 flex-none" />)}
              <span><b className="diff-sign">{l.op === " " ? "  " : `${l.op} `}</b>{pieces(l).map((p, k) => <span key={k} className={p.class || undefined}>{p.text}</span>)}</span>
            </div>
          ))}
        </pre>
      )}
      {!all && lines.length > LINES && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => setAll(true)}>Show all {lines.length} lines<span className="sr-only"> of {c.path}</span></Button>}
    </>
  )
}
