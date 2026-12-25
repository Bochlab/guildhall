import { lazy, Suspense, useState } from "react"
import { Button, Loading, Note, ReadError } from "@/components/ui"
import { fileUrl } from "@/lib/forge"
import { Panel } from "../Panel"
import { CodeArea } from "./code"
import { rootOf, useText, type Work } from "./work"

const Page = lazy(() => import("./page/Page"))
// The same code that draws the page for a learner.
const Reading = lazy(() => import("@/shared/Activity").then((m) => ({ default: m.Reading })))
const ReadingText = lazy(() => import("@/shared/Activity").then((m) => ({ default: m.ReadingText })))

const VIEWS = ["Write", "Markdown", "As a learner"] as const
let last: (typeof VIEWS)[number] = "Write" // who prefers Markdown gets the next page in it too

/** One Markdown file of a Course: written as the page it becomes, or as text. */
export function MarkdownEditor({ w, path, title, heading, label }: { w: Work; path: string; title: string; heading: string; label: string }) {
  const t = useText(w, path)
  const [view, setView] = useState(last)
  const root = rootOf(w.d), inner = path.slice(root.length)
  if (t.q.isError) return <ReadError what="The page" error={t.q.error} onRetry={() => t.q.refetch()} retrying={t.q.isFetching} />
  if (t.gone) return (
    <Panel id="text-title" title={label}>
      <Note tone="warn"><p><span className="font-mono">{inner}</span> is not there.</p>{!w.linked && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => w.set(path, "")}>Write it</Button>}</Note>
    </Panel>
  )
  if (t.text === undefined) return <Loading what="the page" />
  if (t.text === null) return <Note tone="warn"><span className="font-mono">{inner}</span> is not text, or too large to show here.</Note>
  const text = t.text, set = (s: string) => w.set(path, s)
  const files = fileUrl(w.d.project.id, w.d.project.revision, root).replace(/\/$/, "")
  const reading = { title, text, courseId: 0, files, path: inner }
  if (w.linked) return <Suspense fallback={<Loading what="the page" />}><Reading heading={heading} {...reading} /></Suspense>
  return (
    <section className="panel" aria-labelledby="text-title">
      <div className="mb-2.5 flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <h2 id="text-title" className="section-title">{label}</h2>
        <div role="group" aria-label="View" className="flex rounded-md border">
          {VIEWS.map((v) => <Button key={v} type="button" variant="plain" size="sm" aria-pressed={view === v} className={view === v ? "bg-active" : ""} onClick={() => { setView(v); if (v !== "As a learner") last = v }}>{v}</Button>)}
        </div>
      </div>
      <Suspense fallback={<Loading what="the page" />}>
        {view === "Write" ? <Page {...{ w, label, text, set, files }} folder={root + "images/"} from={"../".repeat(inner.split("/").length - 1) + "images/"} path={inner} />
          : view === "Markdown" ? <CodeArea label={label} value={text} set={set} wrap />
          : <section aria-label={heading}><ReadingText {...reading} /></section>}
      </Suspense>
    </section>
  )
}
