import { useMemo, useState } from "react"
import type { FileChange, FileText } from "@/api/types"
import { Badge, Button } from "@/components/ui"
import { lineDiff, withContext, type DiffLine } from "@/lib/lineDiff"

const FILES = 20 // files shown at first, and with each Show more
const LINES = 500 // lines of one file shown at first

/** The changed files, each as a line diff. runs names the files that are code for the Ludus host; link gives the address
 * of a file's bytes, for one that is not shown. Loaded only by a page that shows changes. */
export default function Changes({ changes, runs, link }: { changes: FileChange[]; runs?: (path: string) => boolean; link?: (path: string, side: "before" | "after") => string }) {
  const [shown, setShown] = useState(FILES)
  if (changes.length === 0) return <p className="text-small text-muted">No file changed.</p>
  return (
    <>
      <p className="mb-2 text-small text-muted">Showing {Math.min(shown, changes.length)} of {changes.length} changed {changes.length === 1 ? "file" : "files"}</p>
      <ul className="grid grid-cols-[minmax(0,1fr)] gap-4" aria-label="Changed files">
        {changes.slice(0, shown).map((c) => <li key={c.path}><Change c={c} runs={runs?.(c.path)} link={link} /></li>)}
      </ul>
      {shown < changes.length && <Button variant="normal" size="sm" className="mt-3" onClick={() => setShown(shown + FILES)}>Show {Math.min(FILES, changes.length - shown)} more files</Button>}
    </>
  )
}

const whole = (op: "+" | "-", text: string): DiffLine[] => (text ? text.replace(/\n$/, "").split("\n").map((t) => ({ op, text: t })) : [])
const about = (f: FileText) => `${f.size.toLocaleString("en")} bytes, SHA-256 ${f.sha256.slice(0, 12)}`

function Change({ c, runs, link }: { c: FileChange; runs?: boolean; link?: (path: string, side: "before" | "after") => string }) {
  const [all, setAll] = useState(false)
  const { before, after } = c
  const hidden = after?.hidden || before?.hidden
  const lines = useMemo(() => (hidden ? [] : !before ? whole("+", after?.text ?? "") : !after ? whole("-", before.text) : withContext(lineDiff(before.text, after.text))), [hidden, before, after])
  const op = !before ? "added" : !after ? "removed" : "changed"
  return (
    <>
      <div className="mb-1 flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="font-mono text-small [overflow-wrap:anywhere] text-accent">{c.path}</span>
        <Badge tone={op === "added" ? "ok" : op === "removed" ? "bad" : "dim"}>{op}</Badge>
        {runs && <Badge tone="warn">Runs on the Ludus host</Badge>}
      </div>
      {hidden ? (
        <div className="grid gap-0.5 rounded-md border bg-control p-2 text-small text-muted">
          <p>Its content is {hidden}.</p>
          {before && <p>Before: <span className="font-mono">{about(before)}</span>{link && <> · <a href={link(c.path, "before")} download className="text-accent hover:underline">Download<span className="sr-only"> {c.path} as it was</span></a></>}</p>}
          {after && <p>After: <span className="font-mono">{about(after)}</span>{link && <> · <a href={link(c.path, "after")} download className="text-accent hover:underline">Download<span className="sr-only"> {c.path} as it is now</span></a></>}</p>}
        </div>
      ) : lines.length === 0 ? <p className="text-small text-muted">An empty file.</p> : (
        <pre className="max-h-[70dvh] overflow-auto rounded-md border bg-control p-2 font-mono text-small" tabIndex={0} role="region" aria-label={`Changes to ${c.path}`}>
          {(all ? lines : lines.slice(0, LINES)).map((l, i) => (
            <div key={i} className={l.op === "+" ? "text-green" : l.op === "-" ? "text-danger" : l.op === "@" ? "text-accent italic" : "text-muted"}>
              {l.op === " " ? "  " : `${l.op} `}{l.text}
            </div>
          ))}
        </pre>
      )}
      {!all && lines.length > LINES && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => setAll(true)}>Show all {lines.length} lines<span className="sr-only"> of {c.path}</span></Button>}
    </>
  )
}
