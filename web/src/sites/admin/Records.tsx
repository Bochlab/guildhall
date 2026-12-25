import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Plus, Send } from "lucide-react"
import { useState, type ComponentProps, type FormEvent } from "react"
import { api } from "@/api/client"
import type { Course, LRSCopy, LRSReader, RecordStore } from "@/api/types"
import { CopyButton } from "@/components/more"
import { Badge, Button, Input, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { minute } from "@/lib/format"
import { useLive } from "@/shared/live"
import { ConfirmWindow } from "@/components/Window"

/** What of the learning records other systems get: who may read them, and the copy sent to another record store. */
export function Records() {
  const qc = useQueryClient()
  const records = useLive<RecordStore>(["records"], "/api/settings/records")
  const reload = () => qc.invalidateQueries({ queryKey: ["records"] })
  const d = records.data
  return (
    <>
      <PageHeader title="Settings" line="How Guildhall works for everyone on this install." />
      {records.isError && <ReadError what="The learning records settings" error={records.error} stale={!!d} retrying={records.isFetching} onRetry={() => records.refetch()} className="mb-4" />}
      {records.isPending && <Loading what="the learning records settings" />}
      {d && (
        <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(340px,0.7fr)]">
          <Readers records={d} onChange={reload} />
          <Forward saved={d.copy} onSaved={reload} />
        </div>
      )}
    </>
  )
}

function Readers({ records, onChange }: { records: RecordStore; onChange: () => void }) {
  const [name, setName] = useState("")
  const [course, setCourse] = useState("")
  const [removing, setRemoving] = useState<LRSReader>()
  const courses = useQuery({ queryKey: ["courses"], queryFn: () => api<Course[]>("/api/courses") })
  const titles = new Map((courses.data ?? []).map((c) => [c.slug, c.title])) // one entry per Course, not per version
  const add = useMutation({
    mutationFn: () => api<LRSReader>("/api/settings/records/readers", { name, course }),
    onSuccess: () => { setName(""); setCourse(""); onChange() },
  })
  const remove = useMutation({
    mutationFn: (r: LRSReader) => api(`/api/settings/records/readers/${r.id}/delete`, {}),
    onSuccess: (_, r) => { setRemoving(undefined); if (add.data?.id === r.id) add.reset(); onChange() },
  })
  const made = add.data
  return (
    <section className="panel" aria-labelledby="readers-title">
      <h2 id="readers-title" className="section-title mb-2">Record readers</h2>
      <p className="text-small text-muted">Another system reads the learning records over xAPI 1.0.3 with a key and secret made here. It can only read statements, never write.</p>
      <Value label="Endpoint" text={records.endpoint} />
      {records.readers.length > 0 ? (
        <ul aria-label="Record readers">
          {records.readers.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center gap-x-3.5 gap-y-1 border-t border-line py-2.5">
              <div className="min-w-[min(100%,12rem)] flex-1">
                <b className="font-semibold [overflow-wrap:anywhere]">{r.name}</b> <Badge tone="dim">{r.course ? (titles.get(r.course) ?? r.course) : "All Courses"}</Badge>
                <p className="text-small text-muted"><span className="font-mono [overflow-wrap:anywhere]">{r.key}</span> · {r.used ? `last read ${minute(r.used)}` : "never used"}</p>
              </div>
              <Button size="sm" variant="danger" onClick={() => { remove.reset(); setRemoving(r) }}>Remove<span className="sr-only"> {r.name}</span></Button>
            </li>
          ))}
        </ul>
      ) : <p className="border-t border-line py-2.5 text-small text-muted">No other system can read the records.</p>}
      {made?.secret && (
        <Note tone="ok" role="status" className="mb-3">
          <b>{made.name} can read now.</b> Copy the secret: it is not shown again.
          <Value label="Key" text={made.key} /><Value label="Secret" text={made.secret} />
          <Button type="button" size="sm" variant="plain" onClick={() => add.reset()}>Done, hide it</Button>
        </Note>
      )}
      <form className="flex flex-wrap items-end gap-3 border-t border-line pt-3" onSubmit={(e) => { e.preventDefault(); add.mutate() }}>
        <div className="min-w-[min(100%,10rem)] flex-1"><label htmlFor="reader-name" className="slot-label">Name</label><Input id="reader-name" required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} /></div>
        <div className="min-w-[min(100%,10rem)] flex-1">
          <label htmlFor="reader-course" className="slot-label">May read</label>
          <select id="reader-course" value={course} onChange={(e) => setCourse(e.target.value)}
            className="input">
            <option value="">All Courses</option>
            {[...titles].map(([slug, title]) => <option key={slug} value={slug}>{title}</option>)}
          </select>
        </div>
        <Button type="submit" variant="normal" disabled={add.isPending}><Plus aria-hidden /> Add reader</Button>
      </form>
      {courses.isError && <ReadError what="The Courses to choose from" error={courses.error} retrying={courses.isFetching} onRetry={() => courses.refetch()} className="mt-3" />}
      {add.isError && <Note tone="bad" role="alert" className="mt-3">{add.error.message}</Note>}
      {removing && (
        <ConfirmWindow title={`Remove ${removing.name}?`} action="Remove reader" busy={remove.isPending} onConfirm={() => remove.mutate(removing)} onCancel={() => setRemoving(undefined)}>
          <p>Its key stops working at once. What it has read stays with it.</p>
          {remove.isError && <p role="alert" className="mt-2 text-danger">{remove.error.message}</p>}
        </ConfirmWindow>
      )}
    </section>
  )
}

