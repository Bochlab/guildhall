import { type QueryClient, useQuery, useQueryClient } from "@tanstack/react-query"
import { Save, Undo2 } from "lucide-react"
import { lazy, Suspense, useEffect, useRef, useState } from "react"
import { api, ApiError, bytes } from "@/api/client"
import type { Me, ProjectDetail, ProjectRevision, ProjectSave, Revision } from "@/api/types"
import { Button, Input, Loading, nameOf, Note } from "@/components/ui"
import { plural } from "@/lib/course"
import { fileOf, fileUrl, MAX_TEXT, textOf, withEndings } from "@/lib/forge"
import { loginPath } from "@/lib/signin"
import { unsavedKey } from "@/lib/unsaved"
import { ConfirmWindow, Window } from "@/components/Window"
import { useForgeAct } from "../act"

const Changes = lazy(() => import("@/shared/Changes"))

// The work on a project that is not saved yet. It is kept in this browser tab, for one person and project, so that a
// reload, another page or a login that ran out drops none of it. Saving makes one revision of all of it.

/** A changed file: its text, or null when it is deleted. was is the digest of the file it began from, "" for a new one,
 * and since the revision that was in. */
export type Draft = { text: string | null; was: string; since: number }
export type Drafts = Record<string, Draft>
/** A file that someone else changed too: their text, null when they deleted it, undefined when it is no text. */
type Clash = { path: string; theirs: string | null | undefined; sha: string }

const lines = (s: string) => s.replaceAll("\r\n", "\n")
const fieldText = (s: string | null | undefined) => typeof s === "string" ? lines(s) : s
const shaOf = (d: ProjectDetail, path: string) => d.files.find((f) => f.path === path)?.sha256 ?? ""
const nameIn = (d: ProjectDetail, path: string) => path.replace(rootOf(d), "")
export const rootOf = (d: ProjectDetail) => (d.project.kind === "course" ? "courses" : "blueprints") + "/" + d.project.slug + "/"

const LOST = "Guildhall cannot be reached. Your work is still in this tab: save again."

/** Someone saved another version of a file meanwhile that was about to be replaced. */
export class Replaced extends Error {}

export type Work = ReturnType<typeof useWork>

