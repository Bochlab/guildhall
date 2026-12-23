import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Pencil, Plus, RotateCw, Trash2 } from "lucide-react"
import { useState } from "react"
import { api } from "@/api/client"
import type { LMS, LMSLaunch } from "@/api/types"
import { Badge, Button, EmptyState, Loading, Note, PageHeader, ReadError, type Tone } from "@/components/ui"
import { minute } from "@/lib/format"
import { FormField } from "@/shared/Form"
import { ConfirmWindow, FormWindow } from "@/components/Window"

const NEW: LMS = { id: 0, name: "", fetchUrl: "", endpoint: "", private: false, enabled: true, maxPeople: 50, maxRanges: 5, people: 0, ranges: 0 }

export function LMSs() {
  const qc = useQueryClient()
  const list = useQuery({ queryKey: ["lms"], queryFn: () => api<LMS[]>("/api/lms") })
  const [editing, setEditing] = useState<LMS>()
  const [removing, setRemoving] = useState<LMS>()
  const done = () => qc.invalidateQueries({ queryKey: ["lms"] })
  const save = useMutation({ mutationFn: (l: LMS) => api("/api/lms", l), onSuccess: () => { setEditing(undefined); done() } })
  const remove = useMutation({ mutationFn: (l: LMS) => api(`/api/lms/${l.id}/delete`, {}), onSuccess: () => { setRemoving(undefined); done() } })
  const edit = (l: LMS) => { save.reset(); setEditing(l) }
  return (
    <>
      <PageHeader title="Settings" line="How Guildhall works for everyone on this install.">
        <Button onClick={() => edit(NEW)}><Plus aria-hidden /> Add an LMS</Button>
      </PageHeader>
      <h2 className="section-title mb-1">Other LMSs</h2>
      <p className="mb-4 text-small text-muted">The learning platforms that may open Range Units here. Each gets the results of the learners it sends.</p>
      {list.isError && <ReadError what="The LMSs" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="the LMSs" />}
      {list.data?.length === 0 && (
        <EmptyState small title="No other LMS may launch here">
          Add the LMS, then download a Course's package for it from the Forge, or from its page in Teach. Its learners need no account here: Guildhall makes one at their first launch.
        </EmptyState>
      )}
      <div className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
        {list.data?.map((l) => <Entry key={l.id} l={l} onEdit={() => edit(l)} onRemove={() => { remove.reset(); setRemoving(l) }} />)}
      </div>
      {editing && (
        <FormWindow title={editing.id ? `Change ${editing.name}` : "Add an LMS"} action={save.isPending ? "Saving..." : "Save"} busy={save.isPending} error={save.error} onCancel={() => setEditing(undefined)}
          line="Guildhall believes this LMS about who each learner is, and signs that learner in without a password. It calls only the addresses below and what lies under them, so name no more than the LMS needs."
          onSubmit={(v) => save.mutate({ ...editing, name: v.name, fetchUrl: v.fetchUrl, endpoint: v.endpoint, private: "private" in v, enabled: "enabled" in v, maxPeople: Number(v.maxPeople), maxRanges: Number(v.maxRanges) })}>
          <FormField name="name" label="Name" defaultValue={editing.name} hint="Its learners see it." />
          <FormField name="fetchUrl" label="Address of its fetch URLs" type="url" defaultValue={editing.fetchUrl} placeholder="https://lms.example.com/cmi5/fetch" hint="Where a launch gets its token. Up to the part that differs in each launch." />
          <FormField name="endpoint" label="Address of its record store" type="url" required={false} defaultValue={editing.endpoint} placeholder="https://lms.example.com/xapi" hint="Where results go. Empty is the same address." />
          <div className="grid grid-cols-2 gap-3">
            <FormField name="maxPeople" label="Accounts at most" type="number" defaultValue={String(editing.maxPeople)} />
            <FormField name="maxRanges" label="Ranges at once" type="number" defaultValue={String(editing.maxRanges)} />
          </div>
          <Check name="private" on={editing.private} label="It is on a private network" hint="Lets Guildhall call a private address, and one with http." />
          <Check name="enabled" on={editing.enabled} label="It may launch here" hint="Off signs its learners out at once and holds back results not sent yet." />
        </FormWindow>
      )}
      {removing && (
        <ConfirmWindow title={`Remove ${removing.name}?`} action="Remove" busy={remove.isPending} onConfirm={() => remove.mutate(removing)} onCancel={() => setRemoving(undefined)}>
          <p>It can no longer launch here. Nobody came from it yet, so nothing else is lost.</p>
          {remove.isError && <p role="alert" className="mt-2 text-danger">{remove.error.message}</p>}
        </ConfirmWindow>
      )}
    </>
  )
}

function Check({ name, on, label, hint }: { name: string; on: boolean; label: string; hint: string }) {
  return (
    <div className="mt-3.5 flex items-center gap-3">
      <div className="flex-1">
        <label htmlFor={name} className="text-small font-semibold">{label}</label>
        <p id={`${name}-hint`} className="text-small text-muted">{hint}</p>
      </div>
      <input id={name} name={name} type="checkbox" role="switch" className="switch" aria-describedby={`${name}-hint`} defaultChecked={on} />
    </div>
  )
}

