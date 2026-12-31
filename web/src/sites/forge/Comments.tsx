import { ArrowRight, Check, MessageSquare, Pencil, RotateCcw, Trash2 } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { api, bytes } from "@/api/client"
import type { CommentAnswer, ProjectDetail, Release, ReviewComment, ReviewRemark, ReviewUnit } from "@/api/types"
import { Badge, Button, Label, Note } from "@/components/ui"
import { FormWindow, Window } from "@/components/Window"
import { whereNow } from "@/lib/comments"
import { fileUrl, textOf } from "@/lib/forge"
import { minute } from "@/lib/format"
import { unsavedKey } from "@/lib/unsaved"
import { useForgeAct } from "./act"
import type { Go } from "./edit/fields"
import { rootOf, useText, type Work } from "./edit/work"

// What a reviewer says of a release when they send it back, and what its Author does about it. Until it is sent it is
// kept in this browser tab, as unsaved work is, so another release or a reload meanwhile takes none of it.

/** One not sent yet, and the revision it was written on. */
export type Remark = ReviewRemark & { title: string; revision: number }
type Kept = { title: string; note: string; remarks: Remark[] }

const sameSpot = (a: ReviewRemark, b: ReviewRemark) => a.unit === b.unit && a.path === b.path && a.line === b.line
const spotOf = (r: Pick<Remark, "unit" | "title" | "path" | "line">) => (r.path ? r.path + (r.line ? `, line ${r.line}` : "") : r.unit ? r.title || r.unit : "The release as a whole")

export type Remarks = ReturnType<typeof useRemarks>

export function useRemarks(email: string, d: ProjectDetail) {
  const key = unsavedKey(email, d.project.id) + ":review"
  const [kept, setKept] = useState<Kept>(() => {
    try { return { title: "", note: "", remarks: [], ...(JSON.parse(sessionStorage.getItem(key) ?? "{}") as Partial<Kept>) } } catch { return { title: "", note: "", remarks: [] } }
  })
  const put = (next: Partial<Kept>) => {
    const all = { ...kept, ...next, title: d.project.title }
    setKept(all)
    try {
      if (all.remarks.length || all.note) sessionStorage.setItem(key, JSON.stringify(all))
      else sessionStorage.removeItem(key)
    } catch { /* it stays on this page */ }
  }
  return {
    note: kept.note, list: kept.remarks,
    setNote: (note: string) => put({ note }),
    /** keeps one, in place of was or of the one on the same spot; without words it goes */
    set: (r: Remark, was: Remark = r) => put({ remarks: [...kept.remarks.filter((x) => !sameSpot(x, was) && !sameSpot(x, r)), ...(r.body.trim() ? [r] : [])] }),
    clear: () => put({ note: "", remarks: [] }),
  }
}

/** The remarks as release r takes them. One written on another revision goes to where its line is now; to its file, with the
 * text it was about, once the line is gone; and to the release as a whole once the file or the unit is. */
export async function toSend(d: ProjectDetail, r: Release, list: Remark[]): Promise<ReviewRemark[]> {
  return Promise.all(list.map(async ({ title, revision, ...x }): Promise<ReviewRemark> => {
    const whole = (name: string) => ({ unit: "", path: "", line: 0, about: x.about, body: `${name}: ${x.body}`.slice(0, 2000) })
    if (revision === r.revision) return { ...x, about: "" }
    if (x.unit) return d.units.some((u) => u.key === x.unit) ? x : whole(title || x.unit)
    if (!x.path) return x
    const data = await bytes(fileUrl(d.project.id, r.revision, x.path)).catch(() => undefined)
    if (!data) return whole(x.path)
    const line = x.line ? whereNow(textOf(data) ?? "", x.line, x.about) : 0
    return { ...x, line, about: line ? "" : x.about }
  }))
}