export function useWork(d: ProjectDetail, me: Me, reread: () => Promise<ProjectDetail | undefined>) {
  const { id } = d.project
  const at = `/api/forge/projects/${id}`
  const key = unsavedKey(me.email, id)
  const qc = useQueryClient()
  const [drafts, setDrafts] = useState<Drafts>(() => { try { return (JSON.parse(sessionStorage.getItem(key) ?? "{}") as { drafts?: Drafts }).drafts ?? {} } catch { return {} } })
  const now = useRef(drafts)
  const [unkept, setUnkept] = useState(false)
  const [clash, setClash] = useState<{ by: string; revision: number; files: Clash[]; note: string } | null>(null)
  const [said, setSaid] = useState("")
  const put = (next: Drafts) => {
    now.current = next
    setDrafts(next)
    try {
      if (Object.keys(next).length) sessionStorage.setItem(key, JSON.stringify({ title: d.project.title, drafts: next }))
      else sessionStorage.removeItem(key)
      setUnkept(false)
    } catch { setUnkept(true) }
  }
  const drop = (path: string) => { const { [path]: _, ...rest } = now.current; put(rest) }

  /** Changes a file, or deletes it with null. One that is as it was saved is no change. */
  const set = (path: string, text: string | null) => {
    setSaid("")
    const draft = now.current[path] ?? { was: shaOf(d, path), since: d.project.revision }
    const saved = qc.getQueryData<string | null>(["forge-file", id, path, draft.was])
    if (text === null ? !draft.was : text === (typeof saved === "string" ? lines(saved) : undefined)) return drop(path)
    put({ ...now.current, [path]: { ...draft, text: text === null ? null : withEndings(text, saved ?? now.current[path]?.text ?? "") } })
  }

  const theirs = async (p: ProjectDetail, path: string) => {
    const f = p.files.find((f) => f.path === path)
    if (!f) return null
    return f.size > MAX_TEXT ? undefined : textOf(await bytes(fileUrl(id, p.project.revision, path)))
  }

  /** Saves what make answers on top of the newest revision, again when someone saved meanwhile; undefined when there is
   * nothing left to save, or make stopped it. */
  const send = async (make: (d: ProjectDetail) => Promise<Omit<ProjectSave, "base"> | undefined>) => {
    // Another tab may have signed in someone else: this work is not theirs to save.
    const who = await api<Me>("/api/me").catch((e) => { throw e instanceof ApiError ? e : new Error(LOST) })
    if (who.email !== me.email) { void qc.invalidateQueries({ queryKey: ["me"] }); throw new Error("Someone else signed in on this browser.") }
    let on = d
    for (let turn = 0; turn < 5; turn++) {
      const body = await make(on)
      if (!body) return
      try {
        const { revision } = await api<ProjectRevision>(at + "/save", { base: on.project.revision, ...body } satisfies ProjectSave)
        return { revision, body, on: on.project, newest: await reread() }
      } catch (e) {
        if (!(e instanceof ApiError && e.code === "moved")) throw e instanceof ApiError || e instanceof Replaced ? e : new Error(LOST)
      }
      on = (await reread()) ?? on
    }
    throw new Error("Others keep saving this project. Try again in a moment.")
  }

  const save = useForgeAct(async (note: string) => {
    let stopped = false
    const since = Math.min(...Object.values(now.current).map((x) => x.since))
    const r = await send(async (on) => {
      const clashes: Clash[] = []
      for (const [path, x] of Object.entries(now.current)) {
        const sha = shaOf(on, path)
        if (sha === x.was) continue
        const text = await theirs(on, path)
        if (text === x.text) drop(path) // it is saved already: the answer to an earlier try was lost
        else clashes.push({ path, theirs: text, sha })
      }
      if (clashes.length) {
        stopped = true
        const since = Math.min(...clashes.map((c) => now.current[c.path].since))
        const by = new Set((await api<Revision[]>(at + "/revisions?below=0")).filter((r) => r.number > since).map((r) => r.by))
        setClash({ by: by.size === 1 ? [...by][0] : "", revision: on.project.revision, files: clashes, note })
        return
      }
      const all = Object.entries(now.current)
      if (!all.length) return
      const files: Record<string, string> = {}
      for (const [path, x] of all) if (x.text !== null) files[path] = fileOf(x.text)
      return { note: (note.trim() || changed(d, now.current)).slice(0, 200), files, deleted: all.filter(([, x]) => x.text === null).map(([p]) => p) }
    })
    if (!r) { if (!stopped) setSaid("Everything is saved."); return }
    // What was typed while it was on its way stays, on top of what was saved.
    const rest: Drafts = {}
    for (const [path, x] of Object.entries(now.current)) {
      const sent = r.body.files[path]
      const same = x.text === null ? r.body.deleted.includes(path) : sent === fileOf(x.text)
      const mine = r.newest?.project.revision === r.revision
      if (same && x.text !== null && mine) qc.setQueryData(["forge-file", id, path, shaOf(r.newest!, path)], x.text)
      if (!same) rest[path] = mine ? { ...x, was: shaOf(r.newest!, path), since: r.revision } : x
    }
    put(rest)
    setSaid(`Saved as revision ${r.revision}${r.on.revision > since && r.on.savedBy !== me.email ? `, on top of ${whose(r.on.savedBy, me)} revision ${r.on.revision}` : ""}.`)
    return r.revision
  })

  /** Saves files at once, beside what is not saved yet. make names them, knowing the names that are taken. */
  const add = useForgeAct(async ({ note, make }: { note: string; make: (taken: Set<string>) => Record<string, string> }) => {
    const r = await send(async (on) => {
      const files = make(new Set([...on.files.map((f) => f.path), ...Object.keys(now.current)]))
      const other = Object.keys(files).find((p) => shaOf(on, p) !== shaOf(d, p)) // than the one the person saw
      if (other) throw new Replaced("Someone saved another " + nameIn(d, other) + " meanwhile. Nothing of yours is saved yet.")
      return { note, files, deleted: [] }
    })
    setSaid(`${note}, saved as revision ${r!.revision}.`)
    return Object.keys(r!.body.files)
  })

  const dirty = Object.keys(drafts).length > 0
  return {
    d, me, drafts, dirty, unkept, said, setSaid, set, save, add, linked: !!d.source,
    /** the files with work in them that someone saved another version of meanwhile */
    behind: Object.entries(drafts).filter(([p, x]) => shaOf(d, p) !== x.was).map(([p]) => p),
    /** the unsaved text of a file as it is this moment, for who waited for something meanwhile */
    latest: (path: string) => fieldText(now.current[path]?.text),
    undo: drop,
    discard: () => { save.reset(); setSaid(""); put({}) },
    clash, later: () => setClash(null),
    /** Answers the first clash: theirs, or mine on top of it. The save goes on after the last one. */
    settle: (mine: boolean) => {
      const [c, ...files] = clash!.files
      const who = clash!.by ? " by " + nameOf(clash!.by) : ""
      const note = mine ? (clash!.note || changed(d, now.current)).slice(0, 120) + `; ${nameIn(d, c.path)} over revision ${clash!.revision}${who}` : clash!.note
      if (mine) put({ ...now.current, [c.path]: { ...now.current[c.path], was: c.sha, since: clash!.revision } })
      else drop(c.path)
      setClash(files.length ? { ...clash!, files, note } : null)
      if (!files.length && Object.keys(now.current).length) save.mutate(note)
      else if (!files.length) setSaid("Nothing of yours is left to save.")
    },
  }
}

