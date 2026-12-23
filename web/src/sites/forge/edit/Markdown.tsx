import { Bold, Code, Heading2, Lightbulb, List, type LucideIcon, Terminal } from "lucide-react"
import { lazy, Suspense, useDeferredValue, useRef } from "react"
import { Button, Loading, Note, ReadError } from "@/components/ui"
import { fileUrl } from "@/lib/forge"
import { Panel } from "../Panel"
import { AddImages } from "./upload"
import { rootOf, useText, type Work } from "./work"

// The same code that draws the page for a learner.
const Reading = lazy(() => import("@/shared/Activity").then((m) => ({ default: m.Reading })))

const TOOLS: [string, LucideIcon, (picked: string) => string][] = [
  ["Heading", Heading2, (s) => "\n## " + (s || "Heading") + "\n"],
  ["Bold", Bold, (s) => "**" + (s || "bold") + "**"],
  ["List", List, (s) => "\n" + (s || "First\nSecond").split("\n").map((l) => "- " + l).join("\n") + "\n"],
  ["Code", Code, (s) => (s.includes("\n") ? "\n```\n" + s + "\n```\n" : "`" + (s || "code") + "`")],
  ["Commands", Terminal, (s) => "\n```console\n" + (s || "whoami").split("\n").map((l) => "$ " + l).join("\n") + "\n```\n"],
  ["Tip", Lightbulb, (s) => "\n> [!TIP]\n" + (s || "A tip.").split("\n").map((l) => "> " + l).join("\n") + "\n"],
]

/** One Markdown file of a Course, and what a learner sees of it: two parts of the unit's grid, the second beside everything else where there is room. */
export function MarkdownEditor({ w, path, title, heading, label }: { w: Work; path: string; title: string; heading: string; label: string }) {
  const t = useText(w, path)
  const area = useRef<HTMLTextAreaElement>(null)
  const root = rootOf(w.d)
  const inner = path.slice(root.length)
  const shown = useDeferredValue(t.text ?? "")
  /** Puts text in place of what is picked, as typing would, so that the browser's own Undo takes it back. */
  const insert = (f: (picked: string) => string) => {
    const a = area.current
    if (!a) return
    const { selectionStart: from, selectionEnd: to } = a
    let s = f(a.value.slice(from, to))
    if (s.startsWith("\n") && (from === 0 || a.value.slice(0, from).endsWith("\n\n"))) s = s.slice(1)
    a.focus()
    a.setSelectionRange(from, to)
    if (!document.execCommand("insertText", false, s)) { a.setRangeText(s, from, to, "end"); w.set(path, a.value) }
  }
  if (t.q.isError) return <ReadError what="The page" error={t.q.error} onRetry={() => t.q.refetch()} retrying={t.q.isFetching} />
  if (t.gone) return (
    <Panel id="text-title" title={label}>
      <Note tone="warn"><p><span className="font-mono">{inner}</span> is not there.</p>{!w.linked && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => w.set(path, "")}>Write it</Button>}</Note>
    </Panel>
  )
  if (t.text === undefined) return <Loading what="the page" />
  if (t.text === null) return <Note tone="warn"><span className="font-mono">{inner}</span> is not text, or too large to show here.</Note>
  const text = t.text ?? ""
  return (
    <>
      {!w.linked && (
        <Panel id="text-title" title={label}>
          <div role="group" aria-label="Formatting" className="mb-2 flex flex-wrap items-center gap-1">
            {TOOLS.map(([name, Icon, f]) => <Button key={name} type="button" variant="plain" size="icon-sm" aria-label={name} title={name} onClick={() => insert(f)}><Icon aria-hidden /></Button>)}
            <AddImages w={w} folder={root + "images/"} from={"../".repeat(inner.split("/").length - 1) + "images/"} onDone={(md) => insert(() => "\n" + md + "\n")} />
          </div>
          <textarea ref={area} id="page-text" aria-label={label} aria-describedby="page-hint" value={text} onChange={(e) => w.set(path, e.target.value)} className="input h-[34dvh] min-h-56 resize-y font-mono @min-[840px]:h-[52dvh] text-small leading-[1.6]" />
          <p id="page-hint" className="mt-1 text-small text-muted">Markdown: an empty line begins a new paragraph. It is the file <span className="font-mono">{inner}</span>.</p>
        </Panel>
      )}
      <div className={w.linked ? "min-w-0" : "min-w-0 @min-[840px]:col-start-2 @min-[840px]:row-span-full @min-[840px]:self-stretch"}>
        <Suspense fallback={<Loading what="what learners see" />}>
          <Reading beside={!w.linked} heading={heading} title={title} text={shown} courseId={0} files={fileUrl(w.d.project.id, w.d.project.revision, root).replace(/\/$/, "")} path={inner} />
        </Suspense>
      </div>
    </>
  )
}