/** Writes a remark, on a spot that is given or on a unit chosen here. */
export function RemarkWindow({ on, units, onDone, onClose }: { on: Remark; units?: ReviewUnit[]; onDone: (r: Remark) => void; onClose: () => void }) {
  return (
    <FormWindow title={units ? "Add a comment" : on.body ? "Change the comment" : "Comment"} line={units ? "It goes to the Author when you send the release back." : <span className="[overflow-wrap:anywhere]">{spotOf(on)}</span>} action="Keep it"
      onCancel={onClose} onSubmit={(v) => onDone(units ? { ...on, unit: v.unit, title: units.find((u) => u.key === v.unit)?.title ?? "", body: v.body.trim() } : { ...on, body: v.body.trim() })}>
      {on.about && <Quote text={on.about} />}
      {units && (
        <div className="mt-3">
          <Label htmlFor="remark-unit" className="mb-1.5 text-small font-semibold">What it is about</Label>
          <select id="remark-unit" name="unit" className="input">
            {units.map((u) => <option key={u.key} value={u.key}>{u.title || u.key}</option>)}
            <option value="">The release as a whole</option>
          </select>
        </div>
      )}
      <Label htmlFor="remark-body" className="mt-3 mb-1.5 text-small font-semibold">Your comment</Label>
      <textarea id="remark-body" name="body" required rows={4} maxLength={2000} defaultValue={on.body} className="input" autoFocus={!units} />
    </FormWindow>
  )
}

const Quote = ({ text }: { text: string }) => <p className="mt-2 max-h-24 overflow-auto rounded-md border border-line bg-control px-2 py-1 font-mono text-small [overflow-wrap:anywhere] whitespace-pre-wrap">{text}</p>

/** What the reviewer wrote and did not send yet. */
export function PendingRemarks({ remarks, d, r }: { remarks: Remarks; d: ProjectDetail; r: Release }) {
  const [open, setOpen] = useState<Remark | null>(null)
  const fresh: Remark = { unit: "", title: "", path: "", line: 0, about: "", body: "", revision: r.revision }
  const [adding, setAdding] = useState(false)
  const rest = useRest(remarks.list.length)
  return (
    <section aria-labelledby="remarks-title" className="mt-4 border-t border-line pt-3">
      <h3 id="remarks-title" className="part mb-1">Your comments</h3>
      <div ref={rest} tabIndex={-1} className="outline-none">
        {remarks.list.length === 0 ? <p className="text-small text-muted">Press the number of a changed line to comment on it. Comments go to the Author when you send the release back.</p> : (
          <>
            <p className="text-small text-gold">Not sent yet: they go when you send the release back.</p>
            <ul aria-label="Your comments" className="mt-1">
              {remarks.list.map((x) => (
                <li key={x.unit + "/" + x.path + "/" + x.line} className="border-t border-line py-2 text-small first:border-0">
                  <p className="[overflow-wrap:anywhere] text-muted">{spotOf(x)}{x.revision !== r.revision && `, written on revision ${x.revision}`}</p>
                  <p className="[overflow-wrap:anywhere] whitespace-pre-wrap">{x.body}</p>
                  <span className="mt-1 flex gap-1.5">
                    <Button type="button" variant="edit" size="sm" onClick={() => setOpen(x)}><Pencil aria-hidden /> Change<span className="sr-only"> the comment on {spotOf(x)}</span></Button>
                    <Button type="button" variant="danger" size="sm" onClick={() => remarks.set({ ...x, body: "" })}><Trash2 aria-hidden /> Remove<span className="sr-only"> the comment on {spotOf(x)}</span></Button>
                  </span>
                </li>
              ))}
            </ul>
          </>
        )}
      </div>
      <Button type="button" variant="normal" size="sm" className="mt-2" onClick={() => setAdding(true)}><MessageSquare aria-hidden /> {d.units.length ? "Comment on a unit" : "Comment on the release"}</Button>
      {adding && <RemarkWindow on={fresh} units={d.units} onClose={() => setAdding(false)} onDone={(x) => { const had = remarks.list.find((o) => sameSpot(o, x)); remarks.set(had ? { ...x, body: `${had.body}\n${x.body}`.slice(0, 2000) } : x); setAdding(false) }} />}
      {open && <RemarkWindow on={open} onClose={() => setOpen(null)} onDone={(x) => { remarks.set(x, open); setOpen(null) }} />}
    </section>
  )
}

/** Where the focus goes once what had it is gone from a list of n: to the list. */
export function useRest(n: number | undefined) {
  const ref = useRef<HTMLDivElement>(null), was = useRef(n)
  useEffect(() => {
    if (n! < was.current! && document.activeElement?.matches("body, dialog")) ref.current?.focus()
    was.current = n
  }, [n])
  return ref
}