const changed = (d: ProjectDetail, drafts: Drafts) => {
  const names = Object.keys(drafts).map((p) => nameIn(d, p))
  return "Changed " + (names.length > 4 ? plural(names.length, "file") : names.join(", "))
}
/** Whose revision it is, in words: "your", "ann's", or "someone else's". */
const whose = (by: string, me: Me) => (by === me.email ? "your own" : by ? nameOf(by) + "'s" : "someone else's")

/** A file's text as it was saved, null when it is not text. By its digest: the same content is never read twice, whatever
 * revision it is in. */
const savedText = (id: number, revision: number, path: string, sha256?: string) =>
  ({ queryKey: ["forge-file", id, path, sha256], queryFn: async () => textOf(await bytes(fileUrl(id, revision, path))) ?? null, staleTime: Infinity })

/** Reads the new versions of the files that are open, before the page shows revision d: no form closes under the person,
 * and what they type until then is on top of what they see. */
export const readAhead = (qc: QueryClient, d: ProjectDetail) => Promise.all(qc.getQueryCache().findAll({ queryKey: ["forge-file", d.project.id], type: "active" }).map((q) => {
  const f = d.files.find((f) => f.path === q.queryKey[2])
  return f && f.sha256 !== q.queryKey[3] && f.size <= MAX_TEXT ? qc.prefetchQuery(savedText(d.project.id, d.project.revision, f.path, f.sha256)) : undefined
}))

/** A file as it is being worked on: its unsaved text, else what is saved. text is null when it is not text or too large. */
export function useText(w: Work, path: string) {
  const f = w.d.files.find((f) => f.path === path)
  const { id, revision } = w.d.project
  const small = !!f && f.size <= MAX_TEXT
  const q = useQuery({ ...savedText(id, revision, path, f?.sha256), enabled: small })
  const draft = w.drafts[path]
  return {
    saved: f, q, gone: draft ? draft.text === null : !f,
    text: fieldText(draft ? draft.text : f && !small ? null : q.data),
  }
}