function Value({ label, text }: { label: string; text: string }) {
  return (
    <div className="my-2 flex flex-wrap items-center gap-2">
      <span className="slot-label w-20">{label}</span>
      <code className="min-w-[min(100%,11rem)] flex-1 font-mono text-small text-ink [overflow-wrap:anywhere]">{text}</code>
      <CopyButton text={text} label={`Copy ${label.toLowerCase()}`} />
    </div>
  )
}

/** Every new statement sent on to another record store. "Copy" stays the word for the clipboard on this page. */
function Forward({ saved, onSaved }: { saved: LRSCopy; onSaved: () => void }) {
  const [v, setV] = useState({ enabled: saved.enabled, url: saved.url, key: saved.key, secret: "" })
  // Set while it asks what becomes of the statements that wait, which a new address or turning it off would drop.
  const [asking, setAsking] = useState(false)
  const [keep, setKeep] = useState(true)
  const save = useMutation({
    mutationFn: (keepWaiting: boolean) => api("/api/settings/records/copy", { ...v, keepWaiting }),
    onSuccess: () => { setV({ ...v, secret: "" }); setAsking(false); onSaved() },
  })
  const readdressed = v.url.trim().replace(/\/+$/, "") !== saved.url // as Guildhall keeps the address
  const moved = readdressed || v.key !== saved.key
  const waiting = `${saved.waiting} ${saved.waiting === 1 ? "statement" : "statements"}`
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!saved.enabled || !saved.waiting || (v.enabled && !readdressed)) return save.mutate(false)
    save.reset()
    setKeep(true)
    setAsking(true)
  }
  const dirty = moved || v.enabled !== saved.enabled || v.secret !== ""
  const field = (k: "url" | "key" | "secret", label: string, more: ComponentProps<"input">) => (
    <div className="mb-3">
      <label htmlFor={`copy-${k}`} className="slot-label">{label}</label>
      <Input id={`copy-${k}`} required={v.enabled} value={v[k]} onChange={(e) => setV({ ...v, [k]: e.target.value })} autoComplete="off" className="font-mono" {...more} />
    </div>
  )
  return (
    <form className="panel" aria-labelledby="copy-title" onSubmit={submit}>
      <h2 id="copy-title" className="section-title mb-2">Forward to another LRS</h2>
      <div className="mb-3 flex items-center gap-3">
        <div className="flex-1">
          <label htmlFor="copy-on" className="font-semibold">Forward new statements</label>
          <p id="copy-hint" className="text-small text-muted">Sends each new statement to another record store too, from when it is turned on. Grades never wait for it.</p>
        </div>
        <input id="copy-on" type="checkbox" role="switch" className="switch" aria-describedby="copy-hint" checked={v.enabled} onChange={(e) => setV({ ...v, enabled: e.target.checked })} />
      </div>
      {field("url", "xAPI endpoint", { type: "url", pattern: "https://.*", title: "An https address", placeholder: "https://lrs.example.com/xapi" })}
      {field("key", "Key", {})}
      {field("secret", "Secret", { type: "password", autoComplete: "new-password", required: v.enabled && (moved || !saved.hasSecret), placeholder: saved.hasSecret && !moved ? "Kept, not shown" : "" })}
      {saved.enabled && (
        <dl className="mb-3 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-small [&>dd]:text-right [&>dt]:text-muted">
          {/* Whole, as the field above clips a long one on a phone. */}
          <dt className="col-span-2">Forwarding to <span className="font-mono text-ink [overflow-wrap:anywhere]">{saved.url}</span></dt>
          <dt>Waiting</dt><dd>{saved.waiting}</dd>
          <dt>Refused by the other LRS</dt><dd className={saved.refused ? "text-gold" : ""}>{saved.refused}</dd>
          <dt>Last sent</dt><dd>{saved.sent ? minute(saved.sent) : "-"}</dd>
        </dl>
      )}
      {saved.enabled && saved.problem && <Note tone="warn" className="mb-3">{saved.problem}</Note>}
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" variant="normal" disabled={save.isPending || !dirty}><Send aria-hidden /> {save.isPending ? "Applying..." : "Apply"}</Button>
        {save.isSuccess && !dirty && <p role="status" className="text-small text-green">Applied.</p>}
      </div>
      {save.isError && !asking && <Note tone="bad" role="alert" className="mt-3">{save.error.message}</Note>}
      {asking && (
        <ConfirmWindow title={v.enabled ? "Change the address?" : "Stop forwarding?"} busy={save.isPending} onCancel={() => setAsking(false)} onConfirm={() => save.mutate(v.enabled && keep)}
          action={!v.enabled ? `Stop and drop ${waiting}` : keep ? "Change and send them there" : `Change and drop ${waiting}`} tone={v.enabled && keep ? "primary" : "danger"}
          extra={v.enabled && (
            <label className="mt-3 flex items-center gap-2.5 text-small">
              <input type="checkbox" role="switch" className="switch flex-none" checked={keep} onChange={(e) => setKeep(e.target.checked)} /> Send what waits to the new address
            </label>
          )}>
          <p>{waiting} still {saved.waiting === 1 ? "waits" : "wait"} to be sent.{v.enabled ? "" : " The other LRS never gets them, even if forwarding is turned on again."} Guildhall keeps its own records either way.</p>
          {save.isError && <p role="alert" className="mt-2 text-danger">{save.error.message}</p>}
        </ConfirmWindow>
      )}
    </form>
  )
}