/** One comment that was sent: what it is about, where that is now, its answer, and whether it is done. */
export function Comment({ c, w, go, here }: { c: ReviewComment; w: Work; /** without it nothing leads there */ go?: Go; /** the page shows what it is about already */ here?: boolean }) {
  const at = `/api/forge/projects/${w.d.project.id}/comments/${c.id}`
  const [writing, setWriting] = useState<number | null>(null) // the changes it had when the answer was begun
  const act = useForgeAct((v: CommentAnswer) => api(at, v), () => setWriting(null))
  const send = (answer: string, done: boolean, changes = c.changes) => act.mutate({ changes, answer, done }, { onError: () => setWriting((x) => x === null ? null : -1) })
  const id = "answer-" + c.id
  const name = spotOf(c)
  return (
    <li className="border-t border-line py-2.5 first:border-0">
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-small">
        <span className="min-w-0 flex-1 font-semibold [overflow-wrap:anywhere]">{name}</span>
        {c.doneBy ? <Badge tone="ok"><Check aria-hidden /> Done</Badge> : <Badge tone="warn">{c.answer ? "Answered" : "Open"}</Badge>}
      </div>
      {c.path ? <OnFile c={c} w={w} go={go} here={here} /> : <>
        {c.about && <Quote text={c.about} />}
        {go && !here && <Goes name={name} run={() => go({ at: c.unit ? "unit:" + c.unit : "settings" })} />}
      </>}
      <p className="mt-1.5 [overflow-wrap:anywhere] whitespace-pre-wrap">{c.body}</p>
      <p className="text-small text-muted [overflow-wrap:anywhere]">{c.by}, {minute(c.at)}, on revision {c.revision}</p>
      {c.answer && <div className="mt-2 border-l-2 border-accent pl-2.5"><p className="[overflow-wrap:anywhere] whitespace-pre-wrap">{c.answer}</p><p className="text-small text-muted [overflow-wrap:anywhere]">{c.answerBy}</p></div>}
      {act.isError && <Note tone="bad" role="alert" className="mt-2">{act.error.message}</Note>}
      {writing === null ? (
        <span className="mt-2 flex flex-wrap gap-2">
          <Button type="button" variant={c.answer ? "edit" : "normal"} size="sm" onClick={() => { act.reset(); setWriting(c.changes) }}>{c.answer ? "Change the answer" : "Answer"}<span className="sr-only"> to the comment on {name}</span></Button>
          <Button type="button" variant="normal" size="sm" disabled={act.isPending} onClick={() => send(c.answer, !c.doneBy)}>{c.doneBy ? <><RotateCcw aria-hidden /> Open again</> : <><Check aria-hidden /> Mark as done</>}<span className="sr-only">: the comment on {name}</span></Button>
        </span>
      ) : (
        <form className="mt-2" onSubmit={(e) => {
          e.preventDefault()
          const done = (e.nativeEvent as SubmitEvent).submitter?.dataset.done === "true"
          send(String(new FormData(e.currentTarget).get("answer")).trim(), done || !!c.doneBy, writing < 0 ? c.changes : writing)
        }}>
          <Label htmlFor={id} className="mb-1.5 text-small font-semibold">Your answer</Label>
          <textarea id={id} name="answer" rows={3} maxLength={2000} defaultValue={c.answer} className="input" autoFocus />
          <span className="mt-2 flex flex-wrap gap-2">
            {!c.doneBy && <Button type="submit" variant="normal" size="sm" data-done="true" disabled={act.isPending}><Check aria-hidden /> Answer and mark as done</Button>}
            <Button type="submit" variant="normal" size="sm" disabled={act.isPending}>{act.isPending ? "Saving..." : c.doneBy ? "Save the answer" : "Answer only"}</Button>
            <Button type="button" variant="plain" size="sm" disabled={act.isPending} onClick={() => { act.reset(); setWriting(null) }}>Cancel</Button>
          </span>
        </form>
      )}
    </li>
  )
}

const Goes = ({ name, run }: { name: string; run: () => void }) => <Button type="button" variant="plain" size="sm" className="mt-1" onClick={run}>Go to it<span className="sr-only">: {name}</span> <ArrowRight aria-hidden /></Button>