/** What is not saved, and the way to save it. It shows on every step while there is something. */
export function SaveBar({ w, always }: { w: Work; always: boolean }) {
  const [note, setNote] = useState("")
  const [asking, setAsking] = useState(false)
  const n = Object.keys(w.drafts).length
  const save = () => w.save.mutate(note, { onSuccess: (r) => { if (r) setNote("") } })
  const saveRef = useRef(save)
  saveRef.current = save
  const can = w.dirty && !w.save.isPending
  useEffect(() => {
    if (!can) return
    const key = (e: KeyboardEvent) => { if (e.key === "s" && (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey) { e.preventDefault(); saveRef.current() } }
    window.addEventListener("keydown", key)
    return () => window.removeEventListener("keydown", key)
  }, [can])
  if (w.linked || (!always && !w.dirty)) return null
  return (
    <section aria-label="Unsaved work" className={"panel mt-4.5 px-3.5 py-3" + (w.dirty || w.said ? " sm:sticky sm:bottom-[calc(var(--bottom)+0.5rem)] sm:z-10" : "")}>
      {w.save.isError && (w.save.error instanceof ApiError && w.save.error.status === 401 ? (
        <Note tone="warn" role="alert" className="mb-2.5">
          Your login ran out, so nothing was saved. Your work is still in this tab: sign in here, then save.
          <Button asChild size="sm" className="mt-2 flex w-fit"><a href={loginPath(location.pathname + location.search + location.hash)}>Sign in to save</a></Button>
        </Note>
      ) : <Note tone="bad" role="alert" className="mb-2.5">{w.save.error.message}</Note>)}
      {w.behind.length > 0 && !w.save.isPending && <Note tone="warn" role="status" className="mb-2.5">Someone saved another version of {w.behind.map((p) => nameIn(w.d, p)).join(", ")} while you work on it. When you save, you see both and choose.</Note>}
      {w.unkept && <Note tone="warn" role="alert" className="mb-2.5">This browser cannot keep more unsaved work in the tab, so a reload would drop it. Save now.</Note>}
      <form className="flex flex-wrap items-center gap-x-2.5 gap-y-2" onSubmit={(e) => { e.preventDefault(); save() }}>
        <p className="min-w-[min(100%,15rem)] flex-1 text-small">
          <span role="status">{w.dirty ? <b>Unsaved changes in {plural(n, "file")}. </b> : w.said || <span className="text-muted">No unsaved changes.</span>}</span>
          {w.dirty && <span className="text-muted">Unsaved work is kept in this browser tab until you save it, close the tab or sign out.</span>}
        </p>
        {w.dirty && <>
          <Input aria-label="What changed (optional)" placeholder="What changed (optional)" autoComplete="off" maxLength={200} className="w-full sm:w-56" value={note} onChange={(e) => setNote(e.target.value)} />
          <Button type="button" variant="plain" disabled={w.save.isPending} onClick={() => setAsking(true)}><Undo2 aria-hidden /> Discard</Button>
          <Button type="submit" variant={always && !w.save.isError ? "primary" : "normal"} disabled={w.save.isPending}><Save aria-hidden /> {w.save.isPending ? "Saving..." : "Save"}</Button>
        </>}
      </form>
      {asking && (
        <ConfirmWindow title="Discard your unsaved changes?" action="Discard them" cancel="Keep editing" safeFirst onCancel={() => setAsking(false)} onConfirm={() => { setAsking(false); setNote(""); w.discard() }}>
          <p>These files go back to how they were saved:</p>
          <ul className="mt-1 list-disc pl-5 font-mono text-small">{Object.keys(w.drafts).map((p) => <li key={p}>{nameIn(w.d, p)}</li>)}</ul>
        </ConfirmWindow>
      )}
    </section>
  )
}

/** Someone else changed a file too: both versions, and the person decides. */
export function ClashWindow({ w }: { w: Work }) {
  if (!w.clash) return null
  const { by, revision, files: [c, ...more] } = w.clash
  const mine = w.drafts[c.path]?.text ?? null
  const who = whose(by, w.me), name = nameIn(w.d, c.path)
  // A change of the line ends alone would show every line red and green with the same text.
  const kinds = (s: string) => [...new Set(s.match(/\r?\n/g))].sort().join()
  const both = [c.theirs, mine].map((s) => (typeof s === "string" ? kinds(s) : ""))
  const ends = both.every(Boolean) && both[0] !== both[1] // a single line has no end to differ
  const side = (raw: string | null | undefined) => {
    const text = fieldText(raw)
    return text === null ? undefined : { text: text ?? "", size: (text ?? "").length, sha256: c.sha, hidden: text === undefined ? "not text, or too large to show" : "" }
  }
  return (
    <Window title={<>{by === w.me.email ? "You changed" : by ? nameOf(by) + " changed" : "Someone else changed"} {name} too</>} onClose={w.later} className="max-w-3xl"
      line={<>Nothing is saved yet. Below is what saving yours would change in {who} revision {revision}: {c.theirs === null ? "there, the file is deleted." : mine === null ? "you deleted the file." : "red lines would go, and green ones come in."} Both versions stay in the history.</>}>
      <div className="mt-3">
            <Suspense fallback={<Loading what="the difference" />}><Changes key={c.path} changes={[{ path: c.path, before: side(c.theirs), after: side(mine) }]} /></Suspense>
            {ends && <p className="mt-3 text-small text-muted">The two also end their lines differently (LF and CRLF), which does not show above.</p>}
            {more.length > 0 && <p className="mt-3 text-small">Then {plural(more.length, "more file")}: {more.map((f) => nameIn(w.d, f.path)).join(", ")}.</p>}
            <div className="mt-4 flex flex-wrap justify-end gap-2">
              <Button variant="plain" onClick={w.later}>Keep editing</Button>
              <Button variant="normal" onClick={() => w.settle(false)}>{by === w.me.email ? `Use saved revision ${revision}` : `Take ${who}`}</Button>
              <Button variant="normal" onClick={() => w.settle(true)}>{by === w.me.email ? "Save this tab as a new revision" : `Save mine over ${who} revision ${revision}`}</Button>
            </div>
      </div>
    </Window>
  )
}