function Entry({ l, onEdit, onRemove }: { l: LMS; onEdit: () => void; onRemove: () => void }) {
  const [open, setOpen] = useState(false)
  return (
    <section className="panel" aria-labelledby={`lms-${l.id}`}>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <h2 id={`lms-${l.id}`} className="text-lead font-bold [overflow-wrap:anywhere]">{l.name}</h2>
        <Badge tone={l.enabled ? "ok" : "dim"}>{l.enabled ? "May launch" : "Off"}</Badge>
        {l.private && <Badge tone="dim">Private network</Badge>}
        <span className="flex-1" />
        <Button size="sm" variant="plain" onClick={onEdit}><Pencil aria-hidden /> Change<span className="sr-only"> {l.name}</span></Button>
        {l.people === 0 && <Button size="sm" variant="danger" onClick={onRemove}><Trash2 aria-hidden /> Remove<span className="sr-only"> {l.name}</span></Button>}
      </div>
      <dl className="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-small [&>dd]:[overflow-wrap:anywhere] [&>dt]:text-muted">
        <dt>Fetch</dt><dd className="font-mono">{l.fetchUrl}</dd>
        <dt>Record store</dt><dd className="font-mono">{l.endpoint}</dd>
        <dt>Accounts</dt><dd>{l.people} of {l.maxPeople}</dd>
        <dt>Ranges now</dt><dd>{l.ranges} of {l.maxRanges}</dd>
      </dl>
      {l.refusals && (
        <Note tone="warn" className="mt-3">
          <p id={`refused-${l.id}`}>Launches Guildhall refused:</p>
          <ul aria-labelledby={`refused-${l.id}`} className="mt-1 grid gap-1">
            {l.refusals.map((r) => <li key={r.reason} className="[overflow-wrap:anywhere]">{minute(r.at)}: {r.reason}</li>)}
          </ul>
        </Note>
      )}
      {l.people > 0 && <Button size="sm" variant="normal" className="mt-3" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Hide" : "Show"} launches<span className="sr-only"> of {l.name}</span></Button>}
      {open && <Launches l={l} />}
    </section>
  )
}

const REPORT: Record<string, [string, Tone]> = {
  open: ["Open", "info"], sent: ["Reported", "ok"], waiting: ["Reporting", "warn"], held: ["Held: LMS off", "warn"], stopped: ["Not taken", "bad"],
}
const PAGE = 50

function Launches({ l }: { l: LMS }) {
  const qc = useQueryClient()
  const all = useInfiniteQuery({
    queryKey: ["lms", l.id, "launches"], initialPageParam: 0,
    queryFn: ({ pageParam }) => api<LMSLaunch[]>(`/api/lms/${l.id}/launches${pageParam ? `?before=${pageParam}` : ""}`),
    getNextPageParam: (last) => (last.length === PAGE ? last[PAGE - 1].id : undefined),
  })
  const again = useMutation({ mutationFn: (id: number) => api(`/api/lms/launches/${id}/send`, {}), onSettled: () => qc.invalidateQueries({ queryKey: ["lms", l.id] }) })
  const rows = all.data?.pages.flat() ?? []
  if (all.isPending) return <Loading what="the launches" className="mt-3" />
  return (
    <div className="mt-3">
      {all.isError && <ReadError what="The launches" error={all.error} onRetry={() => all.refetch()} retrying={all.isFetching} stale={!!all.data} />}
      <ul aria-label={`Launches of ${l.name}`} className="grid grid-cols-[minmax(0,1fr)]">
        {rows.map((x) => {
          const [word, tone] = REPORT[x.state] ?? [x.state, "dim"]
          return (
            <li key={x.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line py-2 text-small">
              <Badge tone={tone}>{word}</Badge>
              <span className="min-w-[min(100%,16rem)] flex-1 [overflow-wrap:anywhere]">
                <b>{x.actor}</b> · {x.course}, {x.unit}, version {x.version}{x.mode !== "Normal" && `, ${x.mode}`}
                {x.problem && <span className="block text-small text-gold">{x.problem}</span>}
              </span>
              <span className="text-muted">{x.graded ? `${x.passed ? "passed" : "not passed"}, ${x.points} of ${x.total}` : "no result"}</span>
              <span className="text-muted">{minute(x.startedAt)}</span>
              {x.state === "stopped" && <Button size="sm" variant="plain" disabled={again.isPending} onClick={() => again.mutate(x.id)}><RotateCw aria-hidden /> Send again<span className="sr-only"> for {x.actor}</span></Button>}
            </li>
          )
        })}
      </ul>
      {again.isError && <Note tone="bad" role="alert" className="mt-2">{again.error.message}</Note>}
      {all.hasNextPage && <Button size="sm" variant="normal" className="mt-2" disabled={all.isFetchingNextPage} onClick={() => all.fetchNextPage()}>Show more</Button>}
    </div>
  )
}