/** The file a comment is on, as the draft has it now: the line it was about, wherever that went. */
function OnFile({ c, w, go, here }: { c: ReviewComment; w: Work; go?: Go; here?: boolean }) {
  const t = useText(w, c.path)
  const now = c.line && typeof t.text === "string" ? whereNow(t.text, c.line, c.about) : 0
  const last = typeof t.text === "string" ? t.text.split("\n").length : c.line
  return (
    <>
      {(c.line > 0 || c.about) && <Quote text={c.about || " "} />}
      {t.gone ? <p className="mt-1 text-small text-gold">The file is not in the draft any more.</p>
        : typeof t.text === "string" && (c.line > 0 ? !now : !!c.about) ? <p className="mt-1 text-small text-gold">This line changed since. Above is the text it was about.</p>
          : now > 0 && now !== c.line && <p className="mt-1 text-small text-muted">It is line {now} now.</p>}
      {go && !t.gone && (!here || c.line > 0) && <Goes name={spotOf(c)} run={() => go({ file: c.path, line: c.line ? now || Math.min(c.line, last) : undefined })} />}
    </>
  )
}

const isAbout = (c: ReviewComment, paths: string[]) => paths.includes(c.path)

/** The open comments on what the editor shows: a unit with its files, one file, or the project as a whole. */
export function CommentsHere({ w, go, unit, files = [], whole, file }: { w: Work; go: Go; unit?: string; files?: string[]; whole?: boolean; file?: string }) {
  const [seen] = useState(() => new Set<number>()) // one marked done here stays until another part is opened
  const list = w.d.comments.filter((c) => (unit && c.unit === unit) || isAbout(c, file ? [file] : files.map((f) => rootOf(w.d) + f)) || (whole && !c.unit && !c.path)).filter((c) => !c.doneBy || seen.has(c.id))
  list.forEach((c) => seen.add(c.id))
  if (!list.length) return null
  return (
    <section aria-label="Review comments" className="panel mb-4.5">
      <h2 className="section-title mb-1">Review comments</h2>
      <ul>{list.map((c) => <Comment key={c.id} c={c} w={w} go={go} here={!c.path || !!file} />)}</ul>
    </section>
  )
}

/** The comments as the next review shows them: what is open, answered or not, then what is done. */
export function CommentList({ w, go }: { w: Work; go?: Go }) {
  const open = w.d.comments.filter((c) => !c.doneBy), done = w.d.comments.filter((c) => c.doneBy)
  const rest = useRest(open.length)
  return (
    <>
      <div ref={rest} tabIndex={-1} className="outline-none">
        {open.length === 0 ? <p className="text-small text-muted">None is open.</p> : <ul aria-label="Open comments">{open.map((c) => <Comment key={c.id} c={c} w={w} go={go} />)}</ul>}
      </div>
      {done.length > 0 && (
        <details className="mt-2">
          <summary className="cursor-pointer text-small font-semibold">Done ({done.length})</summary>
          <ul aria-label="Comments that are done">{done.map((c) => <Comment key={c.id} c={c} w={w} go={go} />)}</ul>
        </details>
      )}
    </>
  )
}

/** All of them, from any step of the project. */
export const CommentsWindow = ({ w, go, onClose }: { w: Work; go: Go; onClose: () => void }) => (
  <Window side title="Review comments" line="What reviewers said when they sent a release back. An open one stops no approval." onClose={onClose}>
    <div className="mt-3"><CommentList w={w} go={(to) => { onClose(); go(to) }} /></div>
  </Window>
)

/** Where in the release a remark may go: the lines of a file as its reviewer reads them. */
export function useAsk(r: Release | undefined, remarks: Remarks) {
  const [on, setOn] = useState<Remark | null>(null)
  return {
    ask: (path: string, line: number, about: string) => {
      const x: Remark = { unit: "", title: "", path, line, about: line ? about : "", body: "", revision: r!.revision }
      setOn(remarks.list.find((o) => sameSpot(o, x) && o.revision === x.revision) ?? x)
    },
    marks: (path: string) => new Set(remarks.list.filter((x) => x.path === path && x.revision === r?.revision).map((x) => x.line)),
    window: on && <RemarkWindow on={on} onClose={() => setOn(null)} onDone={(x) => { remarks.set(x); setOn(null) }} />,
  }
}
